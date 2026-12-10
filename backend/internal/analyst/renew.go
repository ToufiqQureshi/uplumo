package analyst

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// GrowMy reminds the workspace's owners and admins before the add-on ends:
// once three days before and once on the last day. The add-on does not renew
// by itself, so these emails are how a customer keeps it.
const (
	remindEarly = 3 * 24 * time.Hour
	remindLast  = 24 * time.Hour
	// maxRemindersPerTick bounds one pass; the rest go on the next tick.
	maxRemindersPerTick = 50
)

// reminder is one claimed renewal email.
type reminder struct {
	org, name string
	until     time.Time
	column    string
}

// RemindRenewals sends the due renewal emails and returns how many
// workspaces it emailed. Each reminder is claimed with a conditional update,
// so two replicas never send the same one; a send that reaches nobody
// releases the claim for the next tick.
func (s *Service) RemindRenewals(ctx context.Context) (int, error) {
	if s.DB == nil || s.Mailer == nil || strings.TrimSpace(s.RenewTemplateID) == "" {
		return 0, nil
	}
	now := s.now()
	sent := 0
	// The last-day reminder first, so a workspace inside one day gets that
	// one, not a late "three days left".
	for _, w := range []struct {
		column     string
		from, upTo time.Duration
	}{
		{"reminded_last_for", 0, remindLast},
		{"reminded_early_for", remindLast, remindEarly},
	} {
		rows, err := s.DB.Query(ctx, `
			UPDATE go_rifza_access a SET `+w.column+` = a.active_until, updated_at = now()
			FROM organization o
			WHERE o.id = a.organization_id
				AND a.organization_id IN (
					SELECT organization_id FROM go_rifza_access
					WHERE active_until > $1 AND active_until <= $2
						AND `+w.column+` IS DISTINCT FROM active_until
					ORDER BY active_until LIMIT $3)
				AND a.`+w.column+` IS DISTINCT FROM a.active_until
			RETURNING a.organization_id, o.name, a.active_until`,
			now.Add(w.from), now.Add(w.upTo), maxRemindersPerTick)
		if err != nil {
			return sent, fmt.Errorf("claim rifza renewal reminders: %w", err)
		}
		var due []reminder
		for rows.Next() {
			r := reminder{column: w.column}
			if err := rows.Scan(&r.org, &r.name, &r.until); err != nil {
				rows.Close()
				return sent, fmt.Errorf("read rifza renewal reminder: %w", err)
			}
			due = append(due, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return sent, fmt.Errorf("claim rifza renewal reminders: %w", err)
		}
		for _, r := range due {
			ok, err := s.remind(ctx, r, now)
			if err != nil {
				return sent, err
			}
			if ok {
				sent++
			}
		}
	}
	return sent, nil
}

// remind emails r's owners and admins. When no one could be emailed the
// claim is released, so the next tick tries again.
func (s *Service) remind(ctx context.Context, r reminder, now time.Time) (bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT u.email FROM member m JOIN "user" u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.role IN ('owner', 'admin') AND u.email <> '' ORDER BY 1`, r.org)
	if err != nil {
		return false, fmt.Errorf("read rifza renewal recipients: %w", err)
	}
	var recipients []string
	for rows.Next() {
		var email string
		if err := rows.Scan(&email); err != nil {
			rows.Close()
			return false, fmt.Errorf("read rifza renewal recipient: %w", err)
		}
		recipients = append(recipients, email)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("read rifza renewal recipients: %w", err)
	}
	vars := renewVariables(r, now, s.PublicURL)
	delivered := 0
	var lastErr error
	for _, to := range recipients {
		if err := s.Mailer.SendTransactional(ctx, to, s.RenewTemplateID, vars); err != nil {
			lastErr = err
			continue
		}
		delivered++
	}
	if delivered > 0 {
		return true, nil
	}
	release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.DB.Exec(release, `UPDATE go_rifza_access SET `+r.column+` = NULL WHERE organization_id = $1 AND `+r.column+` = $2`, r.org, r.until); err != nil {
		return false, fmt.Errorf("release rifza renewal reminder: %w", err)
	}
	if lastErr != nil {
		s.logger().WarnContext(ctx, "rifza renewal reminder not delivered", "organization", r.org, "err", lastErr)
	} else if len(recipients) == 0 {
		s.logger().WarnContext(ctx, "rifza renewal reminder has no owner or admin email", "organization", r.org)
	}
	return false, nil
}

// renewVariables are the Loops template's variables. Every one is set:
// Loops rejects an empty variable.
func renewVariables(r reminder, now time.Time, publicURL string) map[string]string {
	days := int(r.until.Sub(now).Hours()/24) + 1
	left := "1 day"
	if days > 1 {
		left = strconv.Itoa(days) + " days"
	}
	return map[string]string{
		"analystName":   Name,
		"workspaceName": cmp.Or(strings.TrimSpace(r.name), "your workspace"),
		"timeLeft":      left,
		"endsOn":        r.until.UTC().Format("2 January 2006"),
		"renewUrl":      strings.TrimRight(publicURL, "/") + "/billing",
	}
}
