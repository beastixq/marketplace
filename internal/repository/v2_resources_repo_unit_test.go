package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pashagolub/pgxmock/v5"
)

func TestV2Repository_ResourceWrites(t *testing.T) {
	ctx := context.Background()
	fault := errors.New("database write failed")
	for _, tc := range []struct {
		name, query  string
		argCount     int
		conflictCode string
		call         func(*V2Repository) (any, error)
	}{
		{"insert user", "INSERT INTO users", 5, pgerrcode.UniqueViolation, v2ReadBox(func(r *V2Repository) (d.User, error) { return r.InsertUser(ctx, d.User{}) })},
		{"save user", "UPDATE users", 6, pgerrcode.UniqueViolation, v2ReadBox(func(r *V2Repository) (d.User, error) { return r.SaveUser(ctx, d.User{ID: 1}) })},
		{"insert seller", "INSERT INTO sellers", 3, pgerrcode.UniqueViolation, v2ReadBox(func(r *V2Repository) (d.Seller, error) { return r.InsertSeller(ctx, d.Seller{}) })},
		{"save seller", "UPDATE sellers", 4, pgerrcode.UniqueViolation, v2ReadBox(func(r *V2Repository) (d.Seller, error) { return r.SaveSeller(ctx, d.Seller{ID: 1}) })},
		{"insert category", "INSERT INTO categories", 3, pgerrcode.UniqueViolation, v2ReadBox(func(r *V2Repository) (d.Category, error) { return r.InsertCategory(ctx, d.Category{}) })},
		{"save category", "UPDATE categories", 4, pgerrcode.UniqueViolation, v2ReadBox(func(r *V2Repository) (d.Category, error) { return r.SaveCategory(ctx, d.Category{ID: 1}) })},
		{"insert address", "INSERT INTO addresses", 6, pgerrcode.ForeignKeyViolation, v2ReadBox(func(r *V2Repository) (d.Address, error) { return r.InsertAddress(ctx, d.Address{}) })},
		{"save address", "UPDATE addresses", 7, pgerrcode.ForeignKeyViolation, v2ReadBox(func(r *V2Repository) (d.Address, error) { return r.SaveAddress(ctx, d.Address{ID: 1}) })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, outcome := range []struct {
				name        string
				dbErr, want error
			}{
				{"database failure", fault, fault},
				{"conflict", &pgconn.PgError{Code: tc.conflictCode}, s.ErrConflict},
				{"missing returning row", pgx.ErrNoRows, s.ErrNotFound},
			} {
				if outcome.dbErr == pgx.ErrNoRows && strings.HasPrefix(tc.query, "INSERT") {
					continue
				}
				t.Run(outcome.name, func(t *testing.T) {
					db := v2ReadMock(t)
					db.ExpectQuery(tc.query).WithArgs(v2ReadAnyArgs(tc.argCount)...).WillReturnError(outcome.dbErr)

					got, err := tc.call(NewV2Repository(db, 0))

					if !errors.Is(err, outcome.want) || !reflect.ValueOf(got).IsZero() {
						t.Fatalf("got %#v, %v; want zero result with %v", got, err, outcome.want)
					}
				})
			}
		})
	}
}

func TestV2Repository_Deletes(t *testing.T) {
	ctx := context.Background()
	fault := errors.New("database delete failed")
	for _, tc := range []struct {
		name, query string
		args        []any
		call        func(*V2Repository) error
		missingErr  error
	}{
		{"address", "DELETE FROM addresses", []any{int64(1)}, func(r *V2Repository) error { return r.DeleteAddress(ctx, 1) }, s.ErrNotFound},
		{"category", "DELETE FROM categories", []any{int64(1)}, func(r *V2Repository) error { return r.DeleteCategory(ctx, 1) }, s.ErrNotFound},
		{"seller", "DELETE FROM sellers", []any{int64(1)}, func(r *V2Repository) error { return r.DeleteSeller(ctx, 1) }, s.ErrNotFound},
		{"user", "UPDATE users", []any{int64(1)}, func(r *V2Repository) error { return r.DeleteUser(ctx, 1) }, s.ErrNotFound},
		{"review", "DELETE FROM reviews", []any{int64(1)}, func(r *V2Repository) error { return r.DeleteReview(ctx, 1) }, s.ErrNotFound},
		{"cart item", "DELETE FROM order_items", []any{int64(1), int64(2)}, func(r *V2Repository) error { return r.DeleteCartItem(ctx, 1, 2) }, s.ErrNotFound},
		{"product", "UPDATE products", []any{int64(1), int64(2)}, func(r *V2Repository) error { return r.DeleteProduct(ctx, 1, 2) }, s.ErrStaleProduct},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, outcome := range []struct {
				name        string
				rows        int64
				dbErr, want error
			}{
				{"removed", 1, nil, nil},
				{"missing", 0, nil, tc.missingErr},
				{"database failure", 0, fault, fault},
			} {
				t.Run(outcome.name, func(t *testing.T) {
					db := v2ReadMock(t)
					expect := db.ExpectExec(tc.query).WithArgs(tc.args...)
					if outcome.dbErr != nil {
						expect.WillReturnError(outcome.dbErr)
					} else {
						expect.WillReturnResult(pgxmock.NewResult("DELETE", outcome.rows))
					}

					err := tc.call(NewV2Repository(db, 0))

					if !errors.Is(err, outcome.want) {
						t.Fatalf("error = %v, want %v", err, outcome.want)
					}
				})
			}
		})
	}
}
