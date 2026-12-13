# How the Google Search page works

1. **Connect Search Console.** Until a property is connected, the page only
   shows the connection card.
2. **Pick the dates.** Click the date button (it shows the period and "vs" the
   earlier dates). A **Date range** dialog opens, like Search Console's. The
   **Date range** tab offers Last 7 days, Last 28 days (the default), Last 3,
   6, 12 or 16 months, This month, Last month, or **Custom** start and end
   dates (for example 1 to 31 October). The **Compare** tab offers the
   previous period (the default), the same dates a year earlier, or
   **Custom** dates for both windows. Nothing changes until you press
   **Apply**; **Cancel** keeps what you had. Google keeps 16 months and its
   newest data is about two to three days old (the page says so, because the
   Analytics (GA4) tab ends sooner), so the dates stay inside that, a
   comparison may be at most 3 days longer than the period and must end
   before it starts, and year over year is switched off when last year's dates
   are older than 16 months.
3. **Read the four numbers.** Clicks, impressions, CTR and average position.
   Each card shows the value with its change, this period's dates under a
   solid line mark, then the earlier value with its dates under a dashed mark.
   The trend chart draws the earlier window as a dashed line. A lower position
   is better, so a drop in position shows as good.
4. **Read "What changed".** Up to four lines from your own data: the keyword
   that gained the most clicks, the keyword and the page that lost the most
   (and the plain reason: position fell, fewer searches, or fewer clicks on
   your result), which country brings most of your clicks, and how many
   searches sit on positions 8 to 20 (the positions come from the server, so every screen agrees). A line only appears when the data
   supports it; with nothing to say, the card is hidden. Choosing a line
   opens the rows behind it.
5. **Use the tables.**
   - **Keywords** and **Pages**: every search or page with clicks,
     impressions, CTR and position, page by page, with export to CSV or
     Google Sheets. **Edit** on a page copies it into the Content Editor and
     reads that page's top search from your Search Console (one free read)
     as the editor's target topic; if that read fails the editor still opens.
   - **Opportunities**: the best things to do on this site, picked each week
     from your own data (paid plans). See `backend/internal/opportunities/how-it-works.md`:
     switch the schedule on, pick a day, and the exact most it can cost is
     shown first. Opening the tab never buys anything.
   - **Brand**: how many clicks come from people searching for your brand
     and how many from everyone else, with the change against the period
     before. Google decides what counts as your brand. Google gives it only
     for domain properties with enough searches and only from 21 Feb 2026,
     and not together with a keyword filter; the tab says so instead of
     guessing. The **All / Brand / Non-brand searches** filter next to the
     search type narrows the whole page (totals, chart, keywords, pages) to
     one side. It is off while a keyword filter is set, because Google
     refuses both together; when Google has no brand split for the site, the
     page says so with a button back to all searches.
   - **Search appearance**: clicks from rich results, video, FAQ, AMP and
     other special results, in Google's own words made readable. Empty when
     Google recorded none.
   - **Countries** and **Devices**: where and on what your visitors search,
     with each one's share of your clicks. Choose a country or device to see
     the whole page for it.
6. **IndexNow.** The IndexNow tab asks Bing and other IndexNow engines to
   re-crawl your pages after a change. It works without Search Console, so
   it also shows before Google is connected.
7. **Other search types.** Besides Web, Images, Videos and News the type
   list has Discover, Google News and Google Lens. Discover and Google News
   have no keywords and no ranking position at Google, so the Keywords and
   Brand tabs, the keyword filter and every position number are hidden
   there. Google Lens searches are images, so Lens has positions but no
   keywords: Keywords, Brand and the keyword filter are hidden. Discover also
   has no device data, so the Devices tab and device filter are hidden.
   When Google has no data at all of the chosen type for the period (and no
   other filter is set), the page shows one line saying so with a Back to Web
   button, instead of empty tiles and tabs.
8. **Narrow down.** Filters for search type, device, country, and page or
   keyword text (contains, equals, or a regular expression) apply to every
   number and table on the page.

Everything on this page is a free read of your Search Console data; it
costs no credits.

9. **Indexing and Sitemaps.** Indexing lists the sitemap pages Google never
   showed in 3 months. Tick up to 10 and press Check with Google: you get
   Google's own reason for each, grouped, with what to do. It is free but
   Google allows about 2,000 checks a day, so the screen shows how many are
   left. Sitemaps lists what Google has and lets you submit or resubmit one;
   if Google has not yet allowed submitting, it asks for that permission first.
   A card at the bottom links to the reports Google keeps to itself (Page
   indexing, Removals, Manual actions, Security issues, Core Web Vitals,
   Links, Generative AI). Search Console shows no Core Web Vitals for a small
   site, so that row also links to Site Audit, which measures speed itself.
   If Google says your account no longer has access to the property, the page
   says so and offers Change property (not Reconnect).
