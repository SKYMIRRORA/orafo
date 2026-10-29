package media

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type UgcLipsyncAssetStore interface {
	ReferenceVideoAssetResolver
	RegisterOperationInBranchWithProvenance(context.Context, data.Principal, string, string, string, string, string, string, io.Reader, domain.Row) (domain.Asset, domain.Take, error)
}

type UgcLipsyncStore interface {
	VideoEnhancementStore
	AssetTrashState(context.Context, data.Principal, string) (data.AssetTrashState, error)
}

type UgcLipsyncService struct {
	Store  UgcLipsyncStore
	Assets UgcLipsyncAssetStore
	Root   string
	Config UgcLipsyncConfig
}

var ugcLipsyncSlots = make(chan struct{}, 1)

func NewUgcLipsyncService(store *data.Store, a *assets.Service) *UgcLipsyncService {
	return &UgcLipsyncService{Store: store, Assets: a, Root: a.Root, Config: UgcLipsyncConfigFromEnv()}
}

func (s *UgcLipsyncService) authorize(ctx context.Context, p data.Principal, project, branch string, write bool) error {
	for _, id := range []string{p.UserID, p.WorkspaceID, project, branch} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("invalid_argument", "口型同步范围必须使用规范UUID")
		}
	}
	if s.Store == nil || s.Assets == nil {
		return domain.E("capability_unavailable", "本地口型同步服务不可用")
	}
	if write {
		if e := s.Store.CheckVideoEnhancementWrite(ctx, p, project); e != nil {
			return e
		}
	}
	if e := s.Store.CheckProject(ctx, p, project); e != nil {
		return e
	}
	snap, e := s.Store.SnapshotBranch(ctx, p, project, branch)
	if e != nil {
		return e
	}
	if snap.Project.ID != project || snap.Project.BranchID != branch || snap.Project.WorkspaceID != p.WorkspaceID {
		return domain.E("forbidden", "口型同步分支与当前工程不匹配")
	}
	return nil
}

func ugcLipsyncSecureDir(root string, parts ...string) (string, error) {
	base, e := filepath.Abs(root)
	if e != nil {
		return "", e
	}
	if e = os.MkdirAll(base, 0700); e != nil {
		return "", e
	}
	real, e := filepath.EvalSymlinks(base)
	if e != nil || filepath.Clean(real) != filepath.Clean(base) {
		return "", domain.E("capability_unavailable", "口型同步存储目录不能经过符号链接")
	}
	for _, part := range parts {
		if part != "operations" && part != "ugc-lipsync" && !domain.ValidProjectRecipeID(part) {
			return "", domain.E("invalid_argument", "口型同步目录身份无效")
		}
		base = filepath.Join(base, part)
		if e = os.Mkdir(base, 0700); e != nil && !errors.Is(e, os.ErrExist) {
			return "", e
		}
		st, e := os.Lstat(base)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return "", domain.E("capability_unavailable", "口型同步目录身份无效")
		}
	}
	return base, nil
}

func (s *UgcLipsyncService) jobDir(p data.Principal, id string) (string, error) {
	return ugcLipsyncSecureDir(s.Root, "operations", "ugc-lipsync", p.WorkspaceID, p.UserID, id)
}

func (s *UgcLipsyncService) existingJobDir(p data.Principal, id string) (string, error) {
	base, e := filepath.Abs(s.Root)
	if e != nil {
		return "", e
	}
	real, e := filepath.EvalSymlinks(base)
	if errors.Is(e, os.ErrNotExist) {
		return "", domain.E("not_found", "原口型同步任务不存在，请保留原任务ID核对")
	}
	if e != nil || filepath.Clean(real) != filepath.Clean(base) {
		return "", domain.E("capability_unavailable", "口型同步存储目录身份无效")
	}
	for _, part := range []string{"operations", "ugc-lipsync", p.WorkspaceID, p.UserID, id} {
		base = filepath.Join(base, part)
		st, er := os.Lstat(base)
		if errors.Is(er, os.ErrNotExist) {
			return "", domain.E("not_found", "原口型同步任务不存在，请保留原任务ID核对")
		}
		if er != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return "", domain.E("capability_unavailable", "口型同步目录身份无效")
		}
	}
	return base, nil
}

func ugcLipsyncWrite(dir string, op UgcLipsyncOperation, exclusive bool) error {
	b, e := json.Marshal(op)
	if e != nil {
		return e
	}
	if exclusive {
		f, e := os.OpenFile(filepath.Join(dir, "receipt.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = f.Write(b)
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e != nil {
			return e
		}
		return ce
	}
	f, e := os.CreateTemp(dir, "receipt-*")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(tmp, filepath.Join(dir, "receipt.json"))
}

func ugcLipsyncRead(dir string) (UgcLipsyncOperation, error) {
	var op UgcLipsyncOperation
	file := filepath.Join(dir, "receipt.json")
	st, e := os.Lstat(file)
	if errors.Is(e, os.ErrNotExist) {
		return op, domain.E("not_found", "原口型同步任务不存在，请保留原任务ID核对")
	}
	if e != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return op, domain.E("conflict", "原视频任务回执无法核对，不能重新派发")
	}
	b, e := os.ReadFile(file)
	if e != nil {
		return op, e
	}
	if json.Unmarshal(b, &op) != nil {
		return op, domain.E("conflict", "原视频任务回执不完整，不能重新派发")
	}
	return op, nil
}

func ugcLipsyncDigest(op UgcLipsyncOperation) string {
	return referenceDigest(struct {
		ID, ProjectID, BranchID, ActorID, WorkspaceID, Engine, Profile string
		Video, Audio                                                   UgcLipsyncSource
		VideoFacts                                                     VideoEnhancementFacts
		AudioFacts                                                     UgcLipsyncAudioFacts
	}{op.ID, op.ProjectID, op.BranchID, op.ActorID, op.WorkspaceID, op.Engine, op.ProfileDigest, op.Video, op.Audio, op.VideoFacts, op.AudioFacts})
}

func (s *UgcLipsyncService) read(ctx context.Context, p data.Principal, project, branch, id string) (UgcLipsyncOperation, string, error) {
	var op UgcLipsyncOperation
	if !domain.ValidProjectRecipeID(id) {
		return op, "", domain.E("invalid_argument", "原任务ID无效")
	}
	if e := s.authorize(ctx, p, project, branch, false); e != nil {
		return op, "", e
	}
	dir, e := s.existingJobDir(p, id)
	if e != nil {
		return op, "", e
	}
	op, e = ugcLipsyncRead(dir)
	if e != nil {
		return op, dir, e
	}
	if op.ID != id || op.ProjectID != project || op.BranchID != branch || op.ActorID != p.UserID || op.WorkspaceID != p.WorkspaceID || ugcLipsyncDigest(op) != op.Digest {
		return UgcLipsyncOperation{}, dir, domain.E("forbidden", "原任务与当前身份、工程或固定参数不一致")
	}
	return op, dir, nil
}

func (s *UgcLipsyncService) Get(ctx context.Context, p data.Principal, project, branch, id string) (UgcLipsyncOperation, error) {
	op, dir, e := s.read(ctx, p, project, branch, id)
	if e != nil {
		return op, e
	}
	if op.State == "unknown" || op.State == "running" {
		if recovered, found, er := s.reconcile(ctx, p, op); er != nil {
			return op, er
		} else if found {
			// GET recovers only an already imported original; it never submits a
			// new command, invokes an engine, or changes adoption.
			return recovered, nil
		}
	}
	if op.State == "running" || op.State == "prepared" {
		lock, e := os.Stat(filepath.Join(dir, "execute.lock"))
		if (op.State == "running" && e != nil) || (e == nil && time.Since(lock.ModTime()) > 30*time.Second) {
			op.State = "unknown"
			op.Error = "执行回执中断；只核对原任务，不自动重新处理或生成新任务"
		}
	}
	return op, nil
}

func (s *UgcLipsyncService) Prepare(ctx context.Context, p data.Principal, project string, in UgcLipsyncPrepare) (UgcLipsyncOperation, error) {
	var op UgcLipsyncOperation
	if e := in.Validate(); e != nil {
		return op, e
	}
	if e := s.authorize(ctx, p, project, in.BranchID, true); e != nil {
		return op, e
	}
	dir, e := s.jobDir(p, in.OperationID)
	if e != nil {
		return op, e
	}
	if prior, er := ugcLipsyncRead(dir); er == nil {
		if prior.ProjectID != project || prior.BranchID != in.BranchID || prior.Video.AssetID != in.VideoAssetID || prior.Audio.AssetID != in.AudioAssetID {
			return op, domain.E("conflict", "这个任务ID已绑定另一份来源或处理参数")
		}
		return s.Get(ctx, p, project, in.BranchID, in.OperationID)
	} else {
		var de *domain.Error
		if !errors.As(er, &de) || de.Code != "not_found" {
			return op, er
		}
	}
	profile, e := s.Config.profile(ctx)
	if e != nil {
		return op, e
	}
	snap, e := s.Store.SnapshotBranch(ctx, p, project, in.BranchID)
	if e != nil {
		return op, e
	}
	video, e := ugcLipsyncPin(p, project, in.BranchID, in.VideoAssetID, snap, false)
	if e != nil {
		return op, e
	}
	audio, e := ugcLipsyncPin(p, project, in.BranchID, in.AudioAssetID, snap, true)
	if e != nil {
		return op, e
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	work, e := os.MkdirTemp(dir, "prepare-*")
	if e != nil {
		return op, e
	}
	defer os.RemoveAll(work)
	input, e := s.copySource(ctx, p, video, work)
	if e != nil {
		return op, e
	}
	facts, e := videoEnhancementProbe(ctx, profile.videoEnhancementProfile, work, input)
	if e != nil {
		return op, e
	}
	audioInput, e := s.copySource(ctx, p, audio, work)
	if e != nil {
		return op, e
	}
	audioFacts, e := ugcLipsyncAudioProbe(ctx, profile, work, audioInput, audio.MIMEType)
	if e != nil {
		return op, e
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	op = UgcLipsyncOperation{ID: in.OperationID, ProjectID: project, BranchID: in.BranchID, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, State: "prepared", Video: video, Audio: audio, VideoFacts: facts, AudioFacts: audioFacts, Engine: profile.Engine, ProfileDigest: profile.Digest, CreatedAt: now, UpdatedAt: now}
	if e = ugcLipsyncTarget(op); e != nil {
		return op, e
	}
	op.Digest = ugcLipsyncDigest(op)
	if e = s.sourcesCurrent(ctx, p, op); e != nil {
		return op, e
	}
	if e = s.Store.CheckVideoEnhancementWrite(ctx, p, project); e != nil {
		return op, e
	}
	if e = ugcLipsyncWrite(dir, op, true); errors.Is(e, os.ErrExist) {
		return s.Prepare(ctx, p, project, in)
	}
	return op, e
}

func ugcLipsyncGate(dir string) (func(), error) {
	file := filepath.Join(dir, "publication.lock")
	f, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return nil, domain.E("conflict", "原任务正在登记结果，请查询原任务状态")
	}
	f.Close()
	return func() { os.Remove(file) }, nil
}

func (s *UgcLipsyncService) Cancel(ctx context.Context, p data.Principal, project, branch, id string) (UgcLipsyncOperation, error) {
	op, dir, e := s.read(ctx, p, project, branch, id)
	if e != nil {
		return op, e
	}
	if e = s.Store.CheckVideoEnhancementWrite(ctx, p, project); e != nil {
		return op, e
	}
	if op.State != "prepared" && op.State != "running" {
		return s.Get(ctx, p, project, branch, id)
	}
	done, e := ugcLipsyncGate(dir)
	if e != nil {
		return op, e
	}
	defer done()
	op, e = ugcLipsyncRead(dir)
	if e != nil {
		return op, e
	}
	if op.State != "prepared" && op.State != "running" {
		return op, nil
	}
	if e = os.WriteFile(filepath.Join(dir, "cancel"), []byte("cancel\n"), 0600); e != nil {
		return op, e
	}
	if op.State == "prepared" {
		op.State = "cancelled"
		op.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		e = ugcLipsyncWrite(dir, op, false)
	}
	return op, e
}

func (s *UgcLipsyncService) Execute(ctx context.Context, p data.Principal, project, branch, id, digest string) (UgcLipsyncOperation, error) {
	op, dir, e := s.read(ctx, p, project, branch, id)
	if e != nil {
		return op, e
	}
	if digest == "" || digest != op.Digest {
		return op, domain.E("conflict", "口型同步批准与当前固定参数不一致，请重读原任务")
	}
	if op.State != "prepared" {
		return s.Get(ctx, p, project, branch, id)
	}
	if _, claimed := os.Stat(filepath.Join(dir, "execute.lock")); claimed == nil {
		return s.Get(ctx, p, project, branch, id)
	}
	if e = s.Store.CheckVideoEnhancementWrite(ctx, p, project); e != nil {
		return op, e
	}
	profile, e := s.Config.profile(ctx)
	if e != nil {
		return op, e
	}
	if profile.Digest != op.ProfileDigest {
		return op, domain.E("conflict", "AI引擎或模型权重已改变，请重新准备另一份明确任务")
	}
	select {
	case ugcLipsyncSlots <- struct{}{}:
		defer func() { <-ugcLipsyncSlots }()
	default:
		return op, domain.E("conflict", "本地口型同步正在使用中，请稍后确认原任务")
	}
	claimDone, e := ugcLipsyncGate(dir)
	if e != nil {
		return op, e
	}
	lock, e := os.OpenFile(filepath.Join(dir, "execute.lock"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		claimDone()
		return s.Get(ctx, p, project, branch, id)
	}
	lock.Close()
	// Durable running claim is never removed: a lost response cannot execute again.
	op, e = ugcLipsyncRead(dir)
	if e != nil {
		claimDone()
		return op, e
	}
	if op.State != "prepared" {
		claimDone()
		return op, nil
	}
	op.State = "running"
	op.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	e = ugcLipsyncWrite(dir, op, false)
	claimDone()
	if e != nil {
		return op, e
	}
	run, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	monitored := make(chan struct{})
	defer func() { cancel(); <-monitored }()
	go func() {
		defer close(monitored)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-run.Done():
				return
			case <-tick.C:
				if _, er := os.Stat(filepath.Join(dir, "cancel")); er == nil {
					cancel()
					return
				}
				if s.Store.CheckVideoEnhancementWrite(run, p, project) != nil || s.sourcesCurrent(run, p, op) != nil {
					cancel()
					return
				}
				var total int64
				er := filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
					if e != nil {
						return e
					}
					if d.Type()&os.ModeSymlink != 0 {
						return domain.E("forbidden", "处理目录包含符号链接")
					}
					if !d.IsDir() {
						st, e := d.Info()
						if e != nil {
							return e
						}
						total += st.Size()
						if total > 2<<30 {
							return domain.E("file_too_large", "本地处理超过2GiB工作空间")
						}
					}
					return nil
				})
				if er != nil {
					cancel()
					return
				}
				now := time.Now()
				os.Chtimes(filepath.Join(dir, "execute.lock"), now, now)
			}
		}
	}()
	work, e := os.MkdirTemp(dir, "execution-*")
	if e != nil {
		return s.finish(dir, op, "failed", "无法准备本地处理空间")
	}
	defer os.RemoveAll(work)
	input, e := s.copySource(run, p, op.Video, work)
	if e != nil {
		return s.finish(dir, op, "failed", "固定视频来源已改变或无法读取")
	}
	facts, e := videoEnhancementProbe(run, profile.videoEnhancementProfile, work, input)
	if e != nil || facts != op.VideoFacts {
		return s.finish(dir, op, "failed", "原片实际媒体事实与批准时不同")
	}
	audioInput, e := s.copySource(run, p, op.Audio, work)
	if e != nil {
		return s.finish(dir, op, "failed", "固定声音来源已改变或无法读取")
	}
	audioFacts, e := ugcLipsyncAudioProbe(run, profile, work, audioInput, op.Audio.MIMEType)
	if e != nil || audioFacts != op.AudioFacts {
		return s.finish(dir, op, "failed", "声音事实与批准时不同")
	}
	output, actual, e := ugcLipsyncRender(run, profile, op, work, input, audioInput)
	if e != nil {
		state := "failed"
		message := "AI口型同步未完成，原片未被替换"
		var mediaError *domain.Error
		if errors.As(e, &mediaError) {
			message = mediaError.Message
		}
		if _, er := os.Stat(filepath.Join(dir, "cancel")); er == nil {
			state = "cancelled"
			message = "本地口型同步已停止，原片保留"
		} else if ctx.Err() != nil {
			state = "unknown"
			message = "请求已中断，请查询原任务，不自动重新处理"
		}
		return s.finish(dir, op, state, message)
	}
	done, e := ugcLipsyncGate(dir)
	if e != nil {
		return s.finish(dir, op, "unknown", "结果登记状态需要核对原任务")
	}
	defer done()
	if _, e = os.Stat(filepath.Join(dir, "cancel")); e == nil {
		return s.finish(dir, op, "cancelled", "本地口型同步已停止，原片保留")
	}
	if e = s.Store.CheckVideoEnhancementWrite(run, p, project); e != nil {
		return s.finish(dir, op, "failed", "口型同步权限已撤回，未登记候选")
	}
	if e = s.sourcesCurrent(run, p, op); e != nil {
		return s.finish(dir, op, "failed", "视频来源已改变，未登记候选")
	}
	f, e := os.Open(output)
	if e != nil {
		return s.finish(dir, op, "failed", "处理结果无法读取")
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil || st.Size() <= 0 || st.Size() > assets.MaxUpload {
		return s.finish(dir, op, "failed", "处理结果超出素材导入上限")
	}
	publication := data.WithUgcLipsyncPublication(run, data.UgcLipsyncPublication{
		OperationID: id, Digest: op.Digest, ProfileDigest: op.ProfileDigest,
		ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch,
		Video: ugcLipsyncPublicationPin(op.Video), Audio: ugcLipsyncPublicationPin(op.Audio),
	})
	asset, take, e := s.Assets.RegisterOperationInBranchWithProvenance(publication, p, project, branch, op.Video.EntityID, id, "AI口型同步结果.mp4", "video/mp4", f, domain.Row{"tool": "ugc-lipsync", "engine": op.Engine, "profileDigest": op.ProfileDigest, "ugcLipsyncVideo": op.Video, "ugcLipsyncAudio": op.Audio, "operationDigest": op.Digest, "facts": actual, "automaticallyAdopted": false})
	if e != nil {
		return s.finish(dir, op, "unknown", "候选登记回执未确认，请保留原任务ID核对，不重新处理")
	}
	if take.Selected || take.AssetID != asset.ID {
		return s.finish(dir, op, "unknown", "候选身份需要核对，原任务不得重派")
	}
	op.Output = &VideoEnhancementOutput{AssetID: asset.ID, TakeID: take.ID, SHA256: asset.SHA256, Size: asset.Size, Facts: actual, URL: asset.URL}
	return s.finish(dir, op, "succeeded", "")
}

func ugcLipsyncPublicationPin(pin UgcLipsyncSource) data.UgcLipsyncPublicationSource {
	return data.UgcLipsyncPublicationSource{AssetID: pin.AssetID, TakeID: pin.TakeID, EntityID: pin.EntityID, SHA256: pin.SHA256, MIMEType: pin.MIMEType, EntityRevision: pin.EntityRevision, TakeRevision: pin.TakeRevision, Size: pin.Size}
}

func (s *UgcLipsyncService) finish(dir string, op UgcLipsyncOperation, state, message string) (UgcLipsyncOperation, error) {
	op.State = state
	op.Error = message
	op.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	e := ugcLipsyncWrite(dir, op, false)
	return op, e
}
