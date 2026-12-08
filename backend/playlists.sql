CREATE TABLE IF NOT EXISTS playlists (
    id text PRIMARY KEY,
    owner_id text NOT NULL,
    name text NOT NULL,
    description text NOT NULL DEFAULT '',
    tracks jsonb NOT NULL DEFAULT '[]',
    revision bigint NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS playlists_owner_updated_idx
    ON playlists (owner_id, updated_at DESC);
