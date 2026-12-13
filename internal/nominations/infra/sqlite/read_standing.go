package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"gentalent/internal/nominations/domain"
	"gentalent/internal/nominations/port"
)

type Reader struct {
	db *sql.DB
}

func NewReader(db *sql.DB) Reader {
	return Reader{db: db}
}

const latestFinalizedOfEachPerson = `SELECT p.name FROM nominations n JOIN persons p ON p.id = n.person_id
	WHERE p.merged_into IS NULL AND n.merged_into IS NULL
	AND n.number = (SELECT MAX(m.number) FROM nominations m WHERE m.person_id = n.person_id AND m.merged_into IS NULL AND m.status <> 'nominated')
	AND n.status = ? ORDER BY n.number`

func (r Reader) Standing(ctx context.Context) (port.Standing, error) {
	var standing port.Standing
	open, err := r.views(ctx, "WHERE n.status = 'nominated' AND n.merged_into IS NULL")
	if err != nil {
		return port.Standing{}, err
	}
	standing.Open = open
	latest, err := r.views(ctx, "WHERE n.merged_into IS NULL AND n.number = (SELECT MAX(number) FROM nominations WHERE merged_into IS NULL)")
	if err != nil {
		return port.Standing{}, err
	}
	if len(latest) == 1 {
		standing.Latest = latest[0]
	}
	if standing.Certified, err = r.names(ctx, domain.Certified); err != nil {
		return port.Standing{}, err
	}
	if standing.Rejected, err = r.names(ctx, domain.Rejected); err != nil {
		return port.Standing{}, err
	}
	searching, err := r.views(ctx, "WHERE n.photos = 'searching'")
	if err != nil {
		return port.Standing{}, err
	}
	for _, view := range searching {
		standing.Searching = append(standing.Searching, view.Number)
	}
	if standing.WhoSearching, err = r.whoSearching(ctx); err != nil {
		return port.Standing{}, err
	}
	if standing.SameJudging, err = r.sameChecksWithStatus(ctx, domain.SameJudging); err != nil {
		return port.Standing{}, err
	}
	if standing.PendingFixes, err = r.pendingFixes(ctx); err != nil {
		return port.Standing{}, err
	}
	if standing.PendingSameChecks, err = r.sameChecksWithStatus(ctx, domain.SamePending); err != nil {
		return port.Standing{}, err
	}
	if standing.WatchableWho, err = r.watchableWho(ctx); err != nil {
		return port.Standing{}, err
	}
	name, err := r.canonicalNames(ctx)
	if err != nil {
		return port.Standing{}, err
	}
	hasAwardShows, err := r.hasTable(ctx, "award_shows")
	if err != nil {
		return port.Standing{}, err
	}
	if !hasAwardShows {
		return standing, nil
	}
	if standing.ActiveAwardShow, standing.OpenFaceOff, err = r.activeAwardShow(ctx, name); err != nil {
		return port.Standing{}, err
	}
	if standing.ChampionMediaCreating, err = r.championMediaWithStatus(ctx, domain.ChampionMediaCreating); err != nil {
		return port.Standing{}, err
	}
	if standing.ChampionMediaRequested, err = r.championMediaWithStatus(ctx, domain.ChampionMediaRequested); err != nil {
		return port.Standing{}, err
	}
	if err := r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM award_shows)").Scan(&standing.HasAwardShowHistory); err != nil {
		return port.Standing{}, fmt.Errorf("read whether any AwardShow was held: %w", err)
	}
	if standing.ChampionCounts, standing.RecentChampions, err = r.champions(ctx, name); err != nil {
		return port.Standing{}, err
	}
	if standing.CompletedPeriods, err = r.periods(ctx, "status = 'completed'"); err != nil {
		return port.Standing{}, err
	}
	if standing.SettledPeriods, err = r.periods(ctx, "status IN ('completed', 'cancelled')"); err != nil {
		return port.Standing{}, err
	}
	hasCases, err := r.hasTable(ctx, "cases")
	if err != nil {
		return port.Standing{}, err
	}
	if !hasCases {
		return standing, nil
	}
	if standing.CasesCreating, err = r.casesWithStatus(ctx, domain.CaseCreating); err != nil {
		return port.Standing{}, err
	}
	if standing.CasesRequested, err = r.casesWithStatus(ctx, domain.CaseRequested); err != nil {
		return port.Standing{}, err
	}
	hasAFK, err := r.hasTable(ctx, "member_afk")
	if err != nil {
		return port.Standing{}, err
	}
	if !hasAFK {
		return standing, nil
	}
	if standing.AFK, err = scanAFKRows(r.db.QueryContext(ctx, "SELECT member_id, afk_at FROM member_afk ORDER BY member_id")); err != nil {
		return port.Standing{}, err
	}
	return standing, nil
}

func (r Reader) canonicalNames(ctx context.Context) (func(domain.PersonID) string, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, name, COALESCE(merged_into, '') FROM persons")
	if err != nil {
		return nil, fmt.Errorf("read Persons: %w", err)
	}
	defer rows.Close()
	persons := map[domain.PersonID]domain.Person{}
	for rows.Next() {
		var person domain.Person
		if err := rows.Scan(&person.ID, &person.Name, &person.MergedInto); err != nil {
			return nil, fmt.Errorf("read Persons: %w", err)
		}
		persons[person.ID] = person
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read Persons: %w", err)
	}
	return func(id domain.PersonID) string {
		seen := map[domain.PersonID]bool{}
		for id != "" && !seen[id] {
			seen[id] = true
			person, ok := persons[id]
			if !ok {
				return ""
			}
			if person.MergedInto == "" {
				return person.Name
			}
			id = person.MergedInto
		}
		return persons[id].Name
	}, nil
}

func (r Reader) activeAwardShow(ctx context.Context, name func(domain.PersonID) string) (*port.AwardShowView, *port.FaceOffView, error) {
	var show port.AwardShowView
	switch err := r.db.QueryRowContext(ctx, "SELECT number, kind, period, pacing FROM award_shows WHERE status = 'active'").
		Scan(&show.Number, &show.Kind, &show.Period, &show.Pacing); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil, nil
	case err != nil:
		return nil, nil, fmt.Errorf("read the active AwardShow: %w", err)
	}
	if err := r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM face_offs WHERE show_number = ? AND status IN ('waiting', 'open')",
		show.Number).Scan(&show.RemainingFaceOffs); err != nil {
		return nil, nil, fmt.Errorf("count the remaining face-offs of AwardShow %d: %w", show.Number, err)
	}
	open, err := r.openFaceOff(ctx, show.Number, name)
	if err != nil || open != nil {
		return &show, open, err
	}
	var scheduledAt string
	switch err := r.db.QueryRowContext(ctx, `SELECT scheduled_at FROM face_offs WHERE show_number = ? AND status = 'waiting'
		AND COALESCE(first_person, '') <> '' AND COALESCE(second_person, '') <> '' ORDER BY round, slot, number LIMIT 1`,
		show.Number).Scan(&scheduledAt); {
	case errors.Is(err, sql.ErrNoRows):
		return &show, nil, nil
	case err != nil:
		return nil, nil, fmt.Errorf("read the next face-off of AwardShow %d: %w", show.Number, err)
	}
	show.WaitingToOpen = true
	if show.NextScheduledAt, err = parseTime(scheduledAt); err != nil {
		return nil, nil, err
	}
	return &show, nil, nil
}

func (r Reader) openFaceOff(ctx context.Context, show domain.AwardShowNumber, name func(domain.PersonID) string) (*port.FaceOffView, error) {
	view := port.FaceOffView{Show: show, Votes: map[domain.MemberID]domain.FaceOffChoice{}}
	var first, second domain.PersonID
	var openedAt, allVotedAt string
	switch err := r.db.QueryRowContext(ctx, `SELECT number, round, COALESCE(first_person, ''), COALESCE(second_person, ''),
		opened_at, all_voted_at FROM face_offs WHERE show_number = ? AND status = 'open'`, show).
		Scan(&view.Number, &view.Round, &first, &second, &openedAt, &allVotedAt); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read the open face-off of AwardShow %d: %w", show, err)
	}
	view.FirstName, view.SecondName = name(first), name(second)
	if err := parseTimeColumns(timeColumn{openedAt, &view.OpenedAt}, timeColumn{allVotedAt, &view.AllVotedAt}); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx, "SELECT member, choice FROM face_off_votes WHERE number = ?", view.Number)
	if err != nil {
		return nil, fmt.Errorf("read face-off votes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var member domain.MemberID
		var choice domain.FaceOffChoice
		if err := rows.Scan(&member, &choice); err != nil {
			return nil, fmt.Errorf("read face-off votes: %w", err)
		}
		view.Votes[member] = choice
	}
	return &view, rows.Err()
}

func (r Reader) championMediaWithStatus(ctx context.Context, status domain.ChampionMediaStatus) ([]domain.AwardShowNumber, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT number FROM award_shows WHERE champion_media = ? ORDER BY number", status)
	if err != nil {
		return nil, fmt.Errorf("read %s champion media: %w", status, err)
	}
	defer rows.Close()
	var shows []domain.AwardShowNumber
	for rows.Next() {
		var number domain.AwardShowNumber
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("read %s champion media: %w", status, err)
		}
		shows = append(shows, number)
	}
	return shows, rows.Err()
}

func (r Reader) casesWithStatus(ctx context.Context, status domain.CaseStatus) ([]domain.CaseNumber, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT number FROM cases WHERE status = ? ORDER BY number", status)
	if err != nil {
		return nil, fmt.Errorf("read %s cases: %w", status, err)
	}
	defer rows.Close()
	var numbers []domain.CaseNumber
	for rows.Next() {
		var number domain.CaseNumber
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("read %s cases: %w", status, err)
		}
		numbers = append(numbers, number)
	}
	return numbers, rows.Err()
}

func (r Reader) champions(ctx context.Context, name func(domain.PersonID) string) (map[string]int, []port.ChampionView, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT number, kind, period, COALESCE(champion, ''), ended_at FROM award_shows
		WHERE status = 'completed' ORDER BY number DESC`)
	if err != nil {
		return nil, nil, fmt.Errorf("read champions: %w", err)
	}
	defer rows.Close()
	counts := map[string]int{}
	var recent []port.ChampionView
	for rows.Next() {
		var view port.ChampionView
		var champion domain.PersonID
		var endedAt string
		if err := rows.Scan(&view.Show, &view.Kind, &view.Period, &champion, &endedAt); err != nil {
			return nil, nil, fmt.Errorf("read champions: %w", err)
		}
		if view.EndedAt, err = parseTime(endedAt); err != nil {
			return nil, nil, err
		}
		view.PersonName = name(champion)
		counts[view.PersonName]++
		recent = append(recent, view)
	}
	return counts, recent, rows.Err()
}

func (r Reader) periods(ctx context.Context, ended string) ([]port.PeriodKey, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT DISTINCT kind, period FROM award_shows
		WHERE `+ended+` AND kind IN ('monthly', 'yearly') ORDER BY kind, period`)
	if err != nil {
		return nil, fmt.Errorf("read ended award show periods: %w", err)
	}
	defer rows.Close()
	var periods []port.PeriodKey
	for rows.Next() {
		var period port.PeriodKey
		if err := rows.Scan(&period.Kind, &period.Period); err != nil {
			return nil, fmt.Errorf("read ended award show periods: %w", err)
		}
		periods = append(periods, period)
	}
	return periods, rows.Err()
}

func (r Reader) sameChecksWithStatus(ctx context.Context, status domain.SameCheckStatus) ([]domain.SameCheckNumber, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT number FROM same_checks WHERE status = ? ORDER BY number", status)
	if err != nil {
		return nil, fmt.Errorf("read %s same checks: %w", status, err)
	}
	defer rows.Close()
	var checks []domain.SameCheckNumber
	for rows.Next() {
		var number domain.SameCheckNumber
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("read %s same checks: %w", status, err)
		}
		checks = append(checks, number)
	}
	return checks, rows.Err()
}

func (r Reader) pendingFixes(ctx context.Context) ([]domain.NameFixNumber, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT number FROM name_fixes WHERE status = 'pending' ORDER BY number")
	if err != nil {
		return nil, fmt.Errorf("read pending name fixes: %w", err)
	}
	defer rows.Close()
	var fixes []domain.NameFixNumber
	for rows.Next() {
		var number domain.NameFixNumber
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("read pending name fixes: %w", err)
		}
		fixes = append(fixes, number)
	}
	return fixes, rows.Err()
}

func (r Reader) watchableWho(ctx context.Context) ([]port.WatchableWho, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT w.number, w.started_at FROM who_searches w
		LEFT JOIN who_search_reactions r ON r.number = w.number
		WHERE w.status = 'found' AND w.person_id IS NULL AND COALESCE(r.status, '') <> 'nominated'
		ORDER BY w.number`)
	if err != nil {
		return nil, fmt.Errorf("read watchable who searches: %w", err)
	}
	defer rows.Close()
	var watchable []port.WatchableWho
	for rows.Next() {
		var item port.WatchableWho
		var startedAt string
		if err := rows.Scan(&item.Number, &startedAt); err != nil {
			return nil, fmt.Errorf("read watchable who searches: %w", err)
		}
		if item.StartedAt, err = parseTime(startedAt); err != nil {
			return nil, err
		}
		watchable = append(watchable, item)
	}
	return watchable, rows.Err()
}

func (r Reader) whoSearching(ctx context.Context) ([]domain.WhoSearchNumber, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT number FROM who_searches WHERE status = 'searching' ORDER BY number")
	if err != nil {
		return nil, fmt.Errorf("read running who searches: %w", err)
	}
	defer rows.Close()
	var running []domain.WhoSearchNumber
	for rows.Next() {
		var number domain.WhoSearchNumber
		if err := rows.Scan(&number); err != nil {
			return nil, fmt.Errorf("read running who searches: %w", err)
		}
		running = append(running, number)
	}
	return running, rows.Err()
}

func (r Reader) views(ctx context.Context, where string) ([]port.NominationView, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT n.number, p.name, n.nominator, n.status, n.locked_at, n.photos
		FROM nominations n JOIN persons p ON p.id = n.person_id `+where+` ORDER BY n.number`)
	if err != nil {
		return nil, fmt.Errorf("read nominations: %w", err)
	}
	defer rows.Close()
	var views []port.NominationView
	for rows.Next() {
		var view port.NominationView
		var lockedAt string
		if err := rows.Scan(&view.Number, &view.Person, &view.Nominator, &view.Status, &lockedAt, &view.Photos); err != nil {
			return nil, fmt.Errorf("read nominations: %w", err)
		}
		if view.LockedAt, err = parseTime(lockedAt); err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read nominations: %w", err)
	}
	for i := range views {
		if views[i].Votes, err = r.votes(ctx, views[i].Number); err != nil {
			return nil, err
		}
	}
	return views, nil
}

func (r Reader) votes(ctx context.Context, number domain.NominationNumber) (map[domain.MemberID]domain.Vote, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT member, vote FROM votes WHERE number = ?", number)
	if err != nil {
		return nil, fmt.Errorf("read votes: %w", err)
	}
	defer rows.Close()
	votes := map[domain.MemberID]domain.Vote{}
	for rows.Next() {
		var member domain.MemberID
		var vote domain.Vote
		if err := rows.Scan(&member, &vote); err != nil {
			return nil, fmt.Errorf("read votes: %w", err)
		}
		votes[member] = vote
	}
	return votes, rows.Err()
}

func (r Reader) names(ctx context.Context, status domain.CertificationStatus) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, latestFinalizedOfEachPerson, status)
	if err != nil {
		return nil, fmt.Errorf("read %s Persons: %w", status, err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("read %s Persons: %w", status, err)
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

func (r Reader) hasTable(ctx context.Context, table string) (bool, error) {
	var exists bool
	if err := r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)", table).Scan(&exists); err != nil {
		return false, fmt.Errorf("check whether table %s exists: %w", table, err)
	}
	return exists, nil
}
