package domain

import (
	"strings"
	"testing"
)

func TestProjectListNormalize(t *testing.T) {
	v, e := NormalizeProjectListQuery(ProjectListQuery{Q: "  100%_\\中文  "})
	if e != nil || v.Status != "all" || v.Kind != "all" || v.Sort != "updated" || v.Limit != 50 || v.Q != "100%_\\中文" {
		t.Fatal(v, e)
	}
	for _, q := range []ProjectListQuery{{Status: "unknown"}, {Kind: "image"}, {Sort: "deadline"}, {Limit: -1}, {Limit: 101}, {Q: strings.Repeat("中", 201)}, {Q: "line\n"}, {Q: string([]byte{0xff})}} {
		if _, e := NormalizeProjectListQuery(q); e == nil {
			t.Fatal("accepted invalid query", q)
		}
	}
}
