// Package careers holds Uplumo's open roles and the applications candidates
// send from the careers page. The roles list is the one source for both the
// page and the check on which role an application names.
package careers

// Role is one open job, as the careers page shows it.
type Role struct {
	// Slug names the role in an application; it never changes once
	// candidates have applied with it.
	Slug  string
	Title string
	// Team groups the role on the page.
	Team Team
	// Terms is the kind of contract, e.g. "Full-time" or "6 months".
	Terms string
	// Pay is shown as written, in Indian rupees.
	Pay string
	// Summary is the one line under the title.
	Summary string
	// Do is the day-to-day work.
	Do []string
	// First90 is what the first three months look like.
	First90 []string
	// Must is what a candidate needs to have.
	Must []string
	// Nice helps but is not required.
	Nice []string
}

// Team is a group of roles on the careers page.
type Team struct {
	// ID is a stable lowercase name used in the page markup.
	ID   string
	Name string
}

// TeamRoles is one team with its open roles, in page order.
type TeamRoles struct {
	Team  Team
	Roles []Role
}

var (
	sales       = Team{ID: "sales", Name: "Sales"}
	marketing   = Team{ID: "marketing", Name: "Marketing"}
	engineering = Team{ID: "engineering", Name: "Engineering"}
	internship  = Team{ID: "internship", Name: "Internship"}
)

// OpenApplication is the role slug for a candidate whose role is not listed.
const OpenApplication = "open"

// openApplicationTitle is how staff see an open application.
const openApplicationTitle = "Open application"

const (
	salesPay       = "₹3–4 lakh a year"
	marketingPay   = "₹2–3 lakh a year"
	engineeringPay = "₹4–7 lakh a year"
	fullTime       = "Full-time"
)

// roles are the open roles, in the order the page lists them.
var roles = []Role{
	{
		Slug: "account-executive", Title: "Account Executive, SEO agencies", Team: sales, Terms: fullTime, Pay: salesPay,
		Summary: "Win SEO agencies, freelancers and consultants as Uplumo customers, from the first call to a paid plan.",
		Do: []string{
			"Run demos built around the prospect's own website and clients, not a generic slide deck.",
			"Take deals from first call to paid plan: discovery, demo, trial, pricing and close.",
			"Own your pipeline, follow-ups and monthly forecast, and keep the CRM honest.",
			"Work with Customer Success so every customer you sign gets set up well.",
			"Bring what prospects ask for and why deals are lost back to the product team.",
		},
		First90: []string{
			"Learn Uplumo well enough to run a demo on any website without help.",
			"Speak with agencies every week and close your first paid customers.",
			"Write down the objections you hear and the answers that work.",
		},
		Must: []string{
			"2+ years selling software, SaaS or SEO services.",
			"You understand how agencies buy: clients, margins, reports and tools.",
			"Clear spoken and written English.",
			"You can run a demo and a negotiation on a video call.",
		},
		Nice: []string{
			"You have used SEO tools such as Search Console or keyword research tools.",
			"You have sold to customers outside India.",
		},
	},
	{
		Slug: "sales-development-representative", Title: "Sales Development Representative", Team: sales, Terms: fullTime, Pay: salesPay,
		Summary: "Start conversations with agencies and website owners who need better search and AI visibility.",
		Do: []string{
			"Research agencies and website owners and find the ones Uplumo can help.",
			"Write outreach by email and LinkedIn that is specific to each prospect.",
			"Book qualified calls for the Account Executive.",
			"Test new channels, lists and messages, and keep what works.",
			"Track replies and meetings so we know which messages work.",
		},
		First90: []string{
			"Learn the product and the customers we serve best.",
			"Build your first prospect lists and outreach sequences.",
			"Book a steady number of qualified calls every week.",
		},
		Must: []string{
			"You write clearly and briefly in English.",
			"You enjoy talking to people and can take a no.",
			"You are organised: lists, follow-ups and notes do not slip.",
			"Freshers with strong writing are welcome.",
		},
		Nice: []string{
			"Experience in B2B outreach, lead generation or sales development.",
			"Some knowledge of SEO or digital marketing.",
		},
	},
	{
		Slug: "partnerships-manager", Title: "Partnerships Manager, agencies and resellers", Team: sales, Terms: fullTime, Pay: salesPay,
		Summary: "Build the partnerships that bring Uplumo to many customers at once: agencies, consultants and communities.",
		Do: []string{
			"Find, sign and grow partners who serve website owners: agencies, consultants and communities.",
			"Set up joint offers, webinars and referral programmes.",
			"Give partners what they need to sell and use Uplumo, such as demos, guides and white-label reports.",
			"Track what each partner brings in and spend time where it pays off.",
		},
		First90: []string{
			"Make a list of the partners most likely to bring customers, and talk to them.",
			"Sign your first partners and run one joint campaign.",
			"Set up simple tracking of referrals per partner.",
		},
		Must: []string{
			"2+ years in partnerships, channel sales or business development for a software product.",
			"You can build relationships that last and keep partners active.",
			"Clear spoken and written English.",
		},
		Nice: []string{
			"A network among SEO or digital marketing agencies.",
			"Experience running affiliate or referral programmes.",
		},
	},
	{
		Slug: "customer-success-manager", Title: "Customer Success Manager", Team: sales, Terms: fullTime, Pay: salesPay,
		Summary: "Help new customers get real results from Uplumo, so they stay and upgrade.",
		Do: []string{
			"Onboard new workspaces: their first website, Search Console connection, reports and tracking.",
			"Answer customer questions by email and on calls, clearly and quickly.",
			"Spot accounts that are stuck and help them before they leave.",
			"Write help articles for the questions you answer most.",
			"Bring bugs and requests to the product team with clear steps.",
		},
		First90: []string{
			"Learn every part of the product a new customer touches.",
			"Take over onboarding and support for new customers.",
			"Write the first help articles for common questions.",
		},
		Must: []string{
			"2+ years supporting customers of a software product.",
			"You explain technical things simply, in writing and on calls.",
			"You like solving problems and follow them through to the end.",
		},
		Nice: []string{
			"Working knowledge of SEO, Search Console or Google Analytics.",
			"Experience with customers in different countries and time zones.",
		},
	},
	{
		Slug: "content-marketer", Title: "Content Marketer, SEO and AI search", Team: marketing, Terms: fullTime, Pay: marketingPay,
		Summary: "Write the guides, comparisons and research that teach people how search and AI answers work, and bring them to Uplumo.",
		Do: []string{
			"Plan and write articles based on real data and real searches.",
			"Turn product features into clear, practical tutorials.",
			"Update older articles so they stay correct and keep ranking.",
			"Work with the SEO Specialist on what to write next.",
			"Measure which pieces bring visitors and sign-ups.",
		},
		First90: []string{
			"Learn our customers, the product and our writing style.",
			"Publish your first articles and tutorials.",
			"Set up a simple report of which content brings sign-ups.",
		},
		Must: []string{
			"You have published SEO content that ranked, and you can show it.",
			"Clear, simple English writing without filler.",
			"You can research a topic properly and check your facts.",
		},
		Nice: []string{
			"Knowledge of how AI assistants such as ChatGPT and Perplexity choose sources.",
			"Experience writing for a software product.",
		},
	},
	{
		Slug: "seo-specialist", Title: "SEO Specialist", Team: marketing, Terms: fullTime, Pay: marketingPay,
		Summary: "Grow uplumo.com's own traffic from Google and AI assistants, using Uplumo itself.",
		Do: []string{
			"Own keyword research, technical SEO and internal linking for uplumo.com.",
			"Track rankings, AI visibility and traffic, and act on what changes.",
			"Work with the Content Marketer on what to write and update.",
			"Use Uplumo every day and tell the product team what an SEO professional needs from it.",
		},
		First90: []string{
			"Audit uplumo.com and fix the issues that matter most.",
			"Build the keyword plan for the next quarter.",
			"Report traffic and sign-ups from search every month.",
		},
		Must: []string{
			"2+ years doing SEO, and a website whose organic traffic you grew.",
			"Strong technical SEO: crawling, indexing, structured data and speed.",
			"Comfortable with Search Console and Google Analytics.",
		},
		Nice: []string{
			"Experience with AI search optimisation (AEO or GEO).",
			"Basic HTML and the ability to read a page's code.",
		},
	},
	{
		Slug: "growth-marketer", Title: "Growth Marketer", Team: marketing, Terms: fullTime, Pay: marketingPay,
		Summary: "Find the channels that bring paying customers, and grow them.",
		Do: []string{
			"Run paid and organic experiments across search, social and email.",
			"Improve sign-up and upgrade rates with landing page and email tests.",
			"Report cost per customer by channel, honestly.",
			"Stop what does not work quickly and put more into what does.",
		},
		First90: []string{
			"Understand where our current customers come from.",
			"Run your first experiments on two channels.",
			"Set up a weekly report of sign-ups, upgrades and cost by channel.",
		},
		Must: []string{
			"2+ years growing a software or online product.",
			"You know your numbers: conversion rates, cost per customer and payback.",
			"Hands-on with ads platforms and analytics.",
		},
		Nice: []string{
			"Experience with email marketing and lifecycle campaigns.",
			"Experience marketing to customers in several countries.",
		},
	},
	{
		Slug: "social-media-video-marketer", Title: "Social Media and Video Marketer", Team: marketing, Terms: fullTime, Pay: marketingPay,
		Summary: "Show what Uplumo finds on real websites, in short videos and posts people want to share.",
		Do: []string{
			"Plan, record and edit short videos and product walkthroughs.",
			"Run Uplumo's accounts on LinkedIn, YouTube, X and other networks.",
			"Turn articles and product updates into posts and clips.",
			"Build a community of SEO professionals and website owners.",
		},
		First90: []string{
			"Set a posting plan for each network.",
			"Publish product walkthrough videos for the main features.",
			"Report reach, engagement and sign-ups from social every month.",
		},
		Must: []string{
			"You have grown an audience and can show the work.",
			"You can script, record and edit video yourself.",
			"Clear English, on screen and in writing.",
		},
		Nice: []string{
			"Interest in SEO, marketing or software.",
			"Experience with screen-recorded product videos.",
		},
	},
	{
		Slug: "full-stack-engineer", Title: "Full-Stack Engineer, Go and React", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Build features end to end: the Go API, the PostgreSQL tables and the React screens customers use every day.",
		Do: []string{
			"Ship complete features, with tests, from the database to the screen.",
			"Work with search data providers, Google APIs and AI models.",
			"Keep every paid data lookup counted, cached and tested.",
			"Review code and keep it simple: less code that does the job well.",
		},
		First90: []string{
			"Set up the project and ship your first fixes in week one.",
			"Own and ship a complete feature end to end.",
			"Improve tests or speed in a part of the product you worked on.",
		},
		Must: []string{
			"2+ years building production web apps.",
			"Experience with a typed backend language and React.",
			"Solid SQL and an understanding of how web apps fail.",
			"You write tests as part of the work, not after it.",
		},
		Nice: []string{
			"Go, TypeScript and TanStack Query or Router.",
			"Experience with SEO, analytics or billing systems.",
		},
	},
	{
		Slug: "senior-software-engineer", Title: "Senior Software Engineer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Own Uplumo's core systems: data pipelines, billing, crawling and the AI analyst, and the standards the rest of the code follows.",
		Do: []string{
			"Design systems that stay correct when money, credits and outside providers are involved.",
			"Lead on reliability, security and performance.",
			"Review code and help other engineers grow.",
			"Make the hard technical calls and write down why.",
		},
		First90: []string{
			"Learn the core systems: billing, credits, crawling and the data providers.",
			"Find and fix the biggest risk in one of them.",
			"Lead the design of a larger feature.",
		},
		Must: []string{
			"5+ years building and running production systems.",
			"Deep experience with PostgreSQL and a backend language, ideally Go.",
			"You have handled incidents and know how systems break.",
		},
		Nice: []string{
			"Experience with payments, billing or credit systems.",
			"Experience with crawlers or large data pipelines.",
		},
	},
	{
		Slug: "golang-developer", Title: "Golang Developer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Build Uplumo's backend in Go: APIs, background jobs and the connections to Google and search data providers.",
		Do: []string{
			"Write clear, tested Go, with the standard library first.",
			"Work with PostgreSQL and Redis using plain SQL.",
			"Put a timeout, a limit and a test on every outside call.",
			"Build background jobs that are safe to run twice.",
		},
		First90: []string{
			"Ship your first fixes in week one.",
			"Build and ship a new API or background job.",
			"Improve the tests or speed of one backend area.",
		},
		Must: []string{
			"2+ years writing production Go.",
			"Strong SQL and experience with PostgreSQL.",
			"You test behaviour, including timeouts and errors.",
		},
		Nice: []string{
			"Experience with Redis, queues or rate limits.",
			"Experience calling paid third-party APIs safely.",
		},
	},
	{
		Slug: "rust-developer", Title: "Rust Developer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Build the fast, low-cost parts of Uplumo: crawling, HTML parsing and page analysis at scale.",
		Do: []string{
			"Write high-performance Rust services and libraries.",
			"Make site audits faster and cheaper to run.",
			"Measure memory and speed, and prove each improvement.",
			"Integrate your work cleanly with the Go backend.",
		},
		First90: []string{
			"Learn how the crawler and site audits work today.",
			"Build a first Rust component and measure it against the current one.",
			"Ship it to production behind careful tests.",
		},
		Must: []string{
			"You have shipped Rust in production.",
			"You understand memory, concurrency and profiling.",
			"Experience with HTTP and HTML parsing.",
		},
		Nice: []string{
			"Experience building crawlers or scrapers.",
			"Go experience.",
		},
	},
	{
		Slug: "data-engineer", Title: "Data Engineer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Build the pipelines that turn Search Console, analytics and search data into insights customers can trust.",
		Do: []string{
			"Design tables, jobs and pipelines in PostgreSQL.",
			"Keep data correct, deduplicated and cached so nothing is bought twice.",
			"Build the numbers behind reports and trends.",
			"Make slow queries fast and keep storage costs low.",
		},
		First90: []string{
			"Learn where our data comes from and how it is stored.",
			"Fix the slowest or least reliable pipeline.",
			"Build the data behind a new report.",
		},
		Must: []string{
			"2+ years as a data engineer.",
			"Excellent SQL and PostgreSQL.",
			"Experience with scheduled jobs and data quality checks.",
		},
		Nice: []string{
			"Experience with Google Search Console or Google Analytics data.",
			"Go or Python.",
		},
	},
	{
		Slug: "ai-agent-developer", Title: "AI Agent Developer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Build GrowMy, Uplumo's AI SEO analyst: agents that read a site's data, find what to fix and explain why.",
		Do: []string{
			"Design agent tools, prompts and evaluations.",
			"Keep every model call counted, capped and tested.",
			"Make answers grounded in the customer's own data, never made up.",
			"Measure answer quality and cost, and improve both.",
		},
		First90: []string{
			"Learn how GrowMy works today and where it falls short.",
			"Build an evaluation set and measure the current quality.",
			"Ship a clear improvement to one of GrowMy's answers or tools.",
		},
		Must: []string{
			"5+ years of software experience, including work with LLMs and agents.",
			"You have built tool-calling agents and evaluated them.",
			"Strong backend skills; Go is a plus.",
		},
		Nice: []string{
			"Knowledge of SEO.",
			"Experience keeping AI costs under control in production.",
		},
	},
	{
		Slug: "forward-deployed-engineer", Title: "Forward Deployed Engineer", Team: engineering, Terms: fullTime, Pay: "₹6–7 lakh a year",
		Summary: "Work directly with customers and agencies to connect Uplumo to their websites and workflows, and turn what you learn into product.",
		Do: []string{
			"Set up integrations with customer sites on platforms such as Webflow, Wix and Shopify.",
			"Solve customer problems in code, then make the fix work for everyone.",
			"Join calls with customers to understand their setup.",
			"Bring clear feedback from customers to the engineering team.",
		},
		First90: []string{
			"Learn the product and how customers connect their websites.",
			"Take over technical onboarding for new customers.",
			"Turn one repeated customer problem into a product fix.",
		},
		Must: []string{
			"2+ years writing production code.",
			"You enjoy working with customers and explain things clearly.",
			"Experience with web platforms and their APIs.",
		},
		Nice: []string{
			"Experience with Webflow, Wix or Shopify development.",
			"Knowledge of SEO.",
		},
	},
	{
		Slug: "security-engineer", Title: "Security Engineer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Keep customer data, payments and accounts safe.",
		Do: []string{
			"Review code, access and infrastructure for security issues.",
			"Own authentication, secrets handling and data separation between workspaces.",
			"Run security tests and respond to incidents.",
			"Help engineers ship secure code by default.",
		},
		First90: []string{
			"Review the most sensitive parts: login, payments and workspace data.",
			"Fix the highest-risk findings.",
			"Set up regular security checks in CI.",
		},
		Must: []string{
			"3+ years in application or cloud security.",
			"You can read code and find real vulnerabilities in it.",
			"Experience with web authentication and access control.",
		},
		Nice: []string{
			"Go experience.",
			"Experience with payment or data-protection compliance.",
		},
	},
	{
		Slug: "devops-sre", Title: "DevOps and Site Reliability Engineer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Keep Uplumo fast, online and cheap to run.",
		Do: []string{
			"Own deploys, monitoring, alerts and backups.",
			"Improve CI so every change is checked before it ships.",
			"Find and fix slow or costly parts of the system.",
			"Write runbooks so incidents are handled calmly.",
		},
		First90: []string{
			"Learn how Uplumo is deployed and monitored.",
			"Close the biggest gap in alerts or backups.",
			"Make CI faster or more reliable.",
		},
		Must: []string{
			"2+ years running production systems in the cloud.",
			"Experience with PostgreSQL, Redis and container deploys.",
			"You can debug a production problem from logs and metrics.",
		},
		Nice: []string{
			"Experience with Railway or similar platforms.",
			"Go experience.",
		},
	},
	{
		Slug: "frontend-engineer", Title: "Frontend Engineer, React", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Build the screens customers use every day, so every chart and card shows something useful.",
		Do: []string{
			"Build with React, TypeScript, TanStack Query and Router.",
			"Make pages fast, accessible and clear on phones.",
			"Write tests for every screen you build.",
			"Work with the backend team on clean APIs.",
		},
		First90: []string{
			"Ship your first UI fixes in week one.",
			"Own and ship a complete screen.",
			"Improve the speed or clarity of an existing screen.",
		},
		Must: []string{
			"2+ years shipping production React apps.",
			"Strong TypeScript.",
			"You care about clear design and accessibility.",
		},
		Nice: []string{
			"TanStack Query, Router or Form.",
			"Experience building charts and dashboards.",
		},
	},
	{
		Slug: "qa-automation-engineer", Title: "QA Automation Engineer", Team: engineering, Terms: fullTime, Pay: engineeringPay,
		Summary: "Make sure every release works and never charges a customer wrongly.",
		Do: []string{
			"Write automated tests for the API and the browser.",
			"Test the paths that touch money: credits, billing and paid data.",
			"Find bugs before customers do, and help fix them.",
			"Check every release on the live site.",
		},
		First90: []string{
			"Learn the product and the money paths.",
			"Automate the most important browser flows.",
			"Add tests that catch a real class of bugs.",
		},
		Must: []string{
			"2+ years building automated test suites for web apps.",
			"Experience with Playwright or a similar browser tool.",
			"You think about edge cases: double clicks, slow networks and errors.",
		},
		Nice: []string{
			"Go or TypeScript.",
			"Experience testing payments.",
		},
	},
	{
		Slug: "seo-marketing-intern", Title: "SEO and Marketing Intern", Team: internship, Terms: "6 months", Pay: "₹25,000 a month stipend",
		Summary: "Learn SEO and AI search by doing it, alongside the marketing team.",
		Do: []string{
			"Research keywords and competitors with Uplumo.",
			"Help write and update articles, and check our pages for issues.",
			"Help with social posts and outreach.",
			"Learn how search and AI answers work, with real data.",
		},
		First90: []string{
			"Learn the basics of SEO with Uplumo.",
			"Publish your first articles with the marketing team.",
			"Own a small project, such as updating a set of pages.",
		},
		Must: []string{
			"No experience needed: curiosity and clear English writing matter most.",
			"You can give the internship six months.",
		},
		Nice: []string{
			"A blog, a website or social accounts you have run.",
			"Studying marketing, media or computer science.",
		},
	},
}

// Roles returns the open roles, grouped by team in page order.
func Roles() []TeamRoles {
	var out []TeamRoles
	for _, r := range roles {
		if n := len(out); n > 0 && out[n-1].Team == r.Team {
			out[n-1].Roles = append(out[n-1].Roles, r)
			continue
		}
		out = append(out, TeamRoles{Team: r.Team, Roles: []Role{r}})
	}
	return out
}

// roleTitle returns the title of an open role or the open application, and
// whether slug names one.
func roleTitle(slug string) (string, bool) {
	if slug == OpenApplication {
		return openApplicationTitle, true
	}
	for _, r := range roles {
		if r.Slug == slug {
			return r.Title, true
		}
	}
	return "", false
}
