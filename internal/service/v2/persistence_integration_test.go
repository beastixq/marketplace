//go:build integration

package v2_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	payment "github.com/beastixq/marketplace/internal/adapter/payment"
	dto "github.com/beastixq/marketplace/internal/api/v2"
	apiclient "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/beastixq/marketplace/internal/cache"
	legacyhandler "github.com/beastixq/marketplace/internal/handler"
	httpv2 "github.com/beastixq/marketplace/internal/handler/v2"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	repo "github.com/beastixq/marketplace/internal/repository"
	legacy "github.com/beastixq/marketplace/internal/service"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

type controlledClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *controlledClock) Now() time.Time  { c.mu.RLock(); defer c.mu.RUnlock(); return c.now }
func (c *controlledClock) Set(v time.Time) { c.mu.Lock(); defer c.mu.Unlock(); c.now = v }

type fixture struct {
	ctx           context.Context
	pool          *pgxpool.Pool
	repository    *repo.V2Repository
	s             *svc.Service
	cfg           svc.Config
	clock         *controlledClock
	buyer, seller svc.Actor
	address       d.Address
	product       d.ProductView
	category      d.Category
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
func fresh(t *testing.T) *fixture {
	t.Helper()
	dsn := os.Getenv("V2_DATABASE_URL")
	if dsn == "" {
		t.Fatal("set V2_DATABASE_URL to a dedicated migrated integration database")
	}
	ctx := context.Background()
	pool := must(pgxpool.New(ctx, dsn))
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	clock := &controlledClock{now: time.Now().UTC().Truncate(time.Microsecond)}
	r := repo.NewV2Repository(pool, 30*time.Minute)
	cfg := svc.Config{Clock: clock, BcryptCost: 4, JWTSecret: "qa", PaymentTTL: 30 * time.Minute}
	s := svc.New(r, nil, payment.NewMockBankGateway("http://127.0.0.1"), cfg)
	u := must(s.RegisterUser(ctx, d.UserRegistration{Email: uuid.NewString() + "@example.test", Password: "password1", FullName: "u1", Role: m.RoleBuyer}))
	v := must(s.RegisterUser(ctx, d.UserRegistration{Email: uuid.NewString() + "@example.test", Password: "password1", FullName: "s1", Role: m.RoleSeller}))
	f := &fixture{ctx: ctx, pool: pool, repository: r, s: s, cfg: cfg, clock: clock, buyer: svc.Actor{UserID: u.ID, Role: m.RoleBuyer}, seller: svc.Actor{UserID: v.ID, Role: m.RoleSeller}}
	seller := must(s.CreateSellerProfile(ctx, f.seller, d.SellerCreate{CompanyName: "s1"}))
	f.category = must(s.CreateCategory(ctx, svc.Actor{UserID: u.ID, Role: m.RoleAdmin}, d.CategoryCreate{Name: fmt.Sprintf("c%d", u.ID)}))
	f.product = must(s.CreateProduct(ctx, f.seller, d.ProductCreate{Name: "p1", Price: decimal.RequireFromString("3.25"), StockQuantity: 10, CategoryIDs: []int64{f.category.ID}}))
	f.address = must(s.CreateCurrentAddress(ctx, f.buyer, d.AddressCreate{City: "c1", Street: "s1", House: "1", ZipCode: "1", IsDefault: true}))
	t.Cleanup(func() {
		for _, q := range []struct {
			sql string
			id  int64
		}{
			{"DELETE FROM checkout_receipts WHERE buyer_id=$1", u.ID},
			{"DELETE FROM orders WHERE user_id=$1", u.ID},
			{"DELETE FROM products WHERE seller_id=$1", seller.ID},
			{"DELETE FROM sellers WHERE id=$1", seller.ID},
			{"DELETE FROM categories WHERE id=$1", f.category.ID},
			{"DELETE FROM users WHERE id=$1", u.ID}, {"DELETE FROM users WHERE id=$1", v.ID},
		} {
			if _, e := pool.Exec(ctx, q.sql, q.id); e != nil {
				t.Errorf("fixture cleanup: %v", e)
			}
		}
	})
	return f
}
func (f *fixture) command(t *testing.T, q int) d.CheckoutCommand {
	t.Helper()
	must(f.s.CreateCartItem(f.ctx, f.buyer, f.product.Product.ID, q))
	cart := must(f.s.GetCurrentCart(f.ctx, f.buyer))
	return d.CheckoutCommand{CartID: cart.ID, AddressID: f.address.ID, Key: uuid.NewString()}
}
func (f *fixture) service(r svc.Repository, cache svc.ReceiptCache) *svc.Service {
	cfg := f.cfg
	cfg.ReceiptCache = cache
	return svc.New(r, nil, payment.NewMockBankGateway("http://127.0.0.1"), cfg)
}
func token(order d.Order, amount decimal.Decimal) string {
	raw, _ := json.Marshal(map[string]any{"order_id": order.ID, "amount": amount.StringFixed(2), "success": true})
	return base64.URLEncoding.EncodeToString(raw)
}

type barrierSave struct {
	svc.Repository
	arrived chan struct{}
	release chan struct{}
}

func (r barrierSave) SaveProduct(ctx context.Context, p d.Product, rev int64) (d.Product, error) {
	r.arrived <- struct{}{}
	<-r.release
	return r.Repository.SaveProduct(ctx, p, rev)
}
func TestPersistence_ProductCAS_Integration(t *testing.T) {
	f := fresh(t)
	r := barrierSave{Repository: f.repository, arrived: make(chan struct{}, 2), release: make(chan struct{})}
	s := f.service(r, nil)
	done := make(chan error, 2)
	for range 2 {
		go func() {
			_, e := s.PatchProduct(f.ctx, f.seller, f.product.Product.ID, d.ProductPrecondition{Tags: []string{f.product.ETag}}, d.ProductPatch{Name: d.Field[string]{Set: true, Value: "p2"}})
			done <- e
		}()
	}
	<-r.arrived
	<-r.arrived
	close(r.release)
	var successes, stale int
	for range 2 {
		e := <-done
		if e == nil {
			successes++
		} else if errors.Is(e, svc.ErrStaleProduct) {
			stale++
		} else {
			t.Fatal(e)
		}
	}
	if successes != 1 || stale != 1 {
		t.Fatalf("success=%d stale=%d", successes, stale)
	}
	current := must(f.s.GetProduct(f.ctx, f.seller, f.product.Product.ID))
	name := "p3"
	must(repo.NewProductRepo(f.pool).UpdateProduct(f.ctx, f.product.Product.ID, m.ProductUpdate{Name: &name}))
	_, e := f.s.PatchProduct(f.ctx, f.seller, f.product.Product.ID, d.ProductPrecondition{Tags: []string{current.ETag}}, d.ProductPatch{Name: d.Field[string]{Set: true, Value: "p4"}})
	if !errors.Is(e, svc.ErrStaleProduct) {
		t.Fatalf("legacy update did not stale ETag: %v", e)
	}
}

type holdProducts struct {
	svc.Repository
	entered chan struct{}
	release chan struct{}
}

func (r holdProducts) LockProducts(ctx context.Context, ids []int64) ([]d.Product, error) {
	v, e := r.Repository.LockProducts(ctx, ids)
	close(r.entered)
	<-r.release
	return v, e
}
func TestPersistence_CheckoutGuardReplayAndRetention_Integration(t *testing.T) {
	f := fresh(t)
	command := f.command(t, 2)
	r := holdProducts{Repository: f.repository, entered: make(chan struct{}), release: make(chan struct{})}
	s := f.service(r, nil)
	done := make(chan error, 1)
	go func() { _, e := s.CheckoutCart(f.ctx, f.buyer, command); done <- e }()
	<-r.entered
	_, err := f.s.CheckoutCart(f.ctx, f.buyer, command)
	if !errors.Is(err, svc.ErrCheckoutInProgress) {
		t.Errorf("concurrent key=%v", err)
	}
	close(r.release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	replay := must(f.s.CheckoutCart(f.ctx, f.buyer, command))
	if !replay.Replayed || len(replay.Orders) != 1 {
		t.Fatalf("replay=%+v", replay)
	}
	o := replay.Orders[0]
	must(f.s.PatchOrderStatus(f.ctx, f.buyer, o.ID, m.StatusCancelled))
	immutable := must(f.s.CheckoutCart(f.ctx, f.buyer, command))
	if immutable.Orders[0].Status != m.StatusPending {
		t.Fatal("receipt mutated after transition")
	}
	altered := command
	altered.AddressID++
	_, err = f.s.CheckoutCart(f.ctx, f.buyer, altered)
	if !errors.Is(err, svc.ErrKeyMismatch) {
		t.Fatalf("reused key=%v", err)
	}
	f.clock.Set(f.clock.Now().Add(24*time.Hour - time.Microsecond))
	if !must(f.s.CheckoutCart(f.ctx, f.buyer, command)).Replayed {
		t.Fatal("receipt expired early")
	}
	f.clock.Set(f.clock.Now().Add(time.Microsecond))
	_, err = f.s.CheckoutCart(f.ctx, f.buyer, command)
	if err == nil {
		t.Fatal("receipt retained beyond24h")
	}
	product := must(f.repository.GetProduct(f.ctx, f.product.Product.ID))
	if product.ReservedQuantity != 0 || product.StockQuantity != 10 {
		t.Fatalf("inventory=%+v", product)
	}
}

type failedReceipt struct{ svc.Repository }

func (failedReceipt) InsertReceipt(context.Context, d.Receipt) error {
	return errors.New("receipt commit fault")
}

type unavailableCache struct{}

func (unavailableCache) Get(context.Context, int64, string) (d.Receipt, error) {
	return d.Receipt{}, errors.New("cache unavailable")
}
func (unavailableCache) Put(context.Context, d.Receipt, time.Duration) error {
	return errors.New("cache unavailable")
}
func TestPersistence_CheckoutRollbackAndLostResponse_Integration(t *testing.T) {
	f := fresh(t)
	command := f.command(t, 2)
	out, err := f.service(failedReceipt{f.repository}, nil).CheckoutCart(f.ctx, f.buyer, command)
	if err == nil {
		t.Fatal("injected receipt fault succeeded")
	}
	if out.Orders != nil || out.Replayed {
		t.Fatal("failed checkout returned a result")
	}
	cart := must(f.s.GetCurrentCart(f.ctx, f.buyer))
	if cart.ID != command.CartID || len(cart.Items) != 1 {
		t.Fatal("draft lost on rollback")
	}
	product := must(f.repository.GetProduct(f.ctx, f.product.Product.ID))
	if product.ReservedQuantity != 0 {
		t.Fatal("reservation survived rollback")
	}
	// Discard the first successful result, then recover it from authoritative PG.
	if _, e := f.service(f.repository, unavailableCache{}).CheckoutCart(f.ctx, f.buyer, command); e != nil {
		t.Fatal(e)
	}
	replay := must(f.s.CheckoutCart(f.ctx, f.buyer, command))
	if !replay.Replayed || len(replay.Orders) != 1 {
		t.Fatal("lost response recovery failed")
	}
	product = must(f.repository.GetProduct(f.ctx, f.product.Product.ID))
	if product.ReservedQuantity != 2 {
		t.Fatal("replay reserved inventory twice")
	}
}

func TestPersistence_MoneySnapshotAndCheckoutDeadline_Integration(t *testing.T) {
	f := fresh(t)
	f.product = must(f.s.PatchProduct(f.ctx, f.seller, f.product.Product.ID, d.ProductPrecondition{Tags: []string{f.product.ETag}}, d.ProductPatch{Price: d.Field[decimal.Decimal]{Set: true, Value: decimal.RequireFromString("9999999999.99")}, StockQuantity: d.Field[int]{Set: true, Value: 2147483647}}))
	cmd := f.command(t, 2147483647)
	if _, e := f.pool.Exec(f.ctx, "UPDATE orders SET created_at=$1 WHERE id=$2", f.clock.Now().Add(-48*time.Hour), cmd.CartID); e != nil {
		t.Fatal(e)
	}
	result := must(f.s.CheckoutCart(f.ctx, f.buyer, cmd))
	o := result.Orders[0]
	if got := o.TotalAmount.StringFixed(2); got != "21474836469978525163.53" {
		t.Fatalf("total=%s", got)
	}
	if !o.PaymentExpiresAt.Equal(f.clock.Now().Add(30*time.Minute)) || o.CheckedOutAt == nil || !o.CheckedOutAt.Equal(f.clock.Now()) {
		t.Fatalf("deadline=%v checkout=%v", o.PaymentExpiresAt, o.CheckedOutAt)
	}
	must(f.s.PatchCurrentAddress(f.ctx, f.buyer, f.address.ID, d.AddressPatch{Street: d.Field[string]{Set: true, Value: "s2"}}))
	after := must(f.s.GetOrder(f.ctx, f.buyer, o.ID))
	if after.Address.Street != "s1" {
		t.Fatal("address snapshot changed")
	}
	if _, e := f.pool.Exec(f.ctx, "UPDATE orders SET snapshot_street='s3' WHERE id=$1", o.ID); e == nil {
		t.Fatal("DB allowed snapshot mutation")
	}
}

func TestPersistence_PaymentExpiryRaceAndStockOnce_Integration(t *testing.T) {
	f := fresh(t)
	cmd := f.command(t, 2)
	o := must(f.s.CheckoutCart(f.ctx, f.buyer, cmd)).Orders[0]
	f.clock.Set(o.PaymentExpiresAt)
	if _, e := f.s.GetOrderPaymentLink(f.ctx, f.buyer, o.ID); !errors.Is(e, svc.ErrPaymentExpired) {
		t.Fatalf("deadline link=%v", e)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	go func() { <-start; done <- f.s.ExpireOrders(f.ctx) }()
	go func() { <-start; done <- f.s.ProcessMockBankCallback(f.ctx, token(o, o.TotalAmount)) }()
	close(start)
	for range 2 {
		if e := <-done; e != nil && !errors.Is(e, svc.ErrPaymentExpired) {
			t.Fatal(e)
		}
	}
	if e := f.s.ExpireOrders(f.ctx); e != nil {
		t.Fatal(e)
	}
	if e := f.s.ProcessMockBankCallback(f.ctx, token(o, o.TotalAmount)); e != nil {
		t.Fatal(e)
	}
	after := must(f.s.GetOrder(f.ctx, f.buyer, o.ID))
	p := must(f.repository.GetProduct(f.ctx, f.product.Product.ID))
	if after.Status != m.StatusCancelled || p.StockQuantity != 10 || p.ReservedQuantity != 0 {
		t.Fatalf("order=%s stock=%d reserve=%d", after.Status, p.StockQuantity, p.ReservedQuantity)
	}
}

func TestPersistence_ConcurrentShippingConsumesStockOnce_Integration(t *testing.T) {
	f := fresh(t)
	o := must(f.s.CheckoutCart(f.ctx, f.buyer, f.command(t, 2))).Orders[0]
	if e := f.s.ProcessMockBankCallback(f.ctx, token(o, o.TotalAmount)); e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	done := make(chan error, 2)
	for range 2 {
		go func() { <-start; _, e := f.s.PatchOrderStatus(f.ctx, f.seller, o.ID, m.StatusShipped); done <- e }()
	}
	close(start)
	success := 0
	for range 2 {
		e := <-done
		if e == nil {
			success++
		} else if !errors.Is(e, svc.ErrInvalidTransition) {
			t.Fatal(e)
		}
	}
	p := must(f.repository.GetProduct(f.ctx, f.product.Product.ID))
	if success != 1 || p.StockQuantity != 8 || p.ReservedQuantity != 0 {
		t.Fatalf("success=%d stock=%d reserve=%d", success, p.StockQuantity, p.ReservedQuantity)
	}
}

func TestPersistence_RedisRevocationAndLiveRole_Integration(t *testing.T) {
	f := fresh(t)
	address := os.Getenv("V2_REDIS_ADDR")
	if address == "" {
		t.Fatal("set V2_REDIS_ADDR for real Redis checks")
	}
	r := redis.NewClient(&redis.Options{Addr: address})
	t.Cleanup(func() { r.Close() })
	if e := r.Ping(f.ctx).Err(); e != nil {
		t.Fatal(e)
	}
	s := svc.New(f.repository, cache.NewV2TokenBlocklist(r, time.Second), payment.NewMockBankGateway("http://127.0.0.1"), f.cfg)
	u := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	tok := must(s.IssueToken(f.ctx, u.Email, "password1"))
	if _, e := f.pool.Exec(f.ctx, "UPDATE users SET role='analyst' WHERE id=$1", u.ID); e != nil {
		t.Fatal(e)
	}
	actor, claims, e := s.Authenticate(f.ctx, tok.AccessToken)
	if e != nil || actor.Role != m.RoleAnalyst {
		t.Fatalf("live role=%s error=%v", actor.Role, e)
	}
	if e := s.RevokeCurrentToken(f.ctx, claims); e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.Authenticate(f.ctx, tok.AccessToken); !errors.Is(e, svc.ErrUnauthorized) {
		t.Fatalf("revoked auth=%v", e)
	}
	if ttl := r.TTL(f.ctx, "v2:revoked:"+claims.JTI.String()).Val(); ttl <= 0 || ttl > 24*time.Hour {
		t.Fatalf("blocklist TTL=%v", ttl)
	}
}

func TestPersistence_ProductCacheAuthoritativeRevisionAndVisibility_Integration(t *testing.T) {
	f := fresh(t)
	address := os.Getenv("V2_REDIS_ADDR")
	if address == "" {
		t.Fatal("V2_REDIS_ADDR is required")
	}
	rc := redis.NewClient(&redis.Options{Addr: address})
	t.Cleanup(func() { rc.Close() })
	cfg := f.cfg
	cfg.ProductMetadata = f.repository
	cfg.ProductCache = cache.NewV2ProductCache(rc, "qa-"+uuid.NewString(), time.Second)
	s := svc.New(f.repository, nil, payment.NewMockBankGateway("http://127.0.0.1"), cfg)
	read := func(a svc.Actor) d.ProductView { return must(s.GetProduct(f.ctx, a, f.product.Product.ID)) }
	if !read(f.seller).Managed || read(f.buyer).Managed {
		t.Fatal("cached aggregate leaked managed representation")
	}
	name := "p2"
	must(repo.NewProductRepo(f.pool).UpdateProduct(f.ctx, f.product.Product.ID, m.ProductUpdate{Name: &name}))
	if read(f.buyer).Product.Name != "p2" {
		t.Fatal("warm cache ignored v1 mutation")
	}
	command := f.command(t, 2)
	o := must(f.s.CheckoutCart(f.ctx, f.buyer, command)).Orders[0]
	if read(f.buyer).Product.AvailableQuantity() != 8 {
		t.Fatal("warm cache ignored reservation")
	}
	if err := f.s.ProcessMockBankCallback(f.ctx, token(o, o.TotalAmount)); err != nil {
		t.Fatal(err)
	}
	must(f.s.PatchOrderStatus(f.ctx, f.seller, o.ID, m.StatusShipped))
	must(f.s.PatchOrderStatus(f.ctx, f.seller, o.ID, m.StatusDelivered))
	must(f.s.CreateProductReview(f.ctx, f.buyer, f.product.Product.ID, d.ReviewCreate{Rating: 5}))
	if p := read(f.buyer).Product; p.Rating == nil || *p.Rating != 5 {
		t.Fatalf("warm cache ignored rating: %+v", p)
	}
	if err := f.s.DeleteCategory(f.ctx, svc.Actor{UserID: f.buyer.UserID, Role: m.RoleAdmin}, f.category.ID); err != nil {
		t.Fatal(err)
	}
	if ids := read(f.buyer).Product.CategoryIDs; len(ids) != 0 {
		t.Fatalf("warm cache ignored category cascade: %v", ids)
	}
	// Cache outage must still return current PG state.
	rc.Close()
	name = "p3"
	must(repo.NewProductRepo(f.pool).UpdateProduct(f.ctx, f.product.Product.ID, m.ProductUpdate{Name: &name}))
	if read(f.buyer).Product.Name != "p3" {
		t.Fatal("cache failure did not fall back to PG")
	}
	if _, err := f.pool.Exec(f.ctx, "UPDATE products SET deleted_at=now() WHERE id=$1", f.product.Product.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetProduct(f.ctx, f.buyer, f.product.Product.ID); !errors.Is(err, svc.ErrNotFound) {
		t.Fatalf("deleted warm product=%v", err)
	}
}

type userLockBarrier struct {
	svc.Repository
	started chan struct{}
	locked  chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *userLockBarrier) LockUser(ctx context.Context, id int64) (d.User, error) {
	r.started <- struct{}{}
	u, e := r.Repository.LockUser(ctx, id)
	r.once.Do(func() { close(r.locked); <-r.release })
	return u, e
}
func TestPersistence_ProfileAndPasswordDoNotLoseUpdates_Integration(t *testing.T) {
	f := fresh(t)
	r := &userLockBarrier{Repository: f.repository, started: make(chan struct{}, 2), locked: make(chan struct{}), release: make(chan struct{})}
	s := f.service(r, nil)
	done := make(chan error, 2)
	go func() { done <- s.ChangeCurrentPassword(f.ctx, f.buyer, "password1", "password2") }()
	<-r.started
	<-r.locked
	go func() {
		_, e := s.PatchUser(f.ctx, f.buyer, f.buyer.UserID, d.UserPatch{FullName: d.Field[string]{Set: true, Value: "u2"}})
		done <- e
	}()
	<-r.started
	close(r.release)
	for range 2 {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	user := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	if user.FullName != "u2" {
		t.Fatal("profile update lost")
	}
	if _, e := f.s.IssueToken(f.ctx, user.Email, "password2"); e != nil {
		t.Fatalf("password update lost: %v", e)
	}
	if _, e := f.s.IssueToken(f.ctx, user.Email, "password1"); !errors.Is(e, svc.ErrUnauthorized) {
		t.Fatalf("old password still accepted: %v", e)
	}
}

func TestPersistence_LegacyTTLAndNumericOverflowRemain_Integration(t *testing.T) {
	f := fresh(t)
	legacyRepo := repo.NewOrderRepo(f.pool)
	sellerID := f.product.Product.SellerID
	id := must(legacyRepo.CreateOrder(f.ctx, m.OrderCreate{UserID: f.buyer.UserID, SellerID: &sellerID, AddressID: &f.address.ID, Status: m.StatusPending, TotalAmount: decimal.RequireFromString("3.25")}))
	old := f.clock.Now().Add(-2 * time.Hour)
	if _, e := f.pool.Exec(f.ctx, "UPDATE orders SET created_at=$1 WHERE id=$2", old, id); e != nil {
		t.Fatal(e)
	}
	modern := must(f.s.CheckoutCart(f.ctx, f.buyer, f.command(t, 1))).Orders[0]
	oldRead := must(f.s.GetOrder(f.ctx, f.buyer, id))
	if oldRead.CheckedOutAt != nil || !oldRead.PaymentExpiresAt.Equal(old.Add(30*time.Minute)) {
		t.Fatalf("legacy read deadline=%v checked=%v", oldRead.PaymentExpiresAt, oldRead.CheckedOutAt)
	}
	legacyPayment := legacy.NewPaymentService(legacyRepo, payment.NewMockBankGateway("http://127.0.0.1"), 30*time.Minute)
	legacyPayment.Clock = f.clock
	if _, _, e := legacyPayment.GetOrderPaymentURL(f.ctx, f.buyer, id); !errors.Is(e, legacy.ErrPaymentExpired) {
		t.Fatalf("legacy TTL=%v", e)
	}
	if e := f.s.ExpireOrders(f.ctx); e != nil {
		t.Fatal(e)
	}
	if got := must(legacyRepo.GetOrderByID(f.ctx, id)); got.Status != m.StatusPending {
		t.Fatal("modern worker cancelled legacy policy")
	}
	expired := must(legacyRepo.GetExpiredPendingOrders(f.ctx, f.clock.Now()))
	found := false
	for _, o := range expired {
		if o.ID == id {
			found = true
		}
		if o.ID == modern.ID {
			t.Fatal("legacy worker selected v2 policy")
		}
	}
	if !found {
		t.Fatal("legacy worker missed legacy pending")
	}
	huge := decimal.RequireFromString("10000000000.00")
	if _, e := legacyRepo.UpdateOrder(f.ctx, id, m.OrderUpdate{TotalAmount: &huge}); e == nil {
		t.Fatal("legacy numeric overflow was silently fixed")
	}
}

func TestPersistence_ReceiptDatabaseRoles_Integration(t *testing.T) {
	f := fresh(t)
	tx := must(f.pool.Begin(f.ctx))
	defer tx.Rollback(f.ctx)
	if _, e := tx.Exec(f.ctx, "SET LOCAL ROLE marketplace_analyst"); e != nil {
		t.Fatal(e)
	}
	if _, e := tx.Exec(f.ctx, "SELECT buyer_id FROM checkout_receipts LIMIT 1"); e != nil {
		t.Fatalf("analyst receipt read: %v", e)
	}
	if _, e := tx.Exec(f.ctx, "DELETE FROM checkout_receipts WHERE buyer_id=$1", f.buyer.UserID); e == nil {
		t.Fatal("analyst can mutate receipts")
	}
	if e := tx.Rollback(f.ctx); e != nil {
		t.Fatal(e)
	}
	tx = must(f.pool.Begin(f.ctx))
	defer tx.Rollback(f.ctx)
	if _, e := tx.Exec(f.ctx, "SET LOCAL ROLE marketplace_admin"); e != nil {
		t.Fatal(e)
	}
	if _, e := tx.Exec(f.ctx, "DELETE FROM checkout_receipts WHERE buyer_id=$1", f.buyer.UserID); e != nil {
		t.Fatalf("admin receipt delete: %v", e)
	}
}

func TestPersistence_MultiSellerCheckoutAtomicSplit_Integration(t *testing.T) {
	f := fresh(t)
	u := must(f.s.RegisterUser(f.ctx, d.UserRegistration{Email: uuid.NewString() + "@example.test", Password: "password1", FullName: "s2", Role: m.RoleSeller}))
	a := svc.Actor{UserID: u.ID, Role: m.RoleSeller}
	seller := must(f.s.CreateSellerProfile(f.ctx, a, d.SellerCreate{CompanyName: "s2"}))
	p := must(f.s.CreateProduct(f.ctx, a, d.ProductCreate{Name: "p2", Price: decimal.RequireFromString("2.00"), StockQuantity: 10, CategoryIDs: []int64{f.category.ID}}))
	t.Cleanup(func() {
		for _, q := range []struct {
			query string
			id    int64
		}{{"DELETE FROM orders WHERE user_id=$1", f.buyer.UserID}, {"DELETE FROM products WHERE id=$1", p.Product.ID}, {"DELETE FROM sellers WHERE id=$1", seller.ID}, {"DELETE FROM users WHERE id=$1", u.ID}} {
			if _, e := f.pool.Exec(f.ctx, q.query, q.id); e != nil {
				t.Errorf("fixture cleanup: %v", e)
			}
		}
	})
	command := f.command(t, 2)
	must(f.s.CreateCartItem(f.ctx, f.buyer, p.Product.ID, 1))
	if _, e := f.service(failedReceipt{f.repository}, nil).CheckoutCart(f.ctx, f.buyer, command); e == nil {
		t.Fatal("receipt failure should roll back all sellers")
	}
	for _, id := range []int64{f.product.Product.ID, p.Product.ID} {
		product := must(f.repository.GetProduct(f.ctx, id))
		if product.ReservedQuantity != 0 {
			t.Fatal("partial multi-seller reservation survived rollback")
		}
	}
	cart := must(f.s.GetCurrentCart(f.ctx, f.buyer))
	if len(cart.Items) != 2 {
		t.Fatal("rollback consumed draft items")
	}
	result := must(f.s.CheckoutCart(f.ctx, f.buyer, command))
	if len(result.Orders) != 2 || *result.Orders[0].SellerID >= *result.Orders[1].SellerID {
		t.Fatalf("orders=%+v", result.Orders)
	}
	for _, o := range result.Orders {
		if len(o.Items) != 1 || o.Address.Street != "s1" || o.CheckedOutAt == nil {
			t.Fatalf("split order=%+v", o)
		}
	}
	if _, e := f.s.GetCurrentCart(f.ctx, f.buyer); !errors.Is(e, svc.ErrCartNotFound) {
		t.Fatalf("multi-seller draft not consumed: %v", e)
	}
}

func TestPersistence_ProfilePatchDoesNotRestoreDemotedRole_Integration(t *testing.T) {
	f := fresh(t)
	r := &userLockBarrier{Repository: f.repository, started: make(chan struct{}, 2), locked: make(chan struct{}), release: make(chan struct{})}
	s := f.service(r, nil)
	done := make(chan error, 2)
	go func() {
		_, e := s.PatchUser(f.ctx, svc.Actor{UserID: f.seller.UserID, Role: m.RoleAdmin}, f.buyer.UserID, d.UserPatch{Role: d.Field[m.UserRole]{Set: true, Value: m.RoleAnalyst}})
		done <- e
	}()
	<-r.started
	<-r.locked
	go func() {
		_, e := s.PatchUser(f.ctx, f.buyer, f.buyer.UserID, d.UserPatch{FullName: d.Field[string]{Set: true, Value: "u2"}})
		done <- e
	}()
	<-r.started
	close(r.release)
	for range 2 {
		if e := <-done; e != nil {
			t.Fatal(e)
		}
	}
	user := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	if user.FullName != "u2" || user.Role != m.RoleAnalyst {
		t.Fatalf("concurrent profile overwrote role: %+v", user)
	}
}

func TestPersistence_PaymentHTTPDeadlineAndCrossVersionErrors_Integration(t *testing.T) {
	f := fresh(t)
	address := os.Getenv("V2_REDIS_ADDR")
	if address == "" {
		t.Fatal("V2_REDIS_ADDR is required")
	}
	rc := redis.NewClient(&redis.Options{Addr: address})
	t.Cleanup(func() { rc.Close() })
	legacyPayment := legacy.NewPaymentService(repo.NewOrderRepo(f.pool), payment.NewMockBankGateway("http://127.0.0.1"), 30*time.Minute)
	legacyPayment.Clock = f.clock
	cfg := f.cfg
	cfg.LegacyPayments = legacyPayment
	s := svc.New(f.repository, cache.NewV2TokenBlocklist(rc, time.Second), payment.NewMockBankGateway("http://127.0.0.1"), cfg)
	router, routerErr := httpv2.NewRouter(s, nil)
	if routerErr != nil {
		t.Fatal(routerErr)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	user := must(f.repository.GetUser(f.ctx, f.buyer.UserID))
	jwt := must(s.IssueToken(f.ctx, user.Email, "password1"))
	c := apiclient.New(server.URL, nil).WithToken(jwt.AccessToken)
	o := must(f.s.CheckoutCart(f.ctx, f.buyer, f.command(t, 2))).Orders[0]
	status := func(err error, want int) {
		t.Helper()
		var problem *apiclient.Error
		if !errors.As(err, &problem) || problem.Status != want {
			t.Fatalf("error=%v, wantHTTP%d", err, want)
		}
	}
	status(c.ProcessMockBankCallback(f.ctx, dto.PaymentCallback{Token: "a"}), 400)
	status(c.ProcessMockBankCallback(f.ctx, dto.PaymentCallback{Token: token(o, o.TotalAmount.Add(decimal.RequireFromString("0.01")))}), 422)
	raw, _ := json.Marshal(map[string]any{"order_id": o.ID, "amount": o.TotalAmount.StringFixed(2), "success": false})
	status(c.ProcessMockBankCallback(f.ctx, dto.PaymentCallback{Token: base64.URLEncoding.EncodeToString(raw)}), 422)
	f.clock.Set(o.PaymentExpiresAt)
	_, err := c.GetOrderPaymentLink(f.ctx, o.ID)
	status(err, 410)
	status(c.ProcessMockBankCallback(f.ctx, dto.PaymentCallback{Token: token(o, o.TotalAmount)}), 410)
	// The v1 URL routes a v2-origin order through the same persisted deadline.
	legacyCallback := legacyhandler.NewPaymentHandlerWithCallback(legacyPayment, svc.PaymentDispatcher{Modern: s, Legacy: legacyPayment})
	callbackJSON, _ := json.Marshal(dto.PaymentCallback{Token: token(o, o.TotalAmount)})
	response := httptest.NewRecorder()
	legacyCallback.MockBankCallback(response, httptest.NewRequest("POST", "/api/v1/payments/callback/mock-bank", bytes.NewReader(callbackJSON)))
	if response.Code != 410 {
		t.Fatalf("v1 URL modern deadline status=%d body=%s", response.Code, response.Body)
	}
	sellerID := f.product.Product.SellerID
	legacyID := must(repo.NewOrderRepo(f.pool).CreateOrder(f.ctx, m.OrderCreate{UserID: f.buyer.UserID, SellerID: &sellerID, AddressID: &f.address.ID, Status: m.StatusPending, TotalAmount: decimal.RequireFromString("3.25")}))
	if _, err := f.pool.Exec(f.ctx, "UPDATE orders SET created_at=$1 WHERE id=$2", f.clock.Now().Add(-2*time.Hour), legacyID); err != nil {
		t.Fatal(err)
	}
	legacyOrder := must(f.s.GetOrder(f.ctx, f.buyer, legacyID))
	// The v2 URL translates legacy payment errors into the canonical v2 status.
	status(c.ProcessMockBankCallback(f.ctx, dto.PaymentCallback{Token: token(legacyOrder, legacyOrder.TotalAmount)}), 410)
}
