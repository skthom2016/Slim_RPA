-- The invoice service's runs. Mail credentials are never stored here.

CREATE TABLE runs (
    id               TEXT PRIMARY KEY,
    config_path      TEXT NOT NULL,
    work_folder      TEXT NOT NULL,
    run_folder       TEXT NOT NULL,
    started_at       TIMESTAMPTZ NOT NULL,
    finished_at      TIMESTAMPTZ,
    phase            TEXT NOT NULL,
    state            TEXT NOT NULL,          -- Running, AwaitingApproval, Completed, Failed
    message          TEXT NOT NULL DEFAULT '',
    current_batch_id TEXT NOT NULL DEFAULT '',
    batch_restarts   INTEGER NOT NULL DEFAULT 0,
    docs_retried     BOOLEAN NOT NULL DEFAULT FALSE,
    decided_at       TIMESTAMPTZ,
    settings         JSONB NOT NULL,         -- the Settings sheet as read
    mapping          JSONB NOT NULL,         -- the Customer_Mapping sheet as read
    summary          JSONB
);

CREATE TABLE run_reports (
    run_id        TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    sheet_row     INTEGER NOT NULL,
    company_code  TEXT NOT NULL,
    customer_code TEXT NOT NULL,
    billing_from  TEXT NOT NULL,
    billing_to    TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT '',
    list_path     TEXT NOT NULL DEFAULT '',
    invoice_count INTEGER NOT NULL DEFAULT 0,
    error         TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (run_id, sheet_row)
);

CREATE TABLE invoices (
    run_id          TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    invoice         TEXT NOT NULL,
    company_code    TEXT NOT NULL,
    customer_code   TEXT NOT NULL,
    client          TEXT NOT NULL DEFAULT '',
    sheet_row       INTEGER NOT NULL DEFAULT 0,
    status          TEXT NOT NULL,
    failed_activity TEXT NOT NULL DEFAULT '',
    error           TEXT NOT NULL DEFAULT '',
    error_at        TIMESTAMPTZ,
    attempts        INTEGER NOT NULL DEFAULT 0,
    timesheet_path  TEXT NOT NULL DEFAULT '',
    annexure_path   TEXT NOT NULL DEFAULT '',
    draft_path      TEXT NOT NULL DEFAULT '',
    final_path      TEXT NOT NULL DEFAULT '',
    package_folder  TEXT NOT NULL DEFAULT '',
    merged_path     TEXT NOT NULL DEFAULT '',
    page_count      INTEGER NOT NULL DEFAULT 0,
    size_bytes      BIGINT NOT NULL DEFAULT 0,
    decision        TEXT NOT NULL DEFAULT '', -- Approved, Rejected
    decided_at      TIMESTAMPTZ,
    mail_to         TEXT NOT NULL DEFAULT '',
    mail_status     TEXT NOT NULL DEFAULT '',
    mail_error      TEXT NOT NULL DEFAULT '',
    mail_sent_at    TIMESTAMPTZ,
    archive_path    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (run_id, invoice)
);

CREATE TABLE exceptions (
    id       BIGSERIAL PRIMARY KEY,
    run_id   TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    invoice  TEXT NOT NULL DEFAULT '',   -- blank for a report-level exception
    activity TEXT NOT NULL,
    error    TEXT NOT NULL,
    at       TIMESTAMPTZ NOT NULL
);

CREATE INDEX exceptions_run ON exceptions(run_id, id);
