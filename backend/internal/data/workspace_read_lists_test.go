package data

import "testing"

func TestReadListQueryKeepsScopeAnchorsBounded(t *testing.T) {
	for _, q := range []ReadListQuery{{BeforeID: "not-a-row"}, {Query: string([]byte{0xff})}, {Query: "bad\x00query"}} {
		if _, e := readListQuery([]ReadListQuery{q}); e == nil {
			t.Fatal("accepted invalid list boundary", q)
		}
	}
	q, e := readListQuery([]ReadListQuery{{BeforeID: "11111111-1111-4111-8111-111111111111", Query: "  原请求  "}})
	if e != nil || q.Query != "原请求" {
		t.Fatal(q, e)
	}
}
