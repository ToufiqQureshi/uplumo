-- +goose Up
-- Google ADK session storage tables

-- Main sessions table with app-scoped state
CREATE TABLE go_adk_sessions (
    app_name text NOT NULL,
    user_id text NOT NULL,
    id text NOT NULL,
    state jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (app_name, user_id, id)
);

CREATE INDEX go_adk_sessions_updated_at ON go_adk_sessions (app_name, user_id, updated_at DESC);

-- Events table: append-only log of all events in a session
CREATE TABLE go_adk_events (
    app_name text NOT NULL,
    user_id text NOT NULL,
    session_id text NOT NULL,
    seq bigint GENERATED ALWAYS AS IDENTITY,
    id text NOT NULL,
    event jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (app_name, user_id, session_id, seq),
    FOREIGN KEY (app_name, user_id, session_id) REFERENCES go_adk_sessions(app_name, user_id, id) ON DELETE CASCADE
);

CREATE INDEX go_adk_events_lookup ON go_adk_events (app_name, user_id, session_id, seq);

-- App-level state: shared across all users and sessions for an app
CREATE TABLE go_adk_app_state (
    app_name text PRIMARY KEY,
    state jsonb NOT NULL DEFAULT '{}'
);

-- User-level state: shared across all sessions for a user within an app
CREATE TABLE go_adk_user_state (
    app_name text NOT NULL,
    user_id text NOT NULL,
    state jsonb NOT NULL DEFAULT '{}',
    PRIMARY KEY (app_name, user_id)
);

ALTER TABLE go_adk_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_adk_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_adk_app_state ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_adk_user_state ENABLE ROW LEVEL SECURITY;

-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_adk_sessions, go_adk_events, go_adk_app_state, go_adk_user_state FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS go_adk_user_state;
DROP TABLE IF EXISTS go_adk_app_state;
DROP TABLE IF EXISTS go_adk_events;
DROP TABLE IF EXISTS go_adk_sessions;
