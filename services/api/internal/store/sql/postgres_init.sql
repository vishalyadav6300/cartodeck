CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS venues (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        TEXT UNIQUE NOT NULL,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    lat         DOUBLE PRECISION,
    lng         DOUBLE PRECISION,
    published   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS floors (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    venue_id      UUID NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    level_number  INTEGER NOT NULL,
    label         TEXT NOT NULL,
    image_key     TEXT NOT NULL,
    width_px      INTEGER NOT NULL,
    height_px     INTEGER NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (venue_id, level_number)
);

CREATE TABLE IF NOT EXISTS processing_jobs (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    venue_id     UUID NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    floor_id     UUID REFERENCES floors(id) ON DELETE SET NULL,
    job_type     TEXT NOT NULL,
    input_key    TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'PENDING',
    detected_gps TEXT NOT NULL DEFAULT '',
    raw_ai_json  TEXT NOT NULL DEFAULT '',
    error_msg    TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS spots (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    venue_id        UUID NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    floor_id        UUID REFERENCES floors(id) ON DELETE SET NULL,
    job_id          UUID REFERENCES processing_jobs(id) ON DELETE SET NULL,
    name            TEXT NOT NULL,
    category        TEXT NOT NULL DEFAULT 'general',
    details         TEXT NOT NULL DEFAULT '',
    spatial_clues   TEXT NOT NULL DEFAULT '',
    visible_signage TEXT NOT NULL DEFAULT '',
    floor_hint      TEXT NOT NULL DEFAULT '',
    x_norm          DOUBLE PRECISION,
    y_norm          DOUBLE PRECISION,
    video_key       TEXT NOT NULL DEFAULT '',
    video_start_sec INTEGER NOT NULL DEFAULT 0,
    video_end_sec   INTEGER NOT NULL DEFAULT 0,
    thumbnail_key   TEXT NOT NULL DEFAULT '',
    is_entrance     BOOLEAN NOT NULL DEFAULT FALSE,
    verified        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS connectors (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    venue_id       UUID NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    shaft_code     TEXT NOT NULL,
    connector_type TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS connector_nodes (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    connector_id UUID NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
    floor_id     UUID NOT NULL REFERENCES floors(id) ON DELETE CASCADE,
    x_norm       DOUBLE PRECISION NOT NULL,
    y_norm       DOUBLE PRECISION NOT NULL,
    UNIQUE (connector_id, floor_id)
);

CREATE INDEX IF NOT EXISTS idx_floors_venue ON floors(venue_id, level_number);
CREATE INDEX IF NOT EXISTS idx_spots_venue_floor ON spots(venue_id, floor_id);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON processing_jobs(status, created_at);
