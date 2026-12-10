package sqlite_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/infra/sqlite"
	"gentalent/internal/nominations/port"
)

func TestRenominationBanIsPermanent(t *testing.T) {
	ctx := context.Background()
	db := openDatabase(t, filepath.Join(t.TempDir(), "nominations.sqlite3"))
	migrateBetween(t, db, 0, 6)
	if _, err := db.ExecContext(ctx, "INSERT INTO meta(key, value) VALUES('group', 'group-test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO persons(id, name) VALUES('p-existing', 'Ada Lovelace')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO aliases(alias, person_id) VALUES('adalovelace', 'p-existing')"); err != nil {
		t.Fatal(err)
	}
	migrateBetween(t, db, 6, len(sqlite.Migrations()))

	var defaultBanned int
	if err := db.QueryRowContext(ctx, "SELECT renomination_banned FROM persons WHERE id = 'p-existing'").Scan(&defaultBanned); err != nil || defaultBanned != 0 {
		t.Fatalf("existing persons must default renomination_banned to 0, got %d, %v", defaultBanned, err)
	}

	store := newStore(t, db)
	apply(t, store, "m1", func(g *domain.Group) error { _, err := g.Nominate(alex, ada(), today); return err })
	apply(t, store, "m2", func(g *domain.Group) error { _, err := g.CastVote(blair, []domain.Ballot{{Vote: domain.No}}, today); return err })
	apply(t, store, "m3", func(g *domain.Group) error { _, err := g.CastVote(casey, []domain.Ballot{{Vote: domain.Yes}}, today); return err })
	apply(t, store, "m4", func(g *domain.Group) error { _, err := g.Finalize(alex, nil, today); return err })

	apply(t, store, "m5", func(g *domain.Group) error { _, err := g.Renominate(blair, ada(), today.Add(time.Hour)); return err })
	apply(t, store, "m6", func(g *domain.Group) error { _, err := g.CastVote(alex, []domain.Ballot{{Vote: domain.Yes}}, today.Add(time.Hour)); return err })
	apply(t, store, "m7", func(g *domain.Group) error { _, err := g.CastVote(casey, []domain.Ballot{{Vote: domain.No}}, today.Add(time.Hour)); return err })
	apply(t, store, "m8", func(g *domain.Group) error { _, err := g.Finalize(blair, nil, today.Add(time.Hour)); return err })

	reloaded := loaded(t, store)
	person, ok := reloaded.Person("p-existing")
	if !ok || !person.RenominationBanned {
		t.Fatalf("want persisted RenominationBanned=true, got %+v (ok=%v)", person, ok)
	}

	if _, err := db.ExecContext(ctx, "UPDATE persons SET renomination_banned = 0 WHERE id = 'p-existing'"); err == nil || !strings.Contains(err.Error(), "permanent") {
		t.Fatalf("expected permanent renomination ban trigger error, got %v", err)
	}

	raised := settings
	raised.RenominationLimit = 3
	raisedStore, err := sqlite.NewStore(ctx, db, "group-test", members, raised)
	if err != nil {
		t.Fatalf("reopen store with raised limit: %v", err)
	}
	var renominateErr error
	if err := raisedStore.Apply(ctx, "", func(g *domain.Group) ([]port.Reply, error) {
		_, renominateErr = g.Renominate(casey, ada(), today.Add(2*time.Hour))
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	var refused domain.Refusal
	if !errors.As(renominateErr, &refused) || refused.Rule != domain.BannedPersonNeverRenominated {
		t.Fatalf("want BannedPersonNeverRenominated even after raising limit to 3, got %v", renominateErr)
	}
}
