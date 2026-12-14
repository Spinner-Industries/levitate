package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/go-chi/chi/v5"
)

func TestCatalogSuggestionDispatcherRoutesOperations(t *testing.T) {
	tests := []struct {
		name       string
		entityType string
		operation  string
		wantCall   string
		wantEntity string
	}{
		{name: "modify movement", entityType: "movement", operation: "modify", wantCall: "movement_patch"},
		{name: "modify exercise", entityType: "exercise", operation: "modify", wantCall: "exercise_patch"},
		{name: "modify workout", entityType: "workout", operation: "modify", wantCall: "workout_patch"},
		{name: "modify family", entityType: "family", operation: "modify", wantCall: "family_patch"},
		{name: "delete movement", entityType: "movement", operation: "delete", wantCall: "delete", wantEntity: "movements"},
		{name: "delete exercise", entityType: "exercise", operation: "delete", wantCall: "delete", wantEntity: "exercises"},
		{name: "delete workout", entityType: "workout", operation: "delete", wantCall: "delete", wantEntity: "workouts"},
		{name: "approve movement", entityType: "movement", operation: "approve", wantCall: "movement_approve"},
		{name: "approve exercise", entityType: "exercise", operation: "approve", wantCall: "exercise_approve"},
		{name: "add movement", entityType: "movement", operation: "add", wantCall: "movement_create"},
		{name: "add exercise", entityType: "exercise", operation: "add", wantCall: "exercise_create"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called := ""
			entity := ""
			var receivedID string
			var receivedBody map[string]any
			handler := func(name string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					called = name
					receivedID = chi.URLParam(r, "id")
					_ = json.NewDecoder(r.Body).Decode(&receivedBody)
					w.WriteHeader(http.StatusOK)
				}
			}
			dispatcher := NewCatalogSuggestionDispatcher(
				handler("movement_patch"), handler("exercise_patch"), handler("workout_patch"), handler("family_patch"),
				handler("movement_create"), handler("exercise_create"),
				handler("movement_approve"), handler("exercise_approve"),
				func(string) http.HandlerFunc { return handler("soft_delete") },
				func(value string) http.HandlerFunc {
					return func(w http.ResponseWriter, r *http.Request) {
						called = "delete"
						entity = value
						var items []map[string]any
						_ = json.NewDecoder(r.Body).Decode(&items)
						if len(items) == 1 {
							receivedID, _ = items[0]["id"].(string)
							receivedBody = items[0]
						}
						_ = json.NewEncoder(w).Encode(map[string]any{"deleted": []string{receivedID}, "failures": map[string]any{}})
					}
				},
				func(string) http.HandlerFunc {
					return func(w http.ResponseWriter, r *http.Request) {
						var request struct {
							IDs []string `json:"ids"`
						}
						_ = json.NewDecoder(r.Body).Decode(&request)
						if len(request.IDs) == 1 {
							_ = json.NewEncoder(w).Encode(map[string]any{request.IDs[0]: map[string]any{}})
						}
					}
				},
			)
			entityType := test.entityType
			operation := test.operation
			entityID := "00000000-0000-0000-0000-000000000010"
			suggestion := db.CatalogSuggestion{
				EntityType: &entityType,
				Operation:  &operation,
				EntityID:   &entityID,
				Payload:    json.RawMessage(`{"name":"updated"}`),
			}
			req := httptest.NewRequest(http.MethodPut, "/", nil)

			if err := dispatcher.Dispatch(req, suggestion); err != nil {
				t.Fatalf("Dispatch: %v", err)
			}
			if called != test.wantCall {
				t.Errorf("called %q, want %q", called, test.wantCall)
			}
			if entity != test.wantEntity {
				t.Errorf("delete entity %q, want %q", entity, test.wantEntity)
			}
			if test.operation != "add" && receivedID != entityID {
				t.Errorf("entity id %q, want %q", receivedID, entityID)
			}
			if test.operation != "approve" && receivedBody["name"] != "updated" {
				t.Errorf("payload: got %#v", receivedBody)
			}
		})
	}
}

func TestCatalogSuggestionDispatcherDeletePreviewsBeforeExecuting(t *testing.T) {
	entityID := "00000000-0000-0000-0000-000000000010"
	calls := []string{}
	preview := func(entity string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, "preview:"+entity)
			_ = json.NewEncoder(w).Encode(map[string]any{entityID: map[string]any{"workout_logs": 2}})
		}
	}
	execute := func(entity string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, "delete:"+entity)
			var items []map[string]any
			_ = json.NewDecoder(r.Body).Decode(&items)
			if len(items) != 1 || items[0]["id"] != entityID {
				t.Fatalf("delete items: got %#v", items)
			}
			counts, ok := items[0]["expected_counts"].(map[string]any)
			if !ok || counts["workout_logs"] != float64(2) {
				t.Errorf("expected counts: got %#v", items[0]["expected_counts"])
			}
			if items[0]["confirmation"] != "2" {
				t.Errorf("confirmation: got %#v", items[0]["confirmation"])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": []string{entityID}, "failures": map[string]any{}})
		}
	}
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	softDelete := func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, "soft-delete:"+chi.URLParam(r, "id"))
			w.WriteHeader(http.StatusOK)
		}
	}
	dispatcher := NewCatalogSuggestionDispatcher(ok, ok, ok, ok, ok, ok, ok, ok, softDelete, execute, preview)
	operation := "delete"
	entityType := "workout"
	err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
		EntityType: &entityType, Operation: &operation, EntityID: &entityID, Payload: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("Dispatch delete: %v", err)
	}
	wantCalls := []string{"preview:workouts", "soft-delete:" + entityID, "delete:workouts"}
	if len(calls) != len(wantCalls) || calls[0] != wantCalls[0] || calls[1] != wantCalls[1] {
		t.Errorf("calls: got %#v, want %#v", calls, wantCalls)
	}
}

// The cleaner can propose deleting a row that an admin then soft-deletes by
// hand. Approving the suggestion must still purge it rather than stop at the
// soft delete's 404.
func TestCatalogSuggestionDispatcherDeletesAlreadySoftDeletedRow(t *testing.T) {
	entityID := "00000000-0000-0000-0000-000000000010"
	purged := false
	preview := func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{entityID: map[string]any{"workout_logs": 0}})
		}
	}
	execute := func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			purged = true
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": []string{entityID}, "failures": map[string]any{}})
		}
	}
	alreadyDeleted := func(string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "not found", http.StatusNotFound) }
	}
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	dispatcher := NewCatalogSuggestionDispatcher(ok, ok, ok, ok, ok, ok, ok, ok, alreadyDeleted, execute, preview)
	operation := "delete"
	entityType := "workout"
	err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
		EntityType: &entityType, Operation: &operation, EntityID: &entityID, Payload: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatalf("Dispatch delete of soft-deleted row: %v", err)
	}
	if !purged {
		t.Error("bulk delete was not called")
	}
}

func TestCatalogSuggestionDispatcherRejectsUnsupportedAndFailedDispatches(t *testing.T) {
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	failing := func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "not found", http.StatusNotFound) }
	dispatcher := NewCatalogSuggestionDispatcher(ok, ok, ok, ok, ok, ok, failing, ok, func(string) http.HandlerFunc { return ok }, func(string) http.HandlerFunc { return ok }, func(string) http.HandlerFunc { return ok })
	entityID := "00000000-0000-0000-0000-000000000010"

	tests := []struct {
		entityType string
		operation  string
	}{
		{entityType: "movement", operation: "merge"},
		{entityType: "workout", operation: "add"},
		{entityType: "workout", operation: "approve"},
		{entityType: "unknown", operation: "modify"},
		{entityType: "movement", operation: "approve"},
	}
	for _, test := range tests {
		t.Run(test.entityType+"_"+test.operation, func(t *testing.T) {
			entityType := test.entityType
			operation := test.operation
			err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
				EntityType: &entityType,
				Operation:  &operation,
				EntityID:   &entityID,
				Payload:    json.RawMessage(`{}`),
			})
			if err == nil {
				t.Fatal("expected dispatch error")
			}
		})
	}
}

func TestCatalogSuggestionDispatcherMergeUpdatesWinnerThenDeletesLoser(t *testing.T) {
	tests := []struct {
		entityType string
		preview    string
		assertItem func(*testing.T, map[string]any, string)
	}{
		{
			entityType: "movement",
			preview:    `{"exercises":{"total":1},"workout_exercises":{"total":0},"workout_exercise_alternatives":{"total":0}}`,
			assertItem: func(t *testing.T, item map[string]any, winnerID string) {
				t.Helper()
				resolution, ok := item["resolution"].(map[string]any)
				if !ok || resolution["reassign_to"] != winnerID {
					t.Errorf("movement resolution: got %#v", item["resolution"])
				}
			},
		},
		{
			entityType: "movement",
			preview:    `{"exercises":{"total":0},"workout_exercises":{"total":0},"workout_exercise_alternatives":{"total":0}}`,
			assertItem: func(t *testing.T, item map[string]any, _ string) {
				t.Helper()
				if _, ok := item["resolution"]; ok {
					t.Errorf("unexpected movement resolution: %#v", item["resolution"])
				}
			},
		},
		{entityType: "exercise", preview: `{"workout_exercise_name_matches":0}`, assertItem: func(*testing.T, map[string]any, string) {}},
		{
			entityType: "workout",
			preview:    `{"workout_logs":2}`,
			assertItem: func(t *testing.T, item map[string]any, _ string) {
				t.Helper()
				if item["confirmation"] != "2" {
					t.Errorf("workout confirmation: got %#v", item["confirmation"])
				}
			},
		},
		{
			entityType: "workout",
			preview:    `{"workout_logs":0}`,
			assertItem: func(t *testing.T, item map[string]any, _ string) {
				t.Helper()
				if _, ok := item["confirmation"]; ok {
					t.Errorf("unexpected workout confirmation: %#v", item["confirmation"])
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.entityType, func(t *testing.T) {
			calls := []string{}
			winnerID := "00000000-0000-0000-0000-000000000010"
			loserID := "00000000-0000-0000-0000-000000000020"
			patch := func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, "patch:"+chi.URLParam(r, "id"))
				var payload map[string]any
				_ = json.NewDecoder(r.Body).Decode(&payload)
				if payload["name"] != "Resolved Name" {
					t.Errorf("patch payload: got %#v", payload)
				}
				w.WriteHeader(http.StatusOK)
			}
			preview := func(entity string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					calls = append(calls, "preview:"+entity)
					_ = json.NewEncoder(w).Encode(map[string]json.RawMessage{loserID: json.RawMessage(test.preview)})
				}
			}
			softDelete := func(string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					calls = append(calls, "soft-delete:"+chi.URLParam(r, "id"))
					w.WriteHeader(http.StatusOK)
				}
			}
			execute := func(entity string) http.HandlerFunc {
				return func(w http.ResponseWriter, r *http.Request) {
					calls = append(calls, "delete:"+entity)
					var items []map[string]any
					_ = json.NewDecoder(r.Body).Decode(&items)
					if len(items) != 1 || items[0]["id"] != loserID {
						t.Fatalf("delete items: got %#v", items)
					}
					if _, ok := items[0]["expected_counts"]; !ok {
						t.Errorf("delete item missing expected_counts: %#v", items[0])
					}
					test.assertItem(t, items[0], winnerID)
					_ = json.NewEncoder(w).Encode(map[string]any{"deleted": []string{loserID}, "failures": map[string]any{}})
				}
			}
			dispatcher := NewCatalogSuggestionDispatcher(
				patch, patch, patch, patch, patch, patch, patch, patch, softDelete, execute, preview,
			)
			operation := "merge"
			entityType := test.entityType
			err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
				EntityType:      &entityType,
				Operation:       &operation,
				EntityID:        &winnerID,
				RelatedEntityID: &loserID,
				Payload:         json.RawMessage(`{"name":"Resolved Name"}`),
			})
			if err != nil {
				t.Fatalf("Dispatch merge: %v", err)
			}
			wantCalls := []string{"patch:" + winnerID, "preview:" + entityType + "s"}
			if entityType != "movement" {
				wantCalls = append(wantCalls, "soft-delete:"+loserID)
			}
			wantCalls = append(wantCalls, "delete:"+entityType+"s")
			if len(calls) != len(wantCalls) {
				t.Fatalf("calls: got %#v, want %#v", calls, wantCalls)
			}
			for i := range calls {
				if calls[i] != wantCalls[i] {
					t.Errorf("calls: got %#v, want %#v", calls, wantCalls)
				}
			}
		})
	}
}

func TestCatalogSuggestionDispatcherMergeStopsWhenWinnerUpdateFails(t *testing.T) {
	patch := func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "invalid winner", http.StatusBadRequest) }
	deleteCalled := false
	bulk := func(string) http.HandlerFunc {
		return func(http.ResponseWriter, *http.Request) { deleteCalled = true }
	}
	dispatcher := NewCatalogSuggestionDispatcher(patch, patch, patch, patch, patch, patch, patch, patch, bulk, bulk, bulk)
	operation := "merge"
	entityType := "movement"
	winnerID := "00000000-0000-0000-0000-000000000010"
	loserID := "00000000-0000-0000-0000-000000000020"
	err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
		EntityType: &entityType, Operation: &operation, EntityID: &winnerID,
		RelatedEntityID: &loserID, Payload: json.RawMessage(`{}`),
	})
	if err == nil {
		t.Fatal("expected winner update error")
	}
	if deleteCalled {
		t.Fatal("loser delete called after winner update failed")
	}
}

func TestCatalogSuggestionDispatcherRejectsEmptyModify(t *testing.T) {
	called := false
	patch := func(w http.ResponseWriter, _ *http.Request) { called = true }
	ok := func(w http.ResponseWriter, _ *http.Request) {}
	dispatcher := NewCatalogSuggestionDispatcher(patch, patch, patch, patch, ok, ok, ok, ok, func(string) http.HandlerFunc { return ok }, func(string) http.HandlerFunc { return ok }, func(string) http.HandlerFunc { return ok })
	entityType := "exercise"
	operation := "modify"
	entityID := "00000000-0000-0000-0000-000000000010"

	for _, payload := range []string{`{}`, `null`, ``} {
		t.Run(payload, func(t *testing.T) {
			err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
				EntityType: &entityType,
				Operation:  &operation,
				EntityID:   &entityID,
				Payload:    json.RawMessage(payload),
			})
			var dispatchError *CatalogSuggestionDispatchError
			if !errors.As(err, &dispatchError) || dispatchError.StatusCode != http.StatusBadRequest || dispatchError.Message != "modify suggestion has no changes" {
				t.Fatalf("Dispatch: got %v, want 400 no changes", err)
			}
			if called {
				t.Error("patch handler was called for an empty modify")
			}
		})
	}
}

func TestCatalogSuggestionDispatcherReportsMissingTarget(t *testing.T) {
	missing := func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "not found", http.StatusNotFound) }
	ok := func(w http.ResponseWriter, _ *http.Request) {}
	dispatcher := NewCatalogSuggestionDispatcher(missing, missing, missing, missing, ok, ok, missing, missing, func(string) http.HandlerFunc { return ok }, func(string) http.HandlerFunc { return ok }, func(string) http.HandlerFunc { return ok })
	entityID := "00000000-0000-0000-0000-000000000010"
	relatedID := "00000000-0000-0000-0000-000000000011"

	for _, operation := range []string{"modify", "approve", "merge"} {
		t.Run(operation, func(t *testing.T) {
			entityType := "exercise"
			operation := operation
			err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
				EntityType:      &entityType,
				Operation:       &operation,
				EntityID:        &entityID,
				RelatedEntityID: &relatedID,
				Payload:         json.RawMessage(`{"is_bilateral":true}`),
			})
			var dispatchError *CatalogSuggestionDispatchError
			if !errors.As(err, &dispatchError) || dispatchError.StatusCode != http.StatusConflict || dispatchError.Message != "exercise "+entityID+" no longer exists" {
				t.Fatalf("Dispatch: got %v, want 409 exercise no longer exists", err)
			}
		})
	}
}

// An advise suggestion is advisory free text: approving it acknowledges it and
// must never reach a PATCH (or any other) handler.
func TestCatalogSuggestionDispatcherAdviseDispatchesNothing(t *testing.T) {
	called := ""
	handler := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			called = name
			w.WriteHeader(http.StatusOK)
		}
	}
	entityHandler := func(name string) func(string) http.HandlerFunc {
		return func(string) http.HandlerFunc { return handler(name) }
	}
	dispatcher := NewCatalogSuggestionDispatcher(
		handler("movement_patch"), handler("exercise_patch"), handler("workout_patch"), handler("family_patch"),
		handler("movement_create"), handler("exercise_create"),
		handler("movement_approve"), handler("exercise_approve"),
		entityHandler("soft_delete"), entityHandler("bulk_delete"), entityHandler("bulk_preview"),
	)
	entityID := "00000000-0000-0000-0000-000000000010"
	operation := "advise"
	for _, entityType := range []string{"movement", "exercise", "workout"} {
		entityType := entityType
		err := dispatcher.Dispatch(httptest.NewRequest(http.MethodPut, "/", nil), db.CatalogSuggestion{
			EntityType: &entityType,
			Operation:  &operation,
			EntityID:   &entityID,
			Payload:    json.RawMessage(`{"field":"notes","current":"Old","proposed":"New"}`),
		})
		if err != nil {
			t.Errorf("advise %s: got %v, want nil", entityType, err)
		}
		if called != "" {
			t.Errorf("advise %s dispatched to %s, want nothing", entityType, called)
		}
	}
}
