package v2_test

import (
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/stretchr/testify/require"
)

func TestCategoryReads(t *testing.T) {
	c := d.Category{ID: 2, Name: "c2", ParentID: value(int64(1))}
	for _, tc := range []struct {
		name  string
		items []d.Category
		err   error
	}{
		{"populated", []d.Category{c}, nil},
		{"empty", []d.Category{}, nil},
		{"repository failed", nil, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			f := d.CategoryFilter{Page: d.Page{Page: 2, Limit: 5}, ParentID: c.ParentID, Search: "c2"}
			list := d.List[d.Category]{Items: tc.items, Page: 2, Limit: 5}
			r.EXPECT().ListCategories(ctx, f).Return(list, tc.err)
			got, err := s.ListCategories(ctx, f)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, list, got)
		})
	}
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
			want := c
			if tc.err != nil {
				want = d.Category{}
			}
			r.EXPECT().GetCategory(ctx, c.ID).Return(want, tc.err)
			got, err := s.GetCategory(ctx, c.ID)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, want, got)
		})
	}
}

func TestCategoryWrites(t *testing.T) {
	admin, seller := actor(1, m.RoleAdmin), actor(2, m.RoleSeller)
	original := d.Category{ID: 2, Name: "c2", ParentID: value(int64(1)), Description: value("")}
	updated := d.Category{ID: original.ID, Name: "c3"}
	for _, tc := range []struct {
		name string
		who  svc.Actor
		err  error
	}{
		{"admin", admin, nil},
		{"seller forbidden", seller, svc.ErrForbidden},
		{"persistence failure", admin, errPersistence},
		{"constraint conflict", admin, svc.ErrConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("create", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				cmd := d.CategoryCreate{Name: original.Name, Description: original.Description, ParentID: original.ParentID}
				if tc.who == admin {
					r.EXPECT().GetCategory(ctx, *original.ParentID).Return(d.Category{ID: *original.ParentID}, nil)
					input := original
					input.ID = 0
					r.EXPECT().InsertCategory(ctx, input).Return(original, tc.err)
				}
				got, err := s.CreateCategory(ctx, tc.who, cmd)
				require.ErrorIs(t, err, tc.err)
				if err == nil {
					require.Equal(t, original, got)
				}
			})
			t.Run("patch", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				patch := d.CategoryPatch{Name: field(updated.Name), ParentID: d.Field[int64]{Set: true, Null: true}, Description: d.Field[string]{Set: true, Null: true}}
				if tc.who == admin {
					r.EXPECT().GetCategory(ctx, original.ID).Return(original, nil)
					r.EXPECT().SaveCategory(ctx, updated).Return(updated, tc.err)
				}
				got, err := s.PatchCategory(ctx, tc.who, original.ID, patch)
				require.ErrorIs(t, err, tc.err)
				if err == nil {
					require.Equal(t, updated, got)
				}
			})
			t.Run("delete", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				if tc.who == admin {
					r.EXPECT().DeleteCategory(ctx, original.ID).Return(tc.err)
				}
				require.ErrorIs(t, s.DeleteCategory(ctx, tc.who, original.ID), tc.err)
			})
		})
	}
}
