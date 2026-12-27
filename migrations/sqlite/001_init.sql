CREATE TABLE IF NOT EXISTS venues (
    id          TEXT PRIMARY KEY,
    slug        TEXT UNIQUE NOT NULL,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    address     TEXT NOT NULL DEFAULT '',
    lat         REAL,
    lng         REAL,
    published   INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS floors (
    id            TEXT PRIMARY KEY,
    venue_id      TEXT NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    level_number  INTEGER NOT NULL,
    label         TEXT NOT NULL,
    image_key     TEXT NOT NULL,
    width_px      INTEGER NOT NULL,
    height_px     INTEGER NOT NULL,
    created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    UNIQUE (venue_id, level_number)
);

CREATE TABLE IF NOT EXISTS processing_jobs (
    id           TEXT PRIMARY KEY,
    venue_id     TEXT NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    floor_id     TEXT REFERENCES floors(id) ON DELETE SET NULL,
    job_type     TEXT NOT NULL, -- IMAGE_SCAN | VIDEO_SCAN
    input_key    TEXT NOT NULL,
    status       TEXT NOT NULL DEFAULT 'PENDING', -- PENDING | PROCESSING | READY_FOR_REVIEW | FAILED
    detected_gps TEXT,
    raw_ai_json  TEXT,
    error_msg    TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS spots (
    id              TEXT PRIMARY KEY,
    venue_id        TEXT NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    floor_id        TEXT REFERENCES floors(id) ON DELETE SET NULL,
    job_id          TEXT REFERENCES processing_jobs(id) ON DELETE SET NULL,
    name            TEXT NOT NULL,
    category        TEXT NOT NULL DEFAULT 'general',
    details         TEXT NOT NULL DEFAULT '',
    spatial_clues   TEXT NOT NULL DEFAULT '',
    visible_signage TEXT NOT NULL DEFAULT '',
    floor_hint      TEXT NOT NULL DEFAULT '',
    x_norm          REAL,
    y_norm          REAL,
    video_key       TEXT NOT NULL DEFAULT '',
    video_start_sec INTEGER NOT NULL DEFAULT 0,
    video_end_sec   INTEGER NOT NULL DEFAULT 0,
    thumbnail_key   TEXT NOT NULL DEFAULT '',
    is_entrance     INTEGER NOT NULL DEFAULT 0,
    verified        INTEGER NOT NULL DEFAULT 0,
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
);

CREATE TABLE IF NOT EXISTS connectors (
    id             TEXT PRIMARY KEY,
    venue_id       TEXT NOT NULL REFERENCES venues(id) ON DELETE CASCADE,
    shaft_code     TEXT NOT NULL,
    connector_type TEXT NOT NULL -- elevator | stairs | escalator
);

CREATE TABLE IF NOT EXISTS connector_nodes (
    id           TEXT PRIMARY KEY,
    connector_id TEXT NOT NULL REFERENCES connectors(id) ON DELETE CASCADE,
    floor_id     TEXT NOT NULL REFERENCES floors(id) ON DELETE CASCADE,
    x_norm       REAL NOT NULL,
    y_norm       REAL NOT NULL,
    UNIQUE (connector_id, floor_id)
);

CREATE INDEX IF NOT EXISTS idx_floors_venue ON floors(venue_id, level_number);
CREATE INDEX IF NOT EXISTS idx_spots_venue_floor ON spots(venue_id, floor_id);
CREATE INDEX IF NOT EXISTS idx_jobs_status ON processing_jobs(status, created_at);
