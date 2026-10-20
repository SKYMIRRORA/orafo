package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func useRecordForTest(v AssetUseValues) AssetUseRecord {
	return AssetUseRecord{ID: ID(), WorkspaceID: ID(), ProjectID: ID(), AssetID: ID(), SHA256: strings.Repeat("a", 64), Size: 42, Revision: 2, Values: v, ValuesDigest: AssetUseValuesDigest(v), RegisteredBy: ID()}
}
func useHas(o AssetUseEvaluation, code, status string) bool {
	for _, f := range o.Findings {
		if f.Code == code && f.Status == status {
			return true
		}
	}
	return false
}
func TestAssetUseTypedValuesStrictEncodingAndLimits(t *testing.T) {
	v := UnknownAssetUseValues()
	raw, _ := json.Marshal(v)
	var got AssetUseValues
	if e := json.Unmarshal(raw, &got); e != nil {
		t.Fatal(e)
	}
	for name, change := range map[string]func(*AssetUseValues){"unknown-purpose": func(v *AssetUseValues) { v.Purposes.Mode = "guessed" }, "only-empty": func(v *AssetUseValues) { v.Purposes.Mode = "only" }, "duplicate-purpose": func(v *AssetUseValues) {
		v.Purposes = AssetUsePurposes{"only", []string{"internal_review", "internal_review"}}
	}, "unexpected-values": func(v *AssetUseValues) { v.Purposes.Values = []string{"public_distribution"} }, "proof-missing-content": func(v *AssetUseValues) { v.Proofs = []AssetUseProof{{ID: ID(), Title: "凭据"}} }, "duplicate-proof": func(v *AssetUseValues) {
		p := AssetUseProof{ID: ID(), Title: "材料", Text: "用户记录"}
		v.Proofs = []AssetUseProof{p, p}
	}, "too-many-proofs": func(v *AssetUseValues) {
		for i := 0; i < 11; i++ {
			v.Proofs = append(v.Proofs, AssetUseProof{ID: ID(), Title: "材料", Text: "说明"})
		}
	}, "too-long-unicode": func(v *AssetUseValues) { v.Creator = strings.Repeat("中", 301) }, "nul": func(v *AssetUseValues) { v.SourceNotes = "来源\x00后文" }, "utf8": func(v *AssetUseValues) { v.SourceNotes = string([]byte{0xff}) }, "over64KiB": func(v *AssetUseValues) {
		for i := 0; i < 10; i++ {
			v.Proofs = append(v.Proofs, AssetUseProof{ID: ID(), Title: "材料", Text: strings.Repeat("中", 4000)})
		}
	}} {
		t.Run(name, func(t *testing.T) {
			bad := UnknownAssetUseValues()
			change(&bad)
			if ValidateAssetUseValues(bad) == nil {
				t.Fatal("invalid accepted")
			}
		})
	}
	p := AssetUseProof{ID: "abcdefab-abcd-abcd-abcd-abcdefabcdef", Title: "材料", Text: "用户记录"}
	v.Proofs = []AssetUseProof{p, p}
	v.Proofs[1].ID = strings.ToUpper(p.ID)
	if ValidateAssetUseValues(v) == nil {
		t.Fatal("same UUID with different casing accepted twice")
	}
	for _, spelling := range []string{"urn:uuid:" + p.ID, strings.ReplaceAll(p.ID, "-", "")} {
		v.Proofs = []AssetUseProof{{ID: spelling, Title: "材料", Text: "说明"}}
		if ValidateAssetUseValues(v) == nil {
			t.Fatal("nonstandard UUID shape accepted")
		}
	}
	for _, bad := range []string{strings.Replace(string(raw), `"sourceName":""`, `"sourceName":null`, 1), strings.Replace(string(raw), `"sourceName":"",`, "", 1), strings.Replace(string(raw), `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), strings.Replace(string(raw), `"mode":"unspecified"`, `"mode":"unspecified","unknown":true`, 1), string(raw) + " {}"} {
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatal("bad JSON accepted", bad)
		}
	}
	valid := UnknownAssetUseValues()
	valid.Creator = strings.Repeat("中", 300)
	valid.SourceNotes = strings.Repeat("🙂", 4000)
	if ValidateAssetUseValues(valid) != nil {
		t.Fatal("unicode counted as bytes")
	}
}
func TestAssetUseURLAndExactTimeBoundaries(t *testing.T) {
	for _, u := range []string{"file:///tmp/a", "https://user:secret@example.test/a", "javascript:alert(1)", "http://", "https://example.test/a b", "https://example.test/\\x", "https://example.test/\n", "https://example.test/\x7f"} {
		v := UnknownAssetUseValues()
		v.SourceURL = u
		if ValidateAssetUseValues(v) == nil {
			t.Fatal("unsafe URL accepted", u)
		}
	}
	v := UnknownAssetUseValues()
	v.SourceURL = "https://example.test/proof?source=user"
	v.ValidFrom = "2026-09-22T00:00:00+08:00"
	v.Expiry = AssetUseExpiry{"at", "2026-09-23T00:00:00+08:00"}
	v.TimeZone = "Asia/Shanghai"
	if e := ValidateAssetUseValues(v); e != nil {
		t.Fatal(e)
	}
	a, b := AssetUseNormalizedTimes(v)
	if a != "2026-09-21T16:00:00Z" || b != "2026-09-22T16:00:00Z" {
		t.Fatal(a, b)
	}
	for _, change := range []func(*AssetUseValues){func(v *AssetUseValues) { v.TimeZone = "" }, func(v *AssetUseValues) { v.TimeZone = "Mars/Invalid" }, func(v *AssetUseValues) { v.TimeZone = "UTC" }, func(v *AssetUseValues) { v.Expiry.At = v.ValidFrom }, func(v *AssetUseValues) { v.Expiry.At = "2026-09-23" }, func(v *AssetUseValues) { v.Expiry.Mode = "none" }} {
		bad := v
		change(&bad)
		if ValidateAssetUseValues(bad) == nil {
			t.Fatal("bad time accepted")
		}
	}
	c := AssetUseContext{"unspecified", "unspecified"}
	r := useRecordForTest(v)
	start, _ := time.Parse(time.RFC3339, v.ValidFrom)
	end, _ := time.Parse(time.RFC3339, v.Expiry.At)
	if !useHas(EvaluateAssetUse(r, c, false, start.Add(-time.Nanosecond)), "not_yet_valid", "not_yet_valid") || useHas(EvaluateAssetUse(r, c, false, start), "not_yet_valid", "not_yet_valid") {
		t.Fatal("start must be inclusive")
	}
	if !useHas(EvaluateAssetUse(r, c, false, end), "expired", "expired") || useHas(EvaluateAssetUse(r, c, false, end.Add(-time.Nanosecond)), "expired", "expired") {
		t.Fatal("expiry must be exclusive")
	}
	// A fold is only accepted with an explicit offset that really occurs in that zone.
	dst := UnknownAssetUseValues()
	dst.TimeZone = "America/New_York"
	for _, s := range []string{"2026-11-01T01:30:00-04:00", "2026-11-01T01:30:00-05:00"} {
		dst.ValidFrom = s
		if ValidateAssetUseValues(dst) != nil {
			t.Fatal("explicit fold offset rejected")
		}
	}
	dst.ValidFrom = "2026-03-08T02:30:00-05:00"
	if ValidateAssetUseValues(dst) == nil {
		t.Fatal("nonexistent DST wall time accepted")
	}
	for _, bad := range []string{"0000-01-01T00:00:00Z", "2026-09-22T0:00:00Z", "2026-09-22T00:00:00,1Z", "2026-09-22T00:00:00.1234567890Z", "2026-09-22T00:00:00+24:00", "2026-09-22T00:00:00+00:60"} {
		u := UnknownAssetUseValues()
		u.TimeZone, u.ValidFrom = "UTC", bad
		if ValidateAssetUseValues(u) == nil {
			t.Fatal("noncanonical RFC3339 accepted", bad)
		}
	}
	z := UnknownAssetUseValues()
	z.TimeZone, z.ValidFrom = "UTC", "2026-01-01T00:00:00Z"
	z.Expiry = AssetUseExpiry{"at", "0001-01-01T00:00:00Z"}
	if ValidateAssetUseValues(z) == nil {
		t.Fatal("Go zero time bypassed interval ordering")
	}
}
func TestAssetUseEvaluatorDoesNotInventAuthorityOrLoseImportedRestrictions(t *testing.T) {
	v := UnknownAssetUseValues()
	r := useRecordForTest(v)
	r.RegisteredBy = ""
	r.Revision = 1
	o := EvaluateAssetUse(r, AssetUseContext{"unspecified", "unspecified"}, true, time.Now())
	if len(o.Findings) != 1 || o.Findings[0].Status != "unknown" {
		t.Fatal(o)
	}
	v.Purposes = AssetUsePurposes{"only", []string{"internal_review"}}
	v.CommercialUse = "forbidden"
	v.OriginalDistribution = "forbidden"
	v.RestrictionsText = "仅限约定范围，须核对原文"
	r = useRecordForTest(v)
	r.ImportedPending = true
	o = EvaluateAssetUse(r, AssetUseContext{"unspecified", "unspecified"}, false, time.Now())
	if !useHas(o, "purpose_missing", "context_incomplete") || !useHas(o, "commercial_missing", "context_incomplete") || useHas(o, "original_forbidden", "conflict") {
		t.Fatal(o)
	}
	o = EvaluateAssetUse(r, AssetUseContext{"public_distribution", "yes"}, true, time.Now())
	for _, check := range [][2]string{{"purpose_excluded", "conflict"}, {"commercial_forbidden", "conflict"}, {"original_forbidden", "conflict"}, {"free_text_review", "manual_review"}, {"imported_allowance_review", "manual_review"}} {
		if !useHas(o, check[0], check[1]) {
			t.Fatal("import hid condition", check, o)
		}
	}
	r.ValuesDigest = strings.Repeat("0", 64)
	if !useHas(EvaluateAssetUse(r, AssetUseContext{"internal_review", "no"}, false, time.Now()), "record_unavailable", "unavailable") {
		t.Fatal("corrupt policy passed")
	}
}

func TestAssetUseRecordEnvelopeRejectsUnknownAndMissingArchiveFields(t *testing.T) {
	r := useRecordForTest(UnknownAssetUseValues())
	r.RegisteredAt = "2026-09-22T00:00:00Z"
	r.UpdatedAt = r.RegisteredAt
	r.SourceAudit = []AssetUseSourceAudit{{SourceWorkspaceID: ID(), SourceProjectID: ID(), SourceAssetID: ID(), SourceRecordID: ID(), SourceRevision: 1, SourceSHA256: r.SHA256, SourceSize: r.Size, SourceValuesDigest: r.ValuesDigest, ArchiveSHA256: r.SHA256, ImportedBy: r.RegisteredBy, ImportedAt: r.RegisteredAt}}
	raw, _ := json.Marshal(r)
	var got AssetUseRecord
	if e := json.Unmarshal(raw, &got); e != nil {
		t.Fatal("complete record rejected", e)
	}
	for _, bad := range []string{
		strings.Replace(string(raw), `"importedPending":false`, `"importedPending":false,"futureRestrictions":{"denied":true}`, 1),
		strings.Replace(string(raw), `"sourceRevision":1`, `"sourceRevision":1,"futureScope":"restricted"`, 1),
		strings.Replace(string(raw), `,"importedPending":false`, "", 1),
		strings.Replace(string(raw), `"sourceRegisteredAt":"",`, "", 1),
	} {
		if json.Unmarshal([]byte(bad), &got) == nil {
			t.Fatal("archive silently discarded fields")
		}
	}
}
