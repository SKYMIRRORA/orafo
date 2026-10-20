package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type recipeHTTPFixture struct {
	assetSearchHTTPFixture
	asset domain.Asset
	in    domain.ProjectRecipeRequest
}

func newRecipeHTTPFixture(t *testing.T) recipeHTTPFixture {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	img := image.NewNRGBA(image.Rect(0, 0, 257, 131))
	for y := 0; y < 131; y++ {
		for x := 0; x < 257; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 99, uint8(x % 255)})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	a := f.upload(t, "合成透明主图.png", b.String())
	return recipeHTTPFixture{f, a, domain.ProjectRecipeRequest{SchemaVersion: 1, BranchID: f.project.BranchID, Recipe: domain.ProductCardRecipe().Recipe, Size: "square", AssetID: a.ID, Title: "一盏灯\n温暖一角", OutputIDs: domain.ProjectRecipeOutputIDs{ArtboardID: domain.ID(), BoardItemID: domain.ID(), ImageLayerID: domain.ID(), TitleLayerID: domain.ID()}}}
}
func (f recipeHTTPFixture) preview(t *testing.T) data.ProjectRecipePreview {
	t.Helper()
	w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/recipes/preview", f.in, f.cookie, f.csrf)
	asRow(t, w, 200)
	var p data.ProjectRecipePreview
	if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	return p
}
func (f recipeHTTPFixture) command(p data.ProjectRecipePreview) domain.Command {
	c := textHTTPCommand(f.assetSearchHTTPFixture, domain.ProjectRecipeCommand, domain.Row{"plan": p.Plan}, p.CommandScope.EntityIDs, p.ExpectedRevisions)
	c.Scope = p.CommandScope
	return c
}
func (f recipeHTTPFixture) receiptURL(id string) string {
	return "/api/v1/projects/" + f.project.ID + "/recipes/commands/" + id + "?branchId=" + f.project.BranchID
}
func recipeError(t *testing.T, v domain.Row, code string) {
	t.Helper()
	if v["code"] != code {
		t.Fatalf("got %v want %s", v, code)
	}
}
func TestProjectRecipeHTTPActualImageReplayAndOriginalReceipt(t *testing.T) {
	f := newRecipeHTTPFixture(t)
	before := f.state(t)
	p := f.preview(t)
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("preview mutated business")
	}
	if p.Plan.Source.SHA256 != f.asset.SHA256 || p.Plan.Source.Width != 257 || p.Plan.Source.Height != 131 {
		t.Fatal("source proof differs")
	}
	c := f.command(p)
	first := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
	state := f.state(t)
	for i := 0; i < 3; i++ {
		replay := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
		if replay["replayed"] != true || replay["eventId"] != first["eventId"] {
			t.Fatal("not original replay")
		}
	}
	if !bytes.Equal(state, f.state(t)) {
		t.Fatal("replay created objects/events")
	}
	// JSON object order is not a new intent. Canonical typed payload must replay.
	reordered := c
	var payloadMap map[string]any
	json.Unmarshal(c.Payload, &payloadMap)
	reordered.Payload, _ = json.Marshal(payloadMap)
	if asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", reordered, f.cookie, f.csrf), 200)["replayed"] != true {
		t.Fatal("object key order changed idempotency")
	}
	var receipt data.ProjectRecipeAcceptedReceipt
	w := request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, "")
	asRow(t, w, 200)
	if e := json.Unmarshal(w.Body.Bytes(), &receipt); e != nil {
		t.Fatal(e)
	}
	if !sameJSONTest(receipt.Request, c) || receipt.Created.ArtboardID != f.in.OutputIDs.ArtboardID || len(receipt.Created.LayerIDs) != 2 || receipt.Result.CommandID != c.CommandID {
		t.Fatal("original complete semantic not preserved")
	}
	textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.update", domain.Row{"id": f.in.OutputIDs.ArtboardID, "title": "后来改名"}, []string{f.in.OutputIDs.ArtboardID}, map[string]int64{f.in.OutputIDs.ArtboardID: 1}))
	changed := asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 200)
	if !sameJSONTest(changed["request"], domain.DecodeRow(receipt.Request)) {
		t.Fatal("receipt reconstructed from current artboard")
	}
	c.CorrelationID = domain.ID()
	recipeError(t, asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409), "idempotency_conflict")
}
func sameJSONTest(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	var ax, by any
	json.Unmarshal(x, &ax)
	json.Unmarshal(y, &by)
	return reflect.DeepEqual(ax, by)
}
func TestProjectRecipeHTTPConcurrentOriginalIDOnlyOnePair(t *testing.T) {
	f := newRecipeHTTPFixture(t)
	c := f.command(f.preview(t))
	var wg sync.WaitGroup
	result := make(chan domain.Row, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf)
			if w.Code != 200 {
				t.Errorf("concurrent HTTP %d", w.Code)
				return
			}
			v := domain.Row{}
			json.Unmarshal(w.Body.Bytes(), &v)
			result <- v
		}()
	}
	wg.Wait()
	close(result)
	var event any
	count := 0
	for r := range result {
		if event == nil {
			event = r["eventId"]
		}
		if event != r["eventId"] {
			t.Fatal("multiple events")
		}
		count++
	}
	if count != 6 {
		t.Fatal("failed concurrent replay")
	}
	var n int
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM commands WHERE id=$1`, c.CommandID).Scan(&n); e != nil || n != 1 {
		t.Fatal("not one command", e, n)
	}
}
func TestProjectRecipeHTTPDurableRejectionAndLateRetry(t *testing.T) {
	f := newRecipeHTTPFixture(t)
	c := f.command(f.preview(t))
	textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "project.update", domain.Row{"description": "预览之后的编辑"}, []string{}, map[string]int64{f.project.ID: c.ExpectedRevisions[f.project.ID]}))
	before := f.state(t)
	v := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
	recipeError(t, v, "recipe_rejected")
	proof := domain.DecodeRow(domain.DecodeRow(v["details"])["recipeAdmission"])
	if proof["kind"] != "project-recipe-command" || proof["code"] != "recipe_changed" || !sameJSONTest(proof["request"], domain.DecodeRow(c)) {
		t.Fatal("rejection scope/intent differs")
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("reject wrote business")
	}
	read := asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 409)
	if !sameJSONTest(v["details"], read["details"]) {
		t.Fatal("durable proof changed")
	}
	for i := 0; i < 2; i++ {
		late := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
		if !sameJSONTest(late["details"], read["details"]) {
			t.Fatal("late request was not fenced")
		}
	}
	altered := c
	altered.CorrelationID = domain.ID()
	recipeError(t, asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", altered, f.cookie, f.csrf), 409), "idempotency_conflict")
	other := c
	other.Type = "project.update"
	other.Payload = json.RawMessage(`{"description":"must not write"}`)
	recipeError(t, asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", other, f.cookie, f.csrf), 409), "idempotency_conflict")
	// A new explicit plan/ID after the durable rejection creates the same reserved pair once.
	next := f.command(f.preview(t))
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", next, f.cookie, f.csrf), 200)
	recipeError(t, asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409), "recipe_rejected")
}
func TestProjectRecipeHTTPSourceScopeCorruptionAndPlanTamper(t *testing.T) {
	for _, which := range []string{"foreign-project", "foreign-branch", "tampered-design", "corrupt-bytes", "missing-bytes", "output-collision"} {
		t.Run(which, func(t *testing.T) {
			f := newRecipeHTTPFixture(t)
			p := f.preview(t)
			c := f.command(p)
			switch which {
			case "foreign-project":
				project := asRow(t, request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "其它项目", "kind": "blank"}, f.cookie, f.csrf), 201)
				f.project.ID = domain.String(project, "id")
				f.in.BranchID = domain.String(project, "branchId")
				asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/recipes/preview", f.in, f.cookie, f.csrf), 404)
				return
			case "foreign-branch":
				f.in.BranchID = domain.ID()
				asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/recipes/preview", f.in, f.cookie, f.csrf), 404)
				return
			case "tampered-design":
				p.Plan.Design["background"] = "#000000"
				c = f.command(p)
			case "corrupt-bytes", "missing-bytes":
				row, e := f.store.Asset(context.Background(), f.actor, f.asset.ID)
				if e != nil {
					t.Fatal(e)
				}
				file, e := f.api.Assets.Path(domain.String(row, "storage_key"))
				if e != nil {
					t.Fatal(e)
				}
				if which == "corrupt-bytes" {
					e = os.WriteFile(file, []byte("wrong"), 0600)
				} else {
					e = os.Remove(file)
				}
				if e != nil {
					t.Fatal(e)
				}
			case "output-collision":
				textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.create", domain.Row{"id": f.in.OutputIDs.ArtboardID, "type": "note", "title": "已占用"}, []string{}, map[string]int64{}))
			}
			before := f.state(t)
			v := asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 409)
			recipeError(t, v, "recipe_rejected")
			if !bytes.Equal(before, f.state(t)) {
				t.Fatal("failed recipe created partial objects")
			}
		})
	}
}
func TestProjectRecipeHTTPUndoOnlyPristineRowsAndNeverAsset(t *testing.T) {
	for _, aba := range []bool{false, true} {
		t.Run(map[bool]string{false: "pristine", true: "ABA-edited"}[aba], func(t *testing.T) {
			f := newRecipeHTTPFixture(t)
			f.in.Title = ""
			p := f.preview(t)
			if len(p.Plan.Design["elements"].([]any)) != 1 {
				t.Fatal("blank invented title")
			}
			c := f.command(p)
			textHTTPExecute(t, f.assetSearchHTTPFixture, c)
			if aba {
				for i, title := range []string{"后来标题", "商品图文卡片"} {
					textHTTPExecute(t, f.assetSearchHTTPFixture, textHTTPCommand(f.assetSearchHTTPFixture, "entity.update", domain.Row{"id": f.in.OutputIDs.ArtboardID, "title": title}, []string{f.in.OutputIDs.ArtboardID}, map[string]int64{f.in.OutputIDs.ArtboardID: int64(i + 1)}))
				}
			}
			undo := textHTTPCommand(f.assetSearchHTTPFixture, "command.undo", domain.Row{"commandId": c.CommandID}, []string{f.in.OutputIDs.ArtboardID}, map[string]int64{})
			if aba {
				recipeError(t, asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", undo, f.cookie, f.csrf), 409), "undo_conflict")
			} else {
				asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", undo, f.cookie, f.csrf), 200)
			}
			if _, e := f.store.Asset(context.Background(), f.actor, f.asset.ID); e != nil {
				t.Fatal("undo removed original")
			}
			r := asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 200)
			if !aba && r["undoneBy"] != undo.CommandID {
				t.Fatal("original receipt lost undo fact")
			}
			asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
		})
	}
}
func TestProjectRecipeHTTPReadPermissionAndRevocation(t *testing.T) {
	f := newRecipeHTTPFixture(t)
	c := f.command(f.preview(t))
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	ctx := context.Background()
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 200)
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 403)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	w := request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, "")
	if w.Code == 200 || strings.Contains(w.Body.String(), c.CorrelationID) {
		t.Fatal("revoked receipt leaked")
	}
}
func TestProjectRecipeHTTPGoldenWireEvidence(t *testing.T) {
	dir := os.Getenv("ORAFO_RECIPE_EVIDENCE_DIR")
	if dir == "" {
		return
	}
	f := newRecipeHTTPFixture(t)
	p := f.preview(t)
	c := f.command(p)
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	for name, v := range map[string]any{"preview": p, "request": c, "receipt": asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 200)} {
		b, _ := json.MarshalIndent(v, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}

func TestProjectRecipeStoreTransientFailureDoesNotCreateRejection(t *testing.T) {
	f := newRecipeHTTPFixture(t)
	c := f.command(f.preview(t))
	before := f.state(t)
	unavailable := data.WithProjectRecipeSourceVerifier(context.Background(), func(context.Context, data.Principal, domain.ProjectRecipeSource) (int, error) {
		return 0, context.DeadlineExceeded
	})
	if _, e := f.store.Execute(unavailable, f.actor, c); e != context.DeadlineExceeded {
		t.Fatal("transient classification changed", e)
	}
	var n int
	if e := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM text_revision_admissions WHERE id=$1)+(SELECT count(*) FROM commands WHERE id=$1)`, c.CommandID).Scan(&n); e != nil || n != 0 {
		t.Fatal("transient error became terminal", e, n)
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("transient failure wrote objects")
	}
	recipeError(t, asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 404), "not_found")
	// Original semantic can be explicitly retried after the verifier recovers.
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
}
func TestProjectRecipeHTTPReadIsolationAndStrictQueries(t *testing.T) {
	f := newRecipeHTTPFixture(t)
	c := f.command(f.preview(t))
	textHTTPExecute(t, f.assetSearchHTTPFixture, c)
	for _, query := range []string{"&branchId=" + f.project.BranchID, "&extra=1"} {
		asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID)+query, nil, f.cookie, ""), 400)
	}
	asRow(t, request(f.api, "GET", strings.Replace(f.receiptURL(c.CommandID), f.project.BranchID, domain.ID(), 1), nil, f.cookie, ""), 404)
	other := f.actor
	other.UserID = domain.ID()
	if _, e := f.store.ProjectRecipeCommandReceipt(context.Background(), other, f.project.ID, f.project.BranchID, c.CommandID); e == nil {
		t.Fatal("other actor read original")
	}
	other = f.actor
	other.WorkspaceID = domain.ID()
	if _, e := f.store.ProjectRecipeCommandReceipt(context.Background(), other, f.project.ID, f.project.BranchID, c.CommandID); e == nil {
		t.Fatal("other workspace read original")
	}
}

func TestProjectRecipeHTTPRotatedJPEGUsesDisplayGeometryKeepsOriginal(t *testing.T) {
	for _, orientation := range []uint16{6, 8} {
		t.Run(strconv.Itoa(int(orientation)), func(t *testing.T) {
			f := newRecipeHTTPFixture(t)
			img := image.NewRGBA(image.Rect(0, 0, 120, 80))
			for y := 0; y < 80; y++ {
				for x := 0; x < 120; x++ {
					img.Set(x, y, color.RGBA{uint8(x * 2), uint8(y * 3), 20, 255})
				}
			}
			var encoded bytes.Buffer
			if e := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 95}); e != nil {
				t.Fatal(e)
			}
			tif := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
			binary.LittleEndian.PutUint16(tif[18:20], orientation)
			payload := append([]byte("Exif\x00\x00"), tif...)
			segment := []byte{0xff, 0xe1, 0, 0}
			binary.BigEndian.PutUint16(segment[2:4], uint16(len(payload)+2))
			segment = append(segment, payload...)
			raw := append(append(append([]byte{}, encoded.Bytes()[:2]...), segment...), encoded.Bytes()[2:]...)
			a := f.upload(t, "手机方向合成.jpg", string(raw))
			f.in.AssetID = a.ID
			var wirePreview data.ProjectRecipePreview
			for _, size := range []string{"square", "portrait", "landscape"} {
				f.in.Size = size
				p := f.preview(t)
				s := p.Plan.Source
				if s.Width != 120 || s.Height != 80 || s.DisplayWidth != 80 || s.DisplayHeight != 120 || s.Orientation != int(orientation) {
					t.Fatalf("bad source dimensions: %+v", s)
				}
				layer := domain.DecodeRow(p.Plan.Design["elements"].([]any)[0])
				if ratio := domain.Number(layer, "width") / domain.Number(layer, "height"); ratio < 0.6666666666666 || ratio > 0.6666666666667 {
					t.Fatal("encoded dimensions stretched display", ratio)
				}
				wirePreview = p
			}
			c := f.command(wirePreview)
			textHTTPExecute(t, f.assetSearchHTTPFixture, c)
			downloaded := request(f.api, "GET", "/api/v1/assets/"+a.ID+"/file", nil, f.cookie, "")
			if downloaded.Code != 200 || !bytes.Equal(downloaded.Body.Bytes(), raw) {
				t.Fatal("original JPEG bytes rewritten")
			}
			if dir := os.Getenv("ORAFO_RECIPE_EVIDENCE_DIR"); dir != "" {
				if e := os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(filepath.Join(dir, "http-orientation-"+strconv.Itoa(int(orientation))+".jpg"), raw, 0600); e != nil {
					t.Fatal(e)
				}
				for name, value := range map[string]any{"preview": wirePreview, "request": c, "receipt": asRow(t, request(f.api, "GET", f.receiptURL(c.CommandID), nil, f.cookie, ""), 200)} {
					b, e := json.MarshalIndent(value, "", "  ")
					if e != nil {
						t.Fatal(e)
					}
					if e = os.WriteFile(filepath.Join(dir, "orientation-"+strconv.Itoa(int(orientation))+"-"+name+".json"), append(b, '\n'), 0600); e != nil {
						t.Fatal(e)
					}
				}
			}
		})
	}
}
