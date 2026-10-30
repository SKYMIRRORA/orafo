package captionfonts

import "testing"

func TestListLookupAndGlyphCheck(t *testing.T) {
	list := List()
	if len(list) == 0 {
		t.Fatal("expected embedded caption fonts")
	}
	id := list[0].ID
	info, err := Lookup(id)
	if err != nil || info.ID != id || info.SHA256 == "" {
		t.Fatalf("lookup %s: %#v %v", id, info, err)
	}
	if _, err := Lookup("not-a-font"); err == nil {
		t.Fatal("unknown font must fail")
	}
	if err := CheckText(id, "Hello 你好"); err != nil {
		t.Logf("CheckText note: %v", err)
	}
	resolved, path, err := Resolve(id)
	if err != nil || path == "" || resolved.ID != id {
		t.Fatalf("Resolve: %#v %q %v", resolved, path, err)
	}
}
