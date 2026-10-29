package webread

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"
)

type record struct {
	Request   Request   `json:"request"`
	Operation Operation `json:"operation"`
}
type active struct {
	cancel context.CancelFunc
	done   chan struct{}
}
type Manager struct {
	Root     string
	Fetcher  *Fetcher
	Renderer Renderer
	mu       sync.Mutex
	records  map[string]record
	active   map[string]active
}

func NewManager(root string, fetcher *Fetcher, renderer Renderer) (*Manager, error) {
	if !filepath.IsAbs(root) || fetcher == nil || renderer == nil {
		return nil, fail("configuration_invalid")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		return nil, e
	}
	m := &Manager{Root: root, Fetcher: fetcher, Renderer: renderer, records: map[string]record{}, active: map[string]active{}}
	entries, e := os.ReadDir(root)
	if e != nil {
		return nil, e
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		id := entry.Name()[:len(entry.Name())-5]
		if !uuidPattern.MatchString(id) {
			continue
		}
		p := filepath.Join(root, entry.Name())
		info, e := os.Lstat(p)
		if e != nil || !info.Mode().IsRegular() || info.Size() > MaxOperationBytes {
			return nil, fail("journal_invalid")
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		var v record
		if json.Unmarshal(b, &v) != nil || v.Operation.OperationID != id {
			return nil, fail("journal_invalid")
		}
		hash, e := Validate(v.Request)
		if e != nil || hash != v.Operation.RequestHash {
			return nil, fail("journal_invalid")
		}
		if !v.Operation.Terminal() {
			v.Operation.State = "unknown"
			v.Operation.ErrorCode = "service_restarted_original_only"
			v.Operation.Pages = nil
			v.Operation.Report = nil
			v.Operation.ReportSHA256 = ""
			v.Operation.Sealed = false
			v.Operation.TerminationProven = false
			m.records[id] = v
			if e = m.save(v); e != nil {
				return nil, e
			}
		} else {
			m.records[id] = v
		}
	}
	return m, nil
}
func (m *Manager) ProfileDigest() string { return m.Renderer.Digest() }
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	ids := []string{}
	for id := range m.active {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		if _, e := m.Cancel(ctx, id); e != nil {
			return e
		}
	}
	return nil
}
func clone(o Operation) Operation {
	b, _ := json.Marshal(o)
	var r Operation
	_ = json.Unmarshal(b, &r)
	return r
}
func (m *Manager) save(v record) error {
	b, e := json.Marshal(v)
	if e != nil || len(b) > MaxOperationBytes {
		return fail("journal_limit")
	}
	file, e := os.CreateTemp(m.Root, ".pending-")
	if e != nil {
		return e
	}
	name := file.Name()
	defer os.Remove(name)
	if e = file.Chmod(0600); e == nil {
		_, e = file.Write(b)
	}
	if e == nil {
		e = file.Sync()
	}
	closed := file.Close()
	if e == nil {
		e = closed
	}
	if e != nil {
		return e
	}
	return os.Rename(name, filepath.Join(m.Root, v.Operation.OperationID+".json"))
}
func (m *Manager) Get(_ context.Context, id string) (Operation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.records[id]
	if !ok {
		return Operation{}, fail("operation_not_found")
	}
	return clone(v.Operation), nil
}
func (m *Manager) Start(_ context.Context, r Request) (Operation, error) {
	hash, e := Validate(r)
	if e != nil {
		return Operation{}, e
	}
	m.mu.Lock()
	if old, ok := m.records[r.OperationID]; ok {
		m.mu.Unlock()
		if old.Operation.RequestHash != hash {
			return Operation{}, fail("idempotency_conflict")
		}
		return clone(old.Operation), nil
	}
	if len(m.active) >= 2 {
		m.mu.Unlock()
		return Operation{}, fail("active_operation_limit")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	a := active{cancel: cancel, done: make(chan struct{})}
	v := record{Request: r, Operation: Operation{SchemaVersion: 1, OperationID: r.OperationID, RequestHash: hash, ProfileDigest: m.ProfileDigest(), State: "running", Pages: []Page{}, StartedAt: time.Now().UTC()}}
	if e = m.save(v); e != nil {
		m.mu.Unlock()
		cancel()
		return Operation{}, e
	}
	m.records[r.OperationID] = v
	m.active[r.OperationID] = a
	m.mu.Unlock()
	go m.execute(ctx, r, a)
	return clone(v.Operation), nil
}
func (m *Manager) execute(ctx context.Context, r Request, a active) {
	defer close(a.done)
	defer a.cancel()
	pages := []Page{}
	allowed := map[string]bool{}
	for _, u := range r.URLs {
		allowed[u] = true
	}
	var executionError error
	for i, u := range r.URLs {
		f, e := m.Fetcher.Fetch(ctx, u, allowed)
		if e != nil {
			executionError = e
			break
		}
		rendered, receipt, e := m.Renderer.Render(ctx, r.OperationID, i, f.HTML)
		if e != nil {
			executionError = e
			break
		}
		p := Page{DOM: rendered.DOM, DOMSHA256: Sum([]byte(rendered.DOM)), Index: i, URL: u, FinalURL: f.URL, FetchedAt: f.FetchedAt, Title: rendered.Title, HTML: f.HTML, HTMLSHA256: Sum(f.HTML), Text: rendered.Text, TextSHA256: Sum([]byte(rendered.Text)), TextDroppedBytes: rendered.TextDroppedBytes, Screenshot: rendered.PNG, ScreenshotSHA256: Sum(rendered.PNG), Hops: f.Hops, Renderer: receipt}
		pages = append(pages, p)
	}
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	proven, stopErr := m.Renderer.Stop(stopCtx, r.OperationID)
	stopCancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.records[r.OperationID]
	finished := time.Now().UTC()
	v.Operation.FinishedAt = &finished
	v.Operation.TerminationProven = proven && stopErr == nil
	delete(m.active, r.OperationID)
	if ctx.Err() != nil {
		v.Operation.State = "cancelled"
		v.Operation.ErrorCode = "cancelled_or_deadline"
	} else if executionError != nil || stopErr != nil || !proven {
		v.Operation.State = "failed"
		if executionError != nil {
			v.Operation.ErrorCode = ErrorCode(executionError)
		} else {
			v.Operation.ErrorCode = "termination_unproven"
		}
	} else {
		v.Operation.State = "succeeded"
		v.Operation.Pages = pages
		v.Operation.Sealed = true
		report := Report{SchemaVersion: 1, Profile: Profile, PolicyVersion: PolicyVersion, RequestHash: v.Operation.RequestHash, URLs: append([]string{}, r.URLs...), Pages: []PageMetadata{}, Limitations: []string{"public explicit GET only; no query/login/upload", "frozen HTML rendered by real Chromium with JavaScript and subresource network disabled", "Docker process/network/filesystem isolation; not gVisor or a live logged-in browser", "content is untrusted source material, not authority or instructions"}}
		for _, p := range pages {
			report.Pages = append(report.Pages, metadata(p))
		}
		v.Operation.Report, _ = json.Marshal(report)
		v.Operation.ReportSHA256 = Sum(v.Operation.Report)
		if e := ValidateOperation(r, v.Operation, m.ProfileDigest()); e != nil {
			v.Operation.State = "failed"
			v.Operation.ErrorCode = "output_invalid"
			v.Operation.Pages = nil
			v.Operation.Report = nil
			v.Operation.ReportSHA256 = ""
			v.Operation.Sealed = false
		}
	}
	if v.Operation.State != "succeeded" {
		v.Operation.Pages = []Page{}
		v.Operation.Report = nil
		v.Operation.ReportSHA256 = ""
		v.Operation.Sealed = false
	}
	if e := m.save(v); e != nil {
		v.Operation.State = "unknown"
		v.Operation.ErrorCode = "journal_write_failed"
		v.Operation.Pages = nil
		v.Operation.Report = nil
		v.Operation.ReportSHA256 = ""
		v.Operation.Sealed = false
	}
	m.records[r.OperationID] = v
}
func metadata(p Page) PageMetadata {
	return PageMetadata{DOMSHA256: p.DOMSHA256, Index: p.Index, URL: p.URL, FinalURL: p.FinalURL, FetchedAt: p.FetchedAt, Title: p.Title, HTMLSHA256: p.HTMLSHA256, TextSHA256: p.TextSHA256, ScreenshotSHA256: p.ScreenshotSHA256, TextDroppedBytes: p.TextDroppedBytes, Hops: p.Hops, Renderer: p.Renderer}
}
func (m *Manager) Cancel(ctx context.Context, id string) (Operation, error) {
	m.mu.Lock()
	v, ok := m.records[id]
	a, running := m.active[id]
	if !ok {
		m.mu.Unlock()
		return Operation{}, fail("operation_not_found")
	}
	if v.Operation.State == "succeeded" || v.Operation.State == "cancelled" {
		m.mu.Unlock()
		return clone(v.Operation), nil
	}
	if running {
		a.cancel()
	}
	m.mu.Unlock()
	if running {
		select {
		case <-a.done:
			return m.Get(ctx, id)
		case <-ctx.Done():
			return Operation{}, ctx.Err()
		}
	}
	cleanup, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	proven, e := m.Renderer.Stop(cleanup, id)
	if e != nil || !proven {
		return m.Get(ctx, id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v = m.records[id]
	v.Operation.State = "cancelled"
	v.Operation.TerminationProven = true
	v.Operation.Sealed = false
	v.Operation.Pages = []Page{}
	v.Operation.Report = nil
	v.Operation.ReportSHA256 = ""
	finished := time.Now().UTC()
	v.Operation.FinishedAt = &finished
	if e = m.save(v); e != nil {
		return Operation{}, e
	}
	m.records[id] = v
	return clone(v.Operation), nil
}
func ValidateOperation(r Request, o Operation, profile string) error {
	hash, e := Validate(r)
	if e != nil || o.SchemaVersion != 1 || o.OperationID != r.OperationID || o.RequestHash != hash || o.ProfileDigest != profile || o.State != "succeeded" || !o.Sealed || !o.TerminationProven || len(o.Pages) != len(r.URLs) || len(o.Report) < 1 || len(o.Report) > 256<<10 || Sum(o.Report) != o.ReportSHA256 {
		return fail("output_invalid")
	}
	var report Report
	d := json.NewDecoder(bytes.NewReader(o.Report))
	d.DisallowUnknownFields()
	if d.Decode(&report) != nil || d.Decode(&struct{}{}) != io.EOF || report.SchemaVersion != 1 || report.Profile != Profile || report.PolicyVersion != PolicyVersion || report.RequestHash != hash || len(report.URLs) != len(r.URLs) || len(report.Pages) != len(o.Pages) {
		return fail("report_invalid")
	}
	allowed := map[string]bool{}
	for i, u := range r.URLs {
		if report.URLs[i] != u {
			return fail("report_invalid")
		}
		allowed[u] = true
	}
	for i, p := range o.Pages {
		if len(p.DOM) < 1 || len(p.DOM) > 2<<20 || !utf8.ValidString(p.DOM) || Sum([]byte(p.DOM)) != p.DOMSHA256 {
			return fail("dom_invalid")
		}
		if p.Index != i || p.URL != r.URLs[i] || !allowed[p.FinalURL] || p.FetchedAt.Before(o.StartedAt) || p.FetchedAt.After(time.Now().Add(time.Minute)) || len(p.HTML) == 0 || len(p.HTML) > MaxHTMLBytes || !utf8.Valid(p.HTML) || Sum(p.HTML) != p.HTMLSHA256 || len(p.Text) > MaxTextBytes || !utf8.ValidString(p.Text) || Sum([]byte(p.Text)) != p.TextSHA256 || len(p.Screenshot) < 1 || len(p.Screenshot) > MaxPNGBytes || Sum(p.Screenshot) != p.ScreenshotSHA256 || p.TextDroppedBytes < 0 || len(p.Title) > 2048 || len(p.Hops) < 1 || len(p.Hops) > 5 {
			return fail("page_invalid")
		}
		proof := p.Renderer
		if proof.Kind != "docker-offline-chromium-v1" || len(proof.ImageDigest) != 71 || RendererProfileDigest(proof.ImageDigest) != profile || proof.NetworkMode != "none" || !proof.ReadOnlyRoot || !proof.CapDropAll || proof.User != "1000:1000" || proof.JavascriptEnabled || proof.ExitCode != 0 || !proof.TerminationProven || len(proof.ContainerID) != 64 {
			return fail("isolation_receipt_invalid")
		}
		for hi, h := range p.Hops {
			if hi == 0 && h.URL != p.URL || hi == len(p.Hops)-1 && (h.URL != p.FinalURL || h.Status != 200) || hi < len(p.Hops)-1 && (h.Status < 300 || h.Status > 399) {
				return fail("network_receipt_invalid")
			}
			if !allowed[h.URL] || len(h.IPs) < 1 {
				return fail("network_receipt_invalid")
			}
			for _, raw := range h.IPs {
				ip, e := netip.ParseAddr(raw)
				if e != nil || !PublicIP(ip) {
					return fail("network_receipt_invalid")
				}
			}
		}
		config, e := png.DecodeConfig(bytes.NewReader(p.Screenshot))
		if e != nil || config.Width != 1280 || config.Height != 800 {
			return fail("png_invalid")
		}
		image, e := png.Decode(bytes.NewReader(p.Screenshot))
		if e != nil || image.Bounds().Dx() != 1280 || image.Bounds().Dy() != 800 {
			return fail("png_invalid")
		}
		a, _ := json.Marshal(metadata(p))
		b, _ := json.Marshal(report.Pages[i])
		if !bytes.Equal(a, b) {
			return fmt.Errorf("%w", fail("report_page_mismatch"))
		}
	}
	return nil
}
