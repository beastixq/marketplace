package v2

import (
	"context"
	"errors"
	"fmt"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/beastixq/marketplace/internal/port"
	legacy "github.com/beastixq/marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"sort"
	"time"
)

func (s *Service) GetCurrentCart(ctx context.Context, a Actor) (d.Cart, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.Cart{}, e
	}
	c, e := s.repo.GetCart(ctx, a.UserID, false)
	return c, cartError(e)
}
func (s *Service) CreateCartItem(ctx context.Context, a Actor, productID int64, quantity int) (d.CartItem, error) {
	return s.mutateCartItem(ctx, a, productID, quantity, true)
}
func (s *Service) PatchCartItem(ctx context.Context, a Actor, productID int64, quantity int) (d.CartItem, error) {
	return s.mutateCartItem(ctx, a, productID, quantity, false)
}
func (s *Service) mutateCartItem(ctx context.Context, a Actor, id int64, q int, create bool) (out d.CartItem, err error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return out, e
	}
	if id <= 0 || q < 1 || q > 2147483647 {
		return out, ErrValidation
	}
	err = s.repo.WithinTx(ctx, func(ctx context.Context) error {
		var c d.Cart
		var e error
		if create {
			c, e = s.repo.EnsureCart(ctx, a.UserID)
		} else {
			c, e = s.repo.GetCart(ctx, a.UserID, true)
		}
		if e != nil {
			return e
		}
		found := false
		for _, i := range c.Items {
			if i.ProductID == id {
				found = true
			}
		}
		if create && found {
			return ErrCartItemExists
		}
		if !create && !found {
			return ErrNotFound
		}
		products, e := s.repo.LockProducts(ctx, []int64{id})
		if e != nil {
			if create && errors.Is(e, ErrNotFound) {
				return ErrValidation
			}
			return e
		}
		if len(products) != 1 || products[0].DeletedAt != nil {
			if create {
				return ErrValidation
			}
			return ErrNotFound
		}
		p := products[0]
		if p.AvailableQuantity() < q {
			return ErrInsufficientStock
		}
		if e = s.repo.SetCartItem(ctx, c.ID, id, q, create); e != nil {
			return e
		}
		out = d.CartItem{ProductID: id, SellerID: p.SellerID, Name: p.Name, Quantity: q, UnitPrice: p.Price, LineAmount: p.Price.Mul(decimal.NewFromInt(int64(q)))}
		return nil
	})
	return
}
func (s *Service) DeleteCartItem(ctx context.Context, a Actor, id int64) error {
	if e := require(a, m.RoleBuyer); e != nil {
		return e
	}
	return s.repo.WithinTx(ctx, func(ctx context.Context) error {
		c, e := s.repo.GetCart(ctx, a.UserID, true)
		if e != nil {
			return e
		}
		return s.repo.DeleteCartItem(ctx, c.ID, id)
	})
}
func (s *Service) CheckoutCart(ctx context.Context, a Actor, c d.CheckoutCommand) (out d.CheckoutResult, err error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return out, e
	}
	if c.CartID <= 0 || c.AddressID <= 0 {
		return out, ErrValidation
	}
	key, e := uuid.Parse(c.Key)
	if e != nil {
		return out, ErrValidation
	}
	c.Key = key.String()
	var completed *d.Receipt
	if s.config.ReceiptCache != nil {
		cached, cacheErr := s.config.ReceiptCache.Get(ctx, a.UserID, c.Key)
		if cacheErr == nil && s.config.Clock.Now().Before(cached.CompletedAt.Add(24*time.Hour)) {
			if cached.CartID != c.CartID || cached.AddressID != c.AddressID {
				return out, ErrKeyMismatch
			}
			out = cached.Result
			out.Replayed = true
			return out, nil
		}
	}
	err = s.repo.WithinTx(ctx, func(ctx context.Context) error {
		locked, e := s.repo.TryCheckoutGuard(ctx, a.UserID, c.Key)
		if e != nil {
			return e
		}
		if !locked {
			return ErrCheckoutInProgress
		}
		now := s.config.Clock.Now()
		receipt, e := s.repo.GetReceipt(ctx, a.UserID, c.Key)
		if e == nil && now.Before(receipt.CompletedAt.Add(24*time.Hour)) {
			if receipt.CartID != c.CartID || receipt.AddressID != c.AddressID {
				return ErrKeyMismatch
			}
			out = receipt.Result
			completed = &receipt
			out.Replayed = true
			return nil
		}
		if e != nil && !errors.Is(e, ErrNotFound) {
			return e
		}
		cart, e := s.repo.GetCart(ctx, a.UserID, true)
		if e != nil {
			return cartError(e)
		}
		if cart.ID != c.CartID {
			return ErrNotFound
		}
		if len(cart.Items) == 0 {
			return ErrCartEmpty
		}
		address, e := s.repo.GetAddress(ctx, c.AddressID)
		if e != nil {
			return e
		}
		if address.UserID != a.UserID {
			return ErrForbidden
		}
		if !validAddress(d.AddressCreate{City: address.City, Street: address.Street, House: address.House, ZipCode: address.ZipCode}) {
			return ErrValidation
		}
		ids := make([]int64, 0, len(cart.Items))
		for _, item := range cart.Items {
			ids = append(ids, item.ProductID)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		products, e := s.repo.LockProducts(ctx, ids)
		if e != nil {
			return e
		}
		byID := map[int64]d.Product{}
		for _, p := range products {
			byID[p.ID] = p
		}
		groups := map[int64][]d.OrderItem{}
		for _, i := range cart.Items {
			p, ok := byID[i.ProductID]
			if !ok || p.DeletedAt != nil {
				return ErrNotFound
			}
			if i.Quantity < 1 || p.AvailableQuantity() < i.Quantity {
				return ErrInsufficientStock
			}
			groups[p.SellerID] = append(groups[p.SellerID], d.OrderItem{ProductID: p.ID, Name: p.Name, Quantity: i.Quantity, PriceAtPurchase: p.Price, LineAmount: p.Price.Mul(decimal.NewFromInt(int64(i.Quantity)))})
		}
		sellerIDs := []int64{}
		for id := range groups {
			sellerIDs = append(sellerIDs, id)
		}
		sort.Slice(sellerIDs, func(i, j int) bool { return sellerIDs[i] < sellerIDs[j] })
		now = s.config.Clock.Now()
		orders := []d.Order{}
		snapshot := d.AddressSnapshot{ID: address.ID, City: address.City, Street: address.Street, House: address.House, ZipCode: address.ZipCode, IsDefault: address.IsDefault}
		for _, sellerID := range sellerIDs {
			items := groups[sellerID]
			total := decimal.Zero
			for _, i := range items {
				total = total.Add(i.LineAmount)
			}
			orders = append(orders, d.Order{BuyerID: a.UserID, SellerID: ptr(sellerID), Address: ptr(snapshot), Status: m.StatusPending, Items: items, TotalAmount: total, CreatedAt: now, CheckedOutAt: ptr(now), PaymentExpiresAt: now.Add(s.config.PaymentTTL), PaymentPolicy: d.PolicyV2})
		}
		out.Orders, e = s.repo.CompleteCheckout(ctx, cart, orders)
		if e != nil {
			return e
		}
		receipt = d.Receipt{BuyerID: a.UserID, Key: c.Key, CartID: c.CartID, AddressID: c.AddressID, CompletedAt: s.config.Clock.Now(), Result: out}
		if e = s.repo.InsertReceipt(ctx, receipt); e != nil {
			return e
		}
		completed = &receipt
		return nil
	})
	if err != nil {
		return d.CheckoutResult{}, err
	}
	if completed != nil && s.config.ReceiptCache != nil {
		remaining := completed.CompletedAt.Add(24 * time.Hour).Sub(s.config.Clock.Now())
		if remaining > 0 {
			_ = s.config.ReceiptCache.Put(ctx, *completed, remaining)
		}
	}
	return out, nil
}
func (s *Service) ListOrders(ctx context.Context, a Actor, f d.OrderFilter) (d.List[d.Order], error) {
	if e := require(a, m.RoleBuyer, m.RoleSeller, m.RoleAdmin); e != nil {
		return d.List[d.Order]{}, e
	}
	f.Page = page(f.Page)
	if !pageValid(f.Page) {
		return d.List[d.Order]{}, ErrValidation
	}
	f.BuyerID = nil
	f.SellerID = nil
	if a.Role == m.RoleBuyer {
		f.BuyerID = ptr(a.UserID)
	}
	if a.Role == m.RoleSeller {
		seller, e := s.repo.FindSellerByUser(ctx, a.UserID)
		if e != nil {
			return d.List[d.Order]{}, e
		}
		f.SellerID = ptr(seller.ID)
	}
	out, e := s.repo.ListOrders(ctx, f)
	if e != nil {
		return out, e
	}
	for i := range out.Items {
		out.Items[i], e = s.orderAddress(ctx, out.Items[i])
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
func (s *Service) orderAccess(ctx context.Context, a Actor, o d.Order) error {
	if e := require(a, m.RoleBuyer, m.RoleSeller, m.RoleAdmin); e != nil {
		return e
	}
	if a.IsAdmin() {
		return nil
	}
	if a.Role == m.RoleBuyer {
		if o.BuyerID != a.UserID {
			return ErrForbidden
		}
		return nil
	}
	seller, e := s.repo.FindSellerByUser(ctx, a.UserID)
	if e != nil {
		return e
	}
	if o.SellerID == nil || *o.SellerID != seller.ID {
		return ErrForbidden
	}
	return nil
}
func (s *Service) GetOrder(ctx context.Context, a Actor, id int64) (d.Order, error) {
	if e := require(a, m.RoleBuyer, m.RoleSeller, m.RoleAdmin); e != nil {
		return d.Order{}, e
	}
	o, e := s.repo.GetOrder(ctx, id, false)
	if e != nil {
		return o, e
	}
	if o.Status == m.StatusDraft {
		return d.Order{}, ErrNotFound
	}
	if e = s.orderAccess(ctx, a, o); e != nil {
		return d.Order{}, e
	}
	return s.orderAddress(ctx, o)
}
func inventoryFor(o d.Order, to m.OrderStatus) []d.InventoryDelta {
	out := []d.InventoryDelta{}
	for _, i := range o.Items {
		delta := d.InventoryDelta{ProductID: i.ProductID}
		if to == m.StatusShipped {
			delta.Stock = -i.Quantity
			delta.Reserved = -i.Quantity
		}
		if to == m.StatusCancelled {
			delta.Reserved = -i.Quantity
		}
		if delta.Stock != 0 || delta.Reserved != 0 {
			out = append(out, delta)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProductID < out[j].ProductID })
	return out
}
func (s *Service) PatchOrderStatus(ctx context.Context, a Actor, id int64, to m.OrderStatus) (out d.Order, err error) {
	if e := require(a, m.RoleBuyer, m.RoleSeller, m.RoleAdmin); e != nil {
		return out, e
	}
	err = s.repo.WithinTx(ctx, func(ctx context.Context) error {
		o, e := s.repo.GetOrder(ctx, id, true)
		if e != nil {
			return e
		}
		if o.Status == m.StatusDraft {
			return ErrNotFound
		}
		if e = s.orderAccess(ctx, a, o); e != nil {
			return e
		}
		switch to {
		case m.StatusCancelled:
			if a.Role == m.RoleSeller {
				return ErrForbidden
			}
			if o.Status != m.StatusPending && o.Status != m.StatusPaid {
				return ErrInvalidTransition
			}
		case m.StatusShipped:
			if a.Role == m.RoleBuyer {
				return ErrForbidden
			}
			if o.Status != m.StatusPaid {
				return ErrInvalidTransition
			}
		case m.StatusDelivered:
			if a.Role == m.RoleBuyer {
				return ErrForbidden
			}
			if o.Status != m.StatusShipped {
				return ErrInvalidTransition
			}
		default:
			return ErrValidation
		}
		out, e = s.repo.TransitionOrder(ctx, o, to, inventoryFor(o, to))
		if e != nil {
			return e
		}
		out, e = s.orderAddress(ctx, out)
		return e
	})
	return
}
func (s *Service) GetOrderPaymentLink(ctx context.Context, a Actor, id int64) (d.PaymentLink, error) {
	if e := require(a, m.RoleBuyer); e != nil {
		return d.PaymentLink{}, e
	}
	o, e := s.GetOrder(ctx, a, id)
	if e != nil {
		return d.PaymentLink{}, e
	}
	if o.Status != m.StatusPending {
		return d.PaymentLink{}, ErrInvalidTransition
	}
	if !s.config.Clock.Now().Before(o.PaymentExpiresAt) {
		return d.PaymentLink{}, ErrPaymentExpired
	}
	url, e := s.gateway.GetPaymentURL(ctx, port.PaymentPayload{OrderID: o.ID, Amount: o.TotalAmount})
	return d.PaymentLink{OrderID: id, PaymentURL: url, ExpiresAt: o.PaymentExpiresAt}, e
}
func (s *Service) ProcessMockBankCallback(ctx context.Context, token string) error {
	r, e := s.gateway.ProcessPayment(ctx, token)
	if e != nil {
		return fmt.Errorf("decode payment token: %w", ErrBadRequest)
	}
	if r.OrderID <= 0 {
		return ErrBadRequest
	}
	o, e := s.repo.GetOrder(ctx, r.OrderID, false)
	if e != nil {
		return e
	}
	if o.PaymentPolicy != d.PolicyV2 && s.config.LegacyPayments != nil {
		return modernPaymentError(s.config.LegacyPayments.ProcessOrderPayment(ctx, token))
	}
	return s.processPaymentResult(ctx, r)
}
func (s *Service) processPaymentResult(ctx context.Context, r port.PaymentResult) error {
	return s.repo.WithinTx(ctx, func(ctx context.Context) error {
		o, e := s.repo.GetOrder(ctx, r.OrderID, true)
		if e != nil {
			return e
		}
		if o.Status == m.StatusPaid || o.Status == m.StatusCancelled {
			return nil
		}
		if o.Status != m.StatusPending {
			return ErrInvalidTransition
		}
		if !s.config.Clock.Now().Before(o.PaymentExpiresAt) {
			return ErrPaymentExpired
		}
		if !r.Success {
			return ErrPaymentDeclined
		}
		if !r.Amount.Equal(o.TotalAmount) {
			return ErrPaymentAmountMismatch
		}
		_, e = s.repo.TransitionOrder(ctx, o, m.StatusPaid, nil)
		return e
	})
}

// PaymentDispatcher routes callbacks by persisted order policy, independent of URL.
// Legacy callbacks retain their implementation for legacy-origin orders.
type LegacyPayments interface {
	ProcessOrderPayment(context.Context, string) error
}
type PaymentDispatcher struct {
	Modern *Service
	Legacy LegacyPayments
}

func (p PaymentDispatcher) ProcessOrderPayment(ctx context.Context, token string) error {
	r, e := p.Modern.gateway.ProcessPayment(ctx, token)
	if e != nil {
		return e
	}
	o, e := p.Modern.repo.GetOrder(ctx, r.OrderID, false)
	if e != nil {
		return legacyPaymentError(e)
	}
	if o.PaymentPolicy == d.PolicyV2 {
		return legacyPaymentError(p.Modern.processPaymentResult(ctx, r))
	}
	return p.Legacy.ProcessOrderPayment(ctx, token)
}

// ExpireOrders uses each persisted order deadline, never draft creation time for v2.
func (s *Service) ExpireOrders(ctx context.Context) error {
	ids, e := s.repo.ListExpiredOrders(ctx, s.config.Clock.Now())
	if e != nil {
		return e
	}
	var failures []error
	for _, id := range ids {
		if e = ctx.Err(); e != nil {
			return e
		}
		e = s.repo.WithinTx(ctx, func(ctx context.Context) error {
			o, e := s.repo.GetOrder(ctx, id, true)
			if e != nil {
				return e
			}
			if o.PaymentPolicy != d.PolicyV2 || o.Status != m.StatusPending || s.config.Clock.Now().Before(o.PaymentExpiresAt) {
				return nil
			}
			_, e = s.repo.TransitionOrder(ctx, o, m.StatusCancelled, inventoryFor(o, m.StatusCancelled))
			return e
		})
		if e != nil {
			failures = append(failures, fmt.Errorf("expire order %d: %w", id, e))
		}
	}
	return errors.Join(failures...)
}

// ExpirationDispatcher keeps the legacy worker schedule while each order policy
// uses its own expiration source. Legacy queries must select legacy orders only.
type LegacyExpiration interface {
	ExpireOrders(context.Context, time.Time) error
}
type ExpirationDispatcher struct {
	Modern *Service
	Legacy LegacyExpiration
}

func (p ExpirationDispatcher) ExpireOrders(ctx context.Context, legacyDeadline time.Time) error {
	return errors.Join(p.Legacy.ExpireOrders(ctx, legacyDeadline), p.Modern.ExpireOrders(ctx))
}

func cartError(err error) error {
	if errors.Is(err, ErrNotFound) {
		return ErrCartNotFound
	}
	return err
}
func modernPaymentError(err error) error {
	switch {
	case errors.Is(err, legacy.ErrPaymentExpired):
		return ErrPaymentExpired
	case errors.Is(err, legacy.ErrPaymentDeclined):
		return ErrPaymentDeclined
	case errors.Is(err, legacy.ErrInvalidPaymentAmount):
		return ErrPaymentAmountMismatch
	case errors.Is(err, legacy.ErrOrderStatusInvalid):
		return ErrInvalidTransition
	case errors.Is(err, legacy.ErrNotFound), errors.Is(err, legacy.ErrOrderNotFound):
		return ErrNotFound
	}
	return err
}
func legacyPaymentError(err error) error {
	switch {
	case errors.Is(err, ErrPaymentExpired):
		return legacy.ErrPaymentExpired
	case errors.Is(err, ErrPaymentAmountMismatch):
		return legacy.ErrInvalidPaymentAmount
	case errors.Is(err, ErrPaymentRejected):
		return legacy.ErrPaymentDeclined
	case errors.Is(err, ErrInvalidTransition):
		return legacy.ErrOrderStatusInvalid
	case errors.Is(err, ErrNotFound):
		return legacy.ErrOrderNotFound
	}
	return err
}

// orderAddress resolves the legacy live address only after access is established.
func (s *Service) orderAddress(ctx context.Context, o d.Order) (d.Order, error) {
	if o.PaymentPolicy == d.PolicyV2 || o.AddressID == nil {
		return o, nil
	}
	a, e := s.repo.GetAddress(ctx, *o.AddressID)
	if e != nil {
		return d.Order{}, e
	}
	o.Address = &d.AddressSnapshot{ID: a.ID, City: a.City, Street: a.Street, House: a.House, ZipCode: a.ZipCode, IsDefault: a.IsDefault}
	return o, nil
}
