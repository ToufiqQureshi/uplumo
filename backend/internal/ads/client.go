// Package ads implements project-scoped campaign management and reporting for Google Ads.
package ads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"
)

const endpoint = "https://googleads.googleapis.com/v26"

var customerID = regexp.MustCompile(`^[0-9]{10}$`)

// Client sends bounded requests to Google Ads. It never retries mutations.
// It is the Google implementation of Provider.
type Client struct {
	HTTP          *http.Client
	BaseURL       string
	LoginCustomer string
	// reserve takes the request's operations from the daily Google quota
	// before it is sent. A Client without it refuses to send anything.
	reserve Reserve
}

// Name is the provider key stored with connections and campaigns.
func (Client) Name() string { return ProviderGoogle }

// Bind returns a copy that acts through manager (when set) and reserves its
// operations with reserve.
func (c Client) Bind(manager string, reserve Reserve) Provider {
	c.LoginCustomer, c.reserve = manager, reserve
	return c
}

// Account holds the advertiser settings used to validate and present campaign budgets.
type Account struct {
	ID       string `json:"id"`
	Name     string `json:"descriptiveName"`
	Currency string `json:"currencyCode"`
	TimeZone string `json:"timeZone"`
	Manager  bool   `json:"manager"`
	Test     bool   `json:"testAccount"`
	Status   string `json:"status"`
}

// ProviderError records the Google Ads failure status and support request ID.
type ProviderError struct {
	Status    int
	RequestID string
	// NotApproved is set when Google says Uplumo's Cloud project may only
	// use test accounts (AuthorizationError.CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION).
	NotApproved bool
}

func (e *ProviderError) Error() string {
	return fmt.Sprintf("Google Ads HTTP %d (request %q)", e.Status, e.RequestID)
}

// call sends one request that Google counts as ops operations. The operations
// are reserved first and never given back: Google counts failed calls too.
func (c Client) call(ctx context.Context, token, method, path string, ops int, input, output any) (err error) {
	if c.reserve == nil {
		return errors.New("ads quota is not configured")
	}
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return fmt.Errorf("encode ads request: %w", err)
		}
		body = bytes.NewReader(data)
	}
	base := c.BaseURL
	if base == "" {
		base = endpoint
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if err := c.reserve(ctx, ops); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return fmt.Errorf("create ads request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	if c.LoginCustomer != "" {
		if !customerID.MatchString(c.LoginCustomer) {
			return errors.New("invalid Google Ads manager ID")
		}
		request.Header.Set("login-customer-id", c.LoginCustomer)
	}
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := noRedirect.Do(request)
	if err != nil {
		return fmt.Errorf("send ads request: %w", err)
	}
	defer func() { err = errors.Join(err, response.Body.Close()) }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		return &ProviderError{
			Status: response.StatusCode, RequestID: response.Header.Get("request-id"),
			NotApproved: bytes.Contains(body, []byte("CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION")),
		}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(output); err != nil {
		return fmt.Errorf("decode ads response: %w", err)
	}
	return nil
}

// Accounts lists account IDs accessible directly by the OAuth caller.
func (c Client) Accounts(ctx context.Context, token string) ([]string, error) {
	var out struct {
		ResourceNames []string `json:"resourceNames"`
	}
	if err := c.call(ctx, token, http.MethodGet, "/customers:listAccessibleCustomers", 1, nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.ResourceNames))
	for _, resource := range out.ResourceNames {
		const prefix = "customers/"
		if len(resource) != len(prefix)+10 || resource[:len(prefix)] != prefix || !customerID.MatchString(resource[len(prefix):]) {
			return nil, errors.New("invalid Google Ads customer reference")
		}
		ids = append(ids, resource[len(prefix):])
	}
	return ids, nil
}

// search runs a GAQL query against the selected advertiser account (1 operation).
func (c Client) search(ctx context.Context, token, customer, query string, output any) error {
	if !customerID.MatchString(customer) {
		return errors.New("invalid Google Ads customer ID")
	}
	return c.call(ctx, token, http.MethodPost, "/customers/"+customer+"/googleAds:search", 1, map[string]string{"query": query}, output)
}

// Account loads and validates the selected advertiser's account details.
func (c Client) Account(ctx context.Context, token, customer string) (Account, error) {
	var out struct {
		Results []struct {
			Customer Account `json:"customer"`
		} `json:"results"`
	}
	const query = "SELECT customer.id, customer.descriptive_name, customer.currency_code, customer.time_zone, customer.manager, customer.test_account, customer.status FROM customer LIMIT 1"
	if err := c.search(ctx, token, customer, query, &out); err != nil {
		return Account{}, err
	}
	if len(out.Results) != 1 || out.Results[0].Customer.ID != customer {
		return Account{}, errors.New("selected account missing from Google Ads response")
	}
	return out.Results[0].Customer, nil
}

type operation map[string]any

func (c Client) mutate(ctx context.Context, token, customer string, operations []operation, output any) error {
	if !customerID.MatchString(customer) {
		return errors.New("invalid Google Ads customer ID")
	}
	return c.call(ctx, token, http.MethodPost, "/customers/"+customer+"/googleAds:mutate", len(operations), map[string]any{"mutateOperations": operations, "partialFailure": false}, output)
}
