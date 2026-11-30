-- integration-service tables. Applied into the schema the connection's search_path names.
CREATE TABLE processed_messages (
    account      TEXT        NOT NULL,
    message_id   TEXT        NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (account, message_id)
);

CREATE TABLE work_items (
    id         UUID        PRIMARY KEY,
    queue      TEXT        NOT NULL,
    key        TEXT        NOT NULL,
    status     TEXT        NOT NULL DEFAULT 'Pending',
    attempts   INTEGER     NOT NULL DEFAULT 0,
    reason     TEXT        NOT NULL DEFAULT '',
    payload    JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (queue, key)
);
