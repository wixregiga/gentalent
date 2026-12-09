package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"gentalent/internal/nominations/domain"
)

func loadCases(ctx context.Context, tx *sql.Tx) ([]domain.Case, error) {
	rows, err := tx.QueryContext(ctx, `SELECT number, first_person, second_person, requested_by, requested_at, context,
		status, text, first_photo, second_photo, provider FROM cases ORDER BY number`)
	if err != nil {
		return nil, fmt.Errorf("load cases: %w", err)
	}
	defer rows.Close()
	var cases []domain.Case
	for rows.Next() {
		var item domain.Case
		var requestedAt string
		if err := rows.Scan(&item.Number, &item.First, &item.Second, &item.RequestedBy, &requestedAt, &item.Context,
			&item.Status, &item.Text, &item.FirstPhoto, &item.SecondPhoto, &item.Provider); err != nil {
			return nil, fmt.Errorf("load cases: %w", err)
		}
		if item.RequestedAt, err = parseTime(requestedAt); err != nil {
			return nil, fmt.Errorf("load Case %d: %w", item.Number, err)
		}
		cases = append(cases, item)
	}
	return cases, rows.Err()
}

func saveCases(ctx context.Context, tx *sql.Tx, before, after []domain.Case) error {
	known := map[domain.CaseNumber]domain.Case{}
	for _, item := range before {
		known[item.Number] = item
	}
	for _, item := range after {
		was, existed := known[item.Number]
		if err := saveCase(ctx, tx, was, existed, item); err != nil {
			return fmt.Errorf("save Case %d: %w", item.Number, err)
		}
	}
	return nil
}

func saveCase(ctx context.Context, tx *sql.Tx, was domain.Case, existed bool, after domain.Case) error {
	if !existed {
		_, err := tx.ExecContext(ctx, `INSERT INTO cases(number, first_person, second_person, requested_by, requested_at, context,
			status, text, first_photo, second_photo, provider) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			after.Number, after.First, after.Second, after.RequestedBy, formatTime(after.RequestedAt), after.Context,
			after.Status, after.Text, after.FirstPhoto, after.SecondPhoto, after.Provider)
		return err
	}
	if caseUnchanged(was, after) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE cases SET status = ?, text = ?, first_photo = ?, second_photo = ?, provider = ?
		WHERE number = ?`, after.Status, after.Text, after.FirstPhoto, after.SecondPhoto, after.Provider, after.Number)
	return err
}

func caseUnchanged(was, after domain.Case) bool {
	return was.Status == after.Status && was.Text == after.Text && was.FirstPhoto == after.FirstPhoto &&
		was.SecondPhoto == after.SecondPhoto && was.Provider == after.Provider
}

func nullableCase(number domain.CaseNumber) sql.NullInt64 {
	if number == 0 {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(number), Valid: true}
}
