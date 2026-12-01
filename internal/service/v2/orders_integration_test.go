//go:build integration

package v2_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func requireInventory(t *testing.T, f *fixture, stock, reserved int) {
	t.Helper()
	p, err := f.repository.GetProduct(f.ctx, f.product.Product.ID)
	require.NoError(t, err)
	require.Equal(t, stock, p.StockQuantity)
	require.Equal(t, reserved, p.ReservedQuantity)
}

func TestV2PendingOrderLifecycle_Integration(t *testing.T) {
	for _, action := range []string{"cancel pending", "cancel paid", "expire", "deliver"} {
		t.Run(action, func(t *testing.T) {
			f := fresh(t)
			command := f.command(t, 1)
			_, err := f.s.CreateCartItem(f.ctx, f.buyer, f.product.Product.ID, 1)
			require.ErrorIs(t, err, svc.ErrCartItemExists)
			draft, err := f.s.GetCurrentCart(f.ctx, f.buyer)
			require.NoError(t, err)
			require.Len(t, draft.Items, 1)
			requireInventory(t, f, 10, 0)
			other := extraUser(t, f, m.RoleBuyer, "u2")
			foreign, err := f.s.CreateCurrentAddress(f.ctx, other, d.AddressCreate{City: "c2", Street: "s2", House: "2", ZipCode: "1"})
			require.NoError(t, err)
			bad := command
			bad.AddressID = foreign.ID
			_, err = f.s.CheckoutCart(f.ctx, f.buyer, bad)
			require.ErrorIs(t, err, svc.ErrForbidden)
			unchanged, err := f.s.GetCurrentCart(f.ctx, f.buyer)
			require.NoError(t, err)
			require.Equal(t, draft, unchanged)
			requireInventory(t, f, 10, 0)

			result, err := f.s.CheckoutCart(f.ctx, f.buyer, command)
			require.NoError(t, err)
			require.Len(t, result.Orders, 1)
			o := result.Orders[0]
			require.Equal(t, command.CartID, o.ID, "single-seller checkout keeps the cart ID")
			require.NotNil(t, o.Address)
			require.Equal(t, f.address.ID, o.Address.ID)
			require.Equal(t, value(f.product.Product.SellerID), o.SellerID)
			require.Len(t, o.Items, 1)
			require.Equal(t, f.product.Product.ID, o.Items[0].ProductID)
			require.True(t, f.product.Product.Price.Equal(o.Items[0].PriceAtPurchase))
			_, err = f.s.GetCurrentCart(f.ctx, f.buyer)
			require.ErrorIs(t, err, svc.ErrCartNotFound)
			requireInventory(t, f, 10, 1)

			status := m.OrderStatus(m.StatusCancelled)
			wantStock := 10
			switch action {
			case "cancel pending", "cancel paid":
				if action == "cancel paid" {
					require.NoError(t, f.s.ProcessMockBankCallback(f.ctx, token(o, o.TotalAmount)))
				}
				_, err = f.s.PatchOrderStatus(f.ctx, f.buyer, o.ID, m.StatusCancelled)
				require.NoError(t, err)
			case "expire":
				f.clock.Set(o.PaymentExpiresAt)
				require.NoError(t, f.s.ExpireOrders(f.ctx))
			case "deliver":
				addReview := func(who svc.Actor) (d.Review, error) {
					return f.s.CreateProductReview(f.ctx, who, f.product.Product.ID, d.ReviewCreate{Rating: 5})
				}
				_, err = addReview(f.buyer)
				require.ErrorIs(t, err, svc.ErrReviewPurchaseRequired)
				require.NoError(t, f.s.ProcessMockBankCallback(f.ctx, token(o, o.TotalAmount)))
				_, err = addReview(f.buyer)
				require.ErrorIs(t, err, svc.ErrReviewPurchaseRequired)
				_, err = f.s.PatchOrderStatus(f.ctx, f.seller, o.ID, m.StatusShipped)
				require.NoError(t, err)
				requireInventory(t, f, 9, 0)
				_, err = addReview(f.buyer)
				require.ErrorIs(t, err, svc.ErrReviewPurchaseRequired)
				_, err = f.s.PatchOrderStatus(f.ctx, f.seller, o.ID, m.StatusDelivered)
				require.NoError(t, err)
				_, err = f.s.PatchOrderStatus(f.ctx, f.buyer, o.ID, m.StatusCancelled)
				require.ErrorIs(t, err, svc.ErrInvalidTransition)
				status, wantStock = m.StatusDelivered, 9

				_, err = addReview(other)
				require.ErrorIs(t, err, svc.ErrReviewPurchaseRequired)
				review, err := addReview(f.buyer)
				require.NoError(t, err)
				t.Cleanup(func() {
					if err := f.s.DeleteReview(f.ctx, f.buyer, review.ID); err != nil {
						t.Errorf("review cleanup: %v", err)
					}
				})
				persisted, err := f.s.GetReview(f.ctx, f.buyer, review.ID)
				require.NoError(t, err)
				require.Equal(t, review, persisted)
				require.Equal(t, f.buyer.UserID, persisted.UserID)
				require.Equal(t, f.product.Product.ID, persisted.ProductID)
				require.Equal(t, int8(5), persisted.Rating)
				_, err = addReview(f.buyer)
				require.ErrorIs(t, err, svc.ErrReviewAlreadyExists)
			}
			persisted, err := f.s.GetOrder(f.ctx, f.buyer, o.ID)
			require.NoError(t, err)
			require.Equal(t, status, persisted.Status)
			requireInventory(t, f, wantStock, 0)
		})
	}
}

type checkoutProductBarrier struct {
	svc.Repository
	arrived chan<- struct{}
	release <-chan struct{}
}

func (r checkoutProductBarrier) LockProducts(ctx context.Context, ids []int64) ([]d.Product, error) {
	select {
	case r.arrived <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-r.release:
		return r.Repository.LockProducts(ctx, ids)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestV2ConcurrentCheckoutLastUnit_Integration(t *testing.T) {
	f := fresh(t)
	other := extraUser(t, f, m.RoleBuyer, "u2")
	otherAddress, err := f.s.CreateCurrentAddress(f.ctx, other, d.AddressCreate{City: "c2", Street: "s1", House: "1", ZipCode: "1"})
	require.NoError(t, err)
	_, err = f.s.PatchProduct(f.ctx, f.seller, f.product.Product.ID, d.ProductPrecondition{Tags: []string{f.product.ETag}}, d.ProductPatch{StockQuantity: field(1)})
	require.NoError(t, err)
	first := f.command(t, 1)
	_, err = f.s.CreateCartItem(f.ctx, other, f.product.Product.ID, 1)
	require.NoError(t, err)
	cart, err := f.s.GetCurrentCart(f.ctx, other)
	require.NoError(t, err)
	second := d.CheckoutCommand{CartID: cart.ID, AddressID: otherAddress.ID, Key: uuid.NewString()}
	requireInventory(t, f, 1, 0)

	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	defer cancel()
	arrived, release := make(chan struct{}, 2), make(chan struct{})
	s := f.service(checkoutProductBarrier{Repository: f.repository, arrived: arrived, release: release}, nil)
	type checkout struct {
		buyer svc.Actor
		cmd   d.CheckoutCommand
	}
	type outcome struct {
		checkout
		result d.CheckoutResult
		err    error
	}
	done := make(chan outcome, 2)
	for _, attempt := range []checkout{{f.buyer, first}, {other, second}} {
		go func() {
			result, err := s.CheckoutCart(ctx, attempt.buyer, attempt.cmd)
			done <- outcome{attempt, result, err}
		}()
	}
	// Force both transactions to reach the inventory lock before either
	// reads availability. Merely starting goroutines does not prove overlap.
	for range 2 {
		select {
		case <-arrived:
		case <-ctx.Done():
			<-done
			<-done
			t.Fatal("both checkouts did not reach inventory lock")
		}
	}
	close(release)
	outcomes := []outcome{<-done, <-done}
	var successful, rejected int
	for _, o := range outcomes {
		switch {
		case o.err == nil:
			successful++
			require.Len(t, o.result.Orders, 1)
			require.Equal(t, o.buyer.UserID, o.result.Orders[0].BuyerID)
		case errors.Is(o.err, svc.ErrInsufficientStock):
			rejected++
			require.Empty(t, o.result)
			draft, err := f.s.GetCurrentCart(f.ctx, o.buyer)
			require.NoError(t, err)
			require.Equal(t, o.cmd.CartID, draft.ID)
			require.Len(t, draft.Items, 1)
		default:
			t.Fatalf("checkout for user %d: %v", o.buyer.UserID, o.err)
		}
	}
	require.Equal(t, 1, successful)
	require.Equal(t, 1, rejected)
	requireInventory(t, f, 1, 1)
}

func TestV2PaymentCallbackPersistsOnlyAcceptedResult_Integration(t *testing.T) {
	for _, tc := range []struct {
		name      string
		amountOff decimal.Decimal
		declined  bool
		expired   bool
		wantErr   error
	}{
		{name: "accepted with idempotent retry"},
		{name: "wrong amount", amountOff: decimal.RequireFromString("0.01"), wantErr: svc.ErrPaymentAmountMismatch},
		{name: "bank declined", declined: true, wantErr: svc.ErrPaymentDeclined},
		{name: "late callback", expired: true, wantErr: svc.ErrPaymentExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fresh(t)
			response, err := f.s.CheckoutCart(f.ctx, f.buyer, f.command(t, 1))
			require.NoError(t, err)
			require.Len(t, response.Orders, 1)
			o := response.Orders[0]
			if tc.expired {
				f.clock.Set(o.PaymentExpiresAt)
			}
			raw, err := json.Marshal(map[string]any{
				"order_id": o.ID, "amount": o.TotalAmount.Add(tc.amountOff).StringFixed(2), "success": !tc.declined,
			})
			require.NoError(t, err)
			callback := base64.URLEncoding.EncodeToString(raw)
			require.ErrorIs(t, f.s.ProcessMockBankCallback(f.ctx, callback), tc.wantErr)
			status := m.OrderStatus(m.StatusPending)
			if tc.wantErr == nil {
				status = m.StatusPaid
				require.NoError(t, f.s.ProcessMockBankCallback(f.ctx, callback))
			}
			order, err := f.s.GetOrder(f.ctx, f.buyer, o.ID)
			require.NoError(t, err)
			require.Equal(t, status, order.Status)
			requireInventory(t, f, 10, 1)
		})
	}
}
