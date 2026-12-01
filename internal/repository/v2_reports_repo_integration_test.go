//go:build integration

package repository_test

import (
	"slices"
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/shopspring/decimal"
)

func TestV2Repository_OrderDynamics_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer := v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	from := time.Date(2040, 2, 6, 0, 0, 0, 0, time.UTC) // Monday
	to := from.Add(48 * time.Hour)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, from.Add(time.Hour), 250)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, from.Add(24*time.Hour), 30)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusDraft, from.Add(25*time.Hour), 40)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, from.Add(-time.Second), 50)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, to, 60)

	f := d.ReportFilter{Page: d.Page{Page: 1, Limit: 1}, DateRange: d.DateRange{From: from, To: to}, Period: m.ReportPeriodDay}
	first, err := r.OrderDynamics(ctx, f)
	requireRepoOK(t, err)
	if len(first.Items) != 1 || !first.HasMore || !first.Items[0].PeriodStart.Equal(from) ||
		first.Items[0].OrdersCount != 1 || !first.Items[0].Revenue.Equal(decimal.NewFromInt(250)) {
		t.Fatalf("first day = %+v, want one paid order with revenue 250 and more days", first)
	}
	f.Page.Page = 2
	second, err := r.OrderDynamics(ctx, f)
	requireRepoOK(t, err)
	if len(second.Items) != 1 || second.HasMore || !second.Items[0].PeriodStart.Equal(from.Add(24*time.Hour)) ||
		second.Items[0].OrdersCount != 1 || !second.Items[0].Revenue.IsZero() {
		t.Fatalf("second day = %+v, want one pending order without revenue or more days", second)
	}

	for _, group := range []struct {
		period m.ReportPeriod
		start  time.Time
	}{
		{m.ReportPeriodWeek, from},
		{m.ReportPeriodMonth, time.Date(2040, 2, 1, 0, 0, 0, 0, time.UTC)},
	} {
		t.Run(string(group.period), func(t *testing.T) {
			f.Period, f.Page.Page = group.period, 1
			points, err := r.OrderDynamics(ctx, f)
			requireRepoOK(t, err)
			if len(points.Items) != 1 || points.HasMore || !points.Items[0].PeriodStart.Equal(group.start) ||
				points.Items[0].OrdersCount != 2 || !points.Items[0].Revenue.Equal(decimal.NewFromInt(250)) {
				t.Fatalf("grouped dynamics = %+v, want two orders and revenue 250 at %s", points, group.start)
			}
		})
	}
}

func TestV2Repository_SellerStatistics_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer := v2FixtureUser(t, m.RoleBuyer)
	seller, other := v2FixtureSeller(t), v2FixtureSeller(t)
	p1 := v2FixtureProduct(t, seller.ID, "p1", 10)
	p2 := v2FixtureProduct(t, seller.ID, "p2", 20)
	p3 := v2FixtureProduct(t, other.ID, "p3", 30)
	from := time.Date(2040, 2, 3, 0, 0, 0, 0, time.UTC)
	dates := d.DateRange{From: from, To: from.Add(24 * time.Hour)}

	paid := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, from, 20)
	v2FixtureOrderItem(t, paid, p1.ID, 2, 7)
	v2FixtureOrderItem(t, paid, p2.ID, 1, 6)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusDelivered, from, 14), p1.ID, 2, 7)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusCancelled, from, 100), p2.ID, 10, 10)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, other.ID, m.StatusPaid, from, 500), p3.ID, 50, 10)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, dates.To, 500), p2.ID, 50, 10)

	got, err := r.SellerStatistics(ctx, seller.ID, dates)
	requireRepoOK(t, err)
	if got.TotalOrders != 2 || !got.TotalRevenue.Equal(decimal.NewFromInt(34)) ||
		!got.AvgOrderValue.Equal(decimal.NewFromInt(17)) || got.TopProductName == nil || *got.TopProductName != p1.Name {
		t.Fatalf("seller stats = %+v; want two distinct orders, revenue 34, average 17 and top product %s", got, p1.Name)
	}
	dates.From = dates.From.Add(-time.Hour)
	dates.To = from
	empty, err := r.SellerStatistics(ctx, seller.ID, dates)
	requireRepoOK(t, err)
	if empty.TotalOrders != 0 || !empty.TotalRevenue.IsZero() || !empty.AvgOrderValue.IsZero() || empty.TopProductName != nil {
		t.Fatalf("seller stats without sales = %+v, want zero amounts and no top product", empty)
	}
}

func TestV2Repository_CategorySales_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	buyer := v2FixtureUser(t, m.RoleBuyer)
	seller := v2FixtureSeller(t)
	c1, c2 := v2FixtureCategory(t, nil), v2FixtureCategory(t, nil)
	p1 := v2FixtureProduct(t, seller.ID, "p1", 10)
	p2 := v2FixtureProduct(t, seller.ID, "p2", 20)
	_, err := testPool.Exec(ctx, "INSERT INTO product_categories (product_id, category_id) VALUES ($1,$2),($3,$2),($3,$4)", p1.ID, c1.ID, p2.ID, c2.ID)
	requireRepoOK(t, err)
	from := time.Date(2040, 2, 3, 0, 0, 0, 0, time.UTC)
	f := d.ReportFilter{Page: d.Page{Page: 1, Limit: 1}, DateRange: d.DateRange{From: from, To: from.Add(24 * time.Hour)}}

	paid := v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, from, 20)
	v2FixtureOrderItem(t, paid, p1.ID, 2, 7)
	v2FixtureOrderItem(t, paid, p2.ID, 1, 6)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, from, 200), p2.ID, 10, 20)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, f.To, 500), p2.ID, 50, 10)

	for _, want := range []struct {
		c             d.Category
		units, amount int64
		more          bool
	}{{c1, 3, 20, true}, {c2, 1, 6, false}} {
		got, err := r.CategorySales(ctx, f)
		requireRepoOK(t, err)
		if len(got.Items) != 1 || got.HasMore != want.more {
			t.Fatalf("category sales page %d = %+v, want one row, has more = %v", f.Page.Page, got, want.more)
		}
		line := got.Items[0]
		if line.CategoryID != want.c.ID || line.CategoryName != want.c.Name || line.OrdersCount != 1 ||
			line.UnitsSold != want.units || !line.Revenue.Equal(decimal.NewFromInt(want.amount)) {
			t.Fatalf("category sales row = %+v, want one order and %+v", line, want)
		}
		f.Page.Page++
	}
}

func TestV2Repository_PlatformReport_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	before, err := r.PlatformReport(ctx)
	requireRepoOK(t, err)
	buyer, deleted := v2FixtureUser(t, m.RoleBuyer), v2FixtureUser(t, m.RoleBuyer)
	requireRepoOK(t, r.DeleteUser(ctx, deleted.ID))
	seller := v2FixtureSeller(t)
	p1 := v2FixtureProduct(t, seller.ID, "p1", 10)
	p2 := v2FixtureProduct(t, seller.ID, "p2", 20)
	requireRepoOK(t, r.DeleteProduct(ctx, p2.ID, p2.Revision))
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusDraft, time.Now(), 0)
	v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPending, time.Now(), 5)
	v2FixtureOrderItem(t, v2FixtureOrder(t, buyer.ID, seller.ID, m.StatusPaid, time.Now(), 14), p1.ID, 2, 7)
	_, err = r.InsertReview(ctx, d.Review{Review: m.Review{UserID: buyer.ID, ProductID: p1.ID, Rating: 5}})
	requireRepoOK(t, err)

	got, err := r.PlatformReport(ctx)
	requireRepoOK(t, err)
	if got.TotalUsers-before.TotalUsers != 2 || got.TotalSellers-before.TotalSellers != 1 ||
		got.TotalProducts-before.TotalProducts != 1 || got.TotalOrders-before.TotalOrders != 2 ||
		got.TotalReviews-before.TotalReviews != 1 || !got.TotalRevenue.Sub(before.TotalRevenue).Equal(decimal.NewFromInt(14)) {
		t.Fatalf("report totals after fixtures = %+v, before = %+v", got, before)
	}
	countRole := func(report d.PlatformReport, role m.UserRole) int64 {
		for _, v := range report.UsersByRole {
			if v.Role == role {
				return v.Count
			}
		}
		return 0
	}
	countStatus := func(report d.PlatformReport, status m.OrderStatus) int64 {
		for _, v := range report.OrdersByStatus {
			if v.Status == status {
				return v.Count
			}
		}
		return 0
	}
	if countRole(got, m.RoleBuyer)-countRole(before, m.RoleBuyer) != 1 ||
		countRole(got, m.RoleSeller)-countRole(before, m.RoleSeller) != 1 ||
		countStatus(got, m.StatusPaid)-countStatus(before, m.StatusPaid) != 1 ||
		countStatus(got, m.StatusPending)-countStatus(before, m.StatusPending) != 1 ||
		countStatus(got, m.StatusDraft) != 0 {
		t.Fatalf("unexpected report role/status totals: after = %+v, before = %+v", got, before)
	}
	if !slices.ContainsFunc(got.TopProducts, func(p m.TopProductStats) bool {
		return p.ID == p1.ID && p.Name == p1.Name && p.UnitsSold == 2 && p.Revenue.Equal(decimal.NewFromInt(14))
	}) {
		t.Fatalf("product %d missing from report top products with two units and revenue 14: %+v", p1.ID, got.TopProducts)
	}
}
