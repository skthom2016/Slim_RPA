-- Each change of a worker's reported session state, with the time it was first seen and who reported
-- it (the worker's own pull, or the unlock service). It shows when a machine was locked and whether
-- a job was handed out in that time.
CREATE TABLE WorkerSessionHistory (
    Id         BIGSERIAL   PRIMARY KEY,
    WorkerId   TEXT        NOT NULL,
    State      TEXT        NOT NULL,
    Source     TEXT        NOT NULL,
    ObservedAt TIMESTAMPTZ NOT NULL
);
CREATE INDEX IX_WorkerSessionHistory_Worker ON WorkerSessionHistory (WorkerId, ObservedAt);
