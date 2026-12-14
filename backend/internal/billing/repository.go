package billing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

type repository struct {
	db *pgxpool.Pool
}

type planUsage struct {
	Sites, Members, TrackedKeywords int
}

// planUsage counts retained workspace data. Downgrades never delete it;
// callers use these counts to pause new paid work until the workspace fits.
func (r repository) planUsage(ctx context.Context, orgID string) (planUsage, error) {
	var usage planUsage
	err := r.db.QueryRow(ctx, `
		SELECT
			-- The domain-less "Default" placeholder is not a website.
			(SELECT count(*) FROM projects WHERE organization_id = $1 AND archived_at IS NULL
			 AND NOT (name = 'Default' AND domain IS NULL)),
			(SELECT count(*) FROM member WHERE organization_id = $1)
			  + (SELECT count(*) FROM invitation WHERE organization_id = $1 AND status = 'pending' AND expires_at > now()),
			(SELECT count(*) FROM go_rank_tracking_keywords k
			 JOIN go_rank_tracking_configs c ON c.id = k.config_id AND c.is_active
			 JOIN projects p ON p.id = c.project_id AND p.archived_at IS NULL
			 WHERE p.organization_id = $1)
	`, orgID).Scan(&usage.Sites, &usage.Members, &usage.TrackedKeywords)
	if err != nil {
		return planUsage{}, fmt.Errorf("count plan usage for organization %s: %w", orgID, err)
	}
	return usage, nil
}

type billingConnection interface {
	querier
	execer
}

// querier is a pool, a connection or a transaction.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// subscription is an organization's stored subscription state.
type subscription struct {
	OrganizationID string
	ID             string
	Plan           string
	// Currency is what the subscription bills in (plans.INR, plans.USD).
	Currency string
	// Provider is providerRazorpay or providerPaddle.
	Provider string
	// Status is in Razorpay's words; Paddle's are mapped (paddleStatus).
	Status           string
	CurrentPeriodEnd *time.Time
	// CancelAtPeriodEnd is set when the customer cancelled and keeps the
	// plan until CurrentPeriodEnd.
	CancelAtPeriodEnd bool
	// CancelScheduled, when not nil, replaces the stored CancelAtPeriodEnd.
	// Paddle events carry it; Razorpay's do not, so it stays as Cancel set it.
	CancelScheduled *bool
	// EventAt is the provider's time of this state.
	EventAt time.Time
}

// lockBillingOperation serializes provider operations across server instances.
// Its reads and writes use the returned connection. Unlock releases the session
// advisory lock without holding a transaction open across provider calls.
func (r repository) lockBillingOperation(ctx context.Context, key string) (q billingConnection, unlock func(), err error) {
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("acquire billing lock connection: %w", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1, 0))`, key); err != nil {
		conn.Release()
		return nil, nil, fmt.Errorf("lock billing operation: %w", err)
	}
	return conn, func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, key); err != nil {
			// Closing the connection releases the lock.
			_ = conn.Conn().Close(unlockCtx)
		}
		conn.Release()
	}, nil
}

// addOnSites returns the websites orgID's running site add-ons add now, and
// the most its add-ons ever added at the same time. A workspace keeps the
// sites it added under an add-on after the add-on runs out, but cannot add
// new ones; buying many add-ons one after another does not stack.
func (r repository) addOnSites(ctx context.Context, orgID string) (active, peak int, err error) {
	err = r.db.QueryRow(ctx, `
		WITH addon AS (
			SELECT sites, sites_until FROM go_billing_topups
			WHERE organization_id = $1 AND status = 'paid' AND sites > 0 AND sites_until IS NOT NULL)
		SELECT
			COALESCE((SELECT sum(sites) FROM addon WHERE sites_until > now()), 0),
			COALESCE((SELECT max(running) FROM (
				SELECT (SELECT sum(b.sites) FROM addon b
					WHERE b.sites_until >= a.sites_until AND b.sites_until - make_interval(days => $2) < a.sites_until) AS running
				FROM addon a) totals), 0)`,
		orgID, plans.SiteAddOnDays,
	).Scan(&active, &peak)
	if err != nil {
		return 0, 0, fmt.Errorf("load site add-ons of organization %s: %w", orgID, err)
	}
	return active, peak, nil
}

// subscription returns orgID's subscription, and false when it has none.
func (r repository) subscription(ctx context.Context, orgID string) (subscription, bool, error) {
	return loadSubscription(ctx, r.db, orgID)
}

func loadSubscription(ctx context.Context, q querier, orgID string) (subscription, bool, error) {
	var s subscription
	err := q.QueryRow(ctx, `
		SELECT provider_subscription_id, plan, currency, provider, status, current_period_end, cancel_at_period_end, event_at
		FROM go_billing_subscriptions WHERE organization_id = $1`,
		orgID,
	).Scan(&s.ID, &s.Plan, &s.Currency, &s.Provider, &s.Status, &s.CurrentPeriodEnd, &s.CancelAtPeriodEnd, &s.EventAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return subscription{}, false, nil
	}
	if err != nil {
		return subscription{}, false, fmt.Errorf("load subscription: %w", err)
	}
	return s, true, nil
}

// ownedByAny reports whether an owner of orgID has one of emails as their
// verified address. emails must be lower case.
func (r repository) ownedByAny(ctx context.Context, orgID string, emails []string) (bool, error) {
	var owned bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM member m JOIN "user" u ON u.id = m.user_id
			WHERE m.organization_id = $1 AND m.role = 'owner'
				AND u.email_verified AND lower(u.email) = ANY($2))`,
		orgID, emails,
	).Scan(&owned)
	if err != nil {
		return false, fmt.Errorf("look up the owners of organization %s: %w", orgID, err)
	}
	return owned, nil
}

// startSubscription stores a just-created checkout s as its organization's
// subscription, unless the current subscription has one of liveStatuses. It
// reports whether s was stored. event_at never moves back, so a late webhook
// about the replaced subscription stays stale.
func startSubscription(ctx context.Context, q querier, s subscription, liveStatuses []string) (bool, error) {
	var stored bool
	err := q.QueryRow(ctx, `
		INSERT INTO go_billing_subscriptions
			(organization_id, provider_subscription_id, plan, currency, provider, status, current_period_end, event_at)
		VALUES ($1, $2, $3, $7, $8, $4, NULL, $5)
		ON CONFLICT (organization_id) DO UPDATE SET
			provider_subscription_id = EXCLUDED.provider_subscription_id,
			plan = EXCLUDED.plan,
			currency = EXCLUDED.currency,
			provider = EXCLUDED.provider,
			status = EXCLUDED.status,
			current_period_end = NULL,
			cancel_at_period_end = false,
			event_at = greatest(go_billing_subscriptions.event_at, EXCLUDED.event_at),
			updated_at = now()
		WHERE go_billing_subscriptions.status <> ALL ($6)
		RETURNING true`,
		s.OrganizationID, s.ID, s.Plan, s.Status, s.EventAt, liveStatuses, s.Currency, s.Provider,
	).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store subscription %s: %w", s.ID, err)
	}
	return true, nil
}

// markCancelled records that the customer cancelled subscription subID of
// orgID. status is the state the provider answered with: unchanged when the plan
// runs to the end of the paid cycle (atPeriodEnd), "cancelled" when it ended
// now. It reports false when orgID's subscription is no longer subID.
//
// event_at is left alone: the webhook that follows carries the full state
// and must still be applied.
func (r repository) markCancelled(ctx context.Context, orgID, subID, status string, atPeriodEnd bool) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE go_billing_subscriptions
		SET status = $3, cancel_at_period_end = $4, updated_at = now()
		WHERE organization_id = $1 AND provider_subscription_id = $2`,
		orgID, subID, status, atPeriodEnd,
	)
	if err != nil {
		return false, fmt.Errorf("mark subscription %s cancelled: %w", subID, err)
	}
	return tag.RowsAffected() == 1, nil
}

// eventOutcome is what applyEvent did with a delivery.
type eventOutcome int

const (
	// eventApplied: the delivery was recorded and applied.
	eventApplied eventOutcome = iota
	// eventDuplicateDelivery: the event id was seen before.
	eventDuplicateDelivery
	// eventSecondLiveSubscription: the workspace already has another live
	// subscription. The rejected subscription can never earn credits.
	eventSecondLiveSubscription
)

// applyEvent records eventID and stores s as its organization's
// subscription state, in one transaction. It returns false, changing
// nothing, when eventID was recorded before.
//
// The state is stored when it is at least as new as the stored state, and
// is either the same subscription or replaces one that is not in
// liveStatuses. An organization that no longer exists gets no row.
func (r repository) applyEvent(ctx context.Context, eventID string, s subscription, liveStatuses []string, grantCredits int64, grantIdentities []string) (eventOutcome, error) {
	outcome := eventApplied
	err := pgdb.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('billing-webhook:' || $1, 0))`, s.OrganizationID); err != nil {
			return fmt.Errorf("lock subscription webhook: %w", err)
		}
		rejectedKey := "duplicate-subscription:" + s.OrganizationID + ":" + s.ID
		rejected, err := eventRecorded(ctx, tx, rejectedKey)
		if err != nil {
			return err
		}
		if rejected {
			outcome = eventSecondLiveSubscription
			return nil
		}
		seen, err := eventRecorded(ctx, tx, eventID)
		if err != nil {
			return err
		}
		if seen {
			outcome = eventDuplicateDelivery
			return nil
		}
		var storedID, storedStatus string
		err = tx.QueryRow(ctx, `
		SELECT provider_subscription_id, status FROM go_billing_subscriptions
		WHERE organization_id = $1 FOR UPDATE`, s.OrganizationID,
		).Scan(&storedID, &storedStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("load subscription: %w", err)
		}
		if storedID != "" && storedID != s.ID && slices.Contains(liveStatuses, storedStatus) && slices.Contains(liveStatuses, s.Status) {
			outcome = eventSecondLiveSubscription
			return recordEvent(ctx, tx, rejectedKey)
		}

		tag, err := tx.Exec(ctx, `
		INSERT INTO go_billing_webhook_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`,
			eventID,
		)
		if err != nil {
			return fmt.Errorf("record event: %w", err)
		}
		if tag.RowsAffected() == 0 {
			outcome = eventDuplicateDelivery
			return nil
		}
		if grantCredits > 0 {
			for _, identity := range grantIdentities {
				tag, err := tx.Exec(ctx, `
				INSERT INTO go_billing_webhook_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, identity)
				if err != nil {
					return fmt.Errorf("record signed grant: %w", err)
				}
				if tag.RowsAffected() == 0 {
					outcome = eventDuplicateDelivery
					grantCredits = 0
				}
			}
		}

		_, err = tx.Exec(ctx, `
		INSERT INTO go_billing_subscriptions
			(organization_id, provider_subscription_id, plan, currency, provider, status, current_period_end, cancel_at_period_end, event_at)
		SELECT $1, $2, $3, $8, $9, $4, $5, COALESCE($10, false), $6 FROM organization WHERE id = $1
		ON CONFLICT (organization_id) DO UPDATE SET
			provider_subscription_id = EXCLUDED.provider_subscription_id,
			plan = EXCLUDED.plan,
			currency = EXCLUDED.currency,
			provider = EXCLUDED.provider,
			status = EXCLUDED.status,
			current_period_end = EXCLUDED.current_period_end,
			cancel_at_period_end = COALESCE($10, go_billing_subscriptions.cancel_at_period_end),
			event_at = EXCLUDED.event_at,
			updated_at = now()
		WHERE go_billing_subscriptions.event_at <= EXCLUDED.event_at
			AND (go_billing_subscriptions.provider_subscription_id = EXCLUDED.provider_subscription_id
				OR go_billing_subscriptions.status <> ALL ($7))`,
			s.OrganizationID, s.ID, s.Plan, s.Status, s.CurrentPeriodEnd, s.EventAt, liveStatuses, s.Currency, s.Provider, s.CancelScheduled,
		)
		if err != nil {
			return fmt.Errorf("store subscription %s: %w", s.ID, err)
		}
		if grantCredits > 0 {
			// Same transaction as the event record, so a failed grant is
			// retried by the provider's redelivery instead of being lost.
			// Each paid month resets the plan credits; packs are kept.
			if err := resetPlanCreditsTx(ctx, tx, s.OrganizationID); err != nil {
				return err
			}
			if err := grantCreditsTx(ctx, tx, s.OrganizationID, grantCredits, "monthly plan credits"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return outcome, nil
}

func eventRecorded(ctx context.Context, q querier, eventID string) (bool, error) {
	var seen bool
	err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_billing_webhook_events WHERE event_id=$1)`, eventID).Scan(&seen)
	if err != nil {
		return false, fmt.Errorf("look up event: %w", err)
	}
	return seen, nil
}

// recordEvent marks an event or a recovery step handled.
func recordEvent(ctx context.Context, q execer, eventID string) error {
	if _, err := q.Exec(ctx, `INSERT INTO go_billing_webhook_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, eventID); err != nil {
		return fmt.Errorf("record event: %w", err)
	}
	return nil
}
