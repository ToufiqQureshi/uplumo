# Content Editor business logic

- Draft reads, writes, deletes, search briefs, authors, and publications are scoped to the selected project and its organization.
- The backend validates title, topic, slug, description, content size, review date, and author. A project can store up to `MaxDraftsPerProject` drafts.
- A user action is required for each paid AI generation and for a new or refreshed brief. AI actions are bounded to 15 credits; a brief's pre-click quote and provider hold use the same billing catalog entry. Cache hits do not buy new search data.
- AI suggestions do not modify the article until the writer chooses Insert or Replace. Publish uses saved content and is blocked while edits are unsaved or keyword stuffing remains.
- Images need alt text; article images are limited by `MAX_ARTICLE_IMAGES`. Uploads are compressed and validated before storage. A public URL insertion does not upload a file.
- The preview and WordPress output omit a leading H1 only when its text matches the separate page title. The stored draft remains intact.
- A blog theme is CSS only, at most 100 KB (`MaxThemeCSS`; the database checks it too), one per project. A `<` is rejected because the CSS sits inside a `<style>` tag in the preview frame and in exported files, where it could close the tag. The preview frame runs no scripts, so the CSS never styles or controls the app.
- Exported .html escapes the title, description, CSS and JSON-LD so none of them can break out of their tags. Structured data is included only when the draft has no unsaved edits, so it always matches the exported text.
- SEO and AEO scores do not award points for first-person wording because text alone cannot verify that an experience is real.

## Opening live pages

- Only the project's own domain and subdomains, so nobody copies another site's content into Uplumo; redirects off the site are refused.
- Free: the server reads the page itself, through the same SSRF guard as the audit crawler (no private or internal addresses), with a 10 s timeout and a 2 MB limit.
- An import never fails without a reason: the answer names why the page could not be read, so a dead subdomain or a site that blocks us is told apart from a bug.
- One draft per page (`source_url` is unique per project): a second click never overwrites edits or creates copies, and counts toward the 100-draft limit only once.
- Images are not copied, to avoid rights and size problems; text keeps its links.

## Evidence and score boundaries

- Keyword metrics come from the selected market; missing metrics stay unknown, including a distinction between zero volume and missing volume. Research failure does not fabricate estimates.
- Term coverage rewards presence once, not repeated keyword use. Competitor frequency is descriptive guidance. Subtopic checks require prose below a matching heading, but do not prove semantic completeness. Missing research checks contribute no available points.
- Competitor depth uses original page word counts, not truncated excerpts. Own-site pages are excluded before deriving terms and headings.
- SEO and AEO both check overlap against sampled competitor excerpts, and the free "Copied text check" card on the Score tab names the top page that carries each copied sentence (8-word runs, `copy-check.ts`). This is not an internet-wide plagiarism or AI detector; the Copyscape card does that once Copyscape keys are set. Future and impossible dates do not satisfy freshness.
- AI Overview phrases, related searches and the featured answer come from the one SERP the brief already bought; nothing is fetched to show them. Covering the overview's phrases makes a fuller source page; it cannot promise an AI citation. The overview is shown as plain text: link targets are dropped and Markdown is never rendered.
- Editorial review supplies priorities, supporting passages, suggested edits and uncertainty. It cannot guarantee rankings or AI citations. Publishing still requires human fact checking.

## Scoring rules (all local, all in `scoring-config.ts`)

The SEO and AI-answer scores are editorial heuristics computed in the browser. They are not a ranking or citation prediction. Every threshold and weight lives in `SCORING_RULES` (`scoring-config.ts`) with the reason beside it; phrase lists live in `scoring-phrases.ts`. A check that does not apply carries weight 0 ("not counted") and the score is scaled to the points that do apply. An empty draft scores 0. Under 100 words caps the score at 30; keyword stuffing caps it at 40 and blocks Publish now (`scoring-caps.ts`, mirrored by `backend/internal/sitepublish/stuffing.go`; change both together). Both run the cases in `backend/internal/sitepublish/testdata/stuffing.json`. A score of 100 means every check passed. Word count is not a target (Google says it is not a ranking factor).

Every check's detail says what it saw against what it wants ("Opening answer has 12 words; aim for 15–90 so it can be quoted on its own"), and says what passed when it passes.

### What is read

- Checks read the text a visitor sees, from a real Markdown parser. Code, link addresses, image alt text and raw HTML never count as article text, for the score or for the stuffing block. An opening H1 that repeats the title is left out, as publishing does.
- Only the first target topic is scored, in the editor and on the server. All topics together hold at most 120 characters (the server's limit); the field refuses more, because a longer list would stop every save.
- A topic is found in any word order, singular or plural. Stuffing counts only the exact phrase.
- Links to one page count once, whatever their #section.

### Language

- English-only checks (readability, filler and AI boilerplate) are "not counted" for other languages, never failed. English means at least 90% Latin letters and at least 5% very common English words (the, and, of, in, for, that, with, are, this, was, from, by). The list leaves out "to", "is" and "me" because they are everyday Hinglish words.
- In scripts without spaces (Chinese, Japanese, Thai and similar) two characters count as one word, for the score, the brief's page lengths and the stuffing block. That is too rough for answer lengths, so the direct answer and question-led checks are "not counted", and title, description and alt text limits are halved. Names are found by capital letters, so "Name things clearly" is "not counted" for non-Latin scripts.
- Digits use Unicode (`\p{Nd}`), so "२०२६" counts as a number.
- "Explain the topic simply" knows English, Hindi and Hinglish wording. In other languages a missing definition is "not counted".

### SEO checks (total 100 when every check applies)

| Check                       | Weight | Rule                                                                                                                                  |
| --------------------------- | -----: | ------------------------------------------------------------------------------------------------------------------------------------- |
| Topic placement             |     26 | The topic appears in the title, the first 100 words, a subheading and the search description (a quarter each).                        |
| Page title                  |     10 | 20–65 characters and names the topic; one of the two earns half.                                                                      |
| Search description          |      8 | 70–160 characters and names the topic = full; no topic = 60%; 1–69 or 161–320 characters = 40%; blank = 0.                            |
| Clear sections              |      8 | At least one H2 per 300 words; no skipped level (H3 before any H2); no second H1 when the title field is set. Each problem costs 25%. |
| Scannable format            |      5 | A table, or a list of at least two items.                                                                                             |
| Links to your own pages     |      8 | One page per 400 words (at least one). Anchors, mailto and images do not count.                                                       |
| Links to sources            |      8 | One page on another site per 500 words (at least one). The project's own domain never counts.                                         |
| Readable paragraphs         |     12 | Average sentence at most 22 words, and no paragraph over 120 words or 5 sentences. Half the credit is each part. English only.        |
| No filler or AI boilerplate |     10 | Stock phrases per 1000 words: 0 is full, 3 or more is zero. English only.                                                             |
| Image alt text              |      5 | Only when the draft has images; alt text of 8 or more characters that is not a file name.                                             |

With a search brief, the brief checks are added, and every check above except topic placement (already among the brief checks) stays:

| Brief check             | Weight | Rule                                                                                                                          |
| ----------------------- | -----: | ----------------------------------------------------------------------------------------------------------------------------- |
| Important term coverage |     15 | The 10 terms most top pages share, weighted by how many pages use them; presence counts once.                                 |
| Terms within ranges     |      5 | No term used more than on the top pages. An empty draft earns nothing.                                                        |
| Draft depth             |     10 | At least the 25th-percentile word count of the top pages (200 when unknown).                                                  |
| Subtopics               |     30 | Each heading subtopic several top pages share has an H2 or H3 with at least 15 words in its section, sub-sections included.   |
| Related searches        |     10 | Each of the first 8 related searches has all its meaningful words in the draft. Not counted when Google shows none.           |
| Answer format           |      5 | When Google's featured answer is a list or a table, the draft has one. Paragraph answers are left to the direct answer check. |

The SERP checks (AI Overview, related searches, answer format) are "not counted" on briefs built before the editor read them, until the writer refreshes the brief.

### AI-answer checks (total 100 without a brief, 120 with one)

| Check                       | Weight | Rule                                                                                                                                                                                                                                                            |
| --------------------------- | -----: | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Direct answer               |     15 | The first prose paragraph has 15–90 words, is a statement and names the topic. Right length but no topic = 50%.                                                                                                                                                 |
| Question-led sections       |     15 | H2/H3 headings that are questions ("?" in any language, or an English question word first) with a 20–90 word paragraph right under them. Two = full.                                                                                                            |
| Explain the topic           |     10 | A sentence starting with the topic says what it is.                                                                                                                                                                                                             |
| Specific facts              |     10 | At least one sentence with a number, date or measurement per 300 words.                                                                                                                                                                                         |
| Source links                |     12 | One page on another site per 500 words (at least one).                                                                                                                                                                                                          |
| Name things clearly         |      5 | Two distinct names (a capitalised word mid-sentence, or two or more capitalised words in a row). List markers, table cells and sentence starts do not count.                                                                                                    |
| Show who wrote it           |     10 | An author is chosen for the byline.                                                                                                                                                                                                                             |
| Show freshness              |      5 | Reviewed within 12 months, in the writer's own calendar day.                                                                                                                                                                                                    |
| FAQ section                 |      3 | A section titled FAQ (also "FAQs", "Payroll FAQs", "FAQs about payroll") with an answered question, or three answered question headings instead. The server builds FAQ schema from the same titles. Google rarely shows FAQ rich results now, so this is small. |
| Scannable format            |      5 | A table, or a list of at least two items.                                                                                                                                                                                                                       |
| No filler or AI boilerplate |     10 | As in SEO.                                                                                                                                                                                                                                                      |
| Questions from the brief    |     20 | Only with a brief: each of the first 10 brief questions (the ones the panel shows) has a heading that asks the same ("How to…" matches "How do I…") and at least 15 words below it. Adds on top of question-led sections.                                       |
| AI Overview coverage        |     15 | Only with a brief that read the SERP and an AI Overview: share of the overview's phrases the draft names (all meaningful words, any order). Not counted otherwise.                                                                                              |

### Why these rules

- Google's guidance asks for helpful, people-first content and says nothing special is needed for AI features: answer first, be specific, show who wrote it and when, link sources. The checks measure those visible signals and nothing else.
- Live QA found a search description of "ok" earning full points and a perfect 24-word answer earning 0; each boundary is now pinned by a test at the exact number.
- Phrase families for filler and AI boilerplate are informed by the Wikipedia "AI Cleanup" catalogue (CC BY-SA 4.0) and claude-seo (MIT); the credit is in the source comment of `scoring-phrases.ts` only.

## Score buttons

"Next edits to review" shows a button per check. `checkActionFor` in `editor-actions.ts` is the one place that maps a check to its action: author and freshness open the Publish tab and scroll to it; the search description opens "How it looks on Google"; alt text scrolls to the first image with weak alt text; the title focuses the title field. Every other check prepares a focused AI writing task (free until the writer runs an AI action).
