package v2

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	dto "github.com/beastixq/marketplace/internal/api/v2"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
)

func (h *Handler) commerce(q request) {
	ctx, a, id := q.ctx(), q.actor, q.resourceID
	values := q.r.URL.Query()
	switch q.id {
	case "listCurrentAddresses":
		v, e := h.service.ListCurrentAddresses(ctx, a, q.page)
		output(h, q, v, e, func(v d.List[d.Address]) dto.AddressPage { return mapPage(v, mapAddress) })
	case "getCurrentAddress":
		v, e := h.service.GetCurrentAddress(ctx, a, id)
		output(h, q, v, e, mapAddress)
	case "createCurrentAddress":
		c, ok := body[dto.AddressCreate](q)
		if !ok {
			return
		}
		v, e := h.service.CreateCurrentAddress(ctx, a, d.AddressCreate{City: c.City, Street: c.Street, House: c.House, ZipCode: c.ZipCode, IsDefault: c.IsDefault})
		output(h, q, v, e, mapAddress)
	case "patchCurrentAddress":
		c, ok := body[dto.AddressPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchCurrentAddress(ctx, a, id, d.AddressPatch{City: field(c.City), Street: field(c.Street), House: field(c.House), ZipCode: field(c.ZipCode), IsDefault: field(c.IsDefault)})
		output(h, q, v, e, mapAddress)
	case "deleteCurrentAddress":
		h.empty(q, h.service.DeleteCurrentAddress(ctx, a, id))
	case "getCurrentCart":
		v, e := h.service.GetCurrentCart(ctx, a)
		output(h, q, v, e, mapCart)
	case "createCartItem":
		c, ok := body[dto.CartItemCreate](q)
		if !ok {
			return
		}
		v, e := h.service.CreateCartItem(ctx, a, c.ProductID, int(c.Quantity))
		output(h, q, v, e, mapCartItem)
	case "patchCartItem":
		c, ok := body[dto.QuantityPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchCartItem(ctx, a, id, int(c.Quantity))
		output(h, q, v, e, mapCartItem)
	case "deleteCartItem":
		h.empty(q, h.service.DeleteCartItem(ctx, a, id))
	case "checkoutCart":
		keys := q.r.Header.Values("Idempotency-Key")
		if len(keys) != 1 || !regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`).MatchString(keys[0]) {
			problem(q.w, q.r, http.StatusBadRequest, "invalid_request", "Invalid or missing Idempotency-Key")
			return
		}
		c, ok := body[dto.CheckoutRequest](q)
		if !ok {
			return
		}
		v, e := h.service.CheckoutCart(ctx, a, d.CheckoutCommand{CartID: c.CartID, AddressID: c.AddressID, Key: keys[0]})
		output(h, q, v, e, mapCheckout)
	case "listOrders":
		f := d.OrderFilter{Page: q.page}
		if raw := values.Get("status"); raw != "" {
			s := m.OrderStatus(raw)
			f.Status = &s
		}
		v, e := h.service.ListOrders(ctx, a, f)
		output(h, q, v, e, func(v d.List[d.Order]) dto.OrderPage { return mapPage(v, mapOrder) })
	case "getOrder":
		v, e := h.service.GetOrder(ctx, a, id)
		output(h, q, v, e, mapOrder)
	case "patchOrderStatus":
		c, ok := body[dto.OrderStatusPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchOrderStatus(ctx, a, id, m.OrderStatus(c.Status))
		output(h, q, v, e, mapOrder)
	case "getOrderPaymentLink":
		v, e := h.service.GetOrderPaymentLink(ctx, a, id)
		output(h, q, v, e, func(v d.PaymentLink) dto.PaymentLink {
			return dto.PaymentLink{OrderID: v.OrderID, PaymentURL: v.PaymentURL, ExpiresAt: v.ExpiresAt}
		})
	case "processMockBankCallback":
		c, ok := body[dto.PaymentCallback](q)
		if !ok {
			return
		}
		h.empty(q, h.service.ProcessMockBankCallback(ctx, c.Token))
	case "listProductReviews":
		v, e := h.service.ListProductReviews(ctx, id, q.page)
		output(h, q, v, e, func(v d.List[d.Review]) dto.ReviewPage { return mapPage(v, mapReview) })
	case "getProductReviewEligibility":
		v, e := h.service.GetProductReviewEligibility(ctx, a, id)
		output(h, q, v, e, func(v bool) dto.ReviewEligibility { return dto.ReviewEligibility{CanReview: v} })
	case "createProductReview":
		c, ok := body[dto.ReviewCreate](q)
		if !ok {
			return
		}
		v, e := h.service.CreateProductReview(ctx, a, id, d.ReviewCreate{Rating: int8(c.Rating), Comment: c.Comment})
		output(h, q, v, e, mapReview)
	case "listReviews":
		f := d.ReviewFilter{Page: q.page}
		if raw := values.Get("product_id"); raw != "" {
			i, _ := strconv.ParseInt(raw, 10, 64)
			f.ProductID = &i
		}
		v, e := h.service.ListReviews(ctx, a, f)
		output(h, q, v, e, func(v d.List[d.Review]) dto.ReviewPage { return mapPage(v, mapReview) })
	case "getReview":
		v, e := h.service.GetReview(ctx, a, id)
		output(h, q, v, e, mapReview)
	case "patchReview":
		c, ok := body[dto.ReviewPatch](q)
		if !ok {
			return
		}
		v, e := h.service.PatchReview(ctx, a, id, d.ReviewPatch{Rating: ratingField(c.Rating), Comment: field(c.Comment)})
		output(h, q, v, e, mapReview)
	case "deleteReview":
		h.empty(q, h.service.DeleteReview(ctx, a, id))
	case "getSellerStatistics", "getOrderDynamicsReport", "getCategorySalesReport":
		from, e1 := time.Parse(time.RFC3339, values.Get("date_from"))
		to, e2 := time.Parse(time.RFC3339, values.Get("date_to"))
		if e1 != nil || e2 != nil || !from.Before(to) {
			problem(q.w, q.r, http.StatusBadRequest, "invalid_request", "date_from must precede date_to")
			return
		}
		dates := d.DateRange{From: from, To: to}
		if q.id == "getSellerStatistics" {
			v, e := h.service.GetSellerStatistics(ctx, a, id, dates)
			output(h, q, v, e, mapStats)
			return
		}
		period := m.ReportPeriod(values.Get("period"))
		if period == "" {
			period = m.ReportPeriodDay
		}
		f := d.ReportFilter{Page: q.page, DateRange: dates, Period: period}
		if q.id == "getOrderDynamicsReport" {
			v, e := h.service.GetOrderDynamicsReport(ctx, a, f)
			output(h, q, v, e, func(v d.List[d.DynamicsPoint]) dto.OrderDynamicsPage { return mapPage(v, mapDynamics) })
		} else {
			v, e := h.service.GetCategorySalesReport(ctx, a, f)
			output(h, q, v, e, func(v d.List[d.CategorySales]) dto.CategorySalesPage { return mapPage(v, mapSales) })
		}
	case "getPlatformReport":
		v, e := h.service.GetPlatformReport(ctx, a)
		output(h, q, v, e, mapPlatform)
	}
}
