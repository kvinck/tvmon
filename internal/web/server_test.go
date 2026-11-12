package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPAHandler(t *testing.T) {
	app := fstest.MapFS{
		"index.html":    {Data: []byte("<html>app</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	h := spaHandler(app)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	// Reloading a client-side route must load the app, not a 404.
	for _, route := range []string{"/", "/scan", "/stations/539000000"} {
		rec := get(route)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "app</html>") {
			t.Errorf("%s: got %d %q, want index.html", route, rec.Code, rec.Body.String())
		}
	}
	if rec := get("/assets/app.js"); rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Errorf("asset: got %d %q", rec.Code, rec.Body.String())
	}
	// An unknown API path must not be answered with the app's HTML.
	if rec := get("/api/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("/api/nope: got %d, want 404", rec.Code)
	}
}
