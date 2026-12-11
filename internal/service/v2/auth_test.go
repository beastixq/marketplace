package v2_test

import (
	"context"
	"strings"
	"testing"
	"time"

	mock "github.com/beastixq/marketplace/internal/mocks/service"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/beastixq/marketplace/internal/service/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

func TestRegisterUser(t *testing.T) {
	for _, tc := range []struct {
		name      string
		role      m.UserRole
		password  string
		insertErr error
		wantErr   error
	}{
		{"buyer", m.RoleBuyer, "password1", nil, nil},
		{"seller", m.RoleSeller, "password1", nil, nil},
		{"admin not assignable", m.RoleAdmin, "password1", nil, v2.ErrValidation},
		{"analyst not assignable", m.RoleAnalyst, "password1", nil, v2.ErrValidation},
		{"exceeds bcrypt limit", m.RoleBuyer, strings.Repeat("a", 73), nil, v2.ErrValidation},
		{"duplicate email", m.RoleBuyer, "password1", v2.ErrConflict, v2.ErrConflict},
		{"insert failure", m.RoleBuyer, "password1", errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			r := mock.NewMockRepository(gomock.NewController(t))
			s := v2.New(r, nil, nil, v2.Config{BcryptCost: bcrypt.MinCost})
			cmd := d.UserRegistration{Role: tc.role, Email: "u1@example.test", Password: tc.password, FullName: "u1", Phone: value("1")}
			want := d.User{ID: 1, FullName: cmd.FullName, Email: cmd.Email, Role: tc.role, Phone: cmd.Phone}
			if tc.wantErr != v2.ErrValidation {
				r.EXPECT().InsertUser(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, user d.User) (d.User, error) {
					require.NoError(t, bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(cmd.Password)))
					persisted := user
					persisted.ID, persisted.PasswordHash = 1, ""
					require.Equal(t, want, persisted)
					user.ID = 1
					return user, tc.insertErr
				})
			}
			got, err := s.RegisterUser(ctx, cmd)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, want, got, "never return the password hash")
			}
		})
	}
}

func TestIssueToken(t *testing.T) {
	now := testTime()
	hash, err := bcrypt.GenerateFromPassword([]byte("password1"), bcrypt.MinCost)
	require.NoError(t, err)
	for _, tc := range []struct {
		name     string
		password string
		deleted  bool
		findErr  error
		wantErr  error
	}{
		{"success", "password1", false, nil, nil},
		{"no user", "password1", false, v2.ErrNotFound, v2.ErrUnauthorized},
		{"wrong password", "password2", false, nil, v2.ErrUnauthorized},
		{"deleted account", "password1", true, nil, v2.ErrUnauthorized},
		{"lookup failure", "password1", false, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := mock.NewMockRepository(gomock.NewController(t))
			s := v2.New(r, nil, nil, v2.Config{JWTSecret: "qa", TokenTTL: time.Hour, Clock: fixedClock(now)})
			user := d.User{ID: 1, Role: m.RoleBuyer, Email: "u1@example.test", PasswordHash: string(hash)}
			if tc.deleted {
				user.DeletedAt = &now
			}
			ctx := t.Context()
			tx := expectTx(r, ctx)
			r.EXPECT().FindUserByEmail(tx, user.Email).Return(user, tc.findErr)
			if tc.findErr == nil && !tc.deleted {
				r.EXPECT().LockUser(tx, user.ID).Return(user, nil)
				r.EXPECT().GetAuthState(tx, user.ID).Return(d.AuthState{}, v2.ErrNotFound)
				if tc.wantErr == v2.ErrUnauthorized {
					r.EXPECT().SaveAuthState(tx, d.AuthState{UserID: user.ID, FailedAttempts: 1}).Return(nil)
				}
			}
			token, err := s.IssueToken(ctx, user.Email, tc.password)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.NotEmpty(t, token.AccessToken)
				require.Equal(t, now.Add(time.Hour), token.ExpiresAt)
			} else {
				require.Empty(t, token.AccessToken)
			}
		})
	}
}

func TestAuthenticate(t *testing.T) {
	now := testTime()
	hash, err := bcrypt.GenerateFromPassword([]byte("password1"), bcrypt.MinCost)
	require.NoError(t, err)
	user := d.User{ID: 1, Role: m.RoleBuyer, Email: "u1@example.test", PasswordHash: string(hash)}
	for _, tc := range []struct {
		name     string
		badToken string
		blocked  bool
		readErr  error
		deleted  bool
		wantErr  error
	}{
		{name: "live role wins"},
		{name: "malformed", badToken: "malformed", wantErr: v2.ErrUnauthorized},
		{name: "wrong secret", badToken: "wrong secret", wantErr: v2.ErrUnauthorized},
		{name: "exact expiration", badToken: "expired", wantErr: v2.ErrUnauthorized},
		{name: "revoked", blocked: true, wantErr: v2.ErrUnauthorized},
		{name: "deleted user", deleted: true, wantErr: v2.ErrUnauthorized},
		{name: "missing user", readErr: v2.ErrNotFound, wantErr: v2.ErrUnauthorized},
		{name: "profile lookup failed", readErr: errPersistence, wantErr: errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			c := gomock.NewController(t)
			r := mock.NewMockRepository(c)
			revocations := mock.NewMockRevocations(c)
			cfg := v2.Config{JWTSecret: "qa", TokenTTL: time.Hour, Clock: fixedClock(now)}
			if tc.badToken == "wrong secret" {
				cfg.JWTSecret = "qa-other"
			}
			tx := expectTx(r, ctx)
			r.EXPECT().FindUserByEmail(tx, user.Email).Return(user, nil)
			r.EXPECT().LockUser(tx, user.ID).Return(user, nil)
			r.EXPECT().GetAuthState(tx, user.ID).Return(d.AuthState{}, v2.ErrNotFound)
			issued, err := v2.New(r, nil, nil, cfg).IssueToken(ctx, user.Email, "password1")
			require.NoError(t, err)
			cfg.JWTSecret = "qa"
			if tc.badToken == "expired" {
				cfg.Clock = fixedClock(issued.ExpiresAt)
			}
			if tc.badToken == "malformed" {
				issued.AccessToken = "not-a-token"
			}
			var jti string
			if tc.badToken == "" {
				revocations.EXPECT().Contains(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, id string) (bool, error) {
					_, err := uuid.Parse(id)
					require.NoError(t, err)
					jti = id
					return tc.blocked, nil
				})
				if !tc.blocked {
					current := user
					current.Role = m.RoleAnalyst
					if tc.deleted {
						current.DeletedAt = &now
					}
					r.EXPECT().GetUser(ctx, user.ID).Return(current, tc.readErr)
				}
			}
			a, claims, err := v2.New(r, revocations, nil, cfg).Authenticate(ctx, issued.AccessToken)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, actor(user.ID, m.RoleAnalyst), a)
				claims.Exp = claims.Exp.UTC()
				require.Equal(t, m.TokenClaims{UserID: user.ID, Role: m.RoleAnalyst, Exp: issued.ExpiresAt, JTI: uuid.MustParse(jti)}, claims)
			} else {
				require.Empty(t, a)
				require.Empty(t, claims)
			}
		})
	}
}

func TestRevokeCurrentToken(t *testing.T) {
	now := testTime()
	for _, tc := range []struct {
		name      string
		remaining time.Duration
		err       error
	}{
		{"remaining TTL", time.Hour, nil},
		{"already expired", -time.Second, nil},
		{"exact expiry", 0, nil},
		{"store failure", time.Hour, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			revocations := mock.NewMockRevocations(gomock.NewController(t))
			s := v2.New(nil, revocations, nil, v2.Config{Clock: fixedClock(now)})
			claims := m.TokenClaims{UserID: 1, JTI: uuid.New(), Exp: now.Add(tc.remaining)}
			if tc.remaining > 0 {
				revocations.EXPECT().Add(ctx, claims.JTI.String(), tc.remaining).Return(tc.err)
			}
			require.ErrorIs(t, s.RevokeCurrentToken(ctx, claims), tc.err)
		})
	}
}
