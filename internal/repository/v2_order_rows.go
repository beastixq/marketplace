package repository

import (
	"time"

	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type v2OrderItemRow struct {
	ProductID                   int64
	Name                        string
	Quantity                    int
	PriceAtPurchase, LineAmount decimal.Decimal
}

func v2ScanOrderItem(row pgx.Row) (d.OrderItem, error) {
	var v v2OrderItemRow
	err := row.Scan(&v.ProductID, &v.Name, &v.Quantity, &v.PriceAtPurchase, &v.LineAmount)
	if err != nil {
		return d.OrderItem{}, err
	}
	return d.OrderItem{ProductID: v.ProductID, Name: v.Name, Quantity: v.Quantity, PriceAtPurchase: v.PriceAtPurchase, LineAmount: v.LineAmount}, nil
}

type v2CartRow struct {
	ID, BuyerID int64
	CreatedAt   time.Time
}

func v2ScanCart(row pgx.Row) (d.Cart, error) {
	var v v2CartRow
	err := row.Scan(&v.ID, &v.BuyerID, &v.CreatedAt)
	if err != nil {
		return d.Cart{}, err
	}
	return d.Cart{ID: v.ID, BuyerID: v.BuyerID, CreatedAt: v.CreatedAt}, nil
}

type v2CartItemRow struct {
	ProductID, SellerID   int64
	Name                  string
	Quantity              int
	UnitPrice, LineAmount decimal.Decimal
	DeletedAt             *time.Time
}

func v2ScanCartItem(row pgx.Row) (d.CartItem, error) {
	var v v2CartItemRow
	err := row.Scan(&v.ProductID, &v.SellerID, &v.Name, &v.Quantity, &v.UnitPrice, &v.LineAmount, &v.DeletedAt)
	if err != nil {
		return d.CartItem{}, err
	}
	return d.CartItem{ProductID: v.ProductID, SellerID: v.SellerID, Name: v.Name, Quantity: v.Quantity, UnitPrice: v.UnitPrice, LineAmount: v.LineAmount, DeletedAt: v.DeletedAt}, nil
}
