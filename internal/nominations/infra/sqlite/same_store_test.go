package sqlite_test

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/infra/sqlite"
	"gentalent/internal/nominations/port"
)

func sameStore(t *testing.T, mode domain.SamePersonMode) (*sqlite.Store, sqlite.Reader, func() *domain.Group) {
	t.Helper()
	db := migrated(t)
	s := settings
	s.SamePersonMode = mode
	s.WhoSearchDailyLimit = 5
	store, err := sqlite.NewStore(context.Background(), db, "group-test", members, s)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store, sqlite.NewReader(db), func() *domain.Group { return loaded(t, store) }
}

func TestMigrationFourUpgradesV3DatabaseAndPreservesData(t *testing.T) {
	db := openDatabase(t, filepath.Join(t.TempDir(), "v3.sqlite3"))
	migrations := sqlite.Migrations()
	for i := range 3 {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := migrations[i](context.Background(), tx); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`
		INSERT INTO persons(id, name) VALUES('p1', 'Ada Lovelace');
		INSERT INTO aliases(alias, person_id) VALUES('adalovelace', 'p1');
		INSERT INTO nominations(number, person_id, nominator, status, nominated_at, finalized_at, pitch)
		VALUES(1, 'p1', 'member-alex', 'certified', '2026-11-16T12:00:00Z', '2026-11-16T12:01:00Z', 'Engines.');
		INSERT INTO who_searches(number, searcher, description, started_at, status, figure_name, figure_spelling, blurb, photo)
		VALUES(1, 'member-alex', 'first programmer', '2026-11-16T12:00:00Z', 'found', 'Grace Hopper', 'gracehopper', 'Compiler.', '/media/who/1/p.jpg');
		PRAGMA user_version = 3;
	`); err != nil {
		t.Fatal(err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations[3](context.Background(), tx); err != nil {
		tx.Rollback()
		t.Fatalf("migration 4: %v", err)
	}
	if _, err := tx.Exec("PRAGMA user_version = 4"); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 4 {
		t.Fatalf("expected schema version 4, got %d (%v)", version, err)
	}
	migrateBetween(t, db, 4, len(migrations))
	s := settings
	s.SamePersonMode = domain.SameModeAI
	store, err := sqlite.NewStore(context.Background(), db, "group-test", members, s)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	group := loaded(t, store)
	if len(group.Nominations()) != 1 || len(group.WhoSearches()) != 1 {
		t.Fatalf("existing rows lost after v3->v4 migration: noms=%+v who=%+v", group.Nominations(), group.WhoSearches())
	}
}

func TestMergingOpenAndFinalizedDuplicatesPreservesStandingAndTriggers(t *testing.T) {
	db := migrated(t)
	s := settings
	s.SamePersonMode = domain.SameModeAI
	store, err := sqlite.NewStore(context.Background(), db, "group-test", members, s)
	if err != nil {
		t.Fatal(err)
	}
	reader := sqlite.NewReader(db)

	apply(t, store, "m1", func(g *domain.Group) error { _, err := g.Nominate(alex, ada(), today); return err })
	apply(t, store, "m2", func(g *domain.Group) error {
		if _, err := g.CastVote(blair, []domain.Ballot{{Nomination: domain.Ref{Number: 1}, Vote: domain.Yes}}, today); err != nil {
			return err
		}
		if _, err := g.CastVote(casey, []domain.Ballot{{Nomination: domain.Ref{Number: 1}, Vote: domain.No}}, today); err != nil {
			return err
		}
		_, err := g.Finalize(alex, []domain.Ref{{Number: 1}}, today.Add(time.Second))
		return err
	})
	apply(t, store, "m3", func(g *domain.Group) error {
		_, err := g.Nominate(blair, []domain.Candidate{{Spelling: "adalovlace", Name: "Ada Lovlace", Pitch: "Typo finalized"}}, today)
		return err
	})
	apply(t, store, "m4", func(g *domain.Group) error {
		if _, err := g.CastVote(alex, []domain.Ballot{{Nomination: domain.Ref{Number: 2}, Vote: domain.Yes}}, today); err != nil {
			return err
		}
		if _, err := g.CastVote(casey, []domain.Ballot{{Nomination: domain.Ref{Number: 2}, Vote: domain.Yes}}, today); err != nil {
			return err
		}
		_, err := g.Finalize(blair, []domain.Ref{{Number: 2}}, today.Add(2*time.Second))
		return err
	})
	apply(t, store, "m5", func(g *domain.Group) error {
		_, err := g.Nominate(casey, []domain.Candidate{{Spelling: "adalovelase", Name: "Ada Lovelase", Pitch: "Typo open"}}, today)
		return err
	})
	apply(t, store, "m6", func(g *domain.Group) error {
		_, err := g.ProposeSameCheck(alex, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.ClaimSameChecks()
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.ResolveSameCheck(1, true, "Misspelled duplicate.", "codex:gpt", today.Add(3*time.Second))
		return err
	})
	apply(t, store, "m7", func(g *domain.Group) error {
		_, err := g.ProposeSameCheck(alex, domain.Ref{Number: 1}, domain.Ref{Number: 3}, today)
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.ClaimSameChecks()
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.ResolveSameCheck(2, true, "Second misspelling.", "codex:gpt", today.Add(4*time.Second))
		return err
	})

	reopened, err := sqlite.NewStore(context.Background(), db, "group-test", members, s)
	if err != nil {
		t.Fatal(err)
	}
	group := loaded(t, reopened)
	origID := group.Spellings()["adalovelace"]
	for _, alias := range []domain.Spelling{"adalovelace", "adalovlace", "adalovelase"} {
		if got := group.Spellings()[alias]; got != origID {
			t.Fatalf("alias %s expected to point to %s, got %s", alias, origID, got)
		}
	}
	if nom2, _ := group.Nomination(2); nom2.MergedInto != origID || nom2.Status != domain.Certified {
		t.Fatalf("finalized duplicate keeps outcome row while marking merged_into: %+v", nom2)
	}
	if nom3, _ := group.Nomination(3); nom3.MergedInto != origID || nom3.Open() {
		t.Fatalf("open duplicate marked merged: %+v", nom3)
	}
	standing, err := reader.Standing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(standing.Rejected, []string{"Ada Lovelace"}) || len(standing.Certified) != 0 || len(standing.Open) != 0 {
		t.Fatalf("standing must keep only earlier rejected status and hide merged duplicates: %+v", standing)
	}
	names, err := reader.Names(context.Background())
	if err != nil || len(names) != 3 {
		t.Fatalf("expected 3 aliases for canonical Ada Lovelace, got %+v, %v", names, err)
	}
	for _, n := range names {
		if n.Person != origID || n.Open {
			t.Fatalf("name entry should reference canonical closed person: %+v", n)
		}
	}

	for _, stmt := range []string{
		"UPDATE same_checks SET status = 'stopped' WHERE number = 1",
		"DELETE FROM same_checks WHERE number = 1",
		"INSERT INTO same_check_answers(number, member, answer) VALUES(1, 'member-alex', 'yes')",
	} {
		if _, err := db.Exec(stmt); err == nil || !strings.Contains(err.Error(), "permanent") {
			t.Fatalf("expected immutability trigger on %q, got %v", stmt, err)
		}
	}
}

func TestReactionsAndWhoReactionsPersistWithoutTrippingTriggers(t *testing.T) {
	store, reader, reload := sameStore(t, domain.SameModeVote)

	apply(t, store, "m1", func(g *domain.Group) error { _, err := g.Nominate(alex, ada(), today); return err })
	apply(t, store, "m2", func(g *domain.Group) error {
		_, err := g.ProposeNameFix(alex, domain.NameFixProposal{Nomination: 1, Name: "Ada Augusta", Spelling: "adaaugusta"}, today)
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.CountNameFixReactions(1, map[domain.MemberID]domain.Vote{blair: domain.Yes}, today.Add(time.Second))
		return err
	})

	apply(t, store, "m3", func(g *domain.Group) error {
		_, err := g.Nominate(blair, []domain.Candidate{{Spelling: "adalov", Name: "Ada Lov"}}, today)
		return err
	})
	apply(t, store, "m4", func(g *domain.Group) error {
		_, err := g.ProposeSameCheck(alex, domain.Ref{Number: 1}, domain.Ref{Number: 2}, today)
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.CountSameCheckReactions(1, map[domain.MemberID]domain.Vote{blair: domain.No}, today.Add(2*time.Second))
		return err
	})

	apply(t, store, "m5", func(g *domain.Group) error {
		_, err := g.SearchWho(alex, "first programmer", today)
		return err
	})
	apply(t, store, "", func(g *domain.Group) error { _, err := g.ClaimWhoSearches(); return err })
	apply(t, store, "", func(g *domain.Group) error {
		_, err := g.ReceivePublicFigure(1, domain.PublicFigure{
			Name: "Grace Hopper", Spelling: "gracehopper", Blurb: "Compiler.", Photo: "/media/who/1/p.jpg",
		})
		return err
	})
	apply(t, store, "", func(g *domain.Group) error {
		return g.CountWhoReactions(1, map[domain.MemberID]domain.ReactionSignal{alex: {Vote: domain.Yes, Emoji: "👍"}}, today.Add(3*time.Second))
	})

	group := reload()
	if fix, _ := group.NameFix(1); fix.Reactions[blair] != domain.Yes || !fix.Pending() {
		t.Fatalf("name fix reaction did not persist: %+v", fix)
	}
	if check, _ := group.SameCheck(1); check.Reactions[blair] != domain.No || !check.Pending() {
		t.Fatalf("same check reaction did not persist: %+v", check)
	}
	if ws, _ := group.WhoSearch(1); ws.ReactionStatus != domain.WhoReactionWaiting || ws.LikedEmoji != "👍" {
		t.Fatalf("who search reaction wait did not persist: %+v", ws)
	}

	standing, err := reader.Standing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(standing.PendingFixes, []domain.NameFixNumber{1}) ||
		!slices.Equal(standing.PendingSameChecks, []domain.SameCheckNumber{1}) ||
		len(standing.WatchableWho) != 1 || standing.WatchableWho[0].Number != 1 {
		t.Fatalf("standing missing reaction-watchable targets: %+v", standing)
	}

	apply(t, store, "", func(g *domain.Group) error {
		return g.CountWhoReactions(1, map[domain.MemberID]domain.ReactionSignal{alex: {Vote: domain.Yes, Emoji: "❤️"}}, today.Add(5*time.Second))
	})
	if ws, _ := reload().WhoSearch(1); ws.LikedEmoji != "❤️" || !ws.LikedAt.Equal(today.Add(5*time.Second)) {
		t.Fatalf("who reaction update tripped trigger or did not persist: %+v", ws)
	}

	if err := store.Answer(context.Background(), "m9", []port.Reply{{Key: "m9/1", Text: "fix?", Tag: "fix/1"}}); err != nil {
		t.Fatal(err)
	}
	replies, err := reader.Unrelayed(context.Background())
	if err != nil || len(replies) != 1 || replies[0].Tag != "fix/1" {
		t.Fatalf("outbox tag did not round-trip: %+v, %v", replies, err)
	}
}
