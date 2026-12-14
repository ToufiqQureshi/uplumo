package ads

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const dateTime = "2006-01-02 15:04:05"

var criterionID = regexp.MustCompile(`^[1-9][0-9]{0,12}$`)
var conversionRef = regexp.MustCompile(`^customers/[0-9]{10}/conversionActions/[1-9][0-9]{0,18}$`)

func validConversionAction(ref string) bool { return conversionRef.MatchString(ref) }

var campaignID = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

// Draft contains the campaign settings shown on the approval screen.
type Draft struct {
	ConversionAction     string   `json:"conversionAction"`
	PoliticalDeclaration bool     `json:"politicalDeclaration"`
	Name                 string   `json:"name"`
	LandingPage          string   `json:"landingPage"`
	LocationID           string   `json:"locationId"`
	LanguageID           string   `json:"languageId"`
	Keywords             []string `json:"keywords"`
	Headlines            []string `json:"headlines"`
	Descriptions         []string `json:"descriptions"`
	BudgetMicros         int64    `json:"budgetMicros"`
	MaxCPCMicros         int64    `json:"maxCpcMicros"`
	Start                string   `json:"start"`
	End                  string   `json:"end"`
	// Demographics narrows who sees the ads; empty means everyone.
	Demographics Demographics `json:"demographics"`
}

func (d Draft) validate(domain string, now time.Time, zone *time.Location) error {
	if !validConversionAction(d.ConversionAction) {
		return errors.New("select an enabled Google Ads conversion action")
	}
	if !d.PoliticalDeclaration {
		return errors.New("confirm that this campaign does not contain EU political advertising")
	}
	page, err := url.Parse(d.LandingPage)
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "www.")
	if err != nil || page.Scheme != "https" || page.User != nil || page.Port() != "" || domain == "" ||
		strings.TrimPrefix(strings.ToLower(page.Hostname()), "www.") != domain || len(d.LandingPage) > 2048 {
		return errors.New("use an HTTPS landing page on this project's website")
	}
	start, startErr := time.ParseInLocation(dateTime, d.Start, zone)
	end, endErr := time.ParseInLocation(dateTime, d.End, zone)
	if startErr != nil || endErr != nil || start.Before(now) || end.Before(start.AddDate(0, 0, 3)) || end.After(start.AddDate(0, 0, 90)) ||
		start.In(zone).Format(dateTime) != d.Start || end.In(zone).Format(dateTime) != d.End {
		return errors.New("provide a future schedule between 3 and 90 days in the Ads account time zone")
	}
	if d.BudgetMicros <= 0 || d.MaxCPCMicros <= 0 || d.MaxCPCMicros > d.BudgetMicros {
		return errors.New("enter positive budget and maximum CPC amounts")
	}
	if !validText([]string{d.Name}, 1, 1, 100) || !validText(d.Keywords, 1, 100, 80) ||
		!validText(d.Headlines, 3, 15, 30) || !validText(d.Descriptions, 2, 4, 90) {
		return errors.New("check campaign name, keywords, headlines and descriptions")
	}
	if !criterionID.MatchString(d.LocationID) || !criterionID.MatchString(d.LanguageID) {
		return errors.New("select a location and language")
	}
	if err := d.Demographics.validate(); err != nil {
		return err
	}
	return nil
}

func validText(values []string, minimum, maximum, length int) bool {
	if len(values) < minimum || len(values) > maximum {
		return false
	}
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		key := strings.ToLower(strings.TrimSpace(value))
		if key == "" || utf8.RuneCountInString(value) > length {
			return false
		}
		if _, duplicate := seen[key]; duplicate {
			return false
		}
		seen[key] = struct{}{}
	}
	return true
}

func create(kind string, payload operation) operation {
	return operation{kind + "Operation": operation{"create": payload}}
}

func campaignOperations(customer, name string, d Draft) []operation {
	root := "customers/" + customer
	budget := root + "/campaignBudgets/-1"
	campaign := root + "/campaigns/-2"
	group := root + "/adGroups/-3"
	operations := []operation{
		create("campaignBudget", operation{"resourceName": budget, "name": name, "period": "CUSTOM_PERIOD", "totalAmountMicros": strconv.FormatInt(d.BudgetMicros, 10), "deliveryMethod": "STANDARD", "explicitlyShared": false}),
		create("campaign", operation{"resourceName": campaign, "name": name, "campaignBudget": budget, "startDateTime": d.Start,
			"endDateTime": d.End, "status": "PAUSED", "advertisingChannelType": "SEARCH", "containsEuPoliticalAdvertising": "DOES_NOT_CONTAIN_EU_POLITICAL_ADVERTISING",
			"manualCpc": operation{}, "networkSettings": operation{"targetGoogleSearch": true, "targetSearchNetwork": false, "targetContentNetwork": false},
			"geoTargetTypeSetting": operation{"positiveGeoTargetType": "PRESENCE"}}),
		create("campaignCriterion", operation{"campaign": campaign, "location": operation{"geoTargetConstant": "geoTargetConstants/" + d.LocationID}}),
		create("campaignCriterion", operation{"campaign": campaign, "language": operation{"languageConstant": "languageConstants/" + d.LanguageID}}),
		create("adGroup", operation{"resourceName": group, "campaign": campaign, "name": "Search", "status": "ENABLED",
			"type": "SEARCH_STANDARD", "cpcBidMicros": strconv.FormatInt(d.MaxCPCMicros, 10)}),
	}
	operations = append(operations, d.Demographics.exclusions(group)...)
	for _, word := range d.Keywords {
		operations = append(operations, create("adGroupCriterion", operation{"adGroup": group, "status": "ENABLED",
			"keyword": operation{"text": strings.TrimSpace(word), "matchType": "EXACT"}}))
	}
	assets := func(texts []string) []operation {
		out := make([]operation, 0, len(texts))
		for _, text := range texts {
			out = append(out, operation{"text": strings.TrimSpace(text)})
		}
		return out
	}
	return append(operations, create("adGroupAd", operation{"adGroup": group, "status": "ENABLED", "ad": operation{
		"finalUrls": []string{d.LandingPage}, "responsiveSearchAd": operation{"headlines": assets(d.Headlines), "descriptions": assets(d.Descriptions)},
	}}))
}

// CreatePaused submits a complete Search campaign atomically without enabling delivery.
func (c Client) CreatePaused(ctx context.Context, token, customer, name string, d Draft) (string, error) {
	var response struct {
		Results []struct {
			Campaign struct {
				ResourceName string `json:"resourceName"`
			} `json:"campaignResult"`
		} `json:"mutateOperationResponses"`
	}
	if err := c.mutate(ctx, token, customer, campaignOperations(customer, name, d), &response); err != nil {
		return "", err
	}
	if len(response.Results) < 2 {
		return "", errors.New("campaign missing from Google Ads response")
	}
	id, ok := strings.CutPrefix(response.Results[1].Campaign.ResourceName, "customers/"+customer+"/campaigns/")
	if !ok || !campaignID.MatchString(id) {
		return "", errors.New("invalid campaign reference from Google Ads")
	}
	return id, nil
}

// LiveCampaign is the current campaign state and effective budget in Google Ads.
type LiveCampaign struct {
	Status        string `json:"status"`
	ServingStatus string `json:"servingStatus"`
	PrimaryStatus string `json:"primaryStatus"`
	Start         string `json:"startDateTime"`
	End           string `json:"endDateTime"`
	BudgetMicros  int64  `json:"-"`
}

// Campaign reads the provider state for the supplied campaign ID.
func (c Client) Campaign(ctx context.Context, token, customer, id string) (LiveCampaign, error) {
	if !campaignID.MatchString(id) {
		return LiveCampaign{}, errors.New("invalid Google Ads campaign ID")
	}
	var out struct {
		Results []struct {
			Campaign LiveCampaign `json:"campaign"`
			Budget   struct {
				Total int64 `json:"totalAmountMicros,string"`
			} `json:"campaignBudget"`
		} `json:"results"`
	}
	const query = "SELECT campaign.status, campaign.serving_status, campaign.primary_status, campaign.start_date_time, campaign.end_date_time, campaign_budget.total_amount_micros FROM campaign WHERE campaign.id = "
	if err := c.search(ctx, token, customer, query+id, &out); err != nil {
		return LiveCampaign{}, err
	}
	if len(out.Results) != 1 {
		return LiveCampaign{}, errors.New("campaign was not found in Google Ads")
	}
	record := out.Results[0].Campaign
	record.BudgetMicros = out.Results[0].Budget.Total
	return record, nil
}

// SetEnabled changes delivery status and verifies that Google returned the affected campaign.
func (c Client) SetEnabled(ctx context.Context, token, customer, id string, enabled bool) error {
	if !campaignID.MatchString(id) {
		return errors.New("invalid Google Ads campaign ID")
	}
	status := "PAUSED"
	if enabled {
		status = "ENABLED"
	}
	update := operation{"campaignOperation": operation{"updateMask": "status", "update": operation{
		"resourceName": fmt.Sprintf("customers/%s/campaigns/%s", customer, id), "status": status,
	}}}
	var result struct {
		Results []struct {
			Campaign struct {
				ResourceName string `json:"resourceName"`
			} `json:"campaignResult"`
		} `json:"mutateOperationResponses"`
	}
	if err := c.mutate(ctx, token, customer, []operation{update}, &result); err != nil {
		return err
	}
	if len(result.Results) != 1 || result.Results[0].Campaign.ResourceName != "customers/"+customer+"/campaigns/"+id {
		return errors.New("campaign status update missing from Google Ads response")
	}
	return nil
}
