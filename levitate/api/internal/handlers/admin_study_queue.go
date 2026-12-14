package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
	"github.com/Spinner-Industries/levitate/levitate/api/internal/science"
)

// The draft-queue worker endpoints (ADR 046). The catalog-cleaner's science
// worker claims a queued study, drafts it with Claude, and submits, fails or
// releases it. Only a study a worker holds (draft_state 'drafting') accepts
// any of the three.

// maxDraftErrorLen bounds a worker's failure message.
const maxDraftErrorLen = 2000

// claimedPaper is a paper with its abstract, for the drafting agent alone.
// The abstract is fetched at claim time and never stored.
type claimedPaper struct {
	science.Paper
	Abstract string `json:"abstract"`
}

// fetchPaperForDrafting fetches the paper behind a study, abstract included.
func (h *AdminStudyHandler) fetchPaperForDrafting(ctx context.Context, s *db.Study) (*science.Paper, error) {
	id := ""
	if s.PMID != nil {
		id = *s.PMID
	} else if s.DOI != nil {
		id = *s.DOI
	}
	ctx, cancel := context.WithTimeout(ctx, scienceRequestTimeout)
	defer cancel()
	return h.source.PaperForDrafting(ctx, id)
}

// ClaimDraft hands the oldest claimable study to a worker, with its paper's
// abstract and the draft tool schema, or answers 204 when the queue is empty.
// A paper with no abstract fails at once, since a retry would fetch the same
// nothing, and the claim moves on. Any other fetch error spends the attempt
// and is a 502.
func (h *AdminStudyHandler) ClaimDraft(w http.ResponseWriter, r *http.Request) {
	for {
		study, err := h.store.ClaimDraft(r.Context())
		if errors.Is(err, pgx.ErrNoRows) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if err != nil {
			writeStudyStoreError(w, r, err)
			return
		}
		paper, err := h.fetchPaperForDrafting(r.Context(), study)
		if errors.Is(err, science.ErrNoAbstract) {
			if _, err := h.store.FailDraft(r.Context(), study.ID, "paper has no abstract", true); err != nil {
				writeStudyStoreError(w, r, err)
				return
			}
			continue
		}
		if err != nil {
			if _, failErr := h.store.FailDraft(r.Context(), study.ID, "fetching the paper failed: "+err.Error(), false); failErr != nil {
				writeStudyStoreError(w, r, failErr)
				return
			}
			http.Error(w, "fetching the paper failed: "+err.Error(), http.StatusBadGateway)
			return
		}
		writeStudyJSON(w, http.StatusOK, map[string]any{
			"study":       study,
			"paper":       claimedPaper{Paper: *paper, Abstract: paper.Abstract},
			"tool_schema": science.DraftSchema(),
		})
		return
	}
}

// SubmitDraft writes a worker's draft onto the study it holds. A draft the
// draft schema's rules reject is a 422.
func (h *AdminStudyHandler) SubmitDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	var d science.Draft
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		http.Error(w, "invalid draft: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err := d.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	study, err := h.store.SubmitDraft(r.Context(), id, db.AIDraft{
		StudyType: d.StudyType, Population: d.Population, SampleSize: d.SampleSize, DurationWeeks: d.DurationWeeks,
		Takeaway: d.Takeaway, Details: d.Details, Limitations: d.Limitations, Tags: d.Tags,
	})
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}

// FailDraft records a worker's failure ({"error"}) on the study it holds,
// queueing it again while it has attempts left.
func (h *AdminStudyHandler) FailDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	var req struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	message := strings.TrimSpace(req.Error)
	if message == "" {
		http.Error(w, "error is required", http.StatusBadRequest)
		return
	}
	if len(message) > maxDraftErrorLen {
		message = strings.ToValidUTF8(message[:maxDraftErrorLen], "")
	}
	study, err := h.store.FailDraft(r.Context(), id, message, false)
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}

// ReleaseDraft hands a claimed study back untried, for a worker that cannot
// draft at all right now (a rejected or rate-limited credential).
func (h *AdminStudyHandler) ReleaseDraft(w http.ResponseWriter, r *http.Request) {
	id, ok := studyID(w, r)
	if !ok {
		return
	}
	study, err := h.store.ReleaseDraft(r.Context(), id)
	if err != nil {
		writeStudyStoreError(w, r, err)
		return
	}
	writeStudyJSON(w, http.StatusOK, study)
}
