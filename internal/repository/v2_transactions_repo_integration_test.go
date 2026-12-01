//go:build integration

package repository_test

import (
	"context"
	"errors"
	"testing"

	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
)

func TestV2Repository_WithinTx_Integration(t *testing.T) {
	for _, rollback := range []bool{false, true} {
		name := "commit"
		if rollback {
			name = "rollback"
		}
		t.Run(name, func(t *testing.T) {
			ctx, r := newV2RepoFixture(t)
			parent := v2FixtureCategory(t, nil)
			fail := errors.New("abort composed operation")
			var c d.Category

			err := r.WithinTx(ctx, func(txCtx context.Context) error {
				return r.WithinTx(txCtx, func(nested context.Context) error {
					var err error
					c, err = r.InsertCategory(nested, d.Category{ParentID: &parent.ID, Name: parent.Name + "-1"})
					if err != nil {
						return err
					}
					if _, err := r.GetCategory(txCtx, c.ID); err != nil {
						return err
					}
					if rollback {
						return fail
					}
					return nil
				})
			})
			if c.ID == 0 {
				t.Fatalf("fixture was not written inside transaction: %v", err)
			}
			t.Cleanup(func() { cleanupExec(t, "DELETE FROM categories WHERE id=$1", c.ID) })

			if rollback {
				if !errors.Is(err, fail) {
					t.Fatalf("rollback error = %v, want callback failure", err)
				}
				if _, err := r.GetCategory(ctx, c.ID); !errors.Is(err, s.ErrNotFound) {
					t.Fatalf("get rolled-back category error = %v, want not found", err)
				}
				return
			}
			requireRepoOK(t, err)
			got, err := r.GetCategory(ctx, c.ID)
			requireRepoOK(t, err)
			if got.Name != c.Name || got.ParentID == nil || *got.ParentID != parent.ID {
				t.Fatalf("committed category = %+v, want %+v", got, c)
			}
		})
	}
}
