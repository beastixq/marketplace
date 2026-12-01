package v2_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	mock "github.com/beastixq/marketplace/internal/mocks/service"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func orderedFixture(status m.OrderStatus) d.Order {
	return d.Order{
		ID: 3, BuyerID: 1, SellerID: value(int64(4)), Status: status,
		Items:       []d.OrderItem{{ProductID: 12, Quantity: 2}, {ProductID: 11, Quantity: 1}},
		TotalAmount: decimal.RequireFromString("9.75"), PaymentPolicy: d.PolicyV2,
		PaymentExpiresAt: testTime().Add(time.Hour),
	}
}

func TestListOrdersScopes(t *testing.T) {
	buyer, seller, admin := actor(1, m.RoleBuyer), actor(2, m.RoleSeller), actor(4, m.RoleAdmin)
	order := orderedFixture(m.StatusPaid)
	for _, tc := range []struct {
		name      string
		who       svc.Actor
		sellerErr error
		listErr   error
		items     []d.Order
		wantErr   error
	}{
		{name: "buyer", who: buyer, items: []d.Order{order}},
		{name: "buyer empty", who: buyer, items: []d.Order{}},
		{name: "seller", who: seller, items: []d.Order{order}},
		{name: "seller empty", who: seller, items: []d.Order{}},
		{name: "seller not found", who: seller, sellerErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "seller lookup failure", who: seller, sellerErr: errPersistence, wantErr: errPersistence},
		{name: "seller orders lookup failure", who: seller, listErr: errPersistence, wantErr: errPersistence},
		{name: "buyer orders lookup failure", who: buyer, listErr: errPersistence, wantErr: errPersistence},
		{name: "admin", who: admin, items: []d.Order{order}},
		{name: "admin orders lookup failure", who: admin, listErr: errPersistence, wantErr: errPersistence},
		{name: "analyst denied", who: actor(7, m.RoleAnalyst), wantErr: svc.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			cmd := d.OrderFilter{Page: d.Page{Page: 2, Limit: 5}, Status: value(m.OrderStatus(m.StatusPaid)), BuyerID: value(int64(88)), SellerID: value(int64(99))}
			want := d.List[d.Order]{Page: 2, Limit: 5, Items: tc.items}
			if tc.who.Role != m.RoleAnalyst {
				scope := d.OrderFilter{Page: cmd.Page, Status: cmd.Status}
				if tc.who == buyer {
					scope.BuyerID = &buyer.UserID
				}
				if tc.who == seller {
					scope.SellerID = order.SellerID
					r.EXPECT().FindSellerByUser(ctx, seller.UserID).Return(d.Seller{ID: *order.SellerID, UserID: seller.UserID}, tc.sellerErr)
				}
				if tc.sellerErr == nil {
					r.EXPECT().ListOrders(ctx, scope).Return(want, tc.listErr)
				}
			}
			got, err := s.ListOrders(ctx, tc.who, cmd)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, want, got)
			}
		})
	}
}

func TestGetOrderWithItems(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	for _, tc := range []struct {
		name    string
		who     svc.Actor
		status  m.OrderStatus
		readErr error
		empty   bool
		wantErr error
	}{
		{"populated", buyer, m.StatusPending, nil, false, nil},
		{"empty order items", buyer, m.StatusPending, nil, true, nil},
		{"draft hidden", buyer, m.StatusDraft, nil, false, svc.ErrNotFound},
		{"order missing", buyer, m.StatusPending, svc.ErrNotFound, false, svc.ErrNotFound},
		{"lookup failure", buyer, m.StatusPending, errPersistence, false, errPersistence},
		{"foreign buyer", actor(2, m.RoleBuyer), m.StatusPending, nil, false, svc.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			o := orderedFixture(tc.status)
			if tc.empty {
				o.Items = []d.OrderItem{}
			}
			r.EXPECT().GetOrder(ctx, o.ID, false).Return(o, tc.readErr)
			got, err := s.GetOrder(ctx, tc.who, o.ID)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, o, got)
			}
		})
	}
}

func TestOrderStatusTransitionPolicy(t *testing.T) {
	buyer, seller := actor(1, m.RoleBuyer), actor(2, m.RoleSeller)
	for _, to := range []m.OrderStatus{m.StatusCancelled, m.StatusShipped, m.StatusDelivered, m.StatusPaid} {
		for _, from := range []m.OrderStatus{m.StatusDraft, m.StatusPending, m.StatusPaid, m.StatusShipped, m.StatusDelivered, m.StatusCancelled} {
			t.Run(fmt.Sprintf("%s to %s", from, to), func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				tx := expectTx(r, ctx)
				o := orderedFixture(from)
				r.EXPECT().GetOrder(tx, o.ID, true).Return(o, nil)
				who := seller
				if to == m.StatusCancelled {
					who = buyer
				}
				if who == seller && from != m.StatusDraft {
					r.EXPECT().FindSellerByUser(tx, seller.UserID).Return(d.Seller{ID: *o.SellerID, UserID: seller.UserID}, nil)
				}
				want := o
				var expectErr error
				var deltas []d.InventoryDelta
				switch {
				case from == m.StatusDraft:
					expectErr = svc.ErrNotFound
				case to == m.StatusCancelled && (from == m.StatusPending || from == m.StatusPaid):
					deltas = []d.InventoryDelta{{ProductID: 11, Reserved: -1}, {ProductID: 12, Reserved: -2}}
				case to == m.StatusShipped && from == m.StatusPaid:
					deltas = []d.InventoryDelta{{ProductID: 11, Stock: -1, Reserved: -1}, {ProductID: 12, Stock: -2, Reserved: -2}}
				case to == m.StatusDelivered && from == m.StatusShipped:
					deltas = []d.InventoryDelta{}
				case to == m.StatusPaid:
					expectErr = svc.ErrValidation
				default:
					expectErr = svc.ErrInvalidTransition
				}
				if expectErr == nil {
					want.Status = to
					r.EXPECT().TransitionOrder(tx, o, to, deltas).Return(want, nil)
				}
				got, err := s.PatchOrderStatus(ctx, who, o.ID, to)
				require.ErrorIs(t, err, expectErr)
				if err == nil {
					require.Equal(t, want, got)
				}
			})
		}
	}
}

func TestOrderStatusTransitionFailures(t *testing.T) {
	buyer, seller := actor(1, m.RoleBuyer), actor(2, m.RoleSeller)
	for _, tc := range []struct {
		name      string
		who       svc.Actor
		to        m.OrderStatus
		foreign   bool
		noSeller  bool
		orderErr  error
		sellerErr error
		writeErr  error
		wantErr   error
	}{
		{name: "missing order", who: buyer, to: m.StatusCancelled, orderErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "lock failed", who: buyer, to: m.StatusCancelled, orderErr: errPersistence, wantErr: errPersistence},
		{name: "foreign buyer", who: actor(3, m.RoleBuyer), to: m.StatusCancelled, wantErr: svc.ErrForbidden},
		{name: "foreign seller", who: seller, to: m.StatusShipped, foreign: true, wantErr: svc.ErrForbidden},
		{name: "no assigned seller", who: seller, to: m.StatusShipped, noSeller: true, wantErr: svc.ErrForbidden},
		{name: "seller missing", who: seller, to: m.StatusShipped, sellerErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "seller lookup failed", who: seller, to: m.StatusShipped, sellerErr: errPersistence, wantErr: errPersistence},
		{name: "seller cannot cancel", who: seller, to: m.StatusCancelled, wantErr: svc.ErrForbidden},
		{name: "buyer cannot ship", who: buyer, to: m.StatusShipped, wantErr: svc.ErrForbidden},
		{name: "buyer cannot deliver", who: buyer, to: m.StatusDelivered, wantErr: svc.ErrForbidden},
		{name: "transition failed", who: seller, to: m.StatusShipped, writeErr: errPersistence, wantErr: errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			tx := expectTx(r, ctx)
			o := orderedFixture(m.StatusPaid)
			if tc.noSeller {
				o.SellerID = nil
			}
			r.EXPECT().GetOrder(tx, o.ID, true).Return(o, tc.orderErr)
			if tc.who == seller {
				v := d.Seller{ID: 4, UserID: seller.UserID}
				if tc.foreign {
					v.ID = 5
				}
				r.EXPECT().FindSellerByUser(tx, seller.UserID).Return(v, tc.sellerErr)
			}
			if tc.writeErr != nil {
				r.EXPECT().TransitionOrder(tx, o, tc.to, []d.InventoryDelta{{ProductID: 11, Stock: -1, Reserved: -1}, {ProductID: 12, Stock: -2, Reserved: -2}}).Return(d.Order{}, tc.writeErr)
			}
			_, err := s.PatchOrderStatus(ctx, tc.who, o.ID, tc.to)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

func TestExpireOrders(t *testing.T) {
	now := testTime()
	t.Run("selection failed", func(t *testing.T) {
		ctx := t.Context()
		r := mock.NewMockRepository(gomock.NewController(t))
		s := svc.New(r, nil, nil, svc.Config{Clock: fixedClock(now)})
		r.EXPECT().ListExpiredOrders(ctx, now).Return(nil, errPersistence)
		require.ErrorIs(t, s.ExpireOrders(ctx), errPersistence)
	})
	t.Run("no expired orders", func(t *testing.T) {
		ctx := t.Context()
		r := mock.NewMockRepository(gomock.NewController(t))
		s := svc.New(r, nil, nil, svc.Config{Clock: fixedClock(now)})
		r.EXPECT().ListExpiredOrders(ctx, now).Return(nil, nil)
		require.NoError(t, s.ExpireOrders(ctx))
	})
	t.Run("recheck locked state, continue after errors and release in ID order", func(t *testing.T) {
		ctx := t.Context()
		r := mock.NewMockRepository(gomock.NewController(t))
		s := svc.New(r, nil, nil, svc.Config{Clock: fixedClock(now)})
		r.EXPECT().ListExpiredOrders(ctx, now).Return([]int64{1, 2, 3, 4, 5, 6}, nil)
		deltas := []d.InventoryDelta{{ProductID: 11, Reserved: -1}, {ProductID: 12, Reserved: -2}}
		r.EXPECT().GetOrder(expectTx(r, ctx), int64(1), true).Return(d.Order{}, errPersistence)
		paid := orderedFixture(m.StatusPaid)
		paid.ID = 2
		r.EXPECT().GetOrder(expectTx(r, ctx), paid.ID, true).Return(paid, nil)
		extended := orderedFixture(m.StatusPending)
		extended.ID = 3
		r.EXPECT().GetOrder(expectTx(r, ctx), extended.ID, true).Return(extended, nil)
		for _, id := range []int64{4, 5} {
			tx := expectTx(r, ctx)
			due := orderedFixture(m.StatusPending)
			due.ID, due.PaymentExpiresAt = id, now
			r.EXPECT().GetOrder(tx, due.ID, true).Return(due, nil)
			if id == 4 {
				r.EXPECT().TransitionOrder(tx, due, m.StatusCancelled, deltas).Return(d.Order{}, svc.ErrInsufficientStock)
			} else {
				r.EXPECT().TransitionOrder(tx, due, m.StatusCancelled, deltas).Return(d.Order{ID: id, Status: m.StatusCancelled}, nil)
			}
		}
		r.EXPECT().GetOrder(expectTx(r, ctx), int64(6), true).Return(d.Order{}, svc.ErrNotFound)
		err := s.ExpireOrders(ctx)
		require.ErrorIs(t, err, errPersistence)
		require.ErrorIs(t, err, svc.ErrInsufficientStock)
		require.ErrorIs(t, err, svc.ErrNotFound)
		require.ErrorContains(t, err, "expire order 1")
		require.ErrorContains(t, err, "expire order 4")
		require.ErrorContains(t, err, "expire order 6")
	})
}

func TestExpirationWorker(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"ticks and stops on cancellation", nil},
		{"logs expiry failure", errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			r := mock.NewMockRepository(gomock.NewController(t))
			s := svc.New(r, nil, nil, svc.Config{Clock: fixedClock(testTime())})
			r.EXPECT().ListExpiredOrders(ctx, testTime()).DoAndReturn(func(context.Context, time.Time) ([]int64, error) {
				cancel()
				return nil, tc.err
			}).MinTimes(1)
			var logs bytes.Buffer
			s.RunExpirationWorker(ctx, time.Millisecond, slog.New(slog.NewJSONHandler(&logs, nil)))
			require.ErrorIs(t, ctx.Err(), context.Canceled)
			if tc.err == nil {
				require.Empty(t, logs.String())
			} else {
				require.Contains(t, logs.String(), "expire orders")
				require.Contains(t, logs.String(), tc.err.Error())
			}
		})
	}
	t.Run("already cancelled before first tick", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		s, _ := useCase(t)
		s.RunExpirationWorker(ctx, time.Hour, slog.Default())
	})
}
