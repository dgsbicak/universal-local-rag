package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"local-rag-mcp/internal/config"
)

func TestAuthenticateHTTP(t *testing.T) {
	called := false
	server := &Server{config: &config.Config{MCPAuthToken: "secret"}}
	handler := server.authenticateHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		name       string
		authorize  string
		wantStatus int
	}{
		{name: "missing token", wantStatus: http.StatusUnauthorized},
		{name: "invalid token", authorize: "Bearer wrong", wantStatus: http.StatusUnauthorized},
		{name: "valid token", authorize: "Bearer secret", wantStatus: http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			if tc.authorize != "" {
				req.Header.Set("Authorization", tc.authorize)
			}
			resp := httptest.NewRecorder()
			handler.ServeHTTP(resp, req)
			if resp.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, resp.Code)
			}
			if called != (tc.wantStatus == http.StatusNoContent) {
				t.Fatalf("downstream handler called = %t", called)
			}
		})
	}
}
