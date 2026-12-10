-- The unlock service on the machine reports the session state separately from the worker's own
-- job pull. The service reads it from Windows' session information, which sees a locked screen the
-- worker's own check can miss, so a desktop job is held when either of them says locked.
ALTER TABLE WorkerRecords ADD COLUMN ServiceSessionState TEXT NOT NULL DEFAULT '';
ALTER TABLE WorkerRecords ADD COLUMN ServiceReportedAt TIMESTAMPTZ;
