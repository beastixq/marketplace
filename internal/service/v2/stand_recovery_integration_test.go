//go:build integration

package v2_test

import (
	"os"
	"testing"
	"time"
)

func TestPersistence_StandRecovery_Integration(t *testing.T) {
	f := fresh(t)
	// Re-read through a separate statement: acceptance must interrupt only after
	// the account and its data committed to PostgreSQL, not while arranging it.
	buyer := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	address := must(f.s.GetCurrentAddress(f.ctx, f.buyer, f.address.ID))
	if buyer.ID != f.buyer.UserID || address.ID != f.address.ID {
		t.Fatalf("committed recovery fixture: buyer=%d address=%d", buyer.ID, address.ID)
	}
	if os.Getenv("TEST_FAULT_GATE") != "integration" {
		return
	}
	if err := os.WriteFile("/run/integration-written", []byte("committed"), 0600); err != nil {
		t.Fatal(err)
	}
	<-time.After(180 * time.Second)
	t.Fatal("acceptance did not terminate the integration container in 180 seconds")
}
