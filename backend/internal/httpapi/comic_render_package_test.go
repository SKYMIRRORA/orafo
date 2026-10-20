package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"orafo/internal/comicrender"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type comicRenderFixture struct {
	assetSearchHTTPFixture
	book, page, panel, character, text, asset, unrelated string
	original                                             []byte
}

func TestComicRenderChangesDuringRenderingDoNotReturnPackage(t *testing.T) {
	dir := os.Getenv("ORAFO_COMIC_RENDERER_DIR")
	if dir == "" || runtime.GOOS != "linux" {
		t.Skip("fixed Linux Comic runtime not configured")
	}
	originalRenderer := comicrender.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, err := originalRenderer.Profile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"source-changed", "permission-revoked"} {
		t.Run(scenario, func(t *testing.T) {
			v := newComicRenderFixture(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			m, err := v.store.ResolveComicRenderMaterial(ctx, v.actor, v.project.ID, v.project.BranchID, v.page)
			if err != nil {
				t.Fatal(err)
			}
			in := ComicPackageRequest{RenderID: domain.ID(), ProjectID: v.project.ID, BranchID: v.project.BranchID, PageID: v.page, SourceDigest: m.Source.Digest, SnapshotSHA256: m.Summary.SnapshotSHA256, Profile: profile}
			// Gate only the test-owned Node executable. Production has no callback
			// or bypass: it still reads actual source before and after the process.
			gate := t.TempDir()
			ready, release, complete := filepath.Join(gate, "ready"), filepath.Join(gate, "release"), filepath.Join(gate, "complete")
			quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
			script := "#!/bin/sh\n: > " + quote(ready) + "\nwhile [ ! -f " + quote(release) + " ]; do sleep 0.02; done\n/usr/local/bin/node " + quote(filepath.Join(dir, "cli.mjs")) + " \"$@\"\nstatus=$?\nprintf '%s' \"$status\" > " + quote(complete) + "\nexit \"$status\"\n"
			wrapper := filepath.Join(gate, "cli.mjs")
			if err = os.WriteFile(wrapper, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			type result struct {
				pack ComicPreparedPackage
				err  error
			}
			finished := make(chan result, 1)
			go func() {
				pack, err := v.api.PrepareComicPackage(ctx, v.actor, in, comicrender.Renderer{NodePath: "/bin/sh", Directory: gate})
				finished <- result{pack, err}
			}()
			for {
				if _, err = os.Stat(ready); err == nil {
					break
				}
				select {
				case got := <-finished:
					t.Fatalf("package exited before actual render gate: %v", got.err)
				case <-ctx.Done():
					t.Fatal("render gate not reached")
				case <-time.After(10 * time.Millisecond):
				}
			}
			if scenario == "source-changed" {
				props := m.Source.Page.Properties
				props.Elements[0].X++
				command := comicHTTPCommand(v.assetSearchHTTPFixture, []domain.ComicEditV1{{EntityID: v.page, Properties: props}})
				command.ExpectedRevisions = map[string]int64{v.page: m.Source.Page.Revision}
				plan := comicHTTPPlan(t, v.assetSearchHTTPFixture, command)
				client, secret := domain.ID(), data.Hash(domain.ID())
				_, err = v.store.HeartbeatPresence(ctx, v.actor, v.project.ID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: v.project.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "design", Activity: "editing", Selection: []string{v.page}}})
				if err != nil {
					t.Fatal(err)
				}
				lease, err := v.store.ApplyLeaseAction(ctx, v.actor, v.project.ID, "document", v.page, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: data.Hash(domain.ID())})
				if err != nil || lease.Proof == nil {
					t.Fatal(err)
				}
				plan.Command.EditLeases = []domain.EditLeaseProof{*lease.Proof}
				asRow(t, request(v.api, "POST", "/api/v1/projects/"+v.project.ID+"/commands", plan.Command, v.cookie, v.csrf), 200)
			} else {
				_, err = v.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, v.actor.UserID, v.actor.WorkspaceID)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err = os.WriteFile(release, []byte("continue"), 0600); err != nil {
				t.Fatal(err)
			}
			var got result
			select {
			case got = <-finished:
			case <-ctx.Done():
				t.Fatal("render did not complete")
			}
			if got.pack.File != nil {
				got.pack.File.Close()
				os.Remove(got.pack.File.Name())
				t.Fatal("stale or unauthorized derived package returned")
			}
			if got.err == nil {
				t.Fatal("source/permission change accepted")
			}
			status, err := os.ReadFile(complete)
			if err != nil || string(status) != "0" {
				t.Fatalf("negative did not follow a successful actual PNG render: %q %v", status, err)
			}
			var typed *domain.Error
			if scenario == "source-changed" && (!errors.As(got.err, &typed) || typed.Code != "comic_source_changed") {
				t.Fatalf("wrong source error: %v", got.err)
			}
			comicHTTPWire(t, "comic-mid-render-"+scenario, domain.Row{"renderId": in.RenderID, "sourceDigest": in.SourceDigest, "actualRendererExitCode": 0, "returnedPackage": false, "rejected": true})
		})
	}
}

func newComicRenderFixture(t *testing.T) comicRenderFixture {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	f.upload(t, "unrelated-private-source.txt", "This unrelated project material must never enter the Comic source ZIP.")
	v := comicRenderFixture{assetSearchHTTPFixture: f, book: domain.ID(), page: domain.ID(), panel: domain.ID(), character: domain.ID(), text: domain.ID(), unrelated: domain.ID()}
	for id, title := range map[string]string{v.character: "真实人物原件", v.unrelated: "不得混入的无关记录"} {
		c := comicHTTPCommand(f, nil)
		c.Type = "entity.create"
		c.Payload, _ = json.Marshal(domain.Row{"id": id, "type": "character", "title": title, "content": title})
		asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", c, f.cookie, f.csrf), 200)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 120, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), uint8(y * 2), 70, 255})
		}
	}
	var original bytes.Buffer
	png.Encode(&original, img)
	v.original = original.Bytes()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, _ := form.CreateFormFile("file", "real-comic.png")
	file.Write(v.original)
	form.WriteField("branchId", f.project.BranchID)
	form.WriteField("entityId", v.character)
	form.Close()
	q := httptest.NewRequest("POST", "/api/v1/projects/"+f.project.ID+"/assets", &body)
	q.AddCookie(f.cookie)
	q.Header.Set("X-CSRF-Token", f.csrf)
	q.Header.Set("Idempotency-Key", domain.ID())
	q.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, q)
	row := asRow(t, w, 201)
	asset, take := domain.DecodeRow(row["asset"]), domain.DecodeRow(row["take"])
	v.asset = domain.String(asset, "id")
	pin := domain.ComicImagePinV1{AssetID: v.asset, TakeID: domain.String(take, "id"), SHA256: domain.String(asset, "sha256"), Width: 120, Height: 90}
	il, anchor := domain.ID(), domain.ID()
	panel := domain.ComicPropertiesV1{Width: 120, Height: 90, Background: "#ffffff", Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "panel", Panel: &domain.ComicPanelV1{VisualAction: "归途", Anchors: []domain.ComicAnchorV1{{ID: anchor, SpeakerEntityID: v.character, SpeakerRevision: 1, ImageLayerID: il, Source: pin, SourcePixel: domain.ComicPointV1{X: 60, Y: 45}}}}, PartRevisions: map[string]int64{}}, Elements: []domain.ComicLayerV1{
		{ID: il, Type: "image", Width: 120, Height: 90, Opacity: 1, AssetID: v.asset, ImageSource: &pin},
		{ID: domain.ID(), Type: "balloon", X: 5, Y: 5, Width: 110, Height: 35, Opacity: 1, Balloon: &domain.ComicBalloonV1{Shape: "rounded-rect", Radius: 6, Fill: "#ffffff", Stroke: "#000000", StrokeWidth: 1, TextLayerIDs: []string{v.text}, Tail: &domain.ComicTailV1{Kind: "quadratic", Points: []domain.ComicPointV1{{X: 90, Y: 25}, {X: 115, Y: 55}, {X: 80, Y: 65}}, AnchorID: anchor}}},
		{ID: v.text, Type: "text", X: 12, Y: 12, Width: 96, Height: 26, Opacity: 1, Text: "我回来了", FontFamily: "sans-serif", FontSize: 16, FontWeight: 400, LineHeight: 1.2, Color: "#000000", ComicRole: "dialogue"}}}
	layers := []domain.ComicLayerV1{}
	order := []string{}
	for i := 0; i < 6; i++ {
		id := domain.ID()
		pl := &domain.ComicPlacementV1{SourceEntityID: v.panel, Fit: "contain", ClipToFrame: true, BorderColor: "#000000", BorderWidth: 1}
		if i%2 == 1 {
			pl.Fit = "crop"
			pl.SourceCrop = &domain.ComicRectV1{X: 20, Y: 0, Width: 80, Height: 90}
		}
		layers = append(layers, domain.ComicLayerV1{ID: id, Type: "panel", X: float64(i % 2 * 120), Y: float64(i / 2 * 120), Width: 120, Height: 120, Opacity: 1, Placement: pl})
		order = append(order, id)
	}
	page := domain.ComicPropertiesV1{Width: 240, Height: 360, Background: "#ffffff", Elements: layers, Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "page", Page: &domain.ComicPageV1{BookEntityID: v.book, ReadingOrder: order}, PartRevisions: map[string]int64{}}}
	book := domain.ComicPropertiesV1{Comic: domain.ComicDocumentV1{SchemaVersion: 1, Role: "book", Book: &domain.ComicBookV1{Format: "page", PageOrder: []string{v.page}, ReadingDirection: "ltr", MinimumFontPx: 15}, PartRevisions: map[string]int64{}}}
	edits := []domain.ComicEditV1{}
	for _, d := range []struct {
		id, kind, title string
		p               domain.ComicPropertiesV1
	}{{v.panel, "panel", "原始共享格", panel}, {v.page, "design", "第1页", page}, {v.book, "sequence", "六格漫画", book}} {
		edits = append(edits, domain.ComicEditV1{EntityID: d.id, Create: &domain.ComicCreateV1{Type: d.kind, Title: d.title, BoardItemID: domain.ID()}, Properties: d.p})
	}
	plan := comicHTTPPlan(t, f, comicHTTPCommand(f, edits))
	asRow(t, request(f.api, "POST", "/api/v1/projects/"+f.project.ID+"/commands", plan.Command, f.cookie, f.csrf), 200)
	return v
}
func TestComicRenderSourceActualProjectClosureAndAuthority(t *testing.T) {
	v := newComicRenderFixture(t)
	ctx := context.Background()
	m, e := v.store.ResolveComicRenderMaterial(ctx, v.actor, v.project.ID, v.project.BranchID, v.page)
	if e != nil {
		t.Fatal(e)
	}
	if len(m.Source.Panels) != 1 || len(m.Source.Page.Properties.Elements) != 6 || len(m.Snapshot.Entities) != 4 || len(m.Snapshot.Assets) != 1 {
		t.Fatal("wrong actual dependency closure")
	}
	for _, r := range m.Snapshot.Entities {
		if r["id"] == v.unrelated {
			t.Fatal("unrelated entity leaked")
		}
	}
	if len(m.Snapshot.Clips) != 0 || len(m.Snapshot.History) != 0 || len(m.Source.AnchorStates) != 1 || m.Source.AnchorStates[0].State != "source_bound" {
		t.Fatal("source evidence or isolation")
	}
	if _, e = v.store.ResolveComicRenderMaterial(ctx, v.actor, v.project.ID, domain.ID(), v.page); e == nil {
		t.Fatal("wrong branch accepted")
	}
	if _, e = v.store.ResolveComicRenderMaterial(ctx, data.Principal{UserID: domain.ID(), WorkspaceID: v.actor.WorkspaceID}, v.project.ID, v.project.BranchID, v.page); e == nil {
		t.Fatal("foreign actor accepted")
	}
	comicHTTPWire(t, "comic-render-source", m.Source)
	comicHTTPWire(t, "comic-focused-source", m.Snapshot)
	path := "/api/v1/projects/" + v.project.ID + "/comic/render-source"
	input := domain.ComicRenderSourceRequestV1{SchemaVersion: 1, BranchID: v.project.BranchID, PageID: v.page}
	response := request(v.api, "POST", path, input, v.cookie, v.csrf)
	asRow(t, response, 200)
	var reply domain.ComicRenderSourceReplyV1
	if e = json.Unmarshal(response.Body.Bytes(), &reply); e != nil {
		t.Fatal(e)
	}
	if reply.Renderer.Ready || reply.Source.Digest != m.Source.Digest || reply.Budget.ProviderOperations != 0 {
		t.Fatal("unconfigured renderer or real source misreported")
	}
	comicHTTPWire(t, "comic-render-source-http-unavailable", reply)
	asRow(t, request(v.api, "POST", path, input, v.cookie, ""), 403)
	raw, _ := json.Marshal(input)
	for _, bad := range []string{strings.Replace(string(raw), `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), strings.Replace(string(raw), `"pageId":`, `"unknown":true,"pageId":`, 1), strings.Replace(string(raw), `"pageId":"`+v.page+`"`, `"pageId":null`, 1)} {
		q := httptest.NewRequest("POST", path, strings.NewReader(bad))
		q.AddCookie(v.cookie)
		q.Header.Set("X-CSRF-Token", v.csrf)
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		v.api.ServeHTTP(w, q)
		asRow(t, w, 400)
	}
	packageInput := domain.ComicRenderPackageRequestV1{SchemaVersion: 1, RenderID: domain.ID(), BranchID: v.project.BranchID, PageID: v.page, SourceDigest: m.Source.Digest, SnapshotSHA256: m.Summary.SnapshotSHA256, ProfileDigest: strings.Repeat("a", 64)}
	asRow(t, request(v.api, "POST", "/api/v1/projects/"+v.project.ID+"/comic/render-package", packageInput, v.cookie, v.csrf), 503)
	if _, e = v.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, v.actor.UserID, v.actor.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = v.store.ResolveComicRenderMaterial(ctx, v.actor, v.project.ID, v.project.BranchID, v.page); e == nil {
		t.Fatal("revoked permission accepted")
	}
}

func TestComicRenderHTTPDownloadLostThenExactRedownloadNoWrites(t *testing.T) {
	dir := os.Getenv("ORAFO_COMIC_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux Comic runtime not configured")
	}
	renderer := comicrender.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	v := newComicRenderFixture(t)
	if e = v.api.ConfigureComicRenderer(context.Background(), dir, profile.Digest); e != nil {
		t.Fatal(e)
	}
	prefix := "/api/v1/projects/" + v.project.ID + "/comic/"
	response := request(v.api, "POST", prefix+"render-source", domain.ComicRenderSourceRequestV1{SchemaVersion: 1, BranchID: v.project.BranchID, PageID: v.page}, v.cookie, v.csrf)
	asRow(t, response, 200)
	var source domain.ComicRenderSourceReplyV1
	json.Unmarshal(response.Body.Bytes(), &source)
	if !source.Renderer.Ready || source.Renderer.ProfileDigest != profile.Digest {
		t.Fatal("fixed profile unavailable")
	}
	comicHTTPWire(t, "comic-render-source-http-ready", source)
	in := domain.ComicRenderPackageRequestV1{SchemaVersion: 1, RenderID: domain.ID(), BranchID: v.project.BranchID, PageID: v.page, SourceDigest: source.Source.Digest, SnapshotSHA256: source.SnapshotSHA256, ProfileDigest: profile.Digest}
	var before, after int64
	count := func(dst *int64) {
		t.Helper()
		if e := v.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM commands WHERE project_id=$1)+(SELECT count(*) FROM assets WHERE project_id=$1)+(SELECT count(*) FROM takes WHERE project_id=$1)+(SELECT count(*) FROM production_plans WHERE project_id=$1::text)`, v.project.ID).Scan(dst); e != nil {
			t.Fatal(e)
		}
	}
	count(&before)
	var calls atomic.Int32
	var original []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"render-package" && calls.Add(1) == 1 {
			rr := httptest.NewRecorder()
			v.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("first %d: %s", rr.Code, rr.Body.String())
			}
			original = append([]byte{}, rr.Body.Bytes()...)
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		v.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	raw, _ := json.Marshal(in)
	post := func() (*http.Response, error) {
		q, _ := http.NewRequest("POST", server.URL+prefix+"render-package", bytes.NewReader(raw))
		q.AddCookie(v.cookie)
		q.Header.Set("X-CSRF-Token", v.csrf)
		q.Header.Set("Content-Type", "application/json")
		return server.Client().Do(q)
	}
	resp, e := post()
	if e == nil {
		resp.Body.Close()
		t.Fatal("lost reply unexpectedly readable")
	}
	resp, e = post()
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(resp.Body)
	resp.Body.Close()
	if e != nil || resp.StatusCode != 200 {
		t.Fatalf("second %d %v %s", resp.StatusCode, e, b)
	}
	if calls.Load() != 2 || !bytes.Equal(b, original) || resp.Header.Get("X-ORAFO-Package-SHA256") != data.Hash(string(b)) {
		t.Fatal("same fixed download changed")
	}
	count(&after)
	if before != after {
		t.Fatal("download wrote authoring/asset/production rows")
	}
	stale := in
	stale.SourceDigest = strings.Repeat("0", 64)
	asRow(t, request(v.api, "POST", prefix+"render-package", stale, v.cookie, v.csrf), 409)
	v.api.ComicRenderer.busy <- struct{}{}
	asRow(t, request(v.api, "POST", prefix+"render-package", in, v.cookie, v.csrf), 429)
	<-v.api.ComicRenderer.busy
	if _, e = v.store.Pool.Exec(context.Background(), `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, v.actor.UserID, v.actor.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	denied := request(v.api, "POST", prefix+"render-package", in, v.cookie, v.csrf)
	if denied.Code != 401 && denied.Code != 403 && denied.Code != 404 {
		t.Fatalf("revoked %d", denied.Code)
	}
	comicHTTPWire(t, "comic-download-request", in)
	if dir := os.Getenv("ORAFO_FILM_HTTP_WIRE_DIR"); dir != "" {
		os.WriteFile(filepath.Join(dir, "comic-lost-then-redownload.zip"), b, 0644)
	}
}
func comicUnzip(t *testing.T, b []byte) map[string][]byte {
	t.Helper()
	zr, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	out := map[string][]byte{}
	for _, entry := range zr.File {
		r, e := entry.Open()
		if e != nil {
			t.Fatal(e)
		}
		raw, e := io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
		if out[entry.Name] != nil {
			t.Fatal("duplicate path")
		}
		out[entry.Name] = raw
	}
	return out
}

func TestComicRenderRealPackageImportEditRefreshAndExport(t *testing.T) {
	dir := os.Getenv("ORAFO_COMIC_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Linux Comic runtime not configured")
	}
	r := comicrender.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := r.Profile(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	v := newComicRenderFixture(t)
	ctx := context.Background()
	m, e := v.store.ResolveComicRenderMaterial(ctx, v.actor, v.project.ID, v.project.BranchID, v.page)
	if e != nil {
		t.Fatal(e)
	}
	in := ComicPackageRequest{RenderID: domain.ID(), ProjectID: v.project.ID, BranchID: v.project.BranchID, PageID: v.page, SourceDigest: m.Source.Digest, SnapshotSHA256: m.Summary.SnapshotSHA256, Profile: profile}
	pack, e := v.api.PrepareComicPackage(ctx, v.actor, in, r)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := io.ReadAll(pack.File)
	pack.File.Close()
	os.Remove(pack.File.Name())
	if e != nil {
		t.Fatal(e)
	}
	entries := comicUnzip(t, raw)
	if len(entries) != 6 {
		t.Fatalf("entries %d", len(entries))
	}
	for _, f := range pack.Manifest.Files {
		if data.Hash(string(entries[f.Path])) != f.SHA256 || int64(len(entries[f.Path])) != f.Bytes {
			t.Fatal("manifest bytes")
		}
	}
	for _, o := range pack.Render.Images {
		if !bytes.Equal(entries[o.Mode+".png"], o.PNG) {
			t.Fatal("preview differs from delivered bytes")
		}
	}
	source := comicUnzip(t, entries["source.orafo.zip"])
	found := false
	for _, b := range source {
		found = found || bytes.Equal(b, v.original)
	}
	if !found {
		t.Fatal("missing original image")
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, _ := form.CreateFormFile("file", "source.orafo.zip")
	file.Write(entries["source.orafo.zip"])
	form.WriteField("name", "回开漫画原稿")
	form.Close()
	q := httptest.NewRequest("POST", "/api/v1/projects/import", &body)
	q.AddCookie(v.cookie)
	q.Header.Set("X-CSRF-Token", v.csrf)
	q.Header.Set("Idempotency-Key", domain.ID())
	q.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	v.api.ServeHTTP(w, q)
	asRow(t, w, 201)
	var imported data.ImportResult
	json.Unmarshal(w.Body.Bytes(), &imported)
	fresh := v.assetSearchHTTPFixture
	fresh.project = imported.Project
	page, panel := imported.IDMap[v.page], imported.IDMap[v.panel]
	m2, e := v.store.ResolveComicRenderMaterial(ctx, v.actor, fresh.project.ID, fresh.project.BranchID, page)
	if e != nil {
		t.Fatal(e)
	}
	if len(m2.Source.Page.Properties.Elements) != 6 || len(m2.Source.Panels) != 1 {
		t.Fatal("shared placement remap")
	}
	for _, l := range m2.Source.Page.Properties.Elements {
		if l.Placement.SourceEntityID != panel {
			t.Fatal("placement source not remapped")
		}
	}
	panelProps := m2.Source.Panels[0].Properties
	pageProps := m2.Source.Page.Properties
	panelProps.Elements[2].Text = "终于到家"
	pageProps.Elements[1].Placement.SourceCrop.X = 30
	pageProps.Elements[1].Placement.SourceCrop.Width = 70
	c := comicHTTPCommand(fresh, []domain.ComicEditV1{{EntityID: panel, Properties: panelProps}, {EntityID: page, Properties: pageProps}})
	c.ExpectedRevisions = map[string]int64{panel: 1, page: 1}
	plan := comicHTTPPlan(t, fresh, c)
	client, secret := domain.ID(), data.Hash(domain.ID())
	_, e = v.store.HeartbeatPresence(ctx, v.actor, fresh.project.ID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: fresh.project.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "design", Activity: "editing", Selection: []string{page, panel}}})
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{page, panel} {
		lease, e := v.store.ApplyLeaseAction(ctx, v.actor, fresh.project.ID, "document", id, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: data.Hash(domain.ID())})
		if e != nil || lease.Proof == nil {
			t.Fatal(e)
		}
		plan.Command.EditLeases = append(plan.Command.EditLeases, *lease.Proof)
	}
	asRow(t, request(v.api, "POST", "/api/v1/projects/"+fresh.project.ID+"/commands", plan.Command, v.cookie, v.csrf), 200)
	m3, e := v.store.ResolveComicRenderMaterial(ctx, v.actor, fresh.project.ID, fresh.project.BranchID, page)
	if e != nil {
		t.Fatal(e)
	}
	if m3.Source.Panels[0].Properties.Elements[2].Text != "终于到家" {
		t.Fatal("edit not saved")
	}
	if m3.Source.Assets[0].SHA256 != m2.Source.Assets[0].SHA256 {
		t.Fatal("image changed")
	}
	if !reflect.DeepEqual(m3.Source.Page.Properties.Elements[0], m2.Source.Page.Properties.Elements[0]) || !reflect.DeepEqual(m3.Source.Panels[0].Properties.Elements[0], m2.Source.Panels[0].Properties.Elements[0]) {
		t.Fatal("unrelated geometry/image layer changed")
	}
	in2 := ComicPackageRequest{RenderID: domain.ID(), ProjectID: fresh.project.ID, BranchID: fresh.project.BranchID, PageID: page, SourceDigest: m3.Source.Digest, SnapshotSHA256: m3.Summary.SnapshotSHA256, Profile: profile}
	again, e := v.api.PrepareComicPackage(ctx, v.actor, in2, r)
	if e != nil {
		t.Fatal(e)
	}
	againRaw, e := io.ReadAll(again.File)
	again.File.Close()
	os.Remove(again.File.Name())
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Equal(pack.Render.Images[0].PNG, again.Render.Images[0].PNG) {
		t.Fatal("edits not visible in real composite")
	}
	in2.SourceDigest = m2.Source.Digest
	in2.SnapshotSHA256 = m2.Summary.SnapshotSHA256
	if _, e = v.api.PrepareComicPackage(ctx, v.actor, in2, r); e == nil {
		t.Fatal("stale source package accepted")
	}
	comicHTTPWire(t, "comic-package-manifest", pack.Manifest)
	comicHTTPWire(t, "comic-reopened-edited-source", m3.Source)
	if dir := os.Getenv("ORAFO_FILM_HTTP_WIRE_DIR"); dir != "" {
		os.WriteFile(filepath.Join(dir, "comic-original-package.zip"), raw, 0644)
		os.WriteFile(filepath.Join(dir, "comic-edited-package.zip"), againRaw, 0644)
	}
}
