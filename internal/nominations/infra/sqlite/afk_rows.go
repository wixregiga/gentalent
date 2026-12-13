package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gentalent/internal/nominations/domain"
)

func loadAFK(ctx context.Context, tx *sql.Tx) (map[domain.MemberID]time.Time, error) {
	return scanAFKRows(tx.QueryContext(ctx, "SELECT member_id, afk_at FROM member_afk ORDER BY member_id"))
}

func scanAFKRows(rows *sql.Rows, err error) (map[domain.MemberID]time.Time, error) {
	if err != nil {
		return nil, fmt.Errorf("load member AFK: %w", err)
	}
	defer rows.Close()
	afk := map[domain.MemberID]time.Time{}
	for rows.Next() {
		var member domain.MemberID
		var rawAt string
		if err := rows.Scan(&member, &rawAt); err != nil {
			return nil, fmt.Errorf("load member AFK: %w", err)
		}
		at, err := parseTime(rawAt)
		if err != nil {
			return nil, err
		}
		afk[member] = at
	}
	return afk, rows.Err()
}

func saveAFK(ctx context.Context, tx *sql.Tx, before, after map[domain.MemberID]time.Time) error {
	for member := range before {
		if _, stillAFK := after[member]; stillAFK {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM member_afk WHERE member_id = ?", string(member)); err != nil {
			return fmt.Errorf("delete AFK for %s: %w", member, err)
		}
	}
	for member, at := range after {
		wasAt, existed := before[member]
		if existed && wasAt.Equal(at) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO member_afk(member_id, afk_at) VALUES(?, ?)
			ON CONFLICT(member_id) DO UPDATE SET afk_at = excluded.afk_at`,
			string(member), formatTime(at)); err != nil {
			return fmt.Errorf("save AFK for %s: %w", member, err)
		}
	}
	return nil
}
