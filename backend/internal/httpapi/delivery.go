package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/go-chi/chi/v5"
	"io"
	"mime"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path"
	"time"
)

func (s *Server) registerDelivery(r chi.Router) {
	r.Get("/projects/{projectID}/delivery", s.deliveryContext)
	r.Get("/projects/{projectID}/delivery/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		p, _ := Principal(r)
		v, e := s.Store.DeliveryCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		respond(w, 200, v)
	})
	r.Get("/projects/{projectID}/delivery/source/{renderID}", s.verifyDeliverySource)
	r.Get("/projects/{projectID}/delivery/audio-source/{audioRenderID}", s.verifyDeliverySource)
	r.Post("/projects/{projectID}/delivery/freeze", s.freezeDelivery)
	r.Post("/projects/{projectID}/delivery/seal", s.sealDelivery)
	r.Get("/projects/{projectID}/delivery/{deliveryID}", s.fixedDelivery)
	r.Get("/projects/{projectID}/delivery/{deliveryID}/download", s.downloadDelivery)
}

// This read-only verification creates no asset, job or delivery revision.
func (s *Server) verifyDeliverySource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, _ := Principal(r)
	snap, summary, _, e := s.deliverySourceSnapshot(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "renderID"), chi.URLParam(r, "audioRenderID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	files := []domain.DeliveryFile{}
	for _, a := range snap.Assets {
		files = append(files, domain.DeliveryFile{AssetID: domain.String(a, "id"), Title: domain.String(a, "name"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))})
	}
	if _, _, e = s.verifyDeliveryFiles(r.Context(), p, files); e != nil {
		fail(w, r, e)
		return
	}
	if e = s.Store.CheckProject(r.Context(), p, chi.URLParam(r, "projectID")); e != nil {
		fail(w, r, domain.E("forbidden", "核验期间项目权限已失效"))
		return
	}
	respond(w, 200, domain.Row{"verified": true, "source": summary, "checkedAt": data.Now(), "note": "只核验固定快照的原件；尚未生成 ZIP，也未固定或批准交付"})
}
func (s *Server) deliveryContext(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, _ := Principal(r)
	v, e := s.Store.DeliveryContext(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) fixedDelivery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, _ := Principal(r)
	v, e := s.Store.FixedDelivery(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "deliveryID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func deliveryFilesHTTP(v any) []domain.DeliveryFile {
	var out []domain.DeliveryFile
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &out)
	return out
}
func (s *Server) verifyDeliveryFiles(ctx context.Context, p data.Principal, files []domain.DeliveryFile) (map[string]domain.Row, map[string]string, error) {
	proof := map[string]domain.Row{}
	paths := map[string]string{}
	for _, f := range files {
		if f.AssetID == "" {
			continue
		}
		file, e := s.Assets.Resolve(ctx, p, f.AssetID)
		if e != nil {
			return nil, nil, e
		}
		hash, size, e := objectstore.HashFile(file)
		if e != nil {
			return nil, nil, e
		}
		if hash != f.SHA256 || size != f.Size {
			return nil, nil, domain.E("checksum_mismatch", "固定文件完整性校验失败："+f.Title)
		}
		proof["asset:"+f.AssetID] = domain.Row{"sha256": hash, "size": size}
		paths[f.AssetID] = file
	}
	return proof, paths, nil
}
func (s *Server) freezeDelivery(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.Type != "delivery.freeze" || c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "此入口仅固定本项目交付文件"))
		return
	}
	var payload domain.Row
	if e := json.Unmarshal(c.Payload, &payload); e != nil {
		fail(w, r, e)
		return
	}
	// Replayed commands retain their exact result even after the current checklist changed.
	if v, ok, e := s.Store.DeliveryReplay(r.Context(), p, c); e != nil {
		fail(w, r, e)
		return
	} else if ok {
		respond(w, 200, v)
		return
	}
	files, bodies, e := s.Store.DeliveryPreparation(r.Context(), p, c.ProjectID, c.BranchID, domain.String(payload, "draftId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	prepared, _, e := s.verifyDeliveryFiles(r.Context(), p, files)
	if e != nil {
		fail(w, r, e)
		return
	}
	for _, f := range files {
		if f.Kind == "source-project" {
			snap, summary, audit, e := s.deliverySourceSnapshot(r.Context(), p, c.ProjectID, c.BranchID, f.RenderID, f.AudioRenderID)
			if e != nil {
				fail(w, r, e)
				return
			}
			if f.Source == nil || summary.SnapshotSHA256 != f.Source.SnapshotSHA256 || summary.UseRecordsDigest != f.Source.UseRecordsDigest {
				fail(w, r, domain.E("revision_conflict", "固定源快照身份不一致"))
				return
			}
			a, e := s.stageDeliverySource(r.Context(), p, f, snap, summary, audit)
			if e != nil {
				fail(w, r, e)
				return
			}
			prepared[f.RequirementID] = a
			continue
		}
		body, ok := bodies[f.RequirementID]
		if !ok {
			continue
		}
		a, e := s.Assets.PrepareArchive(r.Context(), p, path.Base(f.Path), f.SHA256, int64(len(body)), bytes.NewReader(body))
		if e != nil {
			fail(w, r, e)
			return
		}
		prepared[f.RequirementID] = a
	}
	v, e := s.Store.ExecuteDelivery(r.Context(), p, c, prepared)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}

func (s *Server) stageDeliverySource(ctx context.Context, p data.Principal, f domain.DeliveryFile, snap domain.Snapshot, summary domain.DeliverySourceSummary, audit domain.Row) (domain.Row, error) {
	tmp, e := s.buildArchiveFile(ctx, p, snap, audit, audit["createdAt"])
	if e != nil {
		return nil, e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash, size, e := objectstore.HashFile(tmp.Name())
	if e != nil {
		return nil, e
	}
	a, e := s.Assets.PrepareDeliverySource(ctx, p, path.Base(f.Path), hash, size, tmp)
	if e != nil {
		return nil, e
	}
	a["sourceSnapshotSha256"] = summary.SnapshotSHA256
	a["sourceUseRecordsDigest"] = summary.UseRecordsDigest
	a["sourceRenderId"] = f.RenderID
	a["sourceAudioRenderId"] = f.AudioRenderID
	return a, nil
}
func (s *Server) sealDelivery(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var c domain.Command
	if e := decode(w, r, &c); e != nil {
		fail(w, r, e)
		return
	}
	if c.Type != "delivery.seal" || c.ProjectID != chi.URLParam(r, "projectID") {
		fail(w, r, domain.E("scope_mismatch", "此入口仅形成本项目内部固定包"))
		return
	}
	if v, ok, e := s.Store.DeliveryReplay(r.Context(), p, c); e != nil {
		fail(w, r, e)
		return
	} else if ok {
		respond(w, 200, v)
		return
	}
	var payload domain.Row
	if e := json.Unmarshal(c.Payload, &payload); e != nil {
		fail(w, r, e)
		return
	}
	fixed, e := s.Store.FixedDelivery(r.Context(), p, c.ProjectID, c.BranchID, domain.String(payload, "deliveryRevisionId"))
	if e != nil {
		fail(w, r, e)
		return
	}
	proof, _, e := s.verifyDeliveryFiles(r.Context(), p, deliveryFilesHTTP(domain.DecodeRow(fixed["delivery"])["files"]))
	if e != nil {
		fail(w, r, e)
		return
	}
	v, e := s.Store.ExecuteDelivery(r.Context(), p, c, proof)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) downloadDelivery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	p, _ := Principal(r)
	v, e := s.Store.FixedDelivery(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "deliveryID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	pack := domain.DecodeRow(v["package"])
	if len(pack) == 0 {
		fail(w, r, domain.E("delivery_review_required", "此固定版本尚未生成交付包"))
		return
	}
	body := domain.String(pack, "manifestJson")
	if data.Hash(body) != domain.String(pack, "manifestSha256") {
		fail(w, r, domain.E("checksum_mismatch", "固定 manifest 校验失败"))
		return
	}
	d := domain.DecodeRow(v["delivery"])
	files := deliveryFilesHTTP(d["files"])
	_, paths, e := s.verifyDeliveryFiles(r.Context(), p, files)
	if e != nil {
		fail(w, r, e)
		return
	}
	limit, e := data.AudioDeliveryPackageLimit(files)
	if e != nil {
		fail(w, r, e)
		return
	}
	tmp, e := os.CreateTemp("", "orafo-fixed-delivery-*.zip")
	if e != nil {
		fail(w, r, e)
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	var destination io.Writer = tmp
	if limit > 0 {
		destination = &deliveryBoundWriter{ctx: r.Context(), w: tmp, left: limit}
	}
	z := zip.NewWriter(destination)
	// Stable entry order, names, timestamp, method and immutable bytes yield repeatable ZIPs.
	write := func(name string, reader io.Reader, expectedSHA string, expectedSize int64) error {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		h.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		dest, e := z.CreateHeader(h)
		if e != nil {
			return e
		}
		hsh := sha256.New()
		n, e := io.Copy(io.MultiWriter(dest, hsh), io.LimitReader(reader, expectedSize+1))
		if e != nil {
			return e
		}
		if n != expectedSize || hex.EncodeToString(hsh.Sum(nil)) != expectedSHA {
			return domain.E("checksum_mismatch", "固定文件在成包期间发生变化："+name)
		}
		return nil
	}
	for _, f := range files {
		src, err := os.Open(paths[f.AssetID])
		if err != nil {
			fail(w, r, err)
			return
		}
		e = write(f.Path, src, f.SHA256, f.Size)
		src.Close()
		if e != nil {
			fail(w, r, e)
			return
		}
	}
	if e = write("manifest.json", bytes.NewBufferString(body), data.Hash(body), int64(len(body))); e == nil {
		e = z.Close()
	}
	if e != nil {
		fail(w, r, e)
		return
	}
	if _, e = tmp.Seek(0, 0); e != nil {
		fail(w, r, e)
		return
	}
	info, e := tmp.Stat()
	if e != nil {
		fail(w, r, e)
		return
	}
	// Slow file verification / ZIP construction is complete. Recheck current
	// membership, fixed identity, declarations and DB wall clock immediately
	// before admitting this new download, including Range/conditional requests.
	check, e := s.Store.AdmitDeliveryDownload(r.Context(), p, chi.URLParam(r, "projectID"), r.URL.Query().Get("branchId"), chi.URLParam(r, "deliveryID"), domain.String(pack, "manifestSha256"))
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Asset-Use-Check-Digest", check.CheckDigest)
	w.Header().Set("X-Asset-Use-Checked-At", check.CheckedAt)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fmt.Sprintf("ORAFO-交付-D%d.zip", int(domain.Number(d, "ordinal")))}))
	w.Header().Set("X-Manifest-SHA256", domain.String(pack, "manifestSha256"))
	http.ServeContent(w, r, "delivery.zip", info.ModTime(), tmp)
}

func (s *Server) deliverySourceSnapshot(ctx context.Context, p data.Principal, project, branch, renderID, audioRenderID string) (domain.Snapshot, domain.DeliverySourceSummary, domain.Row, error) {
	if audioRenderID != "" {
		return s.Store.DeliveryAudioSourceSnapshot(ctx, p, project, branch, audioRenderID)
	}
	return s.Store.DeliverySourceSnapshot(ctx, p, project, branch, renderID)
}

type deliveryBoundWriter struct {
	ctx  context.Context
	w    io.Writer
	left int64
}

func (w *deliveryBoundWriter) Write(p []byte) (int, error) {
	if e := w.ctx.Err(); e != nil {
		return 0, e
	}
	if int64(len(p)) > w.left {
		return 0, domain.E("delivery_too_large", "音频固定包实际ZIP超过2 GiB上限")
	}
	n, e := w.w.Write(p)
	w.left -= int64(n)
	return n, e
}
