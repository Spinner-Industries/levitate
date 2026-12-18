// Command strava-webhook creates, shows and deletes the application's one
// Strava webhook subscription (Strava allows one per application):
//
//	go run ./cmd/strava-webhook show|create|delete
//
// It takes STRAVA_CLIENT_ID and STRAVA_CLIENT_SECRET (and STRAVA_BASE_URL,
// as the API does). create also takes STRAVA_WEBHOOK_VERIFY_TOKEN and
// PUBLIC_SITE_URL: the callback is the site's /api/integrations/strava/webhook,
// which the running API must answer, as Strava checks it before it creates
// the subscription. It is not in the shipped API image.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/integrations/strava"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: strava-webhook show|create|delete")
	}
	if os.Getenv("STRAVA_CLIENT_ID") == "" || os.Getenv("STRAVA_CLIENT_SECRET") == "" {
		log.Fatal("missing required env vars: STRAVA_CLIENT_ID, STRAVA_CLIENT_SECRET")
	}
	client := strava.FromEnv(os.Getenv)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	subs, err := client.Subscriptions(ctx)
	if err != nil {
		log.Fatalf("list subscriptions: %v", err)
	}
	switch os.Args[1] {
	case "show":
		if len(subs) == 0 {
			fmt.Println("no subscription")
		}
		for _, s := range subs {
			fmt.Printf("subscription %d: %s (created %s)\n", s.ID, s.CallbackURL, s.CreatedAt)
		}
	case "create":
		if len(subs) > 0 {
			log.Fatalf("the application already has subscription %d (%s); delete it first", subs[0].ID, subs[0].CallbackURL)
		}
		site, verifyToken := os.Getenv("PUBLIC_SITE_URL"), os.Getenv("STRAVA_WEBHOOK_VERIFY_TOKEN")
		if site == "" || verifyToken == "" {
			log.Fatal("missing required env vars: PUBLIC_SITE_URL, STRAVA_WEBHOOK_VERIFY_TOKEN")
		}
		callback := strings.TrimRight(site, "/") + "/api/integrations/strava/webhook"
		id, err := client.CreateSubscription(ctx, callback, verifyToken)
		if err != nil {
			log.Fatalf("create subscription: %v", err)
		}
		fmt.Printf("subscription %d: %s\n", id, callback)
	case "delete":
		if len(subs) == 0 {
			fmt.Println("no subscription")
		}
		for _, s := range subs {
			if err := client.DeleteSubscription(ctx, s.ID); err != nil {
				log.Fatalf("delete subscription %d: %v", s.ID, err)
			}
			fmt.Printf("deleted subscription %d\n", s.ID)
		}
	default:
		log.Fatal("usage: strava-webhook show|create|delete")
	}
}
