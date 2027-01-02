# Content Editor

The Content Editor manages project-scoped writing drafts, scores SEO and answer-readiness signals, builds optional search briefs, and can send a saved draft to a connected WordPress site.

## Code map

- `ContentEditorPage.tsx` loads drafts, tracks edits, autosaves after three idle seconds, and arranges the editor and side panel.
- `ArticleComposer.tsx` owns the title, target topics, search metadata, images, and preview.
- `visual-editor/ArticleEditor.tsx` edits Markdown with TipTap; `ArticlePreview.tsx` renders the reader view.
- `ContentEditorSidePanel.tsx` connects the score, brief, outline, AI help, and publish panels.
- Scoring is local and makes no network or paid calls. `scoring.ts` combines the checks and the caps; `scoring-config.ts` holds every threshold and weight (`SCORING_RULES`); `scoring-phrases.ts` holds the English-only phrase lists; `scoring-rules.ts` assembles the SEO and AI-answer check lists; `scoring-checks.ts` holds the individual checks; `scoring-signals.ts` holds search description, freshness, definition and FAQ; `article-document.ts` parses the Markdown once (remark with GFM, a CommonMark parser like the publisher's) into blocks, links, image alt texts and the visible text, and every check, the outline, the brief panels and the copied text check read that; `scoring-text.ts` holds the one word counter and phrase matcher; `scoring-context.ts` detects language and counts links; `scoring-caps.ts` holds the stuffing, copy and thin-draft caps. Scores are editorial signals, not ranking predictions.
- `editor-actions.ts` maps each check to its button (`checkActionFor`); `editor-dom.ts` scrolls and focuses the target; `outline.ts` lists the headings for the Outline tab.
- `article-export.tsx` builds the copied HTML, the .html page and the .md file; `ExportCards.tsx` holds the Export and My blog theme cards. The preview dialog shows the article in the saved theme inside a sandboxed frame.
- `SerpInsights.tsx` shows what Google shows for the brief's search: the AI Overview (phrases, cited pages and the passage taken from each, whether it cites the project's site), the featured answer's format, related searches and other result types. `scoring-serp-checks.ts` scores the draft against them. Backend `brief_serp.go` reads them from the brief's SERP response.
- `contentEditorApi.ts` defines the browser API calls. `WriterAssistant.tsx` and `BriefPanel.tsx` make the paid actions explicit.
- `EditPageButton.tsx` opens a page of the project's site in the editor from Site Audit issues, the AI visibility answer proof and the Pages tab of Google Search; backend `page_import.go` and `page_markdown.go`.
- Backend handlers live in `backend/internal/contenteditor/`; WordPress publishing and schema generation live in `backend/internal/sitepublish/` and `frontend/src/client/features/site-publishing/`.

## Data and routes

- Drafts and authors: `go_content_drafts`, `go_content_authors`. Blog theme CSS: `go_content_blog_themes` (one row per project).
- Shared search briefs: `go_content_brief_cache`.
- WordPress connections and publications: `go_site_connections`, `go_site_publications`.
- Draft routes: `POST /api/v1/projects/{projectId}/content/drafts/list`, `POST /api/v1/projects/{projectId}/content/drafts/{draftId}/get`, `POST /api/v1/projects/{projectId}/content/drafts/save`, `POST /api/v1/projects/{projectId}/content/drafts/import` (free; `go_content_drafts.source_url`, migration 00062), and `POST /api/v1/projects/{projectId}/content/drafts/{draftId}/delete`.
- Brief, AI, and image routes: `POST /api/v1/projects/{projectId}/content/brief`, `POST /api/v1/projects/{projectId}/content/assistant/generate`, and `POST /api/v1/projects/{projectId}/content/images/upload`.
- Blog theme routes: `POST /api/v1/projects/{projectId}/content/theme/get` and `/content/theme/save`.
- Publishing routes: `POST /api/v1/projects/{projectId}/content/drafts/{draftId}/schema-preview`, `/publish`, and `/publication/get`.

Keyword metrics and intent live in `ResearchInsights.tsx`; `evidence-scoring.test.ts` covers scoring regressions. Backend `brief_keywords.go` makes the single optional Labs request; `analysis_cache.go` stores private, coalesced full-draft reviews. Migration 00061 is required before serving review requests. Research can be partial when Labs does not support the market or the optional lookup fails.
