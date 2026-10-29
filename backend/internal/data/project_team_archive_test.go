package data

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/domain"
)

func TestProjectTeamArchiveKeepsEvidenceWithoutReactivatingResponsibilities(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	target := domain.TeamRef{Kind: "entity", ID: createEntity(t, s, p, project), Revision: 1}
	call := func(c domain.TeamCommand) domain.TeamReceipt {
		t.Helper()
		c.CommandID, c.BranchID = domain.ID(), project.BranchID
		r, e := s.ExecuteTeamCommand(ctx, p, project.ID, c)
		if e != nil {
			t.Fatal(c.Action, e)
		}
		return r
	}
	created := call(domain.TeamCommand{Action: "create", Title: "归档当前稿", Goal: "保留责任和固定成果依据", AssigneeID: p.UserID, ReviewerIDs: []string{p.UserID}, Targets: []domain.TeamRef{target}})
	accepted := call(domain.TeamCommand{Action: "accept", ItemID: created.Item.ID, ExpectedRevision: created.Item.Revision})
	submitted := call(domain.TeamCommand{Action: "submit", ItemID: accepted.Item.ID, ExpectedRevision: accepted.Item.Revision, Submission: &domain.TeamSubmissionInput{Refs: []domain.TeamRef{target}}})
	call(domain.TeamCommand{Action: "decide", ItemID: submitted.Item.ID, ExpectedRevision: submitted.Item.Revision, Decision: "approved"})
	snapshot, audit, e := s.ArchiveSnapshot(ctx, p, project.ID, project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if len(audit["teamItems"].([]domain.Row)) != 1 || len(audit["teamSubmissions"].([]domain.Row)) != 1 || len(audit["teamExecutions"].([]domain.Row)) != 0 {
		t.Fatal("team evidence missing from archive audit", audit)
	}
	raw, _ := json.Marshal(audit)
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("project-team-archive-test"), "重新打开的作品", snapshot, map[string]domain.Row{}, raw)
	if e != nil {
		t.Fatal(e)
	}
	team, e := s.ProjectTeam(ctx, p, imported.Project.ID, imported.Project.BranchID)
	if e != nil || len(team.Items) != 0 {
		t.Fatal("import activated original responsibilities or approvals", team, e)
	}
	var originalItems, originalText, importedText int
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM project_team_items WHERE project_id=$1`, project.ID).Scan(&originalItems)
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE project_id=$1 AND content='原文'`, project.ID).Scan(&originalText)
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE project_id=$1 AND content='原文'`, imported.Project.ID).Scan(&importedText)
	if originalItems != 1 || originalText != 1 || importedText != 1 {
		t.Fatal("archive changed the existing work", originalItems, originalText, importedText)
	}
}
