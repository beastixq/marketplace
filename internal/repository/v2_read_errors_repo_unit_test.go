package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v5"
	"github.com/shopspring/decimal"
)

var v2ReadFailure = errors.New("read failure")

// Scan can assign earlier columns before a later column fails to decode.
type v2PartialScanRow struct{ err error }

func (r v2PartialScanRow) Scan(dest ...any) error {
	*dest[0].(*int64) = 7
	return r.err
}

type v2RowDatabase struct {
	Database
	row pgx.Row
}

func (db v2RowDatabase) QueryRow(context.Context, string, ...any) pgx.Row { return db.row }

func v2ReadMock(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	db, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return db
}

func v2AssertReadFailure[T any](t *testing.T, got T, err, wantErr error) {
	t.Helper()
	if !errors.Is(err, wantErr) {
		t.Errorf("error = %v, want errors.Is(_, %v)", err, wantErr)
	}
	var zero T
	if !reflect.DeepEqual(got, zero) {
		t.Errorf("error returned nonzero result: %#v", got)
	}
}

func v2CheckScanner[T any](t *testing.T, scan func(pgx.Row) (T, error)) {
	t.Helper()
	got, err := scan(v2PartialScanRow{err: v2ReadFailure})
	v2AssertReadFailure(t, got, err, v2ReadFailure)
}

func TestV2Read_Scanners(t *testing.T) {
	t.Run("user", func(t *testing.T) { v2CheckScanner(t, v2ScanUser) })
	t.Run("seller", func(t *testing.T) { v2CheckScanner(t, v2ScanSeller) })
	t.Run("category", func(t *testing.T) { v2CheckScanner(t, v2ScanCategory) })
	t.Run("address", func(t *testing.T) { v2CheckScanner(t, v2ScanAddress) })
	t.Run("product", func(t *testing.T) { v2CheckScanner(t, v2ScanProduct) })
	t.Run("price history", func(t *testing.T) { v2CheckScanner(t, v2ScanPriceHistory) })
	t.Run("review", func(t *testing.T) { v2CheckScanner(t, v2ScanReview) })
	t.Run("order row", func(t *testing.T) { v2CheckScanner(t, v2ScanOrderRow) })
	t.Run("order item", func(t *testing.T) { v2CheckScanner(t, v2ScanOrderItem) })
	t.Run("cart", func(t *testing.T) { v2CheckScanner(t, v2ScanCart) })
	t.Run("cart item", func(t *testing.T) { v2CheckScanner(t, v2ScanCartItem) })
}

func TestV2Read_One(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err, want error
	}{
		{"partial scan", v2ReadFailure, v2ReadFailure},
		{"not found", pgx.ErrNoRows, s.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewV2Repository(v2RowDatabase{row: v2PartialScanRow{err: tc.err}}, 0)
			got, err := v2One(context.Background(), r, v2Select("id").From("categories"), func(row pgx.Row) (d.Category, error) {
				var v d.Category
				err := row.Scan(&v.ID)
				return v, err
			})
			v2AssertReadFailure(t, got, err, tc.want)
		})
	}
	t.Run("SQL build failure", func(t *testing.T) {
		got, err := v2One(context.Background(), NewV2Repository(nil, 0), sq.Select(), v2ScanUser)
		if err == nil {
			t.Fatal("expected invalid query error")
		}
		v2AssertReadFailure(t, got, err, err)
	})
}

func v2ScanReadID(row pgx.Row) (int64, error) {
	var id int64
	err := row.Scan(&id)
	return id, err
}

func TestV2Read_Many(t *testing.T) {
	for _, mode := range []string{"query", "scan after first row", "iteration after first row"} {
		t.Run(mode, func(t *testing.T) {
			db := v2ReadMock(t)
			expect := db.ExpectQuery("SELECT id FROM categories")
			if mode == "query" {
				expect.WillReturnError(v2ReadFailure)
			} else {
				rows := pgxmock.NewRows([]string{"id"}).AddRow(int64(1)).AddRow(int64(2))
				if mode == "iteration after first row" {
					rows.RowError(1, v2ReadFailure)
				}
				expect.WillReturnRows(rows).RowsWillBeClosed()
			}
			scan := v2ScanReadID
			if mode == "scan after first row" {
				scan = func(row pgx.Row) (int64, error) {
					id, err := v2ScanReadID(row)
					if id == 2 {
						return id, v2ReadFailure
					}
					return id, err
				}
			}
			got, err := v2Many(context.Background(), NewV2Repository(db, 0), v2Select("id").From("categories"), scan)
			v2AssertReadFailure(t, got, err, v2ReadFailure)
		})
	}
	for _, ids := range [][]int64{{}, {1, 2}} {
		t.Run("success", func(t *testing.T) {
			db := v2ReadMock(t)
			rows := pgxmock.NewRows([]string{"id"})
			for _, id := range ids {
				rows.AddRow(id)
			}
			db.ExpectQuery("SELECT id FROM categories").WillReturnRows(rows).RowsWillBeClosed()
			got, err := v2Many(context.Background(), NewV2Repository(db, 0), v2Select("id").From("categories"), v2ScanReadID)
			if err != nil || !reflect.DeepEqual(got, ids) {
				t.Fatalf("got %#v, %v; want %#v, nil", got, err, ids)
			}
		})
	}
}

func TestV2Read_List(t *testing.T) {
	for _, mode := range []string{"query", "scan", "iteration"} {
		t.Run(mode+" failure", func(t *testing.T) {
			db := v2ReadMock(t)
			expect := db.ExpectQuery("SELECT id FROM categories LIMIT 3 OFFSET 2")
			if mode == "query" {
				expect.WillReturnError(v2ReadFailure)
			} else {
				rows := pgxmock.NewRows([]string{"id"}).AddRow(int64(1)).AddRow(int64(2))
				if mode == "iteration" {
					rows.RowError(1, v2ReadFailure)
				}
				expect.WillReturnRows(rows).RowsWillBeClosed()
			}
			scan := v2ScanReadID
			if mode == "scan" {
				scan = func(pgx.Row) (int64, error) { return 7, v2ReadFailure }
			}
			got, err := v2List(context.Background(), NewV2Repository(db, 0), v2Select("id").From("categories"), d.Page{Page: 2, Limit: 2}, scan)
			v2AssertReadFailure(t, got, err, v2ReadFailure)
		})
	}
	t.Run("SQL build failure", func(t *testing.T) {
		got, err := v2List(context.Background(), NewV2Repository(nil, 0), sq.Select(), d.Page{}, v2ScanReadID)
		if err == nil {
			t.Fatal("expected invalid query error")
		}
		v2AssertReadFailure(t, got, err, err)
	})
	for _, tc := range []struct {
		name string
		page d.Page
		ids  []int64
		want d.List[int64]
	}{
		{"empty defaults", d.Page{}, []int64{}, d.List[int64]{Page: 1, Limit: 20, Items: []int64{}}},
		{"lookahead", d.Page{Page: 2, Limit: 2}, []int64{3, 4, 5}, d.List[int64]{Page: 2, Limit: 2, HasMore: true, Items: []int64{3, 4}}},
		{"overflow empty", d.Page{Page: math.MaxInt, Limit: math.MaxInt}, nil, d.List[int64]{Page: math.MaxInt, Limit: math.MaxInt, Items: []int64{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := v2ReadMock(t)
			if tc.ids != nil {
				rows := pgxmock.NewRows([]string{"id"})
				for _, id := range tc.ids {
					rows.AddRow(id)
				}
				db.ExpectQuery("SELECT id FROM categories").WillReturnRows(rows).RowsWillBeClosed()
			}
			got, err := v2List(context.Background(), NewV2Repository(db, 0), v2Select("id").From("categories"), tc.page, v2ScanReadID)
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, %v; want %#v, nil", got, err, tc.want)
			}
		})
	}
}

func TestV2Read_GetUser(t *testing.T) {
	for _, cause := range []error{v2ReadFailure, pgx.ErrNoRows} {
		t.Run(cause.Error(), func(t *testing.T) {
			r := NewV2Repository(v2RowDatabase{row: v2PartialScanRow{err: cause}}, 0)
			got, err := r.GetUser(context.Background(), 1)
			want := cause
			if cause == pgx.ErrNoRows {
				want = s.ErrNotFound
			}
			v2AssertReadFailure(t, got, err, want)
		})
	}
	t.Run("success", func(t *testing.T) {
		db := v2ReadMock(t)
		now := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
		db.ExpectQuery("SELECT .* FROM users").WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"id", "email", "password_hash", "full_name", "phone", "role", "created_at", "deleted_at"}).AddRow(int64(1), "u1@example.test", "", "u1", nil, m.RoleBuyer, now, nil))
		got, err := NewV2Repository(db, 0).GetUser(context.Background(), 1)
		want := d.User{ID: 1, Email: "u1@example.test", FullName: "u1", Role: m.RoleBuyer, CreatedAt: now}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, %v; want %#v, nil", got, err, want)
		}
	})
}

// Unlike pgxmock.RowError, this fault is visible only in Err after successful
// Scan calls, matching an interrupted PostgreSQL result stream.
type v2TerminalRows struct {
	pgx.Rows
	index  int
	closed bool
}

func (r *v2TerminalRows) Next() bool             { r.index++; return r.index <= 2 }
func (r *v2TerminalRows) Scan(dest ...any) error { *dest[0].(*int64) = int64(r.index); return nil }
func (r *v2TerminalRows) Err() error             { return v2ReadFailure }
func (r *v2TerminalRows) Close()                 { r.closed = true }

type v2RowsDatabase struct {
	Database
	rows pgx.Rows
}

func (db v2RowsDatabase) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return db.rows, nil
}

func TestV2Read_TerminalRowsError(t *testing.T) {
	t.Run("many", func(t *testing.T) {
		rows := &v2TerminalRows{}
		r := NewV2Repository(v2RowsDatabase{rows: rows}, 0)
		got, err := v2Many(context.Background(), r, v2Select("id").From("categories"), v2ScanReadID)
		v2AssertReadFailure(t, got, err, v2ReadFailure)
		if !rows.closed || rows.index != 3 {
			t.Fatalf("stream was not consumed and closed: %+v", rows)
		}
	})
	t.Run("list", func(t *testing.T) {
		rows := &v2TerminalRows{}
		r := NewV2Repository(v2RowsDatabase{rows: rows}, 0)
		got, err := v2List(context.Background(), r, v2Select("id").From("categories"), d.Page{Page: 2, Limit: 1}, v2ScanReadID)
		v2AssertReadFailure(t, got, err, v2ReadFailure)
		if !rows.closed || rows.index != 3 {
			t.Fatalf("stream was not consumed and closed: %+v", rows)
		}
	})
	t.Run("expired order IDs", func(t *testing.T) {
		rows := &v2TerminalRows{}
		r := NewV2Repository(v2RowsDatabase{rows: rows}, 0)
		got, err := r.ListExpiredOrders(context.Background(), time.Now())
		v2AssertReadFailure(t, got, err, v2ReadFailure)
	})
}

func v2CheckPublicRead[T any](t *testing.T, call func(*V2Repository) (d.List[T], error), argCount ...int) {
	t.Helper()
	for _, failure := range []bool{true, false} {
		name := "empty success"
		if failure {
			name = "query error"
		}
		t.Run(name, func(t *testing.T) {
			db := v2ReadMock(t)
			expect := db.ExpectQuery("SELECT")
			if len(argCount) > 0 {
				expect.WithArgs(v2ReadAnyArgs(argCount[0])...)
			}
			if failure {
				expect.WillReturnError(v2ReadFailure)
			} else {
				expect.WillReturnRows(pgxmock.NewRows([]string{"id"})).RowsWillBeClosed()
			}
			got, err := call(NewV2Repository(db, 0))
			if failure {
				v2AssertReadFailure(t, got, err, v2ReadFailure)
				return
			}
			want := d.List[T]{Page: 2, Limit: 3, Items: []T{}}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %#v, %v; want %#v, nil", got, err, want)
			}
		})
	}
}

func TestV2Read_PublicLists(t *testing.T) {
	ctx := context.Background()
	page := d.Page{Page: 2, Limit: 3}
	t.Run("users", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.User], error) { return r.ListUsers(ctx, d.UserFilter{Page: page}) })
	})
	t.Run("categories", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.Category], error) {
			return r.ListCategories(ctx, d.CategoryFilter{Page: page})
		})
	})
	t.Run("addresses", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.Address], error) { return r.ListAddresses(ctx, 1, page) }, 1)
	})
	t.Run("products", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.Product], error) {
			return r.ListProducts(ctx, d.ProductFilter{Page: page})
		})
	})
	t.Run("history", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.PriceHistory], error) {
			return r.ListProductPriceHistory(ctx, 1, d.HistoryFilter{Page: page})
		}, 1)
	})
	t.Run("reviews", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.Review], error) { return r.ListReviews(ctx, d.ReviewFilter{Page: page}) })
	})
	t.Run("orders", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.Order], error) { return r.ListOrders(ctx, d.OrderFilter{Page: page}) }, 1)
	})
	t.Run("dynamics", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.DynamicsPoint], error) {
			return r.OrderDynamics(ctx, d.ReportFilter{Page: page, Period: m.ReportPeriodDay})
		}, 4)
	})
	t.Run("category sales", func(t *testing.T) {
		v2CheckPublicRead(t, func(r *V2Repository) (d.List[d.CategorySales], error) {
			return r.CategorySales(ctx, d.ReportFilter{Page: page})
		}, 5)
	})
}

func v2ReadOrderRows(ids ...int64) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{"id", "user_id", "seller_id", "address_id", "status", "total_amount", "created_at", "checked_out_at", "payment_expires_at", "payment_policy", "snapshot_address_id", "snapshot_city", "snapshot_street", "snapshot_house", "snapshot_zip_code", "snapshot_is_default"})
	for _, id := range ids {
		rows.AddRow(id, int64(1), nil, nil, m.StatusPending, decimal.NewFromInt(2), time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC), nil, nil, d.PolicyLegacy, nil, nil, nil, nil, nil, nil)
	}
	return rows
}

func v2ReadItemRows() *pgxmock.Rows {
	return pgxmock.NewRows([]string{"product_id", "name", "quantity", "price_at_purchase", "line_amount"}).AddRow(int64(1), "p1", 1, decimal.NewFromInt(2), decimal.NewFromInt(2))
}

func TestV2Read_Hydration(t *testing.T) {
	ctx := context.Background()
	t.Run("cart items query", func(t *testing.T) {
		db := v2ReadMock(t)
		db.ExpectQuery("SELECT .* FROM orders").WithArgs("draft", int64(1)).WillReturnRows(pgxmock.NewRows([]string{"id", "user_id", "created_at"}).AddRow(int64(1), int64(1), time.Now()))
		db.ExpectQuery("SELECT .* FROM order_items").WithArgs(int64(1)).WillReturnError(v2ReadFailure)
		got, err := NewV2Repository(db, 0).GetCart(ctx, 1, false)
		v2AssertReadFailure(t, got, err, v2ReadFailure)
	})
	t.Run("order items query", func(t *testing.T) {
		db := v2ReadMock(t)
		db.ExpectQuery("SELECT .* FROM orders o").WithArgs(int64(1), "draft").WillReturnRows(v2ReadOrderRows(1))
		db.ExpectQuery("SELECT .* FROM order_items").WithArgs(int64(1)).WillReturnError(v2ReadFailure)
		got, err := NewV2Repository(db, 0).GetOrder(ctx, 1, false)
		v2AssertReadFailure(t, got, err, v2ReadFailure)
	})
	t.Run("second order hydration", func(t *testing.T) {
		db := v2ReadMock(t)
		db.ExpectQuery("SELECT .* FROM orders o").WithArgs("draft").WillReturnRows(v2ReadOrderRows(1, 2)).RowsWillBeClosed()
		db.ExpectQuery("SELECT .* FROM order_items").WithArgs(int64(1)).WillReturnRows(v2ReadItemRows()).RowsWillBeClosed()
		db.ExpectQuery("SELECT .* FROM order_items").WithArgs(int64(2)).WillReturnError(v2ReadFailure)
		got, err := NewV2Repository(db, 0).ListOrders(ctx, d.OrderFilter{Page: d.Page{Page: 1, Limit: 2}})
		v2AssertReadFailure(t, got, err, v2ReadFailure)
	})
	t.Run("incomplete persisted snapshot", func(t *testing.T) {
		got, err := NewV2Repository(nil, 0).readV2Order(ctx, v2OrderRow{ID: 1, PaymentPolicy: d.PolicyV2})
		if err == nil {
			t.Fatal("expected incomplete snapshot error")
		}
		v2AssertReadFailure(t, got, err, err)
	})
	t.Run("successful order", func(t *testing.T) {
		db := v2ReadMock(t)
		db.ExpectQuery("SELECT .* FROM orders o").WithArgs(int64(1), "draft").WillReturnRows(v2ReadOrderRows(1))
		db.ExpectQuery("SELECT .* FROM order_items").WithArgs(int64(1)).WillReturnRows(v2ReadItemRows()).RowsWillBeClosed()
		got, err := NewV2Repository(db, 0).GetOrder(ctx, 1, false)
		if err != nil || got.ID != 1 || got.BuyerID != 1 || got.PaymentPolicy != d.PolicyLegacy || len(got.Items) != 1 || got.Items[0].Name != "p1" || !got.Items[0].LineAmount.Equal(decimal.NewFromInt(2)) {
			t.Fatalf("got %#v, %v", got, err)
		}
	})
	t.Run("successful empty order list", func(t *testing.T) {
		db := v2ReadMock(t)
		db.ExpectQuery("SELECT .* FROM orders o").WithArgs("draft").WillReturnRows(v2ReadOrderRows()).RowsWillBeClosed()
		got, err := NewV2Repository(db, 0).ListOrders(ctx, d.OrderFilter{})
		want := d.List[d.Order]{Page: 1, Limit: 20, Items: []d.Order{}}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, %v; want %#v", got, err, want)
		}
	})
}

func TestV2Read_PlatformReport(t *testing.T) {
	stages := []struct {
		name string
		rows func() *pgxmock.Rows
	}{
		{"users", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"count"}).AddRow(int64(1)) }},
		{"sellers", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"count"}).AddRow(int64(1)) }},
		{"products", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"count"}).AddRow(int64(1)) }},
		{"orders", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"count"}).AddRow(int64(1)) }},
		{"reviews", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"count"}).AddRow(int64(1)) }},
		{"revenue", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"revenue"}).AddRow(decimal.NewFromInt(2)) }},
		{"roles", func() *pgxmock.Rows { return pgxmock.NewRows([]string{"role", "count"}).AddRow(m.RoleBuyer, int64(1)) }},
		{"statuses", func() *pgxmock.Rows {
			return pgxmock.NewRows([]string{"status", "count"}).AddRow(m.StatusPaid, int64(1))
		}},
		{"top products", func() *pgxmock.Rows {
			return pgxmock.NewRows([]string{"id", "name", "revenue", "units"}).AddRow(int64(1), "p1", decimal.NewFromInt(2), int64(1))
		}},
	}
	for failed, stage := range stages {
		t.Run(stage.name+" failure", func(t *testing.T) {
			db := v2ReadMock(t)
			for i := 0; i <= failed; i++ {
				expect := db.ExpectQuery("SELECT").WithArgs(v2ReadAnyArgs([]int{0, 0, 0, 1, 0, 3, 0, 1, 3}[i])...)
				if i == failed {
					expect.WillReturnError(v2ReadFailure)
				} else {
					expect.WillReturnRows(stages[i].rows())
				}
			}
			got, err := NewV2Repository(db, 0).PlatformReport(context.Background())
			v2AssertReadFailure(t, got, err, v2ReadFailure)
		})
	}
	t.Run("success", func(t *testing.T) {
		db := v2ReadMock(t)
		for i, stage := range stages {
			db.ExpectQuery("SELECT").WithArgs(v2ReadAnyArgs([]int{0, 0, 0, 1, 0, 3, 0, 1, 3}[i])...).WillReturnRows(stage.rows())
		}
		got, err := NewV2Repository(db, 0).PlatformReport(context.Background())
		if err != nil || got.TotalUsers != 1 || got.TotalSellers != 1 || got.TotalProducts != 1 || got.TotalOrders != 1 || got.TotalReviews != 1 || !got.TotalRevenue.Equal(decimal.NewFromInt(2)) || len(got.UsersByRole) != 1 || len(got.OrdersByStatus) != 1 || len(got.TopProducts) != 1 {
			t.Fatalf("got %#v, %v", got, err)
		}
	})
}

func v2ReadAnyArgs(n int) []any {
	args := make([]any, n)
	for i := range args {
		args[i] = pgxmock.AnyArg()
	}
	return args
}

func v2ReadBox[T any](call func(*V2Repository) (T, error)) func(*V2Repository) (any, error) {
	return func(r *V2Repository) (any, error) { return call(r) }
}

func TestV2Read_PublicSingleErrors(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(*V2Repository) (any, error)
	}{
		{"user", v2ReadBox(func(r *V2Repository) (d.User, error) { return r.GetUser(ctx, 1) })},
		{"user by email", v2ReadBox(func(r *V2Repository) (d.User, error) { return r.FindUserByEmail(ctx, "u1@example.test") })},
		{"seller", v2ReadBox(func(r *V2Repository) (d.Seller, error) { return r.GetSeller(ctx, 1) })},
		{"seller by owner", v2ReadBox(func(r *V2Repository) (d.Seller, error) { return r.FindSellerByUser(ctx, 1) })},
		{"category", v2ReadBox(func(r *V2Repository) (d.Category, error) { return r.GetCategory(ctx, 1) })},
		{"address", v2ReadBox(func(r *V2Repository) (d.Address, error) { return r.GetAddress(ctx, 1) })},
		{"product", v2ReadBox(func(r *V2Repository) (d.Product, error) { return r.GetProduct(ctx, 1) })},
		{"product metadata", v2ReadBox(func(r *V2Repository) (s.ProductMetadata, error) { return r.GetProductMetadata(ctx, 1) })},
		{"review", v2ReadBox(func(r *V2Repository) (d.Review, error) { return r.GetReview(ctx, 1) })},
		{"cart", v2ReadBox(func(r *V2Repository) (d.Cart, error) { return r.GetCart(ctx, 1, false) })},
		{"order", v2ReadBox(func(r *V2Repository) (d.Order, error) { return r.GetOrder(ctx, 1, false) })},
		{"receipt", v2ReadBox(func(r *V2Repository) (d.Receipt, error) {
			return r.GetReceipt(ctx, 1, "00000000-0000-4000-8000-000000000001")
		})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, fault := range []struct {
				name        string
				cause, want error
			}{
				{"partial scan", v2ReadFailure, v2ReadFailure},
				{"not found", pgx.ErrNoRows, s.ErrNotFound},
			} {
				t.Run(fault.name, func(t *testing.T) {
					r := NewV2Repository(v2RowDatabase{row: v2PartialScanRow{err: fault.cause}}, 0)
					got, err := tc.call(r)
					if !errors.Is(err, fault.want) {
						t.Errorf("error = %v, want errors.Is(_, %v)", err, fault.want)
					}
					if !reflect.ValueOf(got).IsZero() {
						t.Errorf("error returned nonzero result: %#v", got)
					}
				})
			}
		})
	}
}
