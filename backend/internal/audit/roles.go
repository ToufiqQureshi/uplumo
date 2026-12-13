package audit

import "slices"

// Role identifies the audience for an audit report section.
type Role string

const (
	// RoleDeveloper is for technical/coding fixes.
	RoleDeveloper Role = "developer"
	// RoleSEO is for rankings/indexing/AI-readiness work.
	RoleSEO Role = "seo"
	// RoleContent is for text/content fixes.
	RoleContent Role = "content"
)

// roleMap is the single source of truth: each issue type mapped to the roles
// that should see it in their report.
var roleMap = map[IssueType][]Role{
	// Developer issues: technical/coding fixes
	IssueInvalidHTMLLanguage:          {RoleDeveloper},
	IssueMissingViewport:              {RoleDeveloper},
	IssueMultipleTitles:               {RoleDeveloper},
	IssueMultipleDescriptions:         {RoleDeveloper},
	IssueMultipleCanonicals:           {RoleDeveloper},
	IssueRelativeCanonical:            {RoleDeveloper},
	IssueBadCanonicalTarget:           {RoleDeveloper},
	IssueHTTPLinks:                    {RoleDeveloper},
	IssueInsecureForm:                 {RoleDeveloper},
	IssueImagesMissingSize:            {RoleDeveloper},
	IssueLargeImage:                   {RoleDeveloper},
	IssueMissingHSTS:                  {RoleDeveloper},
	IssueBlockedPage:                  {RoleDeveloper},
	IssueJavaScriptRenderingSuspected: {RoleDeveloper},
	IssueRateLimitedPage:              {RoleDeveloper},
	IssueCrawlRateLimited:             {RoleDeveloper},
	IssueServerError:                  {RoleDeveloper},
	IssueSlowResponse:                 {RoleDeveloper},
	IssueLargestContentfulPaint:       {RoleDeveloper},
	IssueCumulativeLayoutShift:        {RoleDeveloper},
	IssueTotalBlockingTime:            {RoleDeveloper},
	IssueRedirectChain:                {RoleDeveloper, RoleSEO},
	IssueRedirectLoop:                 {RoleDeveloper, RoleSEO},
	IssueBrokenPage:                   {RoleDeveloper},
	IssueHostNotRedirected:            {RoleDeveloper, RoleSEO},
	IssueHTTPNotRedirected:            {RoleDeveloper, RoleSEO},
	IssueMissingCanonical:             {RoleDeveloper, RoleSEO},
	IssueLinksToOtherHost:             {RoleDeveloper},
	IssueInternalLinkRedirect:         {RoleSEO, RoleContent},
	IssueMissingOpenGraph:             {RoleSEO, RoleContent},
	IssueInvalidStructuredData:        {RoleDeveloper, RoleSEO},
	IssueHeadingOrderSkip:             {RoleDeveloper},

	// SEO issues: rankings/indexing/AI-readiness work
	IssueSitemapNoindex:           {RoleSEO},
	IssueSitemapBlocked:           {RoleSEO},
	IssueSitemapNoncanonical:      {RoleSEO},
	IssueHreflangNoSelf:           {RoleSEO},
	IssueHreflangNoDefault:        {RoleSEO},
	IssueHreflangNotReciprocal:    {RoleSEO},
	IssueHreflangBadTarget:        {RoleSEO},
	IssueInternalNofollow:         {RoleSEO},
	IssueCanonicalConflict:        {RoleSEO},
	IssueOrphanPage:               {RoleSEO, RoleContent},
	IssueNoOutgoingLinks:          {RoleSEO},
	IssueDeepPage:                 {RoleSEO},
	IssueNoindexPage:              {RoleSEO},
	IssueCanonicalizedPage:        {RoleSEO},
	IssueAICrawlersBlocked:        {RoleSEO},
	IssueMissingLLMsTxt:           {RoleSEO},
	IssueMissingBusinessSchema:    {RoleSEO},
	IssueDuplicateTitle:           {RoleSEO, RoleContent},
	IssueDuplicateMetaDescription: {RoleSEO, RoleContent},
	IssueDuplicateContent:         {RoleSEO},
	IssueTitleTooLong:             {RoleSEO, RoleContent},
	IssueTitleTooShort:            {RoleSEO, RoleContent},
	IssueMetaDescriptionTooLong:   {RoleSEO, RoleContent},
	IssueMetaDescriptionTooShort:  {RoleSEO, RoleContent},
	IssueBrokenInternalLink:       {RoleSEO, RoleDeveloper},
	IssueBrokenExternalLink:       {RoleSEO},

	// Content issues: text/content fixes
	IssueMissingTitle:           {RoleContent, RoleSEO},
	IssueMissingMetaDescription: {RoleContent, RoleSEO},
	IssueMissingH1:              {RoleContent},
	IssueMultipleH1:             {RoleContent},
	IssueThinContent:            {RoleContent},
	IssueImagesMissingAlt:       {RoleContent},
	IssueNoQuestionAnswers:      {RoleContent},
	IssueSeveralPhoneNumbers:    {RoleContent},

	// Meta/external checks
	IssueExternalChecksPending:    {},
	IssueExternalChecksIncomplete: {},
	IssueAITrainingBotsBlocked:    {RoleSEO},
}

// rolesForIssue returns the roles that should see this issue type. If the issue
// type is not in the registry, an empty slice is returned.
func rolesForIssue(issueType IssueType) []Role {
	if roles, ok := roleMap[issueType]; ok {
		return roles
	}
	return []Role{}
}

// hasRole checks whether the given issue type belongs to the specified role.
func hasRole(issueType IssueType, role Role) bool {
	return slices.Contains(rolesForIssue(issueType), role)
}
