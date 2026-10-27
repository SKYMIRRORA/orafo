package httpapi

import "net/http"

// Cookie-authenticated original URLs are stable across account switches. Every
// response must reach current authorization instead of reusing private bytes.
// ServeContent also removes Cache-Control on Range errors, so set it only when
// the final status is committed, including conditional and error responses.
type privateAssetFileWriter struct {
	http.ResponseWriter
	wrote bool
}

func (w *privateAssetFileWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.wrote = true
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.ResponseWriter.WriteHeader(status)
}

func (w *privateAssetFileWriter) Write(b []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (w *privateAssetFileWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
