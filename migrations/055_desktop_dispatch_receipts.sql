CREATE TABLE IF NOT EXISTS desktop_dispatch_receipts (
  task_id VARCHAR(64) NOT NULL,
  phase VARCHAR(16) NOT NULL,
  summary TEXT NOT NULL,
  created_at DATETIME(3) NOT NULL,
  PRIMARY KEY (task_id, phase)
);
