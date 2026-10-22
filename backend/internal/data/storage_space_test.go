package data

import (
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestStorageCursorScopeAndInput(t *testing.T) {
	p := Principal{WorkspaceID: domain.ID(), UserID: domain.ID()}
	in, e := storageInput(StorageFilesInput{})
	if e != nil || in.Limit != 50 || in.Order != "size" || in.Media != "all" {
		t.Fatal(in, e)
	}
	c := storageCursor{Scope: storageScope(p, in), ID: domain.ID(), Name: "原件%_.png", Size: 10, CreatedAt: time.Now().UTC()}
	b, _ := json.Marshal(c)
	raw := base64.RawURLEncoding.EncodeToString(b)
	if got, e := storageDecodeCursor(raw, c.Scope); e != nil || got.ID != c.ID {
		t.Fatal(got, e)
	}
	for _, change := range []StorageFilesInput{{Order: "newest"}, {Media: "image"}, {Query: "other"}} {
		changed, _ := storageInput(change)
		if _, e = storageDecodeCursor(raw, storageScope(p, changed)); e == nil {
			t.Fatal("cross-filter cursor accepted")
		}
	}
	p.WorkspaceID = domain.ID()
	if _, e = storageDecodeCursor(raw, storageScope(p, in)); e == nil {
		t.Fatal("cross-workspace cursor accepted")
	}
	for _, bad := range []StorageFilesInput{{Limit: -1}, {Limit: 101}, {Media: "unknown"}, {Order: "unsafe"}, {Query: "a\x00b"}} {
		if _, e = storageInput(bad); e == nil {
			t.Fatal("invalid input accepted", bad)
		}
	}
}
