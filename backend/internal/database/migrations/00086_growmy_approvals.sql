-- +goose Up
-- A GrowMy answer can wait for the owner's yes before it buys live data:
-- the turn is 'waiting', approval says what it wants to buy and its most
-- credits, and steps counts the model calls already made, so the answer's
-- six-step limit holds across the wait.
ALTER TABLE go_rifza_turns DROP CONSTRAINT go_rifza_turns_status_check;
ALTER TABLE go_rifza_turns ADD CONSTRAINT go_rifza_turns_status_check
    CHECK (status IN ('running', 'waiting', 'done', 'failed'));
ALTER TABLE go_rifza_turns ADD COLUMN approval jsonb;
ALTER TABLE go_rifza_turns ADD COLUMN steps integer NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE go_rifza_turns DROP COLUMN steps;
ALTER TABLE go_rifza_turns DROP COLUMN approval;
ALTER TABLE go_rifza_turns DROP CONSTRAINT go_rifza_turns_status_check;
ALTER TABLE go_rifza_turns ADD CONSTRAINT go_rifza_turns_status_check
    CHECK (status IN ('running', 'done', 'failed'));
