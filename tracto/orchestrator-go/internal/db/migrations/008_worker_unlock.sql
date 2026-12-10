-- Unlocking a locked machine for desktop work.
--
-- Per-worker settings: whether to unlock, the Windows account to sign in with, the secret that
-- holds its password, how long a job may wait for the unlock, and how many failed unlocks are
-- allowed before further attempts stop until an administrator resets them.
ALTER TABLE WorkerRecords ADD COLUMN UnlockEnabled      BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE WorkerRecords ADD COLUMN UnlockUsername     TEXT    NOT NULL DEFAULT '';
ALTER TABLE WorkerRecords ADD COLUMN UnlockSecret       TEXT    NOT NULL DEFAULT '';
ALTER TABLE WorkerRecords ADD COLUMN UnlockWaitSeconds  INTEGER NOT NULL DEFAULT 120;
ALTER TABLE WorkerRecords ADD COLUMN UnlockMaxFailures  INTEGER NOT NULL DEFAULT 3;
ALTER TABLE WorkerRecords ADD COLUMN UnlockFailures     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE WorkerRecords ADD COLUMN UnlockBlocked      BOOLEAN NOT NULL DEFAULT FALSE;

-- One request to unlock a worker's machine for a waiting run. A request is Open until the unlock
-- service takes it (Sent), and ends Succeeded, Failed or Expired.
CREATE TABLE UnlockRequests (
    Id         TEXT        PRIMARY KEY,
    WorkerId   TEXT        NOT NULL,
    RunId      TEXT        NOT NULL,
    State      TEXT        NOT NULL DEFAULT 'Open',
    CreatedAt  TIMESTAMPTZ NOT NULL,
    ExpiresAt  TIMESTAMPTZ NOT NULL,
    SentAt     TIMESTAMPTZ,
    FinishedAt TIMESTAMPTZ,
    Error      TEXT
);
CREATE INDEX IX_UnlockRequests_Worker ON UnlockRequests (WorkerId, State);
