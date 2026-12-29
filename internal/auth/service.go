// Package auth signs in by magic link through Supabase Auth, for the few Users invited
// from its dashboard (ADR-0015). It keeps Supabase's session in cookies and puts the
// signed-in User on each request's context, which db.AsUser runs their queries as.
package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	"github.com/simopzz/dandori/internal/clock"
	"github.com/simopzz/dandori/internal/db"
)

type Config struct {
	// SupabaseURL is https://<ref>.supabase.co.
	SupabaseURL    string
	PublishableKey string
}

type Tokens struct {
	Access  string
	Refresh string
}

// ErrBadLink is a magic link Supabase Auth won't redeem: expired, or
// already used.
var ErrBadLink = errors.New("the link has expired or was already used")

var ErrSignedOut = errors.New("signed out")

type Service struct {
	pool     *pgxpool.Pool
	supabase *supabase
	clock    clock.Clock
}

func New(pool *pgxpool.Pool, cfg Config, c clock.Clock, tp trace.TracerProvider) *Service {
	return &Service{pool: pool, supabase: newSupabase(cfg, c, tp), clock: c}
}

// SendMagicLink emails a magic link leading to `redirectTo`, if `email` was invited.
// Whether it was is never told: Supabase refusing an email is no error, even a rate
// limit, which it applies only to invited emails. Only failing to reach Supabase is.
func (s *Service) SendMagicLink(ctx context.Context, email, redirectTo string) error {
	if err := s.supabase.sendMagicLink(ctx, email, redirectTo); !refused(err) {
		return err
	}
	return nil
}

// Redeem creates the User at their first sign-in.
func (s *Service) Redeem(ctx context.Context, tokenHash, linkType string) (Tokens, error) {
	sess, err := s.supabase.verify(ctx, tokenHash, linkType)
	if tokenRefused(err) {
		return Tokens{}, ErrBadLink
	}
	if err != nil {
		return Tokens{}, err
	}
	ctx = db.WithUser(ctx, sess.User.ID)
	err = db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		return saveUser(ctx, tx, sess.User.ID, sess.User.Email, s.clock.Now())
	})
	if err != nil {
		return Tokens{}, fmt.Errorf("save the User: %w", err)
	}
	return Tokens{Access: sess.AccessToken, Refresh: sess.RefreshToken}, nil
}

// Authenticate refreshes an expired session: `renewed` are the Tokens to keep in place of
// `tokens`. It is ErrSignedOut when they sign no one in any more; failing to reach
// Supabase, or its rate limit, is another error, which signs no one out.
func (s *Service) Authenticate(ctx context.Context, tokens Tokens) (userID string, renewed *Tokens, err error) {
	userID, err = s.supabase.check(ctx, tokens.Access)
	switch {
	case err == nil:
		return userID, nil, nil
	case errors.Is(err, errNoKeys):
		return "", nil, err
	case !errors.Is(err, errExpired) || tokens.Refresh == "":
		return "", nil, ErrSignedOut
	}
	sess, err := s.supabase.refresh(ctx, tokens.Refresh)
	if tokenRefused(err) {
		return "", nil, ErrSignedOut
	}
	if err != nil {
		return "", nil, fmt.Errorf("refresh the session: %w", err)
	}
	userID, err = s.supabase.check(ctx, sess.AccessToken)
	if err != nil {
		return "", nil, fmt.Errorf("check the refreshed session: %w", err)
	}
	return userID, &Tokens{Access: sess.AccessToken, Refresh: sess.RefreshToken}, nil
}

// SignOut refreshes an expired access token first: Supabase takes only a live one.
func (s *Service) SignOut(ctx context.Context, tokens Tokens) error {
	_, renewed, err := s.Authenticate(ctx, tokens)
	if errors.Is(err, ErrSignedOut) {
		return nil
	}
	if err != nil {
		return err
	}
	if renewed != nil {
		tokens = *renewed
	}
	return s.supabase.signOut(ctx, tokens.Access)
}

func (s *Service) Email(ctx context.Context) (string, error) {
	var email string
	err := db.AsUser(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		email, err = loadEmail(ctx, tx)
		return err
	})
	return email, err
}
