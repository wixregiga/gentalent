package sqlite

const awardShowSchema = `
CREATE TABLE award_shows(
  number INTEGER PRIMARY KEY,
  kind TEXT NOT NULL CHECK(kind IN ('monthly', 'yearly', 'all_time')),
  period TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK(status IN ('active', 'completed', 'cancelled')),
  started_by TEXT NOT NULL DEFAULT '',
  started_at TEXT NOT NULL,
  ended_at TEXT NOT NULL DEFAULT '',
  pacing TEXT NOT NULL CHECK(pacing IN ('immediate', 'random')),
  pacing_deadline TEXT NOT NULL DEFAULT '',
  champion TEXT REFERENCES persons(id),
  champion_media TEXT NOT NULL DEFAULT '' CHECK(champion_media IN ('', 'requested', 'creating', 'ready', 'failed')),
  champion_media_path TEXT NOT NULL DEFAULT '',
  champion_media_provider TEXT NOT NULL DEFAULT '',
  CHECK(kind <> 'all_time' OR period = ''),
  CHECK(status <> 'completed' OR champion IS NOT NULL));
CREATE UNIQUE INDEX one_active_award_show ON award_shows((1)) WHERE status = 'active';
CREATE UNIQUE INDEX one_completed_award_show_per_period ON award_shows(kind, period)
  WHERE status = 'completed' AND kind IN ('monthly', 'yearly');
CREATE INDEX idx_award_shows_status ON award_shows(status);
CREATE TRIGGER keep_award_shows_update BEFORE UPDATE OF number, kind, period, status, started_by, started_at, ended_at,
  pacing, pacing_deadline, champion ON award_shows
  WHEN OLD.status IN ('completed', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Ended award shows are permanent'); END;
CREATE TRIGGER keep_award_shows_delete BEFORE DELETE ON award_shows
  WHEN OLD.status IN ('completed', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Ended award shows are permanent'); END;
CREATE TRIGGER keep_award_shows_replace BEFORE INSERT ON award_shows
  WHEN EXISTS (SELECT 1 FROM award_shows WHERE number = NEW.number AND status IN ('completed', 'cancelled'))
    OR (NEW.status = 'completed' AND NEW.kind IN ('monthly', 'yearly')
      AND EXISTS (SELECT 1 FROM award_shows WHERE kind = NEW.kind AND period = NEW.period AND status = 'completed'))
  BEGIN SELECT RAISE(ABORT, 'Ended award shows are permanent'); END;
CREATE TRIGGER keep_award_shows_update_replace BEFORE UPDATE ON award_shows
  WHEN (NEW.number <> OLD.number AND EXISTS (SELECT 1 FROM award_shows WHERE number = NEW.number AND status IN ('completed', 'cancelled')))
    OR (NEW.status = 'completed' AND NEW.kind IN ('monthly', 'yearly')
      AND EXISTS (SELECT 1 FROM award_shows WHERE number <> OLD.number AND kind = NEW.kind AND period = NEW.period AND status = 'completed'))
  BEGIN SELECT RAISE(ABORT, 'Ended award shows are permanent'); END;
CREATE TRIGGER keep_champion_media_update BEFORE UPDATE OF champion_media, champion_media_path, champion_media_provider ON award_shows
  WHEN OLD.champion_media IN ('ready', 'failed')
  BEGIN SELECT RAISE(ABORT, 'Finished champion media is permanent'); END;
CREATE TABLE award_show_entrants(
  show_number INTEGER NOT NULL REFERENCES award_shows(number),
  position INTEGER NOT NULL CHECK(position >= 0),
  person_id TEXT NOT NULL REFERENCES persons(id),
  PRIMARY KEY(show_number, position));
CREATE TRIGGER keep_award_show_entrants_insert BEFORE INSERT ON award_show_entrants
  WHEN (SELECT status FROM award_shows WHERE number = NEW.show_number) IN ('completed', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Entrants of an ended award show are permanent'); END;
CREATE TRIGGER keep_award_show_entrants_update BEFORE UPDATE ON award_show_entrants
  WHEN (SELECT status FROM award_shows WHERE number = OLD.show_number) IN ('completed', 'cancelled')
    OR (SELECT status FROM award_shows WHERE number = NEW.show_number) IN ('completed', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Entrants of an ended award show are permanent'); END;
CREATE TRIGGER keep_award_show_entrants_delete BEFORE DELETE ON award_show_entrants
  WHEN (SELECT status FROM award_shows WHERE number = OLD.show_number) IN ('completed', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Entrants of an ended award show are permanent'); END;
CREATE TABLE face_offs(
  number INTEGER PRIMARY KEY,
  show_number INTEGER NOT NULL REFERENCES award_shows(number),
  round INTEGER NOT NULL CHECK(round >= 1),
  slot INTEGER NOT NULL CHECK(slot >= 0),
  first_person TEXT REFERENCES persons(id),
  second_person TEXT REFERENCES persons(id),
  first_from INTEGER NOT NULL DEFAULT 0,
  second_from INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL CHECK(status IN ('waiting', 'open', 'decided', 'cancelled')),
  scheduled_at TEXT NOT NULL DEFAULT '',
  opened_at TEXT NOT NULL DEFAULT '',
  all_voted_at TEXT NOT NULL DEFAULT '',
  decided_at TEXT NOT NULL DEFAULT '',
  winner TEXT REFERENCES persons(id),
  decided_by TEXT NOT NULL DEFAULT '' CHECK(decided_by IN ('', 'votes', 'creator', 'coin_flip', 'merged')),
  UNIQUE(show_number, round, slot),
  CHECK(status <> 'open' OR (first_person IS NOT NULL AND second_person IS NOT NULL)),
  CHECK(status <> 'decided' OR (winner IS NOT NULL AND decided_by <> '')));
CREATE UNIQUE INDEX one_open_face_off_per_show ON face_offs(show_number) WHERE status = 'open';
CREATE INDEX idx_face_offs_show_status ON face_offs(show_number, status);
CREATE TRIGGER keep_face_offs_update BEFORE UPDATE ON face_offs
  WHEN OLD.status IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Ended face-offs are permanent'); END;
CREATE TRIGGER keep_face_offs_delete BEFORE DELETE ON face_offs
  WHEN OLD.status IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Ended face-offs are permanent'); END;
CREATE TRIGGER keep_face_offs_replace BEFORE INSERT ON face_offs
  WHEN EXISTS (SELECT 1 FROM face_offs WHERE number = NEW.number AND status IN ('decided', 'cancelled'))
    OR EXISTS (SELECT 1 FROM face_offs WHERE show_number = NEW.show_number AND round = NEW.round AND slot = NEW.slot AND status IN ('decided', 'cancelled'))
  BEGIN SELECT RAISE(ABORT, 'Ended face-offs are permanent'); END;
CREATE TRIGGER keep_face_offs_update_replace BEFORE UPDATE ON face_offs
  WHEN (NEW.number <> OLD.number AND EXISTS (SELECT 1 FROM face_offs WHERE number = NEW.number AND status IN ('decided', 'cancelled')))
    OR EXISTS (SELECT 1 FROM face_offs WHERE number <> OLD.number AND show_number = NEW.show_number AND round = NEW.round AND slot = NEW.slot AND status IN ('decided', 'cancelled'))
  BEGIN SELECT RAISE(ABORT, 'Ended face-offs are permanent'); END;
CREATE TABLE face_off_votes(
  number INTEGER NOT NULL REFERENCES face_offs(number),
  member TEXT NOT NULL,
  choice TEXT NOT NULL CHECK(choice IN ('first', 'second')),
  source TEXT NOT NULL DEFAULT 'text' CHECK(source IN ('text', 'reaction')),
  PRIMARY KEY(number, member));
CREATE INDEX idx_face_off_votes_number ON face_off_votes(number);
CREATE TRIGGER keep_face_off_votes_insert BEFORE INSERT ON face_off_votes
  WHEN (SELECT status FROM face_offs WHERE number = NEW.number) IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Votes in an ended face-off are permanent'); END;
CREATE TRIGGER keep_face_off_votes_update BEFORE UPDATE ON face_off_votes
  WHEN (SELECT status FROM face_offs WHERE number = OLD.number) IN ('decided', 'cancelled')
    OR (SELECT status FROM face_offs WHERE number = NEW.number) IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Votes in an ended face-off are permanent'); END;
CREATE TRIGGER keep_face_off_votes_delete BEFORE DELETE ON face_off_votes
  WHEN (SELECT status FROM face_offs WHERE number = OLD.number) IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Votes in an ended face-off are permanent'); END;
CREATE TABLE face_off_reactions(
  number INTEGER NOT NULL REFERENCES face_offs(number),
  source TEXT NOT NULL DEFAULT 'text' CHECK(source IN ('text', 'card')),
  member TEXT NOT NULL,
  choice TEXT NOT NULL CHECK(choice IN ('first', 'second', 'conflict')),
  PRIMARY KEY(number, source, member));
CREATE TRIGGER keep_face_off_reactions_insert BEFORE INSERT ON face_off_reactions
  WHEN (SELECT status FROM face_offs WHERE number = NEW.number) IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Reactions to an ended face-off are permanent'); END;
CREATE TRIGGER keep_face_off_reactions_update BEFORE UPDATE ON face_off_reactions
  WHEN (SELECT status FROM face_offs WHERE number = OLD.number) IN ('decided', 'cancelled')
    OR (SELECT status FROM face_offs WHERE number = NEW.number) IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Reactions to an ended face-off are permanent'); END;
CREATE TRIGGER keep_face_off_reactions_delete BEFORE DELETE ON face_off_reactions
  WHEN (SELECT status FROM face_offs WHERE number = OLD.number) IN ('decided', 'cancelled')
  BEGIN SELECT RAISE(ABORT, 'Reactions to an ended face-off are permanent'); END;
`
