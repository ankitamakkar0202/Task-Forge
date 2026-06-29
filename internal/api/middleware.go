package api

import (
	"bytes"
	"net/http"

	"github.com/ankitamakkar0202/TaskForge/internal/apierror"
	"github.com/ankitamakkar0202/TaskForge/internal/store"
)

// responseRecorder captures the status code and body written by a handler
// so the idempotency middleware can cache the response.
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       bytes.Buffer
}

func newResponseRecorder(w http.ResponseWriter) *responseRecorder {
	return &responseRecorder{ResponseWriter: w, statusCode: http.StatusOK}
}

func (r *responseRecorder) WriteHeader(code int) {
	r.statusCode = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	r.body.Write(b)
	return r.ResponseWriter.Write(b)
}

// idempotencyMiddleware enforces idempotency on POST requests using the
// Idempotency-Key header. Same key + same endpoint → cached response replayed.
// Same key + different endpoint → 409 IDEMPOTENCY_CONFLICT.
func idempotencyMiddleware(idempStore *store.IdempotencyStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}

			key := r.Header.Get("Idempotency-Key")
			if key == "" {
				apierror.Write(w, apierror.BucketValidation, apierror.CodeMissingField,
					"'Idempotency-Key' header is required for POST requests",
					map[string]any{"header": "Idempotency-Key"})
				return
			}

			endpoint := r.Method + " " + r.URL.Path

			if record, found := idempStore.Get(key, endpoint); found {
				if record.Endpoint != endpoint {
					apierror.Write(w, apierror.BucketConflict, apierror.CodeIdempotencyConflict,
						"idempotency key was previously used for a different endpoint",
						map[string]any{"original_endpoint": record.Endpoint, "current_endpoint": endpoint})
					return
				}
				// Replay the cached response
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Idempotency-Replayed", "true")
				w.WriteHeader(record.StatusCode)
				w.Write(record.ResponseBody)
				return
			}

			// Record the response for future replays
			rec := newResponseRecorder(w)
			next.ServeHTTP(rec, r)
			idempStore.Set(key, endpoint, rec.statusCode, rec.body.Bytes())
		})
	}
}
