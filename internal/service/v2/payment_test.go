package v2_test

import (
	"testing"

	mock "github.com/beastixq/marketplace/internal/mocks/service"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/beastixq/marketplace/internal/port"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestOrderPaymentLink(t *testing.T) {
	buyer := actor(1, m.RoleBuyer)
	for _, tc := range []struct {
		name       string
		who        svc.Actor
		status     m.OrderStatus
		orderErr   error
		expired    bool
		gatewayErr error
		wantErr    error
	}{
		{name: "success", who: buyer, status: m.StatusPending},
		{name: "order missing", who: buyer, status: m.StatusPending, orderErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "read failed", who: buyer, status: m.StatusPending, orderErr: errPersistence, wantErr: errPersistence},
		{name: "wrong owner", who: actor(2, m.RoleBuyer), status: m.StatusPending, wantErr: svc.ErrForbidden},
		{name: "paid", who: buyer, status: m.StatusPaid, wantErr: svc.ErrInvalidTransition},
		{name: "exact deadline", who: buyer, status: m.StatusPending, expired: true, wantErr: svc.ErrPaymentExpired},
		{name: "bank failed", who: buyer, status: m.StatusPending, gatewayErr: errPersistence, wantErr: errPersistence},
		{name: "admin forbidden", who: actor(2, m.RoleAdmin), status: m.StatusPending, wantErr: svc.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			c := gomock.NewController(t)
			r, g := mock.NewMockRepository(c), mock.NewMockPaymentGateway(c)
			s := svc.New(r, nil, g, svc.Config{Clock: fixedClock(testTime())})
			o := orderedFixture(tc.status)
			if tc.expired {
				o.PaymentExpiresAt = testTime()
			}
			if tc.who.Role == m.RoleBuyer {
				r.EXPECT().GetOrder(ctx, o.ID, false).Return(o, tc.orderErr)
			}
			const url = "https://bank.example.test/payment"
			if tc.who == buyer && tc.orderErr == nil && !tc.expired && tc.status == m.StatusPending {
				g.EXPECT().GetPaymentURL(ctx, port.PaymentPayload{OrderID: o.ID, Amount: o.TotalAmount}).Return(url, tc.gatewayErr)
			}
			got, err := s.GetOrderPaymentLink(ctx, tc.who, o.ID)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				require.Equal(t, d.PaymentLink{OrderID: o.ID, PaymentURL: url, ExpiresAt: o.PaymentExpiresAt}, got)
			}
		})
	}
}

func TestProcessMockBankCallback(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    m.OrderStatus
		invalidID bool
		decodeErr error
		orderErr  error
		expired   bool
		declined  bool
		wrongSum  bool
		writeErr  error
		wantErr   error
	}{
		{name: "pays pending order", status: m.StatusPending},
		{name: "bad token", decodeErr: errPersistence, wantErr: svc.ErrBadRequest},
		{name: "bad order reference", invalidID: true, wantErr: svc.ErrBadRequest},
		{name: "no order", orderErr: svc.ErrNotFound, wantErr: svc.ErrNotFound},
		{name: "order lookup failed", orderErr: errPersistence, wantErr: errPersistence},
		{name: "already paid", status: m.StatusPaid},
		{name: "already cancelled", status: m.StatusCancelled},
		{name: "already shipped", status: m.StatusShipped, wantErr: svc.ErrInvalidTransition},
		{name: "deadline reached", status: m.StatusPending, expired: true, wantErr: svc.ErrPaymentExpired},
		{name: "bank declined", status: m.StatusPending, declined: true, wantErr: svc.ErrPaymentDeclined},
		{name: "amount mismatch", status: m.StatusPending, wrongSum: true, wantErr: svc.ErrPaymentAmountMismatch},
		{name: "transition write failed", status: m.StatusPending, writeErr: errPersistence, wantErr: errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			c := gomock.NewController(t)
			r, g := mock.NewMockRepository(c), mock.NewMockPaymentGateway(c)
			s := svc.New(r, nil, g, svc.Config{Clock: fixedClock(testTime())})
			o := orderedFixture(tc.status)
			if tc.expired {
				o.PaymentExpiresAt = testTime()
			}
			payment := port.PaymentResult{OrderID: o.ID, Amount: o.TotalAmount, Success: !tc.declined}
			if tc.invalidID {
				payment.OrderID = 0
			}
			if tc.wrongSum {
				payment.Amount = payment.Amount.Add(decimal.RequireFromString("0.01"))
			}
			const raw = "test-callback"
			g.EXPECT().ProcessPayment(ctx, raw).Return(payment, tc.decodeErr)
			if !tc.invalidID && tc.decodeErr == nil {
				tx := expectTx(r, ctx)
				r.EXPECT().GetOrder(tx, o.ID, true).Return(o, tc.orderErr)
				if tc.orderErr == nil && o.Status == m.StatusPending && !tc.expired && !tc.declined && !tc.wrongSum {
					r.EXPECT().TransitionOrder(tx, o, m.StatusPaid, []d.InventoryDelta(nil)).Return(d.Order{Status: m.StatusPaid}, tc.writeErr)
				}
			}
			require.ErrorIs(t, s.ProcessMockBankCallback(ctx, raw), tc.wantErr)
		})
	}
}
