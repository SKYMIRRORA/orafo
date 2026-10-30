package orphans

import "testing"

func TestDetectOrphansSortedDeduped(t *testing.T) {
	got := Detect(
		[]string{"a/1", "a/2", "", "a/1"},
		[]string{"a/2", "b/9", "a/3", "b/9", ""},
	)
	if len(got) != 2 || got[0].Key != "a/3" || got[1].Key != "b/9" {
		t.Fatalf("got %#v", got)
	}
	if len(Detect([]string{"x"}, []string{"x"})) != 0 {
		t.Fatal("indexed key reported orphan")
	}
}
