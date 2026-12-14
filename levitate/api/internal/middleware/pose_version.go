package middleware

import (
	"net/http"

	"github.com/Spinner-Industries/levitate/levitate/api/internal/db"
)

// PoseVersionHeader asks for 3D (v2) poses (ADR 065). Apps from before v2 do
// not send it and are served each pose's v1 projection, which they can draw.
const PoseVersionHeader = "X-Pose-Version"

// PoseVersion records whether the request asked for v2 poses. Every response
// varies by the header, so a cache never hands one client's poses to another.
func PoseVersion(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", PoseVersionHeader)
		if r.Header.Get(PoseVersionHeader) == "2" {
			r = r.WithContext(db.WithPoseVersion(r.Context(), db.PoseVersion))
		}
		next.ServeHTTP(w, r)
	})
}
