package v2_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	svc "github.com/beastixq/marketplace/internal/service/v2"
	"golang.org/x/crypto/bcrypt"
)

type domainRepo struct {
	svc.Repository
	user        d.User
	reads       int
	categoryErr error
	products    []d.Product
}

func (r *domainRepo) GetUser(context.Context, int64) (d.User, error)          { r.reads++; return r.user, nil }
func (r *domainRepo) FindUserByEmail(context.Context, string) (d.User, error) { return r.user, nil }
func (r *domainRepo) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}
func (r *domainRepo) LockUser(context.Context, int64) (d.User, error)      { return r.user, nil }
func (r *domainRepo) SaveUser(_ context.Context, u d.User) (d.User, error) { r.user = u; return u, nil }
func (r *domainRepo) GetCategory(context.Context, int64) (d.Category, error) {
	return d.Category{}, r.categoryErr
}
func (r *domainRepo) EnsureCart(context.Context, int64) (d.Cart, error) { return d.Cart{ID: 1}, nil }
func (r *domainRepo) GetCart(context.Context, int64, bool) (d.Cart, error) {
	return d.Cart{ID: 1, Items: []d.CartItem{{ProductID: 1}}}, nil
}
func (r *domainRepo) LockProducts(context.Context, []int64) ([]d.Product, error) {
	return r.products, nil
}

type brokenRevocations struct {
	err     error
	blocked bool
}

func (r brokenRevocations) Contains(context.Context, string) (bool, error) { return r.blocked, r.err }
func (brokenRevocations) Add(context.Context, string, time.Duration) error { return nil }

func TestDomain_NewPasswordASCIIAndByteBounds(t *testing.T) {
	for _, tc := range []struct {
		v    string
		want bool
	}{{strings.Repeat("a", 7), false}, {strings.Repeat("a", 8), true}, {strings.Repeat("a", 72), true}, {strings.Repeat("a", 73), false}, {"пароль123", false}, {"password\n", false}, {"password\x7f", false}, {"        ", true}} {
		if got := svc.NewPasswordValid(tc.v); got != tc.want {
			t.Errorf("password %q valid=%t want%t", tc.v, got, tc.want)
		}
	}
}
func TestDomain_LegacyPasswordLoginAndCurrentPassword(t *testing.T) {
	ctx := context.Background()
	hash, e := bcrypt.GenerateFromPassword([]byte("пароль123"), 4)
	if e != nil {
		t.Fatal(e)
	}
	r := &domainRepo{user: d.User{ID: 1, Role: m.RoleBuyer, PasswordHash: string(hash)}}
	s := svc.New(r, nil, nil, svc.Config{BcryptCost: 4, JWTSecret: "qa"})
	if _, e := s.IssueToken(ctx, "u1@example.test", "пароль123"); e != nil {
		t.Fatalf("legacy login: %v", e)
	}
	if e := s.ChangeCurrentPassword(ctx, svc.Actor{UserID: 1, Role: m.RoleBuyer}, "пароль123", "password1"); e != nil {
		t.Fatalf("legacy current password: %v", e)
	}
	if e := bcrypt.CompareHashAndPassword([]byte(r.user.PasswordHash), []byte("password1")); e != nil {
		t.Fatal("password was not changed")
	}
}
func TestDomain_RevocationFailureDeniesBeforeProfileRead(t *testing.T) {
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("password1"), 4)
	r := &domainRepo{user: d.User{ID: 1, Role: m.RoleBuyer, PasswordHash: string(hash)}}
	down := errors.New("redis unavailable")
	s := svc.New(r, brokenRevocations{err: down}, nil, svc.Config{BcryptCost: 4, JWTSecret: "qa"})
	token, e := s.IssueToken(ctx, "u1@example.test", "password1")
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e := s.Authenticate(ctx, token.AccessToken); !errors.Is(e, down) {
		t.Fatalf("auth=%v", e)
	}
	if r.reads != 0 {
		t.Fatal("protected profile accessed despite blocklist outage")
	}
}
func TestDomain_NullableProfilePatchAndRoleAuthorization(t *testing.T) {
	phone := "1"
	r := &domainRepo{user: d.User{ID: 1, Role: m.RoleBuyer, FullName: "u1", Phone: &phone}}
	s := svc.New(r, nil, nil, svc.Config{})
	a := svc.Actor{UserID: 1, Role: m.RoleBuyer}
	got, e := s.PatchUser(context.Background(), a, 1, d.UserPatch{Phone: d.Field[string]{Set: true, Null: true}})
	if e != nil || got.Phone != nil || got.FullName != "u1" {
		t.Fatalf("result=%+v error=%v", got, e)
	}
	if _, e := s.PatchUser(context.Background(), a, 1, d.UserPatch{Role: d.Field[m.UserRole]{Set: true, Value: m.RoleBuyer}}); !errors.Is(e, svc.ErrForbidden) {
		t.Fatalf("role field=%v", e)
	}
}
func TestDomain_MissingCommandReferencesAreValidation(t *testing.T) {
	ctx := context.Background()
	r := &domainRepo{categoryErr: svc.ErrNotFound}
	s := svc.New(r, nil, nil, svc.Config{})
	parent := int64(1)
	if _, e := s.CreateCategory(ctx, svc.Actor{UserID: 1, Role: m.RoleAdmin}, d.CategoryCreate{Name: "c1", ParentID: &parent}); !errors.Is(e, svc.ErrValidation) {
		t.Fatalf("missing body parent=%v", e)
	}
	buyer := svc.Actor{UserID: 1, Role: m.RoleBuyer}
	if _, e := s.CreateCartItem(ctx, buyer, 1, 1); !errors.Is(e, svc.ErrValidation) {
		t.Fatalf("missing body product=%v", e)
	}
	if _, e := s.PatchCartItem(ctx, buyer, 1, 1); !errors.Is(e, svc.ErrNotFound) {
		t.Fatalf("missing path product=%v", e)
	}
}
