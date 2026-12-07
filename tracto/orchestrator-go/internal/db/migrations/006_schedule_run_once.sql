-- A schedule either repeats on a cron expression or runs once at a set time. RunOnceAt is the
-- wall-clock date and time of a run-once schedule ("2026-12-07T12:20"), read in the schedule's
-- TimeZone; CronExpression is then empty. A run-once schedule switches itself off when it fires.
ALTER TABLE ScheduleRecords ADD COLUMN RunOnceAt TEXT;
