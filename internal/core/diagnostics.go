package core

import (
	"encoding/json"
	"net/http"
)

// WriteDiagnostic preserves application error details for clients (Mudlet)
// whose HTTP error event does not expose a response body. It is an opt-in
// application-level response for validation/conflict errors AFTER authorization.
// Authentication, authorization, missing routes and transport failures retain
// their original HTTP statuses. Non-opt-in clients are unaffected.
func WriteDiagnostic(w http.ResponseWriter, r *http.Request, status int, code, message string) bool {
	if r.Header.Get("X-Arkadia-Errors") != "json-v1" || (status != http.StatusBadRequest && status != http.StatusConflict) {
		return false
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": message, "code": code, "http_status": status,
	})
	return true
}
