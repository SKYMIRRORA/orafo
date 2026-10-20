package domain

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestNarrationEditablePackageLegacyDigestAndSourceBounds(t *testing.T) {
	raw, e := os.ReadFile("testdata/narration-package-legacy-plan.json")
	if e != nil {
		t.Fatal(e)
	}
	var old NarrationPackagePlanV1
	if e = json.Unmarshal(raw, &old); e != nil {
		t.Fatal(e)
	}
	if e = ValidateNarrationPackagePlanV1(old); e != nil {
		t.Fatal("old recorded digest changed", e)
	}
	canonical, _ := json.Marshal(old)
	if strings.Contains(string(canonical), "sourceProject") {
		t.Fatal("nil wire changed")
	}
	src := NarrationPackageSourceProjectV1{SchemaVersion: 1, Path: "source.orafo.zip", SHA256: strings.Repeat("a", 64), Size: 1024, SnapshotSHA256: strings.Repeat("b", 64), AuditSHA256: strings.Repeat("c", 64)}
	now, e := AttachNarrationPackageSourceProject(old, src)
	if e != nil {
		t.Fatal(e)
	}
	if len(now.Files) != 12 || now.Digest == old.Digest || old.Manifest.SourceProject != nil || len(old.Files) != 11 {
		t.Fatal("legacy mutated")
	}
	if !reflect.DeepEqual(old.Files[:10], now.Files[:10]) {
		t.Fatal("actual original eleven-file content changed")
	}
	for name, change := range map[string]func(*NarrationPackageSourceProjectV1){"path": func(v *NarrationPackageSourceProjectV1) { v.Path = "../other.zip" }, "zero": func(v *NarrationPackageSourceProjectV1) { v.Size = 0 }, "too_big": func(v *NarrationPackageSourceProjectV1) { v.Size = (100 << 20) + 1 }, "snapshot_hash": func(v *NarrationPackageSourceProjectV1) { v.SnapshotSHA256 = "bad" }, "audit_hash": func(v *NarrationPackageSourceProjectV1) { v.AuditSHA256 = "" }, "schema": func(v *NarrationPackageSourceProjectV1) { v.SchemaVersion = 2 }} {
		t.Run(name, func(t *testing.T) {
			x := src
			change(&x)
			if _, e := AttachNarrationPackageSourceProject(old, x); e == nil {
				t.Fatal("invalid source accepted")
			}
		})
	}
	if _, e := AttachNarrationPackageSourceProject(now, src); e == nil {
		t.Fatal("duplicate source")
	}
}
