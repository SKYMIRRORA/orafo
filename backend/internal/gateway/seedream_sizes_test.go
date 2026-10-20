package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestSeedreamAcceptsEveryProjectRatio(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	if os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") != "true" {
		t.Fatal("loopback Seedream requires ORAFO_ALLOW_HTTP_PROVIDER=true")
	}
	for _, size := range []string{"1536x864", "864x1536", "1024x1024", "1152x864", "864x1152", "1024x1280", "1536x656"} {
		t.Run(size, func(t *testing.T) {
			var width, height int
			if _, err := fmt.Sscanf(size, "%dx%d", &width, &height); err != nil || width < 1 || height < 1 {
				t.Fatal(size)
			}
			output := solidPNG(t, width, height)
			var gotSize string
			var calls int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				gotSize, _ = body["size"].(string)
				_ = json.NewEncoder(w).Encode(map[string]any{"model": SeedreamEditModel, "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
			}))
			defer server.Close()
			g := seedreamTestGateway(server.URL)
			g.ImageEditAllowHTTP = os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true"
			request := referenceSeedreamRequest(t, g, 0)
			request.Size = size
			result, err := g.Generate(context.Background(), request)
			if err != nil || calls != 1 || gotSize != size || len(result.Artifacts) != 1 || result.Artifacts[0].Provenance["size"] != size {
				t.Fatalf("size %s calls=%d got=%s err=%v provenance=%v", size, calls, gotSize, err, provenanceSize(result))
			}
		})
	}
}

func solidPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func provenanceSize(result Result) any {
	if len(result.Artifacts) == 0 {
		return nil
	}
	return result.Artifacts[0].Provenance["size"]
}
