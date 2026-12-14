package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

type CatalogSuggestionDispatcher struct {
	movementPatch     http.HandlerFunc
	exercisePatch     http.HandlerFunc
	workoutPatch      http.HandlerFunc
	familyPatch       http.HandlerFunc
	movementCreate    http.HandlerFunc
	exerciseCreate    http.HandlerFunc
	movementApprove   http.HandlerFunc
	exerciseApprove   http.HandlerFunc
	softDeleteEntity  func(string) http.HandlerFunc
	bulkDeleteEntity  func(string) http.HandlerFunc
	bulkPreviewEntity func(string) http.HandlerFunc
}

type CatalogSuggestionDispatchError struct {
	StatusCode int
	Message    string
}

func (e *CatalogSuggestionDispatchError) Error() string {
	return e.Message
}

func NewCatalogSuggestionDispatcher(
	movementPatch, exercisePatch, workoutPatch, familyPatch http.HandlerFunc,
	movementCreate, exerciseCreate http.HandlerFunc,
	movementApprove, exerciseApprove http.HandlerFunc,
	softDeleteEntity func(string) http.HandlerFunc,
	bulkDeleteEntity func(string) http.HandlerFunc,
	bulkPreviewEntity func(string) http.HandlerFunc,
) *CatalogSuggestionDispatcher {
	return &CatalogSuggestionDispatcher{
		movementPatch: movementPatch, exercisePatch: exercisePatch, workoutPatch: workoutPatch, familyPatch: familyPatch,
		movementCreate: movementCreate, exerciseCreate: exerciseCreate,
		movementApprove: movementApprove, exerciseApprove: exerciseApprove,
		softDeleteEntity: softDeleteEntity,
		bulkDeleteEntity: bulkDeleteEntity,
		bulkPreviewEntity: bulkPreviewEntity,
	}
}

func (d *CatalogSuggestionDispatcher) Dispatch(r *http.Request, suggestion db.CatalogSuggestion) error {
	if suggestion.EntityType == nil || suggestion.Operation == nil {
		return unsupportedCatalogSuggestion()
	}
	entityType := *suggestion.EntityType
	operation := *suggestion.Operation

	var handler http.HandlerFunc
	payload := suggestion.Payload
	id := ""
	if suggestion.EntityID != nil {
		id = *suggestion.EntityID
	}

	switch operation {
	case "modify":
		if id == "" {
			return invalidCatalogSuggestion("modify suggestion requires entity_id")
		}
		if emptyCatalogPayload(payload) {
			return invalidCatalogSuggestion("modify suggestion has no changes")
		}
		switch entityType {
		case "movement":
			handler = d.movementPatch
		case "exercise":
			handler = d.exercisePatch
		case "workout":
			handler = d.workoutPatch
		case "family":
			// A family relink (ADR 041): {movement_id} moves the family
			// onto a movement pattern, merging into a same-named family there.
			handler = d.familyPatch
		default:
			return unsupportedCatalogSuggestion()
		}
	case "delete":
		if id == "" {
			return invalidCatalogSuggestion("delete suggestion requires entity_id")
		}
		entity := entityType + "s"
		if entityType != "movement" && entityType != "exercise" && entityType != "workout" {
			return unsupportedCatalogSuggestion()
		}
		return d.dispatchDelete(r, entity, entityType, id, payload)
	case "approve":
		if id == "" {
			return invalidCatalogSuggestion("approve suggestion requires entity_id")
		}
		switch entityType {
		case "movement":
			handler = d.movementApprove
		case "exercise":
			handler = d.exerciseApprove
		default:
			return unsupportedCatalogSuggestion()
		}
	case "add":
		switch entityType {
		case "movement":
			handler = d.movementCreate
		case "exercise":
			handler = d.exerciseCreate
		default:
			return unsupportedCatalogSuggestion()
		}
	case "advise":
		// Advisory free text: the admin makes the change by hand in the
		// editor, so approving it only acknowledges it.
		return nil
	case "merge":
		if id == "" || suggestion.RelatedEntityID == nil || *suggestion.RelatedEntityID == "" {
			return invalidCatalogSuggestion("merge suggestion requires entity_id and related_entity_id")
		}
		if id == *suggestion.RelatedEntityID {
			return invalidCatalogSuggestion("merge winner and loser must be different")
		}
		switch entityType {
		case "movement":
			handler = d.movementPatch
		case "exercise":
			handler = d.exercisePatch
		case "workout":
			handler = d.workoutPatch
		default:
			return unsupportedCatalogSuggestion()
		}
		return d.dispatchMerge(r, suggestion, handler)
	default:
		return unsupportedCatalogSuggestion()
	}

	recorder := dispatchToHandler(r, handler, payload, id)
	if operation == "add" {
		return dispatchResponseError(recorder)
	}
	return targetResponseError(recorder, entityType, id)
}

func (d *CatalogSuggestionDispatcher) dispatchDelete(r *http.Request, entity, entityType, id string, payload json.RawMessage) error {
	var item map[string]any
	if err := json.Unmarshal(payload, &item); err != nil {
		return invalidCatalogSuggestion("delete suggestion payload must be an object")
	}

	previewPayload, _ := json.Marshal(map[string][]string{"ids": {id}})
	previewResponse := dispatchToHandler(r, d.bulkPreviewEntity(entity), previewPayload, "")
	if err := dispatchResponseError(previewResponse); err != nil {
		return err
	}
	var previews map[string]json.RawMessage
	if err := json.Unmarshal(previewResponse.body.Bytes(), &previews); err != nil || previews[id] == nil {
		return &CatalogSuggestionDispatchError{StatusCode: http.StatusConflict, Message: fmt.Sprintf("catalog delete preview failed for %s", id)}
	}

	preview := previews[id]
	item["id"] = id
	item["expected_counts"] = preview
	if entityType == "workout" {
		var counts struct {
			WorkoutLogs int `json:"workout_logs"`
		}
		if err := json.Unmarshal(preview, &counts); err != nil {
			return invalidCatalogSuggestion("invalid workout delete preview")
		}
		if counts.WorkoutLogs > 0 {
			item["confirmation"] = fmt.Sprintf("%d", counts.WorkoutLogs)
		}
	}
	if entityType != "movement" {
		if err := d.softDelete(r, entity, id); err != nil {
			return err
		}
	}

	executePayload, _ := json.Marshal([]map[string]any{item})
	executeResponse := dispatchToHandler(r, d.bulkDeleteEntity(entity), executePayload, "")
	if err := dispatchResponseError(executeResponse); err != nil {
		return err
	}
	return verifyCatalogDelete(executeResponse, id)
}

func (d *CatalogSuggestionDispatcher) dispatchMerge(r *http.Request, suggestion db.CatalogSuggestion, patch http.HandlerFunc) error {
	winnerID := *suggestion.EntityID
	loserID := *suggestion.RelatedEntityID
	entity := *suggestion.EntityType + "s"

	patchResponse := dispatchToHandler(r, patch, suggestion.Payload, winnerID)
	if err := targetResponseError(patchResponse, *suggestion.EntityType, winnerID); err != nil {
		return err
	}

	previewPayload, _ := json.Marshal(map[string][]string{"ids": {loserID}})
	previewResponse := dispatchToHandler(r, d.bulkPreviewEntity(entity), previewPayload, "")
	if err := dispatchResponseError(previewResponse); err != nil {
		return err
	}
	var previews map[string]json.RawMessage
	if err := json.Unmarshal(previewResponse.body.Bytes(), &previews); err != nil || previews[loserID] == nil {
		return &CatalogSuggestionDispatchError{StatusCode: http.StatusConflict, Message: fmt.Sprintf("catalog delete preview failed for %s", loserID)}
	}
	preview := previews[loserID]
	item := map[string]any{"id": loserID, "expected_counts": preview}
	switch *suggestion.EntityType {
	case "movement":
		var counts struct {
			Exercises struct{ Total int `json:"total"` } `json:"exercises"`
			WorkoutExercises struct{ Total int `json:"total"` } `json:"workout_exercises"`
			WorkoutExerciseAlternatives struct{ Total int `json:"total"` } `json:"workout_exercise_alternatives"`
		}
		if err := json.Unmarshal(preview, &counts); err != nil {
			return invalidCatalogSuggestion("invalid movement delete preview")
		}
		if counts.Exercises.Total+counts.WorkoutExercises.Total+counts.WorkoutExerciseAlternatives.Total > 0 {
			item["resolution"] = map[string]string{"reassign_to": winnerID}
		}
	case "workout":
		var counts struct {
			WorkoutLogs int `json:"workout_logs"`
		}
		if err := json.Unmarshal(preview, &counts); err != nil {
			return invalidCatalogSuggestion("invalid workout delete preview")
		}
		if counts.WorkoutLogs > 0 {
			item["confirmation"] = fmt.Sprintf("%d", counts.WorkoutLogs)
		}
	}
	if *suggestion.EntityType != "movement" {
		if err := d.softDelete(r, entity, loserID); err != nil {
			return err
		}
	}
	executePayload, _ := json.Marshal([]map[string]any{item})
	executeResponse := dispatchToHandler(r, d.bulkDeleteEntity(entity), executePayload, "")
	if err := dispatchResponseError(executeResponse); err != nil {
		return err
	}
	return verifyCatalogDelete(executeResponse, loserID)
}

// softDelete marks an exercise or workout deleted so the bulk delete can purge
// it (the purge only takes rows that are already soft-deleted). A 404 means the
// row is already soft-deleted — or gone, which the purge then reports — so it
// is not an error here: an admin who deleted the row by hand after the cleaner
// proposed it must still be able to approve the suggestion.
func (d *CatalogSuggestionDispatcher) softDelete(r *http.Request, entity, id string) error {
	response := dispatchToHandler(r, d.softDeleteEntity(entity), nil, id)
	if response.statusCode == http.StatusNotFound {
		return nil
	}
	return dispatchResponseError(response)
}

func dispatchToHandler(r *http.Request, handler http.HandlerFunc, payload []byte, id string) *dispatchResponseWriter {
	recorder := newDispatchResponseWriter()
	dispatchRequest := r.Clone(r.Context())
	dispatchRequest.Body = http.NoBody
	if len(payload) > 0 {
		dispatchRequest.Body = io.NopCloser(bytes.NewReader(payload))
	}
	if id != "" {
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add("id", id)
		dispatchRequest = dispatchRequest.WithContext(
			context.WithValue(dispatchRequest.Context(), chi.RouteCtxKey, routeContext),
		)
	}
	handler.ServeHTTP(recorder, dispatchRequest)
	return recorder
}

func dispatchResponseError(recorder *dispatchResponseWriter) error {
	if recorder.statusCode < http.StatusOK || recorder.statusCode >= http.StatusMultipleChoices {
		return &CatalogSuggestionDispatchError{StatusCode: recorder.statusCode, Message: strings.TrimSpace(recorder.body.String())}
	}
	return nil
}

// targetResponseError reports a 404 from the handler that updates the
// suggestion's target as the target having gone since the suggestion was
// written — merged or deleted — so the reviewer sees which row and why.
func targetResponseError(recorder *dispatchResponseWriter, entityType, id string) error {
	if recorder.statusCode == http.StatusNotFound {
		return &CatalogSuggestionDispatchError{StatusCode: http.StatusConflict, Message: fmt.Sprintf("%s %s no longer exists", entityType, id)}
	}
	return dispatchResponseError(recorder)
}

func emptyCatalogPayload(payload json.RawMessage) bool {
	if len(bytes.TrimSpace(payload)) == 0 {
		return true
	}
	var fields map[string]json.RawMessage
	return json.Unmarshal(payload, &fields) == nil && len(fields) == 0
}

func verifyCatalogDelete(recorder *dispatchResponseWriter, id string) error {
	var result struct {
		Deleted []string `json:"deleted"`
	}
	if err := json.Unmarshal(recorder.body.Bytes(), &result); err != nil || len(result.Deleted) != 1 || result.Deleted[0] != id {
		return &CatalogSuggestionDispatchError{StatusCode: http.StatusConflict, Message: fmt.Sprintf("catalog delete failed for %s", id)}
	}
	return nil
}

func unsupportedCatalogSuggestion() error {
	return &CatalogSuggestionDispatchError{StatusCode: http.StatusUnprocessableEntity, Message: "unsupported catalog suggestion operation"}
}

func invalidCatalogSuggestion(message string) error {
	return &CatalogSuggestionDispatchError{StatusCode: http.StatusBadRequest, Message: message}
}

type dispatchResponseWriter struct {
	header     http.Header
	body       bytes.Buffer
	statusCode int
}

func newDispatchResponseWriter() *dispatchResponseWriter {
	return &dispatchResponseWriter{header: http.Header{}, statusCode: http.StatusOK}
}

func (w *dispatchResponseWriter) Header() http.Header { return w.header }

func (w *dispatchResponseWriter) WriteHeader(statusCode int) { w.statusCode = statusCode }

func (w *dispatchResponseWriter) Write(body []byte) (int, error) { return w.body.Write(body) }
