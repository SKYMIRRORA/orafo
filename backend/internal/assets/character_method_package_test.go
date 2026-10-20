package assets

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"orafo/internal/domain"
)

type characterPackageMemoryReader struct{ *bytes.Reader }

func (characterPackageMemoryReader) Close() error { return nil }
func characterPackageFixture(t *testing.T) (domain.CharacterMethodViewPlanV1, domain.CharacterMethodPackageManifestV1, map[string][]byte) {
	t.Helper()
	id := func(n int) string { return fmt.Sprintf("eeeeeeee-eeee-4eee-8eee-%012d", n) }
	originals := map[string][]byte{}
	pin := func(n int) domain.CharacterMethodImagePinV1 {
		im := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
		im.Set(n, n, color.RGBA{uint8(n), 125, 220, 255})
		var b bytes.Buffer
		if e := png.Encode(&b, im); e != nil {
			t.Fatal(e)
		}
		sum := sha256.Sum256(b.Bytes())
		p := domain.CharacterMethodImagePinV1{EntityID: id(5), TakeID: id(100 + n), TakeRevision: 1, AssetID: id(200 + n), SHA256: hex.EncodeToString(sum[:]), Size: int64(b.Len()), MIMEType: "image/png", Width: 1024, Height: 1024}
		originals[p.AssetID] = b.Bytes()
		return p
	}
	body := domain.DetailBody{SchemaVersion: 1, Name: "明确合成身份", SourceNature: "creative", SourceNote: "包字节测试固定虚构设定", Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: "左眉疤痕", Knowledge: "known"}, "bodyDescription": {Value: "身形修长", Knowledge: "known"}, "identityDescription": {Knowledge: "unknown"}}}
	source := domain.CharacterMethodSourceV1{SchemaVersion: 1, Kind: "character-method-source", Scope: domain.CharacterMethodScopeV1{WorkspaceID: id(1), ProjectID: id(2), BranchID: id(3), ActorID: id(4)}, Character: domain.CharacterMethodEntityV1{ID: id(5), Revision: 1, Type: "character", Title: "合成角色"}, Description: "包导出合成描述", SourceNature: "creative", Identity: &domain.CharacterMethodIdentityV1{DocumentID: id(6), VersionID: id(7), VersionNumber: 1, DecisionID: id(8), DecisionNumber: 1, Decision: "confirmed", ContentHash: domain.DetailContentHash("identity", body, domain.Row{}), Body: body}}
	digest, e := domain.CharacterMethodSourceDigest(source)
	if e != nil {
		t.Fatal(e)
	}
	direction := domain.CharacterMethodDirectionV1{ID: id(9), Title: "合成写实", Instructions: "保留原身份与实际方向"}
	r := domain.CharacterMethodViewPlanRequestV1{SchemaVersion: 1, InvocationID: id(10), SourceDigest: digest, Direction: domain.CharacterMethodDirectionPinV1{Direction: direction, SourceDigest: digest, IdentityVersionID: id(7), IdentityContentHash: source.Identity.ContentHash, Candidate: pin(1), SelectionID: id(11), SelectedBy: id(4)}, Directions: []domain.CharacterMethodDirectionV1{direction}, Size: "1024x1024", Budget: domain.CharacterMethodBudgetV1{MaxProviderOperations: 6, MaxImages: 6, MaxOutputTokens: 0, MaxLocalOperations: 64, MaxDurationSeconds: 3600}}
	for _, s := range []struct{ key, kind, view string }{{"front", "turnaround", "front"}, {"side", "turnaround", "side"}, {"back", "turnaround", "back"}, {"smile", "expression", ""}, {"walking", "pose", ""}} {
		r.Slots = append(r.Slots, domain.CharacterMethodViewSlotV1{Key: s.key, Kind: s.kind, View: s.view, Title: s.key, Intent: "对应视角或动作", ProtectedTraits: "保留左眉疤痕与身体比例"})
	}
	p, e := domain.CompileCharacterMethodViewPlanV1(source, r)
	if e != nil {
		t.Fatal(e)
	}
	cs := []domain.CharacterMethodCandidateV1{}
	rs := []domain.CharacterMethodReviewV1{}
	for i, s := range p.Slots {
		c := domain.CharacterMethodCandidateV1{InvocationID: r.InvocationID, SlotID: s.ID, Generation: 1, OperationID: id(300 + i), PlanDigest: p.Digest, SourceDigest: digest, BaselineSHA256: r.Direction.Candidate.SHA256, Image: pin(10 + i)}
		review := domain.CharacterMethodReviewV1{ID: id(400 + i), ReviewerID: id(4), Candidate: c, IdentityVersionID: id(7), IdentityContentHash: source.Identity.ContentHash, ComparedBaseline: r.Direction.Candidate, Decision: "accepted"}
		for _, key := range domain.CharacterMethodCheckKeysV1() {
			check := domain.CharacterMethodHumanCheckV1{Key: key, Visibility: "visible", State: "pass", Reason: "对照原图与固定基准进行了人工检查"}
			if key == "identity.identityDescription" {
				check.Visibility = "undeclared"
				check.State = "not_applicable"
				check.Reason = "身份背景未设定，保留原未知内容"
			}
			review.Checks = append(review.Checks, check)
		}
		cs = append(cs, c)
		rs = append(rs, review)
	}
	m, e := domain.CompileCharacterMethodPackageV1(p, "角色固定包", "1.0.0", cs, rs)
	if e != nil {
		t.Fatal(e)
	}
	return p, m, originals
}
func characterPackageOpener(raw map[string][]byte) characterPackageOpen {
	return func(ctx context.Context, p domain.CharacterMethodImagePinV1) (io.ReadSeekCloser, error) {
		return characterPackageMemoryReader{bytes.NewReader(raw[p.AssetID])}, nil
	}
}

func TestCharacterMethodPackageArchiveContainsVerifiedOriginalsAndHumanEvidence(t *testing.T) {
	p, m, raw := characterPackageFixture(t)
	var out, again bytes.Buffer
	files, e := writeCharacterMethodPackage(context.Background(), &out, p, m, characterPackageOpener(raw), MaxUpload)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = writeCharacterMethodPackage(context.Background(), &again, p, m, characterPackageOpener(raw), MaxUpload); e != nil || !bytes.Equal(out.Bytes(), again.Bytes()) {
		t.Fatal("fixed archive not reproducible", e)
	}
	z, e := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if e != nil {
		t.Fatal(e)
	}
	byName := map[string][]byte{}
	for _, file := range z.File {
		if file.Method != zip.Store || strings.Contains(file.Name, "..") || strings.HasPrefix(file.Name, "/") {
			t.Fatal("unsafe or transcoded original archive entry")
		}
		f, e := file.Open()
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(f)
		f.Close()
		if e != nil {
			t.Fatal(e)
		}
		if _, ok := byName[file.Name]; ok {
			t.Fatal("duplicate archive filename")
		}
		byName[file.Name] = b
	}
	for _, file := range files {
		if !bytes.Equal(byName[file.Path], raw[file.Pin.AssetID]) {
			t.Fatal("original bytes changed", file.Path)
		}
	}
	var saved domain.CharacterMethodPackageManifestV1
	if e = json.Unmarshal(byName["manifest.json"], &saved); e != nil || saved.Digest != m.Digest || len(saved.Entries) != 5 {
		t.Fatal("actual fixed manifest missing", e)
	}
	if !bytes.Contains(byName["settings/identity.json"], []byte(`"knowledge": "unknown"`)) || !bytes.Contains(byName["README.txt"], []byte("逐图人工检查")) {
		t.Fatal("unknown identity or human quality evidence lost")
	}
}

func TestCharacterMethodPackageRejectsCorruptOriginalMissingReviewAndSizeDrift(t *testing.T) {
	for _, change := range []func(*domain.CharacterMethodViewPlanV1, *domain.CharacterMethodPackageManifestV1, map[string][]byte){func(p *domain.CharacterMethodViewPlanV1, m *domain.CharacterMethodPackageManifestV1, raw map[string][]byte) {
		raw[m.Entries[0].Candidate.Image.AssetID] = []byte("corrupted synthetic original")
	}, func(p *domain.CharacterMethodViewPlanV1, m *domain.CharacterMethodPackageManifestV1, raw map[string][]byte) {
		m.Entries[0].Review.Decision = "rejected"
	}, func(p *domain.CharacterMethodViewPlanV1, m *domain.CharacterMethodPackageManifestV1, raw map[string][]byte) {
		m.Entries[0].Path = "../escape.png"
	}, func(p *domain.CharacterMethodViewPlanV1, m *domain.CharacterMethodPackageManifestV1, raw map[string][]byte) {
		raw[m.Entries[0].Candidate.Image.AssetID] = raw[m.Baseline.Candidate.AssetID]
	}, func(p *domain.CharacterMethodViewPlanV1, m *domain.CharacterMethodPackageManifestV1, raw map[string][]byte) {
		im := image.NewRGBA(image.Rect(0, 0, 32, 48))
		var b bytes.Buffer
		png.Encode(&b, im)
		raw[m.Baseline.Candidate.AssetID] = b.Bytes()
	}} {
		p, m, raw := characterPackageFixture(t)
		change(&p, &m, raw)
		var out bytes.Buffer
		if _, e := writeCharacterMethodPackage(context.Background(), &out, p, m, characterPackageOpener(raw), MaxUpload); e == nil {
			t.Fatal("corrupt or unreviewed package staged")
		}
	}
}

func TestCharacterMethodPackageHonorsCancellationAndActualArchiveCap(t *testing.T) {
	p, m, raw := characterPackageFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	calls := 0
	if _, e := writeCharacterMethodPackage(ctx, &out, p, m, func(ctx context.Context, p domain.CharacterMethodImagePinV1) (io.ReadSeekCloser, error) {
		calls++
		return characterPackageOpener(raw)(ctx, p)
	}, MaxUpload); e != context.Canceled || calls != 0 {
		t.Fatal("cancelled package read originals", e, calls)
	}
	var sourceBytes int64
	for _, f := range characterPackageFiles(m) {
		sourceBytes += f.Pin.Size
	}
	out.Reset()
	if _, e := writeCharacterMethodPackage(context.Background(), &out, p, m, characterPackageOpener(raw), sourceBytes+1); e == nil {
		t.Fatal("archive metadata overhead bypassed output cap")
	}
}
