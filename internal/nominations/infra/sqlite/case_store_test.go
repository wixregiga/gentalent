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
)

func caseStore(t *testing.T) (*sqlite.Store, sqlite.Reader) {
	t.Helper()
	db := migrated(t)
	s := awardSettings
	s.AwardShowPacing = domain.AwardPacingImmediate
	s.AllowFaceOffCase = true
	store, err := sqlite.NewStore(context.Background(), db, "group-test", members, s)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store, sqlite.NewReader(db)
}

func TestCasePersistsAcrossFaceOffCloseAndStanding(t *testing.T) {
	ctx := context.Background()
	store, reader := caseStore(t)
	nov := time.Date(2026, 11, 10, 15, 0, 0, 0, time.UTC)
	showAt := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	certify(t, store, "adalovelace", "Ada Lovelace", nov)
	certify(t, store, "gracehopper", "Grace Hopper", nov.Add(time.Hour))

	var faceOffNumber domain.FaceOffNumber
	apply(t, store, "start-show", func(g *domain.Group) error {
		out, err := g.StartAwardShow(alex, domain.AwardMonthly, "2026-11", showAt, 7)
		faceOffNumber = out.Opened
		return err
	})

	var caseNumber domain.CaseNumber
	apply(t, store, "request-case", func(g *domain.Group) error {
		c, fo, err := g.RequestFaceOffCase(blair, "November 2026 Award Show", showAt.Add(time.Minute))
		if err != nil {
			return err
		}
		caseNumber = c.Number
		if fo.Case != c.Number {
			t.Fatalf("expected FaceOff.Case=%d, got %d", c.Number, fo.Case)
		}
		return nil
	})

	standing, err := reader.Standing(ctx)
	if err != nil {
		t.Fatalf("Standing: %v", err)
	}
	if !slices.Equal(standing.CasesRequested, []domain.CaseNumber{caseNumber}) {
		t.Fatalf("expected CasesRequested=[%d], got %v", caseNumber, standing.CasesRequested)
	}

	apply(t, store, "", func(g *domain.Group) error {
		claimed, err := g.ClaimCases()
		if err != nil || len(claimed) != 1 {
			t.Fatalf("ClaimCases: %+v, err=%v", claimed, err)
		}
		return nil
	})
	standing, err = reader.Standing(ctx)
	if err != nil {
		t.Fatalf("Standing: %v", err)
	}
	if !slices.Equal(standing.CasesCreating, []domain.CaseNumber{caseNumber}) || len(standing.CasesRequested) != 0 {
		t.Fatalf("expected CasesCreating=[%d], requested=[], got creating=%v requested=%v",
			caseNumber, standing.CasesCreating, standing.CasesRequested)
	}

	apply(t, store, "close-faceoff", func(g *domain.Group) error {
		for i, voter := range members {
			if _, err := g.CastFaceOffVote(voter, faceOffNumber, domain.ChoiceFirst, showAt.Add(time.Duration(i+2)*time.Minute)); err != nil {
				return err
			}
		}
		_, closed, err := g.CloseDueFaceOff(showAt.Add(6*time.Minute), 99)
		if err != nil || !closed {
			t.Fatalf("expected FaceOff to close: closed=%v err=%v", closed, err)
		}
		return nil
	})

	var finished domain.Case
	apply(t, store, "", func(g *domain.Group) error {
		var err error
		finished, err = g.FinishCase(caseNumber, "Both icons, Ada takes it.", "/tmp/1.jpg", "/tmp/2.jpg", "agy:gemini")
		return err
	})

	reloaded := loaded(t, store)
	gotCase, ok := reloaded.Case(caseNumber)
	if !ok || !reflect.DeepEqual(gotCase, finished) {
		t.Fatalf("reloaded Case mismatch:\ngot  %+v\nwant %+v", gotCase, finished)
	}
	fo, ok := reloaded.FaceOff(faceOffNumber)
	if !ok || fo.Case != caseNumber {
		t.Fatalf("reloaded FaceOff lost Case reference: %+v", fo)
	}
}

func TestMigrationSixUpgradesFromFiveAndProtectsEndedCases(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nominations.sqlite3")
	db := openDatabase(t, path)

	migrateBetween(t, db, 0, 5)
	if _, err := db.ExecContext(ctx, "INSERT INTO meta(key, value) VALUES('group', 'group-test')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO persons(id, name) VALUES('p1', 'Ada'), ('p2', 'Grace')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO award_shows(number, kind, period, status, started_by, started_at, pacing)
		VALUES(1, 'monthly', '2026-11', 'active', 'alex', '2026-12-01T00:00:00Z', 'immediate')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO face_offs(number, show_number, round, slot, first_person, second_person, status, opened_at)
		VALUES(1, 1, 1, 0, 'p1', 'p2', 'open', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}

	migrateBetween(t, db, 5, len(sqlite.Migrations()))

	s := awardSettings
	s.AllowFaceOffCase = true
	store, err := sqlite.NewStore(ctx, db, "group-test", members, s)
	if err != nil {
		t.Fatalf("NewStore after migration 6: %v", err)
	}
	apply(t, store, "req", func(g *domain.Group) error {
		c, _, err := g.RequestFaceOffCase(alex, "November 2026 Award Show", time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC))
		if err != nil {
			return err
		}
		if _, err := g.ClaimCases(); err != nil {
			return err
		}
		_, err = g.FinishCase(c.Number, "Ada edges out Grace.", "", "", "agy:gemini")
		return err
	})

	if _, err := db.ExecContext(ctx, "UPDATE cases SET text = 'tampered' WHERE number = 1"); err == nil || !strings.Contains(err.Error(), "Ended cases are permanent") {
		t.Fatalf("expected ended-case update trigger, got %v", err)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM cases WHERE number = 1"); err == nil || !strings.Contains(err.Error(), "Cases are permanent") {
		t.Fatalf("expected case delete trigger, got %v", err)
	}
}
