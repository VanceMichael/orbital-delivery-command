package store

const schema = `
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS schema_migrations (
    version INTEGER PRIMARY KEY,
    applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS customers (
    id TEXT PRIMARY KEY,
    legal_name TEXT NOT NULL,
    country_code TEXT NOT NULL CHECK(length(country_code) = 2),
    external_ref TEXT NOT NULL UNIQUE,
    active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS missions (
    id TEXT PRIMARY KEY,
    customer_id TEXT NOT NULL REFERENCES customers(id),
    name TEXT NOT NULL,
    destination_country TEXT NOT NULL,
    status TEXT NOT NULL,
    current_payload_revision_id TEXT,
    version INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_missions_customer_status ON missions(customer_id, status, updated_at);

CREATE TABLE IF NOT EXISTS compliance_cases (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL UNIQUE REFERENCES missions(id) ON DELETE RESTRICT,
    destination_country TEXT NOT NULL,
    status TEXT NOT NULL,
    reviewer_id TEXT,
    decision_reason TEXT NOT NULL DEFAULT '',
    expires_at TEXT,
    version INTEGER NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS compliance_evidence (
    id TEXT PRIMARY KEY,
    case_id TEXT NOT NULL REFERENCES compliance_cases(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    digest TEXT NOT NULL,
    submitted_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    UNIQUE(case_id, kind, digest)
);

CREATE TABLE IF NOT EXISTS payload_revisions (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL REFERENCES missions(id) ON DELETE RESTRICT,
    revision_number INTEGER NOT NULL,
    status TEXT NOT NULL,
    manifest_digest TEXT NOT NULL,
    mass_grams INTEGER NOT NULL CHECK(mass_grams > 0),
    power_milliwatts INTEGER NOT NULL CHECK(power_milliwatts > 0),
    version INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(mission_id, revision_number)
);

CREATE TABLE IF NOT EXISTS integration_windows (
    id TEXT PRIMARY KEY,
    site TEXT NOT NULL,
    bay TEXT NOT NULL,
    starts_at TEXT NOT NULL,
    ends_at TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK(capacity > 0),
    reserved INTEGER NOT NULL DEFAULT 0 CHECK(reserved >= 0),
    status TEXT NOT NULL,
    version INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_windows_site_time ON integration_windows(site, bay, starts_at, ends_at);

CREATE TABLE IF NOT EXISTS launch_resources (
    id TEXT PRIMARY KEY,
    provider TEXT NOT NULL,
    vehicle TEXT NOT NULL,
    launch_at TEXT NOT NULL,
    max_mass_grams INTEGER NOT NULL,
    max_power_milliwatts INTEGER NOT NULL,
    capacity INTEGER NOT NULL CHECK(capacity > 0),
    reserved INTEGER NOT NULL DEFAULT 0,
    version INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS resource_reservations (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL UNIQUE REFERENCES missions(id) ON DELETE RESTRICT,
    payload_revision_id TEXT NOT NULL REFERENCES payload_revisions(id),
    window_id TEXT NOT NULL REFERENCES integration_windows(id),
    launch_resource_id TEXT NOT NULL REFERENCES launch_resources(id),
    status TEXT NOT NULL,
    created_at TEXT NOT NULL,
    released_at TEXT,
    UNIQUE(window_id, mission_id),
    UNIQUE(launch_resource_id, mission_id)
);

CREATE TABLE IF NOT EXISTS delivery_milestones (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL REFERENCES missions(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    position INTEGER NOT NULL,
    status TEXT NOT NULL,
    due_at TEXT NOT NULL,
    completed_at TEXT,
    version INTEGER NOT NULL,
    UNIQUE(mission_id, code),
    UNIQUE(mission_id, position)
);

CREATE TABLE IF NOT EXISTS telemetry_acceptances (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL REFERENCES missions(id) ON DELETE RESTRICT,
    sequence_start INTEGER NOT NULL,
    sequence_end INTEGER NOT NULL,
    packet_count INTEGER NOT NULL,
    payload_digest TEXT NOT NULL,
    status TEXT NOT NULL,
    accepted_by TEXT NOT NULL DEFAULT '',
    accepted_at TEXT,
    reason TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL,
    UNIQUE(mission_id, sequence_start, sequence_end)
);

CREATE TABLE IF NOT EXISTS handover_batches (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL REFERENCES missions(id) ON DELETE RESTRICT,
    partner_code TEXT NOT NULL,
    status TEXT NOT NULL,
    expected_items INTEGER NOT NULL CHECK(expected_items > 0),
    accepted_items INTEGER NOT NULL DEFAULT 0,
    rejected_items INTEGER NOT NULL DEFAULT 0,
    version INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(mission_id, partner_code, created_at)
);

CREATE TABLE IF NOT EXISTS handover_items (
    id TEXT PRIMARY KEY,
    batch_id TEXT NOT NULL REFERENCES handover_batches(id) ON DELETE CASCADE,
    external_ref TEXT NOT NULL,
    kind TEXT NOT NULL,
    digest TEXT NOT NULL,
    status TEXT NOT NULL,
    rejection_reason TEXT NOT NULL DEFAULT '',
    accepted_at TEXT,
    version INTEGER NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(batch_id, external_ref)
);
CREATE INDEX IF NOT EXISTS idx_handover_batch_status ON handover_batches(mission_id, status, updated_at);
CREATE INDEX IF NOT EXISTS idx_handover_item_status ON handover_items(batch_id, status, external_ref);

CREATE TABLE IF NOT EXISTS incidents (
    id TEXT PRIMARY KEY,
    mission_id TEXT NOT NULL REFERENCES missions(id) ON DELETE RESTRICT,
    severity TEXT NOT NULL,
    status TEXT NOT NULL,
    summary TEXT NOT NULL,
    owner_id TEXT NOT NULL DEFAULT '',
    resolution TEXT NOT NULL DEFAULT '',
    opened_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    version INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_incidents_mission_status ON incidents(mission_id, status, severity);

CREATE TABLE IF NOT EXISTS audit_events (
    id TEXT PRIMARY KEY,
    actor_id TEXT NOT NULL,
    request_id TEXT NOT NULL,
    action TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_id TEXT NOT NULL,
    result TEXT NOT NULL,
    details BLOB NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_object_time ON audit_events(object_type, object_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_actor_time ON audit_events(actor_id, created_at DESC);

CREATE TABLE IF NOT EXISTS jobs (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    object_id TEXT NOT NULL,
    payload BLOB NOT NULL,
    status TEXT NOT NULL,
    attempts INTEGER NOT NULL,
    max_attempts INTEGER NOT NULL,
    available_at TEXT NOT NULL,
    lease_owner TEXT NOT NULL DEFAULT '',
    lease_until TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_jobs_poll ON jobs(status, available_at, lease_until);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    scope TEXT NOT NULL,
    key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    response_code INTEGER,
    response_body BLOB,
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    PRIMARY KEY(scope, key)
);

CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL,
    active INTEGER NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_expiry ON sessions(user_id, expires_at, revoked_at);
`
