package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type previewEntry struct {
	key, path        string
	kind             string
	reservation      int64
	plan             domain.RenderPlan
	planV3           *domain.RenderPlanV3
	planV4           *domain.RenderPlanV4
	planV5           *domain.RenderPlanV5
	planV6           *domain.RenderPlanV6
	state            string
	proof            *PlanReport
	proofV5          *PlanReportV5
	proofV6          *PlanReportV6
	reason           *domain.PreviewReason
	created, expires time.Time
	interests        map[string]bool
	cancel           context.CancelFunc
	bytes            int64
}
type previewTicket struct {
	id, request, key string
	scope            domain.PreviewScope
	entry            *previewEntry
	cancelled        bool
	reason           *domain.PreviewReason
	created, expires time.Time
}
type PreviewManager struct {
	service          *PlanService
	mu               sync.Mutex
	tickets          map[string]*previewTicket
	requests         map[string]string
	entries          map[string]*previewEntry
	root             string
	closed           bool
	gcCancel         context.CancelFunc
	running          int
	workspaceRunning map[string]int
	bytes            int64
	reserved         int64
}

func NewPreviewManager(s *PlanService) *PreviewManager {
	return &PreviewManager{service: s, tickets: map[string]*previewTicket{}, requests: map[string]string{}, entries: map[string]*previewEntry{}, workspaceRunning: map[string]int{}}
}
func (m *PreviewManager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	if m.gcCancel != nil {
		m.gcCancel()
	}
	for _, e := range m.entries {
		if e.cancel != nil {
			e.cancel()
		}
	}
}
func previewKey(p data.Principal, project, branch, request string) string {
	return p.WorkspaceID + ":" + p.UserID + ":" + project + ":" + branch + ":" + request
}
func (m *PreviewManager) initRoot() error {
	if m.root != "" {
		return nil
	}
	root, e := filepath.Abs(filepath.Join(m.service.Assets.Root, "preview-cache-v2"))
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	resolved, e := filepath.EvalSymlinks(root)
	if e != nil || !strings.EqualFold(filepath.Clean(resolved), filepath.Clean(root)) {
		return domain.E("render_preview_unavailable", "派生缓存不能经过链接目录")
	}
	info, e := os.Lstat(root)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return domain.E("render_preview_unavailable", "派生缓存目录无效")
	}
	m.root = root
	// Lazy lifecycle: creating an HTTP server or reading a plan starts no worker.
	ctx, cancel := context.WithCancel(context.Background())
	m.gcCancel = cancel
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.mu.Lock()
				m.collect(time.Now())
				m.mu.Unlock()
			}
		}
	}()
	return nil
}
func (m *PreviewManager) safeRemove(file string) {
	if file == "" || m.root == "" {
		return
	}
	if !m.validRoot() {
		return
	}
	abs, e := filepath.Abs(file)
	if e != nil || filepath.Dir(abs) != m.root {
		return
	}
	if info, e := os.Lstat(abs); e == nil && info.Mode().IsRegular() {
		_ = os.Remove(abs)
	}
}
func (m *PreviewManager) validRoot() bool {
	info, e := os.Lstat(m.root)
	if e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	actual, e := filepath.EvalSymlinks(m.root)
	return e == nil && strings.EqualFold(filepath.Clean(actual), filepath.Clean(m.root))
}
func (m *PreviewManager) diskUsage() (int64, error) {
	if !m.validRoot() {
		return 0, domain.E("render_preview_unavailable", "预览缓存根目录已变化")
	}
	root, e := os.Open(m.root)
	if e != nil {
		return 0, e
	}
	defer root.Close()
	files, e := root.ReadDir(4097)
	if e != nil && !errors.Is(e, io.EOF) {
		return 0, e
	}
	if len(files) > 4096 {
		return 0, domain.E("render_preview_budget", "派生缓存文件数量超过检查预算")
	}
	var total int64
	for _, f := range files {
		if f.Type()&os.ModeSymlink != 0 {
			return 0, domain.E("render_preview_unavailable", "派生缓存包含链接")
		}
		if f.IsDir() {
			// Only our bounded filter/font work directories can exist here.
			if !strings.HasPrefix(f.Name(), "plan-render-") {
				return 0, domain.E("render_preview_unavailable", "派生缓存含未知目录")
			}
			n, e := previewWorkSize(filepath.Join(m.root, f.Name()))
			if e != nil {
				return 0, e
			}
			total += n
		} else {
			info, e := f.Info()
			if e != nil {
				return 0, e
			}
			total += info.Size()
		}
	}
	return total, nil
}
func (m *PreviewManager) evictUnused(needed int64) error {
	for {
		disk, e := m.diskUsage()
		if e != nil {
			return e
		}
		if disk+m.reserved+needed <= 2<<30 {
			return nil
		}
		var candidate *previewEntry
		for _, entry := range m.entries {
			if entry.state == "ready" && len(entry.interests) == 0 && (candidate == nil || entry.expires.Before(candidate.expires)) {
				candidate = entry
			}
		}
		if candidate == nil {
			return domain.E("render_preview_budget", "预览派生缓存已满，请等待未使用缓存到期")
		}
		m.safeRemove(candidate.path)
		m.bytes -= candidate.bytes
		delete(m.entries, candidate.key)
	}
}
func previewWorkSize(root string) (int64, error) {
	var total int64
	count := 0
	e := filepath.WalkDir(root, func(p string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		count++
		if count > 256 || d.Type()&os.ModeSymlink != 0 {
			return domain.E("render_preview_unavailable", "派生工作目录无效")
		}
		if !d.IsDir() {
			info, e := d.Info()
			if e != nil {
				return e
			}
			total += info.Size()
		}
		return nil
	})
	return total, e
}
func (m *PreviewManager) collect(now time.Time) {
	for id, t := range m.tickets {
		if !now.Before(t.expires) {
			delete(t.entry.interests, id)
			delete(m.requests, t.key)
			delete(m.tickets, id)
			if len(t.entry.interests) == 0 && t.entry.state == "preparing" {
				t.entry.reason = &domain.PreviewReason{Code: "interest_expired", Message: "准备请求已过期"}
				t.entry.state = "cancelling"
				t.entry.cancel()
			}
		}
	}
	for k, e := range m.entries {
		if e.state != "preparing" && e.state != "cancelling" && len(e.interests) == 0 && (now.After(e.expires) || e.state != "ready") {
			m.safeRemove(e.path)
			m.bytes -= e.bytes
			delete(m.entries, k)
		}
	}
	// Crash remnants are content derivatives, not originals. Never follow links
	// or recurse; only our generated UUID files inside this static root qualify.
	if m.root != "" && m.validRoot() {
		files, _ := os.ReadDir(m.root)
		for i, f := range files {
			if i >= 512 {
				break
			}
			if f.Type()&os.ModeSymlink != 0 {
				continue
			}
			if f.IsDir() {
				if strings.HasPrefix(f.Name(), "plan-render-") {
					dir := filepath.Join(m.root, f.Name())
					info, err := f.Info()
					if err == nil && now.Sub(info.ModTime()) > 15*time.Minute {
						// Fixed-root direct child, no links, bounded contents; never originals.
						if _, err = previewWorkSize(dir); err == nil && filepath.Dir(dir) == m.root {
							_ = os.RemoveAll(dir)
						}
					}
				}
				continue
			}
			ext := filepath.Ext(f.Name())
			if (ext != ".m4a" && ext != ".mp4") || !domain.ValidID(strings.TrimSuffix(f.Name(), ext)) {
				continue
			}
			info, e := f.Info()
			if e != nil || now.Sub(info.ModTime()) < 15*time.Minute {
				continue
			}
			file := filepath.Join(m.root, f.Name())
			used := false
			for _, entry := range m.entries {
				if entry.path == file {
					used = true
					break
				}
			}
			if !used {
				m.safeRemove(file)
			}
		}
	}
}
func (m *PreviewManager) response(t *previewTicket) previewResponse {
	e := t.entry
	status, reason := e.state, e.reason
	if t.cancelled {
		status = "cancelled"
		reason = t.reason
	}
	base := "/api/v1/projects/" + t.scope.ProjectID + "/render-preview/" + previewKind(e.kind) + "/tickets/" + t.id
	v := previewResponse{AudioPreviewResponse: domain.AudioPreviewResponse{SchemaVersion: 1, Scope: t.scope, RequestID: t.request, TicketID: t.id, Status: status, Plan: domain.RenderPlanSummary(e.plan), CreatedAt: t.created.UTC().Format(time.RFC3339Nano), ExpiresAt: t.expires.UTC().Format(time.RFC3339Nano), StatusURL: base + "?branchId=" + t.scope.BranchID, Reason: reason}}
	if e.planV6 != nil {
		v.SchemaVersion = 6
		v.Plan = domain.RenderPlanSummaryV6(*e.planV6)
	} else if e.planV5 != nil {
		v.SchemaVersion = 5
		v.Plan = domain.RenderPlanSummaryV5(*e.planV5)
	} else if e.planV4 != nil {
		v.SchemaVersion = 4
		v.Plan = domain.RenderPlanSummaryV4(*e.planV4)
	} else if e.planV3 != nil {
		v.SchemaVersion = 3
		v.Plan = domain.RenderPlanSummaryV3(*e.planV3)
	}
	if status == "preparing" {
		v.RetryAfterMs = 1000
	}
	if status == "ready" && e.proof != nil {
		a := e.proof.Audio
		v.Proxy = &domain.AudioProxy{URL: base + "/file?branchId=" + t.scope.BranchID, SHA256: e.proof.Output.SHA256, Size: e.proof.Output.Size, MIMEType: "audio/mp4", Codec: "aac-lc", Container: "m4a", BitRate: 192000, SampleRate: 48000, Channels: 2, DurationSamples: a.IntendedSamples, ProgramZeroSample: 0, EncoderDelaySamples: a.EncoderDelaySamples, PaddingSamples: a.PaddingSamples}
	}
	if isProgramPreview(e.kind) && v.Proxy != nil {
		v.programProxy = programProxy(v.Proxy, e.plan, e.proof)
	}
	return v
}
func (m *PreviewManager) prepare(ctx context.Context, p data.Principal, kind, project, branch, digest, request string) (previewResponse, error) {
	var zero previewResponse
	if !domain.ValidID(request) || !domain.ValidID(branch) || !domain.ValidSHA256(digest) {
		return zero, domain.E("invalid_argument", "准备身份或计划摘要无效")
	}
	// Resolve a known request before the separately bounded plan cache. A
	// completed/cancelled original request is never re-created by replay.
	key := previewRequestKey(kind, p, project, branch, request)
	m.mu.Lock()
	m.collect(time.Now())
	known := m.requests[key]
	m.mu.Unlock()
	if known != "" {
		prior, err := m.read(ctx, p, kind, project, branch, known, false)
		if err != nil {
			return zero, err
		}
		if prior.Plan.PlanDigest != digest {
			return zero, domain.E("idempotency_conflict", "同一个准备身份已用于另一份计划")
		}
		return prior, nil
	}
	plan, planV3, planV4, planV5, planV6, e := m.service.cachedPreview(ctx, p, kind, project, branch, digest)
	if e != nil {
		return zero, e
	}
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.collect(now)
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if m.closed {
		return zero, domain.E("render_preview_unavailable", "预览服务已停止")
	}
	if id := m.requests[key]; id != "" {
		t := m.tickets[id]
		if t.entry.plan.PlanDigest != digest {
			return zero, domain.E("idempotency_conflict", "同一个准备身份已用于另一份计划")
		}
		return m.response(t), nil
	}
	active, ws, actor := 0, 0, 0
	for _, t := range m.tickets {
		if t.cancelled {
			continue
		}
		active++
		if t.scope.WorkspaceID == p.WorkspaceID {
			ws++
		}
		if t.scope.UserID == p.UserID && t.scope.WorkspaceID == p.WorkspaceID {
			actor++
		}
	}
	if active >= 128 || ws >= 32 || actor >= 16 {
		return zero, domain.E("render_preview_busy", "节目声音预览请求已达到并发上限")
	}
	// Cancelled identities remain readable for idempotency, but are bounded too.
	if len(m.tickets) >= 1024 {
		return zero, domain.E("render_preview_busy", "待清理的预览身份已达上限")
	}
	ek := previewEntryKey(kind, plan)
	entry := m.entries[ek]
	if entry != nil && entry.state == "cancelling" {
		return zero, domain.E("render_preview_busy", "上一份预览计算正在停止，请稍后明确重试")
	}
	if entry != nil && (entry.state == "failed" || entry.state == "cancelled") {
		entry = nil
	}
	start := entry == nil
	if start {
		if m.running >= 2 || m.workspaceRunning[p.WorkspaceID] >= 1 {
			return zero, domain.E("render_preview_busy", "预览计算正在进行，请稍后明确重试")
		}
		if e = m.initRoot(); e != nil {
			return zero, e
		}
		reservation := previewReservation(kind, plan)
		if planV6 != nil {
			reservation = previewOutputLimit + previewWorkAllowanceV6(*planV6)
		} else if planV5 != nil {
			reservation = previewOutputLimit + previewWorkAllowanceV5(*planV5)
		} else if planV4 != nil {
			reservation = previewOutputLimit + previewWorkAllowanceV4(*planV4)
		} else if planV3 != nil {
			reservation = previewOutputLimit + previewWorkAllowanceV3(*planV3)
		}
		if e = m.evictUnused(reservation); e != nil {
			return zero, e
		}
		entry = &previewEntry{key: ek, kind: kind, reservation: reservation, plan: plan, state: "preparing", created: now, expires: now.Add(15 * time.Minute), interests: map[string]bool{}, path: filepath.Join(m.root, domain.ID()+previewExtension(kind))}
		entry.planV3 = planV3
		entry.planV4 = planV4
		entry.planV5 = planV5
		entry.planV6 = planV6
		m.entries[ek] = entry
		m.running++
		m.reserved += reservation
		m.workspaceRunning[p.WorkspaceID]++
	}
	expiry := now.Add(120 * time.Second)
	if entry.state == "ready" {
		expiry = now.Add(15 * time.Minute)
	}
	t := &previewTicket{id: domain.ID(), request: request, key: key, scope: domain.PreviewScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID, ProjectID: project, BranchID: branch}, entry: entry, created: now, expires: expiry}
	m.tickets[t.id] = t
	m.requests[key] = t.id
	entry.interests[t.id] = true
	entry.expires = now.Add(15 * time.Minute)
	if start {
		runCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		entry.cancel = cancel
		go m.compute(runCtx, p, entry)
	}
	return m.response(t), nil
}
func (m *PreviewManager) compute(ctx context.Context, p data.Principal, e *previewEntry) {
	var report PlanReport
	var reportV5 *PlanReportV5
	var reportV6 *PlanReportV6
	var err error
	if e.planV6 != nil {
		v, er := renderPreviewPlanV6(ctx, *e.planV6, m.service.Resolver(p), e.path, m.service.Compiler)
		reportV6, err = &v, er
		report = PlanReport{Report: v.Report, RenderPlan: v.RenderPlan, Audio: v.Audio, Output: v.Output, Toolchain: v.Toolchain.RenderExecutionProfile}
	} else if e.planV5 != nil {
		v, er := renderPreviewPlanV5(ctx, *e.planV5, m.service.Resolver(p), e.path, m.service.Compiler)
		reportV5, err = &v, er
		// Common lifecycle fields only. Keep the full V5 proof alongside it;
		// persisted V5 exports never decode or publish this legacy projection.
		report = PlanReport{Report: v.Report, RenderPlan: v.RenderPlan, Audio: v.Audio, Output: v.Output, Toolchain: v.Toolchain.RenderExecutionProfile}
	} else if e.planV4 != nil {
		report, err = renderPreviewPlanV4(ctx, *e.planV4, m.service.Resolver(p), e.path, m.service.Compiler)
	} else if e.planV3 != nil {
		report, err = renderPreviewPlanV3(ctx, *e.planV3, m.service.Resolver(p), e.path, m.service.Compiler)
	} else {
		report, err = renderPreviewPlan(ctx, e.plan, m.service.Resolver(p), e.path, m.service.Compiler, previewKind(e.kind) != domain.ProgramPreviewKind)
	}
	if err == nil {
		err = m.service.Store.RecheckRenderPlan(ctx, p, e.plan.Scope)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	defer e.cancel()
	m.running--
	m.reserved -= e.reservation
	m.workspaceRunning[p.WorkspaceID]--
	if err == nil {
		err = ctx.Err()
	}
	if err != nil || len(e.interests) == 0 || m.closed {
		e.state = "failed"
		code, message := "render_failed", "节目预览计算失败，未发布部分结果"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			code, message = "render_deadline", "节目预览计算超过 90 秒预算"
		} else if errors.Is(ctx.Err(), context.Canceled) || len(e.interests) == 0 {
			e.state = "cancelled"
			code, message = "user_cancelled", "节目预览准备已取消"
		}
		if de, ok := err.(*domain.Error); ok {
			code, message = de.Code, de.Message
		}
		if e.reason == nil {
			e.reason = &domain.PreviewReason{Code: code, Message: message}
		}
		m.safeRemove(e.path)
	} else {
		e.state = "ready"
		e.proof = &report
		e.proofV5 = reportV5
		e.proofV6 = reportV6
		e.bytes = report.Output.Size
		m.bytes += e.bytes
	}
	for id := range e.interests {
		if t := m.tickets[id]; t != nil {
			t.expires = time.Now().Add(15 * time.Minute)
		}
	}
	e.expires = time.Now().Add(15 * time.Minute)
}
func (m *PreviewManager) lookupKind(p data.Principal, kind, project, branch, id string, byRequest bool) (*previewTicket, error) {
	if byRequest {
		id = m.requests[previewRequestKey(kind, p, project, branch, id)]
	}
	t := m.tickets[id]
	if t == nil || t.entry == nil || previewKind(t.entry.kind) != previewKind(kind) || !time.Now().Before(t.expires) || t.scope != (domain.PreviewScope{WorkspaceID: p.WorkspaceID, UserID: p.UserID, ProjectID: project, BranchID: branch}) {
		return nil, domain.E("render_preview_not_found", "原准备身份不存在、已到期或服务已重启")
	}
	return t, nil
}
func (m *PreviewManager) read(ctx context.Context, p data.Principal, kind, project, branch, id string, byRequest bool) (previewResponse, error) {
	var zero previewResponse
	m.mu.Lock()
	m.collect(time.Now())
	t, e := m.lookupKind(p, kind, project, branch, id, byRequest)
	if e != nil {
		m.mu.Unlock()
		return zero, e
	}
	scope := t.entry.plan.Scope
	m.mu.Unlock()
	if e = m.service.Store.RecheckRenderPlan(ctx, p, scope); e != nil {
		return zero, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t, e = m.lookupKind(p, kind, project, branch, id, byRequest)
	if e != nil {
		return zero, e
	}
	return m.response(t), nil
}
func (m *PreviewManager) cancel(ctx context.Context, p data.Principal, kind, project, branch, id string, byRequest bool) (previewResponse, error) {
	var zero previewResponse
	if e := m.service.Store.CheckProject(ctx, p, project); e != nil {
		return zero, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.collect(time.Now())
	t, e := m.lookupKind(p, kind, project, branch, id, byRequest)
	if e != nil {
		return zero, e
	}
	t.cancelled = true
	t.reason = &domain.PreviewReason{Code: "user_cancelled", Message: "此播放请求已取消"}
	delete(t.entry.interests, t.id)
	if len(t.entry.interests) == 0 && t.entry.state == "preparing" {
		t.entry.state = "cancelling"
		t.entry.cancel()
	}
	return m.response(t), nil
}
func (m *PreviewManager) file(ctx context.Context, p data.Principal, kind, project, branch, id string) (*os.File, previewResponse, error) {
	v, e := m.read(ctx, p, kind, project, branch, id, false)
	if e != nil {
		return nil, v, e
	}
	if v.Status != "ready" || v.Proxy == nil {
		return nil, v, domain.E("render_preview_not_ready", "预览代理尚未完成或已取消")
	}
	m.mu.Lock()
	t, e := m.lookupKind(p, kind, project, branch, id, false)
	var file string
	if e == nil {
		file = t.entry.path
	}
	m.mu.Unlock()
	if e != nil {
		return nil, v, e
	}
	if filepath.Dir(file) != m.root || !m.validRoot() {
		return nil, v, domain.E("render_preview_unavailable", "缓存文件位置无效")
	}
	info, e := os.Lstat(file)
	if e != nil || !info.Mode().IsRegular() {
		return nil, v, domain.E("render_preview_not_found", "预览缓存已过期")
	}
	sum, size, e := objectstore.HashFileContext(ctx, file)
	if e != nil || sum != v.Proxy.SHA256 || size != v.Proxy.Size {
		return nil, v, domain.E("render_preview_unavailable", "预览缓存完整性核验失败")
	}
	f, e := os.Open(file)
	if e != nil {
		return nil, v, fmt.Errorf("open validated preview: %w", e)
	}
	latest, e := m.read(ctx, p, kind, project, branch, id, false)
	if e != nil {
		f.Close()
		return nil, v, e
	}
	if latest.Status != "ready" || latest.Proxy == nil || latest.Proxy.SHA256 != v.Proxy.SHA256 || latest.Proxy.Size != v.Proxy.Size {
		f.Close()
		return nil, v, domain.E("render_preview_not_ready", "预览请求已取消或失效")
	}
	return f, v, nil
}
