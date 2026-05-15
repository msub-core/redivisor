// Package webui serves the redivisor dashboard's compiled bundle.
//
// The Vite build writes its output to ./dist (sibling of this file)
// and Go embeds it at compile time, so the redivisor binary stays a
// single self-contained artifact. When the dist tree is empty (e.g.
// developers running `go build` before `pnpm build`), the handler
// gracefully reports that the bundle has not been built yet so the
// API surface is still usable.
package webui

import (
	"embed"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// indexPath is the SPA entry document. Every "page" route that doesn't
// match a real file falls back to this for client-side routing.
const indexPath = "index.html"

// Handler returns the chi-mountable static asset handler.
//
//   - Files that exist on disk (assets/*, favicon.svg, ...) are served
//     directly with their Content-Type derived by the stdlib.
//   - Unknown paths fall back to index.html so React Router can pick
//     up the route on the client.
//   - When dist/index.html is missing (e.g. `pnpm build` hasn't run),
//     callers get a 503 with a clear message instead of a confusing
//     404.
func Handler() http.Handler {
	root, err := fs.Sub(distFS, "dist")
	if err != nil {
		// Unreachable: the directory is statically embedded.
		panic(err)
	}

	fileServer := http.FileServer(http.FS(root))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Defensive: only GET/HEAD make sense for static assets.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		clean := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		if clean == "." {
			clean = indexPath
		}

		if exists(root, clean) {
			// Direct hit. Hand off to http.FileServer so range / cond
			// requests / Content-Type sniffing all work.
			fileServer.ServeHTTP(w, r)
			return
		}

		// SPA fallback.
		serveIndex(w, r, root)
	})
}

// HasBundle reports whether a real bundle (index.html) is embedded.
// Useful for /readyz wiring or operator-facing diagnostics.
func HasBundle() bool {
	root, err := fs.Sub(distFS, "dist")
	if err != nil {
		return false
	}
	return exists(root, indexPath)
}

func exists(root fs.FS, name string) bool {
	f, err := root.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return !info.IsDir()
}

func serveIndex(w http.ResponseWriter, r *http.Request, root fs.FS) {
	body, err := readFile(root, indexPath)
	if err != nil {
		// The bundle hasn't been built. Surface a clear message so the
		// developer knows what to do.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "redivisor: dashboard bundle is missing. Run `pnpm --dir web build` and rebuild the binary.\n")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// SPA index should never be cached aggressively; assets under
	// /assets/* carry hashes and are safe to cache for a long time.
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
	_ = r // r is unused beyond method validation, but kept for handler symmetry
}

func readFile(root fs.FS, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// ErrBundleMissing is exported for tests / callers that want to assert
// on the "not built yet" condition.
var ErrBundleMissing = errors.New("webui: dashboard bundle is missing")
