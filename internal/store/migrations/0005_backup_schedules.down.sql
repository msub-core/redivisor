-- Roll back 0005 by dropping the backup_schedules table. Indexes are
-- dropped implicitly with the table.

DROP TABLE IF EXISTS backup_schedules;
