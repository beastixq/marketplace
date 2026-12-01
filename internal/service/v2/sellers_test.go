package v2_test

import (
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/stretchr/testify/require"
)

func TestSellerReads(t *testing.T) {
	seller := actor(1, m.RoleSeller)
	profile := d.Seller{ID: 2, UserID: seller.UserID, CompanyName: "s1"}
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"found", nil},
		{"missing", svc.ErrNotFound},
		{"lookup failure", errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			want := profile
			if tc.err != nil {
				want = d.Seller{}
			}
			r.EXPECT().GetSeller(ctx, profile.ID).Return(want, tc.err)
			r.EXPECT().FindSellerByUser(ctx, seller.UserID).Return(want, tc.err)
			got, err := s.GetSeller(ctx, profile.ID)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, want, got)
			got, err = s.GetCurrentSeller(ctx, seller)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, want, got)
		})
	}
}

func TestCreateSellerProfile(t *testing.T) {
	input := d.Seller{UserID: 1, CompanyName: "s1", Description: value("")}
	for _, tc := range []struct {
		name string
		role m.UserRole
		err  error
	}{
		{"created", m.RoleSeller, nil},
		{"repository failure", m.RoleSeller, errPersistence},
		{"duplicate owner", m.RoleSeller, svc.ErrConflict},
		{"admin cannot create profile", m.RoleAdmin, svc.ErrForbidden},
		{"buyer cannot create profile", m.RoleBuyer, svc.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			want := input
			want.ID = 2
			if tc.role == m.RoleSeller {
				r.EXPECT().InsertSeller(ctx, input).Return(want, tc.err)
			}
			got, err := s.CreateSellerProfile(ctx, actor(input.UserID, tc.role), d.SellerCreate{CompanyName: input.CompanyName, Description: input.Description})
			require.ErrorIs(t, err, tc.err)
			if err == nil {
				require.Equal(t, want, got)
			}
		})
	}
}

func TestSellerMutations(t *testing.T) {
	seller, admin := actor(1, m.RoleSeller), actor(2, m.RoleAdmin)
	profile := d.Seller{ID: 2, UserID: seller.UserID, CompanyName: "s1", Description: value("")}
	for _, tc := range []struct {
		name     string
		who      svc.Actor
		readErr  error
		writeErr error
		wantErr  error
	}{
		{"owner", seller, nil, nil, nil},
		{"admin", admin, nil, nil, nil},
		{"foreign seller", actor(2, m.RoleSeller), nil, nil, svc.ErrForbidden},
		{"missing profile", seller, svc.ErrNotFound, nil, svc.ErrNotFound},
		{"lookup failed", seller, errPersistence, nil, errPersistence},
		{"mutation failed", seller, nil, errPersistence, errPersistence},
		{"dependency conflicts", seller, nil, svc.ErrConflict, svc.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("patch", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				r.EXPECT().GetSeller(ctx, profile.ID).Return(profile, tc.readErr)
				updated := profile
				updated.CompanyName, updated.Description = "s2", nil
				if tc.readErr == nil && tc.wantErr != svc.ErrForbidden {
					r.EXPECT().SaveSeller(ctx, updated).Return(updated, tc.writeErr)
				}
				got, err := s.PatchSeller(ctx, tc.who, profile.ID, d.SellerPatch{CompanyName: field(updated.CompanyName), Description: d.Field[string]{Set: true, Null: true}})
				require.ErrorIs(t, err, tc.wantErr)
				if err == nil {
					require.Equal(t, updated, got)
				}
			})
			t.Run("delete", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				r.EXPECT().GetSeller(ctx, profile.ID).Return(profile, tc.readErr)
				if tc.readErr == nil && tc.wantErr != svc.ErrForbidden {
					r.EXPECT().DeleteSeller(ctx, profile.ID).Return(tc.writeErr)
				}
				require.ErrorIs(t, s.DeleteSeller(ctx, tc.who, profile.ID), tc.wantErr)
			})
		})
	}
}
