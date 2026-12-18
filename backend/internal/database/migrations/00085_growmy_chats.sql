-- +goose Up
-- GrowMy's conversations. "New chat" starts a new row; earlier chats and
-- their turns are kept for the owner to open again, never deleted.
CREATE TABLE go_growmy_chats (
    id text PRIMARY KEY,
    -- Orders chats started in the same instant.
    seq bigint GENERATED ALWAYS AS IDENTITY,
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX go_growmy_chats_project_idx ON go_growmy_chats (organization_id, project_id, seq DESC);

ALTER TABLE go_rifza_turns ADD COLUMN chat_id text REFERENCES go_growmy_chats (id) ON DELETE CASCADE;

-- Every website's existing turns become its first chat.
INSERT INTO go_growmy_chats (id, organization_id, project_id, created_at)
SELECT 'cht_' || md5(organization_id || '/' || project_id), organization_id, project_id, min(created_at)
FROM go_rifza_turns
GROUP BY organization_id, project_id;

UPDATE go_rifza_turns SET chat_id = 'cht_' || md5(organization_id || '/' || project_id);

CREATE INDEX go_rifza_turns_chat_idx ON go_rifza_turns (chat_id, created_at);

ALTER TABLE go_growmy_chats ENABLE ROW LEVEL SECURITY;

-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_growmy_chats FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
ALTER TABLE go_rifza_turns DROP COLUMN chat_id;
DROP TABLE go_growmy_chats;
