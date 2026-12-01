package v2_test

import (
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/stretchr/testify/require"
)

func TestCurrentAddresses(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	addr := d.Address{ID: 1, UserID: buyer.UserID, City: "c1", Street: "s1", House: "1", ZipCode: "1", IsDefault: true}
	t.Run("list only buyer addresses", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			items []d.Address
			err   error
		}{
			{"populated", []d.Address{addr}, nil},
			{"empty", []d.Address{}, nil},
			{"repository error", nil, errPersistence},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				p := d.Page{Page: 2, Limit: 5}
				list := d.List[d.Address]{Items: tc.items, Page: p.Page, Limit: p.Limit}
				r.EXPECT().ListAddresses(ctx, buyer.UserID, p).Return(list, tc.err)
				got, err := s.ListCurrentAddresses(ctx, buyer, p)
				require.ErrorIs(t, err, tc.err)
				require.Equal(t, list, got)
			})
		}
	})
	t.Run("seller forbidden", func(t *testing.T) {
		s, _ := useCase(t)
		_, err := s.ListCurrentAddresses(t.Context(), actor(1, m.RoleSeller), d.Page{})
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
	t.Run("create", func(t *testing.T) {
		for _, e := range []error{nil, errPersistence} {
			s, r := useCase(t)
			ctx := t.Context()
			cmd := d.AddressCreate{City: addr.City, Street: addr.Street, House: addr.House, ZipCode: addr.ZipCode, IsDefault: true}
			input := addr
			input.ID = 0
			r.EXPECT().InsertAddress(ctx, input).Return(addr, e)
			got, err := s.CreateCurrentAddress(ctx, buyer, cmd)
			require.ErrorIs(t, err, e)
			if e == nil {
				require.Equal(t, addr, got)
			}
		}
	})
	for _, tc := range []struct {
		name      string
		ownerID   int64
		readErr   error
		writeErr  error
		wantError error
	}{
		{"success", buyer.UserID, nil, nil, nil},
		{"not found", buyer.UserID, svc.ErrNotFound, nil, svc.ErrNotFound},
		{"lookup failure", buyer.UserID, errPersistence, nil, errPersistence},
		{"another buyer", 2, nil, nil, svc.ErrForbidden},
		{"write failure", buyer.UserID, nil, errPersistence, errPersistence},
		{"references prevent write", buyer.UserID, nil, svc.ErrConflict, svc.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, operation := range []string{"patch", "delete"} {
				t.Run(operation, func(t *testing.T) {
					ctx := t.Context()
					s, r := useCase(t)
					old := addr
					old.UserID = tc.ownerID
					r.EXPECT().GetAddress(ctx, addr.ID).Return(old, tc.readErr)
					updated := old
					updated.City = "c2"
					updated.IsDefault = false
					if tc.readErr == nil && tc.ownerID == buyer.UserID {
						if operation == "patch" {
							r.EXPECT().SaveAddress(ctx, updated).Return(updated, tc.writeErr)
						} else {
							r.EXPECT().DeleteAddress(ctx, addr.ID).Return(tc.writeErr)
						}
					}
					if operation == "patch" {
						got, err := s.PatchCurrentAddress(ctx, buyer, addr.ID, d.AddressPatch{City: field("c2"), IsDefault: field(false)})
						require.ErrorIs(t, err, tc.wantError)
						if err == nil {
							require.Equal(t, updated, got)
						}
					} else {
						require.ErrorIs(t, s.DeleteCurrentAddress(ctx, buyer, addr.ID), tc.wantError)
					}
				})
			}
		})
	}
}
