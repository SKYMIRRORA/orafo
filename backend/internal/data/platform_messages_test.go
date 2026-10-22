package data

import (
	"context"
	"strings"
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
