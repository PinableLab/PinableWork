-- Human-assigned Desktop inbox. Never eligible for CLI or probe claim.
CREATE TABLE IF NOT EXISTS desktop_dispatches (
  id VARCHAR(64) NOT NULL PRIMARY KEY,
  runner_id VARCHAR(64) NOT NULL,
  project_id VARCHAR(128) NOT NULL,
  repository_id VARCHAR(128) NOT NULL,
  engine VARCHAR(64) NOT NULL,
  prompt TEXT NOT NULL,
  creator_id BIGINT NOT NULL,
  assignee_id BIGINT NOT NULL,
  status VARCHAR(32) NOT NULL,
  created_at DATETIME(3) NOT NULL,
  INDEX idx_desktop_dispatches_runner_id (runner_id)
);
