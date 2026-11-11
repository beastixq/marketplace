package cache

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/redis/go-redis/v9"
)

const v2ProductTTL = 5 * time.Minute

type V2ProductCache struct {
	client    redis.UniversalClient
	namespace string
	timeout   time.Duration
}

// NewV2ProductCache isolates databases sharing Redis by hashing their identity
// (normally the database DSN); the identity itself never appears in a key.
func NewV2ProductCache(client redis.UniversalClient, databaseIdentity string, timeout time.Duration) *V2ProductCache {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	digest := sha256.Sum256([]byte(databaseIdentity))
	return &V2ProductCache{client: client, namespace: fmt.Sprintf("v2:products:%x:", digest), timeout: timeout}
}

func (c *V2ProductCache) key(id, revision int64) string {
	return fmt.Sprintf("%s%d:%d", c.namespace, id, revision)
}

func (c *V2ProductCache) Get(ctx context.Context, id, revision int64) (d.Product, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	data, err := c.client.Get(ctx, c.key(id, revision)).Bytes()
	if errors.Is(err, redis.Nil) {
		return d.Product{}, s.ErrNotFound
	}
	if err != nil {
		return d.Product{}, fmt.Errorf("read v2 product cache: %w", err)
	}
	var p d.Product
	if err = json.Unmarshal(data, &p); err != nil {
		return d.Product{}, fmt.Errorf("decode v2 product cache: %w", err)
	}
	if p.ID != id || p.Revision != revision || p.DeletedAt != nil {
		return d.Product{}, s.ErrNotFound
	}
	return p, nil
}

func (c *V2ProductCache) Put(ctx context.Context, p d.Product) error {
	if p.ID <= 0 || p.Revision <= 0 || p.DeletedAt != nil {
		return s.ErrValidation
	}
	data, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode v2 product cache: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err = c.client.Set(ctx, c.key(p.ID, p.Revision), data, v2ProductTTL).Err(); err != nil {
		return fmt.Errorf("store v2 product cache: %w", err)
	}
	return nil
}

var _ s.ProductCache = (*V2ProductCache)(nil)
