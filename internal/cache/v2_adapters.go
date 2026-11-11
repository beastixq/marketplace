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
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type V2TokenBlocklist struct {
	client  redis.UniversalClient
	timeout time.Duration
}

func NewV2TokenBlocklist(client redis.UniversalClient, timeout time.Duration) *V2TokenBlocklist {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &V2TokenBlocklist{client: client, timeout: timeout}
}
func (b *V2TokenBlocklist) Add(ctx context.Context, jti string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	if err := b.client.Set(ctx, "v2:revoked:"+jti, "1", ttl).Err(); err != nil {
		return fmt.Errorf("store revoked token: %w", err)
	}
	return nil
}
func (b *V2TokenBlocklist) Contains(ctx context.Context, jti string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()
	n, err := b.client.Exists(ctx, "v2:revoked:"+jti).Result()
	if err != nil {
		return false, fmt.Errorf("read revoked token: %w", err)
	}
	return n > 0, nil
}

var _ s.Revocations = (*V2TokenBlocklist)(nil)

type V2ReceiptCache struct {
	client  redis.UniversalClient
	timeout time.Duration
}

func NewV2ReceiptCache(client redis.UniversalClient, timeout time.Duration) *V2ReceiptCache {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &V2ReceiptCache{client: client, timeout: timeout}
}
func receiptCacheKey(buyerID int64, key string) (string, error) {
	id, err := uuid.Parse(key)
	if err != nil {
		return "", fmt.Errorf("receipt cache key: %w", err)
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", buyerID, id.String())))
	return fmt.Sprintf("v2:checkout:%x", digest), nil
}
func (c *V2ReceiptCache) Get(ctx context.Context, buyerID int64, key string) (d.Receipt, error) {
	cacheKey, err := receiptCacheKey(buyerID, key)
	if err != nil {
		return d.Receipt{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	data, err := c.client.Get(ctx, cacheKey).Bytes()
	if errors.Is(err, redis.Nil) {
		return d.Receipt{}, s.ErrNotFound
	}
	if err != nil {
		return d.Receipt{}, fmt.Errorf("read receipt cache: %w", err)
	}
	var receipt d.Receipt
	if err = json.Unmarshal(data, &receipt); err != nil {
		return d.Receipt{}, fmt.Errorf("decode receipt cache: %w", err)
	}
	if !time.Now().Before(receipt.CompletedAt.Add(24 * time.Hour)) {
		return d.Receipt{}, s.ErrNotFound
	}
	return receipt, nil
}
func (c *V2ReceiptCache) Put(ctx context.Context, receipt d.Receipt, ttl time.Duration) error {
	cacheKey, err := receiptCacheKey(receipt.BuyerID, receipt.Key)
	if err != nil {
		return err
	}
	remaining := time.Until(receipt.CompletedAt.Add(24 * time.Hour))
	if ttl > remaining {
		ttl = remaining
	}
	if ttl <= 0 {
		return nil
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		return fmt.Errorf("encode receipt cache: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	if err = c.client.Set(ctx, cacheKey, data, ttl).Err(); err != nil {
		return fmt.Errorf("store receipt cache: %w", err)
	}
	return nil
}
