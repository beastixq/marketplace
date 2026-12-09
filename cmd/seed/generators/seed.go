package generators

import (
	"context"
	"errors"
	"fmt"
	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"time"
)

const Password = "Seed123!"

type Counts struct{ Users, Sellers, Categories, Products, Addresses, Orders, Items, Reviews, PriceHistory int }

var psql = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// Seed populates only a fresh migrated database. All data becomes visible together.
func Seed(ctx context.Context, pool *pgxpool.Pool, profile string, bcryptCost int, paymentTTL time.Duration) (Counts, error) {
	if profile != "demo" && profile != "bulk" && profile != "large-catalog" {
		return Counts{}, fmt.Errorf("unknown profile %q", profile)
	}
	if paymentTTL <= 0 {
		return Counts{}, errors.New("payment TTL must be positive")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Counts{}, fmt.Errorf("begin seed: %w", err)
	}
	defer func() {
		rbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rbCtx)
	}()
	if err := requireFresh(ctx, tx); err != nil {
		return Counts{}, err
	}
	// Public teaching accounts share one documented password. Hash once at the configured
	// cost, so bulk does not spend time repeating thousands of identical bcrypt jobs.
	hash, err := bcrypt.GenerateFromPassword([]byte(Password), bcryptCost)
	if err != nil {
		return Counts{}, fmt.Errorf("hash seed password: %w", err)
	}
	s := newDataset(profile)
	if err := s.insert(ctx, tx, string(hash), paymentTTL); err != nil {
		return Counts{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Counts{}, fmt.Errorf("commit seed: %w", err)
	}
	return s.counts, nil
}

func requireFresh(ctx context.Context, tx pgx.Tx) error {
	// Squirrel cannot express LOCK. Prevent concurrent writes between the emptiness
	// check and commit, including two seed commands started at the same time.
	if _, err := tx.Exec(ctx, `LOCK TABLE users, sellers, categories, products, product_categories,
 addresses, orders, order_items, reviews, product_price_history, checkout_receipts
 IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return fmt.Errorf("lock fresh seed database (migrate through 017 first): %w", err)
	}
	for _, table := range []string{"sellers", "categories", "products", "product_categories", "addresses", "orders", "order_items", "reviews", "product_price_history", "checkout_receipts"} {
		query, args, err := psql.Select("1").From(table).Limit(1).ToSql()
		if err != nil {
			return err
		}
		var one int
		err = tx.QueryRow(ctx, query, args...).Scan(&one)
		if err == nil {
			return fmt.Errorf("database is not fresh: %s contains data; seed does not clear data", table)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check fresh %s: %w", table, err)
		}
	}
	query, args, err := psql.Select("email", "role", "full_name", "password_hash", "phone", "deleted_at").From("users").ToSql()
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("check baseline users: %w", err)
	}
	defer rows.Close()
	baseline := map[string][3]string{
		"admin@marketplace.local":   {"admin", "System Admin", "$2a$10$NCZo//GZesuCZdRDpb3kE.Uya2mnWx0f5m.eBxGzDCNN5YNof.V.W"},
		"analyst@marketplace.local": {"analyst", "System Analyst", "$2a$10$fRwTo9oql3Jwf.TDPpxpH.RCmcOkjFaOr.eSBJafHdkoCJUpyxH26"},
	}
	for rows.Next() {
		var email, role, name, hash string
		var phone *string
		var deleted *time.Time
		if err := rows.Scan(&email, &role, &name, &hash, &phone, &deleted); err != nil {
			return fmt.Errorf("read baseline user: %w", err)
		}
		want, ok := baseline[email]
		if !ok || [3]string{role, name, hash} != want || phone != nil || deleted != nil {
			return errors.New("database is not fresh: users differ from migration 008 baseline")
		}
	}
	return rows.Err()
}

func exec(ctx context.Context, tx pgx.Tx, builder sq.Sqlizer) error {
	query, args, err := builder.ToSql()
	if err != nil {
		return fmt.Errorf("build seed query: %w", err)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		return fmt.Errorf("execute seed query: %w", err)
	}
	return nil
}

func insertRows(ctx context.Context, tx pgx.Tx, table string, columns []string, values [][]any, returningIDs bool) ([]int64, error) {
	ids := make([]int64, 0, len(values))
	for start := 0; start < len(values); start += 200 {
		end := min(start+200, len(values))
		builder := psql.Insert(table).Columns(columns...)
		for _, row := range values[start:end] {
			builder = builder.Values(row...)
		}
		if !returningIDs {
			if err := exec(ctx, tx, builder); err != nil {
				return nil, fmt.Errorf("insert %s: %w", table, err)
			}
			continue
		}
		query, args, err := builder.Suffix("RETURNING id").ToSql()
		if err != nil {
			return nil, err
		}
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("insert %s: %w", table, err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		if len(ids) != end {
			return nil, fmt.Errorf("insert %s: expected %d returned IDs, got %d", table, end, len(ids))
		}
	}
	return ids, nil
}
