-- After a screen is unlocked the desktop needs a moment to settle (the lock screen fades, windows
-- come back). A desktop job is not handed to the worker until no locked report has been seen for
-- UnlockSettleSeconds. 0 hands it out at once. LastLockedAt is the last time either the worker or
-- the unlock service reported a locked session.
ALTER TABLE WorkerRecords ADD COLUMN UnlockSettleSeconds INTEGER NOT NULL DEFAULT 5;
ALTER TABLE WorkerRecords ADD COLUMN LastLockedAt TIMESTAMPTZ;
