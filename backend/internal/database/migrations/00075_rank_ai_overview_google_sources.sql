-- +goose Up
-- AI Overview sources on Google's own hosts (google.com/goto redirects, Maps
-- cards) hide the cited site, so overviews stored with them before this
-- release may say "not cited" when the site was cited. Their citation is
-- unknown: clear it so the screen says "sources not readable".
UPDATE go_rank_snapshots
SET ai_overview = NULL
WHERE ai_overview IS NOT NULL
  AND (ai_overview ->> 'cited')::boolean IS NOT TRUE
  AND EXISTS (
      SELECT 1 FROM jsonb_array_elements(ai_overview -> 'sources') AS src
      WHERE src ->> 'url' ~* '^https?://(www\.)?google\.'
  );

-- +goose Down
SELECT 1;
