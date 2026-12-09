package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"time"

	"gentalent/internal/nominations/domain"
)

type timeColumn struct {
	text string
	into *time.Time
}

func parseTimeColumns(columns ...timeColumn) error {
	for _, column := range columns {
		parsed, err := parseTime(column.text)
		if err != nil {
			return err
		}
		*column.into = parsed
	}
	return nil
}

func loadAwardShows(ctx context.Context, tx *sql.Tx) ([]domain.AwardShow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number, kind, period, status, started_by, started_at, ended_at, pacing,
		pacing_deadline, COALESCE(champion, ''), champion_media, champion_media_path, champion_media_provider
		FROM award_shows ORDER BY number`)
	if err != nil {
		return nil, fmt.Errorf("load award shows: %w", err)
	}
	defer rows.Close()
	var shows []domain.AwardShow
	index := map[domain.AwardShowNumber]int{}
	for rows.Next() {
		var show domain.AwardShow
		var startedAt, endedAt, pacingDeadline string
		if err := rows.Scan(&show.Number, &show.Kind, &show.Period, &show.Status, &show.StartedBy, &startedAt, &endedAt,
			&show.Pacing, &pacingDeadline, &show.Champion, &show.ChampionMedia, &show.ChampionMediaPath,
			&show.ChampionMediaProvider); err != nil {
			return nil, fmt.Errorf("load award shows: %w", err)
		}
		if err := parseTimeColumns(timeColumn{startedAt, &show.StartedAt}, timeColumn{endedAt, &show.EndedAt},
			timeColumn{pacingDeadline, &show.PacingDeadline}); err != nil {
			return nil, fmt.Errorf("load AwardShow %d: %w", show.Number, err)
		}
		index[show.Number] = len(shows)
		shows = append(shows, show)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load award shows: %w", err)
	}
	entrants, err := tx.QueryContext(ctx, "SELECT show_number, position, person_id FROM award_show_entrants ORDER BY show_number, position")
	if err != nil {
		return nil, fmt.Errorf("load award show entrants: %w", err)
	}
	defer entrants.Close()
	for entrants.Next() {
		var number domain.AwardShowNumber
		var position int
		var person domain.PersonID
		if err := entrants.Scan(&number, &position, &person); err != nil {
			return nil, fmt.Errorf("load award show entrants: %w", err)
		}
		show := &shows[index[number]]
		if position != len(show.Entrants) {
			return nil, fmt.Errorf("AwardShow %d has no entrant at position %d", number, len(show.Entrants))
		}
		show.Entrants = append(show.Entrants, person)
	}
	return shows, entrants.Err()
}

func loadFaceOffs(ctx context.Context, tx *sql.Tx) ([]domain.FaceOff, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number, show_number, round, slot, COALESCE(first_person, ''),
		COALESCE(second_person, ''), first_from, second_from, status, scheduled_at, opened_at, all_voted_at, decided_at,
		COALESCE(winner, ''), decided_by, COALESCE(case_number, 0) FROM face_offs ORDER BY number`)
	if err != nil {
		return nil, fmt.Errorf("load face-offs: %w", err)
	}
	defer rows.Close()
	var faceOffs []domain.FaceOff
	index := map[domain.FaceOffNumber]int{}
	for rows.Next() {
		faceOff := domain.FaceOff{
			Votes:           map[domain.MemberID]domain.FaceOffChoice{},
			VoteSources:     map[domain.MemberID]domain.VoteSource{},
			Reactions:       map[domain.MemberID]domain.FaceOffChoice{},
			ReactionSources: map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{},
		}
		var scheduledAt, openedAt, allVotedAt, decidedAt string
		if err := rows.Scan(&faceOff.Number, &faceOff.Show, &faceOff.Round, &faceOff.Slot, &faceOff.First, &faceOff.Second,
			&faceOff.FirstFrom, &faceOff.SecondFrom, &faceOff.Status, &scheduledAt, &openedAt, &allVotedAt, &decidedAt,
			&faceOff.Winner, &faceOff.DecidedBy, &faceOff.Case); err != nil {
			return nil, fmt.Errorf("load face-offs: %w", err)
		}
		if err := parseTimeColumns(timeColumn{scheduledAt, &faceOff.ScheduledAt}, timeColumn{openedAt, &faceOff.OpenedAt},
			timeColumn{allVotedAt, &faceOff.AllVotedAt}, timeColumn{decidedAt, &faceOff.DecidedAt}); err != nil {
			return nil, fmt.Errorf("load FaceOff %d: %w", faceOff.Number, err)
		}
		index[faceOff.Number] = len(faceOffs)
		faceOffs = append(faceOffs, faceOff)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load face-offs: %w", err)
	}
	if err := eachFaceOffVote(ctx, tx, func(number domain.FaceOffNumber, member domain.MemberID, choice domain.FaceOffChoice, source domain.VoteSource) {
		faceOffs[index[number]].Votes[member] = choice
		faceOffs[index[number]].VoteSources[member] = source
	}); err != nil {
		return nil, err
	}
	if err := eachFaceOffReaction(ctx, tx, func(number domain.FaceOffNumber, source domain.FaceOffReactionSource, member domain.MemberID, state domain.FaceOffReactionState) {
		sources := faceOffs[index[number]].ReactionSources
		if sources[source] == nil {
			sources[source] = map[domain.MemberID]domain.FaceOffReactionState{}
		}
		sources[source][member] = state
	}); err != nil {
		return nil, err
	}
	for i := range faceOffs {
		faceOffs[i].Reactions = domain.CombinedFaceOffReactions(faceOffs[i].ReactionSources)
	}
	return faceOffs, nil
}

func eachFaceOffVote(ctx context.Context, tx *sql.Tx, put func(domain.FaceOffNumber, domain.MemberID, domain.FaceOffChoice, domain.VoteSource)) error {
	rows, err := tx.QueryContext(ctx, "SELECT number, member, choice, source FROM face_off_votes")
	if err != nil {
		return fmt.Errorf("load face_off_votes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var number domain.FaceOffNumber
		var member domain.MemberID
		var choice domain.FaceOffChoice
		var source domain.VoteSource
		if err := rows.Scan(&number, &member, &choice, &source); err != nil {
			return fmt.Errorf("load face_off_votes: %w", err)
		}
		put(number, member, choice, source)
	}
	return rows.Err()
}

func eachFaceOffReaction(ctx context.Context, tx *sql.Tx, put func(domain.FaceOffNumber, domain.FaceOffReactionSource, domain.MemberID, domain.FaceOffReactionState)) error {
	rows, err := tx.QueryContext(ctx, "SELECT number, source, member, choice FROM face_off_reactions")
	if err != nil {
		return fmt.Errorf("load face_off_reactions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var number domain.FaceOffNumber
		var source domain.FaceOffReactionSource
		var member domain.MemberID
		var state domain.FaceOffReactionState
		if err := rows.Scan(&number, &source, &member, &state); err != nil {
			return fmt.Errorf("load face_off_reactions: %w", err)
		}
		put(number, source, member, state)
	}
	return rows.Err()
}

func saveAwardShows(ctx context.Context, tx *sql.Tx, before, after []domain.AwardShow) error {
	known := map[domain.AwardShowNumber]domain.AwardShow{}
	for _, show := range before {
		known[show.Number] = show
	}
	for _, show := range after {
		was, existed := known[show.Number]
		if err := saveAwardShow(ctx, tx, was, existed, show); err != nil {
			return fmt.Errorf("save AwardShow %d: %w", show.Number, err)
		}
	}
	return nil
}

func saveAwardShow(ctx context.Context, tx *sql.Tx, was domain.AwardShow, existed bool, after domain.AwardShow) error {
	if !existed {
		if _, err := tx.ExecContext(ctx, `INSERT INTO award_shows(number, kind, period, status, started_by, started_at, pacing,
			pacing_deadline) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
			after.Number, after.Kind, after.Period, domain.AwardShowActive, after.StartedBy, formatTime(after.StartedAt),
			after.Pacing, formatTime(after.PacingDeadline)); err != nil {
			return err
		}
		was = domain.AwardShow{
			Number: after.Number, Kind: after.Kind, Period: after.Period, Status: domain.AwardShowActive,
			StartedBy: after.StartedBy, StartedAt: after.StartedAt, Pacing: after.Pacing, PacingDeadline: after.PacingDeadline,
		}
	} else if !awardShowStart(was, after) {
		return fmt.Errorf("an AwardShow keeps how it started")
	}
	if err := saveEntrants(ctx, tx, after.Number, was.Entrants, after.Entrants); err != nil {
		return err
	}
	if was.Status != after.Status || !was.EndedAt.Equal(after.EndedAt) || was.Champion != after.Champion {
		if _, err := tx.ExecContext(ctx, "UPDATE award_shows SET status = ?, ended_at = ?, champion = ? WHERE number = ?",
			after.Status, formatTime(after.EndedAt), nullable(string(after.Champion)), after.Number); err != nil {
			return err
		}
	}
	if was.ChampionMedia == after.ChampionMedia && was.ChampionMediaPath == after.ChampionMediaPath &&
		was.ChampionMediaProvider == after.ChampionMediaProvider {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE award_shows SET champion_media = ?, champion_media_path = ?, champion_media_provider = ?
		WHERE number = ?`, after.ChampionMedia, after.ChampionMediaPath, after.ChampionMediaProvider, after.Number)
	return err
}

func awardShowStart(was, after domain.AwardShow) bool {
	return was.Kind == after.Kind && was.Period == after.Period && was.StartedBy == after.StartedBy &&
		was.StartedAt.Equal(after.StartedAt) && was.Pacing == after.Pacing && was.PacingDeadline.Equal(after.PacingDeadline)
}

func saveEntrants(ctx context.Context, tx *sql.Tx, show domain.AwardShowNumber, before, after []domain.PersonID) error {
	for position, person := range after {
		switch {
		case position >= len(before):
			if _, err := tx.ExecContext(ctx, "INSERT INTO award_show_entrants(show_number, position, person_id) VALUES(?, ?, ?)",
				show, position, person); err != nil {
				return fmt.Errorf("enter Person %s: %w", person, err)
			}
		case before[position] != person:
			if _, err := tx.ExecContext(ctx, "UPDATE award_show_entrants SET person_id = ? WHERE show_number = ? AND position = ?",
				person, show, position); err != nil {
				return fmt.Errorf("move entrant %d to Person %s: %w", position, person, err)
			}
		}
	}
	if len(before) <= len(after) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM award_show_entrants WHERE show_number = ? AND position >= ?", show, len(after)); err != nil {
		return fmt.Errorf("drop merged entrants: %w", err)
	}
	return nil
}

func saveFaceOffs(ctx context.Context, tx *sql.Tx, before, after []domain.FaceOff) error {
	known := map[domain.FaceOffNumber]domain.FaceOff{}
	for _, faceOff := range before {
		known[faceOff.Number] = faceOff
	}
	for _, faceOff := range after {
		was, existed := known[faceOff.Number]
		if err := saveFaceOff(ctx, tx, was, existed, faceOff); err != nil {
			return fmt.Errorf("save FaceOff %d: %w", faceOff.Number, err)
		}
	}
	return nil
}

func saveFaceOff(ctx context.Context, tx *sql.Tx, was domain.FaceOff, existed bool, after domain.FaceOff) error {
	if !existed {
		if _, err := tx.ExecContext(ctx, `INSERT INTO face_offs(number, show_number, round, slot, first_person, second_person,
			first_from, second_from, status) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			after.Number, after.Show, after.Round, after.Slot, nullable(string(after.First)), nullable(string(after.Second)),
			after.FirstFrom, after.SecondFrom, domain.FaceOffWaiting); err != nil {
			return err
		}
		was = domain.FaceOff{
			Number: after.Number, Show: after.Show, Round: after.Round, Slot: after.Slot, First: after.First, Second: after.Second,
			FirstFrom: after.FirstFrom, SecondFrom: after.SecondFrom, Status: domain.FaceOffWaiting,
			ReactionSources: map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{},
		}
	} else if !faceOffSeat(was, after) {
		return fmt.Errorf("a FaceOff keeps its place in the bracket")
	}
	if !maps.Equal(was.Votes, after.Votes) || !maps.Equal(was.VoteSources, after.VoteSources) {
		if err := replaceFaceOffVotes(ctx, tx, after); err != nil {
			return err
		}
	}
	wasSources := effectiveReactionSources(was)
	afterSources := effectiveReactionSources(after)
	if !reactionSourcesEqual(wasSources, afterSources) {
		if err := replaceFaceOffReactions(ctx, tx, after.Number, afterSources); err != nil {
			return err
		}
	}
	if faceOffUnchanged(was, after) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE face_offs SET first_person = ?, second_person = ?, status = ?, scheduled_at = ?,
		opened_at = ?, all_voted_at = ?, decided_at = ?, winner = ?, decided_by = ?, case_number = ? WHERE number = ?`,
		nullable(string(after.First)), nullable(string(after.Second)), after.Status, formatTime(after.ScheduledAt),
		formatTime(after.OpenedAt), formatTime(after.AllVotedAt), formatTime(after.DecidedAt), nullable(string(after.Winner)),
		after.DecidedBy, nullableCase(after.Case), after.Number)
	return err
}

func faceOffSeat(was, after domain.FaceOff) bool {
	return was.Show == after.Show && was.Round == after.Round && was.Slot == after.Slot &&
		was.FirstFrom == after.FirstFrom && was.SecondFrom == after.SecondFrom
}

func faceOffUnchanged(was, after domain.FaceOff) bool {
	return was.First == after.First && was.Second == after.Second && was.Status == after.Status &&
		was.ScheduledAt.Equal(after.ScheduledAt) && was.OpenedAt.Equal(after.OpenedAt) && was.AllVotedAt.Equal(after.AllVotedAt) &&
		was.DecidedAt.Equal(after.DecidedAt) && was.Winner == after.Winner && was.DecidedBy == after.DecidedBy && was.Case == after.Case
}

func replaceFaceOffVotes(ctx context.Context, tx *sql.Tx, faceOff domain.FaceOff) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM face_off_votes WHERE number = ?", faceOff.Number); err != nil {
		return err
	}
	for _, member := range slices.Sorted(maps.Keys(faceOff.Votes)) {
		source := faceOff.VoteSources[member]
		if source == "" {
			source = domain.VoteByText
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO face_off_votes(number, member, choice, source) VALUES(?, ?, ?, ?)",
			faceOff.Number, member, faceOff.Votes[member], source); err != nil {
			return err
		}
	}
	return nil
}

func effectiveReactionSources(faceOff domain.FaceOff) map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState {
	if faceOff.ReactionSources != nil {
		return faceOff.ReactionSources
	}
	if len(faceOff.Reactions) == 0 {
		return map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{}
	}
	textStates := make(map[domain.MemberID]domain.FaceOffReactionState, len(faceOff.Reactions))
	for member, choice := range faceOff.Reactions {
		switch choice {
		case domain.ChoiceFirst:
			textStates[member] = domain.ReactionFirst
		case domain.ChoiceSecond:
			textStates[member] = domain.ReactionSecond
		}
	}
	return map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState{
		domain.ReactionOnText: textStates,
	}
}

func reactionSourcesEqual(a, b map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState) bool {
	for _, source := range []domain.FaceOffReactionSource{domain.ReactionOnText, domain.ReactionOnCard} {
		if !maps.Equal(a[source], b[source]) {
			return false
		}
	}
	return true
}

func replaceFaceOffReactions(ctx context.Context, tx *sql.Tx, number domain.FaceOffNumber, sources map[domain.FaceOffReactionSource]map[domain.MemberID]domain.FaceOffReactionState) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM face_off_reactions WHERE number = ?", number); err != nil {
		return err
	}
	for _, source := range slices.Sorted(maps.Keys(sources)) {
		states := sources[source]
		for _, member := range slices.Sorted(maps.Keys(states)) {
			if _, err := tx.ExecContext(ctx, "INSERT INTO face_off_reactions(number, source, member, choice) VALUES(?, ?, ?, ?)",
				number, source, member, states[member]); err != nil {
				return err
			}
		}
	}
	return nil
}
