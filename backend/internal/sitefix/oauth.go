package sitefix

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// stateLifetime is how long a customer has to finish the platform's
// install screen.
const stateLifetime = 15 * time.Minute

// OAuthProvider is a platform the customer connects by installing Uplumo's
// app instead of pasting a token.
type OAuthProvider interface {
	Provider
	// AuthorizeURL is the platform's install screen. shop is the store
	// address for platforms that need one.
	AuthorizeURL(state, redirectURI, shop string) (string, error)
	// Exchange turns the platform's callback into the secret to store and
	// the website it belongs to.
	Exchange(ctx context.Context, callback url.Values, redirectURI string) (string, Site, error)
}

type oauthState struct {
	Org      string `json:"o"`
	Project  string `json:"p"`
	User     string `json:"u"`
	Platform string `json:"f"`
	Expires  int64  `json:"e"`
	Nonce    string `json:"n"`
}

// States signs the state an install round trip carries, so the callback
// knows which project and person started it and nobody can forge one.
type States struct{ Key []byte }

func (s States) sign(st oauthState) (string, error) {
	raw, err := json.Marshal(st)
	if err != nil {
		return "", fmt.Errorf("encode oauth state: %w", err)
	}
	mac := hmac.New(sha256.New, s.Key)
	mac.Write(raw)
	return base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}

var errBadState = errors.New("the install link expired or was not started here")

func (s States) verify(token string, now time.Time) (oauthState, error) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok || len(s.Key) == 0 {
		return oauthState{}, errBadState
	}
	raw, err1 := base64.RawURLEncoding.DecodeString(body)
	got, err2 := base64.RawURLEncoding.DecodeString(sig)
	if err1 != nil || err2 != nil {
		return oauthState{}, errBadState
	}
	mac := hmac.New(sha256.New, s.Key)
	mac.Write(raw)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return oauthState{}, errBadState
	}
	var st oauthState
	if err := json.Unmarshal(raw, &st); err != nil || now.Unix() > st.Expires {
		return oauthState{}, errBadState
	}
	return st, nil
}

func (s *Service) oauth(platform string) (OAuthProvider, error) {
	p, err := s.provider(platform)
	if err != nil {
		return nil, err
	}
	o, ok := p.(OAuthProvider)
	if !ok {
		return nil, ValidationError("This platform connects with a token, not an install link.")
	}
	return o, nil
}

// CallbackURL is where a platform sends the customer back after install.
func (s *Service) CallbackURL(platform string) string {
	return strings.TrimRight(s.PublicURL, "/") + "/api/v1/site-fix/oauth/" + platform + "/callback"
}

// StartOAuth returns the platform's install screen for this project.
func (s *Service) StartOAuth(ctx context.Context, org, projectID, userID, platform, shop string, staff bool) (string, error) {
	if err := s.Repo.projectExists(ctx, org, projectID); err != nil {
		return "", err
	}
	if err := s.requirePlan(ctx, org); err != nil {
		return "", err
	}
	o, err := s.oauth(platform)
	if err != nil {
		return "", err
	}
	if !s.canConnect(platform, staff) {
		return "", ErrComingSoon
	}
	state, err := s.States.sign(oauthState{Org: org, Project: projectID, User: userID, Platform: platform,
		Expires: s.now().Add(stateLifetime).Unix(), Nonce: rand.Text()})
	if err != nil {
		return "", err
	}
	return o.AuthorizeURL(state, s.CallbackURL(platform), shop)
}

// FinishOAuth checks the callback's state belongs to this signed-in person,
// that they still have the project, then exchanges the platform's code and
// stores the connection. It returns the project to send them back to.
func (s *Service) FinishOAuth(ctx context.Context, userID, platform string, callback url.Values, access func(ctx context.Context, userID, projectID string) (string, error)) (string, error) {
	st, err := s.States.verify(callback.Get("state"), s.now())
	if err != nil || st.User != userID || st.Platform != platform {
		return "", ValidationError(errBadState.Error())
	}
	org, err := access(ctx, userID, st.Project)
	if err != nil || org != st.Org {
		return "", ErrNotFound
	}
	if err := s.requirePlan(ctx, org); err != nil {
		return st.Project, err
	}
	o, err := s.oauth(platform)
	if err != nil {
		return st.Project, err
	}
	secret, site, err := o.Exchange(ctx, callback, s.CallbackURL(platform))
	if err != nil {
		return st.Project, err
	}
	return st.Project, s.store(ctx, org, st.Project, userID, platform, secret, site)
}

func (s *Service) store(ctx context.Context, org, projectID, userID, platform, secret string, site Site) error {
	cipher, err := s.Cipher.Encrypt(secret)
	if err != nil {
		return fmt.Errorf("encrypt site token: %w", err)
	}
	return s.Repo.saveConnection(ctx, Connection{ProjectID: projectID, OrganizationID: org, Platform: platform, SiteID: site.ID,
		SiteName: site.Name, SiteURL: site.URL, SecretCiphertext: cipher, ConnectedBy: userID, CreatedAt: s.now()})
}
