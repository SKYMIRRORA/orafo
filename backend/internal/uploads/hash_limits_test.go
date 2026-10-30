package uploads

import (
	"strings"
	"testing"
)

func TestValidHashAndChunkSize(t *testing.T) {
	if ChunkSize != 8*1024*1024 {
		t.Fatalf("ChunkSize=%d", ChunkSize)
	}
	ok := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if !validHash(ok) {
		t.Fatal("expected valid sha256 hex")
	}
	if validHash(strings.ToUpper(ok)) {
		t.Fatal("uppercase hex must be rejected")
	}
	if validHash("abc") || validHash("") {
		t.Fatal("short/empty must fail")
	}
	limits := Limits()
	for _, kind := range []string{"image", "audio", "video", "text", "brand-svg"} {
		if limits[kind] <= 0 {
			t.Fatalf("limit missing for %s", kind)
		}
	}
}

func TestOutputIDsDeterministic(t *testing.T) {
	a1, t1 := OutputIDs("ws", "proj", "op")
	a2, t2 := OutputIDs("ws", "proj", "op")
	if a1 == "" || t1 == "" || a1 != a2 || t1 != t2 {
		t.Fatalf("output ids unstable %s/%s vs %s/%s", a1, t1, a2, t2)
	}
	a3, _ := OutputIDs("ws", "proj", "other")
	if a3 == a1 {
		t.Fatal("different operation must change asset id")
	}
}
