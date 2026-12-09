package sqlite_test

import (
	"context"
	"database/sql"
	"fmt"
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

var awardSettings = func() domain.Settings {
	s := settings
	s.Creator = alex
	s.SamePersonMode = domain.SameModeAI
	s.AwardShowPacing = domain.AwardPacingRandom
	return s
}()

func migrateBetween(t *testing.T, db *sql.DB, from, to int) {
	t.Helper()
	for version := from + 1; version <= to; version++ {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := sqlite.Migrations()[version-1](context.Background(), tx); err != nil {
			tx.Rollback()
			t.Fatalf("migration %d: %v", version, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
}

func awardStore(t *testing.T) (*sql.DB, *sqlite.Store) {
	t.Helper()
	db := migrated(t)
	store, err := sqlite.NewStore(context.Background(), db, "group-test", members, awardSettings)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return db, store
}

func certify(t *testing.T, store *sqlite.Store, spelling domain.Spelling, name string, at time.Time) domain.NominationNumber {
	t.Helper()
	var number domain.NominationNumber
	apply(t, store, "nominate-"+string(spelling), func(g *domain.Group) error {
		outcomes, err := g.Nominate(alex, []domain.Candidate{{Spelling: spelling, Name: name}}, at)
		if err != nil {
			return err
		}
		number = outcomes[0].Number
		for _, member := range []domain.MemberID{blair, casey} {
			if _, err := g.CastVote(member, []domain.Ballot{{Vote: domain.Yes}}, at); err != nil {
				return err
			}
		}
		_, err = g.Finalize(alex, nil, at)
		return err
	})
	return number
}

func applyKept(t *testing.T, store *sqlite.Store, messageID string, change func(*domain.Group) error) *domain.Group {
	t.Helper()
	var changed *domain.Group
	apply(t, store, messageID, func(g *domain.Group) error {
		changed = g
		return change(g)
	})
	reloaded := loaded(t, store)
	if got, want := reloaded.AwardShows(), changed.AwardShows(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the reloaded AwardShows differ:\ngot  %+v\nwant %+v", got, want)
	}
	if got, want := reloaded.FaceOffs(), changed.FaceOffs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the reloaded FaceOffs differ:\ngot  %+v\nwant %+v", got, want)
	}
	return reloaded
}

func standingOf(t *testing.T, db *sql.DB) port.Standing {
	t.Helper()
	standing, err := sqlite.NewReader(db).Standing(context.Background())
	if err != nil {
		t.Fatalf("Standing: %v", err)
	}
	return standing
}

func runShow(t *testing.T, store *sqlite.Store, kind domain.AwardShowKind, period string, at time.Time) (domain.AwardShowNumber, time.Time) {
	t.Helper()
	var number domain.AwardShowNumber
	applyKept(t, store, "", func(g *domain.Group) error {
		outcome, err := g.StartAwardShow(alex, kind, period, at, 3)
		number = outcome.Show
		return err
	})
	for range 16 {
		if show, _ := loaded(t, store).AwardShow(number); show.Status != domain.AwardShowActive {
			return number, at
		}
		at = at.Add(time.Hour)
		applyKept(t, store, "", func(g *domain.Group) error {
			if _, open := g.OpenFaceOff(); !open {
				if _, _, err := g.SummonNextFaceOff(alex, at); err != nil {
					return err
				}
			}
			for _, member := range members {
				if _, err := g.CastFaceOffVote(member, 0, domain.ChoiceFirst, at); err != nil {
					return err
				}
			}
			_, closed, err := g.CloseDueFaceOff(at.Add(domain.ResultDelay), 5)
			if err == nil && !closed {
				return fmt.Errorf("the voted face-off of AwardShow %d did not close", number)
			}
			return err
		})
		at = at.Add(domain.ResultDelay)
	}
	t.Fatalf("AwardShow %d never completed", number)
	return 0, at
}

func nameOf(group *domain.Group, person domain.PersonID) string {
	canonical, _ := group.CanonicalPerson(person)
	return canonical.Name
}

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestMigrationFiveUpgradesV4DatabaseAndPreservesData(t *testing.T) {
	db := openDatabase(t, filepath.Join(t.TempDir(), "v4.sqlite3"))
	migrateBetween(t, db, 0, 4)
	if _, err := db.Exec(`
		INSERT INTO persons(id, name) VALUES('p1', 'Ada Lovelace'), ('p2', 'Grace Hopper');
		INSERT INTO aliases(alias, person_id) VALUES('adalovelace', 'p1'), ('gracehopper', 'p2');
		INSERT INTO nominations(number, person_id, nominator, status, nominated_at, finalized_at, pitch)
		VALUES(1, 'p1', 'member-alex', 'certified', '2026-11-16T12:00:00Z', '2026-11-16T12:01:00Z', 'Engines.'),
		      (2, 'p2', 'member-blair', 'certified', '2026-11-16T13:00:00Z', '2026-11-16T13:01:00Z', 'Compilers.');
		INSERT INTO votes(number, member, vote) VALUES(1, 'member-alex', 'yes'), (1, 'member-blair', 'yes'), (1, 'member-casey', 'yes'),
		      (2, 'member-alex', 'yes'), (2, 'member-blair', 'yes'), (2, 'member-casey', 'yes');
	`); err != nil {
		t.Fatal(err)
	}

	migrateBetween(t, db, 4, len(sqlite.Migrations()))

	if version := count(t, db, "PRAGMA user_version"); version != len(sqlite.Migrations()) {
		t.Fatalf("expected schema version %d, got %d", len(sqlite.Migrations()), version)
	}
	tables := count(t, db, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'
		AND name IN ('award_shows', 'award_show_entrants', 'face_offs', 'face_off_votes', 'face_off_reactions')`)
	if tables != 5 {
		t.Fatalf("migration 5 creates the five award show tables, got %d", tables)
	}
	store, err := sqlite.NewStore(context.Background(), db, "group-test", members, awardSettings)
	if err != nil {
		t.Fatalf("open the migrated store: %v", err)
	}
	group := loaded(t, store)
	if len(group.Nominations()) != 2 || len(group.AwardShows()) != 0 || len(group.FaceOffs()) != 0 {
		t.Fatalf("existing rows survive the v4 to v5 migration: noms=%+v shows=%+v", group.Nominations(), group.AwardShows())
	}
	group = applyKept(t, store, "start", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", today, 1)
		return err
	})
	if show, ok := group.ActiveAwardShow(); !ok || !slices.Equal(slices.Sorted(slices.Values(show.Entrants)), []domain.PersonID{"p1", "p2"}) {
		t.Fatalf("the migrated Persons enter an AwardShow, got %+v", show)
	}
}

func TestAnAwardShowIsKeptThroughEveryStep(t *testing.T) {
	db, store := awardStore(t)
	certify(t, store, "adalovelace", "Ada Lovelace", today)
	certify(t, store, "gracehopper", "Grace Hopper", today)
	certify(t, store, "alanturing", "Alan Turing", today)
	at := today.Add(time.Hour)

	group := applyKept(t, store, "start-1", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", at, 7)
		return err
	})
	show, _ := group.AwardShow(1)
	opening, open := group.OpenFaceOff()
	if len(show.Entrants) != 3 || show.Pacing != domain.AwardPacingRandom || !show.PacingDeadline.After(at) || !open || opening.Round != 1 {
		t.Fatalf("a started AwardShow keeps its entrants, pacing and opening face-off, got %+v %+v", show, opening)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM award_show_entrants WHERE show_number = 1"); n != 3 {
		t.Fatalf("one entrant row per entrant, got %d", n)
	}

	group = applyKept(t, store, "vote-1", func(g *domain.Group) error {
		if _, err := g.CastFaceOffVote(blair, 0, domain.ChoiceFirst, at.Add(time.Minute)); err != nil {
			return err
		}
		if _, err := g.CastFaceOffVote(casey, 0, domain.ChoiceSecond, at.Add(time.Minute)); err != nil {
			return err
		}
		_, err := g.CountFaceOffReactions(opening.Number, map[domain.MemberID]domain.FaceOffChoice{alex: domain.ChoiceFirst}, at.Add(2*time.Minute))
		return err
	})
	voted, _ := group.FaceOff(opening.Number)
	want := map[domain.MemberID]domain.FaceOffChoice{alex: domain.ChoiceFirst, blair: domain.ChoiceFirst, casey: domain.ChoiceSecond}
	if !reflect.DeepEqual(voted.Votes, want) || voted.Reactions[alex] != domain.ChoiceFirst || !voted.AllVotedAt.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("face-off votes and reactions are kept, got %+v", voted)
	}
	wantSources := map[domain.MemberID]domain.VoteSource{alex: domain.VoteByReaction, blair: domain.VoteByText, casey: domain.VoteByText}
	if !reflect.DeepEqual(voted.VoteSources, wantSources) {
		t.Fatalf("each vote keeps whether it was typed or reacted, got %v", voted.VoteSources)
	}
	if n := count(t, db, "SELECT COUNT(*) FROM face_off_votes WHERE number = ? AND source = 'reaction'", opening.Number); n != 1 {
		t.Fatalf("one reaction vote row, got %d", n)
	}

	group = applyKept(t, store, "vote-2", func(g *domain.Group) error {
		_, err := g.CastFaceOffVote(alex, opening.Number, domain.ChoiceFirst, at.Add(2*time.Minute+10*time.Second))
		return err
	})
	if typed, _ := group.FaceOff(opening.Number); typed.VoteSources[alex] != domain.VoteByText {
		t.Fatalf("typing the vote a reaction cast makes it a text vote, got %v", typed.VoteSources)
	}
	group = applyKept(t, store, "vote-3", func(g *domain.Group) error {
		if _, err := g.CountFaceOffReactions(opening.Number, map[domain.MemberID]domain.FaceOffChoice{alex: domain.ChoiceFirst, blair: domain.ChoiceFirst}, at.Add(2*time.Minute+20*time.Second)); err != nil {
			return err
		}
		_, err := g.CountFaceOffReactions(opening.Number, map[domain.MemberID]domain.FaceOffChoice{}, at.Add(2*time.Minute+30*time.Second))
		return err
	})
	if kept, _ := group.FaceOff(opening.Number); !reflect.DeepEqual(kept.Votes, want) || len(kept.Reactions) != 0 {
		t.Fatalf("after a reload, removing reactions that repeat typed votes keeps them, got %+v", kept)
	}
	voted, _ = group.FaceOff(opening.Number)
	standing := standingOf(t, db)
	if standing.ActiveAwardShow == nil || standing.ActiveAwardShow.Number != 1 || standing.ActiveAwardShow.RemainingFaceOffs != 2 ||
		standing.ActiveAwardShow.WaitingToOpen {
		t.Fatalf("the active AwardShow is read with its remaining face-offs, got %+v", standing.ActiveAwardShow)
	}
	if o := standing.OpenFaceOff; o == nil || o.Number != opening.Number || o.FirstName != nameOf(group, voted.First) ||
		o.SecondName != nameOf(group, voted.Second) || !reflect.DeepEqual(o.Votes, want) || !o.OpenedAt.Equal(at) || !o.AllVotedAt.Equal(voted.AllVotedAt) {
		t.Fatalf("the open face-off is read with names and votes, got %+v", standing.OpenFaceOff)
	}

	closeAt := voted.AllVotedAt.Add(domain.ResultDelay)
	group = applyKept(t, store, "", func(g *domain.Group) error {
		_, closed, err := g.CloseDueFaceOff(closeAt, 11)
		if err == nil && !closed {
			return fmt.Errorf("the voted face-off did not close")
		}
		return err
	})
	decided, _ := group.FaceOff(opening.Number)
	final, _ := group.FaceOff(opening.Number + 1)
	if decided.Status != domain.FaceOffDecided || decided.Winner != voted.First || decided.DecidedBy != domain.DecisionVotes ||
		!decided.DecidedAt.Equal(closeAt) || final.Status != domain.FaceOffWaiting || !final.Ready() || final.ScheduledAt.IsZero() {
		t.Fatalf("a decided face-off schedules the final, got %+v then %+v", decided, final)
	}
	standing = standingOf(t, db)
	if a := standing.ActiveAwardShow; standing.OpenFaceOff != nil || a == nil || !a.WaitingToOpen || !a.NextScheduledAt.Equal(final.ScheduledAt) ||
		a.RemainingFaceOffs != 1 {
		t.Fatalf("a scheduled face-off is read as waiting to open, got %+v %+v", standing.ActiveAwardShow, standing.OpenFaceOff)
	}

	group = applyKept(t, store, "", func(g *domain.Group) error {
		_, _, opened, err := g.OpenDueFaceOff(final.ScheduledAt)
		if err == nil && !opened {
			return fmt.Errorf("the scheduled face-off did not open when due")
		}
		return err
	})
	final, _ = group.FaceOff(final.Number)
	if final.Status != domain.FaceOffOpen || !final.OpenedAt.Equal(final.ScheduledAt) {
		t.Fatalf("the final opens when due, got %+v", final)
	}

	ending := final.OpenedAt.Add(time.Hour)
	group = applyKept(t, store, "vote-final", func(g *domain.Group) error {
		for _, member := range members {
			if _, err := g.CastFaceOffVote(member, 0, domain.ChoiceSecond, ending); err != nil {
				return err
			}
		}
		_, _, err := g.CloseDueFaceOff(ending.Add(domain.ResultDelay), 13)
		return err
	})
	show, _ = group.AwardShow(1)
	if show.Status != domain.AwardShowCompleted || show.Champion != final.Second || !show.EndedAt.Equal(ending.Add(domain.ResultDelay)) ||
		show.ChampionMedia != domain.ChampionMediaRequested {
		t.Fatalf("the final crowns the champion and requests their media, got %+v", show)
	}
	standing = standingOf(t, db)
	champion := nameOf(group, show.Champion)
	wantRecent := []port.ChampionView{{Show: 1, Kind: domain.AwardAllTime, PersonName: champion, EndedAt: show.EndedAt}}
	if standing.ActiveAwardShow != nil || standing.OpenFaceOff != nil || !reflect.DeepEqual(standing.ChampionCounts, map[string]int{champion: 1}) ||
		!reflect.DeepEqual(standing.RecentChampions, wantRecent) || len(standing.CompletedPeriods) != 0 {
		t.Fatalf("a completed all-time AwardShow is read as a champion and no period, got %+v", standing)
	}

	group = applyKept(t, store, "", func(g *domain.Group) error { _, err := g.ClaimChampionMedia(); return err })
	if show, _ = group.AwardShow(1); show.ChampionMedia != domain.ChampionMediaCreating {
		t.Fatalf("claimed champion media is creating, got %+v", show)
	}
	if creating := standingOf(t, db).ChampionMediaCreating; !slices.Equal(creating, []domain.AwardShowNumber{1}) {
		t.Fatalf("champion media being created is read, got %v", creating)
	}
	group = applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.AttachChampionMedia(1, "/media/award-shows/1/champion.jpg", "AI media (codex)")
		return err
	})
	if show, _ = group.AwardShow(1); show.ChampionMedia != domain.ChampionMediaReady || show.ChampionMediaPath != "/media/award-shows/1/champion.jpg" ||
		show.ChampionMediaProvider != "AI media (codex)" {
		t.Fatalf("attached champion media is kept, got %+v", show)
	}
	if creating := standingOf(t, db).ChampionMediaCreating; len(creating) != 0 {
		t.Fatalf("ready champion media is no longer being created, got %v", creating)
	}

	group = applyKept(t, store, "start-2", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", ending.Add(time.Hour), 9)
		return err
	})
	group = applyKept(t, store, "cancel-2", func(g *domain.Group) error {
		_, err := g.CancelAwardShow(alex, ending.Add(2*time.Hour))
		return err
	})
	cancelled, _ := group.AwardShow(2)
	if cancelled.Status != domain.AwardShowCancelled || !cancelled.EndedAt.Equal(ending.Add(2*time.Hour)) {
		t.Fatalf("a cancelled AwardShow is kept, got %+v", cancelled)
	}
	for _, faceOff := range group.FaceOffsOf(2) {
		if faceOff.Status != domain.FaceOffCancelled {
			t.Fatalf("cancelling an AwardShow cancels its undecided face-offs, got %+v", faceOff)
		}
	}

	_, failing := runShow(t, store, domain.AwardMonthly, "2026-11", ending.Add(3*time.Hour))
	group = applyKept(t, store, "", func(g *domain.Group) error { _, err := g.ClaimChampionMedia(); return err })
	group = applyKept(t, store, "", func(g *domain.Group) error { _, err := g.AbandonInterruptedChampionMedia(); return err })
	if show, _ = group.AwardShow(3); show.ChampionMedia != domain.ChampionMediaFailed || show.EndedAt.After(failing) {
		t.Fatalf("interrupted champion media fails and is kept, got %+v", show)
	}
	if _, err := sqlite.NewStore(context.Background(), db, "group-test", members, awardSettings); err != nil {
		t.Fatalf("the kept award shows load again: %v", err)
	}
}

func TestMergingAnEntrantMidShowKeepsTheBracket(t *testing.T) {
	for _, entrants := range []int{4, 2} {
		t.Run(fmt.Sprintf("%d entrants", entrants), func(t *testing.T) {
			db, store := awardStore(t)
			original := certify(t, store, "adalovelace", "Ada Lovelace", today)
			duplicate := certify(t, store, "adalovelase", "Ada Lovelase", today)
			if entrants == 4 {
				certify(t, store, "gracehopper", "Grace Hopper", today)
				certify(t, store, "alanturing", "Alan Turing", today)
			}
			group := loaded(t, store)
			ada, dup := group.Nominations()[original-1].Person, group.Nominations()[duplicate-1].Person
			start := today.Add(time.Hour)
			seed := int64(-1)
			for candidate := range int64(64) {
				probe := loaded(t, store)
				if _, err := probe.StartAwardShow(alex, domain.AwardAllTime, "", start, candidate); err != nil {
					t.Fatal(err)
				}
				if slices.ContainsFunc(probe.FaceOffs(), func(f domain.FaceOff) bool {
					return f.Round == 1 && f.Undecided() && f.Ready() &&
						((f.First == ada && f.Second == dup) || (f.First == dup && f.Second == ada))
				}) {
					seed = candidate
					break
				}
			}
			if seed < 0 {
				t.Fatal("no seed pairs Ada Lovelace with her duplicate in round one")
			}
			applyKept(t, store, "start", func(g *domain.Group) error {
				_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", start, seed)
				return err
			})
			applyKept(t, store, "vote", func(g *domain.Group) error {
				_, err := g.CastFaceOffVote(blair, 0, domain.ChoiceFirst, start.Add(time.Minute))
				return err
			})
			before := loaded(t, store)
			apply(t, store, "propose", func(g *domain.Group) error {
				_, err := g.ProposeSameCheck(alex, domain.Ref{Number: original}, domain.Ref{Number: duplicate}, start.Add(2*time.Minute))
				return err
			})
			apply(t, store, "", func(g *domain.Group) error { _, err := g.ClaimSameChecks(); return err })
			after := applyKept(t, store, "", func(g *domain.Group) error {
				_, err := g.ResolveSameCheck(1, true, "Misspelled duplicate.", "codex:gpt", start.Add(3*time.Minute))
				return err
			})

			show, _ := after.AwardShow(1)
			if len(show.Entrants) != entrants-1 || slices.Contains(show.Entrants, dup) || !slices.Contains(show.Entrants, ada) {
				t.Fatalf("the duplicate leaves the entrants, got %v", show.Entrants)
			}
			if n := count(t, db, "SELECT COUNT(*) FROM award_show_entrants WHERE show_number = 1"); n != entrants-1 {
				t.Fatalf("merged entrant rows are dropped, got %d rows", n)
			}
			if n := count(t, db, "SELECT COUNT(*) FROM award_show_entrants WHERE person_id = ?", dup); n != 0 {
				t.Fatalf("no entrant row names the duplicate, got %d", n)
			}
			if n := count(t, db, `SELECT COUNT(*) FROM face_offs WHERE status IN ('waiting', 'open')
				AND (first_person = ? OR second_person = ?)`, dup, dup); n != 0 {
				t.Fatalf("no undecided face-off names the duplicate, got %d", n)
			}
			for _, was := range before.FaceOffs() {
				if !was.Undecided() || !((was.First == ada && was.Second == dup) || (was.First == dup && was.Second == ada)) {
					continue
				}
				now, _ := after.FaceOff(was.Number)
				if now.Status != domain.FaceOffDecided || now.DecidedBy != domain.DecisionMerged || now.Winner != ada {
					t.Fatalf("a face-off of a Person against themselves is decided by the merge, got %+v", now)
				}
			}
			standing := standingOf(t, db)
			if entrants == 2 {
				if show.Status != domain.AwardShowCompleted || show.Champion != ada || standing.ActiveAwardShow != nil {
					t.Fatalf("merging the only two entrants crowns the original, got %+v", show)
				}
				if !reflect.DeepEqual(standing.ChampionCounts, map[string]int{"Ada Lovelace": 1}) {
					t.Fatalf("the merged champion is counted once, got %v", standing.ChampionCounts)
				}
				return
			}
			if standing.ActiveAwardShow == nil || standing.ActiveAwardShow.RemainingFaceOffs != countUndecided(after.FaceOffsOf(1)) {
				t.Fatalf("the active AwardShow counts the undecided face-offs, got %+v", standing.ActiveAwardShow)
			}
			if o := standing.OpenFaceOff; o != nil && (o.FirstName == "Ada Lovelase" || o.SecondName == "Ada Lovelase") {
				t.Fatalf("the open face-off names the canonical Person, got %+v", o)
			}
			if _, err := sqlite.NewStore(context.Background(), db, "group-test", members, awardSettings); err != nil {
				t.Fatalf("the merged bracket loads again: %v", err)
			}
		})
	}
}

func countUndecided(faceOffs []domain.FaceOff) int {
	undecided := 0
	for _, faceOff := range faceOffs {
		if faceOff.Undecided() {
			undecided++
		}
	}
	return undecided
}

func TestEndedAwardShowsAndFaceOffsArePermanent(t *testing.T) {
	db, store := awardStore(t)
	certify(t, store, "adalovelace", "Ada Lovelace", today)
	certify(t, store, "gracehopper", "Grace Hopper", today)
	certify(t, store, "alanturing", "Alan Turing", today)
	_, at := runShow(t, store, domain.AwardAllTime, "", today.Add(time.Hour))
	applyKept(t, store, "", func(g *domain.Group) error {
		if _, err := g.StartAwardShow(alex, domain.AwardAllTime, "", at.Add(time.Hour), 2); err != nil {
			return err
		}
		_, err := g.CastFaceOffVote(blair, 0, domain.ChoiceFirst, at.Add(time.Hour))
		return err
	})
	applyKept(t, store, "cancel", func(g *domain.Group) error { _, err := g.CancelAwardShow(alex, at.Add(2*time.Hour)); return err })
	group := applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", at.Add(3*time.Hour), 4)
		return err
	})
	decided := group.FaceOffsOf(1)[0].Number
	cancelled := group.FaceOffsOf(2)[0].Number
	waiting := group.FaceOffsOf(3)[len(group.FaceOffsOf(3))-1].Number
	person := group.Nominations()[0].Person

	for _, statement := range []string{
		"UPDATE award_shows SET status = 'active' WHERE number = 1",
		"UPDATE award_shows SET ended_at = '' WHERE number = 2",
		"UPDATE award_shows SET champion = NULL WHERE number = 1",
		"DELETE FROM award_shows WHERE number = 1",
		"DELETE FROM award_shows WHERE number = 2",
		"UPDATE award_show_entrants SET person_id = person_id WHERE show_number = 1",
		"DELETE FROM award_show_entrants WHERE show_number = 2",
		fmt.Sprintf("INSERT INTO award_show_entrants(show_number, position, person_id) VALUES(1, 99, '%s')", person),
		fmt.Sprintf("UPDATE face_offs SET scheduled_at = '' WHERE number = %d", decided),
		fmt.Sprintf("UPDATE face_offs SET status = 'waiting' WHERE number = %d", cancelled),
		fmt.Sprintf("DELETE FROM face_offs WHERE number = %d", decided),
		fmt.Sprintf("DELETE FROM face_offs WHERE number = %d", cancelled),
		fmt.Sprintf("DELETE FROM face_off_votes WHERE number = %d", decided),
		fmt.Sprintf("UPDATE face_off_votes SET choice = 'second' WHERE number = %d", cancelled),
		fmt.Sprintf("INSERT INTO face_off_votes(number, member, choice) VALUES(%d, 'member-dana', 'first')", decided),
		fmt.Sprintf("INSERT INTO face_off_reactions(number, member, choice) VALUES(%d, 'member-dana', 'first')", cancelled),
		"INSERT OR REPLACE INTO award_shows(number, kind, period, status, started_at, pacing) VALUES(1, 'all_time', '', 'cancelled', '2026-11-18T00:00:00Z', 'random')",
		"INSERT OR REPLACE INTO award_shows(number, kind, period, status, started_at, pacing) VALUES(2, 'all_time', '', 'cancelled', '2026-11-18T00:00:00Z', 'random')",
		"REPLACE INTO award_shows(number, kind, period, status, started_at, pacing) VALUES(1, 'all_time', '', 'cancelled', '2026-11-18T00:00:00Z', 'random')",
		fmt.Sprintf("INSERT OR REPLACE INTO face_offs(number, show_number, round, slot, status) VALUES(%d, 1, 1, 0, 'cancelled')", decided),
		fmt.Sprintf("INSERT OR REPLACE INTO face_offs(number, show_number, round, slot, status) VALUES(%d, 2, 1, 0, 'waiting')", cancelled),
		fmt.Sprintf("INSERT OR REPLACE INTO face_off_votes(number, member, choice) VALUES(%d, '%s', 'second')", decided, alex),
	} {
		if _, err := db.Exec(statement); err == nil || !strings.Contains(err.Error(), "permanent") {
			t.Fatalf("%q must be refused as permanent, got %v", statement, err)
		}
	}
	for _, statement := range []string{
		"INSERT INTO award_shows(number, kind, period, status, started_at, pacing) VALUES(9, 'all_time', '', 'active', '2026-11-18T00:00:00Z', 'random')",
		fmt.Sprintf(`UPDATE face_offs SET status = 'open', opened_at = '2026-11-18T00:00:00Z', first_person = '%s', second_person = '%s'
			WHERE number = %d`, person, person, waiting),
	} {
		if _, err := db.Exec(statement); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
			t.Fatalf("%q must break a one-at-a-time index, got %v", statement, err)
		}
	}

	group = applyKept(t, store, "", func(g *domain.Group) error { _, err := g.ClaimChampionMedia(); return err })
	group = applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.AttachChampionMedia(1, "/media/award-shows/1/champion.jpg", "AI media (codex)")
		return err
	})
	if show, _ := group.AwardShow(1); show.ChampionMedia != domain.ChampionMediaReady {
		t.Fatalf("champion media of a completed AwardShow still advances, got %+v", show)
	}
	if _, err := db.Exec("UPDATE award_shows SET champion_media = 'requested' WHERE number = 1"); err == nil || !strings.Contains(err.Error(), "permanent") {
		t.Fatalf("finished champion media is permanent, got %v", err)
	}
}

func TestEndedAwardShowsAndFaceOffsRejectAlternateKeyReplacements(t *testing.T) {
	db, store := awardStore(t)
	certify(t, store, "adalovelace", "Ada Lovelace", today)
	group := applyKept(t, store, "", func(g *domain.Group) error { return nil })
	person := group.Nominations()[0].Person

	if _, err := db.Exec(fmt.Sprintf(`
		INSERT INTO award_shows(number, kind, period, status, started_at, pacing, champion)
		VALUES(50, 'monthly', '2026-10', 'completed', '2026-11-01T00:00:00Z', 'random', '%s');
		INSERT INTO award_shows(number, kind, period, status, started_at, pacing)
		VALUES(60, 'monthly', '2026-09', 'active', '2026-10-01T00:00:00Z', 'random');
		INSERT INTO face_offs(number, show_number, round, slot, status, winner, decided_by)
		VALUES(500, 50, 1, 0, 'decided', '%s', 'votes');
		INSERT INTO face_offs(number, show_number, round, slot, status)
		VALUES(501, 50, 2, 0, 'cancelled');
		INSERT INTO face_offs(number, show_number, round, slot, status)
		VALUES(600, 60, 1, 0, 'waiting');
	`, person, person)); err != nil {
		t.Fatalf("seed childless ended rows for alternate unique key checks: %v", err)
	}
	for _, statement := range []string{
		fmt.Sprintf("INSERT OR REPLACE INTO award_shows(number, kind, period, status, started_at, pacing, champion) VALUES(99, 'monthly', '2026-10', 'completed', '2026-11-18T00:00:00Z', 'random', '%s')", person),
		fmt.Sprintf("UPDATE OR REPLACE award_shows SET number = 98, kind = 'monthly', period = '2026-10', status = 'completed', champion = '%s' WHERE number = 60", person),
		"UPDATE OR REPLACE award_shows SET number = 50 WHERE number = 60",
		"INSERT OR REPLACE INTO face_offs(number, show_number, round, slot, status) VALUES(991, 50, 1, 0, 'waiting')",
		"INSERT OR REPLACE INTO face_offs(number, show_number, round, slot, status) VALUES(992, 50, 2, 0, 'waiting')",
		"UPDATE OR REPLACE face_offs SET number = 993, show_number = 50, round = 1, slot = 0 WHERE number = 600",
		"UPDATE OR REPLACE face_offs SET show_number = 50, round = 2, slot = 0 WHERE number = 600",
		"UPDATE OR REPLACE face_offs SET number = 500 WHERE number = 600",
	} {
		if _, err := db.Exec(statement); err == nil || !strings.Contains(err.Error(), "permanent") {
			t.Fatalf("%q must be refused as permanent, got %v", statement, err)
		}
	}
	var remainingShows, remainingFaceOffs int
	if err := db.QueryRow("SELECT COUNT(*) FROM award_shows WHERE number = 50 AND status = 'completed'").Scan(&remainingShows); err != nil || remainingShows != 1 {
		t.Fatalf("childless completed show 50 must remain intact: count=%d err=%v", remainingShows, err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM face_offs WHERE number IN (500, 501) AND status IN ('decided', 'cancelled')").Scan(&remainingFaceOffs); err != nil || remainingFaceOffs != 2 {
		t.Fatalf("zero-vote decided and cancelled face-offs 500/501 must remain intact: count=%d err=%v", remainingFaceOffs, err)
	}
}

func TestFaceOffReactionSourcesPersistAndClearIndependentlyAcrossReload(t *testing.T) {
	db, store := awardStore(t)
	certify(t, store, "adalovelace", "Ada Lovelace", today)
	certify(t, store, "gracehopper", "Grace Hopper", today)
	at := today.Add(time.Hour)
	group := applyKept(t, store, "start", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", at, 1)
		return err
	})
	opening, _ := group.OpenFaceOff()

	group = applyKept(t, store, "split-sources", func(g *domain.Group) error {
		_, err := g.CountFaceOffSourceReactions(opening.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
			domain.ReactionOnCard: {alex: domain.ReactionFirst},
			domain.ReactionOnText: {blair: domain.ReactionSecond},
		}, at.Add(time.Minute))
		return err
	})
	reloadedStore, err := sqlite.NewStore(context.Background(), db, "group-test", members, awardSettings)
	if err != nil {
		t.Fatal(err)
	}
	group = applyKept(t, reloadedStore, "clear-card-only", func(g *domain.Group) error {
		_, err := g.CountFaceOffSourceReactions(opening.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
			domain.ReactionOnCard: {},
		}, at.Add(2*time.Minute))
		return err
	})
	fo, _ := group.FaceOff(opening.Number)
	if fo.Votes[alex] != domain.ChoiceNone || fo.Votes[blair] != domain.ChoiceSecond {
		t.Fatalf("clearing card reactions after reload must remove Alex and preserve Blair's text vote, got votes=%v sources=%v", fo.Votes, fo.ReactionSources)
	}
	if len(fo.ReactionSources[domain.ReactionOnCard]) != 0 || fo.ReactionSources[domain.ReactionOnText][blair] != domain.ReactionSecond {
		t.Fatalf("expected text reaction preserved and card reaction cleared, got %+v", fo.ReactionSources)
	}

	group = applyKept(t, reloadedStore, "persist-same-message-conflict", func(g *domain.Group) error {
		_, err := g.CountFaceOffSourceReactions(opening.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
			domain.ReactionOnCard: {alex: domain.ReactionFirst},
			domain.ReactionOnText: {alex: domain.ReactionConflict, blair: domain.ReactionSecond},
		}, at.Add(3*time.Minute))
		return err
	})
	conflictReloadedStore, err := sqlite.NewStore(context.Background(), db, "group-test", members, awardSettings)
	if err != nil {
		t.Fatal(err)
	}
	group = applyKept(t, conflictReloadedStore, "reload-only-check", func(g *domain.Group) error {
		_, err := g.CountFaceOffSourceReactions(opening.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
			domain.ReactionOnCard: {alex: domain.ReactionFirst},
		}, at.Add(4*time.Minute))
		return err
	})
	foConflict, _ := group.FaceOff(opening.Number)
	if foConflict.Votes[alex] != domain.ChoiceNone || foConflict.ReactionSources[domain.ReactionOnText][alex] != domain.ReactionConflict {
		t.Fatalf("persisted text conflict across reload must keep blocking card ReactionFirst, got votes=%v sources=%v", foConflict.Votes, foConflict.ReactionSources)
	}
	group = applyKept(t, conflictReloadedStore, "clear-text-conflict", func(g *domain.Group) error {
		_, err := g.CountFaceOffSourceReactions(opening.Number, map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
			domain.ReactionOnText: {blair: domain.ReactionSecond},
		}, at.Add(5*time.Minute))
		return err
	})
	foResolved, _ := group.FaceOff(opening.Number)
	if foResolved.Votes[alex] != domain.ChoiceFirst || foResolved.Votes[blair] != domain.ChoiceSecond {
		t.Fatalf("clearing text conflict after reload must restore Alex's card vote, got %+v", foResolved.Votes)
	}
}

func TestReadAwardShowStanding(t *testing.T) {
	db, store := awardStore(t)
	var earliest domain.NominationNumber
	apply(t, store, "nominate-adaking", func(g *domain.Group) error {
		outcomes, err := g.Nominate(alex, []domain.Candidate{{Spelling: "adaking", Name: "Ada King"}}, today)
		if err != nil {
			return err
		}
		earliest = outcomes[0].Number
		for _, member := range []domain.MemberID{blair, casey} {
			if _, err := g.CastVote(member, []domain.Ballot{{Vote: domain.No}}, today); err != nil {
				return err
			}
		}
		_, err = g.Finalize(alex, nil, today)
		return err
	})
	certify(t, store, "adalovelace", "Ada Lovelace", today)
	certify(t, store, "gracehopper", "Grace Hopper", today)
	certify(t, store, "alanturing", "Alan Turing", today)

	monthly, at := runShow(t, store, domain.AwardMonthly, "2026-11", today.Add(time.Hour))
	allTime, at := runShow(t, store, domain.AwardAllTime, "", at.Add(time.Hour))
	applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", at.Add(time.Hour), 21)
		return err
	})
	group := applyKept(t, store, "", func(g *domain.Group) error { _, err := g.ClaimChampionMedia(); return err })

	standing := standingOf(t, db)
	if !reflect.DeepEqual(standing.CompletedPeriods, []port.PeriodKey{{Kind: domain.AwardMonthly, Period: "2026-11"}}) {
		t.Fatalf("only completed monthly and yearly periods are read, got %+v", standing.CompletedPeriods)
	}
	if !standing.HasAwardShowHistory || len(standing.ChampionMediaRequested) != 0 {
		t.Fatalf("the Group has held AwardShows and every requested champion media was claimed, got %v %v", standing.HasAwardShowHistory, standing.ChampionMediaRequested)
	}
	if !slices.Equal(standing.ChampionMediaCreating, []domain.AwardShowNumber{monthly, allTime}) {
		t.Fatalf("both claimed champion media are being created, got %v", standing.ChampionMediaCreating)
	}
	if len(standing.RecentChampions) != 2 || standing.RecentChampions[0].Show != allTime || standing.RecentChampions[1].Show != monthly {
		t.Fatalf("recent champions come newest first, got %+v", standing.RecentChampions)
	}
	wantCounts := map[string]int{}
	for _, number := range []domain.AwardShowNumber{monthly, allTime} {
		show, _ := group.AwardShow(number)
		wantCounts[nameOf(group, show.Champion)]++
	}
	if !reflect.DeepEqual(standing.ChampionCounts, wantCounts) {
		t.Fatalf("champions are counted by name, got %v want %v", standing.ChampionCounts, wantCounts)
	}
	opening, _ := group.OpenFaceOff()
	if a, o := standing.ActiveAwardShow, standing.OpenFaceOff; a == nil || a.Number != 3 || a.Kind != domain.AwardAllTime ||
		a.Pacing != domain.AwardPacingRandom || o == nil || o.Number != opening.Number || o.Show != 3 || o.FirstName == "" || o.SecondName == "" {
		t.Fatalf("the active AwardShow and its open face-off are read, got %+v %+v", a, o)
	}

	if _, err := db.Exec(`INSERT INTO award_shows(number, kind, period, status, started_at, pacing, champion)
		SELECT 9, kind, period, 'completed', started_at, pacing, champion FROM award_shows WHERE number = ?`, monthly); err == nil ||
		(!strings.Contains(err.Error(), "UNIQUE") && !strings.Contains(err.Error(), "permanent")) {
		t.Fatalf("a second completed AwardShow for a month is refused, got %v", err)
	}

	crowned, _ := group.AwardShow(allTime)
	var championNomination domain.NominationNumber
	for _, nomination := range group.Nominations() {
		if nomination.Person == crowned.Champion {
			championNomination = nomination.Number
		}
	}
	originalNomination, original := earliest, group.Nominations()[earliest-1].Person
	apply(t, store, "propose", func(g *domain.Group) error {
		_, err := g.ProposeSameCheck(alex, domain.Ref{Number: originalNomination}, domain.Ref{Number: championNomination}, at.Add(2*time.Hour))
		return err
	})
	apply(t, store, "", func(g *domain.Group) error { _, err := g.ClaimSameChecks(); return err })
	group = applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.ResolveSameCheck(1, true, "Same person.", "codex:gpt", at.Add(3*time.Hour))
		return err
	})
	if merged, _ := group.Person(crowned.Champion); merged.MergedInto != original {
		t.Fatalf("the champion is merged into the earlier Person, got %+v", merged)
	}
	originalName := nameOf(group, original)
	if originalName != "Ada King" {
		t.Fatalf("the earlier Person stays canonical, got %q", originalName)
	}
	mergedCounts := map[string]int{}
	for _, number := range []domain.AwardShowNumber{monthly, allTime} {
		show, _ := group.AwardShow(number)
		if show.Champion == crowned.Champion {
			mergedCounts[originalName]++
			continue
		}
		mergedCounts[nameOf(group, show.Champion)]++
	}
	standing = standingOf(t, db)
	if !reflect.DeepEqual(standing.ChampionCounts, mergedCounts) || standing.RecentChampions[0].PersonName != originalName {
		t.Fatalf("a merged champion is counted under the canonical Person %q, got %v and %+v", originalName, standing.ChampionCounts, standing.RecentChampions)
	}
	if show, _ := group.AwardShow(allTime); show.Champion != crowned.Champion {
		t.Fatalf("a merge leaves the crowned Person of a completed AwardShow as recorded, got %s", show.Champion)
	}
}

func TestReadSettledPeriodsAndRequestedChampionMedia(t *testing.T) {
	db, store := awardStore(t)
	if standing := standingOf(t, db); standing.HasAwardShowHistory || standing.SettledPeriods != nil || standing.ChampionMediaRequested != nil {
		t.Fatalf("a Group that never held an AwardShow has no award history, got %+v", standing)
	}
	october := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	certify(t, store, "adalovelace", "Ada Lovelace", october)
	certify(t, store, "gracehopper", "Grace Hopper", october.Add(time.Hour))
	certify(t, store, "alanturing", "Alan Turing", today)
	certify(t, store, "katherinejohnson", "Katherine Johnson", today.Add(time.Hour))

	november, at := runShow(t, store, domain.AwardMonthly, "2026-11", today.Add(2*time.Hour))
	applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardMonthly, "2026-10", at.Add(time.Hour), 2)
		return err
	})
	if standing := standingOf(t, db); !standing.HasAwardShowHistory || !slices.Equal(standing.ChampionMediaRequested, []domain.AwardShowNumber{november}) {
		t.Fatalf("November's champion media waits to be claimed, got %+v", standing.ChampionMediaRequested)
	}
	applyKept(t, store, "cancel", func(g *domain.Group) error { _, err := g.CancelAwardShow(alex, at.Add(2*time.Hour)); return err })
	applyKept(t, store, "", func(g *domain.Group) error {
		_, err := g.StartAwardShow(alex, domain.AwardAllTime, "", at.Add(3*time.Hour), 4)
		return err
	})
	applyKept(t, store, "cancel-all-time", func(g *domain.Group) error { _, err := g.CancelAwardShow(alex, at.Add(4*time.Hour)); return err })

	standing := standingOf(t, db)
	want := []port.PeriodKey{{Kind: domain.AwardMonthly, Period: "2026-10"}, {Kind: domain.AwardMonthly, Period: "2026-11"}}
	if !reflect.DeepEqual(standing.SettledPeriods, want) {
		t.Fatalf("completed and cancelled monthly and yearly periods are settled, all-time ones are not, got %+v", standing.SettledPeriods)
	}
	if !reflect.DeepEqual(standing.CompletedPeriods, want[1:]) {
		t.Fatalf("only November completed, got %+v", standing.CompletedPeriods)
	}
}
