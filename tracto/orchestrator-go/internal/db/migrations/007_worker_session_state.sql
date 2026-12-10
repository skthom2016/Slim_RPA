-- The state of the machine session a worker runs in, sent with every job pull: interactive, locked,
-- disconnected or non-interactive. Empty means the worker has not reported one. A desktop worker
-- whose session is locked is not given desktop work, because keys cannot reach a locked screen.
ALTER TABLE WorkerRecords ADD COLUMN SessionState TEXT NOT NULL DEFAULT '';
ALTER TABLE WorkerRecords ADD COLUMN SessionReportedAt TIMESTAMPTZ;
