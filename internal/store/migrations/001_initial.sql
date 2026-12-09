BEGIN;

CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email text NOT NULL,
    password_hash text NOT NULL,
    role text NOT NULL DEFAULT 'owner' CHECK (role IN ('owner', 'admin', 'member')),
    locale text NOT NULL DEFAULT 'en' CHECK (locale IN ('en', 'ro')),
    timezone text NOT NULL DEFAULT 'UTC',
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

CREATE TABLE auth_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    csrf_hash bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX auth_sessions_user_idx ON auth_sessions(user_id, expires_at);

CREATE TABLE security_events (
    id bigserial PRIMARY KEY,
    user_id uuid REFERENCES users(id) ON DELETE CASCADE,
    event_type text NOT NULL,
    detail text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX security_events_user_time_idx ON security_events(user_id, created_at DESC);

CREATE TABLE hosts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL,
    pseudonym text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, pseudonym)
);

CREATE TABLE collectors (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    host_id uuid NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    name text NOT NULL,
    token_prefix text NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    version text NOT NULL DEFAULT '',
    enabled boolean NOT NULL DEFAULT true,
    last_heartbeat_at timestamptz,
    last_error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    revoked_at timestamptz
);
CREATE INDEX collectors_user_idx ON collectors(user_id, created_at DESC);

CREATE TABLE projects (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    host_id uuid REFERENCES hosts(id) ON DELETE SET NULL,
    external_id text NOT NULL,
    alias text NOT NULL,
    repository_path text,
    collection_enabled boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, external_id)
);
CREATE INDEX projects_user_idx ON projects(user_id, alias);

CREATE TABLE agent_sessions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    host_id uuid REFERENCES hosts(id) ON DELETE SET NULL,
    project_id uuid REFERENCES projects(id) ON DELETE SET NULL,
    external_id text NOT NULL,
    harness text NOT NULL,
    provider text,
    model text,
    status text NOT NULL DEFAULT 'unknown' CHECK (status IN ('active', 'idle', 'completed', 'interrupted', 'unknown')),
    started_at timestamptz,
    ended_at timestamptz,
    last_event_at timestamptz,
    source text NOT NULL,
    source_version text NOT NULL DEFAULT '',
    data_quality text NOT NULL DEFAULT 'harness_reported',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, source, external_id)
);
CREATE INDEX agent_sessions_user_time_idx ON agent_sessions(user_id, last_event_at DESC NULLS LAST);
CREATE INDEX agent_sessions_user_model_idx ON agent_sessions(user_id, model);

CREATE TABLE usage_events (
    id bigserial PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id uuid REFERENCES agent_sessions(id) ON DELETE CASCADE,
    host_id uuid REFERENCES hosts(id) ON DELETE SET NULL,
    project_id uuid REFERENCES projects(id) ON DELETE SET NULL,
    observed_at timestamptz NOT NULL,
    ingested_at timestamptz NOT NULL DEFAULT now(),
    source text NOT NULL,
    source_version text NOT NULL DEFAULT '',
    collection_method text NOT NULL,
    external_event_id text NOT NULL,
    fingerprint bytea NOT NULL,
    harness text NOT NULL,
    provider text,
    model text,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    total_tokens bigint,
    request_count bigint,
    turn_count bigint,
    duration_ms bigint,
    time_to_first_token_ms bigint,
    tool_category text,
    tool_duration_ms bigint,
    error_category text,
    retry_count bigint,
    harness_cost_micros bigint,
    data_quality text NOT NULL CHECK (data_quality IN ('measured', 'provider_reported', 'harness_reported', 'calculated', 'estimated', 'manual')),
    attributes jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (pg_column_size(attributes) <= 4096),
    UNIQUE(user_id, source, external_event_id),
    UNIQUE(user_id, fingerprint)
);
CREATE INDEX usage_events_user_time_idx ON usage_events(user_id, observed_at DESC);
CREATE INDEX usage_events_analytics_idx ON usage_events(user_id, observed_at, provider, model, harness) INCLUDE (input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, reasoning_tokens);
CREATE INDEX usage_events_session_time_idx ON usage_events(session_id, observed_at);

CREATE TABLE daily_usage (
    id bigserial PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day date NOT NULL,
    host_id uuid REFERENCES hosts(id) ON DELETE CASCADE,
    project_id uuid REFERENCES projects(id) ON DELETE CASCADE,
    harness text NOT NULL,
    provider text NOT NULL DEFAULT '',
    model text NOT NULL DEFAULT '',
    source text NOT NULL,
    source_version text NOT NULL DEFAULT '',
    sessions bigint,
    prompts bigint,
    steps bigint,
    input_tokens bigint,
    output_tokens bigint,
    cache_read_tokens bigint,
    cache_write_tokens bigint,
    reasoning_tokens bigint,
    tool_calls bigint,
    tool_failures bigint,
    harness_cost_micros bigint,
    data_quality text NOT NULL DEFAULT 'harness_reported',
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT(user_id, day, source, harness, provider, model, host_id, project_id)
);
CREATE INDEX daily_usage_time_idx ON daily_usage(user_id, day DESC);

CREATE TABLE resource_samples (
    id bigserial PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    host_id uuid NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    collector_id uuid REFERENCES collectors(id) ON DELETE SET NULL,
    observed_at timestamptz NOT NULL,
    cpu_percent double precision,
    memory_used_bytes bigint,
    memory_total_bytes bigint,
    load_1 double precision,
    disk_available_bytes bigint,
    process_count integer,
    agent_cpu_percent double precision,
    agent_rss_bytes bigint,
    attribution text NOT NULL DEFAULT 'host',
    UNIQUE(host_id, observed_at)
);
CREATE INDEX resource_samples_host_time_idx ON resource_samples(host_id, observed_at DESC);

CREATE TABLE subscriptions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL,
    plan_name text NOT NULL,
    account_alias text,
    price_minor bigint NOT NULL CHECK (price_minor >= 0),
    currency char(3) NOT NULL,
    billing_cycle text NOT NULL CHECK (billing_cycle IN ('monthly', 'yearly')),
    starts_on date NOT NULL,
    renewal_on date,
    active boolean NOT NULL DEFAULT true,
    notes text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX subscriptions_user_idx ON subscriptions(user_id, active, provider);

CREATE TABLE pricing_rates (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider text NOT NULL,
    model text NOT NULL,
    effective_from date NOT NULL,
    input_micros_per_million bigint,
    output_micros_per_million bigint,
    cache_read_micros_per_million bigint,
    cache_write_micros_per_million bigint,
    reasoning_micros_per_million bigint,
    currency char(3) NOT NULL DEFAULT 'USD',
    source_url text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, provider, model, effective_from)
);

CREATE TABLE quota_snapshots (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    subscription_id uuid NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    window_type text NOT NULL,
    percent_used numeric(5,2) CHECK (percent_used >= 0 AND percent_used <= 100),
    reset_at timestamptz,
    observed_at timestamptz NOT NULL,
    notes text NOT NULL DEFAULT '',
    data_quality text NOT NULL DEFAULT 'manual'
);
CREATE INDEX quota_snapshots_subscription_time_idx ON quota_snapshots(subscription_id, observed_at DESC);

CREATE TABLE git_snapshots (
    id bigserial PRIMARY KEY,
    project_id uuid NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    observed_at timestamptz NOT NULL DEFAULT now(),
    from_at timestamptz NOT NULL,
    to_at timestamptz NOT NULL,
    commits integer NOT NULL,
    files_changed integer NOT NULL,
    lines_added bigint NOT NULL,
    lines_removed bigint NOT NULL,
    attribution text NOT NULL DEFAULT 'observed_repository_activity'
);
CREATE INDEX git_snapshots_project_time_idx ON git_snapshots(project_id, observed_at DESC);

CREATE TABLE benchmark_definitions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    slug text NOT NULL,
    title text NOT NULL,
    category text NOT NULL,
    description text NOT NULL DEFAULT '',
    fixture_reference text NOT NULL DEFAULT '',
    initial_commit text NOT NULL DEFAULT '',
    acceptance_criteria text NOT NULL DEFAULT '',
    time_budget_minutes integer CHECK (time_budget_minutes > 0),
    token_budget bigint CHECK (token_budget > 0),
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, slug, version)
);

CREATE TABLE benchmark_runs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    benchmark_id uuid NOT NULL REFERENCES benchmark_definitions(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id uuid REFERENCES agent_sessions(id) ON DELETE SET NULL,
    harness text NOT NULL,
    provider text NOT NULL DEFAULT '',
    model text NOT NULL,
    harness_version text NOT NULL DEFAULT '',
    environment jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL CHECK (status IN ('registered', 'running', 'completed', 'failed', 'cancelled')),
    started_at timestamptz,
    ended_at timestamptz,
    acceptance_total integer,
    acceptance_passed integer,
    human_interventions integer NOT NULL DEFAULT 0,
    notes text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX benchmark_runs_user_idx ON benchmark_runs(user_id, created_at DESC);

CREATE TABLE quality_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id uuid REFERENCES projects(id) ON DELETE CASCADE,
    benchmark_run_id uuid REFERENCES benchmark_runs(id) ON DELETE CASCADE,
    session_id uuid REFERENCES agent_sessions(id) ON DELETE SET NULL,
    report_type text NOT NULL,
    observed_at timestamptz NOT NULL,
    tests_total integer,
    tests_passed integer,
    tests_failed integer,
    tests_skipped integer,
    coverage_basis_points integer,
    findings integer,
    source text NOT NULL,
    fingerprint bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, fingerprint)
);

CREATE TABLE imports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source text NOT NULL,
    status text NOT NULL,
    rows_accepted integer NOT NULL DEFAULT 0,
    rows_rejected integer NOT NULL DEFAULT 0,
    error_summary text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz
);
CREATE INDEX imports_user_time_idx ON imports(user_id, created_at DESC);

CREATE TABLE notifications (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    severity text NOT NULL,
    title text NOT NULL,
    message text NOT NULL,
    read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_user_time_idx ON notifications(user_id, created_at DESC);

CREATE TABLE settings (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    retention_resource_days integer NOT NULL DEFAULT 7,
    retention_event_days integer NOT NULL DEFAULT 90,
    retention_aggregate_days integer NOT NULL DEFAULT 400,
    anonymize_projects boolean NOT NULL DEFAULT false,
    updated_at timestamptz NOT NULL DEFAULT now()
);

COMMIT;
