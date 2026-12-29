// Package store persists Work state, Conversations, Mailbox messages, Main Runs, logical
// sessions, per-work dispatch pause, native bindings and Runs.
// It holds data only; it makes no scheduling or recovery decisions.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	_ "modernc.org/sqlite"
)

// schema is applied on every Open; every statement is idempotent.
// native_id is nullable because Codex returns its thread id only after creation.
// runs.outcome is NULL until a terminal event was observed; an unobserved end is recorded
// explicitly as 'unknown', never left NULL by a finished run.
const schema = `
CREATE TABLE IF NOT EXISTS sessions (
	id         TEXT PRIMARY KEY,
	work_id    TEXT NOT NULL,
	role       TEXT NOT NULL CHECK (role IN ('main','worker')),
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS works (
	id              TEXT PRIMARY KEY,
	main_session_id TEXT NOT NULL UNIQUE REFERENCES sessions(id),
	main_harness    TEXT NOT NULL DEFAULT 'codex' CHECK (length(trim(main_harness)) > 0),
	main_model      TEXT NOT NULL DEFAULT '',
	worker_harnesses TEXT NOT NULL DEFAULT '',
	delegation_mode TEXT NOT NULL DEFAULT 'auto' CHECK (delegation_mode IN ('auto','manual')),
	max_concurrent_workers INTEGER NOT NULL DEFAULT 0,
	working_dir     TEXT NOT NULL DEFAULT '',
	revision        INTEGER NOT NULL DEFAULT 0,
	controller_epoch INTEGER NOT NULL DEFAULT 1,
	created_at      INTEGER NOT NULL,
	archived_at     INTEGER
);
CREATE TABLE IF NOT EXISTS work_pause (
	work_id TEXT PRIMARY KEY,
	paused  INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0,1))
);
CREATE TABLE IF NOT EXISTS conversations (
	id          TEXT PRIMARY KEY,
	work_id     TEXT NOT NULL REFERENCES works(id),
	title       TEXT NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	archived_at INTEGER
);
CREATE TABLE IF NOT EXISTS messages (
	id              TEXT PRIMARY KEY,
	work_id         TEXT NOT NULL REFERENCES works(id),
	conversation_id TEXT NOT NULL REFERENCES conversations(id),
	role            TEXT NOT NULL CHECK (role IN ('user','assistant')),
	source_kind     TEXT NOT NULL DEFAULT 'user',
	body            TEXT NOT NULL,
	reply_to        TEXT REFERENCES messages(id),
	created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS messages_by_conversation ON messages(conversation_id, created_at, id);
CREATE TABLE IF NOT EXISTS message_fact_proposals (
	message_id TEXT NOT NULL REFERENCES messages(id),
	kind       TEXT NOT NULL CHECK (kind IN ('requirement','decision')),
	fact_key   TEXT NOT NULL,
	value      TEXT NOT NULL,
	status     TEXT NOT NULL CHECK (status IN ('confirmed','candidate')),
	PRIMARY KEY (message_id, kind, fact_key)
);
CREATE TABLE IF NOT EXISTS mailbox (
	sequence       INTEGER PRIMARY KEY AUTOINCREMENT,
	work_id        TEXT NOT NULL REFERENCES works(id),
	conversation_id TEXT NOT NULL REFERENCES conversations(id),
	message_id     TEXT NOT NULL UNIQUE REFERENCES messages(id),
	op_id          TEXT NOT NULL DEFAULT '',
	harness        TEXT NOT NULL CHECK (length(trim(harness)) > 0),
	harness_experiment INTEGER NOT NULL DEFAULT 0 CHECK (harness_experiment IN (0,1)),
	state          TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','processing','completed','unknown')),
	result         TEXT CHECK (result IN ('completed','failed','unknown')),
	result_detail  TEXT,
	accepted_at    INTEGER NOT NULL,
	started_at     INTEGER,
	finished_at    INTEGER
);
CREATE INDEX IF NOT EXISTS pending_mailbox_by_work ON mailbox(work_id, state, sequence);
CREATE TABLE IF NOT EXISTS native_bindings (
	id          INTEGER PRIMARY KEY AUTOINCREMENT,
	session_id  TEXT NOT NULL REFERENCES sessions(id),
	harness     TEXT NOT NULL,
	native_id   TEXT,
	cwd         TEXT NOT NULL,
	native_path TEXT,
	active      INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0,1)),
	created_at  INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS one_active_binding ON native_bindings(session_id) WHERE active = 1;
CREATE TABLE IF NOT EXISTS runs (
	id         TEXT PRIMARY KEY,
	session_id TEXT NOT NULL REFERENCES sessions(id),
	binding_id INTEGER REFERENCES native_bindings(id),
	op_id      TEXT NOT NULL UNIQUE,
	started_at INTEGER NOT NULL,
	ended_at   INTEGER,
	outcome    TEXT CHECK (outcome IN ('completed','failed','unknown')),
	intent_hash TEXT NOT NULL DEFAULT '',
	process_id INTEGER,
	process_start_time TEXT,
	usage_reported INTEGER NOT NULL DEFAULT 0 CHECK (usage_reported IN (0,1)),
	input_tokens INTEGER,
	output_tokens INTEGER,
	cache_read_tokens INTEGER,
	cache_write_tokens INTEGER,
	cost_usd REAL,
	model TEXT,
	reconciled_at INTEGER
);
CREATE TABLE IF NOT EXISTS main_runs (
	run_id            TEXT PRIMARY KEY REFERENCES runs(id),
	work_id           TEXT NOT NULL REFERENCES works(id),
	conversation_id   TEXT NOT NULL REFERENCES conversations(id),
	mailbox_sequence  INTEGER NOT NULL UNIQUE REFERENCES mailbox(sequence),
	source_message_id TEXT NOT NULL UNIQUE REFERENCES messages(id),
	input_snapshot    TEXT NOT NULL,
	context_revision  INTEGER NOT NULL,
	controller_epoch  INTEGER NOT NULL,
	output_message_id TEXT REFERENCES messages(id),
	started_at        INTEGER NOT NULL,
	ended_at          INTEGER
);
CREATE TABLE IF NOT EXISTS main_run_fact_refs (
	run_id            TEXT NOT NULL REFERENCES main_runs(run_id),
	kind              TEXT NOT NULL,
	key               TEXT NOT NULL,
	revision          INTEGER NOT NULL,
	source_message_id TEXT NOT NULL,
	PRIMARY KEY (run_id, kind, key, revision)
);
CREATE TABLE IF NOT EXISTS work_facts (
	work_id           TEXT NOT NULL REFERENCES works(id),
	kind              TEXT NOT NULL CHECK (kind IN ('requirement','decision')),
	fact_key          TEXT NOT NULL,
	revision          INTEGER NOT NULL,
	value             TEXT NOT NULL,
	status            TEXT NOT NULL CHECK (status IN ('confirmed','candidate','superseded')),
	source_message_id TEXT NOT NULL REFERENCES messages(id),
	confirmation_basis TEXT NOT NULL DEFAULT 'legacy',
	created_at        INTEGER NOT NULL,
	PRIMARY KEY (work_id, kind, fact_key, revision)
);
CREATE INDEX IF NOT EXISTS current_work_facts ON work_facts(work_id, status, kind, fact_key, revision);
CREATE TABLE IF NOT EXISTS work_events (
	cursor          INTEGER PRIMARY KEY AUTOINCREMENT,
	work_id         TEXT NOT NULL REFERENCES works(id),
	conversation_id TEXT NOT NULL DEFAULT '',
	task_id         TEXT NOT NULL DEFAULT '',
	run_id          TEXT NOT NULL DEFAULT '',
	event_type      TEXT NOT NULL,
	payload         TEXT NOT NULL DEFAULT '{}',
	created_at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS work_events_by_work ON work_events(work_id, cursor);
CREATE TABLE IF NOT EXISTS tasks (
	id                  TEXT PRIMARY KEY,
	work_id             TEXT NOT NULL REFERENCES works(id),
	op_id               TEXT NOT NULL UNIQUE,
	intent_hash         TEXT NOT NULL,
	title               TEXT NOT NULL,
	goal                TEXT NOT NULL,
	acceptance_criteria TEXT NOT NULL DEFAULT '',
	harness             TEXT NOT NULL CHECK (length(trim(harness)) > 0),
	model               TEXT NOT NULL DEFAULT '',
	working_dir         TEXT NOT NULL DEFAULT '',
	worktree_path       TEXT NOT NULL DEFAULT '',
	worktree_branch     TEXT NOT NULL DEFAULT '',
	worker_session_id   TEXT NOT NULL UNIQUE REFERENCES sessions(id),
	current_run_id      TEXT REFERENCES runs(id),
	state               TEXT NOT NULL CHECK (state IN ('pending','waiting_deps','running','pending_acceptance','completed','failed','cancelled','needs_reconciliation')),
	needs_revalidation  INTEGER NOT NULL DEFAULT 0 CHECK (needs_revalidation IN (0,1)),
	cancel_requested    INTEGER NOT NULL DEFAULT 0 CHECK (cancel_requested IN (0,1)),
	approval_pending    INTEGER NOT NULL DEFAULT 0 CHECK (approval_pending IN (0,1)),
	controller_epoch    INTEGER NOT NULL,
	source_message_id   TEXT NOT NULL DEFAULT '',
	result_summary      TEXT NOT NULL DEFAULT '',
	created_at          INTEGER NOT NULL,
	updated_at          INTEGER NOT NULL,
	completed_at        INTEGER
);
CREATE INDEX IF NOT EXISTS tasks_by_work ON tasks(work_id, state, created_at, id);
CREATE TABLE IF NOT EXISTS task_dependencies (
	task_id            TEXT NOT NULL REFERENCES tasks(id),
	depends_on_task_id TEXT NOT NULL REFERENCES tasks(id),
	PRIMARY KEY (task_id, depends_on_task_id),
	CHECK (task_id != depends_on_task_id)
);
CREATE TABLE IF NOT EXISTS task_input_refs (
	task_id       TEXT NOT NULL REFERENCES tasks(id),
	kind          TEXT NOT NULL CHECK (kind IN ('requirement','decision')),
	fact_key      TEXT NOT NULL,
	fact_revision INTEGER NOT NULL,
	PRIMARY KEY (task_id, kind, fact_key)
);
CREATE TABLE IF NOT EXISTS task_runs (
	run_id      TEXT PRIMARY KEY REFERENCES runs(id),
	task_id     TEXT NOT NULL REFERENCES tasks(id),
	attempt     INTEGER NOT NULL,
	output_text TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS task_runs_by_task ON task_runs(task_id, attempt);
CREATE TABLE IF NOT EXISTS task_artifacts (
	id         TEXT PRIMARY KEY,
	task_id    TEXT NOT NULL REFERENCES tasks(id),
	run_id     TEXT NOT NULL REFERENCES runs(id),
	kind       TEXT NOT NULL CHECK (kind IN ('file','git_commit','external','log')),
	location   TEXT NOT NULL,
	version    TEXT NOT NULL,
	retention  TEXT NOT NULL DEFAULT 'workspace',
	verified   INTEGER NOT NULL DEFAULT 0 CHECK (verified IN (0,1)),
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS task_artifacts_by_task ON task_artifacts(task_id, created_at, id);
`

// DB is an open store.
type DB struct {
	sql    *sql.DB
	path   string
	custom []string
}

// Dir returns the directory containing the SQLite database file, or an empty string for
// in-memory databases.
func (d *DB) Dir() string {
	if d == nil || d.path == "" || d.path == ":memory:" || strings.HasPrefix(d.path, "file::memory:") {
		return ""
	}
	return filepath.Dir(d.path)
}

// schemaVersion is stored in PRAGMA user_version. Open refuses a database whose version is
// newer than this, so an older binary never writes into a schema it does not understand.
// Databases created before versioning have user_version 0 and are stamped on first open.
const schemaVersion = 17

var harnessName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// CustomHarnesses returns a copy of the additional identifiers for this owner.
func (d *DB) CustomHarnesses() []string { return slices.Clone(d.custom) }

func (d *DB) supportsHarness(name string) bool {
	return IsSupportedHarness(name) || slices.Contains(d.custom, name)
}

// IsSupportedHarness recognizes the built-in execution adapters.
func IsSupportedHarness(name string) bool {
	switch name {
	case "codex", "claude-code", "pi":
		return true
	default:
		return false
	}
}

// Open opens or creates the database at path and applies the schema. Every connection runs
// with synchronous=FULL so a committed record survives a power loss, not only a process crash.
func Open(ctx context.Context, path string, additional ...string) (*DB, error) {
	custom := slices.Clone(additional)
	slices.Sort(custom)
	for i, name := range custom {
		if !harnessName.MatchString(name) || IsSupportedHarness(name) || (i > 0 && custom[i-1] == name) {
			return nil, fmt.Errorf("store: invalid or duplicate custom harness %q", name)
		}
	}
	dsn := "file:" + path + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open %q: %w", path, err)
	}
	if err := checkVersion(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: apply schema: %w", err)
	}
	if err := migrateDispatch(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateWorkPause(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateIdentityAndResults(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateMainFactRefs(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateRunProcess(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateHarnessChecks(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateRunUsage(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := migrateModels(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion)); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: stamp schema version: %w", err)
	}
	return &DB{sql: db, path: path, custom: custom}, nil
}

// OpenControl opens an existing current-schema database for a short control or message
// acceptance transaction while the Runtime owner holds the state-directory lock. It performs no
// schema changes.
func OpenControl(ctx context.Context, path string) (*DB, error) {
	dsn := "file:" + path + "?mode=rw&_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open control connection %q: %w", path, err)
	}
	closeOnError := func(err error) (*DB, error) {
		_ = db.Close()
		return nil, err
	}
	var v int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		return closeOnError(fmt.Errorf("store: read control schema version: %w", err))
	}
	if v != schemaVersion {
		return closeOnError(fmt.Errorf("store: control connection requires schema version %d, got %d", schemaVersion, v))
	}
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('work_pause') WHERE name = 'paused'`).Scan(&n); err != nil {
		return closeOnError(fmt.Errorf("store: inspect control pause state: %w", err))
	}
	if n != 1 {
		return closeOnError(fmt.Errorf("store: control pause state is unavailable"))
	}
	return &DB{sql: db, path: path}, nil
}

// checkVersion refuses a database written by a newer schema before anything is changed.
func checkVersion(ctx context.Context, db *sql.DB) error {
	var v int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if v > schemaVersion {
		return fmt.Errorf("store: database schema version %d is newer than the supported version %d", v, schemaVersion)
	}
	return nil
}

// Close releases the database handle.
func (d *DB) Close() error { return d.sql.Close() }
