package database

const sqliteSchema = `
CREATE TABLE users
(
    id         INTEGER PRIMARY KEY,
    username   TEXT NOT NULL,
    password   TEXT NOT NULL,
    password_stamp TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    color_theme TEXT NOT NULL DEFAULT '',
    appearance_mode TEXT NOT NULL DEFAULT '',
    UNIQUE (username)
);

CREATE TABLE passkeys
(
    id INTEGER PRIMARY KEY,
    user_id         INTEGER NOT NULL,
    credential_id   BLOB NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    credential_json TEXT NOT NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_used_at    TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);

CREATE TABLE api_key
(
    name       TEXT,
    key        TEXT PRIMARY KEY,
    scopes     TEXT []   DEFAULT '{}' NOT NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE notification
(
    id         INTEGER PRIMARY KEY,
    name       TEXT,
    type       TEXT,
    enabled    BOOLEAN,
    events     TEXT []   DEFAULT '{}' NOT NULL,
    token      TEXT,
    api_key    TEXT,
    webhook    TEXT,
    title      TEXT,
    icon       TEXT,
    host       TEXT,
    username   TEXT,
    password   TEXT,
    channel    TEXT,
    rooms      TEXT,
    targets    TEXT,
    devices    TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    quiet_routine BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE TABLE sync_data
(
    id INTEGER PRIMARY KEY,
    user_api_key TEXT UNIQUE,

    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    data BLOB NOT NULL,
    data_etag TEXT NOT NULL,
    rendered_seq INTEGER,
    raw_data BLOB,
    raw_etag TEXT,
    raw_seq INTEGER,
    raw_pending BOOLEAN NOT NULL DEFAULT FALSE,

    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);

CREATE TABLE sync_data_history
(
    id           INTEGER PRIMARY KEY,
    user_api_key TEXT NOT NULL,
    data_etag    TEXT NOT NULL,
    size         INTEGER NOT NULL,
    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    data         BLOB NOT NULL,
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);
CREATE INDEX idx_sync_data_history_key ON sync_data_history (user_api_key, id DESC);

CREATE TABLE sync_device
(
    id           INTEGER PRIMARY KEY,
    user_api_key TEXT NOT NULL,
    device_id    TEXT NOT NULL,
    device_name  TEXT NOT NULL DEFAULT '',
    last_seen    TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_event   TEXT NOT NULL DEFAULT '',
    last_status  TEXT NOT NULL DEFAULT '',
    last_message TEXT NOT NULL DEFAULT '',
    last_cursor  INTEGER NOT NULL DEFAULT 0,
    protocol     TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL DEFAULT '',
    app_name     TEXT NOT NULL DEFAULT '',
    app_version  TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (user_api_key, device_id),
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);

CREATE TABLE sync_status
(
    user_api_key   TEXT PRIMARY KEY,
    last_synced_at TIMESTAMP,
    last_event_at  TIMESTAMP,
    last_event     TEXT NOT NULL DEFAULT '',
    last_status    TEXT NOT NULL DEFAULT '',
    last_device    TEXT NOT NULL DEFAULT '',
    last_message   TEXT NOT NULL DEFAULT '',
    last_protocol  TEXT NOT NULL DEFAULT '',
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);

CREATE TABLE sync_state
(
    user_api_key TEXT PRIMARY KEY,
    seq          INTEGER NOT NULL DEFAULT 0,
    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);

CREATE TABLE sync_item
(
    user_api_key  TEXT NOT NULL,
    kind          TEXT NOT NULL,
    key           TEXT NOT NULL,
    parent_key    TEXT NOT NULL DEFAULT '',
    name          TEXT NOT NULL DEFAULT '',
    version       INTEGER NOT NULL DEFAULT 0,
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    refs          TEXT NOT NULL DEFAULT '',
    payload       BLOB NOT NULL,
    seq           INTEGER NOT NULL,
    origin_device TEXT NOT NULL DEFAULT '',
    modified_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_api_key, kind, key),
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);
CREATE INDEX idx_sync_item_seq ON sync_item (user_api_key, seq);
CREATE INDEX idx_sync_item_parent ON sync_item (user_api_key, kind, parent_key);

CREATE TABLE sync_log
(
    id             INTEGER PRIMARY KEY,
    user_api_key   TEXT NOT NULL,
    device_id      TEXT NOT NULL DEFAULT '',
    device_name    TEXT NOT NULL DEFAULT '',
    protocol       TEXT NOT NULL DEFAULT '',
    kind           TEXT NOT NULL,
    status         TEXT NOT NULL,
    message        TEXT NOT NULL DEFAULT '',
    started_at     TIMESTAMP NOT NULL,
    finished_at    TIMESTAMP NOT NULL,
    duration_ms    INTEGER NOT NULL DEFAULT 0,
    uploaded_items INTEGER NOT NULL DEFAULT 0,
    sent_items     INTEGER NOT NULL DEFAULT 0,
    bytes_received INTEGER NOT NULL DEFAULT 0,
    changes        TEXT NOT NULL DEFAULT '{}',
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);
CREATE INDEX idx_sync_log_key ON sync_log (user_api_key, id DESC);
`

var sqliteMigrations = []string{
	"",
	`
	CREATE TABLE notification
	(
		id         INTEGER PRIMARY KEY,
		name       TEXT,
		type       TEXT,
		enabled    BOOLEAN,
		events     TEXT []   DEFAULT '{}' NOT NULL,
		token      TEXT,
		api_key    TEXT,
		webhook    TEXT,
		title      TEXT,
		icon       TEXT,
		host       TEXT,
		username   TEXT,
		password   TEXT,
		channel    TEXT,
		rooms      TEXT,
		targets    TEXT,
		devices    TEXT,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);
	`,
	`
	CREATE TABLE sync_lock
	(
		id INTEGER PRIMARY KEY,
		user_api_key TEXT UNIQUE,
		acquired_by TEXT UNIQUE,
		last_sync TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		status TEXT NOT NULL DEFAULT 'unknown',
		retry_count INT NOT NULL DEFAULT 0,
		acquired_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		expires_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
	);
`,
	`
    ALTER TABLE sync_lock RENAME TO _sync_lock_old;
    CREATE TABLE sync_lock
    (
        id INTEGER PRIMARY KEY,
        user_api_key TEXT UNIQUE,
        acquired_by TEXT UNIQUE,
        last_sync TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
        status TEXT NOT NULL DEFAULT 'success',  -- Changed to 'success'
        retry_count INT NOT NULL DEFAULT 0,
        acquired_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
        expires_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
        created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
    );
    INSERT INTO sync_lock (id, user_api_key, acquired_by, last_sync, status, retry_count, acquired_at, expires_at, created_at, updated_at)
        SELECT id, user_api_key, acquired_by, last_sync, 'success', retry_count, acquired_at, expires_at, created_at, updated_at FROM _sync_lock_old;
    DROP TABLE _sync_lock_old;
    `,
	`
	ALTER TABLE sync_lock RENAME TO _sync_lock_old;

    -- Create a new sync_lock table with the acquired_by column as non-unique
    CREATE TABLE sync_lock
    (
        id INTEGER PRIMARY KEY,
        user_api_key TEXT UNIQUE,
        acquired_by TEXT,
        last_sync TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
        status TEXT NOT NULL DEFAULT 'unknown',
        retry_count INT NOT NULL DEFAULT 0,
        acquired_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
        expires_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
        created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
    );

    -- Copy data from old table to new table
    INSERT INTO sync_lock (id, user_api_key, acquired_by, last_sync, status, retry_count, acquired_at, expires_at, created_at, updated_at)
    SELECT id, user_api_key, acquired_by, last_sync, status, retry_count, acquired_at, expires_at, created_at, updated_at FROM _sync_lock_old;

    -- Drop the old table
    DROP TABLE _sync_lock_old;
`,
	`ALTER TABLE manga_sync
	ADD COLUMN device_id TEXT NOT NULL DEFAULT '';
`,
	`
    CREATE TABLE sync_data
    (
        id INTEGER PRIMARY KEY,
        user_api_key TEXT UNIQUE,

        created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
        updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

        data BLOB NOT NULL,
        data_etag TEXT NOT NULL,

        FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
    )
`,
	`
	DROP TABLE IF EXISTS manga_data;
	DROP TABLE IF EXISTS manga_sync;
	DROP TABLE IF EXISTS sync_lock;
`,
	`
	CREATE TABLE sync_data_history
	(
	    id           INTEGER PRIMARY KEY,
	    user_api_key TEXT NOT NULL,
	    data_etag    TEXT NOT NULL,
	    size         INTEGER NOT NULL,
	    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	    data         BLOB NOT NULL,
	    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
	);
	CREATE INDEX idx_sync_data_history_key ON sync_data_history (user_api_key, id DESC);

	CREATE TABLE sync_device
	(
	    id           INTEGER PRIMARY KEY,
	    user_api_key TEXT NOT NULL,
	    device_id    TEXT NOT NULL,
	    device_name  TEXT NOT NULL DEFAULT '',
	    last_seen    TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	    last_event   TEXT NOT NULL DEFAULT '',
	    last_status  TEXT NOT NULL DEFAULT '',
	    last_message TEXT NOT NULL DEFAULT '',
	    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
	    UNIQUE (user_api_key, device_id),
	    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
	);

	CREATE TABLE sync_status
	(
	    user_api_key   TEXT PRIMARY KEY,
	    last_synced_at TIMESTAMP,
	    last_event_at  TIMESTAMP,
	    last_event     TEXT NOT NULL DEFAULT '',
	    last_status    TEXT NOT NULL DEFAULT '',
	    last_device    TEXT NOT NULL DEFAULT '',
	    last_message   TEXT NOT NULL DEFAULT '',
	    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
	);
`,
	`
CREATE TABLE sync_state
(
    user_api_key TEXT PRIMARY KEY,
    seq          INTEGER NOT NULL DEFAULT 0,
    created_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);

CREATE TABLE sync_item
(
    user_api_key  TEXT NOT NULL,
    kind          TEXT NOT NULL,
    key           TEXT NOT NULL,
    parent_key    TEXT NOT NULL DEFAULT '',
    name          TEXT NOT NULL DEFAULT '',
    version       INTEGER NOT NULL DEFAULT 0,
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    refs          TEXT NOT NULL DEFAULT '',
    payload       BLOB NOT NULL,
    seq           INTEGER NOT NULL,
    origin_device TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (user_api_key, kind, key),
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);
CREATE INDEX idx_sync_item_seq ON sync_item (user_api_key, seq);
CREATE INDEX idx_sync_item_parent ON sync_item (user_api_key, kind, parent_key);

ALTER TABLE sync_device ADD COLUMN last_cursor INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sync_device ADD COLUMN protocol TEXT NOT NULL DEFAULT '';
ALTER TABLE sync_data ADD COLUMN rendered_seq INTEGER;
`,
	`
ALTER TABLE sync_data ADD COLUMN raw_data BLOB;
ALTER TABLE sync_data ADD COLUMN raw_etag TEXT;
ALTER TABLE sync_data ADD COLUMN raw_seq INTEGER;
ALTER TABLE sync_item ADD COLUMN modified_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sync_status ADD COLUMN last_protocol TEXT NOT NULL DEFAULT '';
`,
	`
ALTER TABLE sync_data ADD COLUMN raw_pending BOOLEAN NOT NULL DEFAULT FALSE;
`,
	`
UPDATE sync_item SET modified_at = modified_at / 1000 WHERE modified_at >= 100000000000;
`,
	`
ALTER TABLE users ADD COLUMN password_stamp TEXT NOT NULL DEFAULT '';
`,
	`
CREATE TABLE passkeys
(
    id INTEGER PRIMARY KEY,
    user_id         INTEGER NOT NULL,
    credential_id   BLOB NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    credential_json TEXT NOT NULL,
    created_at      TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_used_at    TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
`,
	`
ALTER TABLE sync_device ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE sync_device ADD COLUMN app_name TEXT NOT NULL DEFAULT '';
ALTER TABLE sync_device ADD COLUMN app_version TEXT NOT NULL DEFAULT '';
`,
	`
CREATE TABLE sync_log
(
    id             INTEGER PRIMARY KEY,
    user_api_key   TEXT NOT NULL,
    device_id      TEXT NOT NULL DEFAULT '',
    device_name    TEXT NOT NULL DEFAULT '',
    protocol       TEXT NOT NULL DEFAULT '',
    kind           TEXT NOT NULL,
    status         TEXT NOT NULL,
    message        TEXT NOT NULL DEFAULT '',
    started_at     TIMESTAMP NOT NULL,
    finished_at    TIMESTAMP NOT NULL,
    duration_ms    INTEGER NOT NULL DEFAULT 0,
    uploaded_items INTEGER NOT NULL DEFAULT 0,
    sent_items     INTEGER NOT NULL DEFAULT 0,
    bytes_received INTEGER NOT NULL DEFAULT 0,
    changes        TEXT NOT NULL DEFAULT '{}',
    FOREIGN KEY (user_api_key) REFERENCES api_key (key) ON DELETE CASCADE
);
CREATE INDEX idx_sync_log_key ON sync_log (user_api_key, id DESC);
`,
	`
ALTER TABLE notification ADD COLUMN quiet_routine BOOLEAN NOT NULL DEFAULT FALSE;
`,
	`
ALTER TABLE users ADD COLUMN color_theme TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN appearance_mode TEXT NOT NULL DEFAULT '';
`,
	`
UPDATE sync_data SET rendered_seq = -1 WHERE rendered_seq IS NOT NULL;
`,
}
