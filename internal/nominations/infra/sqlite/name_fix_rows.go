package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"

	"gentalent/internal/nominations/domain"
)

func loadNameFixes(ctx context.Context, tx *sql.Tx) ([]domain.NameFix, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number, nomination, person_id, from_name, to_name, spelling, proposer, with_photos,
		proposed_at, status, ended_at FROM name_fixes ORDER BY number`)
	if err != nil {
		return nil, fmt.Errorf("load name fixes: %w", err)
	}
	defer rows.Close()
	var fixes []domain.NameFix
	index := map[domain.NameFixNumber]int{}
	for rows.Next() {
		fix := domain.NameFix{
			Answers:   map[domain.MemberID]domain.Vote{},
			Reactions: map[domain.MemberID]domain.Vote{},
		}
		var proposedAt, endedAt string
		if err := rows.Scan(&fix.Number, &fix.Nomination, &fix.Person, &fix.From, &fix.To, &fix.Spelling, &fix.Proposer,
			&fix.WithPhotos, &proposedAt, &fix.Status, &endedAt); err != nil {
			return nil, fmt.Errorf("load name fixes: %w", err)
		}
		if fix.ProposedAt, err = parseTime(proposedAt); err != nil {
			return nil, err
		}
		if fix.EndedAt, err = parseTime(endedAt); err != nil {
			return nil, err
		}
		index[fix.Number] = len(fixes)
		fixes = append(fixes, fix)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load name fixes: %w", err)
	}
	if err := loadFixVotes(ctx, tx, "name_fix_answers", func(number domain.NameFixNumber, member domain.MemberID, answer domain.Vote) {
		fixes[index[number]].Answers[member] = answer
	}); err != nil {
		return nil, err
	}
	if err := loadFixVotes(ctx, tx, "name_fix_reactions", func(number domain.NameFixNumber, member domain.MemberID, answer domain.Vote) {
		fixes[index[number]].Reactions[member] = answer
	}); err != nil {
		return nil, err
	}
	return fixes, nil
}

func loadFixVotes(ctx context.Context, tx *sql.Tx, table string, put func(domain.NameFixNumber, domain.MemberID, domain.Vote)) error {
	rows, err := tx.QueryContext(ctx, "SELECT number, member, answer FROM "+table)
	if err != nil {
		return fmt.Errorf("load %s: %w", table, err)
	}
	defer rows.Close()
	for rows.Next() {
		var number domain.NameFixNumber
		var member domain.MemberID
		var answer domain.Vote
		if err := rows.Scan(&number, &member, &answer); err != nil {
			return fmt.Errorf("load %s: %w", table, err)
		}
		put(number, member, answer)
	}
	return rows.Err()
}

func saveNameFixes(ctx context.Context, tx *sql.Tx, before, after []domain.NameFix) error {
	known := map[domain.NameFixNumber]domain.NameFix{}
	for _, fix := range before {
		known[fix.Number] = fix
	}
	for _, fix := range after {
		was, existed := known[fix.Number]
		if err := saveNameFix(ctx, tx, was, existed, fix); err != nil {
			return fmt.Errorf("save name fix %d: %w", fix.Number, err)
		}
	}
	return nil
}

func saveNameFix(ctx context.Context, tx *sql.Tx, was domain.NameFix, existed bool, after domain.NameFix) error {
	if !existed {
		if err := insertNameFix(ctx, tx, after); err != nil {
			return err
		}
		was = domain.NameFix{
			Status:    domain.NameFixPending,
			Answers:   map[domain.MemberID]domain.Vote{},
			Reactions: map[domain.MemberID]domain.Vote{},
		}
	} else if !sameProposal(was, after) {
		return fmt.Errorf("a name fix keeps what it proposed")
	}
	if !maps.Equal(was.Answers, after.Answers) {
		if err := replaceFixVotes(ctx, tx, "name_fix_answers", after.Number, after.Answers); err != nil {
			return err
		}
	}
	if !maps.Equal(was.Reactions, after.Reactions) {
		if err := replaceFixVotes(ctx, tx, "name_fix_reactions", after.Number, after.Reactions); err != nil {
			return err
		}
	}
	if was.Status == after.Status && was.EndedAt.Equal(after.EndedAt) {
		return nil
	}
	_, err := tx.ExecContext(ctx, "UPDATE name_fixes SET status = ?, ended_at = ? WHERE number = ?",
		after.Status, formatTime(after.EndedAt), after.Number)
	return err
}

func sameProposal(was, after domain.NameFix) bool {
	return was.Nomination == after.Nomination && was.Person == after.Person && was.From == after.From && was.To == after.To &&
		was.Spelling == after.Spelling && was.Proposer == after.Proposer && was.WithPhotos == after.WithPhotos &&
		was.ProposedAt.Equal(after.ProposedAt)
}

func insertNameFix(ctx context.Context, tx *sql.Tx, fix domain.NameFix) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO name_fixes(number, nomination, person_id, from_name, to_name, spelling, proposer,
		with_photos, proposed_at, status) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		fix.Number, fix.Nomination, fix.Person, fix.From, fix.To, fix.Spelling, fix.Proposer, fix.WithPhotos,
		formatTime(fix.ProposedAt), domain.NameFixPending)
	return err
}

func replaceFixVotes(ctx context.Context, tx *sql.Tx, table string, number domain.NameFixNumber, answers map[domain.MemberID]domain.Vote) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE number = ?", number); err != nil {
		return err
	}
	for _, member := range slices.Sorted(maps.Keys(answers)) {
		if _, err := tx.ExecContext(ctx, "INSERT INTO "+table+"(number, member, answer) VALUES(?, ?, ?)",
			number, member, answers[member]); err != nil {
			return err
		}
	}
	return nil
}
