package apierror

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type APIError struct {
	Bucket    string         `json:"bucket"`
	Code      string         `json:"code"`
	Message   string         `json:"message"`
	Details   map[string]any `json:"details,omitempty"`
	RequestID string         `json:"request_id"`
	Timestamp string         `json:"timestamp"`
}

type errorEnvelope struct {
	Error APIError `json:"error"`
}

var bucketStatus = map[string]int{
	BucketValidation: http.StatusBadRequest,
	BucketDAG:        http.StatusUnprocessableEntity,
	BucketNotFound:   http.StatusNotFound,
	BucketConflict:   http.StatusConflict,
	BucketStateError: http.StatusConflict,
	BucketExecution:  http.StatusUnprocessableEntity,
	BucketTimeout:    http.StatusRequestTimeout,
	BucketInternal:   http.StatusInternalServerError,
}

func newRequestID() string {
	return fmt.Sprintf("req-%s", uuid.New().String()[:8])
}

func Write(w http.ResponseWriter, bucket, code, message string, details map[string]any) {
	reqID := newRequestID()
	ae := APIError{
		Bucket:    bucket,
		Code:      code,
		Message:   message,
		Details:   details,
		RequestID: reqID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	status, ok := bucketStatus[bucket]
	if !ok {
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(errorEnvelope{Error: ae})
}

func WriteInternal(w http.ResponseWriter, err error) {
	reqID := newRequestID()
	log.Printf("internal error [%s]: %v", reqID, err)
	ae := APIError{
		Bucket:    BucketInternal,
		Code:      CodeUnexpected,
		Message:   fmt.Sprintf("an internal error occurred (request_id: %s)", reqID),
		RequestID: reqID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusInternalServerError)
	json.NewEncoder(w).Encode(errorEnvelope{Error: ae})
}
