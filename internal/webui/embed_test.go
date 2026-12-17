package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedAppAndHistoryFallback(t *testing.T) {
	handler := Handler()
	for _, path := range []string{"/", "/dashboard"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d", path, rec.Code)
		}
		body, err := io.ReadAll(rec.Result().Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), "id=\"root\"") {
			t.Fatalf("%s did not serve app shell", path)
		}
	}
}
