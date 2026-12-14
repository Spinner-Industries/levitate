package db_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/testutil"
)

func studyInput(doi, title, publishedOn string, tags ...string) db.StudyInput {
	rct := "rct"
	return db.StudyInput{
		DOI:         &doi,
		Title:       title,
		Authors:     []string{"Schoenfeld BJ"},
		Journal:     "J Strength Cond Res",
		PublishedOn: publishedOn,
		ArticleURL:  "https://doi.org/" + doi,
		StudyType:   &rct,
		Population:  "24 resistance-trained men, 18–30",
		Takeaway:    "Train hard.",
		Details:     "Some **detail**.",
		Tags:        tags,
	}
}

func publishedStudy(t *testing.T, store *db.StudyStore, reviewerID string, in db.StudyInput) *db.Study {
	t.Helper()
	ctx := context.Background()
	study, err := store.Create(ctx, in)
	if err != nil {
		t.Fatalf("Create %q: %v", in.Title, err)
	}
	if study, err = store.Publish(ctx, study.ID, reviewerID); err != nil {
		t.Fatalf("Publish %q: %v", in.Title, err)
	}
	return study
}

func setupStudies(t *testing.T) (*pgxpool.Pool, *db.StudyStore, string) {
	pool := testutil.Connect(t)
	testutil.Truncate(t, pool, "study_tags", "studies")
	return pool, db.NewStudyStore(pool), testutil.User(t, pool)
}

func studyTitles(studies []db.Study) []string {
	titles := []string{}
	for _, s := range studies {
		titles = append(titles, s.Title)
	}
	return titles
}

func TestStudyStore_CreateValidatesAndStartsAsDraft(t *testing.T) {
	_, store, _ := setupStudies(t)
	ctx := context.Background()

	noID := studyInput("", "No identifier", "2024-01-01", "strength")
	noID.DOI = nil
	if _, err := store.Create(ctx, noID); !errors.Is(err, db.ErrInvalidStudy) {
		t.Errorf("no DOI or PMID: got %v, want ErrInvalidStudy", err)
	}
	if _, err := store.Create(ctx, studyInput("10.1/x", "Bad tag", "2024-01-01", "cardio", "bro_science")); !errors.Is(err, db.ErrInvalidStudy) {
		t.Errorf("unknown tag: got %v, want ErrInvalidStudy", err)
	}
	if _, err := store.Create(ctx, studyInput("10.1/x", "Bad date", "Jan 2024")); !errors.Is(err, db.ErrInvalidStudy) {
		t.Errorf("bad published_on: got %v, want ErrInvalidStudy", err)
	}

	pmidOnly := studyInput("", "PMID only", "2024-01-01", "strength", "hypertrophy", "strength")
	pmid := "12345678"
	pmidOnly.DOI, pmidOnly.PMID = nil, &pmid
	study, err := store.Create(ctx, pmidOnly)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if study.Status != db.StudyStatusDraft || study.PublishedAt != nil || study.ReviewedBy != nil {
		t.Errorf("new study: status %q published_at %v reviewed_by %v, want an unreviewed draft",
			study.Status, study.PublishedAt, study.ReviewedBy)
	}
	if fmt.Sprint(study.Tags) != "[hypertrophy strength]" {
		t.Errorf("tags = %v, want [hypertrophy strength]", study.Tags)
	}
	if study.PublishedOn != "2024-01-01" {
		t.Errorf("published_on = %q, want 2024-01-01", study.PublishedOn)
	}
	got, err := store.Get(ctx, study.ID)
	if err != nil || got.Title != "PMID only" {
		t.Fatalf("Get: %+v, %v", got, err)
	}

	if _, err := store.Create(ctx, studyInput("10.1/dup", "First", "2024-01-01")); err != nil {
		t.Fatalf("Create first: %v", err)
	}
	if _, err := store.Create(ctx, studyInput("10.1/dup", "Second", "2024-01-01")); !errors.Is(err, db.ErrDuplicateStudy) {
		t.Errorf("duplicate DOI: got %v, want ErrDuplicateStudy", err)
	}
}

func TestStudyStore_EveryGoTagPassesTheCheckConstraint(t *testing.T) {
	pool, store, _ := setupStudies(t)
	study, err := store.Create(context.Background(), studyInput("10.1/all", "All tags", "2024-01-01", db.StudyTags...))
	if err != nil {
		t.Fatalf("Create with every tag: %v", err)
	}
	if len(study.Tags) != len(db.StudyTags) {
		t.Errorf("got %d tags, want %d", len(study.Tags), len(db.StudyTags))
	}
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO study_tags (study_id, tag) VALUES ($1, 'bro_science')`, study.ID); err == nil {
		t.Error("study_tags accepted a tag outside the taxonomy")
	}
}

func TestStudyStore_PublishRequiresContentAndRecordsReviewer(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()

	for name, mutate := range map[string]func(*db.StudyInput){
		"takeaway":   func(in *db.StudyInput) { in.Takeaway = "  " },
		"details":    func(in *db.StudyInput) { in.Details = "" },
		"study_type": func(in *db.StudyInput) { in.StudyType = nil },
		"tags":       func(in *db.StudyInput) { in.Tags = nil },
	} {
		in := studyInput("10.1/"+name, "Missing "+name, "2024-01-01", "strength")
		mutate(&in)
		study, err := store.Create(ctx, in)
		if err != nil {
			t.Fatalf("Create missing %s: %v", name, err)
		}
		if _, err := store.Publish(ctx, study.ID, reviewerID); !errors.Is(err, db.ErrStudyNotPublishable) {
			t.Errorf("publish missing %s: got %v, want ErrStudyNotPublishable", name, err)
		}
		if got, _ := store.Get(ctx, study.ID); got.Status != db.StudyStatusDraft {
			t.Errorf("missing %s: status %q after failed publish, want draft", name, got.Status)
		}
	}

	study := publishedStudy(t, store, reviewerID, studyInput("10.1/ok", "Complete", "2024-01-01", "strength"))
	if study.Status != db.StudyStatusPublished || study.PublishedAt == nil ||
		study.ReviewedBy == nil || *study.ReviewedBy != reviewerID {
		t.Errorf("published study: status %q published_at %v reviewed_by %v", study.Status, study.PublishedAt, study.ReviewedBy)
	}

	if _, err := store.Publish(ctx, "00000000-0000-0000-0000-000000000000", reviewerID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("publish unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestStudyStore_UpdateReplacesFieldsAndKeepsPublishedStudiesPublishable(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()

	study := publishedStudy(t, store, reviewerID, studyInput("10.1/upd", "Original", "2024-01-01", "strength"))
	in := studyInput("10.1/upd", "Renamed", "2024-02-01", "protein", "sleep")
	updated, err := store.Update(ctx, study.ID, in)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Title != "Renamed" || updated.PublishedOn != "2024-02-01" || fmt.Sprint(updated.Tags) != "[protein sleep]" {
		t.Errorf("updated study: %q %q %v", updated.Title, updated.PublishedOn, updated.Tags)
	}
	if updated.Status != db.StudyStatusPublished {
		t.Errorf("status after update = %q, want published", updated.Status)
	}

	in.Tags = nil
	if _, err := store.Update(ctx, study.ID, in); !errors.Is(err, db.ErrStudyNotPublishable) {
		t.Errorf("untagging a published study: got %v, want ErrStudyNotPublishable", err)
	}
	if got, _ := store.Get(ctx, study.ID); len(got.Tags) != 2 {
		t.Errorf("tags after rejected update = %v, want the previous two", got.Tags)
	}

	if _, err := store.Update(ctx, "00000000-0000-0000-0000-000000000000", in); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("update unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestStudyStore_DraftAndArchivedStudiesAreNotPublic(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()

	draft, err := store.Create(ctx, studyInput("10.1/draft", "Draft squat study", "2024-03-01", "strength"))
	if err != nil {
		t.Fatalf("Create draft: %v", err)
	}
	archived := publishedStudy(t, store, reviewerID, studyInput("10.1/arch", "Archived squat study", "2024-02-01", "strength"))
	if archived, err = store.Archive(ctx, archived.ID); err != nil || archived.Status != db.StudyStatusArchived {
		t.Fatalf("Archive: %+v, %v", archived, err)
	}
	live := publishedStudy(t, store, reviewerID, studyInput("10.1/live", "Published squat study", "2024-01-01", "strength"))

	for _, q := range []db.StudyQuery{
		{Status: db.StudyStatusPublished},
		{Status: db.StudyStatusPublished, Tag: "strength"},
		{Status: db.StudyStatusPublished, Q: "squat"},
	} {
		page, err := store.List(ctx, q)
		if err != nil {
			t.Fatalf("List %+v: %v", q, err)
		}
		if fmt.Sprint(studyTitles(page.Studies)) != "[Published squat study]" {
			t.Errorf("List %+v = %v, want only the published study", q, studyTitles(page.Studies))
		}
	}
	all, err := store.List(ctx, db.StudyQuery{})
	if err != nil || len(all.Studies) != 3 {
		t.Errorf("List with no status = %v, %v; want all three", studyTitles(all.Studies), err)
	}

	for _, id := range []string{draft.ID, archived.ID} {
		if _, err := store.GetPublished(ctx, id); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("GetPublished(%s): got %v, want pgx.ErrNoRows", id, err)
		}
	}
	if got, err := store.GetPublished(ctx, live.ID); err != nil || got.ID != live.ID {
		t.Errorf("GetPublished(live): %+v, %v", got, err)
	}
	if _, err := store.Archive(ctx, "00000000-0000-0000-0000-000000000000"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("archive unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestStudyStore_ListFiltersByTag(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()
	publishedStudy(t, store, reviewerID, studyInput("10.1/a", "Protein timing", "2024-01-01", "protein", "hypertrophy"))
	publishedStudy(t, store, reviewerID, studyInput("10.1/b", "Sleep and strength", "2024-02-01", "sleep", "strength"))
	publishedStudy(t, store, reviewerID, studyInput("10.1/c", "Protein dose", "2024-03-01", "protein"))

	page, err := store.List(ctx, db.StudyQuery{Status: db.StudyStatusPublished, Tag: "protein"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := fmt.Sprint(studyTitles(page.Studies)); got != "[Protein dose Protein timing]" {
		t.Errorf("tag=protein: %s, want newest first and only protein studies", got)
	}
	if page.NextCursor != nil {
		t.Errorf("single page has next_cursor %q", *page.NextCursor)
	}
}

func TestStudyStore_SearchRanksMatchesAndCoversTags(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()

	inTitle := studyInput("10.1/title", "Rest intervals between sets", "2020-01-01", "strength")
	inDetails := studyInput("10.1/details", "Training split comparison", "2024-01-01", "strength")
	inDetails.Details = "Groups also differed in rest between sets."
	publishedStudy(t, store, reviewerID, inTitle)
	publishedStudy(t, store, reviewerID, inDetails)
	publishedStudy(t, store, reviewerID, studyInput("10.1/none", "Unrelated", "2024-06-01", "cardio"))
	publishedStudy(t, store, reviewerID, studyInput("10.1/tag", "Muscle in older lifters", "2023-01-01", "older_adults"))

	page, err := store.List(ctx, db.StudyQuery{Status: db.StudyStatusPublished, Q: "rest"})
	if err != nil {
		t.Fatalf("List q=rest: %v", err)
	}
	if got := fmt.Sprint(studyTitles(page.Studies)); got != "[Rest intervals between sets Training split comparison]" {
		t.Errorf("q=rest: %s, want the title match ranked above the newer details match", got)
	}

	page, err = store.List(ctx, db.StudyQuery{Status: db.StudyStatusPublished, Q: "older adults"})
	if err != nil {
		t.Fatalf("List q=older adults: %v", err)
	}
	if got := fmt.Sprint(studyTitles(page.Studies)); got != "[Muscle in older lifters]" {
		t.Errorf("q=older adults: %s, want the study found by its tag", got)
	}

	page, err = store.List(ctx, db.StudyQuery{Status: db.StudyStatusPublished, Q: "rest", Tag: "cardio"})
	if err != nil || len(page.Studies) != 0 {
		t.Errorf("q=rest tag=cardio: %v, %v; want nothing", studyTitles(page.Studies), err)
	}
}

func TestStudyStore_ListPaginates(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()
	// Two share a date, so the id tie-breaker has to keep the pages disjoint.
	for i, date := range []string{"2024-05-01", "2024-04-01", "2024-04-01", "2024-03-01", "2024-02-01"} {
		in := studyInput(fmt.Sprintf("10.1/p%d", i), fmt.Sprintf("Squat study %d", i), date, "strength")
		publishedStudy(t, store, reviewerID, in)
	}

	for _, q := range []string{"", "squat"} {
		seen := map[string]bool{}
		var dates []string
		cursor := ""
		pages := 0
		for {
			page, err := store.List(ctx, db.StudyQuery{Status: db.StudyStatusPublished, Q: q, Cursor: cursor, Limit: 2})
			if err != nil {
				t.Fatalf("q=%q page %d: %v", q, pages, err)
			}
			pages++
			for _, s := range page.Studies {
				if seen[s.ID] {
					t.Errorf("q=%q: %q appeared on two pages", q, s.Title)
				}
				seen[s.ID] = true
				dates = append(dates, s.PublishedOn)
			}
			if page.NextCursor == nil {
				break
			}
			cursor = *page.NextCursor
		}
		if pages != 3 || len(seen) != 5 {
			t.Errorf("q=%q: %d studies over %d pages, want 5 over 3", q, len(seen), pages)
		}
		if fmt.Sprint(dates) != "[2024-05-01 2024-04-01 2024-04-01 2024-03-01 2024-02-01]" {
			t.Errorf("q=%q: dates %v, want newest first", q, dates)
		}
	}

	for _, bad := range []string{"not-base64!", "e30", "eyJwIjoiMjAyNC0wMS0wMSIsImkiOiJub3BlIn0"} {
		if _, err := store.List(ctx, db.StudyQuery{Status: db.StudyStatusPublished, Cursor: bad}); !errors.Is(err, db.ErrInvalidStudyCursor) {
			t.Errorf("cursor %q: got %v, want ErrInvalidStudyCursor", bad, err)
		}
	}
}

func TestStudyStore_ImportedIdentifiers(t *testing.T) {
	_, store, reviewerID := setupStudies(t)
	ctx := context.Background()
	if _, err := store.Create(ctx, studyInput("10.1519/JSC.123", "Draft by DOI", "2024-01-01")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	byPMID := studyInput("", "Published by PMID", "2024-01-01", "strength")
	pmid := "39400001"
	byPMID.DOI, byPMID.PMID = nil, &pmid
	publishedStudy(t, store, reviewerID, byPMID)

	dois, pmids, err := store.ImportedIdentifiers(ctx,
		[]string{"10.1519/jsc.123", "10.1/other"}, []string{"39400001", "1"})
	if err != nil {
		t.Fatalf("ImportedIdentifiers: %v", err)
	}
	if fmt.Sprint(dois) != "map[10.1519/jsc.123:true]" || fmt.Sprint(pmids) != "map[39400001:true]" {
		t.Errorf("imported = %v %v", dois, pmids)
	}

	dois, pmids, err = store.ImportedIdentifiers(ctx, nil, nil)
	if err != nil || len(dois) != 0 || len(pmids) != 0 {
		t.Errorf("no identifiers = %v %v %v", dois, pmids, err)
	}
}

func TestStudyStore_FindByIdentifier(t *testing.T) {
	_, store, _ := setupStudies(t)
	ctx := context.Background()
	in := studyInput("10.1519/JSC.123", "By DOI", "2024-01-01")
	pmid := "39400001"
	in.PMID = &pmid
	study, err := store.Create(ctx, in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for _, ids := range [][2]string{{"10.1519/jsc.123", ""}, {"", "39400001"}, {"10.1/other", "39400001"}} {
		if id, err := store.FindByIdentifier(ctx, ids[0], ids[1]); err != nil || id != study.ID {
			t.Errorf("FindByIdentifier(%q, %q) = %q, %v", ids[0], ids[1], id, err)
		}
	}
	for _, ids := range [][2]string{{"10.1/other", "1"}, {"", ""}} {
		if _, err := store.FindByIdentifier(ctx, ids[0], ids[1]); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("FindByIdentifier(%q, %q): got %v, want pgx.ErrNoRows", ids[0], ids[1], err)
		}
	}
}

// setDraftState stands in for the drafting agent's claim, fail and submit.
func setDraftState(t *testing.T, pool *pgxpool.Pool, id, state, draftErr string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(),
		`UPDATE studies SET draft_state = NULLIF($2, ''), draft_error = NULLIF($3, ''), draft_attempts = 2,
		    draft_claimed_at = now()
		 WHERE id = $1`, id, state, draftErr,
	); err != nil {
		t.Fatalf("set draft_state: %v", err)
	}
}

func TestStudyStore_CreateQueuedQueuesTheDraft(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()

	queued, err := store.CreateQueued(ctx, studyInput("10.1/q", "Queued", "2024-01-01"), userID)
	if err != nil {
		t.Fatalf("CreateQueued: %v", err)
	}
	if queued.Status != db.StudyStatusDraft || queued.DraftState == nil || *queued.DraftState != db.DraftStateQueued ||
		queued.DraftError != nil {
		t.Errorf("queued study: status %q draft_state %v draft_error %v", queued.Status, queued.DraftState, queued.DraftError)
	}
	var attempts int
	var requestedBy *string
	if err := pool.QueryRow(ctx, `SELECT draft_attempts, draft_requested_by::text FROM studies WHERE id = $1`, queued.ID).
		Scan(&attempts, &requestedBy); err != nil {
		t.Fatalf("read queue columns: %v", err)
	}
	if attempts != 0 || requestedBy == nil || *requestedBy != userID {
		t.Errorf("attempts %d requested_by %v, want 0 and %s", attempts, requestedBy, userID)
	}

	plain, err := store.Create(ctx, studyInput("10.1/p", "Hand-written", "2024-01-01"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if plain.DraftState != nil {
		t.Errorf("a hand-written study is queued: draft_state %v", *plain.DraftState)
	}

	if _, err := store.CreateQueued(ctx, studyInput("10.1/q", "Again", "2024-01-01"), userID); !errors.Is(err, db.ErrDuplicateStudy) {
		t.Errorf("queue a duplicate: got %v, want ErrDuplicateStudy", err)
	}

	// Deleting the admin who asked keeps the study.
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT draft_requested_by::text FROM studies WHERE id = $1`, queued.ID).
		Scan(&requestedBy); err != nil || requestedBy != nil {
		t.Errorf("after the requester was deleted: requested_by %v, %v; want the study kept with NULL", requestedBy, err)
	}
}

func TestStudyStore_RequeueResetsTheQueue(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	study, err := store.CreateQueued(ctx, studyInput("10.1/r", "Requeue", "2024-01-01", "strength"), userID)
	if err != nil {
		t.Fatalf("CreateQueued: %v", err)
	}

	for _, state := range []string{db.DraftStateQueued, db.DraftStateDrafting} {
		setDraftState(t, pool, study.ID, state, "")
		if _, err := store.Requeue(ctx, study.ID, userID); !errors.Is(err, db.ErrDraftPending) {
			t.Errorf("requeue while %s: got %v, want ErrDraftPending", state, err)
		}
	}

	setDraftState(t, pool, study.ID, db.DraftStateFailed, "gave up after 3 attempts")
	requeued, err := store.Requeue(ctx, study.ID, userID)
	if err != nil {
		t.Fatalf("Requeue failed draft: %v", err)
	}
	if requeued.DraftState == nil || *requeued.DraftState != db.DraftStateQueued || requeued.DraftError != nil {
		t.Errorf("requeued: draft_state %v draft_error %v", requeued.DraftState, requeued.DraftError)
	}
	var attempts int
	var claimed bool
	if err := pool.QueryRow(ctx, `SELECT draft_attempts, draft_claimed_at IS NOT NULL FROM studies WHERE id = $1`, study.ID).
		Scan(&attempts, &claimed); err != nil {
		t.Fatalf("read queue columns: %v", err)
	}
	if attempts != 0 || claimed {
		t.Errorf("after requeue: attempts %d claimed %v, want 0 and false", attempts, claimed)
	}

	setDraftState(t, pool, study.ID, "", "")
	if _, err := store.Requeue(ctx, study.ID, userID); err != nil {
		t.Errorf("requeue a drafted study: %v", err)
	}

	published := publishedStudy(t, store, userID, studyInput("10.1/pub", "Published", "2024-01-01", "strength"))
	if _, err := store.Requeue(ctx, published.ID, userID); !errors.Is(err, db.ErrStudyNotDraft) {
		t.Errorf("requeue a published study: got %v, want ErrStudyNotDraft", err)
	}
	if _, err := store.Requeue(ctx, "00000000-0000-0000-0000-000000000000", userID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("requeue unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestStudyStore_PendingDraftBlocksUpdateAndPublish(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	in := studyInput("10.1/b", "Blocked", "2024-01-01", "strength")
	study, err := store.CreateQueued(ctx, in, userID)
	if err != nil {
		t.Fatalf("CreateQueued: %v", err)
	}

	for _, state := range []string{db.DraftStateQueued, db.DraftStateDrafting} {
		setDraftState(t, pool, study.ID, state, "")
		if _, err := store.Update(ctx, study.ID, in); !errors.Is(err, db.ErrDraftPending) {
			t.Errorf("update while %s: got %v, want ErrDraftPending", state, err)
		}
		if _, err := store.Publish(ctx, study.ID, userID); !errors.Is(err, db.ErrDraftPending) {
			t.Errorf("publish while %s: got %v, want ErrDraftPending", state, err)
		}
	}

	setDraftState(t, pool, study.ID, db.DraftStateFailed, "paper has no abstract")
	in.Takeaway = "Written by hand."
	updated, err := store.Update(ctx, study.ID, in)
	if err != nil {
		t.Fatalf("update a failed draft: %v", err)
	}
	if updated.Takeaway != "Written by hand." || updated.DraftState == nil || *updated.DraftState != db.DraftStateFailed {
		t.Errorf("updated: takeaway %q draft_state %v", updated.Takeaway, updated.DraftState)
	}
	published, err := store.Publish(ctx, study.ID, userID)
	if err != nil {
		t.Fatalf("publish a failed draft: %v", err)
	}
	if published.Status != db.StudyStatusPublished || published.DraftState != nil || published.DraftError != nil {
		t.Errorf("published: status %q draft_state %v draft_error %v", published.Status, published.DraftState, published.DraftError)
	}
}

// queuedStudies queues n studies, oldest first.
func queuedStudies(t *testing.T, store *db.StudyStore, userID string, n int) []string {
	t.Helper()
	ids := make([]string, n)
	for i := range ids {
		study, err := store.CreateQueued(context.Background(),
			studyInput(fmt.Sprintf("10.1/queued-%d", i), fmt.Sprintf("Queued %d", i), "2024-01-01"), userID)
		if err != nil {
			t.Fatalf("CreateQueued: %v", err)
		}
		ids[i] = study.ID
	}
	return ids
}

type queueRow struct {
	state    *string
	draftErr *string
	attempts int
	claimed  bool
}

func readQueueRow(t *testing.T, pool *pgxpool.Pool, id string) queueRow {
	t.Helper()
	var q queueRow
	if err := pool.QueryRow(context.Background(),
		`SELECT draft_state, draft_error, draft_attempts, draft_claimed_at IS NOT NULL FROM studies WHERE id = $1`, id,
	).Scan(&q.state, &q.draftErr, &q.attempts, &q.claimed); err != nil {
		t.Fatalf("read queue columns: %v", err)
	}
	return q
}

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func TestStudyStore_ClaimDraftTakesTheOldestAndSpendsAnAttempt(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	if _, err := store.ClaimDraft(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("claim an empty queue: got %v, want pgx.ErrNoRows", err)
	}
	if _, err := store.Create(ctx, studyInput("10.1/hand", "Hand-written", "2024-01-01")); err != nil {
		t.Fatalf("Create: %v", err)
	}
	ids := queuedStudies(t, store, userID, 2)

	claimed, err := store.ClaimDraft(ctx)
	if err != nil {
		t.Fatalf("ClaimDraft: %v", err)
	}
	if claimed.ID != ids[0] || deref(claimed.DraftState) != db.DraftStateDrafting {
		t.Errorf("claimed %s (%s), want the oldest, %s, drafting", claimed.ID, deref(claimed.DraftState), ids[0])
	}
	if q := readQueueRow(t, pool, ids[0]); q.attempts != 1 || !q.claimed {
		t.Errorf("after claim: attempts %d claimed %v, want 1 and true", q.attempts, q.claimed)
	}
	if next, err := store.ClaimDraft(ctx); err != nil || next.ID != ids[1] {
		t.Errorf("second claim: %v, %v; want %s", next, err, ids[1])
	}
	if _, err := store.ClaimDraft(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("claim with everything held: got %v, want pgx.ErrNoRows", err)
	}
}

func TestStudyStore_ConcurrentClaimsNeverShareAStudy(t *testing.T) {
	_, store, userID := setupStudies(t)
	const studies, claimers = 6, 12
	queuedStudies(t, store, userID, studies)

	ids := make(chan string, claimers)
	errs := make(chan error, claimers)
	var wg sync.WaitGroup
	for range claimers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			study, err := store.ClaimDraft(context.Background())
			switch {
			case err == nil:
				ids <- study.ID
			case !errors.Is(err, pgx.ErrNoRows):
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Errorf("ClaimDraft: %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Errorf("study %s claimed twice", id)
		}
		seen[id] = true
	}
	if len(seen) != studies {
		t.Errorf("%d studies claimed, want all %d", len(seen), studies)
	}
}

func TestStudyStore_ClaimDraftTakesOverAnExpiredLease(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	id := queuedStudies(t, store, userID, 1)[0]
	if _, err := store.ClaimDraft(ctx); err != nil {
		t.Fatalf("ClaimDraft: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE studies SET draft_claimed_at = now() - interval '29 minutes' WHERE id = $1`, id); err != nil {
		t.Fatalf("age claim: %v", err)
	}
	if _, err := store.ClaimDraft(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("claim under a live lease: got %v, want pgx.ErrNoRows", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE studies SET draft_claimed_at = now() - interval '31 minutes' WHERE id = $1`, id); err != nil {
		t.Fatalf("expire claim: %v", err)
	}
	reclaimed, err := store.ClaimDraft(ctx)
	if err != nil || reclaimed.ID != id {
		t.Fatalf("claim after the lease expired: %v, %v", reclaimed, err)
	}
	if q := readQueueRow(t, pool, id); q.attempts != 2 || deref(q.state) != db.DraftStateDrafting {
		t.Errorf("after takeover: attempts %d state %s, want 2 and drafting", q.attempts, deref(q.state))
	}
}

func TestStudyStore_ClaimDraftGivesUpAfterTheAttemptCap(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	ids := queuedStudies(t, store, userID, 2)
	// The oldest study's worker died on its third attempt.
	if _, err := pool.Exec(ctx,
		`UPDATE studies SET draft_state = 'drafting', draft_attempts = 3, draft_claimed_at = now() - interval '1 hour'
		 WHERE id = $1`, ids[0]); err != nil {
		t.Fatalf("exhaust attempts: %v", err)
	}
	claimed, err := store.ClaimDraft(ctx)
	if err != nil || claimed.ID != ids[1] {
		t.Fatalf("claim past an exhausted study: %v, %v; want %s", claimed, err, ids[1])
	}
	if q := readQueueRow(t, pool, ids[0]); deref(q.state) != db.DraftStateFailed ||
		deref(q.draftErr) != "gave up after 3 attempts" || q.claimed {
		t.Errorf("exhausted study: state %s error %s claimed %v", deref(q.state), deref(q.draftErr), q.claimed)
	}
}

func TestStudyStore_SubmitDraftWritesTheDraftAndLeavesTheQueue(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	id := queuedStudies(t, store, userID, 1)[0]
	n, weeks := 24, 8.0
	draft := db.AIDraft{
		StudyType: "rct", Population: "24 trained men", SampleSize: &n, DurationWeeks: &weeks,
		Takeaway: "Closer to failure built more muscle.", Details: "Two groups…", Limitations: "Small.",
		Tags: []string{"hypertrophy", "proximity_to_failure"},
	}
	if _, err := store.SubmitDraft(ctx, id, draft); !errors.Is(err, db.ErrDraftNotClaimed) {
		t.Errorf("submit while queued: got %v, want ErrDraftNotClaimed", err)
	}
	if _, err := store.ClaimDraft(ctx); err != nil {
		t.Fatalf("ClaimDraft: %v", err)
	}
	study, err := store.SubmitDraft(ctx, id, draft)
	if err != nil {
		t.Fatalf("SubmitDraft: %v", err)
	}
	if !study.AIDrafted || deref(study.StudyType) != "rct" || *study.SampleSize != 24 || study.Takeaway != draft.Takeaway ||
		fmt.Sprint(study.Tags) != "[hypertrophy proximity_to_failure]" || study.Status != db.StudyStatusDraft {
		t.Errorf("submitted study = %+v", study)
	}
	if q := readQueueRow(t, pool, id); q.state != nil || q.draftErr != nil || q.attempts != 0 || q.claimed {
		t.Errorf("queue after submit: %+v, want cleared", q)
	}
	page, err := store.List(ctx, db.StudyQuery{Q: "failure"})
	if err != nil || len(page.Studies) != 1 {
		t.Errorf("search after submit: %v, %v; want the drafted study", page, err)
	}
	if _, err := store.SubmitDraft(ctx, id, draft); !errors.Is(err, db.ErrDraftNotClaimed) {
		t.Errorf("submit twice: got %v, want ErrDraftNotClaimed", err)
	}
	if _, err := store.SubmitDraft(ctx, "00000000-0000-0000-0000-000000000000", draft); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("submit unknown id: got %v, want pgx.ErrNoRows", err)
	}
}

func TestStudyStore_FailDraftRequeuesUntilAttemptsRunOut(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	id := queuedStudies(t, store, userID, 1)[0]
	if _, err := store.FailDraft(ctx, id, "boom", false); !errors.Is(err, db.ErrDraftNotClaimed) {
		t.Errorf("fail while queued: got %v, want ErrDraftNotClaimed", err)
	}

	for attempt := 1; attempt <= db.MaxDraftAttempts; attempt++ {
		if _, err := store.ClaimDraft(ctx); err != nil {
			t.Fatalf("claim %d: %v", attempt, err)
		}
		study, err := store.FailDraft(ctx, id, fmt.Sprintf("malformed draft %d", attempt), false)
		if err != nil {
			t.Fatalf("fail %d: %v", attempt, err)
		}
		want := db.DraftStateQueued
		if attempt == db.MaxDraftAttempts {
			want = db.DraftStateFailed
		}
		if deref(study.DraftState) != want || deref(study.DraftError) != fmt.Sprintf("malformed draft %d", attempt) {
			t.Errorf("after failure %d: state %s error %s, want %s", attempt, deref(study.DraftState), deref(study.DraftError), want)
		}
		if q := readQueueRow(t, pool, id); q.claimed {
			t.Errorf("after failure %d the claim is still held", attempt)
		}
	}
	if _, err := store.ClaimDraft(ctx); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("claim a failed study: got %v, want pgx.ErrNoRows", err)
	}

	// A final failure skips the remaining attempts.
	if _, err := store.Requeue(ctx, id, userID); err != nil {
		t.Fatalf("Requeue: %v", err)
	}
	claimed, err := store.ClaimDraft(ctx)
	if err != nil || claimed.ID != id {
		t.Fatalf("ClaimDraft: %v, %v", claimed, err)
	}
	if study, err := store.FailDraft(ctx, id, "paper has no abstract", true); err != nil ||
		deref(study.DraftState) != db.DraftStateFailed {
		t.Errorf("final failure on attempt 1: %v, %v; want failed", study, err)
	}
}

func TestStudyStore_ReleaseDraftUndoesTheClaim(t *testing.T) {
	pool, store, userID := setupStudies(t)
	ctx := context.Background()
	id := queuedStudies(t, store, userID, 1)[0]
	if _, err := store.ReleaseDraft(ctx, id); !errors.Is(err, db.ErrDraftNotClaimed) {
		t.Errorf("release while queued: got %v, want ErrDraftNotClaimed", err)
	}
	if _, err := store.ClaimDraft(ctx); err != nil {
		t.Fatalf("ClaimDraft: %v", err)
	}
	released, err := store.ReleaseDraft(ctx, id)
	if err != nil {
		t.Fatalf("ReleaseDraft: %v", err)
	}
	if deref(released.DraftState) != db.DraftStateQueued {
		t.Errorf("released: state %s, want queued", deref(released.DraftState))
	}
	if q := readQueueRow(t, pool, id); q.attempts != 0 || q.claimed {
		t.Errorf("after release: attempts %d claimed %v, want 0 and false", q.attempts, q.claimed)
	}
	if again, err := store.ClaimDraft(ctx); err != nil || again.ID != id {
		t.Errorf("claim a released study: %v, %v", again, err)
	}
}
