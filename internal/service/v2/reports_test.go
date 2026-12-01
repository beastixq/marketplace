package v2_test

import (
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestSellerStatistics(t *testing.T) {
	now := testTime()
	rng := d.DateRange{From: now, To: now.Add(time.Hour)}
	v := d.Seller{ID: 2, UserID: 1}
	for _, tc := range []struct {
		name    string
		who     svc.Actor
		dates   d.DateRange
		readErr error
		statErr error
		wantErr error
	}{
		{"owner sees summary", actor(1, m.RoleSeller), rng, nil, nil, nil},
		{"analyst sees summary", actor(2, m.RoleAnalyst), rng, nil, nil, nil},
		{"admin sees summary", actor(2, m.RoleAdmin), rng, nil, nil, nil},
		{"foreign seller denied", actor(2, m.RoleSeller), rng, nil, nil, svc.ErrForbidden},
		{"buyer denied", actor(2, m.RoleBuyer), rng, nil, nil, svc.ErrForbidden},
		{"invalid range", actor(1, m.RoleSeller), d.DateRange{From: now, To: now}, nil, nil, svc.ErrValidation},
		{"missing seller", actor(1, m.RoleSeller), rng, svc.ErrNotFound, nil, svc.ErrNotFound},
		{"seller lookup failed", actor(1, m.RoleSeller), rng, errPersistence, nil, errPersistence},
		{"aggregation failed", actor(1, m.RoleSeller), rng, nil, errPersistence, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			raw := d.SellerStatistics{TotalOrders: 3, TotalRevenue: decimal.NewFromInt(10), AvgOrderValue: decimal.RequireFromString("3.3333"), TopProductName: value("p1")}
			if tc.who.Role != m.RoleBuyer && tc.dates == rng {
				r.EXPECT().GetSeller(ctx, v.ID).Return(v, tc.readErr)
				if tc.readErr == nil && tc.wantErr != svc.ErrForbidden {
					r.EXPECT().SellerStatistics(ctx, v.ID, rng).Return(raw, tc.statErr)
				}
			}
			got, err := s.GetSellerStatistics(ctx, tc.who, v.ID, tc.dates)
			require.ErrorIs(t, err, tc.wantErr)
			if err == nil {
				raw.AvgOrderValue = decimal.RequireFromString("3.33")
				require.Equal(t, raw, got)
			}
		})
	}
}

func TestPlatformReport(t *testing.T) {
	for _, tc := range []struct {
		name string
		role m.UserRole
		err  error
	}{
		{"admin", m.RoleAdmin, nil},
		{"analyst", m.RoleAnalyst, nil},
		{"buyer", m.RoleBuyer, svc.ErrForbidden},
		{"persistence failed", m.RoleAnalyst, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, r := useCase(t)
			want := d.PlatformReport{TotalOrders: 2, TotalRevenue: decimal.NewFromInt(10)}
			if tc.role != m.RoleBuyer {
				r.EXPECT().PlatformReport(ctx).Return(want, tc.err)
			}
			got, err := s.GetPlatformReport(ctx, actor(1, tc.role))
			require.ErrorIs(t, err, tc.err)
			if err == nil {
				require.Equal(t, want, got)
			}
		})
	}
}

func TestDatedReports(t *testing.T) {
	from := testTime().In(time.FixedZone("MSK", 3*60*60))
	to := from.Add(24 * time.Hour)
	for _, tc := range []struct {
		name   string
		role   m.UserRole
		period m.ReportPeriod
		to     time.Time
		limit  int
		err    error
	}{
		{"analyst daily default", m.RoleAnalyst, "", to, 5, nil},
		{"admin weekly", m.RoleAdmin, m.ReportPeriodWeek, to, 5, nil},
		{"buyer denied", m.RoleBuyer, "", to, 5, svc.ErrForbidden},
		{"bad period", m.RoleAnalyst, "hour", to, 5, svc.ErrValidation},
		{"empty range", m.RoleAnalyst, m.ReportPeriodDay, from, 5, svc.ErrValidation},
		{"negative limit", m.RoleAdmin, m.ReportPeriodDay, to, -1, svc.ErrValidation},
		{"lookup failed", m.RoleAdmin, m.ReportPeriodMonth, to, 5, errPersistence},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := d.ReportFilter{Page: d.Page{Page: 2, Limit: tc.limit}, DateRange: d.DateRange{From: from, To: tc.to}, Period: tc.period}
			normalized := f
			if normalized.Period == "" {
				normalized.Period = m.ReportPeriodDay
			}
			t.Run("order dynamics", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				want := d.List[d.DynamicsPoint]{Items: []d.DynamicsPoint{{PeriodStart: from.UTC(), OrdersCount: 2}}, Page: 2, Limit: 5}
				if tc.err == nil || tc.err == errPersistence {
					expect := normalized
					expect.From, expect.To = expect.From.UTC(), expect.To.UTC()
					r.EXPECT().OrderDynamics(ctx, expect).Return(want, tc.err)
				}
				got, err := s.GetOrderDynamicsReport(ctx, actor(1, tc.role), f)
				require.ErrorIs(t, err, tc.err)
				if err == nil {
					require.Equal(t, want, got)
				}
			})
			t.Run("sales by category", func(t *testing.T) {
				ctx := t.Context()
				s, r := useCase(t)
				want := d.List[d.CategorySales]{Items: []d.CategorySales{{CategoryID: 2, UnitsSold: 1}}, Page: 2, Limit: 5}
				if tc.err == nil || tc.err == errPersistence {
					r.EXPECT().CategorySales(ctx, normalized).Return(want, tc.err)
				}
				got, err := s.GetCategorySalesReport(ctx, actor(1, tc.role), f)
				require.ErrorIs(t, err, tc.err)
				if err == nil {
					require.Equal(t, want, got)
				}
			})
		})
	}
}
