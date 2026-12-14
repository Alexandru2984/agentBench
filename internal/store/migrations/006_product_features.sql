-- Product features: session metadata, budget guardrails, session annotations and saved views.

ALTER TABLE auth_sessions
    ADD COLUMN IF NOT EXISTS user_agent text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ip_prefix text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS budget_rules (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    metric text NOT NULL CHECK (metric IN ('daily_tokens', 'monthly_tokens', 'daily_cost_micros', 'monthly_cost_micros', 'daily_errors')),
    threshold bigint NOT NULL CHECK (threshold > 0),
    harness text NOT NULL DEFAULT '',
    provider text NOT NULL DEFAULT '',
    model text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS budget_rules_user_idx ON budget_rules(user_id, enabled, created_at DESC);

CREATE TABLE IF NOT EXISTS session_annotations (
    session_id uuid PRIMARY KEY REFERENCES agent_sessions(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    starred boolean NOT NULL DEFAULT false,
    tags text[] NOT NULL DEFAULT '{}',
    note text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS session_annotations_user_starred_idx ON session_annotations(user_id, starred) WHERE starred = true;

CREATE TABLE IF NOT EXISTS saved_views (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    route text NOT NULL DEFAULT '/',
    filters jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, name)
);

CREATE INDEX IF NOT EXISTS saved_views_user_idx ON saved_views(user_id, created_at DESC);
