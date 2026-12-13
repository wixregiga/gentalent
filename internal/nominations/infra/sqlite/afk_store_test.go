package sqlite_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/infra/sqlite"
)

func TestAfkPersistsAcrossMigrationAndReload(t *testing.T) {
	ctx := context.Background()
	db := openDatabase(t, filepath.Join(t.TempDir(), "nominations.sqlite3"))
	migrateBetween(t, db, 0, 7)
	if _, err := db.ExecContext(ctx, "INSERT INTO meta(key, value) VALUES('group', 'group-test')"); err != nil {
		t.Fatal(err)
	}

	preStanding, err := sqlite.NewReader(db).Standing(ctx)
	if err != nil || len(preStanding.AFK) != 0 {
		t.Fatalf("pre-Migration-8 reader must succeed with empty AFK, got %+v, %v", preStanding.AFK, err)
	}

	migrateBetween(t, db, 7, len(sqlite.Migrations()))

	store := newStore(t, db)
	apply(t, store, "m1", func(g *domain.Group) error {
		_, err := g.Nominate(alex, ada(), today)
		return err
	})
	apply(t, store, "m2", func(g *domain.Group) error {
		_, err := g.MarkAFK(casey, casey, today.Add(time.Minute))
		return err
	})

	reloaded := loaded(t, store)
	if !reloaded.IsAFK(casey) || len(reloaded.AFKMembers()) != 1 {
		t.Fatalf("want Casey persisted AFK, got IsAFK=%v map=%v", reloaded.IsAFK(casey), reloaded.AFKMembers())
	}

	standing, err := sqlite.NewReader(db).Standing(ctx)
	if err != nil || len(standing.AFK) != 1 || !standing.AFK[casey].Equal(today.Add(time.Minute)) {
		t.Fatalf("want Standing.AFK with Casey's timestamp, got %+v, %v", standing.AFK, err)
	}

	apply(t, store, "m3", func(g *domain.Group) error {
		_, err := g.CastVote(casey, []domain.Ballot{{Vote: domain.Yes}}, today.Add(2*time.Minute))
		return err
	})

	afterVote := loaded(t, store)
	if afterVote.IsAFK(casey) || len(afterVote.AFKMembers()) != 0 {
		t.Fatalf("want Casey cleared from AFK after CastVote, got %v", afterVote.AFKMembers())
	}
	standing, err = sqlite.NewReader(db).Standing(ctx)
	if err != nil || len(standing.AFK) != 0 {
		t.Fatalf("want empty Standing.AFK after CastVote, got %+v, %v", standing.AFK, err)
	}
}
