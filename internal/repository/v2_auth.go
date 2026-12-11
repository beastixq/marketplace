package repository

import (
	"context"
	"errors"

	sq "github.com/Masterminds/squirrel"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5"
)

func (r *V2Repository) GetAuthState(ctx context.Context, id int64) (d.AuthState, error) {
	return v2One(ctx, r, v2Select("user_id", "failed_attempts", "locked_until").From("authentication.auth_state").Where(sq.Eq{"user_id": id}), func(row pgx.Row) (d.AuthState, error) {
		var state d.AuthState
		err := row.Scan(&state.UserID, &state.FailedAttempts, &state.LockedUntil)
		return state, err
	})
}

func (r *V2Repository) SaveAuthState(ctx context.Context, state d.AuthState) error {
	if err := v2RequireTx(ctx); err != nil {
		return err
	}
	return r.exec(ctx, v2Insert("authentication.auth_state").Columns("user_id", "failed_attempts", "locked_until").
		Values(state.UserID, state.FailedAttempts, state.LockedUntil).
		Suffix("ON CONFLICT (user_id) DO UPDATE SET failed_attempts = EXCLUDED.failed_attempts, locked_until = EXCLUDED.locked_until"))
}

func scanAuthChallenge(row pgx.Row) (d.AuthChallenge, error) {
	var v d.AuthChallenge
	err := row.Scan(&v.ID, &v.UserID, &v.Purpose, &v.Digest, &v.CreatedAt, &v.ExpiresAt, &v.FailedAttempts, &v.Sent)
	return v, err
}

func authChallengeQuery() sq.SelectBuilder {
	return v2Select("id", "user_id", "purpose", "digest", "created_at", "expires_at", "failed_attempts", "sent").From("authentication.auth_challenges")
}

func (r *V2Repository) GetAuthChallenge(ctx context.Context, userID int64, purpose d.ChallengePurpose) (d.AuthChallenge, error) {
	return v2One(ctx, r, authChallengeQuery().Where(sq.Eq{"user_id": userID, "purpose": purpose}), scanAuthChallenge)
}

func (r *V2Repository) FindAuthChallenge(ctx context.Context, id string) (d.AuthChallenge, error) {
	return v2One(ctx, r, authChallengeQuery().Where(sq.Eq{"id": id}), scanAuthChallenge)
}

func (r *V2Repository) SaveAuthChallenge(ctx context.Context, c d.AuthChallenge) error {
	if err := v2RequireTx(ctx); err != nil {
		return err
	}
	return r.exec(ctx, v2Insert("authentication.auth_challenges").Columns("id", "user_id", "purpose", "digest", "created_at", "expires_at", "failed_attempts", "sent").
		Values(c.ID, c.UserID, c.Purpose, c.Digest, c.CreatedAt, c.ExpiresAt, c.FailedAttempts, c.Sent).
		Suffix("ON CONFLICT (user_id, purpose) DO UPDATE SET id = EXCLUDED.id, digest = EXCLUDED.digest, created_at = EXCLUDED.created_at, expires_at = EXCLUDED.expires_at, failed_attempts = EXCLUDED.failed_attempts, sent = EXCLUDED.sent"))
}

func (r *V2Repository) MarkAuthChallengeSent(ctx context.Context, id string) error {
	return r.exec(ctx, v2Update("authentication.auth_challenges").Set("sent", true).Where(sq.Eq{"id": id}))
}

func (r *V2Repository) DeleteAuthChallenges(ctx context.Context, userID int64) error {
	if err := v2RequireTx(ctx); err != nil {
		return err
	}
	err := r.exec(ctx, v2Delete("authentication.auth_challenges").Where(sq.Eq{"user_id": userID}))
	if errors.Is(err, s.ErrNotFound) {
		return nil
	}
	return err
}
