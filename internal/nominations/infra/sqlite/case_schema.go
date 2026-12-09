package sqlite

const caseSchema = `
CREATE TABLE cases(
  number INTEGER PRIMARY KEY,
  first_person TEXT NOT NULL REFERENCES persons(id),
  second_person TEXT NOT NULL REFERENCES persons(id),
  requested_by TEXT NOT NULL,
  requested_at TEXT NOT NULL,
  context TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK(status IN ('requested', 'creating', 'ready', 'failed')),
  text TEXT NOT NULL DEFAULT '',
  first_photo TEXT NOT NULL DEFAULT '',
  second_photo TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL DEFAULT '',
  CHECK(status <> 'ready' OR text <> ''));
CREATE INDEX idx_cases_status ON cases(status);
CREATE TRIGGER keep_cases_update BEFORE UPDATE ON cases
  WHEN OLD.status IN ('ready', 'failed')
  BEGIN SELECT RAISE(ABORT, 'Ended cases are permanent'); END;
CREATE TRIGGER keep_cases_delete BEFORE DELETE ON cases
  BEGIN SELECT RAISE(ABORT, 'Cases are permanent'); END;
ALTER TABLE face_offs ADD COLUMN case_number INTEGER REFERENCES cases(number);
`
