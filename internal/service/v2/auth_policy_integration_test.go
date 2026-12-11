//go:build integration

package v2_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/beastixq/marketplace/internal/service/v2"
	"github.com/stretchr/testify/require"
)

func TestAuthLockout_Integration(t *testing.T) {
	f := fresh(t)
	user := must(f.repository.GetUser(f.ctx, f.buyer.UserID))

	for i := 0; i < 5; i++ {
		_, err := f.s.IssueToken(f.ctx, user.Email, "wrong-password")
		require.ErrorIs(t, err, v2.ErrUnauthorized)
	}
	// A separately constructed service must observe the same stored lock.
	s := v2.New(f.repository, nil, nil, f.cfg)
	_, err := s.IssueToken(f.ctx, user.Email, "password1")
	require.ErrorIs(t, err, v2.ErrUnauthorized)

	f.clock.Set(f.clock.Now().Add(15*time.Minute - time.Second))
	_, err = f.s.IssueToken(f.ctx, user.Email, "password1")
	require.ErrorIs(t, err, v2.ErrUnauthorized)
	f.clock.Set(f.clock.Now().Add(time.Second))
	_, err = f.s.IssueToken(f.ctx, user.Email, "password1")
	require.NoError(t, err)
}

func TestConfiguredAuthPolicy_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	cfg := f.cfg
	cfg.AuthMaxAttempts, cfg.AuthLockDuration = 7, 20*time.Minute
	cfg.AuthCodeTTL, cfg.AuthResendInterval = 3*time.Minute, 30*time.Second
	s := v2.New(f.repository, nil, nil, cfg)
	for range 6 {
		_, err := s.IssueToken(f.ctx, u.Email, "wrong-password")
		require.ErrorIs(t, err, v2.ErrUnauthorized)
	}
	state := must(f.repository.GetAuthState(f.ctx, u.ID))
	require.Equal(t, 6, state.FailedAttempts)
	require.Nil(t, state.LockedUntil)
	_, err := s.IssueToken(f.ctx, u.Email, "wrong-password")
	require.ErrorIs(t, err, v2.ErrUnauthorized)
	state = must(f.repository.GetAuthState(f.ctx, u.ID))
	require.Equal(t, 7, state.FailedAttempts)
	require.NotNil(t, state.LockedUntil)
	require.WithinDuration(t, f.clock.Now().Add(20*time.Minute), *state.LockedUntil, 0)
	f.clock.Set(*state.LockedUntil)
	_, err = s.IssueToken(f.ctx, u.Email, "password1")
	require.NoError(t, err)

	mailer := &authMailRecorder{}
	cfg.EmailRequired, cfg.AuthMailer = true, mailer
	s = v2.New(f.repository, nil, nil, cfg)
	first := must(s.IssueToken(f.ctx, u.Email, "password1"))
	require.WithinDuration(t, f.clock.Now().Add(3*time.Minute), first.ExpiresAt, 0)
	f.clock.Set(f.clock.Now().Add(29 * time.Second))
	require.Equal(t, first.ChallengeID, must(s.IssueToken(f.ctx, u.Email, "password1")).ChallengeID)
	f.clock.Set(f.clock.Now().Add(time.Second))
	second := must(s.IssueToken(f.ctx, u.Email, "password1"))
	require.NotEqual(t, first.ChallengeID, second.ChallengeID)
	require.WithinDuration(t, f.clock.Now().Add(3*time.Minute), second.ExpiresAt, 0)
	require.Len(t, mailer.messages, 2)
}

func TestAuthStoragePermissions_Integration(t *testing.T) {
	f := fresh(t)
	var usage, stateRead, challengeRead, catalogRead bool
	err := f.pool.QueryRow(f.ctx, `SELECT
		has_schema_privilege('marketplace_reader', 'authentication', 'USAGE'),
		has_table_privilege('marketplace_reader', 'authentication.auth_state', 'SELECT'),
		has_table_privilege('marketplace_reader', 'authentication.auth_challenges', 'SELECT'),
		has_table_privilege('marketplace_reader', 'public.products', 'SELECT')`).Scan(&usage, &stateRead, &challengeRead, &catalogRead)
	require.NoError(t, err)
	require.False(t, usage)
	require.False(t, stateRead)
	require.False(t, challengeRead)
	require.True(t, catalogRead)
}

type deliveredCode struct {
	id      string
	code    string
	purpose d.ChallengePurpose
}

// SMTP delivery is exercised by the actual Mailpit E2E suite. Here the
// controlled clock and captured messages isolate the persistence boundaries.
type authMailRecorder struct {
	messages []deliveredCode
	err      error
}

func (m *authMailRecorder) SendCode(_ context.Context, _ string, purpose d.ChallengePurpose, id, code string, _ time.Time) error {
	m.messages = append(m.messages, deliveredCode{id: id, code: code, purpose: purpose})
	return m.err
}

func emailService(f *fixture, mailer v2.AuthMailer) *v2.Service {
	cfg := f.cfg
	cfg.EmailRequired, cfg.AuthMailer = true, mailer
	return v2.New(f.repository, nil, nil, cfg)
}

func TestAuthChallengeLifetimeAndConsumption_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	mailer := &authMailRecorder{}
	s := emailService(f, mailer)

	first := must(s.IssueToken(f.ctx, u.Email, "password1"))
	if first.AccessToken != "" || first.ChallengeID == "" {
		t.Fatal("first factor must return only a challenge")
	}
	repeated := must(s.IssueToken(f.ctx, u.Email, "password1"))
	require.Equal(t, first.ChallengeID, repeated.ChallengeID)
	require.Len(t, mailer.messages, 1)

	f.clock.Set(f.clock.Now().Add(time.Minute))
	second := must(s.IssueToken(f.ctx, u.Email, "password1"))
	require.NotEqual(t, first.ChallengeID, second.ChallengeID)
	require.Len(t, mailer.messages, 2)
	_, err := s.ConfirmToken(f.ctx, first.ChallengeID, mailer.messages[0].code)
	require.ErrorIs(t, err, v2.ErrUnauthorized)

	f.clock.Set(second.ExpiresAt)
	_, err = s.ConfirmToken(f.ctx, second.ChallengeID, mailer.messages[1].code)
	require.ErrorIs(t, err, v2.ErrUnauthorized)

	third := must(s.IssueToken(f.ctx, u.Email, "password1"))
	code := mailer.messages[2].code
	// A challenge can authorize just one session even when requests overlap.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			token, err := s.ConfirmToken(f.ctx, third.ChallengeID, code)
			if err == nil && token.AccessToken == "" {
				err = errors.New("successful confirmation did not issue a token")
			}
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes, rejected := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else {
			require.ErrorIs(t, err, v2.ErrUnauthorized)
			rejected++
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, rejected)
}

func TestAuthChallengeInvalidatedByCredentialChanges_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	mailer := &authMailRecorder{}
	s := emailService(f, mailer)

	first := must(s.IssueToken(f.ctx, u.Email, "password1"))
	require.NoError(t, s.ChangeCurrentPassword(f.ctx, f.buyer, "password1", "password2"))
	_, err := s.ConfirmToken(f.ctx, first.ChallengeID, mailer.messages[0].code)
	require.ErrorIs(t, err, v2.ErrUnauthorized)

	second := must(s.IssueToken(f.ctx, u.Email, "password2"))
	newEmail := "changed-" + u.Email
	_, err = s.PatchUser(f.ctx, f.buyer, u.ID, d.UserPatch{Email: field(newEmail)})
	require.NoError(t, err)
	_, err = s.ConfirmToken(f.ctx, second.ChallengeID, mailer.messages[1].code)
	require.ErrorIs(t, err, v2.ErrUnauthorized)

	third := must(s.IssueToken(f.ctx, newEmail, "password2"))
	require.NoError(t, s.DeleteUser(f.ctx, f.buyer, u.ID))
	_, err = s.ConfirmToken(f.ctx, third.ChallengeID, mailer.messages[2].code)
	require.ErrorIs(t, err, v2.ErrUnauthorized)
}

func TestAuthDeliveryFailureDoesNotIssueToken_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	mailer := &authMailRecorder{err: errors.New("SMTP unavailable")}
	s := emailService(f, mailer)
	result, err := s.IssueToken(f.ctx, u.Email, "password1")
	require.ErrorIs(t, err, v2.ErrAuthMailUnavailable)
	require.Empty(t, result.AccessToken)
	require.Empty(t, result.ChallengeID)
	// A new service instance must respect the persisted failed delivery and cooldown.
	s = emailService(f, mailer)
	result, err = s.IssueToken(f.ctx, u.Email, "password1")
	require.ErrorIs(t, err, v2.ErrAuthMailUnavailable)
	require.Empty(t, result.ChallengeID)
	require.Len(t, mailer.messages, 1)
	require.False(t, must(f.repository.FindAuthChallenge(f.ctx, mailer.messages[0].id)).Sent)

	f.clock.Set(f.clock.Now().Add(time.Minute))
	mailer.err = nil
	result = must(s.IssueToken(f.ctx, u.Email, "password1"))
	require.Len(t, mailer.messages, 2)
	require.NotEqual(t, mailer.messages[0].id, result.ChallengeID)
	require.True(t, must(f.repository.FindAuthChallenge(f.ctx, result.ChallengeID)).Sent)
	token := must(s.ConfirmToken(f.ctx, result.ChallengeID, mailer.messages[1].code))
	require.NotEmpty(t, token.AccessToken)
}

type authMailFunc func(context.Context, string, d.ChallengePurpose, string, string, time.Time) error

func (fn authMailFunc) SendCode(ctx context.Context, email string, purpose d.ChallengePurpose, id, code string, expiresAt time.Time) error {
	return fn(ctx, email, purpose, id, code, expiresAt)
}

func TestAuthDeliveryReplacedDuringSend_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	finish := func() { releaseOnce.Do(func() { close(release) }) }
	firstService := emailService(f, authMailFunc(func(ctx context.Context, _ string, _ d.ChallengePurpose, _, _ string, _ time.Time) error {
		close(started)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}))
	ctx, cancel := context.WithTimeout(f.ctx, 5*time.Second)
	firstResult := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	defer func() {
		finish()
		cancel()
		wg.Wait()
	}()
	go func() {
		defer wg.Done()
		_, err := firstService.IssueToken(ctx, u.Email, "password1")
		firstResult <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first delivery did not start")
	}
	mailer := &authMailRecorder{}
	secondService := emailService(f, mailer)
	_, err := secondService.IssueToken(ctx, u.Email, "password1")
	require.ErrorIs(t, err, v2.ErrAuthMailUnavailable)
	require.Empty(t, mailer.messages)
	f.clock.Set(f.clock.Now().Add(time.Minute))
	second := must(secondService.IssueToken(ctx, u.Email, "password1"))
	finish()
	select {
	case err := <-firstResult:
		require.ErrorIs(t, err, v2.ErrAuthMailUnavailable)
	case <-ctx.Done():
		t.Fatal("first delivery did not finish")
	}
	require.Len(t, mailer.messages, 1)
	token := must(secondService.ConfirmToken(f.ctx, second.ChallengeID, mailer.messages[0].code))
	require.NotEmpty(t, token.AccessToken)
}

func TestAuthRecoveryDeliveryFailureKeepsUniformResponse_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	mailer := &authMailRecorder{err: errors.New("SMTP unavailable")}
	s := emailService(f, mailer)
	for range 5 {
		_, err := s.IssueToken(f.ctx, u.Email, "wrong-password")
		require.ErrorIs(t, err, v2.ErrUnauthorized)
	}
	require.NoError(t, s.RequestAccountRecovery(f.ctx, u.Email))
	require.NoError(t, s.RequestAccountRecovery(f.ctx, u.Email))
	require.Len(t, mailer.messages, 1)
	require.False(t, must(f.repository.FindAuthChallenge(f.ctx, mailer.messages[0].id)).Sent)
	f.clock.Set(f.clock.Now().Add(time.Minute))
	mailer.err = nil
	require.NoError(t, s.RequestAccountRecovery(f.ctx, u.Email))
	require.Len(t, mailer.messages, 2)
	require.True(t, must(f.repository.FindAuthChallenge(f.ctx, mailer.messages[1].id)).Sent)
	require.NoError(t, s.ConfirmAccountRecovery(f.ctx, u.Email, mailer.messages[1].code))
}

func TestAuthRecoveryLifetime_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	mailer := &authMailRecorder{}
	s := emailService(f, mailer)
	for range 5 {
		_, err := s.IssueToken(f.ctx, u.Email, "wrong-password")
		require.ErrorIs(t, err, v2.ErrUnauthorized)
	}
	require.NoError(t, s.RequestAccountRecovery(f.ctx, u.Email))
	require.NoError(t, s.RequestAccountRecovery(f.ctx, u.Email))
	require.Len(t, mailer.messages, 1)
	f.clock.Set(f.clock.Now().Add(5 * time.Minute))
	require.ErrorIs(t, s.ConfirmAccountRecovery(f.ctx, u.Email, mailer.messages[0].code), v2.ErrUnauthorized)

	require.NoError(t, s.RequestAccountRecovery(f.ctx, u.Email))
	require.Len(t, mailer.messages, 2)
	require.NoError(t, s.ConfirmAccountRecovery(f.ctx, u.Email, mailer.messages[1].code))
	require.ErrorIs(t, s.ConfirmAccountRecovery(f.ctx, u.Email, mailer.messages[1].code), v2.ErrUnauthorized)
	result := must(s.IssueToken(f.ctx, u.Email, "password1"))
	if result.ChallengeID == "" || result.AccessToken != "" {
		t.Fatal("recovery must not replace subsequent email authentication")
	}
}
