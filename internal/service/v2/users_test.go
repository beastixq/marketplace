package v2_test

import (
	"context"
	"strings"
	"testing"

	mock "github.com/beastixq/marketplace/internal/mocks/service"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/beastixq/marketplace/internal/service/v2"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"
)

func TestUserReads(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	user := d.User{ID: buyer.UserID, Role: buyer.Role, FullName: "u1", PasswordHash: "private"}
	public := user
	public.PasswordHash = ""
	for _, tc := range []struct {
		name    string
		who     v2.Actor
		id      int64
		readErr error
		wantErr error
	}{
		{"own profile", buyer, user.ID, nil, nil},
		{"admin reads user", actor(2, m.RoleAdmin), user.ID, nil, nil},
		{"foreign profile", buyer, 2, nil, v2.ErrForbidden},
		{"missing user", buyer, user.ID, v2.ErrNotFound, v2.ErrNotFound},
		{"lookup failure", buyer, user.ID, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			if tc.wantErr != v2.ErrForbidden {
				r.EXPECT().GetUser(ctx, tc.id).Return(user, tc.readErr)
			}
			got, err := s.GetUser(ctx, tc.who, tc.id)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, public, got)
			}
		})
	}
	for _, tc := range []struct {
		name string
		role m.UserRole
		err  error
	}{
		{"admin list", m.RoleAdmin, nil},
		{"list failure", m.RoleAdmin, errPersistence},
		{"buyer list denied", m.RoleBuyer, v2.ErrForbidden},
		{"analyst list denied", m.RoleAnalyst, v2.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := useCase(t)
			ctx := t.Context()
			f := d.UserFilter{Page: d.Page{Page: 2, Limit: 5}, Role: value(m.UserRole(m.RoleBuyer)), Search: "u1"}
			if tc.role == m.RoleAdmin {
				r.EXPECT().ListUsers(ctx, f).Return(d.List[d.User]{Items: []d.User{user}, Page: 2, Limit: 5}, tc.err)
			}
			got, err := s.ListUsers(ctx, actor(2, tc.role), f)
			require.ErrorIs(t, err, tc.err)
			if err == nil {
				require.Equal(t, d.List[d.User]{Items: []d.User{public}, Page: 2, Limit: 5}, got)
			}
		})
	}
}

func TestPatchAndDeleteUser(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	admin := actor(2, m.RoleAdmin)
	user := d.User{ID: buyer.UserID, Role: buyer.Role, FullName: "u1", Email: "u1@example.test", Phone: value("1"), PasswordHash: "private"}
	full := d.UserPatch{FullName: field("u2"), Email: field("u2@example.test"), Phone: field("2"), Role: field(m.UserRole(m.RoleSeller))}
	fullUser := d.User{ID: user.ID, Role: m.RoleSeller, FullName: "u2", Email: "u2@example.test", Phone: value("2"), PasswordHash: user.PasswordHash}
	renamed := user
	renamed.FullName = "u2"
	for _, tc := range []struct {
		name     string
		who      v2.Actor
		patch    d.UserPatch
		updated  d.User
		lockErr  error
		writeErr error
		wantErr  error
	}{
		{"admin full update", admin, full, fullUser, nil, nil, nil},
		{"buyer partial update", buyer, d.UserPatch{FullName: field("u2")}, renamed, nil, nil, nil},
		{"no fields", buyer, d.UserPatch{}, d.User{}, nil, nil, v2.ErrValidation},
		{"user missing", admin, full, fullUser, v2.ErrNotFound, nil, v2.ErrNotFound},
		{"lock error", buyer, d.UserPatch{FullName: field("u2")}, renamed, errPersistence, nil, errPersistence},
		{"save error", admin, full, fullUser, nil, errPersistence, errPersistence},
		{"duplicate email", admin, full, fullUser, nil, v2.ErrConflict, v2.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := useCase(t)
			ctx := t.Context()
			if tc.patch != (d.UserPatch{}) {
				tx := expectTx(r, ctx)
				r.EXPECT().LockUser(tx, user.ID).Return(user, tc.lockErr)
				if tc.lockErr == nil {
					r.EXPECT().SaveUser(tx, tc.updated).Return(tc.updated, tc.writeErr)
					if tc.writeErr == nil && tc.patch.Email.Set && tc.patch.Email.Value != user.Email {
						r.EXPECT().DeleteAuthChallenges(tx, user.ID).Return(nil)
					}
				}
			}
			got, err := s.PatchUser(ctx, tc.who, user.ID, tc.patch)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				want := tc.updated
				want.PasswordHash = ""
				require.Equal(t, want, got)
			}
		})
	}
	for _, tc := range []struct {
		name string
		who  v2.Actor
		err  error
	}{
		{"delete own user", buyer, nil},
		{"admin deletes user", admin, nil},
		{"foreign user rejected", actor(3, m.RoleBuyer), v2.ErrForbidden},
		{"missing user", buyer, v2.ErrNotFound},
		{"delete failure", admin, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			if tc.err != v2.ErrForbidden {
				r.EXPECT().DeleteUser(ctx, user.ID).Return(tc.err)
			}
			require.ErrorIs(t, s.DeleteUser(ctx, tc.who, user.ID), tc.err)
		})
	}
}

func TestChangeCurrentPassword(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("password1"), bcrypt.MinCost)
	require.NoError(t, err)
	user := d.User{ID: 1, Role: m.RoleBuyer, FullName: "u1", PasswordHash: string(hash)}
	for _, tc := range []struct {
		name     string
		current  string
		newPass  string
		lockErr  error
		writeErr error
		wantErr  error
	}{
		{"success", "password1", "password2", nil, nil, nil},
		{"wrong current", "bad", "password2", nil, nil, v2.ErrUnauthorized},
		{"invalid new password", "password1", strings.Repeat("a", 73), nil, nil, v2.ErrValidation},
		{"missing user", "password1", "password2", v2.ErrNotFound, nil, v2.ErrNotFound},
		{"lookup failure", "password1", "password2", errPersistence, nil, errPersistence},
		{"save failure", "password1", "password2", nil, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			r := mock.NewMockRepository(gomock.NewController(t))
			s := v2.New(r, nil, nil, v2.Config{BcryptCost: bcrypt.MinCost})
			if tc.wantErr != v2.ErrValidation {
				tx := expectTx(r, ctx)
				r.EXPECT().LockUser(tx, user.ID).Return(user, tc.lockErr)
				if tc.lockErr == nil && tc.wantErr != v2.ErrUnauthorized {
					r.EXPECT().SaveUser(tx, gomock.Any()).DoAndReturn(func(_ context.Context, updated d.User) (d.User, error) {
						require.NoError(t, bcrypt.CompareHashAndPassword([]byte(updated.PasswordHash), []byte(tc.newPass)))
						got := updated
						got.PasswordHash = user.PasswordHash
						require.Equal(t, user, got, "only the hash changes")
						return updated, tc.writeErr
					})
					if tc.writeErr == nil {
						r.EXPECT().DeleteAuthChallenges(tx, user.ID).Return(nil)
					}
				}
			}
			require.ErrorIs(t, s.ChangeCurrentPassword(ctx, actor(user.ID, user.Role), tc.current, tc.newPass), tc.wantErr)
		})
	}
}
