-- Existing directed dispatches have no issue or claim timestamp.
ALTER TABLE desktop_dispatches
  MODIFY id VARCHAR(80) NOT NULL,
  ADD COLUMN issue_id VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN runner_name VARCHAR(255) NOT NULL DEFAULT '',
  ADD COLUMN claimed_at DATETIME(3) NULL,
  ADD INDEX idx_desktop_dispatches_issue_id (issue_id);
ALTER TABLE desktop_dispatch_receipts MODIFY task_id VARCHAR(80) NOT NULL;
