package analyst

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// GrowMy's work: what it proposes, the owner approves, and it then runs.
// Today that is a site audit, which crawls with Uplumo's own crawler and
// costs no credits.

// TaskSiteAudit is a full site audit of the website.
const TaskSiteAudit = "site_audit"

// Task statuses.
const (
	TaskProposed  = "proposed"
	TaskRunning   = "running"
	TaskDone      = "done"
	TaskFailed    = "failed"
	TaskDismissed = "dismissed"
)

// auditStaleAfter is how old the last audit may be before GrowMy proposes a
// new one.
const auditStaleAfter = 30 * 24 * time.Hour

// maxTasksListed bounds the list the screen shows.
const maxTasksListed = 10

// AuditRunner starts a site audit and reads its status. main wires it to
// the audit service.
type AuditRunner interface {
	Start(ctx context.Context, org, projectID, userID, startURL string) (string, error)
	// Status is "running", "completed" or "failed".
	Status(ctx context.Context, auditID, projectID string) (string, error)
}

// Task is one piece of GrowMy's work.
type Task struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Status    string    `json:"status"`
	Reason    string    `json:"reason"`
	RefID     string    `json:"refId"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ErrTaskNotOpen means the task was already approved, finished or dismissed.
var ErrTaskNotOpen = ValidationError("This task is no longer waiting for you.")

// Tasks lists GrowMy's recent work, first bringing running audits up to
// date (a free read of the audit's row).
func (s *Service) Tasks(ctx context.Context, org, projectID string) ([]Task, error) {
	if err := s.memoryAccess(ctx, org, projectID); err != nil {
		return nil, err
	}
	tasks, err := s.listTasks(ctx, org, projectID)
	if err != nil {
		return nil, err
	}
	changed, err := s.settleByLatestAudit(ctx, projectID, tasks)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		if t.Status != TaskRunning || t.Kind != TaskSiteAudit || t.RefID == "" || s.Audits == nil {
			continue
		}
		status, err := s.Audits.Status(ctx, t.RefID, projectID)
		if err != nil {
			s.logger().WarnContext(ctx, "growmy could not read an audit's status", "audit", t.RefID, "err", err)
			continue
		}
		next, message := TaskRunning, ""
		switch status {
		case "completed":
			next = TaskDone
		case "failed":
			next, message = TaskFailed, "The audit could not finish. Open Site Audit for the reason."
		}
		if next == TaskRunning {
			continue
		}
		if _, err := s.DB.Exec(ctx, `UPDATE go_growmy_tasks SET status = $2, error = $3, updated_at = now() WHERE id = $1 AND status = 'running'`, t.ID, next, message); err != nil {
			return nil, fmt.Errorf("update growmy task: %w", err)
		}
		changed = true
	}
	if changed {
		return s.listTasks(ctx, org, projectID)
	}
	return tasks, nil
}

// latestAudit is the project's newest completed site audit, from any
// screen. ok is false when there is none.
func (s *Service) latestAudit(ctx context.Context, projectID string) (id string, at time.Time, ok bool, err error) {
	err = s.DB.QueryRow(ctx, `SELECT id, completed_at FROM go_audits
		WHERE project_id = $1 AND status = 'completed' AND completed_at IS NOT NULL
		ORDER BY completed_at DESC LIMIT 1`, projectID).Scan(&id, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, fmt.Errorf("read latest audit: %w", err)
	}
	return id, at, true, nil
}

// settleByLatestAudit marks an open or failed audit proposal done when a
// site audit finished after it was made (the owner ran one from Site
// Audit), so GrowMy never asks for work that is already done.
func (s *Service) settleByLatestAudit(ctx context.Context, projectID string, tasks []Task) (bool, error) {
	open := slices.ContainsFunc(tasks, func(t Task) bool {
		return t.Kind == TaskSiteAudit && (t.Status == TaskProposed || t.Status == TaskFailed)
	})
	if !open {
		return false, nil
	}
	auditID, at, ok, err := s.latestAudit(ctx, projectID)
	if err != nil || !ok {
		return false, err
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_growmy_tasks SET status = 'done', ref_id = $2, error = '', updated_at = $3
		WHERE project_id = $1 AND kind = $4 AND status IN ('proposed', 'failed') AND created_at < $3`,
		projectID, auditID, at, TaskSiteAudit)
	if err != nil {
		return false, fmt.Errorf("settle growmy audit tasks: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Service) listTasks(ctx context.Context, org, projectID string) ([]Task, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, kind, status, reason, ref_id, error, created_at, updated_at FROM go_growmy_tasks
		WHERE organization_id = $1 AND project_id = $2 ORDER BY seq DESC LIMIT $3`, org, projectID, maxTasksListed)
	if err != nil {
		return nil, fmt.Errorf("read growmy tasks: %w", err)
	}
	tasks, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Task, error) {
		var t Task
		err := row.Scan(&t.ID, &t.Kind, &t.Status, &t.Reason, &t.RefID, &t.Error, &t.CreatedAt, &t.UpdatedAt)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("read growmy tasks: %w", err)
	}
	return tasks, nil
}

// proposeTask adds a proposal unless one of the same kind is open. It
// reports whether a new one was added.
func (s *Service) proposeTask(ctx context.Context, org, projectID, kind, reason string) (bool, error) {
	tag, err := s.DB.Exec(ctx, `INSERT INTO go_growmy_tasks (id, organization_id, project_id, kind, reason, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6) ON CONFLICT (project_id, kind) WHERE status IN ('proposed', 'running') DO NOTHING`,
		"tsk_"+rand.Text(), org, projectID, kind, clip(strings.TrimSpace(reason), maxNoteRunes), s.now())
	if err != nil {
		return false, fmt.Errorf("propose growmy task: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// proposeFromInputs proposes the work the week's data calls for: an audit
// when there is none, or the last is over 30 days old. A website without an
// address cannot be audited, so nothing is proposed for it.
func (s *Service) proposeFromInputs(ctx context.Context, org string, p project, in Inputs) {
	if s.Audits == nil || cleanDomain(p.Domain) == "" {
		return
	}
	projectID := p.ID
	reason := ""
	switch {
	case in.Audit == nil:
		reason = "This website has no site audit yet, so technical problems are unknown."
	case s.now().Sub(in.Audit.CompletedAt) > auditStaleAfter:
		reason = fmt.Sprintf("The last site audit is from %s; pages may have changed since.", in.Audit.CompletedAt.Format("2 January 2006"))
	default:
		return
	}
	if _, err := s.proposeTask(ctx, org, projectID, TaskSiteAudit, reason); err != nil {
		s.logger().WarnContext(ctx, "growmy could not propose an audit", "project", projectID, "err", err)
	}
}

// ApproveTask starts the approved work. A task is approved once: a second
// click finds it no longer proposed.
func (s *Service) ApproveTask(ctx context.Context, org, projectID, userID, id string) ([]Task, error) {
	if err := s.memoryAccess(ctx, org, projectID); err != nil {
		return nil, err
	}
	p, err := s.project(ctx, org, projectID)
	if err != nil {
		return nil, err
	}
	var kind string
	err = s.DB.QueryRow(ctx, `UPDATE go_growmy_tasks SET status = 'running', approved_by = $4, updated_at = now()
		WHERE id = $1 AND organization_id = $2 AND project_id = $3 AND status = 'proposed' RETURNING kind`, id, org, projectID, userID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTaskNotOpen
	}
	if err != nil {
		return nil, fmt.Errorf("approve growmy task: %w", err)
	}
	refID, startErr := s.startTask(ctx, org, p, userID, kind)
	if startErr != nil {
		message := "GrowMy could not start this. Try again from Site Audit."
		if v, ok := errors.AsType[ValidationError](startErr); ok {
			message = v.Error()
		}
		s.logger().WarnContext(ctx, "growmy task did not start", "task", id, "err", startErr)
		if _, err := s.DB.Exec(ctx, `UPDATE go_growmy_tasks SET status = 'failed', error = $2, updated_at = now() WHERE id = $1`, id, message); err != nil {
			return nil, fmt.Errorf("record failed growmy task: %w", err)
		}
		return s.listTasks(ctx, org, projectID)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE go_growmy_tasks SET ref_id = $2, updated_at = now() WHERE id = $1`, id, refID); err != nil {
		return nil, fmt.Errorf("record growmy task: %w", err)
	}
	return s.listTasks(ctx, org, projectID)
}

func (s *Service) startTask(ctx context.Context, org string, p project, userID, kind string) (string, error) {
	switch kind {
	case TaskSiteAudit:
		if s.Audits == nil {
			return "", ValidationError("Site audits are not set up on this server.")
		}
		domain := cleanDomain(p.Domain)
		if domain == "" {
			return "", ValidationError("Add the website's address in the project settings first.")
		}
		return s.Audits.Start(ctx, org, p.ID, userID, "https://"+domain)
	default:
		return "", fmt.Errorf("unknown growmy task kind %q", kind)
	}
}

// DismissTask drops a proposal the owner does not want, or a failed task
// the owner has read.
func (s *Service) DismissTask(ctx context.Context, org, projectID, id string) ([]Task, error) {
	if err := s.memoryAccess(ctx, org, projectID); err != nil {
		return nil, err
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_growmy_tasks SET status = 'dismissed', updated_at = now()
		WHERE id = $1 AND organization_id = $2 AND project_id = $3 AND status IN ('proposed', 'failed')`, id, org, projectID)
	if err != nil {
		return nil, fmt.Errorf("dismiss growmy task: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrTaskNotOpen
	}
	return s.listTasks(ctx, org, projectID)
}

// proposeAuditTool is the chat's propose_site_audit tool. Free: it only
// adds a proposal the owner approves on the screen.
func (s *Service) proposeAuditTool(ctx context.Context, org string, p project, reason string) string {
	if s.Audits == nil {
		return "Not proposed: site audits are not set up on this server."
	}
	if cleanDomain(p.Domain) == "" {
		return "Not proposed: this website has no address yet. Tell the owner to add it in the project settings, then a site audit can run."
	}
	projectID := p.ID
	if strings.TrimSpace(reason) == "" {
		reason = "GrowMy suggested it in the chat."
	}
	added, err := s.proposeTask(ctx, org, projectID, TaskSiteAudit, reason)
	if err != nil {
		s.logger().WarnContext(ctx, "growmy could not propose an audit", "err", err)
		return "Not proposed: GrowMy's work list could not be written right now."
	}
	if !added {
		return "A site audit is already proposed or running; it is under GrowMy's work."
	}
	return "Proposed. The owner approves it under GrowMy's work; it costs no credits."
}
