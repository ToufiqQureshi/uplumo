package ads

import (
	"context"
	"errors"
	"regexp"
)

var localCampaignID = regexp.MustCompile(`^[A-Z2-7]+$`)

// FindCampaign finds the Google campaign Uplumo created for localID by its name (1 operation).
func (c Client) FindCampaign(ctx context.Context, token, customer, localID string) (string, error) {
	if !localCampaignID.MatchString(localID) {
		return "", errors.New("invalid Uplumo campaign ID")
	}
	var out struct {
		Results []struct {
			Campaign struct {
				ID string `json:"id"`
			} `json:"campaign"`
		} `json:"results"`
	}
	query := "SELECT campaign.id FROM campaign WHERE campaign.name LIKE 'Uplumo-" + localID + " | %' LIMIT 2"
	if err := c.search(ctx, token, customer, query, &out); err != nil {
		return "", err
	}
	if len(out.Results) != 1 || !campaignID.MatchString(out.Results[0].Campaign.ID) {
		return "", InputError("Could not confirm a unique campaign in Google Ads. Open Google Ads to review the account.")
	}
	return out.Results[0].Campaign.ID, nil
}

// Reconcile only reads Google. An ambiguous create is never attempted again.
func (s Service) Reconcile(ctx context.Context, scope Scope, id string) error {
	c, err := s.Repo.campaign(ctx, scope, id)
	if err != nil {
		return err
	}
	connection, token, err := s.credentials(ctx, scope, c)
	if err != nil {
		return err
	}
	var recoverable bool
	err = s.Repo.DB.QueryRow(ctx, `SELECT state='uncertain' OR (state IN ('submitting','updating') AND updated_at < now()-interval '1 minute')
	    FROM go_ads_campaigns WHERE id=$1 AND project_id=$2 AND organization_id=$3`, id, scope.Project, scope.Organization).Scan(&recoverable)
	if err != nil {
		return err
	}
	if !recoverable {
		return ErrBusy
	}
	client, err := s.provider(scope.Organization, c.Provider, connection.ManagerID)
	if err != nil {
		return err
	}
	if c.ProviderID == "" {
		c.ProviderID, err = client.FindCampaign(ctx, token, c.Customer, c.ID)
		if err != nil {
			return err
		}
	}
	live, err := client.Campaign(ctx, token, c.Customer, c.ProviderID)
	if err != nil {
		return err
	}
	next := ""
	switch live.Status {
	case "PAUSED":
		next = "paused"
	case "ENABLED":
		next = "enabled"
	default:
		return InputError("Open Google Ads to review the current campaign status.")
	}
	return s.Repo.Finish(ctx, scope, id, c.State, next, c.ProviderID, "reconciled_"+next)
}
