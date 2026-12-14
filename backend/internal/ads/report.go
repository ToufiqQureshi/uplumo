package ads

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Sale records one customer-supplied lead or sale outcome.
type Sale struct {
	Stage      string `json:"stage"`
	Reference  string `json:"reference"`
	BookedOn   string `json:"bookedOn"`
	Revenue    int64  `json:"revenueMicros"`
	Refunds    int64  `json:"refundsMicros"`
	DirectCost *int64 `json:"directCostMicros"`
}

// Summary combines synchronized Google Ads spend with matched sales and costs.
type Summary struct {
	PrimaryStatus string    `json:"primaryStatus"`
	Qualified     int64     `json:"qualified"`
	Lost          int64     `json:"lost"`
	Spend         int64     `json:"spendMicros"`
	Impressions   int64     `json:"impressions"`
	Clicks        int64     `json:"clicks"`
	Conversions   float64   `json:"conversions"`
	Sales         int64     `json:"sales"`
	Revenue       int64     `json:"netRevenueMicros"`
	Profit        *int64    `json:"profitMicros"`
	ROAS          *float64  `json:"roas"`
	AsOf          time.Time `json:"asOf"`
	// PageLeads counts leads on the landing page; they are not attributed to
	// this campaign (see PageLeads).
	PageLeads *PageLeads `json:"pageLeads"`
}

// SaveSale upserts a matched outcome without moving a reference between campaigns.
func (r Repository) SaveSale(ctx context.Context, scope Scope, campaign string, sale Sale) error {
	const limit = 1_000_000_000_000_000
	switch sale.Stage {
	case "qualified", "lost":
		sale.Revenue, sale.Refunds, sale.DirectCost = 0, 0, nil
	case "won":
	default:
		return InputError("Select a lead status.")
	}
	if sale.Reference == "" || len(sale.Reference) > 150 || sale.Revenue < 0 || sale.Revenue > limit || sale.Refunds < 0 || sale.Refunds > sale.Revenue ||
		(sale.DirectCost != nil && (*sale.DirectCost < 0 || *sale.DirectCost > limit)) {
		return InputError("Check the sale reference, amounts and costs.")
	}
	date, err := time.Parse("2006-01-02", sale.BookedOn)
	if err != nil {
		return InputError("Enter a sale date.")
	}
	c, err := r.campaign(ctx, scope, campaign)
	if err != nil {
		return err
	}
	if c.ProviderID == "" {
		return InputError("Match the sale to a submitted campaign.")
	}
	result, err := r.DB.Exec(ctx, `INSERT INTO go_ads_sales (project_id,campaign_id,reference,booked_on,stage,revenue_micros,refunds_micros,direct_cost_micros)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (project_id,reference) DO UPDATE
		SET booked_on=excluded.booked_on,stage=excluded.stage,revenue_micros=excluded.revenue_micros,refunds_micros=excluded.refunds_micros,
			direct_cost_micros=excluded.direct_cost_micros WHERE go_ads_sales.campaign_id=excluded.campaign_id`,
		scope.Project, c.ID, sale.Reference, date, sale.Stage, sale.Revenue, sale.Refunds, sale.DirectCost)
	if err == nil && result.RowsAffected() != 1 {
		return InputError("This sale is already matched to a different campaign.")
	}
	return err
}

// SyncSummary refreshes the provider snapshot when its cache has expired.
func (s Service) SyncSummary(ctx context.Context, scope Scope, id string) (Summary, error) {
	c, err := s.Repo.campaign(ctx, scope, id)
	if err != nil {
		return Summary{}, err
	}
	if !campaignID.MatchString(c.ProviderID) {
		return Summary{}, InputError("Submit the campaign before requesting performance.")
	}
	connection, token, err := s.credentials(ctx, scope, c)
	if err != nil {
		return Summary{}, err
	}

	tx, err := s.Repo.DB.Begin(ctx)
	if err != nil {
		return Summary{}, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// Only report readers contend on this lock. Launch and pause can
	// update the campaign while Google is returning metrics.
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))`, "uplumo:ads-performance:"+c.ID).Scan(&locked); err != nil {
		return Summary{}, err
	}
	if !locked {
		return Summary{}, InputError("A performance sync is already running for this campaign.")
	}
	var fresh bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM go_ads_performance
		WHERE campaign_id=$1 AND synced_at > now()-interval '5 minutes')`, c.ID).Scan(&fresh); err != nil {
		return Summary{}, err
	}
	if !fresh {
		client, err := s.provider(scope.Organization, c.Provider, connection.ManagerID)
		if err != nil {
			return Summary{}, err
		}
		totals, err := client.Metrics(ctx, token, c.Customer, c.ProviderID, c.Draft.ConversionAction)
		if err != nil {
			return Summary{}, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO go_ads_performance (campaign_id,spend_micros,impressions,clicks,conversions,primary_status)
			VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (campaign_id) DO UPDATE SET spend_micros=excluded.spend_micros,
			  impressions=excluded.impressions,clicks=excluded.clicks,conversions=excluded.conversions,primary_status=excluded.primary_status,synced_at=now()`,
			c.ID, totals.Spend, totals.Impressions, totals.Clicks, totals.Conversions, totals.PrimaryStatus)
		if err != nil {
			return Summary{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Summary{}, err
	}
	return s.Repo.Summary(ctx, scope, id)
}

// Summary returns a saved Ads snapshot with the current matched revenue and costs.
func (r Repository) Summary(ctx context.Context, scope Scope, id string) (Summary, error) {
	var result Summary
	var costs, knownCosts int64
	var landing string
	err := r.DB.QueryRow(ctx, `SELECT c.draft->>'landingPage',p.spend_micros,p.impressions,p.clicks,p.conversions,p.primary_status,p.synced_at,
		count(*) FILTER (WHERE s.stage='qualified'), count(*) FILTER(WHERE s.stage='lost'),
		count(*) FILTER (WHERE s.stage='won'),count(s.direct_cost_micros) FILTER (WHERE s.stage='won'),
		coalesce(sum(s.revenue_micros-s.refunds_micros) FILTER (WHERE s.stage='won'),0)::bigint,
		coalesce(sum(s.direct_cost_micros) FILTER (WHERE s.stage='won'),0)::bigint
		FROM go_ads_campaigns c JOIN go_ads_performance p ON p.campaign_id=c.id
		LEFT JOIN go_ads_sales s ON s.project_id=c.project_id AND s.campaign_id=c.id
		WHERE c.project_id=$1 AND c.organization_id=$2 AND c.id=$3 GROUP BY p.campaign_id, c.id`, scope.Project, scope.Organization, id).
		Scan(&landing, &result.Spend, &result.Impressions, &result.Clicks, &result.Conversions, &result.PrimaryStatus, &result.AsOf, &result.Qualified, &result.Lost, &result.Sales, &knownCosts, &result.Revenue, &costs)
	if errors.Is(err, pgx.ErrNoRows) {
		return Summary{}, ErrMissing
	}
	if err != nil {
		return Summary{}, err
	}
	if result.PageLeads, err = r.pageLeads(ctx, scope.Project, landing); err != nil {
		return Summary{}, err
	}
	if result.Sales > 0 && knownCosts == result.Sales {
		profit := result.Revenue - costs - result.Spend
		result.Profit = &profit
	}
	if result.Sales > 0 && result.Spend > 0 {
		roas := float64(result.Revenue) / float64(result.Spend)
		result.ROAS = &roas
	}
	return result, nil
}
