-- +goose Up
-- pages_total held the page limit the customer picked (50 by default) even
-- after the crawl found fewer pages, and the free plan's audit allowance adds
-- pages_total up. A 10-page site used 50 pages of allowance per audit. A
-- finished audit now keeps what it actually used; give back what the older
-- finished audits over-counted.
ALTER TABLE go_audits ADD COLUMN crawl_complete boolean;

UPDATE go_audits
SET pages_total = pages_crawled,
    lighthouse_total = lighthouse_completed + lighthouse_failed
WHERE status <> 'running'
  AND (pages_total <> pages_crawled OR lighthouse_total <> lighthouse_completed + lighthouse_failed);

-- +goose Down
ALTER TABLE go_audits DROP COLUMN crawl_complete;
