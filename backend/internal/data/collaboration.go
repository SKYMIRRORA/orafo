package data

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func collaborationNow(ctx context.Context, q querier) (time.Time, error) {
	var now time.Time
	e := q.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now, e
}
func (s *Store) Collaboration(ctx context.Context, p Principal, projectID, branchID string) (domain.CollaborationSnapshot, error) {
	v := domain.CollaborationSnapshot{ProjectID: projectID, HeartbeatEverySeconds: 10, PresenceTTLSeconds: 45, LeaseTTLSeconds: 60, Participants: []domain.Participant{}, Leases: []domain.EditLease{}}
	if _, e := collaborationAccess(ctx, s.Pool, p, projectID, false, false); e != nil {
		return v, e
	}
	// Only transient expired rows are collected; neither snapshots nor command journals are touched.
	if _, e := s.Pool.Exec(ctx, `DELETE FROM collaboration_clients WHERE project_id=$1 AND expires_at<clock_timestamp()-interval '1 minute'`, projectID); e != nil {
		return v, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return v, e
	}
	defer tx.Rollback(ctx)
	member, e := collaborationAccess(ctx, tx, p, projectID, false, false)
	if e != nil {
		return v, e
	}
	if branchID == "" {
		if e = tx.QueryRow(ctx, `SELECT branch_id FROM projects WHERE id=$1`, projectID).Scan(&branchID); e != nil {
			return v, e
		}
	}
	if _, e = branchRow(ctx, tx, projectID, branchID); e != nil {
		return v, e
	}
	v.BranchID = branchID
	v.ServerTime, e = collaborationNow(ctx, tx)
	if e != nil {
		return v, e
	}
	rows, e := tx.Query(ctx, `SELECT c.id FROM collaboration_clients c JOIN memberships m ON m.user_id=c.user_id AND m.workspace_id=c.workspace_id WHERE c.project_id=$1 AND c.branch_id=$2 AND c.expires_at>clock_timestamp() AND m.disabled_at IS NULL ORDER BY c.updated_at DESC,c.id LIMIT 128`, projectID, branchID)
	if e != nil {
		return v, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return v, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return v, e
	}
	for _, id := range ids {
		person, err := participant(ctx, tx, id)
		if err != nil {
			return v, err
		}
		v.Participants = append(v.Participants, person)
	}
	// Object deletion after the last heartbeat must not leave a navigable ghost
	// editing target. This only sanitizes the current ephemeral response.
	references := []string{}
	for _, person := range v.Participants {
		references = append(references, person.State.Selection...)
		if person.State.ObjectID != "" {
			references = append(references, person.State.ObjectID)
		}
	}
	validObjects := map[string]bool{}
	if len(references) > 0 {
		objects, err := tx.Query(ctx, `SELECT id FROM creative_entities WHERE project_id=$1 AND branch_id=$2 AND id=ANY($3::uuid[])`, projectID, branchID, references)
		if err != nil {
			return v, err
		}
		for objects.Next() {
			var id string
			if err = objects.Scan(&id); err != nil {
				objects.Close()
				return v, err
			}
			validObjects[id] = true
		}
		err = objects.Err()
		objects.Close()
		if err != nil {
			return v, err
		}
	}
	for i := range v.Participants {
		state := &v.Participants[i].State
		if state.ObjectID != "" && !validObjects[state.ObjectID] {
			state.ObjectID = ""
			state.Activity = "viewing"
		}
		selection := []string{}
		for _, id := range state.Selection {
			if validObjects[id] {
				selection = append(selection, id)
			}
		}
		state.Selection = selection
	}
	leaseRows, e := tx.Query(ctx, `SELECT to_jsonb(l) FROM edit_leases l WHERE project_id=$1 AND branch_id=$2 ORDER BY resource_kind,resource_id LIMIT 500`, projectID, branchID)
	if e != nil {
		return v, e
	}
	records := []domain.Row{}
	for leaseRows.Next() {
		var b []byte
		if e = leaseRows.Scan(&b); e != nil {
			leaseRows.Close()
			return v, e
		}
		var r domain.Row
		json.Unmarshal(b, &r)
		records = append(records, r)
	}
	e = leaseRows.Err()
	leaseRows.Close()
	if e != nil {
		return v, e
	}
	for _, r := range records {
		res, err := collaborationResource(ctx, tx, projectID, domain.String(r, "resource_kind"), domain.String(r, "resource_id"))
		if err != nil {
			var de *domain.Error
			if errors.As(err, &de) && de.Code == "not_found" {
				continue
			}
			return v, err
		}
		lease, err := leaseView(ctx, tx, p.WorkspaceID, projectID, res, r, v.ServerTime)
		if err != nil {
			return v, err
		}
		v.Leases = append(v.Leases, lease)
	}
	live := map[string]bool{}
	for _, person := range v.Participants {
		live[person.ClientID] = true
	}
	for i := range v.Participants {
		person := &v.Participants[i]
		if !live[person.State.FollowingClientID] {
			person.State.FollowingClientID = ""
		}
		if member.Archived || !editRole(person.User.Role) {
			person.State.Activity = "viewing"
		}
		if person.State.Activity == "editing" && (person.State.Surface == "timeline" || person.State.Surface == "mask") {
			holds := false
			for _, lease := range v.Leases {
				if lease.Status == "held" && lease.ClientID == person.ClientID && lease.Holder.ID == person.User.ID && (person.State.Surface == "timeline" && lease.ResourceKind == "timeline" || person.State.Surface == "mask" && lease.ResourceKind == "mask" && lease.ResourceID == person.State.ObjectID) {
					holds = true
					break
				}
			}
			if !holds {
				person.State.Activity = "viewing"
			}
		}
	}
	return v, tx.Commit(ctx)
}
func (s *Store) LeaseAudit(ctx context.Context, p Principal, projectID string, after int64) ([]domain.Row, error) {
	if _, e := collaborationAccess(ctx, s.Pool, p, projectID, false, false); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(a)||jsonb_build_object('actor_name',u.name) FROM edit_lease_audit a JOIN users u ON u.id=a.actor_id WHERE a.project_id=$1 AND a.seq>$2 ORDER BY a.seq LIMIT 100`, projectID, after)
	if e != nil {
		return nil, e
	}
	for i, r := range rr {
		rr[i] = API(r)
	}
	return rr, nil
}
