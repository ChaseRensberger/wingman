//go:build webdist

package server

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedRuneApp(t *testing.T) {
	s := New(Config{Password: "secret"})
	t.Cleanup(func() { _ = s.Close(t.Context()) })
	for _, base := range []string{"/app/", "/console/"} {
		for _, test := range []struct{ path, encoding, kind, contains string }{
			{"sessions/new?project=example", "", "text/html", base + "start.js"},
			{"index.html", "", "text/html", base + "manifest.json"},
			{"app.js", "gzip", "javascript", "WebAssembly"},
			{"app_bg.wasm", "gzip", "application/wasm", "\x00asm"},
			{"highlights.wasm", "gzip;q=0", "application/wasm", "\x00asm"},
			{"sw.js", "", "javascript", "wingman"},
		} {
			path := base + test.path
			req := httptest.NewRequest(http.MethodGet, path, nil)
			response := httptest.NewRecorder()
			s.ServeHTTP(response, req)
			if response.Code != 401 {
				t.Fatalf("%s: unauthenticated status %d", path, response.Code)
			}
			req.SetBasicAuth("wingman", "secret")
			req.Header.Set("Accept-Encoding", test.encoding)
			response = httptest.NewRecorder()
			s.ServeHTTP(response, req)
			if response.Code != 200 || !strings.Contains(response.Header().Get("Content-Type"), test.kind) || (response.Header().Get("Content-Encoding") == "gzip") != (test.encoding == "gzip") {
				t.Fatalf("%s: status %d headers %v", path, response.Code, response.Header())
			}
			var reader io.Reader = response.Body
			if test.encoding == "gzip" {
				gz, err := gzip.NewReader(reader)
				if err != nil {
					t.Fatal(err)
				}
				reader = gz
			}
			body, err := io.ReadAll(io.LimitReader(reader, 1<<20))
			if err != nil || !strings.Contains(string(body), test.contains) {
				t.Fatalf("%s: missing %q: %v", path, test.contains, err)
			}
		}
	}
}
