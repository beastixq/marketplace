package repository

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5"
)

func (r *V2Repository) GetProductMetadata(ctx context.Context, id int64) (s.ProductMetadata, error) {
	return v2One(ctx, r, v2Select("revision", "deleted_at IS NOT NULL").From("products").Where(sq.Eq{"id": id}), func(row pgx.Row) (s.ProductMetadata, error) {
		var meta s.ProductMetadata
		err := row.Scan(&meta.Revision, &meta.Deleted)
		return meta, err
	})
}

var _ s.ProductMetadataReader = (*V2Repository)(nil)
