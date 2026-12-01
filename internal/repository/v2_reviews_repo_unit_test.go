package repository

import (
	"context"
	"errors"
	"testing"
)

func TestV2Repository_HasDeliveredPurchase(t *testing.T) {
	ctx := context.Background()
	db := v2ReadMock(t)
	failure := errors.New("database purchase lookup failed")
	db.ExpectQuery("SELECT .* FROM orders").WithArgs(v2ReadAnyArgs(3)...).WillReturnError(failure)

	got, err := NewV2Repository(db, 0).HasDeliveredPurchase(ctx, 1, 2)

	if got || !errors.Is(err, failure) {
		t.Fatalf("purchase lookup = %v, %v; want false and %v", got, err, failure)
	}
}
