package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/ugc"
)

var ugcTextFields = map[string]bool{
	"name": true, "description": true, "notes": true, "instructions": true,
	"movement_name": true, "exercise_name": true, "session_notes": true,
	"workout_name": true, "weight_hint": true, "modality": true, "goal": true,
	"title": true, "feedback": true, "flag_note": true,
	"handle": true, "display_name": true, "bio": true, "caption": true,
}

func UGCBodyMiddleware(filter *ugc.Filter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if filter == nil || (r.Method != http.MethodPost && r.Method != http.MethodPut && r.Method != http.MethodPatch) ||
				!strings.Contains(r.Header.Get("Content-Type"), "application/json") {
				next.ServeHTTP(w, r)
				return
			}
			body, err := io.ReadAll(r.Body)
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			if err != nil {
				http.Error(w, "invalid request body", http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			var value any
			if json.Unmarshal(body, &value) == nil && rejectedUGCValue(filter, value, "") {
				http.Error(w, "text contains prohibited content", http.StatusUnprocessableEntity)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func rejectedUGCValue(filter *ugc.Filter, value any, key string) bool {
	switch v := value.(type) {
	case map[string]any:
		for childKey, child := range v {
			if rejectedUGCValue(filter, child, childKey) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if rejectedUGCValue(filter, child, key) {
				return true
			}
		}
	case string:
		return ugcTextFields[key] && filter.Rejects(v)
	}
	return false
}
