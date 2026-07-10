package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCORSAllowsGenerationIdempotencyAndResumeHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(CORS("https://workspace.example"))
	router.OPTIONS("/api/contents/generation-runs", func(c *gin.Context) {})

	req := httptest.NewRequest(http.MethodOptions, "/api/contents/generation-runs", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	allowed := rec.Header().Get("Access-Control-Allow-Headers")
	for _, header := range []string{"Idempotency-Key", "Last-Event-ID"} {
		if !strings.Contains(allowed, header) {
			t.Fatalf("allowed headers %q do not include %s", allowed, header)
		}
	}
}
