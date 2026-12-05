package sqlite

const sameSchema = `
ALTER TABLE persons ADD COLUMN merged_into TEXT REFERENCES persons(id);
ALTER TABLE nominations ADD COLUMN merged_into TEXT REFERENCES persons(id);
ALTER TABLE outbox ADD COLUMN tag TEXT NOT NULL DEFAULT '';
CREATE TABLE name_fix_reactions(
  number INTEGER NOT NULL REFERENCES name_fixes(number),
  member TEXT NOT NULL,
  answer TEXT NOT NULL CHECK(answer IN ('yes', 'no')),
  PRIMARY KEY(number, member));
CREATE TABLE who_search_reactions(
  number INTEGER PRIMARY KEY REFERENCES who_searches(number),
  liked_at TEXT NOT NULL DEFAULT '',
  liked_emoji TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT '' CHECK(status IN ('', 'waiting', 'nominated', 'refused')),
  nomination INTEGER NOT NULL DEFAULT 0);
CREATE TABLE same_checks(
  number INTEGER PRIMARY KEY,
  original_person TEXT NOT NULL REFERENCES persons(id),
  duplicate_person TEXT NOT NULL REFERENCES persons(id),
  original_nomination INTEGER NOT NULL DEFAULT 0,
  duplicate_nomination INTEGER NOT NULL DEFAULT 0,
  mode TEXT NOT NULL CHECK(mode IN ('ai', 'vote')),
  proposer TEXT NOT NULL,
  proposed_at TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('requested', 'judging', 'pending', 'merged', 'not-same', 'stopped', 'withdrawn', 'lapsed', 'failed')),
  reason TEXT NOT NULL DEFAULT '',
  provider TEXT NOT NULL DEFAULT '',
  ended_at TEXT NOT NULL DEFAULT '');
CREATE UNIQUE INDEX one_active_same_check_per_pair
  ON same_checks(MIN(original_person, duplicate_person), MAX(original_person, duplicate_person))
  WHERE status IN ('requested', 'judging', 'pending');
CREATE TRIGGER keep_same_checks_update BEFORE UPDATE ON same_checks
  WHEN OLD.status NOT IN ('requested', 'judging', 'pending')
  BEGIN SELECT RAISE(ABORT, 'Ended same checks are permanent'); END;
CREATE TRIGGER keep_same_checks_delete BEFORE DELETE ON same_checks
  WHEN OLD.status NOT IN ('requested', 'judging', 'pending')
  BEGIN SELECT RAISE(ABORT, 'Ended same checks are permanent'); END;
CREATE TABLE same_check_answers(
  number INTEGER NOT NULL REFERENCES same_checks(number),
  member TEXT NOT NULL,
  answer TEXT NOT NULL CHECK(answer IN ('yes', 'no')),
  PRIMARY KEY(number, member));
CREATE TRIGGER keep_same_check_answers_insert BEFORE INSERT ON same_check_answers
  WHEN (SELECT status FROM same_checks WHERE number = NEW.number) <> 'pending'
  BEGIN SELECT RAISE(ABORT, 'Answers to an ended same check are permanent'); END;
CREATE TRIGGER keep_same_check_answers_update BEFORE UPDATE ON same_check_answers
  WHEN (SELECT status FROM same_checks WHERE number = OLD.number) <> 'pending'
    OR (SELECT status FROM same_checks WHERE number = NEW.number) <> 'pending'
  BEGIN SELECT RAISE(ABORT, 'Answers to an ended same check are permanent'); END;
CREATE TRIGGER keep_same_check_answers_delete BEFORE DELETE ON same_check_answers
  WHEN (SELECT status FROM same_checks WHERE number = OLD.number) <> 'pending'
  BEGIN SELECT RAISE(ABORT, 'Answers to an ended same check are permanent'); END;
CREATE TABLE same_check_reactions(
  number INTEGER NOT NULL REFERENCES same_checks(number),
  member TEXT NOT NULL,
  answer TEXT NOT NULL CHECK(answer IN ('yes', 'no')),
  PRIMARY KEY(number, member));
`
