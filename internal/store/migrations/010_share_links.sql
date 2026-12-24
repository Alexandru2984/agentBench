-- Public, revocable summary links. Only a hash of the token is stored.
CREATE TABLE share_links (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title text NOT NULL,
    token_hash bytea NOT NULL UNIQUE,
    token_prefix text NOT NULL,
    range_days integer NOT NULL CHECK (range_days BETWEEN 7 AND 365),
    show_models boolean NOT NULL DEFAULT false,
    show_cost boolean NOT NULL DEFAULT false,
    expires_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX share_links_user_idx ON share_links(user_id, created_at DESC);
