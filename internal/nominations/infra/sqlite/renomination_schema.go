package sqlite

const renominationSchema = `
ALTER TABLE persons ADD COLUMN renomination_banned INTEGER NOT NULL DEFAULT 0 CHECK(renomination_banned IN (0, 1));
CREATE TRIGGER keep_renomination_ban_update BEFORE UPDATE OF renomination_banned ON persons
  WHEN OLD.renomination_banned = 1 AND NEW.renomination_banned <> 1
  BEGIN SELECT RAISE(ABORT, 'Renomination bans are permanent'); END;
`
