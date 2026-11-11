package repository

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type v2ReceiptPayload struct {
	CartID    int64 `json:"cart_id"`
	AddressID int64 `json:"address_id"`
}
type v2ReceiptRow struct {
	BuyerID         int64
	Key             string
	Payload, Result []byte
	CompletedAt     time.Time
}

func v2ReceiptKey(key string) (string, error) {
	id, err := uuid.Parse(key)
	if err != nil {
		return "", fmt.Errorf("receipt key: %w", err)
	}
	return id.String(), nil
}
func (r *V2Repository) TryCheckoutGuard(ctx context.Context, buyerID int64, key string) (bool, error) {
	if err := v2RequireTx(ctx); err != nil {
		return false, err
	}
	key, err := v2ReceiptKey(key)
	if err != nil {
		return false, err
	}
	digest := sha256.Sum256([]byte(fmt.Sprintf("v2:checkout:%d:%s", buyerID, key)))
	lockID := int64(binary.BigEndian.Uint64(digest[:8]))
	return v2One(ctx, r, sq.StatementBuilder.PlaceholderFormat(sq.Dollar).Select().Column(sq.Expr("pg_try_advisory_xact_lock(?)", lockID)), func(row pgx.Row) (bool, error) { var locked bool; err := row.Scan(&locked); return locked, err })
}
func (r *V2Repository) GetReceipt(ctx context.Context, buyerID int64, key string) (d.Receipt, error) {
	key, err := v2ReceiptKey(key)
	if err != nil {
		return d.Receipt{}, err
	}
	row, err := v2One(ctx, r, v2Select("buyer_id", "idempotency_key", "payload", "result", "completed_at").From("checkout_receipts").Where(sq.Eq{"buyer_id": buyerID, "idempotency_key": key}), func(row pgx.Row) (v2ReceiptRow, error) {
		var v v2ReceiptRow
		err := row.Scan(&v.BuyerID, &v.Key, &v.Payload, &v.Result, &v.CompletedAt)
		return v, err
	})
	if err != nil {
		return d.Receipt{}, err
	}
	var payload v2ReceiptPayload
	var result d.CheckoutResult
	if err = json.Unmarshal(row.Payload, &payload); err != nil {
		return d.Receipt{}, fmt.Errorf("decode receipt payload: %w", err)
	}
	if err = json.Unmarshal(row.Result, &result); err != nil {
		return d.Receipt{}, fmt.Errorf("decode receipt result: %w", err)
	}
	return d.Receipt{BuyerID: row.BuyerID, Key: row.Key, CartID: payload.CartID, AddressID: payload.AddressID, CompletedAt: row.CompletedAt, Result: result}, nil
}
func (r *V2Repository) InsertReceipt(ctx context.Context, v d.Receipt) error {
	if err := v2RequireTx(ctx); err != nil {
		return err
	}
	key, err := v2ReceiptKey(v.Key)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(v2ReceiptPayload{CartID: v.CartID, AddressID: v.AddressID})
	if err != nil {
		return fmt.Errorf("encode receipt payload: %w", err)
	}
	result, err := json.Marshal(v.Result)
	if err != nil {
		return fmt.Errorf("encode receipt result: %w", err)
	}
	// The caller owns the key guard; only a receipt whose lifetime has ended may be replaced.
	q := v2Delete("checkout_receipts").Where(sq.Eq{"buyer_id": v.BuyerID, "idempotency_key": key}).Where(sq.LtOrEq{"expires_at": v.CompletedAt.UTC()})
	sql, args, err := q.ToSql()
	if err != nil {
		return v2Error(err)
	}
	if _, err = getConn(ctx, r.pool).Exec(ctx, sql, args...); err != nil {
		return v2Error(err)
	}
	completed := v.CompletedAt.UTC().Truncate(time.Microsecond)
	return r.exec(ctx, v2Insert("checkout_receipts").Columns("buyer_id", "idempotency_key", "payload", "result", "completed_at", "expires_at").Values(v.BuyerID, key, payload, result, completed, completed.Add(24*time.Hour)))
}
