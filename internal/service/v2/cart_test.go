package v2_test

import (
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestGetCurrentCart(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	for _, tc := range []struct {
		name      string
		who       svc.Actor
		items     []d.CartItem
		total     int64
		readErr   error
		wantError error
	}{
		{"populated draft", buyer, []d.CartItem{{ProductID: 2, Quantity: 2, LineAmount: decimal.NewFromInt(6)}}, 6, nil, nil},
		{"empty draft", buyer, []d.CartItem{}, 0, nil, nil},
		{"no draft", buyer, nil, 0, svc.ErrNotFound, svc.ErrCartNotFound},
		{"lookup failure", buyer, nil, 0, errPersistence, errPersistence},
		{"wrong role", actor(2, m.RoleSeller), nil, 0, nil, svc.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			var want d.Cart
			if tc.who == buyer {
				if tc.readErr == nil {
					want = d.Cart{ID: 3, BuyerID: buyer.UserID, Items: tc.items, TotalAmount: decimal.NewFromInt(tc.total)}
				}
				r.EXPECT().GetCart(ctx, buyer.UserID, false).Return(want, tc.readErr)
			}
			got, err := s.GetCurrentCart(ctx, tc.who)
			require.ErrorIs(t, err, tc.wantError)
			require.Equal(t, want, got)
		})
	}
}

func TestWriteCartItem(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	const productID int64 = 2
	price := decimal.RequireFromString("3.25")
	p := d.Product{Product: m.Product{ID: productID, SellerID: 3, Name: "p1", Price: price, StockQuantity: 5, ReservedQuantity: 2}}
	const q = 3
	for _, tc := range []struct {
		name       string
		create     bool
		existing   int64
		cartErr    error
		productErr error
		missing    bool
		quantity   int
		saveErr    error
		wantErr    error
	}{
		{name: "create first item", create: true, quantity: q},
		{name: "create different item", create: true, existing: 3, quantity: q},
		{name: "create duplicate", create: true, existing: productID, quantity: q, wantErr: svc.ErrCartItemExists},
		{name: "cannot create draft", create: true, cartErr: errPersistence, quantity: q, wantErr: errPersistence},
		{name: "create product missing", create: true, missing: true, quantity: q, wantErr: svc.ErrValidation},
		{name: "create product lookup failed", create: true, productErr: errPersistence, quantity: q, wantErr: errPersistence},
		{name: "create insufficient available stock", create: true, quantity: q + 1, wantErr: svc.ErrInsufficientStock},
		{name: "cart insert failed", create: true, quantity: q, saveErr: errPersistence, wantErr: errPersistence},
		{name: "update quantity", existing: productID, quantity: q},
		{name: "update item missing", quantity: q, wantErr: svc.ErrNotFound},
		{name: "update draft missing", cartErr: svc.ErrNotFound, quantity: q, wantErr: svc.ErrNotFound},
		{name: "update draft lookup failed", cartErr: errPersistence, quantity: q, wantErr: errPersistence},
		{name: "update product missing", existing: productID, missing: true, quantity: q, wantErr: svc.ErrNotFound},
		{name: "update product lookup failed", existing: productID, productErr: errPersistence, quantity: q, wantErr: errPersistence},
		{name: "update insufficient available stock", existing: productID, quantity: q + 1, wantErr: svc.ErrInsufficientStock},
		{name: "conditional update misses", existing: productID, quantity: q, saveErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "cart update failed", existing: productID, quantity: q, saveErr: errPersistence, wantErr: errPersistence},
		{name: "zero quantity rejected", existing: productID, quantity: 0, wantErr: svc.ErrValidation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			cart := d.Cart{ID: 4, BuyerID: buyer.UserID}
			if tc.existing != 0 {
				cart.Items = []d.CartItem{{ProductID: tc.existing}}
			}
			if tc.quantity > 0 {
				tx := expectTx(r, ctx)
				if tc.create {
					r.EXPECT().EnsureCart(tx, buyer.UserID).Return(cart, tc.cartErr)
				} else {
					r.EXPECT().GetCart(tx, buyer.UserID, true).Return(cart, tc.cartErr)
				}
				if tc.cartErr == nil && tc.create != (tc.existing == productID) {
					products := []d.Product{p}
					if tc.missing {
						products = nil
					}
					r.EXPECT().LockProducts(tx, []int64{productID}).Return(products, tc.productErr)
					if !tc.missing && tc.productErr == nil && tc.quantity <= q {
						r.EXPECT().SetCartItem(tx, cart.ID, productID, tc.quantity, tc.create).Return(tc.saveErr)
					}
				}
			}
			method := s.PatchCartItem
			if tc.create {
				method = s.CreateCartItem
			}
			got, err := method(ctx, buyer, productID, tc.quantity)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, d.CartItem{ProductID: p.ID, SellerID: p.SellerID, Name: p.Name, Quantity: q, UnitPrice: price, LineAmount: decimal.RequireFromString("9.75")}, got)
			} else {
				require.Empty(t, got)
			}
		})
	}
	t.Run("seller forbidden", func(t *testing.T) {
		s, _ := useCase(t)
		_, err := s.CreateCartItem(t.Context(), actor(1, m.RoleSeller), productID, q)
		require.ErrorIs(t, err, svc.ErrForbidden)
	})
}

func TestDeleteCartItem(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	const productID int64 = 2
	cart := d.Cart{ID: 4, BuyerID: buyer.UserID}
	for _, tc := range []struct {
		name     string
		lockErr  error
		writeErr error
		wantErr  error
	}{
		{"success", nil, nil, nil},
		{"foreign or missing item", nil, svc.ErrNotFound, svc.ErrNotFound},
		{"delete failed", nil, errPersistence, errPersistence},
		{"draft lock failed", errPersistence, nil, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, r := useCase(t)
			ctx := t.Context()
			tx := expectTx(r, ctx)
			r.EXPECT().GetCart(tx, buyer.UserID, true).Return(cart, tc.lockErr)
			if tc.lockErr == nil {
				r.EXPECT().DeleteCartItem(tx, cart.ID, productID).Return(tc.writeErr)
			}
			require.ErrorIs(t, s.DeleteCartItem(ctx, buyer, productID), tc.wantErr)
		})
	}
}

func TestCheckoutCartRejectsInvalidState(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	cart := d.Cart{ID: 3, Items: []d.CartItem{{ProductID: 2, Quantity: 2}}}
	cmd := d.CheckoutCommand{CartID: cart.ID, AddressID: 4, Key: "5ed608c8-1c3e-4541-907a-b70e6914f183"}
	addr := d.Address{ID: 4, UserID: buyer.UserID, City: "c1", Street: "s1", House: "1", ZipCode: "1"}
	for _, tc := range []struct {
		name       string
		cart       d.Cart
		cartErr    error
		address    d.Address
		addressErr error
		products   []d.Product
		lockErr    error
		err        error
	}{
		{name: "no cart", cartErr: svc.ErrNotFound, err: svc.ErrCartNotFound},
		{name: "cart read failure", cartErr: errPersistence, err: errPersistence},
		{name: "stale cart ID", cart: d.Cart{ID: 5}, err: svc.ErrNotFound},
		{name: "empty cart", cart: d.Cart{ID: cart.ID}, err: svc.ErrCartEmpty},
		{name: "address missing", cart: cart, addressErr: svc.ErrNotFound, err: svc.ErrNotFound},
		{name: "foreign address", cart: cart, address: d.Address{ID: addr.ID, UserID: 2}, err: svc.ErrForbidden},
		{name: "products missing", cart: cart, address: addr, err: svc.ErrNotFound},
		{name: "product lock failure", cart: cart, address: addr, lockErr: errPersistence, err: errPersistence},
		{name: "reserved stock does not count as available", cart: cart, address: addr, products: []d.Product{{Product: m.Product{ID: 2, StockQuantity: 2, ReservedQuantity: 1}}}, err: svc.ErrInsufficientStock},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			tx := expectTx(r, ctx)
			r.EXPECT().TryCheckoutGuard(tx, buyer.UserID, cmd.Key).Return(true, nil)
			r.EXPECT().GetReceipt(tx, buyer.UserID, cmd.Key).Return(d.Receipt{}, svc.ErrNotFound)
			r.EXPECT().GetCart(tx, buyer.UserID, true).Return(tc.cart, tc.cartErr)
			if tc.cartErr == nil && tc.cart.ID == cmd.CartID && len(tc.cart.Items) > 0 {
				r.EXPECT().GetAddress(tx, cmd.AddressID).Return(tc.address, tc.addressErr)
				if tc.addressErr == nil && tc.address.UserID == buyer.UserID {
					r.EXPECT().LockProducts(tx, []int64{2}).Return(tc.products, tc.lockErr)
				}
			}
			got, err := s.CheckoutCart(ctx, buyer, cmd)
			require.ErrorIs(t, err, tc.err)
			require.Empty(t, got)
		})
	}
}
