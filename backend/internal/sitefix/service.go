package sitefix

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/toufiqqureshi/uplumo/backend/internal/audit"
)

// Hard limits on what a fix may write. Google shows about 60 and 160
// characters (the audit's ranges); these only stop text no platform or
// search engine would use.
const (
	maxTitleRunes       = 200
	maxDescriptionRunes = 500
	maxTokenRunes       = 2000
)

// PaidPlans says whether a workspace's plan includes fixing pages.
type PaidPlans interface {
	HasPaidPlan(ctx context.Context, organizationID string) (bool, error)
}

// Cipher encrypts tokens at rest. google.TokenCipher satisfies it.
type Cipher interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(ciphertext string) (string, error)
}

// Service holds the rules for connecting a website and fixing its pages.
type Service struct {
	Repo   Repository
	Cipher Cipher
	// Providers holds the platforms set up on this server; a platform
	// missing here answers "not set up".
	Providers map[string]Provider
	// Live holds the app platforms customers may connect; the rest show as
	// coming soon (see canConnect).
	Live map[string]bool
	// Plans is nil when billing is not configured: fixing is then open.
	Plans PaidPlans
	// States signs install round trips; PublicURL builds their callback.
	States    States
	PublicURL string
	Now       func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) allowed(ctx context.Context, org string) (bool, error) {
	if s.Plans == nil {
		return true, nil
	}
	ok, err := s.Plans.HasPaidPlan(ctx, org)
	if err != nil {
		return false, fmt.Errorf("check plan for site fixes: %w", err)
	}
	return ok, nil
}

func (s *Service) requirePlan(ctx context.Context, org string) error {
	ok, err := s.allowed(ctx, org)
	if err != nil {
		return err
	}
	if !ok {
		return ErrPlanRequired
	}
	return nil
}

func (s *Service) provider(platform string) (Provider, error) {
	p, ok := s.Providers[platform]
	if !ok || p == nil {
		return nil, ErrPlatformMissing
	}
	return p, nil
}

// ConnectionView is the connected website the screen shows; the token never
// leaves the server.
type ConnectionView struct {
	Platform    string    `json:"platform"`
	SiteID      string    `json:"siteId"`
	SiteName    string    `json:"siteName"`
	SiteURL     string    `json:"siteUrl"`
	ConnectedAt time.Time `json:"connectedAt"`
	// CanPublish is true when changes wait for a publish on this platform.
	CanPublish bool `json:"canPublish"`
}

// Ranges are the lengths Google shows well (the site audit's ranges) and
// the most a fix may write, for the screen's counters.
type Ranges struct {
	TitleMin       int `json:"titleMin"`
	TitleMax       int `json:"titleMax"`
	DescriptionMin int `json:"descriptionMin"`
	DescriptionMax int `json:"descriptionMax"`
	TitleLimit     int `json:"titleLimit"`
	DescLimit      int `json:"descriptionLimit"`
}

var ranges = Ranges{
	TitleMin: audit.TitleMinChars, TitleMax: audit.TitleMaxChars,
	DescriptionMin: audit.MetaDescriptionMinChars, DescriptionMax: audit.MetaDescriptionMaxChars,
	TitleLimit: maxTitleRunes, DescLimit: maxDescriptionRunes,
}

// PlatformInfo says how a platform set up on this server connects.
type PlatformInfo struct {
	ID string `json:"id"`
	// Install is true when the customer installs Uplumo's app instead of
	// pasting a token; NeedsShop when the install needs the store address.
	Install   bool `json:"install"`
	NeedsShop bool `json:"needsShop"`
	// Soon is true while the platform's app waits for the platform's
	// review: customers see it as coming soon. CanConnect is false for
	// them; staff keep it, to test the install.
	Soon       bool `json:"soon"`
	CanConnect bool `json:"canConnect"`
}

// canConnect reports whether this person may connect the platform: Webflow needs
// no app review; an app platform once its app is live; staff always, so
// they can test an install before the review passes.
func (s *Service) canConnect(platform string, staff bool) bool {
	return platform == PlatformWebflow || staff || s.Live[platform]
}

// StatusView is what the fix-it screen opens with.
type StatusView struct {
	Ranges     Ranges          `json:"ranges"`
	Allowed    bool            `json:"allowed"`
	Platforms  []PlatformInfo  `json:"platforms"`
	Connection *ConnectionView `json:"connection"`
}

func (s *Service) view(c Connection) *ConnectionView {
	return &ConnectionView{Platform: c.Platform, SiteID: c.SiteID, SiteName: c.SiteName, SiteURL: c.SiteURL,
		ConnectedAt: c.CreatedAt, CanPublish: c.Platform == PlatformWebflow}
}

// Status is the plan, the platforms set up here and the connection.
func (s *Service) Status(ctx context.Context, org, projectID string, staff bool) (StatusView, error) {
	if err := s.Repo.projectExists(ctx, org, projectID); err != nil {
		return StatusView{}, err
	}
	allowed, err := s.allowed(ctx, org)
	if err != nil {
		return StatusView{}, err
	}
	out := StatusView{Ranges: ranges, Allowed: allowed, Platforms: []PlatformInfo{}}
	for _, id := range []string{PlatformWebflow, PlatformWix, PlatformShopify} {
		p, err := s.provider(id)
		if err != nil {
			continue
		}
		_, install := p.(OAuthProvider)
		out.Platforms = append(out.Platforms, PlatformInfo{ID: id, Install: install, NeedsShop: id == PlatformShopify, Soon: !s.canConnect(id, false), CanConnect: s.canConnect(id, staff)})
	}
	c, err := s.Repo.connection(ctx, org, projectID)
	if err != nil && !errors.Is(err, ErrNotConnected) {
		return StatusView{}, err
	}
	if err == nil {
		out.Connection = s.view(c)
	}
	return out, nil
}

func cleanToken(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" || utf8.RuneCountInString(token) > maxTokenRunes || strings.ContainsAny(token, " \t\r\n") {
		return "", ValidationError("Paste the access token exactly as the platform showed it.")
	}
	return token, nil
}

// Sites lists the websites a token can reach, so the customer can pick one.
// The token is not stored.
func (s *Service) Sites(ctx context.Context, org, projectID, platform, token string) ([]Site, error) {
	if err := s.Repo.projectExists(ctx, org, projectID); err != nil {
		return nil, err
	}
	if err := s.requirePlan(ctx, org); err != nil {
		return nil, err
	}
	p, err := s.provider(platform)
	if err != nil {
		return nil, err
	}
	token, err = cleanToken(token)
	if err != nil {
		return nil, err
	}
	return p.Sites(ctx, token)
}

// ConnectInput is what the customer gives to connect a website.
type ConnectInput struct {
	Platform string `json:"platform"`
	Token    string `json:"token"`
	SiteID   string `json:"siteId"`
}

// Connect checks the token reaches the chosen site, then stores it
// encrypted. Nothing is stored unless the platform accepted the token.
func (s *Service) Connect(ctx context.Context, org, projectID, userID string, in ConnectInput) (*ConnectionView, error) {
	sites, err := s.Sites(ctx, org, projectID, in.Platform, in.Token)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(sites, func(site Site) bool { return site.ID == in.SiteID })
	if i < 0 {
		return nil, ValidationError("Choose one of the websites this token can reach.")
	}
	token, _ := cleanToken(in.Token)
	secret, err := s.Cipher.Encrypt(token)
	if err != nil {
		return nil, fmt.Errorf("encrypt site token: %w", err)
	}
	c := Connection{ProjectID: projectID, OrganizationID: org, Platform: in.Platform, SiteID: sites[i].ID,
		SiteName: sites[i].Name, SiteURL: sites[i].URL, SecretCiphertext: secret, ConnectedBy: userID, CreatedAt: s.now()}
	if err := s.Repo.saveConnection(ctx, c); err != nil {
		return nil, err
	}
	return s.view(c), nil
}

// Disconnect forgets the token. Past fixes stay in the history.
func (s *Service) Disconnect(ctx context.Context, org, projectID string) error {
	if err := s.Repo.projectExists(ctx, org, projectID); err != nil {
		return err
	}
	return s.Repo.deleteConnection(ctx, org, projectID)
}

// open loads the connection, its provider and the decrypted token.
func (s *Service) open(ctx context.Context, org, projectID string) (Connection, Provider, Credentials, error) {
	if err := s.requirePlan(ctx, org); err != nil {
		return Connection{}, nil, Credentials{}, err
	}
	c, err := s.Repo.connection(ctx, org, projectID)
	if err != nil {
		return Connection{}, nil, Credentials{}, err
	}
	p, err := s.provider(c.Platform)
	if err != nil {
		return Connection{}, nil, Credentials{}, err
	}
	secret, err := s.Cipher.Decrypt(c.SecretCiphertext)
	if err != nil {
		return Connection{}, nil, Credentials{}, fmt.Errorf("decrypt site token: %w", err)
	}
	creds := Credentials{SiteID: c.SiteID, Secret: secret, Save: func(ctx context.Context, next string) error {
		enc, err := s.Cipher.Encrypt(next)
		if err != nil {
			return fmt.Errorf("encrypt rotated site token: %w", err)
		}
		return s.Repo.replaceSecret(ctx, org, projectID, c.SecretCiphertext, enc)
	}}
	return c, p, creds, nil
}

// PageView is a page with what is wrong with its title and description.
type PageView struct {
	Page
	Issues []string `json:"issues"`
}

// Issues names what is wrong with a page's title and description, by the
// site audit's ranges, counted in characters so non-Latin text is fair.
func Issues(p Page) []string {
	out := []string{}
	title := utf8.RuneCountInString(strings.TrimSpace(p.Title))
	switch {
	case title == 0:
		out = append(out, string(audit.IssueMissingTitle))
	case title > audit.TitleMaxChars:
		out = append(out, string(audit.IssueTitleTooLong))
	case title < audit.TitleMinChars:
		out = append(out, string(audit.IssueTitleTooShort))
	}
	description := utf8.RuneCountInString(strings.TrimSpace(p.Description))
	switch {
	case description == 0:
		out = append(out, string(audit.IssueMissingMetaDescription))
	case description > audit.MetaDescriptionMaxChars:
		out = append(out, string(audit.IssueMetaDescriptionTooLong))
	case description < audit.MetaDescriptionMinChars:
		out = append(out, string(audit.IssueMetaDescriptionTooShort))
	}
	return out
}

// Pages reads the website's pages, those with issues first.
func (s *Service) Pages(ctx context.Context, org, projectID string) ([]PageView, error) {
	_, p, creds, err := s.open(ctx, org, projectID)
	if err != nil {
		return nil, err
	}
	pages, err := p.Pages(ctx, creds)
	if err != nil {
		return nil, err
	}
	out := make([]PageView, 0, len(pages))
	for _, page := range pages {
		out = append(out, PageView{Page: page, Issues: Issues(page)})
	}
	slices.SortStableFunc(out, func(a, b PageView) int {
		return cmp.Or(cmp.Compare(len(b.Issues), len(a.Issues)), cmp.Compare(a.Path, b.Path))
	})
	return out, nil
}

// ApplyInput is a new title and/or description for one page.
type ApplyInput struct {
	PageID      string  `json:"pageId"`
	Title       *string `json:"title"`
	Description *string `json:"description"`
}

// ApplyResult is the page as written and the fixes recorded.
type ApplyResult struct {
	Page  PageView `json:"page"`
	Fixes []Fix    `json:"fixes"`
}

func cleanField(value *string, limit int, name string) (*string, error) {
	if value == nil {
		return nil, nil
	}
	v := strings.Join(strings.Fields(*value), " ")
	if v == "" {
		return nil, ValidationError(fmt.Sprintf("Write a %s.", name))
	}
	if utf8.RuneCountInString(v) > limit {
		return nil, ValidationError(fmt.Sprintf("Keep the %s under %d characters.", name, limit))
	}
	return &v, nil
}

// Apply reads the page as it is now, writes the new values, and records the
// values it replaced. A field equal to its live value is left alone.
func (s *Service) Apply(ctx context.Context, org, projectID, userID string, in ApplyInput) (ApplyResult, error) {
	title, err := cleanField(in.Title, maxTitleRunes, "title")
	if err != nil {
		return ApplyResult{}, err
	}
	description, err := cleanField(in.Description, maxDescriptionRunes, "description")
	if err != nil {
		return ApplyResult{}, err
	}
	if title == nil && description == nil || strings.TrimSpace(in.PageID) == "" {
		return ApplyResult{}, ValidationError("Choose a page and write a new title or description.")
	}
	c, p, creds, err := s.open(ctx, org, projectID)
	if err != nil {
		return ApplyResult{}, err
	}
	// Fixes is never null: the screen expects a list, empty when nothing changed.
	result := ApplyResult{Fixes: []Fix{}}
	err = pgx.BeginFunc(ctx, s.Repo.DB, func(tx pgx.Tx) error {
		if err := lockPage(ctx, tx, projectID, in.PageID); err != nil {
			return err
		}
		live, err := p.Page(ctx, creds, in.PageID)
		if err != nil {
			return err
		}
		if !live.Editable {
			return ErrNotEditable
		}
		seo := SEO{}
		now := s.now()
		record := func(field, old, next string) {
			result.Fixes = append(result.Fixes, Fix{ID: "fix-" + rand.Text(), Platform: c.Platform, PageID: live.ID, PagePath: live.Path,
				Field: field, OldValue: old, NewValue: next, Status: StatusApplied, AppliedAt: now})
		}
		if title != nil && *title != live.SEOTitle {
			seo.Title = title
			record(FieldTitle, live.SEOTitle, *title)
		}
		if description != nil && *description != live.Description {
			seo.Description = description
			record(FieldDescription, live.Description, *description)
		}
		if len(result.Fixes) == 0 {
			result.Page = PageView{Page: live, Issues: Issues(live)}
			return nil
		}
		if err := p.Update(ctx, creds, live, seo); err != nil {
			return err
		}
		for _, f := range result.Fixes {
			if err := insertFix(ctx, tx, org, projectID, userID, fixRow{Fix: f, SiteID: c.SiteID}); err != nil {
				return err
			}
		}
		live = withSEO(live, seo)
		result.Page = PageView{Page: live, Issues: Issues(live)}
		return nil
	})
	if err != nil {
		return ApplyResult{}, err
	}
	return result, nil
}

// withSEO is the page after seo was written to it.
func withSEO(p Page, seo SEO) Page {
	if seo.Title != nil {
		p.SEOTitle = *seo.Title
		p.Title = cmp.Or(strings.TrimSpace(*seo.Title), p.Name)
	}
	if seo.Description != nil {
		p.Description = *seo.Description
	}
	return p
}

// Undo puts back the value a fix replaced, only while the page still holds
// what the fix wrote: an edit made on the website since then is never
// overwritten.
func (s *Service) Undo(ctx context.Context, org, projectID, fixID string) (Fix, error) {
	c, p, creds, err := s.open(ctx, org, projectID)
	if err != nil {
		return Fix{}, err
	}
	var out Fix
	err = pgx.BeginFunc(ctx, s.Repo.DB, func(tx pgx.Tx) error {
		f, err := scanFix(tx.QueryRow(ctx, `SELECT `+fixColumns+` FROM go_site_fixes
			WHERE id = $1 AND organization_id = $2 AND project_id = $3`, fixID, org, projectID))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read site fix: %w", err)
		}
		if err := lockPage(ctx, tx, projectID, f.PageID); err != nil {
			return err
		}
		// Re-read under the lock: a second click must not undo twice.
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM go_site_fixes WHERE id = $1 FOR UPDATE`, f.ID).Scan(&status); err != nil {
			return fmt.Errorf("lock site fix: %w", err)
		}
		if status != StatusApplied {
			return ValidationError("This change was already undone.")
		}
		if f.Platform != c.Platform || f.SiteID != c.SiteID {
			return ValidationError("This change was made on a website that is no longer connected.")
		}
		live, err := p.Page(ctx, creds, f.PageID)
		if err != nil {
			return err
		}
		seo := SEO{}
		switch f.Field {
		case FieldTitle:
			if live.SEOTitle != f.NewValue {
				return ErrChangedSince
			}
			seo.Title = &f.OldValue
		case FieldDescription:
			if live.Description != f.NewValue {
				return ErrChangedSince
			}
			seo.Description = &f.OldValue
		}
		if err := p.Update(ctx, creds, live, seo); err != nil {
			return err
		}
		now := s.now()
		if err := markUndone(ctx, tx, f.ID, now); err != nil {
			return err
		}
		f.Status, f.UndoneAt = StatusUndone, &now
		out = f.Fix
		return nil
	})
	return out, err
}

// Publish makes saved changes live on platforms that wait for a publish.
func (s *Service) Publish(ctx context.Context, org, projectID string) error {
	_, p, creds, err := s.open(ctx, org, projectID)
	if err != nil {
		return err
	}
	return p.Publish(ctx, creds)
}

// History is the project's recent fixes, newest first.
func (s *Service) History(ctx context.Context, org, projectID string) ([]Fix, error) {
	if err := s.Repo.projectExists(ctx, org, projectID); err != nil {
		return nil, err
	}
	return s.Repo.history(ctx, org, projectID)
}
