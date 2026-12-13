package sqlite

import (
	"context"
	"database/sql"
	"fmt"
)

func Migrations() []func(context.Context, *sql.Tx) error {
	return []func(context.Context, *sql.Tx) error{
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, schema); err != nil {
				return fmt.Errorf("create the nominations schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if err := giveEveryPersonAnOpaqueID(ctx, tx); err != nil {
				return fmt.Errorf("give every Person an opaque ID: %w", err)
			}
			if _, err := tx.ExecContext(ctx, nameFixSchema); err != nil {
				return fmt.Errorf("create the name fix schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, whoSearchSchema); err != nil {
				return fmt.Errorf("create the who search schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, sameSchema); err != nil {
				return fmt.Errorf("create the same check schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, awardShowSchema); err != nil {
				return fmt.Errorf("create the award show schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, caseSchema); err != nil {
				return fmt.Errorf("create the cases schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, renominationSchema); err != nil {
				return fmt.Errorf("create the renomination schema: %w", err)
			}
			return nil
		},
		func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, afkSchema); err != nil {
				return fmt.Errorf("create the AFK schema: %w", err)
			}
			return nil
		},
	}
}
