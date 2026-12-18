package ads

import (
	"context"
	"errors"
)

// ProviderGoogle is the only ad platform Uplumo Ads connects today.
const ProviderGoogle = "google"

// Reserve takes ops operations from the daily quota of the ad platform's API
// before a request is sent.
type Reserve func(ctx context.Context, ops int) error

// Metrics are a campaign's totals and its conversions for the chosen goal.
type Metrics struct {
	PrimaryStatus string
	Spend         int64
	Impressions   int64
	Clicks        int64
	Conversions   float64
}

// Provider is an ad platform. The service calls only these methods, so a
// second platform is one more implementation.
type Provider interface {
	Name() string
	// Bind returns a copy that acts through manager (when set) and reserves
	// every request's operations with reserve.
	Bind(manager string, reserve Reserve) Provider
	Accounts(ctx context.Context, token string) ([]string, error)
	Account(ctx context.Context, token, customer string) (Account, error)
	ConversionGoals(ctx context.Context, token, customer string) ([]ConversionAction, error)
	Locations(ctx context.Context, token, text, locale string) ([]Target, error)
	Languages(ctx context.Context, token, customer string) ([]Target, error)
	CreatePaused(ctx context.Context, token, customer, name string, d Draft) (string, error)
	Campaign(ctx context.Context, token, customer, id string) (LiveCampaign, error)
	SetEnabled(ctx context.Context, token, customer, id string, enabled bool) error
	Metrics(ctx context.Context, token, customer, id, goal string) (Metrics, error)
	FindCampaign(ctx context.Context, token, customer, localID string) (string, error)
}

var _ Provider = Client{}

// Metrics reads a campaign's totals and its conversions for goal (2 operations).
func (c Client) Metrics(ctx context.Context, token, customer, id, goal string) (Metrics, error) {
	if !campaignID.MatchString(id) {
		return Metrics{}, errors.New("invalid Google Ads campaign ID")
	}
	if !validConversionAction(goal) {
		return Metrics{}, errors.New("invalid saved conversion action")
	}
	var out struct {
		Results []struct {
			Campaign LiveCampaign `json:"campaign"`
			Metrics  struct {
				Spend       int64 `json:"costMicros,string"`
				Impressions int64 `json:"impressions,string"`
				Clicks      int64 `json:"clicks,string"`
			} `json:"metrics"`
		} `json:"results"`
	}
	const query = "SELECT campaign.primary_status, metrics.cost_micros, metrics.impressions, metrics.clicks FROM campaign WHERE campaign.id = "
	if err := c.search(ctx, token, customer, query+id, &out); err != nil {
		return Metrics{}, err
	}
	if len(out.Results) > 1 {
		return Metrics{}, errors.New("multiple campaign totals returned by Google Ads")
	}
	var totals Metrics
	if len(out.Results) == 1 {
		totals.PrimaryStatus = out.Results[0].Campaign.PrimaryStatus
		m := out.Results[0].Metrics
		totals.Spend, totals.Impressions, totals.Clicks = m.Spend, m.Impressions, m.Clicks
	}
	goalQuery := "SELECT metrics.all_conversions, segments.conversion_action FROM campaign WHERE campaign.id = " + id +
		" AND segments.conversion_action = '" + goal + "'"
	var conversions struct {
		Results []struct {
			Metrics struct {
				Conversions float64 `json:"allConversions"`
			} `json:"metrics"`
		} `json:"results"`
	}
	if err := c.search(ctx, token, customer, goalQuery, &conversions); err != nil {
		return Metrics{}, err
	}
	for _, entry := range conversions.Results {
		totals.Conversions += entry.Metrics.Conversions
	}
	return totals, nil
}
