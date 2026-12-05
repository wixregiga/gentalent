package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"

	"gentalent/internal/nominations/domain"
)

func loadSameChecks(ctx context.Context, tx *sql.Tx) ([]domain.SameCheck, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number, original_person, duplicate_person, original_nomination,
		duplicate_nomination, mode, proposer, proposed_at, status, reason, provider, ended_at
		FROM same_checks ORDER BY number`)
	if err != nil {
		return nil, fmt.Errorf("load same checks: %w", err)
	}
	defer rows.Close()
	var checks []domain.SameCheck
	index := map[domain.SameCheckNumber]int{}
	for rows.Next() {
		check := domain.SameCheck{
			Answers:   map[domain.MemberID]domain.Vote{},
			Reactions: map[domain.MemberID]domain.Vote{},
		}
		var proposedAt, endedAt string
		if err := rows.Scan(&check.Number, &check.Original, &check.Duplicate, &check.OriginalNomination,
			&check.DuplicateNomination, &check.Mode, &check.Proposer, &proposedAt, &check.Status,
			&check.Reason, &check.Provider, &endedAt); err != nil {
			return nil, fmt.Errorf("load same checks: %w", err)
		}
		if check.ProposedAt, err = parseTime(proposedAt); err != nil {
			return nil, err
		}
		if check.EndedAt, err = parseTime(endedAt); err != nil {
			return nil, err
		}
		index[check.Number] = len(checks)
		checks = append(checks, check)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load same checks: %w", err)
	}
	if err := loadSameVotes(ctx, tx, "same_check_answers", func(number domain.SameCheckNumber, member domain.MemberID, answer domain.Vote) {
		checks[index[number]].Answers[member] = answer
	}); err != nil {
		return nil, err
	}
	if err := loadSameVotes(ctx, tx, "same_check_reactions", func(number domain.SameCheckNumber, member domain.MemberID, answer domain.Vote) {
		checks[index[number]].Reactions[member] = answer
	}); err != nil {
		return nil, err
	}
	return checks, nil
}

func loadSameVotes(ctx context.Context, tx *sql.Tx, table string, put func(domain.SameCheckNumber, domain.MemberID, domain.Vote)) error {
	rows, err := tx.QueryContext(ctx, "SELECT number, member, answer FROM "+table)
	if err != nil {
		return fmt.Errorf("load %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var number domain.SameCheckNumber
		var member domain.MemberID
		var answer domain.Vote
		if err := rows.Scan(&number, &member, &answer); err != nil {
			return fmt.Errorf("load %s: %w", table, err)
		}
		put(number, member, answer)
	}
	return rows.Err()
}

func saveSameChecks(ctx context.Context, tx *sql.Tx, before, after []domain.SameCheck) error {
	known := map[domain.SameCheckNumber]domain.SameCheck{}
	for _, check := range before {
		known[check.Number] = check
	}
	for _, check := range after {
		was, existed := known[check.Number]
		if err := saveSameCheck(ctx, tx, was, existed, check); err != nil {
			return fmt.Errorf("save same check %d: %w", check.Number, err)
		}
	}
	return nil
}

func saveSameCheck(ctx context.Context, tx *sql.Tx, was domain.SameCheck, existed bool, after domain.SameCheck) error {
	if !existed {
		initial := domain.SameRequested
		if after.Mode == domain.SameModeVote {
			initial = domain.SamePending
		}
		if err := insertSameCheck(ctx, tx, after, initial); err != nil {
			return err
		}
		was = domain.SameCheck{
			Status:    initial,
			Answers:   map[domain.MemberID]domain.Vote{},
			Reactions: map[domain.MemberID]domain.Vote{},
		}
	} else if !sameCheckProposal(was, after) {
		return fmt.Errorf("a same check keeps what it proposed")
	}
	if !maps.Equal(was.Answers, after.Answers) {
		if err := replaceSameVotes(ctx, tx, "same_check_answers", after.Number, after.Answers); err != nil {
			return err
		}
	}
	if !maps.Equal(was.Reactions, after.Reactions) {
		if err := replaceSameVotes(ctx, tx, "same_check_reactions", after.Number, after.Reactions); err != nil {
			return err
		}
	}
	if was.Status == after.Status && was.Reason == after.Reason && was.Provider == after.Provider && was.EndedAt.Equal(after.EndedAt) {
		return nil
	}
	_, err := tx.ExecContext(ctx, "UPDATE same_checks SET status = ?, reason = ?, provider = ?, ended_at = ? WHERE number = ?",
		after.Status, after.Reason, after.Provider, formatTime(after.EndedAt), after.Number)
	return err
}

func sameCheckProposal(was, after domain.SameCheck) bool {
	return was.Original == after.Original && was.Duplicate == after.Duplicate &&
		was.OriginalNomination == after.OriginalNomination && was.DuplicateNomination == after.DuplicateNomination &&
		was.Mode == after.Mode && was.Proposer == after.Proposer && was.ProposedAt.Equal(after.ProposedAt)
}

func insertSameCheck(ctx context.Context, tx *sql.Tx, check domain.SameCheck, initial domain.SameCheckStatus) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO same_checks(number, original_person, duplicate_person, original_nomination,
		duplicate_nomination, mode, proposer, proposed_at, status) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		check.Number, check.Original, check.Duplicate, check.OriginalNomination, check.DuplicateNomination,
		check.Mode, check.Proposer, formatTime(check.ProposedAt), initial)
	return err
}

func replaceSameVotes(ctx context.Context, tx *sql.Tx, table string, number domain.SameCheckNumber, votes map[domain.MemberID]domain.Vote) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE number = ?", number); err != nil {
		return err
	}
	for _, member := range slices.Sorted(maps.Keys(votes)) {
		if _, err := tx.ExecContext(ctx, "INSERT INTO "+table+"(number, member, answer) VALUES(?, ?, ?)",
			number, member, votes[member]); err != nil {
			return err
		}
	}
	return nil
}
