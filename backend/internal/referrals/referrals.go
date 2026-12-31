// Package referrals is Uplumo's referral program: a workspace shares its code,
// and when a workspace that signed up with it pays for Pro, Business or GrowMy,
// the sharer earns a commission into a wallet it can withdraw from.
//
// Commissions come only from captured payments (go_billing_payments), never
// from sign-ups. Rates, the six-month window, the hold and the withdrawal
// minimums live in the plan catalog.
package referrals

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/ids"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

// Errors the handlers turn into answers for the customer.
var (
	ErrInvalid        = errors.New("invalid referral request")
	ErrNotFound       = errors.New("referral not found")
	ErrNotOwner       = errors.New("only the workspace owner can withdraw")
	ErrBelowMinimum   = errors.New("wallet is below the minimum withdrawal")
	ErrOpenRequest    = errors.New("a withdrawal is already requested")
	ErrAlreadyDecided = errors.New("withdrawal already decided")
)

// Service reads and writes the referral tables.
type Service struct {
	DB *pgxpool.Pool
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// codeAlphabet leaves out 0, O, 1 and I, which read alike.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// CodeLength is the length of every referral code.
const CodeLength = 8

func newCode() (string, error) {
	b := make([]byte, CodeLength)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate referral code: %w", err)
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}

// NormalizeCode upper-cases code and reports whether it has a code's shape.
// It only checks the shape; whether the code exists is the database's answer.
func NormalizeCode(code string) (string, bool) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != CodeLength {
		return "", false
	}
	for _, c := range code {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return "", false
		}
	}
	return code, true
}

// Code returns the workspace's referral code, creating it on first use.
func (s *Service) Code(ctx context.Context, orgID string) (string, error) {
	if orgID == "" {
		return "", ErrInvalid
	}
	for range 5 {
		code, err := newCode()
		if err != nil {
			return "", err
		}
		// A second request racing this one keeps the first code: the
		// organization is the key, so only one row can exist.
		var stored string
		err = s.DB.QueryRow(ctx, `INSERT INTO go_referral_codes(organization_id, code) VALUES($1,$2)
			ON CONFLICT (organization_id) DO UPDATE SET code = go_referral_codes.code
			RETURNING code`, orgID, code).Scan(&stored)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue // another workspace already has this code; draw again
		}
		if err != nil {
			return "", fmt.Errorf("referral code for %s: %w", orgID, err)
		}
		return stored, nil
	}
	return "", fmt.Errorf("referral code for %s: no free code after 5 draws", orgID)
}

// ClaimResult says what a claim did, for the browser.
type ClaimResult string

// Claim outcomes. Only Claimed links the workspaces.
const (
	Claimed ClaimResult = "claimed"
	// Ignored covers every refusal: an unknown code, the workspace's own code,
	// a workspace that is already referred or has paid before.
	Ignored ClaimResult = "ignored"
)

// Claim links orgID to the workspace whose code it is, once. A workspace can
// be referred only before its first payment, never by itself or by a
// workspace userID belongs to, and never twice.
func (s *Service) Claim(ctx context.Context, orgID, userID, rawCode string) (ClaimResult, error) {
	code, ok := NormalizeCode(rawCode)
	if !ok || orgID == "" || userID == "" {
		return Ignored, nil
	}
	tag, err := s.DB.Exec(ctx, `INSERT INTO go_referrals(referred_organization_id, referrer_organization_id)
		SELECT $1, c.organization_id FROM go_referral_codes c
		WHERE c.code = $2 AND c.organization_id <> $1
		  AND NOT EXISTS (SELECT 1 FROM member m WHERE m.organization_id = c.organization_id AND m.user_id = $3)
		  AND NOT EXISTS (SELECT 1 FROM go_billing_payments p WHERE p.organization_id = $1)
		ON CONFLICT (referred_organization_id) DO NOTHING`, orgID, code, userID)
	if err != nil {
		return "", fmt.Errorf("claim referral for %s: %w", orgID, err)
	}
	if tag.RowsAffected() == 1 {
		return Claimed, nil
	}
	return Ignored, nil
}

// Beginner is a pool or a transaction (pgx nests a transaction as a
// savepoint).
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// RecordCommission gives the referrer of the paying workspace its share of a
// captured payment already stored in go_billing_payments. It does nothing
// when the item earns nothing, the workspace was not referred, the payment
// came before the referral or after ReferralMonths from the workspace's first
// payment, or the customer's plan payments already earned
// ReferralPlanPayments times. It is safe to call again for the same payment.
// A per-workspace lock makes concurrent payments of one customer count the
// plan-payment cap one after another, so the cap cannot be passed.
func RecordCommission(ctx context.Context, db Beginner, paymentID, item string, paidAt time.Time) error {
	rate := plans.ReferralRateBPS(item)
	if rate == 0 || paymentID == "" {
		return nil
	}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('referral-commission:' || organization_id, 0))
			FROM go_billing_payments WHERE payment_id = $1`, paymentID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO go_referral_commissions(payment_id, referrer_organization_id, referred_organization_id, rate_bps, available_at)
		SELECT p.payment_id, r.referrer_organization_id, p.organization_id, $2, $3
		FROM go_billing_payments p
		JOIN go_referrals r ON r.referred_organization_id = p.organization_id
		JOIN organization o ON o.id = r.referrer_organization_id
		WHERE p.payment_id = $1
		  AND p.paid_at >= r.created_at
		  AND p.paid_at < (SELECT min(f.paid_at) FROM go_billing_payments f WHERE f.organization_id = p.organization_id) + make_interval(months => $4)
		  AND (p.kind <> 'subscription' OR (
		    SELECT count(*) FROM go_referral_commissions c
		    JOIN go_billing_payments cp ON cp.payment_id = c.payment_id
		    WHERE c.referred_organization_id = p.organization_id AND cp.kind = 'subscription') < $5)
		ON CONFLICT (payment_id) DO NOTHING`,
			paymentID, rate, AddBusinessDays(paidAt, plans.ReferralHoldBusinessDays), plans.ReferralMonths, plans.ReferralPlanPayments)
		return err
	})
	if err != nil {
		return fmt.Errorf("record referral commission for payment %s: %w", paymentID, err)
	}
	return nil
}

// AddBusinessDays is t moved n weekdays (Monday to Friday, UTC) ahead. No
// public holidays: they differ by country, and the program is global.
func AddBusinessDays(t time.Time, n int) time.Time {
	t = t.UTC()
	for n > 0 {
		t = t.AddDate(0, 0, 1)
		if wd := t.Weekday(); wd != time.Saturday && wd != time.Sunday {
			n--
		}
	}
	return t
}

// commissionAmountSQL is a commission in the currency's subunits: the share
// of what the payment kept after refunds, rounded down.
const commissionAmountSQL = `((p.amount - p.amount_refunded) * c.rate_bps / 10000)`

// Wallet is one currency's balance, in the currency's subunits.
type Wallet struct {
	Currency string `json:"currency"`
	// Pending is earned but still inside the hold.
	Pending int64 `json:"pending"`
	// NextAvailableAt is when the earliest pending commission is released.
	NextAvailableAt *time.Time `json:"nextAvailableAt,omitempty"`
	// Available can be withdrawn now (may be negative after a late refund).
	Available int64 `json:"available"`
	// Requested is in an open withdrawal; Withdrawn has been paid out.
	Requested int64 `json:"requested"`
	Withdrawn int64 `json:"withdrawn"`
	// MinWithdrawal is the smallest withdrawal, in subunits.
	MinWithdrawal int64 `json:"minWithdrawal"`
	CanWithdraw   bool  `json:"canWithdraw"`
}

// Commission is one payment that earned, as the referrer sees it. The
// referred workspace is not named: its billing is its own.
type Commission struct {
	PaidAt      time.Time `json:"paidAt"`
	Item        string    `json:"item"`
	ItemName    string    `json:"itemName"`
	Currency    string    `json:"currency"`
	Amount      int64     `json:"amount"`
	RateBPS     int       `json:"rateBps"`
	AvailableAt time.Time `json:"availableAt"`
	// Status is pending, available or refunded.
	Status string `json:"status"`
}

// Withdrawal is one payout request.
type Withdrawal struct {
	ID        string     `json:"id"`
	Currency  string     `json:"currency"`
	Amount    int64      `json:"amount"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"createdAt"`
	DecidedAt *time.Time `json:"decidedAt,omitempty"`
	Note      string     `json:"note,omitempty"`
}

// Rate is one item that earns.
type Rate struct {
	Item     string `json:"item"`
	ItemName string `json:"itemName"`
	RateBPS  int    `json:"rateBps"`
}

// Overview is the referral page.
type Overview struct {
	Code string `json:"code"`
	// Referred is how many workspaces joined with the code; Paying how many
	// of them have paid for something that earned.
	Referred    int          `json:"referred"`
	Paying      int          `json:"paying"`
	Wallets     []Wallet     `json:"wallets"`
	Commissions []Commission `json:"commissions"`
	Withdrawals []Withdrawal `json:"withdrawals"`
	Rates       []Rate       `json:"rates"`
	Months      int          `json:"months"`
	HoldDays    int          `json:"holdBusinessDays"`
}

// currencies are the wallets every workspace has, in display order.
var currencies = []string{plans.USD, plans.INR}

// Overview returns orgID's code, counts, wallets and recent history.
func (s *Service) Overview(ctx context.Context, orgID string) (Overview, error) {
	code, err := s.Code(ctx, orgID)
	if err != nil {
		return Overview{}, err
	}
	o := Overview{Code: code, Months: plans.ReferralMonths, HoldDays: plans.ReferralHoldBusinessDays}
	for item, rate := range plans.ReferralRates() {
		o.Rates = append(o.Rates, Rate{Item: item, ItemName: plans.ItemName(item), RateBPS: rate})
	}
	slices.SortFunc(o.Rates, func(a, b Rate) int { return cmp.Or(b.RateBPS-a.RateBPS, strings.Compare(a.Item, b.Item)) })
	if err := s.DB.QueryRow(ctx, `SELECT count(*),
		count(*) FILTER (WHERE EXISTS (SELECT 1 FROM go_referral_commissions c WHERE c.referred_organization_id = r.referred_organization_id))
		FROM go_referrals r WHERE r.referrer_organization_id = $1`, orgID).Scan(&o.Referred, &o.Paying); err != nil {
		return Overview{}, fmt.Errorf("count referrals of %s: %w", orgID, err)
	}
	if o.Wallets, err = s.wallets(ctx, s.DB, orgID); err != nil {
		return Overview{}, err
	}
	now := s.now()
	rows, err := s.DB.Query(ctx, `SELECT p.paid_at, p.item, p.currency, `+commissionAmountSQL+`, c.rate_bps, c.available_at, p.amount_refunded >= p.amount
		FROM go_referral_commissions c JOIN go_billing_payments p ON p.payment_id = c.payment_id
		WHERE c.referrer_organization_id = $1 ORDER BY p.paid_at DESC LIMIT 50`, orgID)
	if err != nil {
		return Overview{}, fmt.Errorf("list commissions of %s: %w", orgID, err)
	}
	o.Commissions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Commission, error) {
		var c Commission
		var refunded bool
		err := row.Scan(&c.PaidAt, &c.Item, &c.Currency, &c.Amount, &c.RateBPS, &c.AvailableAt, &refunded)
		c.ItemName = plans.ItemName(c.Item)
		switch {
		case refunded:
			c.Status = "refunded"
		case c.AvailableAt.After(now):
			c.Status = "pending"
		default:
			c.Status = "available"
		}
		return c, err
	})
	if err != nil {
		return Overview{}, fmt.Errorf("read commissions of %s: %w", orgID, err)
	}
	rows, err = s.DB.Query(ctx, `SELECT id, currency, amount, status, created_at, decided_at, note
		FROM go_referral_withdrawals WHERE organization_id = $1 ORDER BY created_at DESC LIMIT 50`, orgID)
	if err != nil {
		return Overview{}, fmt.Errorf("list withdrawals of %s: %w", orgID, err)
	}
	o.Withdrawals, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Withdrawal, error) {
		var w Withdrawal
		return w, row.Scan(&w.ID, &w.Currency, &w.Amount, &w.Status, &w.CreatedAt, &w.DecidedAt, &w.Note)
	})
	if err != nil {
		return Overview{}, fmt.Errorf("read withdrawals of %s: %w", orgID, err)
	}
	return o, nil
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Service) wallets(ctx context.Context, q querier, orgID string) ([]Wallet, error) {
	now := s.now()
	wallets := make([]Wallet, 0, len(currencies))
	for _, currency := range currencies {
		w := Wallet{Currency: currency, MinWithdrawal: plans.ReferralMinWithdrawal(currency) * 100}
		var earned int64
		if err := q.QueryRow(ctx, `SELECT
			COALESCE(sum(`+commissionAmountSQL+`) FILTER (WHERE c.available_at > $3), 0),
			COALESCE(sum(`+commissionAmountSQL+`) FILTER (WHERE c.available_at <= $3), 0),
			min(c.available_at) FILTER (WHERE c.available_at > $3 AND p.amount_refunded < p.amount)
			FROM go_referral_commissions c JOIN go_billing_payments p ON p.payment_id = c.payment_id
			WHERE c.referrer_organization_id = $1 AND p.currency = $2`, orgID, currency, now).Scan(&w.Pending, &earned, &w.NextAvailableAt); err != nil {
			return nil, fmt.Errorf("%s wallet of %s: %w", currency, orgID, err)
		}
		if err := q.QueryRow(ctx, `SELECT
			COALESCE(sum(amount) FILTER (WHERE status = 'requested'), 0),
			COALESCE(sum(amount) FILTER (WHERE status = 'paid'), 0)
			FROM go_referral_withdrawals WHERE organization_id = $1 AND currency = $2`, orgID, currency).Scan(&w.Requested, &w.Withdrawn); err != nil {
			return nil, fmt.Errorf("%s withdrawals of %s: %w", currency, orgID, err)
		}
		w.Available = earned - w.Requested - w.Withdrawn
		w.CanWithdraw = w.Requested == 0 && w.Available >= w.MinWithdrawal
		wallets = append(wallets, w)
	}
	return wallets, nil
}

// MaxPayoutDetails is the longest payout instruction a customer can leave.
const MaxPayoutDetails = 500

// RequestWithdrawal asks for the whole available balance of one wallet to be
// paid to details (a UPI id, bank account, PayPal or Wise address). Only the
// workspace owner can ask, at most one open request per wallet.
func (s *Service) RequestWithdrawal(ctx context.Context, orgID, userID, role, currency, details string) (Withdrawal, error) {
	details = strings.TrimSpace(details)
	if plans.ReferralMinWithdrawal(currency) == 0 || len([]rune(details)) < 3 || len([]rune(details)) > MaxPayoutDetails {
		return Withdrawal{}, ErrInvalid
	}
	if role != "owner" {
		return Withdrawal{}, ErrNotOwner
	}
	id, err := ids.New()
	if err != nil {
		return Withdrawal{}, err
	}
	var w Withdrawal
	err = pgdb.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		// Serializes requests of one workspace, so two clicks read one balance.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('referral-wallet:' || $1, 0))`, orgID); err != nil {
			return err
		}
		wallets, err := s.wallets(ctx, tx, orgID)
		if err != nil {
			return err
		}
		var wallet Wallet
		for _, candidate := range wallets {
			if candidate.Currency == currency {
				wallet = candidate
			}
		}
		if wallet.Requested > 0 {
			return ErrOpenRequest
		}
		if wallet.Available < wallet.MinWithdrawal {
			return ErrBelowMinimum
		}
		return tx.QueryRow(ctx, `INSERT INTO go_referral_withdrawals(id, organization_id, currency, amount, payout_details, requested_by)
			VALUES($1,$2,$3,$4,$5,$6) RETURNING id, currency, amount, status, created_at`,
			id, orgID, currency, wallet.Available, details, userID).Scan(&w.ID, &w.Currency, &w.Amount, &w.Status, &w.CreatedAt)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Withdrawal{}, ErrOpenRequest
	}
	if err != nil {
		if errors.Is(err, ErrOpenRequest) || errors.Is(err, ErrBelowMinimum) {
			return Withdrawal{}, err
		}
		return Withdrawal{}, fmt.Errorf("request withdrawal for %s: %w", orgID, err)
	}
	return w, nil
}

// StaffWithdrawal is a withdrawal as staff see it, with who to pay and how.
type StaffWithdrawal struct {
	Withdrawal
	OrganizationID string `json:"organizationId"`
	Workspace      string `json:"workspace"`
	OwnerEmail     string `json:"ownerEmail"`
	PayoutDetails  string `json:"payoutDetails"`
	// ShortBy is how much of an open request the wallet no longer covers,
	// because a payment was refunded after it was made; 0 when it covers all.
	ShortBy int64 `json:"shortBy"`
}

// StaffWithdrawals lists open requests first, then the most recent decided.
func (s *Service) StaffWithdrawals(ctx context.Context) ([]StaffWithdrawal, error) {
	rows, err := s.DB.Query(ctx, `SELECT w.id, w.currency, w.amount, w.status, w.created_at, w.decided_at, w.note,
		w.organization_id, COALESCE(o.name, ''), COALESCE((SELECT u.email FROM member m JOIN "user" u ON u.id = m.user_id
		  WHERE m.organization_id = w.organization_id AND m.role = 'owner' ORDER BY m.created_at LIMIT 1), ''), w.payout_details
		FROM go_referral_withdrawals w LEFT JOIN organization o ON o.id = w.organization_id
		ORDER BY (w.status = 'requested') DESC, w.created_at DESC LIMIT 200`)
	if err != nil {
		return nil, fmt.Errorf("list withdrawals: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (StaffWithdrawal, error) {
		var w StaffWithdrawal
		return w, row.Scan(&w.ID, &w.Currency, &w.Amount, &w.Status, &w.CreatedAt, &w.DecidedAt, &w.Note,
			&w.OrganizationID, &w.Workspace, &w.OwnerEmail, &w.PayoutDetails)
	})
	if err != nil {
		return nil, fmt.Errorf("read withdrawals: %w", err)
	}
	for i := range list {
		w := &list[i]
		if w.Status != "requested" {
			continue
		}
		wallets, err := s.wallets(ctx, s.DB, w.OrganizationID)
		if err != nil {
			return nil, err
		}
		for _, wallet := range wallets {
			if wallet.Currency == w.Currency {
				w.ShortBy = max(0, -wallet.Available)
			}
		}
	}
	return list, nil
}

// Decide marks an open withdrawal paid (staff sent the money) or rejected
// (the amount goes back to the wallet). A decided withdrawal never changes.
func (s *Service) Decide(ctx context.Context, staffUserID, id, status, note string) error {
	note = strings.TrimSpace(note)
	if (status != "paid" && status != "rejected") || len([]rune(note)) > 500 || id == "" {
		return ErrInvalid
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_referral_withdrawals SET status = $2, note = $3, decided_at = $4, decided_by = $5
		WHERE id = $1 AND status = 'requested'`, id, status, note, s.now(), staffUserID)
	if err != nil {
		return fmt.Errorf("decide withdrawal %s: %w", id, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var exists bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_referral_withdrawals WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("find withdrawal %s: %w", id, err)
	}
	if !exists {
		return ErrNotFound
	}
	return ErrAlreadyDecided
}
