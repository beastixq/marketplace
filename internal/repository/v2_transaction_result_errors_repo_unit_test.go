package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/pashagolub/pgxmock/v5"
	"github.com/shopspring/decimal"
)

func v2ReadProductRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"id", "seller_id", "name", "description", "price", "stock_quantity", "reserved_quantity", "rating", "created_at", "deleted_at", "revision", "category_ids"}).AddRow(int64(1), int64(1), "p1", nil, decimal.NewFromInt(2), 3, 0, nil, time.Now(), nil, int64(1), []int64{})
}

func v2ReadReviewRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"id", "user_id", "product_id", "rating", "comment", "created_at", "author_name"}).AddRow(int64(1), int64(1), int64(1), int8(5), nil, time.Now(), "u1")
}

func TestV2Read_TransactionResult(t *testing.T) {
	ctx := context.Background()
	product := d.Product{}
	product.ID, product.SellerID, product.Name = 1, 1, "p1"
	product.Price = decimal.NewFromInt(2)
	review := d.Review{}
	review.ID, review.UserID, review.ProductID, review.Rating = 1, 1, 1, 5
	cases := []struct {
		name    string
		prepare func(pgxmock.PgxPoolIface)
		call    func(*V2Repository) (any, error)
	}{
		{"insert product", func(db pgxmock.PgxPoolIface) {
			db.ExpectQuery("INSERT INTO products").WithArgs(v2ReadAnyArgs(5)...).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(1)))
			db.ExpectExec("DELETE FROM product_categories").WithArgs(int64(1)).WillReturnResult(pgxmock.NewResult("DELETE", 0))
			db.ExpectQuery("SELECT .* FROM products p").WithArgs(int64(1)).WillReturnRows(v2ReadProductRows())
		}, v2ReadBox(func(r *V2Repository) (d.Product, error) { return r.InsertProduct(ctx, product) })},
		{"save product", func(db pgxmock.PgxPoolIface) {
			db.ExpectQuery("SELECT set_config").WillReturnRows(pgxmock.NewRows([]string{"actor"}).AddRow("u1"))
			db.ExpectExec("UPDATE products").WithArgs(v2ReadAnyArgs(6)...).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
			db.ExpectExec("DELETE FROM product_categories").WithArgs(int64(1)).WillReturnResult(pgxmock.NewResult("DELETE", 0))
			db.ExpectQuery("SELECT .* FROM products p").WithArgs(int64(1)).WillReturnRows(v2ReadProductRows())
		}, v2ReadBox(func(r *V2Repository) (d.Product, error) { return r.SaveProduct(ctx, product, 1) })},
		{"insert review", func(db pgxmock.PgxPoolIface) {
			db.ExpectQuery("INSERT INTO reviews").WithArgs(v2ReadAnyArgs(4)...).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(1)))
			db.ExpectQuery("SELECT .* FROM reviews r").WithArgs(int64(1)).WillReturnRows(v2ReadReviewRows())
		}, v2ReadBox(func(r *V2Repository) (d.Review, error) { return r.InsertReview(ctx, review) })},
		{"save review", func(db pgxmock.PgxPoolIface) {
			db.ExpectExec("UPDATE reviews").WithArgs(v2ReadAnyArgs(3)...).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
			db.ExpectQuery("SELECT .* FROM reviews r").WithArgs(int64(1)).WillReturnRows(v2ReadReviewRows())
		}, v2ReadBox(func(r *V2Repository) (d.Review, error) { return r.SaveReview(ctx, review) })},
		{"ensure cart", func(db pgxmock.PgxPoolIface) {
			db.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(pgxmock.AnyArg()).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			db.ExpectExec("INSERT INTO orders").WithArgs(v2ReadAnyArgs(3)...).WillReturnResult(pgxmock.NewResult("INSERT", 1))
			db.ExpectExec("SELECT pg_advisory_xact_lock").WithArgs(pgxmock.AnyArg()).WillReturnResult(pgxmock.NewResult("SELECT", 1))
			db.ExpectQuery("SELECT .* FROM orders").WithArgs("draft", int64(1)).WillReturnRows(pgxmock.NewRows([]string{"id", "user_id", "created_at"}).AddRow(int64(1), int64(1), time.Now()))
			db.ExpectQuery("SELECT .* FROM order_items").WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"product_id", "seller_id", "name", "quantity", "price", "line_amount", "deleted_at"}))
		}, v2ReadBox(func(r *V2Repository) (d.Cart, error) { return r.EnsureCart(ctx, 1) })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, commitError := range []error{v2ReadFailure, nil} {
				name := "success"
				if commitError != nil {
					name = "commit failure after successful read"
				}
				t.Run(name, func(t *testing.T) {
					db := v2ReadMock(t)
					db.ExpectBegin()
					tc.prepare(db)
					db.ExpectCommit().WillReturnError(commitError)
					db.ExpectRollback()
					got, err := tc.call(NewV2Repository(db, 0))
					if commitError != nil {
						if !reflect.ValueOf(got).IsZero() {
							t.Errorf("commit error returned nonzero result: %#v", got)
						}
						if !errors.Is(err, commitError) {
							t.Errorf("error = %v, want errors.Is(_, %v)", err, commitError)
						}
					} else if err != nil || reflect.ValueOf(got).FieldByName("ID").Int() != 1 {
						t.Fatalf("got %#v, %v; want successful entity 1", got, err)
					}
				})
			}
		})
	}
}
