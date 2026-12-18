package strava

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// nearLimit is the share of a rate limit past which requests pause until
// the window resets.
const nearLimit = 0.9

// maxAttempts is how often one request is tried when Strava answers 429.
const maxAttempts = 3

// ActivityPage is an activity's page on Strava, its external_url.
const ActivityPage = "https://www.strava.com/activities/"

// Activity is the part of a Strava activity Levitate keeps: no streams, no
// map, no heart rate, no photos.
type Activity struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SportType string `json:"sport_type"`
	// Type is the older, coarser sport, for an activity without a
	// sport_type.
	Type      string    `json:"type"`
	StartDate time.Time `json:"start_date"`
	// StartDateLocal is the start in the athlete's time zone, written with a
	// misleading Z; only its date is read.
	StartDateLocal     string  `json:"start_date_local"`
	ElapsedTime        int     `json:"elapsed_time"`
	MovingTime         int     `json:"moving_time"`
	Distance           float64 `json:"distance"`
	TotalElevationGain float64 `json:"total_elevation_gain"`
	Athlete            struct {
		ID int64 `json:"id"`
	} `json:"athlete"`
}

// Imported is a as a Levitate activity.
func (a Activity) Imported() db.ImportedActivityInput {
	sportType := a.SportType
	if sportType == "" {
		sportType = a.Type
	}
	name := strings.TrimSpace(a.Name)
	if name == "" {
		name = "Strava activity"
	}
	localDate := a.StartDate.Format(time.DateOnly)
	if len(a.StartDateLocal) >= len(time.DateOnly) {
		localDate = a.StartDateLocal[:len(time.DateOnly)]
	}
	id := strconv.FormatInt(a.ID, 10)
	page := ActivityPage + id
	elapsed, moving := a.ElapsedTime, a.MovingTime
	in := db.ImportedActivityInput{
		Source: Provider, ExternalID: id, ExternalURL: &page, Sport: Sport(sportType), Name: name,
		StartedAt: a.StartDate, LocalDate: localDate, DurationSeconds: &elapsed, MovingSeconds: &moving,
	}
	if a.Distance > 0 {
		distance := a.Distance
		in.DistanceMeters = &distance
	}
	if a.TotalElevationGain > 0 {
		gain := a.TotalElevationGain
		in.ElevationGainMeters = &gain
	}
	return in
}

// sports maps Strava's sport_type to the nearest Levitate sport. Any other
// is "other": nothing is dropped.
var sports = map[string]string{
	"Ride": "cycling", "GravelRide": "cycling", "MountainBikeRide": "cycling", "VirtualRide": "cycling",
	"EBikeRide": "cycling", "EMountainBikeRide": "cycling", "Velomobile": "cycling", "Handcycle": "cycling",
	"Run": "running", "TrailRun": "running", "VirtualRun": "running",
	"Swim":   "swimming",
	"Rowing": "rowing", "VirtualRow": "rowing", "Canoeing": "rowing", "Kayaking": "rowing", "StandUpPaddling": "rowing",
	"RockClimbing":   "climbing",
	"Yoga":           "yoga",
	"Pilates":        "pilates",
	"WeightTraining": "weightlifting",
	"Crossfit":       "crossfit",
	"AlpineSki":      "skiing", "BackcountrySki": "skiing", "NordicSki": "skiing", "RollerSki": "skiing",
	"Snowboard": "snowboarding",
	"Surfing":   "surfing", "Windsurf": "surfing", "Kitesurf": "surfing",
	"Golf":   "golf",
	"Tennis": "tennis", "Pickleball": "tennis", "Badminton": "tennis", "Squash": "tennis",
	"Racquetball": "tennis", "TableTennis": "tennis",
	"Soccer": "soccer",
}

// Sport is the Levitate sport for a Strava sport_type.
func Sport(sportType string) string {
	if s, ok := sports[sportType]; ok {
		return s
	}
	return "other"
}

// observe records the rate-limit usage a response reports, pausing later
// requests until the 15-minute window (or the day, in UTC) resets when the
// application is near either limit or was refused for it.
func (c *Client) observe(resp *http.Response) {
	limits, usage := resp.Header.Get("X-ReadRateLimit-Limit"), resp.Header.Get("X-ReadRateLimit-Usage")
	if limits == "" {
		limits, usage = resp.Header.Get("X-RateLimit-Limit"), resp.Header.Get("X-RateLimit-Usage")
	}
	l15, lDay := pair(limits)
	u15, uDay := pair(usage)
	now := c.Now().UTC()
	var until time.Time
	if lDay > 0 && float64(uDay) >= nearLimit*float64(lDay) {
		until = now.Truncate(24 * time.Hour).Add(24 * time.Hour)
	} else if resp.StatusCode == http.StatusTooManyRequests || (l15 > 0 && float64(u15) >= nearLimit*float64(l15)) {
		until = now.Truncate(15 * time.Minute).Add(15 * time.Minute)
	}
	if until.IsZero() {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if until.After(c.pauseUntil) {
		c.pauseUntil = until
	}
}

func pair(header string) (int, int) {
	a, b, _ := strings.Cut(header, ",")
	x, _ := strconv.Atoi(strings.TrimSpace(a))
	y, _ := strconv.Atoi(strings.TrimSpace(b))
	return x, y
}

// wait pauses until the rate-limit window observe recorded has reset.
func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	d := c.pauseUntil.Sub(c.Now())
	c.mu.Unlock()
	if d <= 0 {
		return nil
	}
	return c.Sleep(ctx, d)
}

// get reads path from Strava's API as the athlete accessToken authorizes,
// pausing rather than failing near a rate limit. ErrNotFound for a 403 or
// 404, ErrUnauthorized for a 401.
func (c *Client) get(ctx context.Context, accessToken, path string, query url.Values, out any) error {
	u := c.BaseURL + "/api/v3" + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	for attempt := 1; ; attempt++ {
		if err := c.wait(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return fmt.Errorf("strava %s: %w", path, err)
		}
		req.Header.Set("Authorization", "Bearer "+accessToken)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return fmt.Errorf("strava %s: %w", path, err)
		}
		c.observe(resp)
		err = decode(resp, path, out)
		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxAttempts {
			continue
		}
		return err
	}
}

func decode(resp *http.Response, path string, out any) error {
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("strava %s: status %d: %w", path, resp.StatusCode, ErrNotFound)
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("strava %s: status %d: %w", path, resp.StatusCode, ErrUnauthorized)
	case resp.StatusCode >= 300:
		return fmt.Errorf("strava %s: status %d", path, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("strava %s: decode answer", path)
	}
	return nil
}

// GetActivity reads one of the athlete's activities.
func (c *Client) GetActivity(ctx context.Context, accessToken string, id int64) (Activity, error) {
	var a Activity
	err := c.get(ctx, accessToken, "/activities/"+strconv.FormatInt(id, 10), nil, &a)
	return a, err
}

// CheckToken reads the athlete accessToken belongs to, the cheapest read
// there is, to learn whether Strava still accepts the token: ErrUnauthorized
// when it does not.
func (c *Client) CheckToken(ctx context.Context, accessToken string) error {
	return c.get(ctx, accessToken, "/athlete", nil, nil)
}

// ListActivities reads a page (from 1) of the athlete's activities started
// before before, newest first.
func (c *Client) ListActivities(ctx context.Context, accessToken string, before time.Time, page, perPage int) ([]Activity, error) {
	var activities []Activity
	err := c.get(ctx, accessToken, "/athlete/activities", url.Values{
		"before": {strconv.FormatInt(before.Unix(), 10)}, "page": {strconv.Itoa(page)}, "per_page": {strconv.Itoa(perPage)},
	}, &activities)
	return activities, err
}

// Subscription is the application's webhook subscription; Strava allows
// one.
type Subscription struct {
	ID          int64  `json:"id"`
	CallbackURL string `json:"callback_url"`
	CreatedAt   string `json:"created_at"`
}

func (c *Client) credentials() url.Values {
	return url.Values{"client_id": {c.ClientID}, "client_secret": {c.clientSecret}}
}

// subscriptionRequest sends method to the push_subscriptions path with the
// client's credentials.
func (c *Client) subscriptionRequest(ctx context.Context, method, path string, form url.Values, out any) error {
	u := c.BaseURL + "/api/v3/push_subscriptions" + path
	var body io.Reader
	if method == http.MethodPost {
		body = strings.NewReader(form.Encode())
	} else {
		u += "?" + form.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return errors.New("strava push_subscriptions: build request")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		// The URL carries the client secret; the error does not repeat it.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("strava push_subscriptions: %w", err)
	}
	return decode(resp, "/push_subscriptions"+path, out)
}

// CreateSubscription subscribes callbackURL to the application's events.
// Strava validates the callback (GET with verifyToken) before it answers.
func (c *Client) CreateSubscription(ctx context.Context, callbackURL, verifyToken string) (int64, error) {
	form := c.credentials()
	form.Set("callback_url", callbackURL)
	form.Set("verify_token", verifyToken)
	var created struct {
		ID int64 `json:"id"`
	}
	err := c.subscriptionRequest(ctx, http.MethodPost, "", form, &created)
	return created.ID, err
}

// Subscriptions lists the application's subscription, if it has one.
func (c *Client) Subscriptions(ctx context.Context) ([]Subscription, error) {
	var subs []Subscription
	err := c.subscriptionRequest(ctx, http.MethodGet, "", c.credentials(), &subs)
	return subs, err
}

// DeleteSubscription removes the subscription id.
func (c *Client) DeleteSubscription(ctx context.Context, id int64) error {
	return c.subscriptionRequest(ctx, http.MethodDelete, "/"+strconv.FormatInt(id, 10), c.credentials(), nil)
}
