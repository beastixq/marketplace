package web

import (
	"bytes"
	api "github.com/beastixq/marketplace/internal/api/v2"

	"testing"
	"time"

	"github.com/beastixq/marketplace/internal/model"

	"github.com/shopspring/decimal"
)

func TestTemplatesParse(t *testing.T) {
	handler := NewWebHandler(nil, "")
	if len(handler.templates) == 0 {
		t.Fatal("templates: got 0, want parsed templates")
	}
}

func TestProductTemplateRendersCurrentUserReview(t *testing.T) {
	handler := NewWebHandler(nil, "")

	comment := "good"
	review := model.Review{
		ID:        1,
		UserID:    7,
		ProductID: 10,
		Rating:    4,
		Comment:   &comment,
		CreatedAt: time.Now(),
	}
	var out bytes.Buffer
	if err := handler.templates["product"].ExecuteTemplate(&out, "layout", map[string]any{
		"User":              &userInfo{UserID: 7, Role: "buyer", FullName: "Buyer"},
		"Product":           model.Product{ID: 10, SellerID: 20, Name: "Product", Price: decimal.NewFromInt(100), StockQuantity: 1, CreatedAt: time.Now()},
		"Seller":            model.Seller{ID: 20, CompanyName: "Seller"},
		"PriceRange":        "3m",
		"ReviewUserNames":   map[int64]string{7: "Buyer"},
		"Reviews":           []model.Review{review},
		"CurrentUserReview": &review,
	}); err != nil {
		t.Fatalf("render product template: %v", err)
	}
}

func TestProductTemplateRendersAdminCategoryPicker(t *testing.T) {
	handler := NewWebHandler(nil, "")

	selected := model.Category{ID: 1, Name: "Books"}
	option := model.Category{ID: 2, Name: "Electronics"}
	var out bytes.Buffer
	if err := handler.templates["product"].ExecuteTemplate(&out, "layout", map[string]any{
		"User":              &userInfo{UserID: 1, Role: "admin", FullName: "Admin"},
		"Product":           model.Product{ID: 10, SellerID: 20, Name: "Product", Price: decimal.NewFromInt(100), StockQuantity: 1, CreatedAt: time.Now()},
		"Seller":            model.Seller{ID: 20, CompanyName: "Seller"},
		"PriceRange":        "3m",
		"ProductCategories": []model.Category{selected},
		"CategoryPicker": categoryPickerData{
			SearchAction: "/products/10",
			Page:         1,
			Selected:     []model.Category{selected},
			Options:      []model.Category{option},
		},
	}); err != nil {
		t.Fatalf("render product template: %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte("Change Categories")) {
		t.Fatal("admin category picker was not rendered")
	}
}

func TestProductTemplateReviewEligibility(t *testing.T) {
	handler := NewWebHandler(nil, "")
	tCases := []struct {
		name       string
		user       *userInfo
		canReview  bool
		wantForm   bool
		wantNotice bool
	}{
		{name: "guest"},
		{name: "buyer without delivered order", user: &userInfo{UserID: 7, Role: "buyer"}, wantNotice: true},
		{name: "buyer with delivered order", user: &userInfo{UserID: 7, Role: "buyer"}, canReview: true, wantForm: true},
		{name: "seller with eligibility flag", user: &userInfo{UserID: 7, Role: "seller"}, canReview: true},
	}
	for _, tCase := range tCases {
		t.Run(tCase.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := handler.templates["product"].ExecuteTemplate(&out, "layout", map[string]any{
				"User":      tCase.user,
				"Product":   model.Product{ID: 10, SellerID: 20, Name: "Product", Price: decimal.NewFromInt(100)},
				"Seller":    model.Seller{ID: 20, CompanyName: "Seller"},
				"CanReview": tCase.canReview,
			}); err != nil {
				t.Fatalf("render product template: %v", err)
			}
			if got := bytes.Contains(out.Bytes(), []byte(`action="/products/10/review"`)); got != tCase.wantForm {
				t.Fatalf("review form visible = %v, want %v", got, tCase.wantForm)
			}
			if got := bytes.Contains(out.Bytes(), []byte("You can leave a review after your order is delivered.")); got != tCase.wantNotice {
				t.Fatalf("delivery notice visible = %v, want %v", got, tCase.wantNotice)
			}
		})
	}
}

func TestProfileTemplateRendersPasswordForm(t *testing.T) {
	handler := NewWebHandler(nil, "")

	var out bytes.Buffer
	if err := handler.templates["profile"].ExecuteTemplate(&out, "layout", map[string]any{
		"User":    &userInfo{UserID: 7, Role: "buyer", FullName: "Buyer"},
		"Profile": model.User{ID: 7, Email: "buyer@example.com", FullName: "Buyer User", Role: model.RoleBuyer, CreatedAt: time.Now()},
	}); err != nil {
		t.Fatalf("render profile template: %v", err)
	}
	if !bytes.Contains(out.Bytes(), []byte(`action="/profile/password"`)) {
		t.Fatal("password change form was not rendered")
	}
}

func TestCartItemsUseAuthoritativeCurrentAmounts(t *testing.T) {
	items := cartItems([]api.CartItem{{ProductID: 10, Quantity: 2, UnitPrice: "150.00", LineAmount: "300.00"}})
	if len(items) != 1 || !items[0].UnitPrice.Equal(decimal.NewFromInt(150)) || items[0].TotalPrice != "300.00" {
		t.Fatalf("items=%+v", items)
	}
}

func TestCartItemsPreserveDeletionTimestamp(t *testing.T) {
	now := time.Now()
	items := cartItems([]api.CartItem{{ProductID: 10, Quantity: 1, UnitPrice: "150.00", LineAmount: "150.00", DeletedAt: &now}})
	if len(items) != 1 || items[0].DeletedAt == nil || !items[0].DeletedAt.Equal(now) {
		t.Fatalf("items=%+v", items)
	}
}

func TestOrderItemsUseSnapshotPrice(t *testing.T) {
	items := orderItems([]api.OrderItem{{ProductID: 10, Quantity: 2, PriceAtPurchase: "100.00", LineAmount: "200.00"}})
	if len(items) != 1 || !items[0].UnitPrice.Equal(decimal.NewFromInt(100)) || items[0].TotalPrice != "200.00" {
		t.Fatalf("items=%+v", items)
	}
}
