package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"gentalent/internal/nominations/domain"
)

func loadWhoSearches(ctx context.Context, tx *sql.Tx) ([]domain.WhoSearch, error) {
	rows, err := tx.QueryContext(ctx, `SELECT w.number, w.searcher, w.description, w.started_at, w.status, w.figure_name, w.figure_spelling,
		w.blurb, w.source, w.photo, w.provider, COALESCE(w.person_id, ''),
		COALESCE(r.liked_at, ''), COALESCE(r.liked_emoji, ''), COALESCE(r.status, ''), COALESCE(r.nomination, 0)
		FROM who_searches w LEFT JOIN who_search_reactions r ON r.number = w.number
		ORDER BY w.number`)
	if err != nil {
		return nil, fmt.Errorf("load who searches: %w", err)
	}
	defer rows.Close()
	var searches []domain.WhoSearch
	for rows.Next() {
		var search domain.WhoSearch
		var startedAt, likedAt string
		figure := &search.Figure
		if err := rows.Scan(&search.Number, &search.By, &search.Description, &startedAt, &search.Status, &figure.Name, &figure.Spelling,
			&figure.Blurb, &figure.Source, &figure.Photo, &figure.Provider, &figure.Person,
			&likedAt, &search.LikedEmoji, &search.ReactionStatus, &search.Nomination); err != nil {
			return nil, fmt.Errorf("load who searches: %w", err)
		}
		if search.StartedAt, err = parseTime(startedAt); err != nil {
			return nil, err
		}
		if search.LikedAt, err = parseTime(likedAt); err != nil {
			return nil, err
		}
		searches = append(searches, search)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load who searches: %w", err)
	}
	return searches, nil
}

func saveWhoSearches(ctx context.Context, tx *sql.Tx, before, after []domain.WhoSearch) error {
	known := map[domain.WhoSearchNumber]domain.WhoSearch{}
	for _, search := range before {
		known[search.Number] = search
	}
	for _, search := range after {
		was, existed := known[search.Number]
		if err := saveWhoSearch(ctx, tx, was, existed, search); err != nil {
			return fmt.Errorf("save who search %d: %w", search.Number, err)
		}
	}
	return nil
}

func saveWhoSearch(ctx context.Context, tx *sql.Tx, was domain.WhoSearch, existed bool, after domain.WhoSearch) error {
	if !existed {
		_, err := tx.ExecContext(ctx, `INSERT INTO who_searches(number, searcher, description, started_at, status) VALUES(?, ?, ?, ?, ?)`,
			after.Number, after.By, after.Description, formatTime(after.StartedAt), after.Status)
		if err != nil {
			return err
		}
		was = domain.WhoSearch{Number: after.Number, By: after.By, Description: after.Description, StartedAt: after.StartedAt, Status: after.Status}
	} else if was.By != after.By || was.Description != after.Description || !was.StartedAt.Equal(after.StartedAt) {
		return fmt.Errorf("a who search keeps who asked, what they asked and when")
	}
	if was.Status != after.Status || was.Figure != after.Figure {
		figure := after.Figure
		if _, err := tx.ExecContext(ctx, `UPDATE who_searches SET status = ?, figure_name = ?, figure_spelling = ?, blurb = ?, source = ?,
			photo = ?, provider = ?, person_id = ? WHERE number = ?`,
			after.Status, figure.Name, figure.Spelling, figure.Blurb, figure.Source, figure.Photo, figure.Provider,
			nullable(string(figure.Person)), after.Number); err != nil {
			return err
		}
	}
	if was.LikedAt.Equal(after.LikedAt) && was.LikedEmoji == after.LikedEmoji &&
		was.ReactionStatus == after.ReactionStatus && was.Nomination == after.Nomination {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO who_search_reactions(number, liked_at, liked_emoji, status, nomination)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(number) DO UPDATE SET
		liked_at = excluded.liked_at, liked_emoji = excluded.liked_emoji,
		status = excluded.status, nomination = excluded.nomination`,
		after.Number, formatTime(after.LikedAt), after.LikedEmoji, after.ReactionStatus, after.Nomination)
	return err
}
