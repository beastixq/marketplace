package repository

import (
	"context"
	"errors"
	"sort"

	sq "github.com/Masterminds/squirrel"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5"
)

type v2ProductRow struct {
	productRow
	CategoryIDs []int64
	Revision    int64
}

func (p v2ProductRow) domain() d.Product {
	return d.Product{Product: p.toModel(), CategoryIDs: p.CategoryIDs, Revision: p.Revision}
}
func v2ScanProduct(row pgx.Row) (d.Product, error) {
	var p v2ProductRow
	err := row.Scan(&p.ID, &p.SellerID, &p.Name, &p.Description, &p.Price, &p.StockQuantity, &p.ReservedQuantity, &p.Rating, &p.CreatedAt, &p.DeletedAt, &p.Revision, &p.CategoryIDs)
	if err != nil {
		return d.Product{}, err
	}
	return p.domain(), nil
}
func v2Products() sq.SelectBuilder {
	// The correlated array is evaluated in the same MVCC snapshot as the product.
	return v2Select("p.id", "p.seller_id", "p.name", "p.description", "p.price", "p.stock_quantity", "p.reserved_quantity", "p.rating", "p.created_at", "p.deleted_at", "p.revision", "ARRAY(SELECT pc.category_id FROM product_categories pc WHERE pc.product_id=p.id ORDER BY pc.category_id)").From("products p")
}
func (r *V2Repository) GetProduct(ctx context.Context, id int64) (d.Product, error) {
	return v2One(ctx, r, v2Products().Where(sq.Eq{"p.id": id}), v2ScanProduct)
}
func (r *V2Repository) LockProducts(ctx context.Context, ids []int64) ([]d.Product, error) {
	if err := v2RequireTx(ctx); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []d.Product{}, nil
	}
	locked, err := v2Many(ctx, r, v2Select("id").From("products").Where(sq.Eq{"id": ids}).OrderBy("id ASC").Suffix("FOR UPDATE"), func(row pgx.Row) (int64, error) { var id int64; err := row.Scan(&id); return id, err })
	if err != nil {
		return nil, err
	}
	if len(locked) == 0 {
		return []d.Product{}, nil
	}
	// A fresh statement snapshot after lock acquisition includes category changes
	// committed by a writer we may have waited for.
	return v2Many(ctx, r, v2Products().Where(sq.Eq{"p.id": locked}).OrderBy("p.id ASC"), v2ScanProduct)
}
func (r *V2Repository) ListProducts(ctx context.Context, f d.ProductFilter) (d.List[d.Product], error) {
	q := v2Products()
	if !f.IncludeDeleted {
		q = q.Where(sq.Eq{"p.deleted_at": nil})
	}
	if f.Search != "" {
		q = q.Where(sq.ILike{"p.name": v2Substring(f.Search)})
	}
	if f.SellerID != nil {
		q = q.Where(sq.Eq{"p.seller_id": *f.SellerID})
	}
	if len(f.CategoryIDs) > 0 {
		q = q.Where(sq.Expr("p.id IN (?)", v2Select("pc.product_id").From("product_categories pc").Where(sq.Eq{"pc.category_id": f.CategoryIDs}).PlaceholderFormat(sq.Question)))
	}
	if f.MinPrice != nil {
		q = q.Where(sq.GtOrEq{"p.price": *f.MinPrice})
	}
	if f.MaxPrice != nil {
		q = q.Where(sq.LtOrEq{"p.price": *f.MaxPrice})
	}
	switch f.SortingOrder {
	case "asc":
		q = q.OrderBy("p.price ASC", "p.id ASC")
	case "desc":
		q = q.OrderBy("p.price DESC", "p.id DESC")
	default:
		q = q.OrderBy("p.id ASC")
	}
	return v2List(ctx, r, q, f.Page, v2ScanProduct)
}
func (r *V2Repository) replaceV2Categories(ctx context.Context, id int64, ids []int64) error {
	q := v2Delete("product_categories").Where(sq.Eq{"product_id": id})
	sql, args, err := q.ToSql()
	if err != nil {
		return v2Error(err)
	}
	if _, err = getConn(ctx, r.pool).Exec(ctx, sql, args...); err != nil {
		return v2Error(err)
	}
	ids = append([]int64(nil), ids...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return nil
	}
	insert := v2Insert("product_categories").Columns("product_id", "category_id")
	for i, cid := range ids {
		if i == 0 || cid != ids[i-1] {
			insert = insert.Values(id, cid)
		}
	}
	return r.exec(ctx, insert)
}
func (r *V2Repository) InsertProduct(ctx context.Context, p d.Product) (out d.Product, err error) {
	err = r.WithinTx(ctx, func(ctx context.Context) error {
		id, err := v2One(ctx, r, v2Insert("products").Columns("seller_id", "name", "description", "price", "stock_quantity").Values(p.SellerID, p.Name, p.Description, p.Price, p.StockQuantity).Suffix("RETURNING id"), func(row pgx.Row) (int64, error) { var id int64; err := row.Scan(&id); return id, err })
		if err != nil {
			return err
		}
		if err = r.replaceV2Categories(ctx, id, p.CategoryIDs); err != nil {
			return err
		}
		out, err = r.GetProduct(ctx, id)
		return err
	})
	if err != nil {
		return d.Product{}, err
	}
	return out, nil
}
func (r *V2Repository) SaveProduct(ctx context.Context, p d.Product, expected int64) (out d.Product, err error) {
	err = r.WithinTx(ctx, func(ctx context.Context) error {
		// Price history requires a non-null database actor even outside HTTP.
		_, err := v2One(ctx, r, v2Select("set_config('app.current_user', current_user, true)"), func(row pgx.Row) (string, error) { var v string; err := row.Scan(&v); return v, err })
		if err != nil {
			return err
		}
		err = r.exec(ctx, v2Update("products").Set("name", p.Name).Set("description", p.Description).Set("price", p.Price).Set("stock_quantity", p.StockQuantity).Where(sq.Eq{"id": p.ID, "revision": expected, "deleted_at": nil}))
		if errors.Is(err, s.ErrNotFound) {
			return s.ErrStaleProduct
		}
		if err != nil {
			return err
		}
		if err = r.replaceV2Categories(ctx, p.ID, p.CategoryIDs); err != nil {
			return err
		}
		out, err = r.GetProduct(ctx, p.ID)
		return err
	})
	if err != nil {
		return d.Product{}, err
	}
	return out, nil
}
func (r *V2Repository) DeleteProduct(ctx context.Context, id, expected int64) error {
	err := r.exec(ctx, v2Update("products").Set("deleted_at", sq.Expr("now()")).Where(sq.Eq{"id": id, "revision": expected, "deleted_at": nil}))
	if errors.Is(err, s.ErrNotFound) {
		return s.ErrStaleProduct
	}
	return err
}
func v2ScanPriceHistory(row pgx.Row) (d.PriceHistory, error) {
	var v productPriceHistoryRow
	err := row.Scan(&v.ID, &v.ProductID, &v.OldPrice, &v.NewPrice, &v.ChangedAt, &v.ChangedBy)
	if err != nil {
		return d.PriceHistory{}, err
	}
	return v.toModel(), nil
}
func (r *V2Repository) ListProductPriceHistory(ctx context.Context, id int64, f d.HistoryFilter) (d.List[d.PriceHistory], error) {
	q := v2Select("id", "product_id", "old_price", "new_price", "changed_at", "changed_by").From("product_price_history").Where(sq.Eq{"product_id": id}).OrderBy("changed_at DESC", "id DESC")
	if f.From != nil {
		q = q.Where(sq.GtOrEq{"changed_at": f.From.UTC()})
	}
	if f.To != nil {
		q = q.Where(sq.Lt{"changed_at": f.To.UTC()})
	}
	return v2List(ctx, r, q, f.Page, v2ScanPriceHistory)
}
