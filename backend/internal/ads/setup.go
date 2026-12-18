package ads

import (
	"context"
	"errors"
)

// maxListedAccounts bounds how many accounts one click reads details for.
const maxListedAccounts = 10

// Accounts lists the ad accounts the operator's grant can open, with the name,
// currency and time zone of each (1 operation, plus 1 for each account shown,
// at most maxListedAccounts). An account whose details Google refuses is
// listed by its ID alone.
func (s Service) Accounts(ctx context.Context, scope Scope, name, grant string) ([]Account, error) {
	if _, err := s.requireAddon(ctx, scope.Organization); err != nil {
		return nil, err
	}
	token, err := s.Token(ctx, scope, grant)
	if err != nil {
		return nil, err
	}
	client, err := s.provider(scope.Organization, name, "")
	if err != nil {
		return nil, err
	}
	ids, err := client.Accounts(ctx, token)
	if err != nil {
		return nil, err
	}
	ids = ids[:min(len(ids), maxListedAccounts)]
	accounts := make([]Account, 0, len(ids))
	for _, id := range ids {
		account, err := client.Account(ctx, token, id)
		var refused *ProviderError
		if errors.As(err, &refused) {
			accounts = append(accounts, Account{ID: id})
			continue
		}
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

// owned loads the connection and a token for the operator who made it.
func (s Service) owned(ctx context.Context, scope Scope, name string) (Connection, string, Provider, error) {
	if _, err := s.requireAddon(ctx, scope.Organization); err != nil {
		return Connection{}, "", nil, err
	}
	connection, err := s.Repo.Connection(ctx, scope, name)
	if err != nil {
		return Connection{}, "", nil, err
	}
	if connection.Owner != scope.User {
		return Connection{}, "", nil, ErrForbidden
	}
	token, err := s.Token(ctx, scope, connection.Grant)
	if err != nil {
		return Connection{}, "", nil, err
	}
	client, err := s.provider(scope.Organization, name, connection.ManagerID)
	return connection, token, client, err
}

// Goals lists the conversion goals of the connected ad account (1 operation).
func (s Service) Goals(ctx context.Context, scope Scope, name string) ([]ConversionAction, error) {
	connection, token, client, err := s.owned(ctx, scope, name)
	if err != nil {
		return nil, err
	}
	return client.ConversionGoals(ctx, token, connection.ID)
}

// Targets suggests locations for text and lists the languages (2 operations).
func (s Service) Targets(ctx context.Context, scope Scope, name, text, locale string) (locations, languages []Target, err error) {
	connection, token, client, err := s.owned(ctx, scope, name)
	if err != nil {
		return nil, nil, err
	}
	if locations, err = client.Locations(ctx, token, text, locale); err != nil {
		return nil, nil, err
	}
	languages, err = client.Languages(ctx, token, connection.ID)
	return locations, languages, err
}
