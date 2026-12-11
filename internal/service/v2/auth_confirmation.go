package v2

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"time"

	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func (s *Service) lockAuthUser(ctx context.Context, email string) (d.User, error) {
	u, err := s.repo.FindUserByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) || (err == nil && u.DeletedAt != nil) {
		return d.User{}, ErrUnauthorized
	}
	if err != nil {
		return d.User{}, err
	}
	u, err = s.repo.LockUser(ctx, u.ID)
	if errors.Is(err, ErrNotFound) || (err == nil && (u.DeletedAt != nil || u.Email != email)) {
		return d.User{}, ErrUnauthorized
	}
	return u, err
}

// The user lock serializes both password and code attempts with account changes.
func (s *Service) authState(ctx context.Context, userID int64, now time.Time) (d.AuthState, error) {
	state, err := s.repo.GetAuthState(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return d.AuthState{UserID: userID}, nil
	}
	if err != nil {
		return d.AuthState{}, err
	}
	if state.LockedUntil != nil && !now.Before(*state.LockedUntil) {
		state = d.AuthState{UserID: userID}
		if err = s.repo.SaveAuthState(ctx, state); err != nil {
			return d.AuthState{}, err
		}
	}
	return state, nil
}

func (s *Service) failedLogin(ctx context.Context, state d.AuthState, now time.Time) error {
	if state.FailedAttempts < s.config.AuthMaxAttempts {
		state.FailedAttempts++
	}
	if state.FailedAttempts >= s.config.AuthMaxAttempts {
		until := now.Add(s.config.AuthLockDuration)
		state.LockedUntil = &until
		if err := s.repo.DeleteAuthChallenges(ctx, state.UserID); err != nil {
			return err
		}
	}
	return s.repo.SaveAuthState(ctx, state)
}

func (s *Service) resetAuthState(ctx context.Context, state d.AuthState) error {
	if state.FailedAttempts == 0 {
		return nil
	}
	return s.repo.SaveAuthState(ctx, d.AuthState{UserID: state.UserID})
}

type codeDelivery struct {
	email     string
	challenge d.AuthChallenge
	code      string
}

// The digest is keyed and bound to both the challenge and its purpose. A
// database dump alone does not provide a way to validate a guessed code.
func (s *Service) codeDigest(c d.AuthChallenge, code string) []byte {
	mac := hmac.New(sha256.New, []byte(s.config.JWTSecret))
	fmt.Fprintf(mac, "marketplace-auth-code:%s:%s:%d:%s", c.Purpose, c.ID, c.UserID, code)
	return mac.Sum(nil)
}

func (s *Service) prepareChallenge(ctx context.Context, u d.User, purpose d.ChallengePurpose, now time.Time) (d.AuthChallenge, *codeDelivery, error) {
	current, err := s.repo.GetAuthChallenge(ctx, u.ID, purpose)
	if err == nil && now.Before(current.ExpiresAt) && now.Before(current.CreatedAt.Add(s.config.AuthResendInterval)) {
		return current, nil, nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return d.AuthChallenge{}, nil, err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return d.AuthChallenge{}, nil, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	c := d.AuthChallenge{ID: uuid.NewString(), UserID: u.ID, Purpose: purpose,
		CreatedAt: now, ExpiresAt: now.Add(s.config.AuthCodeTTL)}
	c.Digest = s.codeDigest(c, code)
	if err := s.repo.SaveAuthChallenge(ctx, c); err != nil {
		return d.AuthChallenge{}, nil, err
	}
	return c, &codeDelivery{email: u.Email, challenge: c, code: code}, nil
}

// Delivery occurs after commit. A failed delivery never produces a JWT.
func (s *Service) deliverCode(ctx context.Context, delivery *codeDelivery) error {
	if delivery == nil {
		return nil
	}
	if err := s.config.AuthMailer.SendCode(ctx, delivery.email, delivery.challenge.Purpose, delivery.challenge.ID, delivery.code, delivery.challenge.ExpiresAt); err != nil {
		// Keep the cooldown on delivery failure; this also bounds retries.
		return ErrAuthMailUnavailable
	}
	err := s.repo.MarkAuthChallengeSent(ctx, delivery.challenge.ID)
	if errors.Is(err, ErrNotFound) {
		// A later request or an account change superseded this confirmation.
		return ErrAuthMailUnavailable
	}
	return err
}

func (s *Service) IssueToken(ctx context.Context, email, password string) (d.Token, error) {
	var u d.User
	var challenge d.AuthChallenge
	var delivery *codeDelivery
	var denied bool
	err := s.repo.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = s.lockAuthUser(ctx, email)
		if err != nil {
			return err
		}
		now := s.config.Clock.Now().UTC().Truncate(time.Microsecond)
		state, err := s.authState(ctx, u.ID, now)
		if err != nil {
			return err
		}
		if state.LockedUntil != nil {
			return ErrUnauthorized
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
			// Commit the counter even though authentication was denied.
			denied = true
			return s.failedLogin(ctx, state, now)
		}
		if !s.config.EmailRequired {
			return s.resetAuthState(ctx, state)
		}
		if s.config.AuthMailer == nil {
			return ErrAuthMailUnavailable
		}
		challenge, delivery, err = s.prepareChallenge(ctx, u, d.LoginChallenge, now)
		return err
	})
	if err != nil {
		return d.Token{}, err
	}
	if denied {
		return d.Token{}, ErrUnauthorized
	}
	if s.config.EmailRequired {
		if delivery == nil && !challenge.Sent {
			return d.Token{}, ErrAuthMailUnavailable
		}
		if err := s.deliverCode(ctx, delivery); err != nil {
			return d.Token{}, err
		}
		return d.Token{ChallengeID: challenge.ID, ExpiresAt: challenge.ExpiresAt}, nil
	}
	return s.mintToken(u)
}

func (s *Service) RequestAccountRecovery(ctx context.Context, email string) error {
	if s.config.AuthMailer == nil {
		return ErrAuthMailUnavailable
	}
	var delivery *codeDelivery
	err := s.repo.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.lockAuthUser(ctx, email)
		if errors.Is(err, ErrUnauthorized) {
			return nil
		}
		if err != nil {
			return err
		}
		now := s.config.Clock.Now().UTC().Truncate(time.Microsecond)
		state, err := s.authState(ctx, u.ID, now)
		if err != nil || state.LockedUntil == nil {
			return err
		}
		_, delivery, err = s.prepareChallenge(ctx, u, d.RecoveryChallenge, now)
		return err
	})
	if err != nil {
		return err
	}
	// Return the same empty acceptance response for eligible and ineligible accounts.
	_ = s.deliverCode(ctx, delivery)
	return nil
}

func (s *Service) ConfirmToken(ctx context.Context, id, code string) (d.Token, error) {
	if !s.config.EmailRequired {
		return d.Token{}, ErrUnauthorized
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return d.Token{}, ErrUnauthorized
	}
	id = parsed.String()
	var u d.User
	var accepted bool
	err = s.repo.WithinTx(ctx, func(ctx context.Context) error {
		// Identify the owner before locking, then re-read the challenge under the
		// user lock so concurrent replacement, consumption and updates are safe.
		c, err := s.repo.FindAuthChallenge(ctx, id)
		if errors.Is(err, ErrNotFound) {
			return ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if c.Purpose != d.LoginChallenge {
			return ErrUnauthorized
		}
		u, err = s.repo.LockUser(ctx, c.UserID)
		if errors.Is(err, ErrNotFound) || (err == nil && u.DeletedAt != nil) {
			return ErrUnauthorized
		}
		if err != nil {
			return err
		}
		c, err = s.repo.GetAuthChallenge(ctx, u.ID, d.LoginChallenge)
		if errors.Is(err, ErrNotFound) {
			return ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if c.ID != id {
			return ErrUnauthorized
		}
		accepted, err = s.confirmLockedCode(ctx, c, code)
		return err
	})
	if err != nil {
		return d.Token{}, err
	}
	if !accepted {
		return d.Token{}, ErrUnauthorized
	}
	return s.mintToken(u)
}

func (s *Service) ConfirmAccountRecovery(ctx context.Context, email, code string) error {
	var accepted bool
	err := s.repo.WithinTx(ctx, func(ctx context.Context) error {
		u, err := s.lockAuthUser(ctx, email)
		if err != nil {
			return err
		}
		c, err := s.repo.GetAuthChallenge(ctx, u.ID, d.RecoveryChallenge)
		if errors.Is(err, ErrNotFound) {
			return ErrUnauthorized
		}
		if err != nil {
			return err
		}
		accepted, err = s.confirmLockedCode(ctx, c, code)
		return err
	})
	if err != nil {
		return err
	}
	if !accepted {
		return ErrUnauthorized
	}
	return nil
}

// Called under the account lock; a false result with nil error commits any
// recorded failure before the public operation returns an authentication error.
func (s *Service) confirmLockedCode(ctx context.Context, c d.AuthChallenge, code string) (bool, error) {
	now := s.config.Clock.Now().UTC().Truncate(time.Microsecond)
	if !c.Sent || !now.Before(c.ExpiresAt) || c.FailedAttempts >= s.config.AuthMaxAttempts {
		return false, nil
	}
	state, err := s.authState(ctx, c.UserID, now)
	if err != nil {
		return false, err
	}
	if (c.Purpose == d.LoginChallenge && state.LockedUntil != nil) ||
		(c.Purpose == d.RecoveryChallenge && state.LockedUntil == nil) {
		return false, nil
	}
	if !hmac.Equal(c.Digest, s.codeDigest(c, code)) {
		if c.Purpose == d.LoginChallenge {
			return false, s.failedLogin(ctx, state, now)
		}
		c.FailedAttempts++
		return false, s.repo.SaveAuthChallenge(ctx, c)
	}
	if err := s.resetAuthState(ctx, state); err != nil {
		return false, err
	}
	if err := s.repo.DeleteAuthChallenges(ctx, c.UserID); err != nil {
		return false, err
	}
	return true, nil
}
