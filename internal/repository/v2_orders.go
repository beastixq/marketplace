package repository

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	sq "github.com/Masterminds/squirrel"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type v2OrderRow struct {
	ID, BuyerID                  int64
	SellerID, AddressID          *int64
	Status                       m.OrderStatus
	TotalAmount                  decimal.Decimal
	CreatedAt                    time.Time
	CheckedOutAt                 *time.Time
	PaymentExpiresAt             *time.Time
	PaymentPolicy                d.PaymentPolicy
	SnapshotID                   *int64
	City, Street, House, ZipCode *string
	IsDefault                    *bool
}

func v2OrderQuery() sq.SelectBuilder {
	return v2Select("o.id", "o.user_id", "o.seller_id", "o.address_id", "o.status", "o.total_amount", "o.created_at", "o.checked_out_at", "o.payment_expires_at", "o.payment_policy", "o.snapshot_address_id", "o.snapshot_city", "o.snapshot_street", "o.snapshot_house", "o.snapshot_zip_code", "o.snapshot_is_default").From("orders o")
}
func v2ScanOrderRow(row pgx.Row) (v2OrderRow, error) {
	var o v2OrderRow
	err := row.Scan(&o.ID, &o.BuyerID, &o.SellerID, &o.AddressID, &o.Status, &o.TotalAmount, &o.CreatedAt, &o.CheckedOutAt, &o.PaymentExpiresAt, &o.PaymentPolicy, &o.SnapshotID, &o.City, &o.Street, &o.House, &o.ZipCode, &o.IsDefault)
	if err != nil {
		return v2OrderRow{}, err
	}
	return o, nil
}
func (r *V2Repository) readV2Order(ctx context.Context, row v2OrderRow) (d.Order, error) {
	o := d.Order{ID: row.ID, BuyerID: row.BuyerID, SellerID: row.SellerID, AddressID: row.AddressID, Status: row.Status, TotalAmount: row.TotalAmount, CreatedAt: row.CreatedAt, CheckedOutAt: row.CheckedOutAt, PaymentPolicy: row.PaymentPolicy, PaymentExpiresAt: row.CreatedAt.Add(r.legacyPaymentTTL)}
	if row.PaymentExpiresAt != nil {
		o.PaymentExpiresAt = *row.PaymentExpiresAt
	}
	if row.PaymentPolicy == d.PolicyV2 {
		if row.SnapshotID == nil || row.City == nil || row.Street == nil || row.House == nil || row.ZipCode == nil || row.IsDefault == nil {
			return d.Order{}, errors.New("v2 order has incomplete persisted snapshot")
		}
		o.Address = &d.AddressSnapshot{ID: *row.SnapshotID, City: *row.City, Street: *row.Street, House: *row.House, ZipCode: *row.ZipCode, IsDefault: *row.IsDefault}
	}

	var err error
	o.Items, err = v2Many(ctx, r, v2Select("i.product_id", "p.name", "i.quantity", "i.price_at_purchase", "i.quantity*i.price_at_purchase").From("order_items i").Join("products p ON p.id=i.product_id").Where(sq.Eq{"i.order_id": o.ID}).OrderBy("i.product_id ASC"), v2ScanOrderItem)
	if err != nil {
		return d.Order{}, err
	}
	return o, nil
}
func (r *V2Repository) GetOrder(ctx context.Context, id int64, lock bool) (d.Order, error) {
	q := v2OrderQuery().Where(sq.Eq{"o.id": id}).Where(sq.NotEq{"o.status": "draft"})
	if lock {
		if err := v2RequireTx(ctx); err != nil {
			return d.Order{}, err
		}
		q = q.Suffix("FOR UPDATE OF o")
	}
	row, err := v2One(ctx, r, q, v2ScanOrderRow)
	if err != nil {
		return d.Order{}, err
	}
	return r.readV2Order(ctx, row)
}
func (r *V2Repository) ListOrders(ctx context.Context, f d.OrderFilter) (d.List[d.Order], error) {
	q := v2OrderQuery().Where(sq.NotEq{"o.status": "draft"}).OrderBy("o.created_at DESC", "o.id DESC")
	if f.BuyerID != nil {
		q = q.Where(sq.Eq{"o.user_id": *f.BuyerID})
	}
	if f.SellerID != nil {
		q = q.Where(sq.Eq{"o.seller_id": *f.SellerID})
	}
	if f.Status != nil {
		q = q.Where(sq.Eq{"o.status": *f.Status})
	}
	rows, err := v2List(ctx, r, q, f.Page, v2ScanOrderRow)
	if err != nil {
		return d.List[d.Order]{}, err
	}
	out := d.List[d.Order]{Page: rows.Page, Limit: rows.Limit, HasMore: rows.HasMore, Items: make([]d.Order, 0, len(rows.Items))}
	for _, row := range rows.Items {
		o, err := r.readV2Order(ctx, row)
		if err != nil {
			return d.List[d.Order]{}, err
		}
		out.Items = append(out.Items, o)
	}
	return out, nil
}
func (r *V2Repository) lockUserCart(ctx context.Context, userID int64) error {
	if err := v2RequireTx(ctx); err != nil {
		return err
	}
	const cartLockNamespace int64 = 1_000_000_000_000
	query, args, err := v2Select().Column(sq.Expr("pg_advisory_xact_lock(?)", cartLockNamespace+userID)).ToSql()
	if err != nil {
		return err
	}
	_, err = getConn(ctx, r.pool).Exec(ctx, query, args...)
	return err
}

func (r *V2Repository) GetCart(ctx context.Context, uid int64, lock bool) (d.Cart, error) {
	if lock {
		if err := v2RequireTx(ctx); err != nil {
			return d.Cart{}, err
		}
		if err := r.lockUserCart(ctx, uid); err != nil {
			return d.Cart{}, v2Error(err)
		}
	}
	q := v2Select("id", "user_id", "created_at").From("orders").Where(sq.Eq{"user_id": uid, "status": "draft"})
	if lock {
		q = q.Suffix("FOR UPDATE")
	}
	cart, err := v2One(ctx, r, q, v2ScanCart)
	if err != nil {
		return d.Cart{}, err
	}
	cart.Items, err = v2Many(ctx, r, v2Select("p.id", "p.seller_id", "p.name", "i.quantity", "p.price", "i.quantity*p.price", "p.deleted_at").From("order_items i").Join("products p ON p.id=i.product_id").Where(sq.Eq{"i.order_id": cart.ID}).OrderBy("p.id ASC"), v2ScanCartItem)
	if err != nil {
		return d.Cart{}, err
	}
	for _, item := range cart.Items {
		cart.TotalAmount = cart.TotalAmount.Add(item.LineAmount)
	}
	return cart, nil
}
func (r *V2Repository) EnsureCart(ctx context.Context, uid int64) (out d.Cart, err error) {
	err = r.WithinTx(ctx, func(ctx context.Context) error {
		if err := r.lockUserCart(ctx, uid); err != nil {
			return v2Error(err)
		}
		q := v2Insert("orders").Columns("user_id", "status", "total_amount").Values(uid, "draft", decimal.Zero).Suffix("ON CONFLICT (user_id) WHERE status='draft' DO NOTHING")
		sql, args, e := q.ToSql()
		if e != nil {
			return v2Error(e)
		}
		if _, e = getConn(ctx, r.pool).Exec(ctx, sql, args...); e != nil {
			return v2Error(e)
		}
		out, e = r.GetCart(ctx, uid, true)
		return e
	})
	if err != nil {
		return d.Cart{}, err
	}
	return out, nil
}
func (r *V2Repository) SetCartItem(ctx context.Context, cartID, pid int64, quantity int, create bool) error {
	if err := v2RequireTx(ctx); err != nil {
		return err
	}
	if create {
		// Parameter expressions keep INSERT ... SELECT values bound alongside product ID.
		q := v2Insert("order_items").Columns("order_id", "product_id", "quantity", "price_at_purchase").Select(sq.Select().Column(sq.Expr("?", cartID)).Column("p.id").Column(sq.Expr("?", quantity)).Column("p.price").From("products p").Where(sq.Eq{"p.id": pid}))
		return r.exec(ctx, q)
	}
	return r.exec(ctx, v2Update("order_items").Set("quantity", quantity).Where(sq.Eq{"order_id": cartID, "product_id": pid}))
}
func (r *V2Repository) DeleteCartItem(ctx context.Context, cartID, pid int64) error {
	return r.exec(ctx, v2Delete("order_items").Where(sq.Eq{"order_id": cartID, "product_id": pid}))
}

func (r *V2Repository) CompleteCheckout(ctx context.Context, cart d.Cart, orders []d.Order) ([]d.Order, error) {
	if err := v2RequireTx(ctx); err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, s.ErrConflict
	}
	out := make([]d.Order, 0, len(orders))
	reserve := make(map[int64]int)
	for _, order := range orders {
		for _, item := range order.Items {
			reserve[item.ProductID] += item.Quantity
		}
	}
	for _, pid := range sortedV2IDs(reserve) {
		if err := r.exec(ctx, v2Update("products").Set("reserved_quantity", sq.Expr("reserved_quantity+?", reserve[pid])).Where(sq.Eq{"id": pid})); err != nil {
			return nil, err
		}
	}
	for _, order := range orders {
		if order.Address == nil || order.SellerID == nil || order.CheckedOutAt == nil {
			return nil, s.ErrConflict
		}
		a := order.Address
		values := map[string]any{"user_id": order.BuyerID, "seller_id": *order.SellerID, "address_id": a.ID, "status": order.Status, "total_amount": order.TotalAmount, "payment_policy": order.PaymentPolicy, "checked_out_at": *order.CheckedOutAt, "payment_expires_at": order.PaymentExpiresAt, "snapshot_address_id": a.ID, "snapshot_city": a.City, "snapshot_street": a.Street, "snapshot_house": a.House, "snapshot_zip_code": a.ZipCode, "snapshot_is_default": a.IsDefault, "updated_at": sq.Expr("now()")}
		var id int64
		if len(orders) == 1 {
			if err := r.exec(ctx, v2Update("orders").SetMap(values).Where(sq.Eq{"id": cart.ID, "user_id": cart.BuyerID, "status": "draft"})); err != nil {
				return nil, err
			}
			id = cart.ID
			q := v2Delete("order_items").Where(sq.Eq{"order_id": id})
			sql, args, e := q.ToSql()
			if e != nil {
				return nil, v2Error(e)
			}
			if _, e = getConn(ctx, r.pool).Exec(ctx, sql, args...); e != nil {
				return nil, v2Error(e)
			}
		} else {
			var err error
			id, err = v2One(ctx, r, v2Insert("orders").SetMap(values).Suffix("RETURNING id"), func(row pgx.Row) (int64, error) { var id int64; err := row.Scan(&id); return id, err })
			if err != nil {
				return nil, err
			}
		}
		q := v2Insert("order_items").Columns("order_id", "product_id", "quantity", "price_at_purchase")
		for _, item := range order.Items {
			q = q.Values(id, item.ProductID, item.Quantity, item.PriceAtPurchase)
		}
		if len(order.Items) > 0 {
			if err := r.exec(ctx, q); err != nil {
				return nil, err
			}
		}
		saved, err := r.GetOrder(ctx, id, false)
		if err != nil {
			return nil, err
		}
		out = append(out, saved)
	}
	if len(orders) > 1 {
		if err := r.exec(ctx, v2Delete("orders").Where(sq.Eq{"id": cart.ID, "user_id": cart.BuyerID, "status": "draft"})); err != nil {
			return nil, err
		}
	}
	return out, nil
}
func sortedV2IDs[V any](values map[int64]V) []int64 {
	ids := make([]int64, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
func (r *V2Repository) TransitionOrder(ctx context.Context, order d.Order, to m.OrderStatus, deltas []d.InventoryDelta) (d.Order, error) {
	if err := v2RequireTx(ctx); err != nil {
		return d.Order{}, err
	}
	deltas = append([]d.InventoryDelta(nil), deltas...)
	slices.SortFunc(deltas, func(a, b d.InventoryDelta) int { return cmp.Compare(a.ProductID, b.ProductID) })
	for _, delta := range deltas {
		if err := r.exec(ctx, v2Update("products").Set("stock_quantity", sq.Expr("stock_quantity+?", delta.Stock)).Set("reserved_quantity", sq.Expr("reserved_quantity+?", delta.Reserved)).Where(sq.Eq{"id": delta.ProductID})); err != nil {
			return d.Order{}, err
		}
	}
	if err := r.exec(ctx, v2Update("orders").Set("status", to).Set("updated_at", sq.Expr("now()")).Where(sq.Eq{"id": order.ID, "status": order.Status})); err != nil {
		return d.Order{}, err
	}
	return r.GetOrder(ctx, order.ID, false)
}
func (r *V2Repository) ListExpiredOrders(ctx context.Context, now time.Time) ([]int64, error) {
	return v2Many(ctx, r, v2Select("id").From("orders").Where(sq.Eq{"status": m.StatusPending}).Where(sq.Or{sq.And{sq.Eq{"payment_policy": d.PolicyV2}, sq.LtOrEq{"payment_expires_at": now.UTC()}}, sq.And{sq.Eq{"payment_policy": d.PolicyLegacy}, sq.LtOrEq{"created_at": now.Add(-r.legacyPaymentTTL).UTC()}}}).OrderBy("id ASC"), func(row pgx.Row) (int64, error) { var id int64; err := row.Scan(&id); return id, err })
}
