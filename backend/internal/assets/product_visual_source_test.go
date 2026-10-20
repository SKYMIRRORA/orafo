package assets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/captionfonts"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type productVisualFixture struct {
	s        *data.Store
	p        data.Principal
	pr       domain.Project
	a        *Service
	entity   string
	original domain.Asset
	take     domain.Take
	raw      []byte
}

func newProductVisualFixture(t *testing.T) *productVisualFixture {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL for isolated real PostgreSQL")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, url)
	if e != nil {
		t.Fatal(e)
	}
	schema := "product_visual_" + strings.ReplaceAll(domain.ID(), "-", "")
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &data.Store{Pool: pool}
	if e = s.Migrate(ctx, "../../migrations"); e != nil {
		t.Fatal(e)
	}
	session, e := s.Setup(ctx, "product-visual-test", "only-local-test-password")
	if e != nil {
		t.Fatal(e)
	}
	pr, e := s.CreateProject(ctx, session.Principal, "商品来源真实测试", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	f := &productVisualFixture{s: s, p: session.Principal, pr: pr}
	f.a = &Service{Store: s, Root: t.TempDir()}
	f.entity = domain.ID()
	f.command(t, "entity.create", domain.Row{"id": f.entity, "type": "product", "title": "原商品 <>&", "content": "PRIVATE_PRODUCT_BODY_SENTINEL"}, nil)
	img := image.NewNRGBA(image.Rect(0, 0, 18, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 18; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 10), uint8(y * 10), 90, 255})
		}
	}
	var raw bytes.Buffer
	if e = png.Encode(&raw, img); e != nil {
		t.Fatal(e)
	}
	f.raw = raw.Bytes()
	f.original, f.take, e = f.a.Register(ctx, f.p, f.pr.ID, f.entity, "original.png", "image/png", bytes.NewReader(f.raw))
	if e != nil {
		t.Fatal(e)
	}
	return f
}
func (f *productVisualFixture) command(t *testing.T, kind string, payload domain.Row, revs map[string]int64) domain.Result {
	t.Helper()
	b, _ := json.Marshal(payload)
	c := domain.Command{CommandID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: f.p.WorkspaceID, ProjectID: f.pr.ID, BranchID: f.pr.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{f.entity}}, ExpectedRevisions: revs, Payload: b, CorrelationID: domain.ID()}
	proof := map[string]string{}
	if f.original.ID != "" {
		proof[f.original.ID] = f.original.SHA256
	}
	r, e := f.s.ExecuteBrand(context.Background(), f.p, c, proof)
	if e != nil {
		t.Fatalf("%s: %v", kind, e)
	}
	return r
}
func (f *productVisualFixture) revision(t *testing.T, table, id string) int64 {
	t.Helper()
	var rev int64
	if e := f.s.Pool.QueryRow(context.Background(), "SELECT revision FROM "+table+" WHERE id=$1", id).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	return rev
}
func (f *productVisualFixture) detail(t *testing.T, kind string, confirm bool) domain.ProductVisualDetailV1 {
	t.Helper()
	id := domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", kind) {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	if kind == "identity" {
		fields["capacity"] = domain.DetailValue{Knowledge: "known", Value: "350 mL"}
	}
	body := domain.DetailBody{SchemaVersion: 1, Name: kind, Fields: fields, SourceNature: "recorded", SourceNote: "作者逐项来源说明，非机器认证", SourceTakeID: f.take.ID}
	f.command(t, "entityDetails.save", domain.Row{"id": id, "entityId": f.entity, "kind": kind, "body": body}, nil)
	var version, hash string
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT v.id::text,v.content_hash FROM entity_detail_versions v JOIN entity_detail_documents d ON d.draft_version_id=v.id WHERE d.id=$1`, id).Scan(&version, &hash); e != nil {
		t.Fatal(e)
	}
	if confirm {
		f.command(t, "entityDetails.confirm", domain.Row{"id": id, "versionId": version}, map[string]int64{id: f.revision(t, "entity_detail_documents", id)})
	}
	return domain.ProductVisualDetailV1{DocumentID: id, VersionID: version, ContentHash: hash}
}
func (f *productVisualFixture) selection(t *testing.T, identity domain.ProductVisualDetailV1) domain.ProductVisualSourceSelectionV1 {
	return domain.ProductVisualSourceSelectionV1{SchemaVersion: 1, BranchID: f.pr.BranchID, Product: domain.ProductVisualEntityV1{EntityID: f.entity, Revision: f.revision(t, "creative_entities", f.entity)}, Identity: identity, Original: domain.ProductVisualOriginalV1{TakeID: f.take.ID, TakeRevision: f.revision(t, "takes", f.take.ID), AssetID: f.original.ID, SHA256: f.original.SHA256}}
}
func productVisualErr(e error) string {
	var de *domain.Error
	if errors.As(e, &de) {
		return de.Code
	}
	return ""
}
func productVisualWire(t *testing.T, name string, v any) {
	t.Helper()
	dir := os.Getenv("ORAFO_PRODUCT_VISUAL_WIRE_DIR")
	if dir == "" {
		return
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	file, e := os.OpenFile(filepath.Join(dir, name+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	if _, e = file.Write(append(raw, '\n')); e != nil {
		t.Fatal(e)
	}
}
func TestProductVisualPGRealSourcePlanAndWithdrawal(t *testing.T) {
	f := newProductVisualFixture(t)
	ctx := context.Background()
	identity := f.detail(t, "identity", false)
	sel := f.selection(t, identity)
	if _, e := f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, f.a.VerifyProductVisualAsset); productVisualErr(e) != "product_visual_source_changed" {
		t.Fatal("unconfirmed accepted", e)
	}
	f.command(t, "entityDetails.confirm", domain.Row{"id": identity.DocumentID, "versionId": identity.VersionID}, map[string]int64{identity.DocumentID: f.revision(t, "entity_detail_documents", identity.DocumentID)})
	variant := f.detail(t, "productVariant", true)
	sel = f.selection(t, identity)
	sel.Variant = &variant
	var before int
	if e := f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM commands").Scan(&before); e != nil {
		t.Fatal(e)
	}
	source, e := f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, f.a.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	if len(source.Facts) != 8 || source.Original.HasTransparency || source.Original.Width != 18 {
		t.Fatal("source not actual")
	}
	productVisualWire(t, "actual-source-preview", source)
	input := domain.ProductVisualInputV1{SchemaVersion: 1, Source: sel, Purpose: "主图", Directions: []domain.ProductVisualDirectionV1{}, Outputs: []string{"square", "portrait", "landscape"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "contain", Protection: []string{"shape", "packaging-text"}}, Copy: []domain.ProductVisualCopyV1{{ID: domain.ID(), Text: "350 mL", Nature: "fact", FactKeys: []string{"identity.capacity"}}}, Budget: domain.ProductVisualBudgetV1{MaxRedoImages: 2, MaxDurationSeconds: 900}}
	for i := 0; i < 4; i++ {
		input.Directions = append(input.Directions, domain.ProductVisualDirectionV1{ID: domain.ID(), Title: "方向", Background: "空白浅墙", BackgroundLighting: "背景侧光"})
	}
	plan, e := f.s.PreviewProductVisualPlan(ctx, f.p, f.pr.ID, input, f.a.VerifyProductVisualAsset)
	if e != nil || plan.Cost.MaxImages != 6 || plan.ExecutionReady {
		t.Fatal("plan", e)
	}
	for _, d := range plan.Directions {
		if strings.Contains(d.Prompt, "PRIVATE_PRODUCT_BODY_SENTINEL") || strings.Contains(d.Prompt, "350 mL") {
			t.Fatal("product/copy leaked into background prompt")
		}
	}
	productVisualWire(t, "actual-plan-preview", plan)
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); e != nil {
		t.Fatal(e)
	}
	var after int
	f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM commands").Scan(&after)
	if after != before {
		t.Fatal("preview wrote commands")
	}
	other := domain.ID()
	f.command(t, "entity.create", domain.Row{"id": other, "type": "product", "title": "U2"}, nil)
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); e != nil {
		t.Fatal("unrelated U2 invalidated U1", e)
	}
	f.command(t, "entityDetails.withdraw", domain.Row{"id": identity.DocumentID, "versionId": identity.VersionID, "reason": "原容量有误"}, map[string]int64{identity.DocumentID: f.revision(t, "entity_detail_documents", identity.DocumentID)})
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); productVisualErr(e) != "product_visual_source_changed" {
		t.Fatal("withdrawn still valid", e)
	}
	productVisualWire(t, "actual-withdrawn-error", domain.Row{"code": productVisualErr(e), "message": e.Error(), "oldSourceDigest": source.Digest})
}
func TestProductVisualPGBrandOldRevisionSurvivesNewPin(t *testing.T) {
	f := newProductVisualFixture(t)
	ctx := context.Background()
	identity := f.detail(t, "identity", true)
	sel := f.selection(t, identity)
	kit, rid, pinID := domain.ID(), domain.ID(), domain.ID()
	body := domain.BrandDocument{Version: 1, Logos: []domain.BrandLogo{}, Colors: []domain.BrandColor{{ID: domain.ID(), Name: "背景绿", Hex: "#225544"}}, Fonts: []domain.BrandFont{}, Prohibited: []domain.BrandRule{}, Tone: "固定旧版本"}
	font, e := captionfonts.Lookup("noto-sans-sc-v1")
	if e != nil {
		t.Fatal(e)
	}
	body.Fonts = []domain.BrandFont{{ID: domain.ID(), Role: "body", Family: font.Family, SourceURL: font.Source, LicenseNote: font.License, FontID: font.ID, SHA256: font.SHA256}}
	body.Logos = []domain.BrandLogo{{ID: domain.ID(), Name: "测试原图Logo", Purpose: "primary", MinimumWidth: 8, Original: domain.BrandAssetRef{AssetID: f.original.ID, ProjectID: f.pr.ID, SHA256: f.original.SHA256, MIME: "image/png", Bytes: int64(len(f.raw)), Width: 18, Height: 12}}}
	f.command(t, "brandKit.create", domain.Row{"id": kit, "name": "测试品牌", "document": body}, nil)
	f.command(t, "brandKit.publish", domain.Row{"id": kit, "revisionId": rid, "bodyHash": domain.BrandHash(body), "note": "原版"}, map[string]int64{kit: 1})
	impact, e := f.s.BrandImpact(ctx, f.p, f.pr.ID, f.pr.BranchID, kit, rid)
	if e != nil {
		t.Fatal(e)
	}
	f.command(t, "brandKit.pin", domain.Row{"id": pinID, "kitId": kit, "revisionId": rid, "impactDigest": impact["digest"]}, nil)
	sel.Brand = &domain.ProductVisualBrandV1{PinID: pinID, PinRevision: 1, KitID: kit, RevisionID: rid, RevisionHash: domain.BrandHash(body)}
	source, e := f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, f.a.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	body.Tone = "明确新版本，不应覆盖旧引用"
	next := domain.ID()
	f.command(t, "brandKit.save", domain.Row{"id": kit, "name": "测试品牌", "document": body}, map[string]int64{kit: 2})
	f.command(t, "brandKit.publish", domain.Row{"id": kit, "revisionId": next, "bodyHash": domain.BrandHash(body), "note": "新版"}, map[string]int64{kit: 3})
	impact, e = f.s.BrandImpact(ctx, f.p, f.pr.ID, f.pr.BranchID, kit, next)
	if e != nil {
		t.Fatal(e)
	}
	f.command(t, "brandKit.pin", domain.Row{"id": pinID, "kitId": kit, "revisionId": next, "impactDigest": impact["digest"]}, map[string]int64{pinID: 1})
	again, e := f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, f.a.VerifyProductVisualAsset)
	if e != nil || again.Digest != source.Digest || !reflect.DeepEqual(again.Brand, source.Brand) {
		t.Fatal("new pin redirected old source", e)
	}
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); e != nil {
		t.Fatal(e)
	}
	productVisualWire(t, "actual-old-brand-after-new-pin", again)
	if len(again.Brand.VerifiedAssets) != 1 || again.Brand.VerifiedAssets[0].Image == nil || again.Brand.VerifiedAssets[0].Asset.SHA256 != f.original.SHA256 {
		t.Fatal("brand actual bytes not proven")
	}
	input := domain.ProductVisualInputV1{SchemaVersion: 1, Source: sel, Purpose: "原件与固定品牌", Directions: []domain.ProductVisualDirectionV1{{ID: domain.ID(), Title: "留白", Background: "空白墙面", BackgroundLighting: "柔和自然光"}}, Outputs: []string{"square"}, Placement: domain.ProductVisualPlacementV1{Mode: "intact-rectangle", Scale: "contain", Protection: []string{"logo"}}, Copy: []domain.ProductVisualCopyV1{{ID: domain.ID(), Text: "日常一杯 <>&", Nature: "marketing", FactKeys: []string{}}}, BrandUse: &domain.ProductVisualBrandUseV1{LogoVariantID: body.Logos[0].ID, FontID: font.ID, ColorIDs: []string{body.Colors[0].ID}}, Budget: domain.ProductVisualBudgetV1{MaxDurationSeconds: 900}}
	plan, e := f.s.PreviewProductVisualPlan(ctx, f.p, f.pr.ID, input, f.a.VerifyProductVisualAsset)
	if e != nil || plan.ExecutionReady {
		t.Fatal("actual fixed brand/font plan", e)
	}
	productVisualWire(t, "actual-fixed-brand-font-plan", plan)
	input.Copy[0].Text = "\U0010ffff"
	if _, e = f.s.PreviewProductVisualPlan(ctx, f.p, f.pr.ID, input, f.a.VerifyProductVisualAsset); productVisualErr(e) != "caption_glyph_unavailable" {
		t.Fatal("missing glyph silently substituted", e)
	}
	input.Copy[0].Text = "日常一杯 <>&"
	t.Setenv("ORAFO_CAPTION_FONTS_DIR", t.TempDir())
	if _, e = f.s.PreviewProductVisualPlan(ctx, f.p, f.pr.ID, input, f.a.VerifyProductVisualAsset); productVisualErr(e) != "caption_font_unavailable" {
		t.Fatal("missing fixed font silently substituted", e)
	}
	// A database-corrupted selected version must not ride on the still-valid
	// current pin. Mutation is confined to this disposable test schema.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE project_brand_kit_pins SET document=jsonb_set(document,'{versions,0,hash}',to_jsonb($2::text)) WHERE id=$1`, pinID, strings.Repeat("f", 64)); e != nil {
		t.Fatal(e)
	}
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); productVisualErr(e) != "product_visual_source_changed" {
		t.Fatal("tampered old revision valid", e)
	}
}
func TestProductVisualPGActualBytesScopeAndAuthority(t *testing.T) {
	f := newProductVisualFixture(t)
	ctx := context.Background()
	identity := f.detail(t, "identity", true)
	sel := f.selection(t, identity)
	source, e := f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, f.a.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	bad := sel
	bad.BranchID = domain.ID()
	if _, e = f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, bad, f.a.VerifyProductVisualAsset); e == nil {
		t.Fatal("wrong branch accepted")
	}
	if _, e = f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, nil); productVisualErr(e) != "capability_unavailable" {
		t.Fatal(e)
	}
	file, e := f.a.Resolve(ctx, f.p, f.original.ID)
	if e != nil {
		t.Fatal(e)
	}
	corrupt := append([]byte{}, f.raw...)
	corrupt[len(corrupt)-1] ^= 1
	if e = os.WriteFile(file, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); productVisualErr(e) != "checksum_mismatch" {
		t.Fatal("corrupt source accepted", e)
	}
	if e = os.WriteFile(file, f.raw, 0600); e != nil {
		t.Fatal(e)
	}
	revoked := false
	verify := func(ctx context.Context, p data.Principal, want domain.ProductVisualAssetV1) (domain.ProductVisualAssetProofV1, error) {
		proof, e := f.a.VerifyProductVisualAsset(ctx, p, want)
		if e == nil && !revoked {
			revoked = true
			_, e = f.s.Pool.Exec(ctx, "UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2", f.p.WorkspaceID, f.p.UserID)
		}
		return proof, e
	}
	if _, e = f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, verify); e == nil {
		t.Fatal("permission revoked during original read ignored")
	}
}

func TestProductVisualPGBriefConsumptionIsNarrowAndConflictsBlock(t *testing.T) {
	f := newProductVisualFixture(t)
	ctx := context.Background()
	identity := f.detail(t, "identity", true)
	sel := f.selection(t, identity)
	snap, e := f.s.Snapshot(ctx, f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	id := domain.String(snap.Brief, "id")
	var doc domain.BriefDocument
	brief, e := f.s.BriefContext(ctx, f.p, f.pr.ID, f.pr.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(brief["document"])
	if e = json.Unmarshal(raw, &doc); e != nil {
		t.Fatal(e)
	}
	fact := domain.BriefFact{ID: domain.ID(), SubjectEntityID: f.entity, Field: "capacity", Value: "350 mL", Kind: "research", Status: "confirmed", Source: domain.BriefSource{Kind: "user", Label: "作者资料"}}
	doc.Facts = append(doc.Facts, fact)
	f.command(t, "brief.updateDocument", domain.Row{"id": id, "document": doc, "source": "增加当前商品已核容量"}, map[string]int64{id: f.revision(t, "briefs", id)})
	sel.Brief = &domain.ProductVisualBriefV1{DocumentID: id, Revision: f.revision(t, "briefs", id), FactIDs: []string{fact.ID}}
	source, e := f.s.PreviewProductVisualSource(ctx, f.p, f.pr.ID, sel, f.a.VerifyProductVisualAsset)
	if e != nil {
		t.Fatal(e)
	}
	if len(source.BriefFacts) != 1 || source.BriefFacts[0].Fact.ConfirmedBy != f.p.UserID {
		t.Fatal("actual confirmation not read")
	}
	productVisualWire(t, "actual-selected-brief-fact", source)
	snap, e = f.s.Snapshot(ctx, f.p, f.pr.ID)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ = json.Marshal(snap.Brief["document"])
	json.Unmarshal(raw, &doc)
	doc.Goal = "未消费的另一个目标说明"
	f.command(t, "brief.updateDocument", domain.Row{"id": id, "document": doc, "source": "只修改未消费字段"}, map[string]int64{id: f.revision(t, "briefs", id)})
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); e != nil {
		t.Fatal("unrelated Brief invalidated source", e)
	}
	for i := range doc.Facts {
		if doc.Facts[i].ID == fact.ID {
			doc.Facts[i].Value = "500 mL"
		}
	}
	f.command(t, "brief.updateDocument", domain.Row{"id": id, "document": doc, "source": "制造真实已确认来源矛盾"}, map[string]int64{id: f.revision(t, "briefs", id)})
	if e = f.s.ValidateProductVisualSource(ctx, f.p, source, f.a.VerifyProductVisualAsset); productVisualErr(e) != "product_visual_source_changed" {
		t.Fatal("conflicting fact bypassed fixed details", e)
	}
}

func TestProductVisualPGActualAlphaAndJPEGOrientation(t *testing.T) {
	f := newProductVisualFixture(t)
	ctx := context.Background()
	img := image.NewNRGBA(image.Rect(0, 0, 12, 8))
	img.SetNRGBA(2, 3, color.NRGBA{200, 90, 20, 255})
	var pngRaw bytes.Buffer
	if e := png.Encode(&pngRaw, img); e != nil {
		t.Fatal(e)
	}
	a, _, e := f.a.Register(ctx, f.p, f.pr.ID, f.entity, "transparent.png", "image/png", bytes.NewReader(pngRaw.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	proof, e := f.a.VerifyProductVisualAsset(ctx, f.p, domain.ProductVisualAssetV1{AssetID: a.ID, SHA256: a.SHA256, Bytes: int64(pngRaw.Len()), MIMEType: "image/png", Width: 12, Height: 8})
	if e != nil || proof.Image == nil || !proof.Image.HasTransparency {
		t.Fatal("actual alpha not decoded", e)
	}
	productVisualWire(t, "actual-alpha-proof", proof)
	jpegRaw := recipeJPEG(t, 6)
	a, _, e = f.a.Register(ctx, f.p, f.pr.ID, f.entity, "rotated.jpg", "image/jpeg", bytes.NewReader(jpegRaw))
	if e != nil {
		t.Fatal(e)
	}
	want := domain.ProductVisualAssetV1{AssetID: a.ID, SHA256: a.SHA256, Bytes: int64(len(jpegRaw)), MIMEType: "image/jpeg", Width: 120, Height: 80}
	proof, e = f.a.VerifyProductVisualAsset(ctx, f.p, want)
	if e != nil || proof.Image == nil || proof.Image.Orientation != 6 || proof.Image.DisplayWidth != 80 || proof.Image.DisplayHeight != 120 || proof.Image.HasTransparency {
		t.Fatal("actual EXIF orientation not preserved", e)
	}
	productVisualWire(t, "actual-jpeg-orientation-proof", proof)
	for _, kind := range []string{"size", "mime", "width", "hash"} {
		t.Run(kind, func(t *testing.T) {
			bad := want
			switch kind {
			case "size":
				bad.Bytes++
			case "mime":
				bad.MIMEType = "image/png"
			case "width":
				bad.Width++
			case "hash":
				bad.SHA256 = strings.Repeat("0", 64)
			}
			if _, e = f.a.VerifyProductVisualAsset(ctx, f.p, bad); e == nil {
				t.Fatal("mismatched original accepted")
			}
		})
	}
}
