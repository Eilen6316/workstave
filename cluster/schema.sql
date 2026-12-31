CREATE TABLE IF NOT EXISTS workstave_jobs (
    tenant text NOT NULL,
    run_id text NOT NULL,
    work_id text NOT NULL,
    task_id text NOT NULL,
    harness text NOT NULL,
    payload bytea NOT NULL,
    state text NOT NULL CHECK(state IN ('queued','leased','started','finished','unknown')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    owner_until timestamptz NOT NULL,
    worker text,
    epoch bigint NOT NULL DEFAULT 0,
    lease_until timestamptz,
    native_id text NOT NULL DEFAULT '',
    result bytea,
    PRIMARY KEY (tenant,run_id)
);
CREATE INDEX IF NOT EXISTS workstave_pending ON workstave_jobs(tenant,harness,created_at)
    WHERE state IN ('queued','leased');
CREATE INDEX IF NOT EXISTS workstave_expiring ON workstave_jobs(tenant,owner_until,lease_until)
    WHERE state NOT IN ('finished','unknown');
CREATE UNIQUE INDEX IF NOT EXISTS workstave_active_task ON workstave_jobs(tenant,work_id,task_id)
    WHERE state IN ('queued','leased','started');

CREATE TABLE IF NOT EXISTS workstave_slots (
    tenant text NOT NULL,
    worker text NOT NULL,
    harness text NOT NULL,
    instance text NOT NULL,
    until_at timestamptz NOT NULL,
    PRIMARY KEY (tenant,worker)
);

CREATE TABLE IF NOT EXISTS workstave_effects (
    tenant text NOT NULL,
    work_id text NOT NULL,
    task_id text NOT NULL,
    operation text NOT NULL,
    intent text NOT NULL,
    run_id text NOT NULL,
    receipt text,
    PRIMARY KEY (tenant,work_id,task_id,operation),
    FOREIGN KEY (tenant,run_id) REFERENCES workstave_jobs ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS workstave_checkpoints (
    tenant text NOT NULL,
    run_id text NOT NULL,
    sequence bigint NOT NULL CHECK (sequence>0),
    revision text NOT NULL,
    progress bytea NOT NULL,
    PRIMARY KEY(tenant,run_id,sequence),
    FOREIGN KEY (tenant,run_id) REFERENCES workstave_jobs ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS workstave_limits (
    tenant text PRIMARY KEY,
    policy bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS workstave_budget (
    tenant text NOT NULL,
    run_id text NOT NULL,
    tokens bigint NOT NULL DEFAULT 0,
    cost_micros bigint NOT NULL DEFAULT 0,
    tools bigint NOT NULL DEFAULT 0,
    PRIMARY KEY(tenant,run_id),
    FOREIGN KEY(tenant,run_id) REFERENCES workstave_jobs ON DELETE CASCADE
);
