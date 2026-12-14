package ads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

// ErrForbidden indicates that the current operator cannot manage the selected account.
var ErrForbidden = errors.New("connect or manage this campaign with your authorized Google Ads account")

// InputError describes an Ads input the user can correct.
type InputError string

func (e InputError) Error() string { return string(e) }

// Service coordinates authorized ad platform requests and project records.
type Service struct {
	Repo Repository
	// Providers are the connected ad platforms by name.
	Providers         map[string]Provider
	Tokens            *google.TokenService
	ProductionAllowed bool
	Quota             Quota
	FX                FX
	Billing           Billing
	// Search and Audience are free reads of the project's Search Console and
	// Google Analytics for keyword and audience suggestions; either may be nil.
	Search   SearchConsole
	Audience Audience
}

// provider returns the named platform bound to this workspace's daily quota
// and, when manager is set, to that manager account.
func (s Service) provider(org, name, manager string) (Provider, error) {
	p, ok := s.Providers[name]
	if !ok {
		return nil, InputError("Choose a supported ad platform.")
	}
	return p.Bind(manager, func(ctx context.Context, ops int) error { return s.Quota.Reserve(ctx, org, name, ops) }), nil
}

// Token gets a fresh access token for a grant owned by the current operator.
func (s Service) Token(ctx context.Context, scope Scope, grant string) (string, error) {
	if grant == "" {
		return "", ErrForbidden
	}
	return s.Tokens.AccessToken(ctx, scope.User, "ads", grant, "")
}

// Connect verifies that the selected ad account can be connected to the project.
func (s Service) Connect(ctx context.Context, scope Scope, name, grant, id, manager string) (Account, error) {
	access, err := s.requireAddon(ctx, scope.Organization)
	if err != nil {
		return Account{}, err
	}
	token, err := s.Token(ctx, scope, grant)
	if err != nil {
		return Account{}, err
	}
	client, err := s.provider(scope.Organization, name, "")
	if err != nil {
		return Account{}, err
	}
	if manager != "" {
		root, err := client.Account(ctx, token, manager)
		if err != nil {
			return Account{}, err
		}
		if !root.Manager {
			return Account{}, InputError("Choose a Google Ads manager account.")
		}
		if client, err = s.provider(scope.Organization, name, manager); err != nil {
			return Account{}, err
		}
	}
	account, err := client.Account(ctx, token, id)
	if err != nil {
		return Account{}, err
	}
	if account.Manager || account.Status != "ENABLED" {
		return Account{}, InputError("Choose an enabled advertiser account.")
	}
	if !account.Test && !s.ProductionAllowed {
		return Account{}, InputError("This deployment accepts Google Ads test accounts.")
	}
	if _, err := time.LoadLocation(account.TimeZone); err != nil {
		return Account{}, InputError("The Google Ads account time zone is unavailable.")
	}
	maxAccounts := 0
	if !access.Unlimited {
		maxAccounts = access.Pack.AdAccounts
	}
	return account, s.Repo.Connect(ctx, scope, name, account, grant, manager, maxAccounts)
}

func (s Service) draft(ctx context.Context, scope Scope, name, id string, d Draft) (Campaign, error) {
	connection, err := s.Repo.Connection(ctx, scope, name)
	if err != nil {
		return Campaign{}, err
	}
	if connection.Owner != scope.User {
		return Campaign{}, ErrForbidden
	}
	domain, err := s.Repo.Domain(ctx, scope)
	if err != nil {
		return Campaign{}, err
	}
	zone, err := time.LoadLocation(connection.TimeZone)
	if err != nil {
		return Campaign{}, err
	}
	if err := d.validate(domain, time.Now(), zone); err != nil {
		return Campaign{}, InputError(err.Error())
	}
	if id != "" {
		return s.Repo.EditDraft(ctx, scope, id, connection.ID, d)
	}
	return s.Repo.SaveDraft(ctx, scope, name, connection.ID, d)
}

func (s Service) credentials(ctx context.Context, scope Scope, campaign Campaign) (Connection, string, error) {
	connection, err := s.Repo.Connection(ctx, scope, campaign.Provider)
	if err != nil {
		return Connection{}, "", err
	}
	if connection.Owner != scope.User || connection.ID != campaign.Customer || (!connection.Test && !s.ProductionAllowed) {
		return Connection{}, "", ErrForbidden
	}
	token, err := s.Token(ctx, scope, connection.Grant)
	return connection, token, err
}

// Submit claims and sends a campaign to the ad platform in the paused state.
func (s Service) Submit(ctx context.Context, scope Scope, id string) error {
	c, err := s.Repo.campaign(ctx, scope, id)
	if err != nil {
		return err
	}
	if _, err := s.requireAddon(ctx, scope.Organization); err != nil {
		return err
	}
	account, token, err := s.credentials(ctx, scope, c)
	if err != nil {
		return err
	}
	domain, err := s.Repo.Domain(ctx, scope)
	if err != nil {
		return err
	}
	zone, err := time.LoadLocation(account.TimeZone)
	if err != nil {
		return err
	}
	if err := c.Draft.validate(domain, time.Now(), zone); err != nil {
		return InputError(err.Error())
	}
	if _, err = s.Repo.Claim(ctx, scope, c.ID, "submitting", c.State); err != nil {
		return err
	}

	client, err := s.provider(scope.Organization, c.Provider, account.ManagerID)
	if err != nil {
		return errors.Join(err, s.Repo.Finish(ctx, scope, c.ID, "submitting", "rejected", "", "provider_unavailable"))
	}
	if err := s.checkGoal(ctx, client, token, account.ID, c.Draft.ConversionAction); err != nil {
		return errors.Join(err, s.Repo.Finish(ctx, scope, c.ID, "submitting", "rejected", "", "goal_unavailable"))
	}
	provider, callErr := client.CreatePaused(ctx, token, account.ID, providerName(c), c.Draft)
	next := "paused"
	if callErr != nil {
		next = "uncertain"
		if definitiveRejection(callErr) {
			next = "rejected"
		}
	}
	return errors.Join(callErr, s.Repo.Finish(ctx, scope, c.ID, "submitting", next, provider, "submit_"+next))
}

func providerName(c Campaign) string {
	return fmt.Sprintf("Uplumo-%s | %s", c.ID, strings.TrimSpace(c.Draft.Name))
}

func definitiveRejection(err error) bool {
	// A quota refusal means nothing was sent to the platform.
	var quota QuotaError
	if errors.As(err, &quota) {
		return true
	}
	var provider *ProviderError
	return errors.As(err, &provider) && (provider.Status == http.StatusBadRequest || provider.Status == http.StatusUnauthorized || provider.Status == http.StatusForbidden)
}

// Approval is the advertiser and spend snapshot approved by the operator.
type Approval struct {
	Customer     string `json:"customer"`
	Currency     string `json:"currency"`
	BudgetMicros int64  `json:"budgetMicros"`
}

// SetEnabled launches or pauses a campaign after the applicable approval
// checks. Pausing needs no add-on: it must always be possible.
func (s Service) SetEnabled(ctx context.Context, scope Scope, id string, enabled bool, approval Approval) error {
	c, err := s.Repo.campaign(ctx, scope, id)
	if err != nil {
		return err
	}
	if c.ProviderID == "" {
		return ErrBusy
	}
	var access Access
	if enabled {
		if access, err = s.requireAddon(ctx, scope.Organization); err != nil {
			return err
		}
	}
	connection, token, err := s.credentials(ctx, scope, c)
	if err != nil {
		return err
	}
	if enabled && (approval.Customer != connection.ID || approval.Currency != connection.Currency || approval.BudgetMicros != c.Draft.BudgetMicros) {
		return InputError("Approve the campaign budget before launching.")
	}
	if enabled && c.State == "enabled" || !enabled && c.State == "paused" {
		return nil
	}
	previous := c.State
	c, err = s.Repo.Claim(ctx, scope, c.ID, "updating", previous)
	if err != nil {
		return err
	}
	restore := "paused"
	if previous == "enabled" {
		restore = "enabled"
	}
	client, err := s.provider(scope.Organization, c.Provider, connection.ManagerID)
	if err != nil {
		return errors.Join(err, s.Repo.Finish(ctx, scope, id, "updating", restore, "", "provider_unavailable"))
	}
	var live LiveCampaign
	release := func() {}
	if enabled {
		if release, err = s.reserveSpend(ctx, scope, c, connection, access); err != nil {
			return errors.Join(err, s.Repo.Finish(ctx, scope, id, "updating", restore, "", "launch_limit"))
		}
		err = s.checkGoal(ctx, client, token, c.Customer, c.Draft.ConversionAction)
		if err == nil {
			live, err = client.Campaign(ctx, token, c.Customer, c.ProviderID)
		}
		if err == nil && (live.Status != "PAUSED" || live.BudgetMicros != c.Draft.BudgetMicros || live.Start != c.Draft.Start || live.End != c.Draft.End) {
			err = InputError("The campaign or budget changed in Google Ads. Review it in Google Ads before enabling it.")
		}
		if err != nil {
			release()
			return errors.Join(err, s.Repo.Finish(ctx, scope, id, "updating", restore, "", "launch_precheck_failed"))
		}
	}
	err = client.SetEnabled(ctx, token, c.Customer, c.ProviderID, enabled)
	next := "paused"
	if enabled {
		next = "enabled"
	}
	if err != nil {
		next = "uncertain"
		if definitiveRejection(err) {
			next = restore
			release()
		}
	}
	action := "pause_"
	if enabled {
		action = "launch_"
	}
	return errors.Join(err, s.Repo.Finish(ctx, scope, id, "updating", next, "", action+next))
}
