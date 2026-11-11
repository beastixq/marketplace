package v2

import (
	"context"

	d "github.com/beastixq/marketplace/internal/model/v2"
)

// ProductMetadata is the authoritative state needed before consulting a cached
// aggregate. Revision covers all fields of Product, including category links.
type ProductMetadata struct {
	Revision int64
	Deleted  bool
}

type ProductMetadataReader interface {
	// GetProductMetadata reads the current persistence state without caching or
	// locking. Missing rows return ErrNotFound; deleted rows set Deleted.
	GetProductMetadata(context.Context, int64) (ProductMetadata, error)
}

type ProductCache interface {
	// Get returns the complete domain aggregate for exactly this ID and revision.
	// A miss returns ErrNotFound. Callers must verify identity and active status.
	Get(context.Context, int64, int64) (d.Product, error)
	// Put publishes under the aggregate's own revision, never an earlier metadata
	// revision. Errors are best effort and must not fail a product read.
	Put(context.Context, d.Product) error
}

func (s *Service) cachedProduct(ctx context.Context, id int64) (d.Product, error) {
	if s.config.ProductCache != nil && s.config.ProductMetadata != nil {
		meta, err := s.config.ProductMetadata.GetProductMetadata(ctx, id)
		if err != nil {
			return d.Product{}, err
		}
		if meta.Deleted {
			return d.Product{}, ErrNotFound
		}
		p, err := s.config.ProductCache.Get(ctx, id, meta.Revision)
		if err == nil && p.ID == id && p.Revision == meta.Revision && p.DeletedAt == nil {
			return p, nil
		}
	}
	p, err := s.repo.GetProduct(ctx, id)
	if err != nil {
		return d.Product{}, err
	}
	if p.DeletedAt != nil {
		return d.Product{}, ErrNotFound
	}
	if s.config.ProductCache != nil && s.config.ProductMetadata != nil {
		// A concurrent mutation may have advanced revision since metadata was read.
		// Publishing the coherent aggregate under its own revision is still safe.
		_ = s.config.ProductCache.Put(ctx, p)
	}
	return p, nil
}
