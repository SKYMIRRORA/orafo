package main

import "testing"

func TestRenderV3RequiresUniqueExplicitRequestIdentity(t *testing.T) {
	good := `{"id":"fixed","schemaVersion":3,"branchId":"branch","expectedPlanDigest":"digest"}`
	if !uniqueRenderV3Request([]byte(good)) {
		t.Fatal("valid scalar request rejected")
	}
	for _, raw := range []string{`{"id":"a","id":"b","schemaVersion":3,"branchId":"b","expectedPlanDigest":"d"}`, `{"id":"a","ID":"b","schemaVersion":3,"branchId":"b","expectedPlanDigest":"d"}`, `{"schemaVersion":3,"branchId":"b","expectedPlanDigest":"d"}`, `{"id":"a","schemaVersion":3,"branchId":"b","expectedPlanDigest":null}`, `{"id":"a","schemaVersion":3,"branchId":"b","expectedPlanDigest":{}}`, good + `{}`} {
		if uniqueRenderV3Request([]byte(raw)) {
			t.Fatal("ambiguous request accepted", raw)
		}
	}
}
