package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	m "github.com/beastixq/marketplace/internal/model"
	"github.com/beastixq/marketplace/internal/service"

	"github.com/jackc/pgx/v5"
)

type OrderRepoImpl struct {
	pool Database
}

func NewOrderRepo(pool Database) OrderRepoImpl {
	return OrderRepoImpl{pool: pool}
}

func (or OrderRepoImpl) GetOrderByID(ctx context.Context, id int64) (o m.Order, err error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	sql, args, err := psql.Select("id", "user_id", "address_id", "seller_id", "status", "total_amount", "created_at", "updated_at").From("orders").Where(sq.Eq{"id": id}).ToSql()
	if err != nil {
		return m.Order{}, fmt.Errorf("%w: %v", ErrToSql, err)
	}
	row := getConn(ctx, or.pool).QueryRow(ctx, sql, args...)
	var order orderRow
	if err = row.Scan(&order.ID, &order.UserID, &order.AddressID, &order.SellerID, &order.Status, &order.TotalAmount, &order.CreatedAt, &order.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return m.Order{}, service.ErrNotFound
		}
		return m.Order{}, fmt.Errorf("%w: %v", ErrToScan, err)
	}
	return order.toModel(), nil
}

func (or OrderRepoImpl) GetOrdersByUserID(ctx context.Context, userID int64, pg m.PaginationOpts) (orders []m.Order, err error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	qb := psql.
		Select("id", "user_id", "address_id", "seller_id", "status", "total_amount", "created_at", "updated_at").
		From("orders").
		Where(sq.Eq{"user_id": userID}).
		OrderBy("created_at DESC")
	if pg.Page > 0 && pg.Limit > 0 {
		qb = qb.Offset(uint64((pg.Page - 1) * pg.Limit)).Limit(uint64(pg.Limit))
	}
	sql, args, err := qb.ToSql()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrToSql, err)
	}
	rows, err := getConn(ctx, or.pool).Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrQuery, err)
	}
	defer rows.Close()
	orders = make([]m.Order, 0)
	var orow orderRow
	for rows.Next() {
		err = rows.Scan(&orow.ID, &orow.UserID, &orow.AddressID, &orow.SellerID, &orow.Status, &orow.TotalAmount, &orow.CreatedAt, &orow.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrToScan, err)
		}
		orders = append(orders, orow.toModel())
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRowsIteration, err)
	}
	return orders, nil
}

func (or OrderRepoImpl) GetExpiredPendingOrders(ctx context.Context, deadline time.Time) ([]m.Order, error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	sql, args, err := psql.
		Select("id", "user_id", "address_id", "seller_id", "status", "total_amount", "created_at", "updated_at").
		From("orders").
		Where(sq.Eq{"status": "pending"}).
		Where(sq.LtOrEq{"created_at": deadline}).
		Where(sq.Eq{"payment_policy": "legacy"}).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrToSql, err)
	}
	rows, err := getConn(ctx, or.pool).Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrQuery, err)
	}
	defer rows.Close()
	orders := make([]m.Order, 0)
	var orow orderRow
	for rows.Next() {
		if err = rows.Scan(&orow.ID, &orow.UserID, &orow.AddressID, &orow.SellerID, &orow.Status, &orow.TotalAmount, &orow.CreatedAt, &orow.UpdatedAt); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrToScan, err)
		}
		orders = append(orders, orow.toModel())
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRowsIteration, err)
	}
	return orders, nil
}

func (or OrderRepoImpl) CreateOrder(ctx context.Context, oc m.OrderCreate) (id int64, err error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	sql, args, err := psql.Insert("orders").Columns("user_id", "address_id", "seller_id", "status", "total_amount").Values(oc.UserID, oc.AddressID, oc.SellerID, oc.Status, sq.Expr("?::numeric(12,2)", oc.TotalAmount)).Suffix("RETURNING id").ToSql()
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrToSql, err)
	}
	row := getConn(ctx, or.pool).QueryRow(ctx, sql, args...)
	if err = row.Scan(&id); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrToScan, err)
	}
	return id, nil
}

func (or OrderRepoImpl) UpdateOrder(ctx context.Context, id int64, ou m.OrderUpdate) (o m.Order, err error) {
	if ou.UserID == nil && ou.AddressID == nil && ou.Status == nil && ou.TotalAmount == nil && ou.SellerID == nil {
		return m.Order{}, service.ErrNoChangesInUpdate
	}

	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	ub := psql.Update("orders").Where(sq.Eq{"id": id})
	if ou.UserID != nil {
		ub = ub.Set("user_id", *ou.UserID)
	}
	if ou.SellerID != nil {
		ub = ub.Set("seller_id", *ou.SellerID)
	}
	if ou.AddressID != nil {
		ub = ub.Set("address_id", *ou.AddressID)
	}
	if ou.Status != nil {
		ub = ub.Set("status", *ou.Status)
	}
	if ou.TotalAmount != nil {
		ub = ub.Set("total_amount", sq.Expr("?::numeric(12,2)", *ou.TotalAmount))
	}
	ub = ub.Suffix("RETURNING id, user_id, address_id, seller_id, status, total_amount, created_at, updated_at")
	sql, args, err := ub.ToSql()
	if err != nil {
		return m.Order{}, fmt.Errorf("%w: %v", ErrToSql, err)
	}
	row := getConn(ctx, or.pool).QueryRow(ctx, sql, args...)
	var order orderRow
	if err = row.Scan(&order.ID, &order.UserID, &order.AddressID, &order.SellerID, &order.Status, &order.TotalAmount, &order.CreatedAt, &order.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return m.Order{}, service.ErrNotFound
		}
		return m.Order{}, fmt.Errorf("%w: %v", ErrToScan, err)
	}
	return order.toModel(), nil
}

func (or OrderRepoImpl) UpdateOrderStatus(ctx context.Context, id int64, from []m.OrderStatus, to m.OrderStatus) error {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	sql, args, err := psql.
		Update("orders").
		Set("status", to).
		Set("updated_at", sq.Expr("NOW()")).
		Where(sq.Eq{"id": id}).
		Where(sq.Eq{"status": from}).
		ToSql()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToSql, err)
	}
	res, err := getConn(ctx, or.pool).Exec(ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrExec, err)
	}
	if res.RowsAffected() == 0 {
		return service.ErrNotFound
	}
	return nil
}

func (or OrderRepoImpl) DeleteOrderByID(ctx context.Context, id int64) (err error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	sql, args, err := psql.
		Delete("orders").
		Where(sq.Eq{"id": id}).
		ToSql()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrToSql, err)
	}
	if _, err = getConn(ctx, or.pool).Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("%w: %v", ErrExec, err)
	}
	return nil
}

// cartLockNamespace separates cart advisory locks from any other use of
// pg_advisory_xact_lock in the system.
const cartLockNamespace int64 = 1_000_000_000_000

func cartLockKey(userID int64) int64 {
	return cartLockNamespace + userID
}

// LockUserCart serializes cart mutations for one user via PostgreSQL advisory
// lock held for the duration of the current transaction. Caller MUST be inside
// a transaction.
func (or OrderRepoImpl) LockUserCart(ctx context.Context, userID int64) error {
	tx, ok := GetTxFromCtx(ctx)
	if !ok {
		return service.ErrMustBeInTransaction
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", cartLockKey(userID)); err != nil {
		return fmt.Errorf("%w: %v", ErrExec, err)
	}
	return nil
}

func (or OrderRepoImpl) GetSellerOrdersBySellerID(ctx context.Context, sellerID int64, pg m.PaginationOpts) (orders []m.Order, err error) {
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	qb := psql.
		Select("id", "user_id", "address_id", "seller_id", "status", "total_amount", "created_at", "updated_at").
		From("orders").
		Where(sq.Eq{"seller_id": sellerID}).
		OrderBy("created_at DESC")
	if pg.Page > 0 && pg.Limit > 0 {
		qb = qb.Offset(uint64((pg.Page - 1) * pg.Limit)).Limit(uint64(pg.Limit))
	}
	sql, args, err := qb.ToSql()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrToSql, err)
	}
	rows, err := getConn(ctx, or.pool).Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrQuery, err)
	}
	defer rows.Close()
	orders = make([]m.Order, 0)
	var orow orderRow
	for rows.Next() {
		err = rows.Scan(&orow.ID, &orow.UserID, &orow.AddressID, &orow.SellerID, &orow.Status, &orow.TotalAmount, &orow.CreatedAt, &orow.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrToScan, err)
		}
		orders = append(orders, orow.toModel())
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrRowsIteration, err)
	}
	return orders, nil
}
