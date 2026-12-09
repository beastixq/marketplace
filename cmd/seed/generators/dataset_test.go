package generators

import "testing"

func TestLargeCatalogDataset(t *testing.T) {
	bulk := newDataset("bulk")
	web := newDataset("large-catalog")
	if bulk.counts.Products != 2000 || web.counts.Products != 10000 {
		t.Fatalf("bulk=%d, large-catalog=%d", bulk.counts.Products, web.counts.Products)
	}
	if web.counts.PriceHistory != web.counts.Products*web.historyPerProduct {
		t.Fatal("inconsistent price history count")
	}
	for i := 0; i < web.counts.Products; i++ {
		if seller := web.productSeller(i); seller < 0 || seller >= web.sellers {
			t.Fatalf("product %d has invalid seller %d", i, seller)
		}
	}
	for _, order := range web.orders {
		if order.status == "pending" {
			t.Fatal("expiration worker must not change benchmark fixtures during measurement")
		}
	}
}
