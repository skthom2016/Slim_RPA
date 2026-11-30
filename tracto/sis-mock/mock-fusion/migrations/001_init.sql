CREATE SCHEMA IF NOT EXISTS {{schema}};

CREATE TABLE IF NOT EXISTS {{schema}}.uploads (
    id           BIGSERIAL PRIMARY KEY,
    kind         TEXT        NOT NULL,
    entity       TEXT        NOT NULL,
    upload_date  DATE        NOT NULL,
    file_name    TEXT        NOT NULL DEFAULT '',
    xml          TEXT        NOT NULL,
    row_count    INTEGER     NOT NULL,
    period_start DATE,
    period_end   DATE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (kind, entity, upload_date)
);

CREATE TABLE IF NOT EXISTS {{schema}}.receipts (
    id           BIGSERIAL PRIMARY KEY,
    number       TEXT        NOT NULL UNIQUE,
    receipt_date DATE        NOT NULL,
    entity       TEXT        NOT NULL,
    customer     TEXT        NOT NULL DEFAULT '',
    amount       NUMERIC(18,2) NOT NULL,
    utr          TEXT        NOT NULL DEFAULT '',
    bank_account TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS {{schema}}.receipt_applications (
    id         BIGSERIAL PRIMARY KEY,
    receipt_id BIGINT NOT NULL REFERENCES {{schema}}.receipts(id) ON DELETE CASCADE,
    invoice    TEXT NOT NULL,
    amount     NUMERIC(18,2) NOT NULL,
    unapplied  BOOLEAN NOT NULL DEFAULT false
);
