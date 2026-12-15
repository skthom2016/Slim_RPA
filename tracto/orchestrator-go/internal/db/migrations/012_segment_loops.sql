-- A segment loop runs some segments of a segmented script again and again. Every segment run
-- records the pass it belongs to (0 outside a loop), and the parent run keeps the loop's progress
-- (pass number, failed passes, start time) so an Orchestrator that restarts carries on.
ALTER TABLE RunRecords ADD COLUMN SegmentPass INTEGER NOT NULL DEFAULT 0;
ALTER TABLE RunRecords ADD COLUMN LoopStateJson TEXT;
