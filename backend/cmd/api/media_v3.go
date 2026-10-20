package main

import (
	"bytes"
	"encoding/json"
	"io"
)

// The V3 request has only scalar fields. Reject duplicate names rather than
// letting a later schema/id/digest silently replace an earlier declaration.
func uniqueRenderV3Request(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	open, e := d.Token()
	if e != nil || open != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	allowed := map[string]bool{"id": true, "schemaVersion": true, "branchId": true, "expectedPlanDigest": true, "mode": true, "width": true, "height": true}
	for d.More() {
		token, e := d.Token()
		key, ok := token.(string)
		if e != nil || !ok || seen[key] || !allowed[key] {
			return false
		}
		seen[key] = true
		value, e := d.Token()
		if e != nil || value == nil {
			return false
		}
		if _, nested := value.(json.Delim); nested {
			return false
		}
	}
	close, e := d.Token()
	if e != nil || close != json.Delim('}') {
		return false
	}
	_, e = d.Token()
	return e == io.EOF && seen["id"] && seen["schemaVersion"] && seen["branchId"] && seen["expectedPlanDigest"]
}
