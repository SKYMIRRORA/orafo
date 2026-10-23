package data

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestPlatformMessageValidation(t *testing.T) {
	now := time.Date(2026, 10, 20, 6, 0, 0, 0, time.UTC)
	end := now.Add(48 * time.Hour).Format(time.RFC3339Nano)
	notice := func() (preparedMessage, error) {
		return preparePlatformMessage("notice", "维护完成", "今晚可以继续出图", "没有改价。", "", "", "", "", "", "", false, true, now)
	}
	if prepared, e := notice(); e != nil || prepared.StartsAt == nil || !prepared.StartsAt.Equal(now) {
		t.Fatal(prepared, e)
	}
	if _, e := preparePlatformMessage("discount", "九折", "本周", "会员价。", "", "", "", "membership", "", "", false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("model_retire", "下架", "停止接入", "请改用别的。", "", "", "", "", "", "", false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("model_update", "上新", "可以选", "已接入。", "image 01", "", "", "", "", "", false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("discount", "九折", "本周", "会员价。", "", "", "", "https://evil.example", "", end, false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("notice", "标题", "摘要", "正文", "", "", "", "", now.Add(91*24*time.Hour).Format(time.RFC3339), "", false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("discount", "九折", "本周", "会员价。", "", "", "", "membership", now.Format(time.RFC3339), now.Add(-time.Hour).Format(time.RFC3339), false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	long := strings.Repeat("字", 4001)
	if _, e := preparePlatformMessage("notice", "标题", "摘要", long, "", "", "", "", "", "", false, false, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("campaign", "活动", "三天", "去会员页看。", "", "", "", "membership", "", end, true, true, now); e != nil {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("campaign", "活动", "三天", "没有去处。", "", "", "", "none", "", end, false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e := preparePlatformMessage("model_retire", "下架", "停止", "改用另一个。", "image-01", "image-01", "model", "none", "", "", false, true, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if prepared, e := preparePlatformMessage("model_retire", "下架", "停止", "改用另一个。", "image-01", "qwen-image-3.0", "model", "none", "", "", false, true, now); e != nil || prepared.ReplacementID != "qwen-image-3.0" {
		t.Fatal(prepared, e)
	}
}

func TestPlatformMessageDraftEndWithoutStart(t *testing.T) {
	now := time.Date(2026, 10, 21, 6, 0, 0, 0, time.UTC)
	end := now.Add(72 * time.Hour).Format(time.RFC3339Nano)
	for _, kind := range []string{"discount", "campaign"} {
		t.Run(kind, func(t *testing.T) {
			prepare := func(startsAt, endsAt string, publish bool) (preparedMessage, error) {
				return preparePlatformMessage(kind, "标题", "摘要", "正文", "", "", "", "membership", startsAt, endsAt, false, publish, now)
			}
			draft, e := prepare("", end, false)
			if e != nil || draft.StartsAt != nil || draft.EndsAt == nil || draft.EndsAt.Format(time.RFC3339Nano) != end {
				t.Fatal("draft with only an end must keep its start unspecified", draft, e)
			}
			published, e := prepare("", end, true)
			if e != nil || published.StartsAt == nil || !published.StartsAt.Equal(now) {
				t.Fatal("publishing must supply and validate the current start", published, e)
			}
			expired := now.Add(-time.Hour).Format(time.RFC3339Nano)
			if _, e := prepare("", expired, false); e != nil {
				t.Fatal("expired draft remains editable before publication", e)
			}
			if _, e := prepare("", expired, true); errorCode(e) != "invalid_argument" {
				t.Fatal("publication must reject an expired end", e)
			}
			if _, e := prepare(end, end, false); errorCode(e) != "invalid_argument" {
				t.Fatal("explicit draft interval must remain ordered", e)
			}
			tooFar := now.Add(367 * 24 * time.Hour).Format(time.RFC3339Nano)
			if _, e := prepare("", tooFar, false); e != nil {
				t.Fatal("unscheduled draft does not yet have a duration", e)
			}
			if _, e := prepare("", tooFar, true); errorCode(e) != "invalid_argument" {
				t.Fatal("publication must retain the maximum duration", e)
			}
		})
	}
}

func TestPlatformMessageSupersede(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	first, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: "image-01 上新", Summary: "可以选了", Body: "从模型菜单进入。", ModelID: "image-01", Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	second, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_retire", Title: "image-01 下架", Summary: "不再发出", Body: "改用千问。", ModelID: "image-01", ReplacementModelID: "qwen-image-3.0", Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	inbox, e := s.PlatformInbox(ctx, owner)
	if e != nil || inbox.Unread != 1 || len(inbox.Items) != 1 || inbox.Items[0].ID != second.ID || inbox.Items[0].ReplacementModelID != "qwen-image-3.0" {
		t.Fatal(inbox, e)
	}
	managed, e := s.PlatformManaged(ctx, owner)
	if e != nil || managed.Readers < 1 {
		t.Fatal(managed, e)
	}
	var replaced string
	for _, item := range managed.Items {
		if item.ID == first.ID {
			replaced = item.SupersededBy
		}
	}
	if replaced != second.ID {
		t.Fatal(replaced, second.ID)
	}
}

func TestPlatformMessageLifecycle(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	end := now.Add(72 * time.Hour).Format(time.RFC3339Nano)
	viewer := insertMessageMember(t, s, owner.WorkspaceID, "消息查看", "viewer")
	editor := insertMessageMember(t, s, owner.WorkspaceID, "消息编辑", "editor")
	if _, e := s.CreatePlatformMessage(ctx, editor, PlatformMessageInput{Kind: "notice", Title: "不行", Summary: "不行", Body: "不行", Publish: true}, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	reader := owner
	reader.TokenScope = "read"
	if _, e := s.CreatePlatformMessage(ctx, reader, PlatformMessageInput{Kind: "notice", Title: "不行", Summary: "不行", Body: "不行", Publish: true}, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	draft, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "discount", Title: "草稿折扣", Summary: "还没写完", Body: "先不发出。", Pinned: true}, now)
	if e != nil || draft.Status != "draft" || !draft.Pinned || draft.Revision != 1 {
		t.Fatal(draft, e)
	}
	inbox, e := s.PlatformInbox(ctx, viewer)
	if e != nil || len(inbox.Items) != 0 || inbox.Unread != 0 {
		t.Fatal(inbox, e)
	}
	if _, e = s.PublishPlatformMessage(ctx, owner, draft.ID, 1, now); errorCode(e) != "invalid_argument" {
		t.Fatal("discount without an end was published", e)
	}
	saved, e := s.PatchPlatformMessage(ctx, owner, draft.ID, PlatformMessagePatch{ExpectedRevision: 1, Kind: "discount", Title: "本周九折", Summary: "会员加购按九折", Body: "到周日晚上结束。", Action: "membership", Pinned: true, EndsAt: end}, now)
	if e != nil || saved.Revision != 2 || saved.Status != "draft" {
		t.Fatal(saved, e)
	}
	live, e := s.PublishPlatformMessage(ctx, owner, draft.ID, saved.Revision, now)
	if e != nil || live.Status != "published" || live.Revision != 3 || live.Action != "membership" {
		t.Fatal(live, e)
	}
	again, e := s.PublishPlatformMessage(ctx, owner, draft.ID, live.Revision, now)
	if e != nil || again.Revision != live.Revision {
		t.Fatal(again, e)
	}
	if _, e = s.PublishPlatformMessage(ctx, owner, draft.ID, 1, now); errorCode(e) != "revision_conflict" {
		t.Fatal(e)
	}
	seen, e := s.PlatformInbox(ctx, viewer)
	if e != nil || seen.Unread != 1 || len(seen.Items) != 1 || seen.Items[0].Read || seen.Items[0].ID != draft.ID {
		t.Fatal(seen, e)
	}
	if n, e := s.MarkPlatformMessagesRead(ctx, viewer, []string{draft.ID, domain.ID()}); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if n, e := s.PlatformUnread(ctx, viewer); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if _, e = s.MarkPlatformMessagesRead(ctx, reader, []string{draft.ID}); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	changed, e := s.PatchPlatformMessage(ctx, owner, draft.ID, PlatformMessagePatch{ExpectedRevision: again.Revision, Kind: "discount", Title: "本周九折", Summary: "改成到下周一", Body: "结束时间不变，正文改了。", Action: "membership", Pinned: true, EndsAt: end}, now)
	if e != nil || changed.ReadCount != 0 || changed.Revision != 4 {
		t.Fatal(changed, e)
	}
	if n, e := s.PlatformUnread(ctx, viewer); e != nil || n != 1 {
		t.Fatal("text change kept the old read", n, e)
	}
	for i := 0; i < 2; i++ {
		if _, e = s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: "置顶" + string(rune('甲'+i)), Summary: "占一条置顶", Body: "只为测试上限。", Pinned: true, Publish: true}, now); e != nil {
			t.Fatal(i, e)
		}
	}
	if _, e = s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: "第四条置顶", Summary: "应该被拒绝", Body: "不能再钉。", Pinned: true, Publish: true}, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	waiting, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: "后天再说", Summary: "还没开始", Body: "收件箱不该出现。", StartsAt: now.Add(48 * time.Hour).Format(time.RFC3339Nano), Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	current, e := s.PlatformInbox(ctx, viewer)
	if e != nil {
		t.Fatal(e)
	}
	for _, item := range current.Items {
		if item.ID == waiting.ID {
			t.Fatal("future message is visible", item)
		}
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE platform_messages SET starts_at=now()-interval '2 hours', ends_at=now()-interval '1 minute' WHERE id=$1`, draft.ID); e != nil {
		t.Fatal(e)
	}
	afterEnd, e := s.PlatformInbox(ctx, viewer)
	if e != nil {
		t.Fatal(e)
	}
	for _, item := range afterEnd.Items {
		if item.ID == draft.ID {
			t.Fatal("expired discount stayed in the inbox")
		}
	}
	archived, e := s.ArchivePlatformMessage(ctx, owner, waiting.ID, waiting.Revision, now)
	if e != nil || archived.Status != "archived" || archived.Pinned {
		t.Fatal(archived, e)
	}
	same, e := s.ArchivePlatformMessage(ctx, owner, waiting.ID, archived.Revision, now)
	if e != nil || same.Revision != archived.Revision {
		t.Fatal(same, e)
	}
	other := insertMessageWorkspace(t, s)
	foreign, e := s.PlatformInbox(ctx, other)
	if e != nil || foreign.Unread != 0 || len(foreign.Items) != 0 {
		t.Fatal(foreign, e)
	}
	if _, e = s.PatchPlatformMessage(ctx, other, draft.ID, PlatformMessagePatch{ExpectedRevision: changed.Revision, Kind: "notice", Title: "越权", Summary: "越权", Body: "越权"}, now); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	var audits int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM workspace_audit WHERE workspace_id=$1 AND type IN ('message.publish','message.archive')`, owner.WorkspaceID).Scan(&audits); e != nil || audits < 2 {
		t.Fatal(audits, e)
	}
}

func insertMessageMember(t *testing.T, s *Store, workspace, name, role string) Principal {
	t.Helper()
	id := domain.ID()
	if _, e := s.Pool.Exec(context.Background(), `INSERT INTO users(id, name, password_hash) VALUES($1,$2,'test-hash')`, id, name); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(context.Background(), `INSERT INTO memberships(id, workspace_id, user_id, role) VALUES($1,$2,$3,$4)`, domain.ID(), workspace, id, role); e != nil {
		t.Fatal(e)
	}
	return Principal{UserID: id, WorkspaceID: workspace, Role: role}
}

func insertMessageWorkspace(t *testing.T, s *Store) Principal {
	t.Helper()
	userID, workspaceID := domain.ID(), domain.ID()
	ctx := context.Background()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO users(id, name, password_hash) VALUES($1,'另一工作室的人','test-hash')`, userID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO workspaces(id, name) VALUES($1,'另一工作室')`, workspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO memberships(id, workspace_id, user_id, role) VALUES($1,$2,$3,'owner')`, domain.ID(), workspaceID, userID); e != nil {
		t.Fatal(e)
	}
	return Principal{UserID: userID, WorkspaceID: workspaceID, Role: "owner"}
}

func messagePatch(item PlatformManagedMessage) PlatformMessagePatch {
	return PlatformMessagePatch{ExpectedRevision: item.Revision, Kind: item.Kind, Title: item.Title, Summary: item.Summary, Body: item.Body, ModelID: item.ModelID, ReplacementModelID: item.ReplacementModelID, Subject: item.Subject, Action: item.Action, Pinned: item.Pinned, StartsAt: item.StartsAt, EndsAt: item.EndsAt}
}

func TestPlatformMessageScheduledReplacement(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	viewer := insertMessageMember(t, s, owner.WorkspaceID, "定时阅读者", "viewer")
	first, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: "原消息", Summary: "仍可阅读", Body: "原来的模型说明", ModelID: "scheduled-model", Pinned: true, Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.MarkPlatformMessagesRead(ctx, viewer, []string{first.ID}); e != nil {
		t.Fatal(e)
	}
	future, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_retire", Title: "定时接替", Summary: "明天开始", Body: "改用新的模型", ModelID: "scheduled-model", ReplacementModelID: "next-model", StartsAt: now.Add(time.Hour).Format(time.RFC3339Nano), Pinned: true, Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	before, e := s.PlatformInbox(ctx, viewer)
	if e != nil || len(before.Items) != 1 || before.Items[0].ID != first.ID || !before.Items[0].Pinned || !before.Items[0].Read || before.Unread != 0 {
		t.Fatal("future publication hid or changed the original", before, e)
	}
	if n, e := s.MarkPlatformMessagesRead(ctx, viewer, []string{future.ID}); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	old, e := s.PlatformManagedMessage(ctx, owner, first.ID)
	if e != nil || old.SupersededBy != "" || old.Revision != first.Revision {
		t.Fatal(old, e)
	}
	// Moving a future schedule retains the current message and its read receipt.
	patch := messagePatch(future)
	patch.StartsAt = now.Add(2 * time.Hour).Format(time.RFC3339Nano)
	future, e = s.PatchPlatformMessage(ctx, owner, future.ID, patch, now)
	if e != nil {
		t.Fatal(e)
	}
	before, e = s.PlatformInbox(ctx, viewer)
	if e != nil || len(before.Items) != 1 || before.Items[0].ID != first.ID {
		t.Fatal(before, e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE platform_messages SET starts_at=now()-interval '1 second' WHERE id=$1`, future.ID); e != nil {
		t.Fatal(e)
	}
	// Unread is a first-class activation path, without an inbox read beforehand.
	if n, e := s.PlatformUnread(ctx, viewer); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	after, e := s.PlatformInbox(ctx, viewer)
	if e != nil || len(after.Items) != 1 || after.Items[0].ID != future.ID || after.Items[0].Read {
		t.Fatal(after, e)
	}
	old, e = s.PlatformManagedMessage(ctx, owner, first.ID)
	if e != nil || old.SupersededBy != future.ID || old.Pinned || old.Revision != first.Revision+1 || old.ReadCount != 1 {
		t.Fatal(old, e)
	}
	// Editing historical text must not create a supersession cycle or hide current.
	patch = messagePatch(old)
	patch.Body = "更正历史正文"
	if _, e = s.PatchPlatformMessage(ctx, owner, old.ID, patch, now); e != nil {
		t.Fatal(e)
	}
	after, e = s.PlatformInbox(ctx, viewer)
	if e != nil || len(after.Items) != 1 || after.Items[0].ID != future.ID {
		t.Fatal(after, e)
	}
	future, e = s.PlatformManagedMessage(ctx, owner, future.ID)
	if e != nil {
		t.Fatal(e)
	}
	patch = messagePatch(future)
	patch.StartsAt = now.Add(time.Hour).Format(time.RFC3339Nano)
	if _, e = s.PatchPlatformMessage(ctx, owner, future.ID, patch, now); errorCode(e) != "invalid_argument" {
		t.Fatal("started schedule was moved into the future", e)
	}
	if _, e = s.ArchivePlatformMessage(ctx, owner, future.ID, future.Revision, now); e != nil {
		t.Fatal(e)
	}
	after, e = s.PlatformInbox(ctx, viewer)
	if e != nil || len(after.Items) != 0 {
		t.Fatal("archive revived a historical message", after, e)
	}
}

func TestPlatformMessageScheduledCancellationAndOrder(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	makeModel := func(title, model, start string) PlatformManagedMessage {
		t.Helper()
		item, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: title, Summary: "时序验证", Body: "同一模型", ModelID: model, StartsAt: start, Publish: true}, now.Add(-24*time.Hour))
		if e != nil {
			t.Fatal(e)
		}
		return item
	}
	first := makeModel("当前消息", "clock-order", now.Add(-time.Hour).Format(time.RFC3339Nano))
	later := makeModel("第二个生效点", "clock-order", now.Add(2*time.Hour).Format(time.RFC3339Nano))
	earlier := makeModel("第一个生效点", "clock-order", now.Add(time.Hour).Format(time.RFC3339Nano))
	if _, e := s.Pool.Exec(ctx, `UPDATE platform_messages SET starts_at=CASE WHEN id=$1 THEN now()-interval '2 minutes' ELSE now()-interval '3 minutes' END WHERE id IN ($1,$2)`, later.ID, earlier.ID); e != nil {
		t.Fatal(e)
	}
	items, e := s.PlatformInbox(ctx, owner)
	if e != nil || len(items.Items) != 1 || items.Items[0].ID != later.ID {
		t.Fatal("publication order overrode effective order", items, e)
	}
	old, e := s.PlatformManagedMessage(ctx, owner, first.ID)
	if e != nil || old.SupersededBy != later.ID {
		t.Fatal(old, e)
	}
	current := makeModel("取消前原信", "cancel-model", now.Add(-time.Hour).Format(time.RFC3339Nano))
	cancelled := makeModel("取消的定时信", "cancel-model", now.Add(time.Hour).Format(time.RFC3339Nano))
	if _, e = s.ArchivePlatformMessage(ctx, owner, cancelled.ID, cancelled.Revision, now); e != nil {
		t.Fatal(e)
	}
	items, e = s.PlatformInbox(ctx, owner)
	found := false
	for _, item := range items.Items {
		if item.ID == current.ID {
			found = true
		}
	}
	if e != nil || !found {
		t.Fatal("cancelling before activation hid the original", items, e)
	}
	// Expiration never resurrects a predecessor, even if no read occurred while live.
	if _, e = s.Pool.Exec(ctx, `UPDATE platform_messages SET ends_at=now()-interval '1 minute' WHERE id=$1`, later.ID); e != nil {
		t.Fatal(e)
	}
	items, e = s.PlatformInbox(ctx, owner)
	for _, item := range items.Items {
		if item.ID == first.ID || item.ID == earlier.ID || item.ID == later.ID {
			t.Fatal("expired replacement revived its chain", items)
		}
	}
	if e != nil {
		t.Fatal(e)
	}
}

func TestPlatformMessagePinVisibilityBoundaries(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	for i := 0; i < 2; i++ {
		if _, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: fmt.Sprint("固定置顶", i), Summary: "常驻", Body: "置顶", Pinned: true, Publish: true}, now); e != nil {
			t.Fatal(e)
		}
	}
	first, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: "置顶模型", Summary: "原信", Body: "模型说明", ModelID: "pin-model", Pinned: true, Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: "定时置顶接替", Summary: "共用一个可见槽位", Body: "模型更新", ModelID: "pin-model", Pinned: true, StartsAt: now.Add(time.Hour).Format(time.RFC3339Nano), Publish: true}, now); e != nil {
		t.Fatal("scheduled replacement incorrectly consumed two pins", e)
	}
	if _, e = s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: "未来第四条", Summary: "不能突破上限", Body: "置顶验证", Pinned: true, StartsAt: now.Add(2 * time.Hour).Format(time.RFC3339Nano), Publish: true}, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE platform_messages SET starts_at=now()-interval '2 hours',ends_at=now()-interval '1 hour' WHERE id=$1`, first.ID); e != nil {
		t.Fatal(e)
	}
	// The expired old pin is free now, but a new pin ending before the queued
	// replacement starts must also be accepted without future overbooking.
	if _, e = s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: "短时置顶", Summary: "到期释放", Body: "不会与定时模型重叠", Pinned: true, EndsAt: now.Add(30 * time.Minute).Format(time.RFC3339Nano), Publish: true}, now); e != nil {
		t.Fatal(e)
	}
}

func TestPlatformMessageCreateIdempotencyAndExactRead(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	in := PlatformMessageInput{ClientRequestID: domain.ID(), Kind: "discount", Title: "保留原草稿", Summary: "结束时间已写", Body: "正文\r\n第二行", Action: "membership", EndsAt: now.Add(time.Hour).Format(time.RFC3339Nano)}
	first, e := s.CreatePlatformMessage(ctx, owner, in, now)
	if e != nil || first.StartsAt != "" || first.EndsAt == "" {
		t.Fatal(first, e)
	}
	replay, e := s.CreatePlatformMessage(ctx, owner, in, now.Add(2*time.Hour))
	if e != nil || replay.ID != first.ID || replay.Revision != first.Revision {
		t.Fatal("replay failed after the original end", replay, e)
	}
	in.Body = "changed"
	if _, e = s.CreatePlatformMessage(ctx, owner, in, now); errorCode(e) != "idempotency_conflict" {
		t.Fatal(e)
	}
	in.Body = "正文\n第二行"
	if replay, e = s.CreatePlatformMessage(ctx, owner, in, now); e != nil || replay.ID != first.ID {
		t.Fatal("normalized replay changed identity", replay, e)
	}
	viewer := insertMessageMember(t, s, owner.WorkspaceID, "非所有者", "viewer")
	if _, e = s.PlatformManagedMessage(ctx, viewer, first.ID); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	foreign := insertMessageWorkspace(t, s)
	if _, e = s.PlatformManagedMessage(ctx, foreign, first.ID); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
	if _, e = s.CreatePlatformMessage(ctx, viewer, in, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e = s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{ClientRequestID: "not-uuid"}, now); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	var requests, messages int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM platform_message_requests WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&requests); e != nil {
		t.Fatal(e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM platform_messages WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&messages); e != nil || requests != 1 || messages != 1 {
		t.Fatal(requests, messages, e)
	}
}

func TestPlatformMessageReadLimitsAndIndependentReceipts(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	viewer := insertMessageMember(t, s, owner.WorkspaceID, "分批阅读者", "viewer")
	ids := make([]string, 0, 105)
	for i := 0; i < 105; i++ {
		item, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: fmt.Sprint("消息", i), Summary: "真实分页验证", Body: "本条应独立已读", Publish: true}, now)
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, item.ID)
	}
	inbox, e := s.PlatformInbox(ctx, viewer)
	if e != nil || len(inbox.Items) != 100 || !inbox.Truncated || inbox.Unread != 105 {
		t.Fatal(inbox, e)
	}
	if _, e = s.MarkPlatformMessagesRead(ctx, viewer, ids[:41]); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e = s.MarkPlatformMessagesRead(ctx, viewer, []string{ids[0], ids[0]}); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if _, e = s.MarkPlatformMessagesRead(ctx, viewer, nil); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
	if n, e := s.MarkPlatformMessagesRead(ctx, viewer, ids[:40]); e != nil || n != 65 {
		t.Fatal(n, e)
	}
	if n, e := s.PlatformUnread(ctx, owner); e != nil || n != 105 {
		t.Fatal("one member changed another's reads", n, e)
	}
	for start := 40; start < len(ids); start += 40 {
		end := start + 40
		if end > len(ids) {
			end = len(ids)
		}
		if _, e = s.MarkPlatformMessagesRead(ctx, viewer, ids[start:end]); e != nil {
			t.Fatal(e)
		}
	}
	if n, e := s.PlatformUnread(ctx, viewer); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	managed, e := s.PlatformManaged(ctx, owner)
	if e != nil || len(managed.Items) != 100 || !managed.Truncated {
		t.Fatal(managed, e)
	}
	first, e := s.PlatformManagedMessage(ctx, owner, ids[0])
	if e != nil || first.ID != ids[0] || first.ReadCount != 1 {
		t.Fatal("exact identity beyond bounded list failed", first, e)
	}
}

func TestPlatformMessageConcurrentCreateAndDisabledMember(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC()
	in := PlatformMessageInput{ClientRequestID: domain.ID(), Kind: "notice", Title: "一个请求", Summary: "并发只留一份", Body: "原创建草稿"}
	var group sync.WaitGroup
	ids := make(chan string, 2)
	errors := make(chan error, 2)
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			item, e := s.CreatePlatformMessage(ctx, owner, in, now)
			ids <- item.ID
			errors <- e
		}()
	}
	group.Wait()
	first, second := <-ids, <-ids
	if e1, e2 := <-errors, <-errors; e1 != nil || e2 != nil || first == "" || first != second {
		t.Fatal(first, second, e1, e2)
	}
	readOnly := owner
	readOnly.TokenScope = "read"
	if _, e := s.PlatformManagedMessage(ctx, readOnly, first); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	viewer := insertMessageMember(t, s, owner.WorkspaceID, "随后停用的成员", "viewer")
	if _, e := s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, viewer.WorkspaceID, viewer.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.PlatformInbox(ctx, viewer); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e := s.PlatformUnread(ctx, viewer); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e := s.MarkPlatformMessagesRead(ctx, viewer, []string{first}); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e := s.CreatePlatformMessage(ctx, viewer, in, now); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
}

func TestPlatformMessageArchiveEndOnlyDraft(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	end := now.Add(time.Hour).Format(time.RFC3339Nano)
	for _, kind := range []string{"discount", "campaign"} {
		t.Run(kind, func(t *testing.T) {
			draft, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: kind, Title: "只写结束时间的草稿", Summary: "不发出也能归档", Body: "保留原结束时间。", Action: "membership", EndsAt: end, Pinned: true}, now)
			if e != nil || draft.Status != "draft" || draft.StartsAt != "" || draft.EndsAt != end {
				t.Fatal(draft, e)
			}
			var auditBefore int
			if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM workspace_audit WHERE workspace_id=$1 AND type='message.archive'`, owner.WorkspaceID).Scan(&auditBefore); e != nil {
				t.Fatal(e)
			}
			archived, e := s.ArchivePlatformMessage(ctx, owner, draft.ID, draft.Revision, now)
			if e != nil || archived.Status != "archived" || archived.Pinned || archived.StartsAt != "" || archived.EndsAt != end || archived.Revision != draft.Revision+1 {
				t.Fatal("end-only draft could not be archived without changing its interval", archived, e)
			}
			exact, e := s.PlatformManagedMessage(ctx, owner, draft.ID)
			if e != nil || exact != archived {
				t.Fatal("exact read did not preserve the archived draft", exact, archived, e)
			}
			repeated, e := s.ArchivePlatformMessage(ctx, owner, draft.ID, archived.Revision, now.Add(time.Minute))
			if e != nil || repeated != archived {
				t.Fatal("archive replay changed the original archived draft", repeated, archived, e)
			}
			var auditAfter int
			if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM workspace_audit WHERE workspace_id=$1 AND type='message.archive'`, owner.WorkspaceID).Scan(&auditAfter); e != nil || auditAfter != auditBefore+1 {
				t.Fatal("archive replay added another audit", auditBefore, auditAfter, e)
			}
		})
	}
}

func TestPlatformMessageArchiveScheduledReplacementPinBoundary(t *testing.T) {
	s, owner, _ := fixture(t)
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	var first PlatformManagedMessage
	for _, model := range []string{"archive-pin-a", "archive-pin-b", "archive-pin-c"} {
		item, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: model, Summary: "当前置顶", Body: "保留当前模型消息。", ModelID: model, Pinned: true, Publish: true}, now)
		if e != nil {
			t.Fatal(e)
		}
		if model == "archive-pin-a" {
			first = item
		}
	}
	replacement, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "model_update", Title: "未来不置顶的接替", Summary: "届时释放一个置顶", Body: "接替同一个模型。", ModelID: first.ModelID, StartsAt: now.Add(time.Hour).Format(time.RFC3339Nano), Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	later, e := s.CreatePlatformMessage(ctx, owner, PlatformMessageInput{Kind: "notice", Title: "稍后的置顶公告", Summary: "依赖前面的置顶释放", Body: "未来仍最多三条置顶。", Pinned: true, StartsAt: now.Add(2 * time.Hour).Format(time.RFC3339Nano), Publish: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	snapshot := func() (string, string) {
		t.Helper()
		var messages, audits string
		if e := s.Pool.QueryRow(ctx, `SELECT
			COALESCE((SELECT jsonb_agg(to_jsonb(m) ORDER BY m.id)::text FROM platform_messages m WHERE m.workspace_id=$1),'[]'),
			COALESCE((SELECT jsonb_agg(to_jsonb(a) ORDER BY to_jsonb(a)::text)::text FROM workspace_audit a WHERE a.workspace_id=$1),'[]')`, owner.WorkspaceID).Scan(&messages, &audits); e != nil {
			t.Fatal(e)
		}
		return messages, audits
	}
	messagesBefore, auditsBefore := snapshot()
	if _, e = s.ArchivePlatformMessage(ctx, owner, replacement.ID, replacement.Revision, now); errorCode(e) != "invalid_argument" {
		t.Fatal("cancelling the future pin release overbooked a later boundary", e)
	}
	if messagesAfter, auditsAfter := snapshot(); messagesAfter != messagesBefore || auditsAfter != auditsBefore {
		t.Fatal("rejected scheduled cancellation changed message rows or audits", messagesBefore, messagesAfter, auditsBefore, auditsAfter)
	}
	patch := messagePatch(later)
	patch.Pinned = false
	later, e = s.PatchPlatformMessage(ctx, owner, later.ID, patch, now)
	if e != nil || later.Pinned {
		t.Fatal(later, e)
	}
	archived, e := s.ArchivePlatformMessage(ctx, owner, replacement.ID, replacement.Revision, now)
	if e != nil || archived.Status != "archived" || archived.Revision != replacement.Revision+1 {
		t.Fatal("safe scheduled cancellation was refused", archived, e)
	}
	current, e := s.PlatformManagedMessage(ctx, owner, first.ID)
	if e != nil || current != first {
		t.Fatal("cancelling before activation changed the original pinned message", current, first, e)
	}
	// Advance the fixture's later announcement past its start, without sleeping
	// or changing the production clock, then read the actual store inbox.
	if _, e = s.Pool.Exec(ctx, `UPDATE platform_messages SET starts_at=now()-interval '1 second' WHERE id=$1`, later.ID); e != nil {
		t.Fatal(e)
	}
	inbox, e := s.PlatformInbox(ctx, owner)
	if e != nil {
		t.Fatal(e)
	}
	pins, foundLater := 0, false
	for _, item := range inbox.Items {
		if item.Pinned {
			pins++
		}
		if item.ID == later.ID {
			foundLater = true
		}
		if item.ID == replacement.ID {
			t.Fatal("archived replacement entered the future inbox", inbox)
		}
	}
	if !foundLater || len(inbox.Items) != 4 || pins != 3 {
		t.Fatal("the later inbox did not retain the three-pin boundary", inbox, pins)
	}
}
