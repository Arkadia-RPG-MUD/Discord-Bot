package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteDiagnosticRequiresOptInAndApplicationError(t *testing.T) {
	for _, tc := range []struct {
		status int
		mode   string
		want   bool
	}{
		{400, "json-v1", true}, {409, "json-v1", true},
		{400, "", false}, {409, "other", false},
		{401, "json-v1", false}, {403, "json-v1", false},
		{404, "json-v1", false}, {500, "json-v1", false},
	} {
		r := httptest.NewRequest("POST", "/api/v1/command", nil)
		r.Header.Set("X-Arkadia-Errors", tc.mode)
		w := httptest.NewRecorder()
		if got := WriteDiagnostic(w, r, tc.status, "example", "precise error"); got != tc.want {
			t.Fatalf("status %d mode %q: got %v", tc.status, tc.mode, got)
		}
		if !tc.want {
			if w.Body.Len() != 0 {
				t.Fatal("unexpected response for non-negotiated error")
			}
			continue
		}
		var d struct {
			Error string `json:"error"`
			Code string `json:"code"`
			HTTPStatus int `json:"http_status"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Code != "example" || d.Error != "precise error" || d.HTTPStatus != tc.status {
			t.Fatal("invalid diagnostic response", w.Code, w.Body)
		}
	}
}
