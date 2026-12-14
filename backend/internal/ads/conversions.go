package ads

import (
	"context"
	"slices"
)

// ConversionAction identifies an enabled Google Ads conversion action for campaign reporting.
type ConversionAction struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Category     string `json:"category"`
	ResourceName string `json:"resourceName"`
}

// ConversionGoals lists enabled conversion actions visible to the advertiser.
func (c Client) ConversionGoals(ctx context.Context, token, customer string) ([]ConversionAction, error) {
	var out struct {
		Results []struct {
			Action ConversionAction `json:"conversionAction"`
		} `json:"results"`
	}
	const query = "SELECT conversion_action.id, conversion_action.resource_name, conversion_action.name, conversion_action.type, conversion_action.category FROM conversion_action WHERE conversion_action.status = 'ENABLED' ORDER BY conversion_action.name LIMIT 1000"
	if err := c.search(ctx, token, customer, query, &out); err != nil {
		return nil, err
	}
	actions := make([]ConversionAction, 0, len(out.Results))
	for _, row := range out.Results {
		if validConversionAction(row.Action.ResourceName) {
			actions = append(actions, row.Action)
		}
	}
	return actions, nil
}

func (s Service) checkGoal(ctx context.Context, client Provider, token, customer, goal string) error {
	actions, err := client.ConversionGoals(ctx, token, customer)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(actions, func(action ConversionAction) bool { return action.ResourceName == goal }) {
		return InputError("The selected Google conversion action is unavailable. Check tracking in Google Ads.")
	}
	return nil
}
