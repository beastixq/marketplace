package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type V2Repository struct {
	pool             Database
	legacyPaymentTTL time.Duration
}

func NewV2Repository(pool Database, legacyPaymentTTL time.Duration) *V2Repository {
	if legacyPaymentTTL <= 0 {
		legacyPaymentTTL = 30 * time.Minute
	}
	return &V2Repository{pool: pool, legacyPaymentTTL: legacyPaymentTTL}
}

func (r *V2Repository) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return v2Error(NewPgxTxManager(r.pool).WithTransaction(ctx, fn))
}

func v2Error(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return s.ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case pgerrcode.UniqueViolation:
			if pe.TableName == "reviews" {
				return fmt.Errorf("v2 persistence: %w", s.ErrReviewAlreadyExists)
			}
			return fmt.Errorf("v2 persistence: %w", s.ErrConflict)
		case pgerrcode.CheckViolation:
			if pe.ConstraintName == "chk_products_reserved_le_stock" {
				return fmt.Errorf("v2 persistence: %w", s.ErrStockBelowReserved)
			}
			return fmt.Errorf("v2 persistence: %w", s.ErrConflict)
		case pgerrcode.ForeignKeyViolation, pgerrcode.NotNullViolation, pgerrcode.NumericValueOutOfRange:
			return fmt.Errorf("v2 persistence: %w", s.ErrConflict)
		}
	}
	return fmt.Errorf("v2 persistence: %w", err)
}

func v2Select(columns ...string) sq.SelectBuilder {
	return sq.StatementBuilder.PlaceholderFormat(sq.Dollar).Select(columns...)
}
func v2Insert(table string) sq.InsertBuilder {
	return sq.StatementBuilder.PlaceholderFormat(sq.Dollar).Insert(table)
}
func v2Update(table string) sq.UpdateBuilder {
	return sq.StatementBuilder.PlaceholderFormat(sq.Dollar).Update(table)
}
func v2Delete(table string) sq.DeleteBuilder {
	return sq.StatementBuilder.PlaceholderFormat(sq.Dollar).Delete(table)
}

type v2SQL interface{ ToSql() (string, []any, error) }

func (r *V2Repository) exec(ctx context.Context, q v2SQL) error {
	sql, args, err := q.ToSql()
	if err != nil {
		return v2Error(err)
	}
	result, err := getConn(ctx, r.pool).Exec(ctx, sql, args...)
	if err != nil {
		return v2Error(err)
	}
	if result.RowsAffected() == 0 {
		return s.ErrNotFound
	}
	return nil
}
func v2One[T any](ctx context.Context, r *V2Repository, q v2SQL, scan func(pgx.Row) (T, error)) (T, error) {
	var zero T
	sql, args, err := q.ToSql()
	if err != nil {
		return zero, v2Error(err)
	}
	value, err := scan(getConn(ctx, r.pool).QueryRow(ctx, sql, args...))
	if err != nil {
		return zero, v2Error(err)
	}
	return value, nil
}
func v2Many[T any](ctx context.Context, r *V2Repository, q v2SQL, scan func(pgx.Row) (T, error)) ([]T, error) {
	sql, args, err := q.ToSql()
	if err != nil {
		return nil, v2Error(err)
	}
	rows, err := getConn(ctx, r.pool).Query(ctx, sql, args...)
	if err != nil {
		return nil, v2Error(err)
	}
	defer rows.Close()
	values := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, v2Error(err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, v2Error(err)
	}
	return values, nil
}
func v2List[T any](ctx context.Context, r *V2Repository, q sq.SelectBuilder, page d.Page, scan func(pgx.Row) (T, error)) (d.List[T], error) {
	if page.Page < 1 {
		page.Page = 1
	}
	if page.Limit < 1 {
		page.Limit = 20
	}
	result := d.List[T]{Page: page.Page, Limit: page.Limit, Items: make([]T, 0)}
	if uint64(page.Page-1) > uint64(math.MaxInt64)/uint64(page.Limit) {
		return result, nil
	}
	var err error
	result.Items, err = v2Many(ctx, r, q.Limit(uint64(page.Limit)+1).Offset(uint64(page.Page-1)*uint64(page.Limit)), scan)
	if err != nil {
		return d.List[T]{}, err
	}
	if len(result.Items) > page.Limit {
		result.HasMore = true
		result.Items = result.Items[:page.Limit]
	}
	return result, nil
}
func v2RequireTx(ctx context.Context) error {
	if _, ok := GetTxFromCtx(ctx); !ok {
		return errors.New("v2 persistence requires transaction")
	}
	return nil
}

func v2Substring(value string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value) + "%"
}
