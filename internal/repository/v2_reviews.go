package repository

import (
	"context"
	"errors"
	sq "github.com/Masterminds/squirrel"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/jackc/pgx/v5"
)

type v2ReviewRow struct {
	reviewRow
	AuthorName string
}

func v2ScanReview(row pgx.Row) (d.Review, error) {
	var v v2ReviewRow
	err := row.Scan(&v.ID, &v.UserID, &v.ProductID, &v.Rating, &v.Comment, &v.CreatedAt, &v.AuthorName)
	if err != nil {
		return d.Review{}, err
	}
	return d.Review{Review: v.toModel(), AuthorName: v.AuthorName}, nil
}
func v2Reviews() sq.SelectBuilder {
	return v2Select("r.id", "r.user_id", "r.product_id", "r.rating", "r.comment", "r.created_at", "COALESCE(NULLIF(trim(u.full_name), ''), 'Покупатель')").From("reviews r").Join("users u ON u.id=r.user_id")
}
func (r *V2Repository) GetReview(ctx context.Context, id int64) (d.Review, error) {
	return v2One(ctx, r, v2Reviews().Where(sq.Eq{"r.id": id}), v2ScanReview)
}
func (r *V2Repository) ListReviews(ctx context.Context, f d.ReviewFilter) (d.List[d.Review], error) {
	q := v2Reviews().OrderBy("r.created_at DESC", "r.id DESC")
	if f.ProductID != nil {
		q = q.Where(sq.Eq{"r.product_id": *f.ProductID})
	}
	if f.UserID != nil {
		q = q.Where(sq.Eq{"r.user_id": *f.UserID})
	}
	return v2List(ctx, r, q, f.Page, v2ScanReview)
}
func (r *V2Repository) HasDeliveredPurchase(ctx context.Context, uid, pid int64) (bool, error) {
	sql, args, err := v2Select("1").From("orders o").Join("order_items i ON i.order_id=o.id").Where(sq.Eq{"o.user_id": uid, "o.status": "delivered", "i.product_id": pid}).Limit(1).ToSql()
	if err != nil {
		return false, v2Error(err)
	}
	var one int
	err = getConn(ctx, r.pool).QueryRow(ctx, sql, args...).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, v2Error(err)
}
func (r *V2Repository) InsertReview(ctx context.Context, v d.Review) (out d.Review, err error) {
	err = r.WithinTx(ctx, func(ctx context.Context) error {
		id, e := v2One(ctx, r, v2Insert("reviews").Columns("user_id", "product_id", "rating", "comment").Values(v.UserID, v.ProductID, v.Rating, v.Comment).Suffix("RETURNING id"), func(row pgx.Row) (int64, error) { var id int64; e := row.Scan(&id); return id, e })
		if e != nil {
			return e
		}
		out, e = r.GetReview(ctx, id)
		return e
	})
	if err != nil {
		return d.Review{}, err
	}
	return out, nil
}
func (r *V2Repository) SaveReview(ctx context.Context, v d.Review) (out d.Review, err error) {
	err = r.WithinTx(ctx, func(ctx context.Context) error {
		if err := r.exec(ctx, v2Update("reviews").Set("rating", v.Rating).Set("comment", v.Comment).Where(sq.Eq{"id": v.ID})); err != nil {
			return err
		}
		var err error
		out, err = r.GetReview(ctx, v.ID)
		return err
	})
	if err != nil {
		return d.Review{}, err
	}
	return out, nil
}

func (r *V2Repository) DeleteReview(ctx context.Context, id int64) error {
	return r.exec(ctx, v2Delete("reviews").Where(sq.Eq{"id": id}))
}
