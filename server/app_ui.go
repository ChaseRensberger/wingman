package server

import (
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	web "github.com/chaserensberger/wingman/app/web"
)

var appRevision = func() string {
	worker, _ := web.Assets.ReadFile(web.Root + "/sw.js")
	return fmt.Sprintf("%x", sha256.Sum256(worker))
}()

func serveApp(w http.ResponseWriter, r *http.Request) {
	legacy := strings.HasPrefix(r.URL.Path, "/console/")
	_, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	section, _, _ := strings.Cut(name, "/")
	switch section {
	case "", "sessions", "agents", "providers", "tools", "settings", "clients", "plugins", "projects", "appearance", "mcp":
		name = "index.html"
	}
	if !fs.ValidPath(name) || strings.HasSuffix(name, ".gz") || strings.HasPrefix(name, "legacy-") {
		http.NotFound(w, r)
		return
	}
	file := web.Root + "/" + name
	if legacy && web.Root == "dist" && (name == "index.html" || name == "manifest.json") {
		file = web.Root + "/legacy-" + name
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Vary", "Accept-Encoding")
	if _, err := fs.Stat(web.Assets, file+".gz"); err == nil {
		compressed := false
		for encoding := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
			if strings.TrimSpace(encoding) == "gzip" {
				compressed = true
				break
			}
		}
		if strings.HasSuffix(name, ".wasm") {
			w.Header().Set("Content-Type", "application/wasm")
			if !compressed {
				f, err := web.Assets.Open(file + ".gz")
				if err != nil {
					http.NotFound(w, r)
					return
				}
				defer f.Close()
				reader, err := gzip.NewReader(f)
				if err != nil {
					http.Error(w, "Invalid app bundle", 500)
					return
				}
				defer reader.Close()
				if r.Method != http.MethodHead {
					_, _ = io.Copy(w, reader)
				}
				return
			}
		} else {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		if compressed {
			w.Header().Set("Content-Encoding", "gzip")
			file += ".gz"
		}
	}
	data, err := web.Assets.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer data.Close()
	if content, ok := data.(io.ReadSeeker); ok {
		if web.Root == "dist" {
			w.Header().Set("ETag", fmt.Sprintf(`"%s-%x"`, appRevision, file))
		}
		http.ServeContent(w, r, name, time.Time{}, content)
		return
	}
	http.NotFound(w, r)
}
