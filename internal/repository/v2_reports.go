package repository

import (
	"context"
	"errors"
	"time"

	sq "github.com/Masterminds/squirrel"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

var v2RevenueStatuses = []m.OrderStatus{m.StatusPaid, m.StatusShipped, m.StatusDelivered}

type v2SellerStatisticsRow struct {
	TotalOrders                 int64
	TotalRevenue, AvgOrderValue decimal.Decimal
	TopProductName              *string
}
type v2DynamicsRow struct {
	PeriodStart time.Time
	OrdersCount int64
	Revenue     decimal.Decimal
}
type v2CategorySalesRow struct {
	CategoryID             int64
	CategoryName           string
	OrdersCount, UnitsSold int64
	Revenue                decimal.Decimal
}
type v2RoleCountRow struct {
	Role  m.UserRole
	Count int64
}
type v2StatusCountRow struct {
	Status m.OrderStatus
	Count  int64
}
type v2TopProductRow struct {
	ID        int64
	Name      string
	Revenue   decimal.Decimal
	UnitsSold int64
}

func (r *V2Repository) SellerStatistics(ctx context.Context, id int64, dates d.DateRange) (d.SellerStatistics, error) {
	base := v2Select("o.id", "i.quantity", "i.price_at_purchase", "p.id AS product_id", "p.name").From("orders o").Join("order_items i ON i.order_id=o.id").Join("products p ON p.id=i.product_id").Where(sq.Eq{"p.seller_id": id, "o.status": v2RevenueStatuses}).Where(sq.GtOrEq{"o.created_at": dates.From.UTC()}).Where(sq.Lt{"o.created_at": dates.To.UTC()})
	q := v2Select("count(DISTINCT id)", "COALESCE(sum(quantity*price_at_purchase),0)", "COALESCE(round(sum(quantity*price_at_purchase)/NULLIF(count(DISTINCT id),0),2),0)").FromSelect(base, "sales")
	v, err := v2One(ctx, r, q, func(row pgx.Row) (v2SellerStatisticsRow, error) {
		var v v2SellerStatisticsRow
		err := row.Scan(&v.TotalOrders, &v.TotalRevenue, &v.AvgOrderValue)
		return v, err
	})
	if err != nil {
		return d.SellerStatistics{}, err
	}
	name, err := v2One(ctx, r, v2Select("name").FromSelect(base, "sales").GroupBy("product_id", "name").OrderBy("sum(quantity) DESC", "product_id ASC").Limit(1), func(row pgx.Row) (string, error) { var name string; err := row.Scan(&name); return name, err })
	if err != nil && !errors.Is(err, s.ErrNotFound) {
		return d.SellerStatistics{}, err
	}
	if err == nil {
		v.TopProductName = &name
	}
	return d.SellerStatistics{TotalOrders: v.TotalOrders, TotalRevenue: v.TotalRevenue, AvgOrderValue: v.AvgOrderValue, TopProductName: v.TopProductName}, nil
}
func (r *V2Repository) PlatformReport(ctx context.Context) (d.PlatformReport, error) {
	var out d.PlatformReport
	counts := []struct {
		q    sq.SelectBuilder
		dest *int64
	}{
		{v2Select("count(*)").From("users").Where(sq.Eq{"deleted_at": nil}), &out.TotalUsers},
		{v2Select("count(*)").From("sellers"), &out.TotalSellers},
		{v2Select("count(*)").From("products").Where(sq.Eq{"deleted_at": nil}), &out.TotalProducts},
		{v2Select("count(*)").From("orders").Where(sq.NotEq{"status": m.StatusDraft}), &out.TotalOrders},
		{v2Select("count(*)").From("reviews"), &out.TotalReviews},
	}
	for _, count := range counts {
		sql, args, err := count.q.ToSql()
		if err != nil {
			return d.PlatformReport{}, v2Error(err)
		}
		if err = getConn(ctx, r.pool).QueryRow(ctx, sql, args...).Scan(count.dest); err != nil {
			return d.PlatformReport{}, v2Error(err)
		}
	}
	revenue, err := v2One(ctx, r, v2Select("COALESCE(sum(total_amount),0)").From("orders").Where(sq.Eq{"status": v2RevenueStatuses}), func(row pgx.Row) (decimal.Decimal, error) { var v decimal.Decimal; err := row.Scan(&v); return v, err })
	if err != nil {
		return d.PlatformReport{}, err
	}
	out.TotalRevenue = revenue
	roles, err := v2Many(ctx, r, v2Select("role", "count(*)").From("users").Where(sq.Eq{"deleted_at": nil}).GroupBy("role").OrderBy("role ASC"), func(row pgx.Row) (v2RoleCountRow, error) {
		var v v2RoleCountRow
		err := row.Scan(&v.Role, &v.Count)
		return v, err
	})
	if err != nil {
		return d.PlatformReport{}, err
	}
	out.UsersByRole = make([]m.RoleCount, 0, len(roles))
	for _, v := range roles {
		out.UsersByRole = append(out.UsersByRole, m.RoleCount{Role: v.Role, Count: v.Count})
	}
	statuses, err := v2Many(ctx, r, v2Select("status", "count(*)").From("orders").Where(sq.NotEq{"status": m.StatusDraft}).GroupBy("status").OrderBy("status ASC"), func(row pgx.Row) (v2StatusCountRow, error) {
		var v v2StatusCountRow
		err := row.Scan(&v.Status, &v.Count)
		return v, err
	})
	if err != nil {
		return d.PlatformReport{}, err
	}
	out.OrdersByStatus = make([]m.StatusCount, 0, len(statuses))
	for _, v := range statuses {
		out.OrdersByStatus = append(out.OrdersByStatus, m.StatusCount{Status: v.Status, Count: v.Count})
	}
	top, err := v2Many(ctx, r, v2Select("p.id", "p.name", "sum(i.quantity*i.price_at_purchase) AS revenue", "sum(i.quantity)").From("products p").Join("order_items i ON i.product_id=p.id").Join("orders o ON o.id=i.order_id").Where(sq.Eq{"o.status": v2RevenueStatuses}).GroupBy("p.id", "p.name").OrderBy("revenue DESC", "p.id ASC").Limit(10), func(row pgx.Row) (v2TopProductRow, error) {
		var v v2TopProductRow
		err := row.Scan(&v.ID, &v.Name, &v.Revenue, &v.UnitsSold)
		return v, err
	})
	if err != nil {
		return d.PlatformReport{}, err
	}
	out.TopProducts = make([]m.TopProductStats, 0, len(top))
	for _, v := range top {
		out.TopProducts = append(out.TopProducts, m.TopProductStats{ID: v.ID, Name: v.Name, Revenue: v.Revenue, UnitsSold: v.UnitsSold})
	}
	return out, nil
}
func (r *V2Repository) OrderDynamics(ctx context.Context, f d.ReportFilter) (d.List[d.DynamicsPoint], error) {
	switch f.Period {
	case m.ReportPeriodDay, m.ReportPeriodWeek, m.ReportPeriodMonth:
	default:
		return d.List[d.DynamicsPoint]{}, s.ErrValidation
	}
	q := sq.StatementBuilder.PlaceholderFormat(sq.Dollar).Select().Column(sq.Expr("date_trunc(?,created_at AT TIME ZONE 'UTC') AT TIME ZONE 'UTC' AS period_start", string(f.Period))).Column("count(*)").Column("COALESCE(sum(CASE WHEN status IN ('paid','shipped','delivered') THEN total_amount ELSE 0 END),0)").From("orders").Where(sq.NotEq{"status": m.StatusDraft}).Where(sq.GtOrEq{"created_at": f.From.UTC()}).Where(sq.Lt{"created_at": f.To.UTC()}).GroupBy("period_start").OrderBy("period_start ASC")
	rows, err := v2List(ctx, r, q, f.Page, func(row pgx.Row) (v2DynamicsRow, error) {
		var v v2DynamicsRow
		err := row.Scan(&v.PeriodStart, &v.OrdersCount, &v.Revenue)
		return v, err
	})
	if err != nil {
		return d.List[d.DynamicsPoint]{}, err
	}
	out := d.List[d.DynamicsPoint]{Page: rows.Page, Limit: rows.Limit, HasMore: rows.HasMore, Items: make([]d.DynamicsPoint, 0, len(rows.Items))}
	for _, v := range rows.Items {
		out.Items = append(out.Items, d.DynamicsPoint{PeriodStart: v.PeriodStart.UTC(), OrdersCount: v.OrdersCount, Revenue: v.Revenue})
	}
	return out, nil
}
func (r *V2Repository) CategorySales(ctx context.Context, f d.ReportFilter) (d.List[d.CategorySales], error) {
	q := v2Select("c.id", "c.name", "count(DISTINCT o.id)", "sum(i.quantity)", "sum(i.quantity*i.price_at_purchase) AS revenue").From("categories c").Join("product_categories pc ON pc.category_id=c.id").Join("order_items i ON i.product_id=pc.product_id").Join("orders o ON o.id=i.order_id").Where(sq.Eq{"o.status": v2RevenueStatuses}).Where(sq.GtOrEq{"o.created_at": f.From.UTC()}).Where(sq.Lt{"o.created_at": f.To.UTC()}).GroupBy("c.id", "c.name").OrderBy("revenue DESC", "c.id ASC")
	rows, err := v2List(ctx, r, q, f.Page, func(row pgx.Row) (v2CategorySalesRow, error) {
		var v v2CategorySalesRow
		err := row.Scan(&v.CategoryID, &v.CategoryName, &v.OrdersCount, &v.UnitsSold, &v.Revenue)
		return v, err
	})
	if err != nil {
		return d.List[d.CategorySales]{}, err
	}
	out := d.List[d.CategorySales]{Page: rows.Page, Limit: rows.Limit, HasMore: rows.HasMore, Items: make([]d.CategorySales, 0, len(rows.Items))}
	for _, v := range rows.Items {
		out.Items = append(out.Items, d.CategorySales{CategoryID: v.CategoryID, CategoryName: v.CategoryName, OrdersCount: v.OrdersCount, UnitsSold: v.UnitsSold, Revenue: v.Revenue})
	}
	return out, nil
}

var _ s.Repository = (*V2Repository)(nil)
