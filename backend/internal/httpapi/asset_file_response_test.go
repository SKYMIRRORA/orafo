package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Inspect the committed response snapshot, not the mutable Header map. In
// particular, ServeContent clears Cache-Control before committing 416 errors.
func TestPrivateAssetFileCommittedHeadersPreserveOriginalHTTPBehavior(t *testing.T) {
	content := []byte("private original bytes")
	const etag = `"verified-original"`
	for _, tc := range []struct {
		name, method, rangeHeader, ifNoneMatch, ifRange string
		status, size                                    int
	}{
		{"full", "GET", "", "", "", 200, len(content)},
		{"head", "HEAD", "", "", "", 200, 0},
		{"range", "GET", "bytes=0-6", "", "", 206, 7},
		{"same_if_range", "GET", "bytes=0-6", "", etag, 206, 7},
		{"stale_if_range", "GET", "bytes=0-6", "", `"old-original"`, 200, len(content)},
		{"not_modified", "GET", "", etag, "", 304, 0},
		{"invalid_range", "GET", "bytes=999999-", "", "", 416, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/private-original", nil)
			req.Header.Set("Range", tc.rangeHeader)
			req.Header.Set("If-None-Match", tc.ifNoneMatch)
			req.Header.Set("If-Range", tc.ifRange)
			recorder := httptest.NewRecorder()
			writer := &privateAssetFileWriter{ResponseWriter: recorder}
			writer.Header().Set("Cache-Control", "private, max-age=3600")
			writer.Header().Set("ETag", etag)
			http.ServeContent(writer, req, "original.bin", time.Unix(1, 0), bytes.NewReader(content))
			response := recorder.Result()
			defer response.Body.Close()
			if response.StatusCode != tc.status || tc.size >= 0 && recorder.Body.Len() != tc.size {
				t.Fatalf("committed status/bytes = %d/%d, want %d/%d", response.StatusCode, recorder.Body.Len(), tc.status, tc.size)
			}
			if response.Header.Get("Cache-Control") != "private, no-store" || response.Header.Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("committed private response lacks non-caching policy", response.Header)
			}
			if tc.status != http.StatusRequestedRangeNotSatisfiable && response.Header.Get("ETag") != etag {
				t.Fatal("original byte identity changed", response.Header)
			}
			if tc.status == http.StatusPartialContent && !bytes.Equal(recorder.Body.Bytes(), content[:7]) {
				t.Fatal("range did not retain exact original bytes")
			}
		})
	}
}
