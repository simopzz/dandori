package db

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type userKey struct{}

func WithUser(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userKey{}, userID)
}

// UserID's `ok` is false when `ctx` carries none.
func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userKey{}).(string)
	return id, ok
}

// AsUser runs `fn` as Supabase's authenticated role, with the User's id as the claims'
// sub, so row-level security shows `fn` only that User's rows, whatever its queries
// filter. It commits if `fn` returns nil. Every query on an owned table runs in one.
func AsUser(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) error) error {
	userID, ok := UserID(ctx)
	if !ok {
		return errors.New("db.AsUser: no signed-in User")
	}
	claims, err := json.Marshal(map[string]string{"sub": userID, "role": "authenticated"})
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// One round trip, as PostgREST does: set_config('role', …, true) is SET
		// LOCAL ROLE.
		if _, err := tx.Exec(ctx, "SELECT set_config('role', 'authenticated', true), set_config('request.jwt.claims', $1, true)", string(claims)); err != nil {
			return fmt.Errorf("act as the User: %w", err)
		}
		return fn(tx)
	})
}

// ValueAsUser is what `fn` returns, run as AsUser runs it.
func ValueAsUser[T any](ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) (T, error)) (value T, err error) {
	err = AsUser(ctx, pool, func(tx pgx.Tx) error {
		value, err = fn(tx)
		return err
	})
	return value, err
}

// UserIDs runs as the app's own role, outside AsUser, so it sees every User.
func UserIDs(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT id::text FROM "user" ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
