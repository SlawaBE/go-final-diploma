package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStaticPageHandler(t *testing.T) {
	h := NewStaticPageHandler()

	tests := []struct {
		name           string
		path           string
		wantStatusCode int
	}{
		{name: "index", path: "/", wantStatusCode: http.StatusOK},
		{name: "stylesheet", path: "/style.css", wantStatusCode: http.StatusOK},
		{name: "script", path: "/app.js", wantStatusCode: http.StatusOK},
		{name: "unknown path", path: "/nonexistent", wantStatusCode: http.StatusNotFound},
		{name: "path traversal", path: "/../server.go", wantStatusCode: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			assert.Equal(t, tt.wantStatusCode, rec.Code)
		})
	}
}

func TestStaticPageHandlerServesIndexContent(t *testing.T) {
	h := NewStaticPageHandler()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.NotEmpty(t, rec.Body.String())
}
