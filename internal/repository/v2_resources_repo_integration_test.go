//go:build integration

package repository_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	s "github.com/beastixq/marketplace/internal/service/v2"
)

func TestV2Repository_UserPersistence_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	source := v2FixtureUser(t, m.RoleBuyer)
	phone := "+79990000001"
	input := d.User{
		Email: strings.Replace(source.Email, "@", ".1@", 1), PasswordHash: "h1",
		FullName: source.FullName + "1", Phone: &phone, Role: m.RoleSeller,
	}
	u, err := r.InsertUser(ctx, input)
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM users WHERE id=$1", u.ID) })
	if u.ID <= 0 || u.CreatedAt.IsZero() || u.Email != input.Email || u.FullName != input.FullName ||
		u.Phone == nil || *u.Phone != phone || u.PasswordHash != input.PasswordHash || u.Role != input.Role {
		t.Fatalf("inserted user = %+v, input = %+v", u, input)
	}

	if _, err := r.InsertUser(ctx, input); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("duplicate email insert error = %v, want conflict", err)
	}

	u.FullName, u.PasswordHash, u.Phone = "u2", "h2", nil
	_, err = r.SaveUser(ctx, u)
	requireRepoOK(t, err)
	got, err := r.FindUserByEmail(ctx, u.Email)
	requireRepoOK(t, err)
	if got.ID != u.ID || got.FullName != u.FullName || got.PasswordHash != u.PasswordHash || got.Phone != nil {
		t.Fatalf("persisted user = %+v, want %+v", got, u)
	}

	conflict := u
	conflict.Email = source.Email
	if _, err := r.SaveUser(ctx, conflict); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("duplicate email update error = %v, want conflict", err)
	}

	f := d.UserFilter{Page: d.Page{Page: 1, Limit: 10}, Search: strings.ToUpper(u.Email), Role: &u.Role}
	list, err := r.ListUsers(ctx, f)
	requireRepoOK(t, err)
	if len(list.Items) != 1 || list.Items[0].ID != u.ID {
		t.Fatalf("filtered users = %+v, want user %d only", list, u.ID)
	}
	f.Role = &source.Role
	list, err = r.ListUsers(ctx, f)
	requireRepoOK(t, err)
	if len(list.Items) != 0 {
		t.Fatalf("users of another role = %+v", list)
	}
	f.Role = &u.Role

	requireRepoOK(t, r.DeleteUser(ctx, u.ID))
	var deleted bool
	requireRepoOK(t, testPool.QueryRow(ctx, "SELECT deleted_at IS NOT NULL FROM users WHERE id=$1", u.ID).Scan(&deleted))
	if !deleted {
		t.Fatal("user was not soft-deleted")
	}
	if _, err := r.GetUser(ctx, u.ID); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("get deleted user error = %v, want not found", err)
	}
	if _, err := r.FindUserByEmail(ctx, u.Email); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("find deleted user error = %v, want not found", err)
	}
	if _, err := r.SaveUser(ctx, u); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("save deleted user error = %v, want not found", err)
	}
	list, err = r.ListUsers(ctx, f)
	requireRepoOK(t, err)
	if len(list.Items) != 0 {
		t.Fatalf("deleted user in list = %+v", list)
	}
}

func TestV2Repository_AddressPersistence_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	owner, other := v2FixtureUser(t, m.RoleBuyer), v2FixtureUser(t, m.RoleBuyer)
	create := func(ownerID int64) d.Address {
		t.Helper()
		a, err := r.InsertAddress(ctx, d.Address{UserID: ownerID, City: "a1", Street: "a2", House: "1", ZipCode: "1"})
		requireRepoOK(t, err)
		t.Cleanup(func() { cleanupExec(t, "DELETE FROM addresses WHERE id=$1", a.ID) })
		return a
	}
	if _, err := r.InsertAddress(ctx, d.Address{UserID: -1}); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("address with missing owner error = %v, want conflict", err)
	}
	a, next := create(owner.ID), create(owner.ID)
	create(other.ID)

	a.City, a.Street, a.House, a.ZipCode, a.IsDefault = "a3", "a4", "2", "2", true
	_, err := r.SaveAddress(ctx, a)
	requireRepoOK(t, err)
	got, err := r.GetAddress(ctx, a.ID)
	requireRepoOK(t, err)
	if got.ID != a.ID || got.UserID != owner.ID || got.CreatedAt.IsZero() || got.City != a.City ||
		got.Street != a.Street || got.House != a.House || got.ZipCode != a.ZipCode || !got.IsDefault {
		t.Fatalf("persisted address = %+v, want %+v", got, a)
	}

	for _, want := range []struct {
		page    int
		id      int64
		hasMore bool
	}{{1, a.ID, true}, {2, next.ID, false}} {
		list, err := r.ListAddresses(ctx, owner.ID, d.Page{Page: want.page, Limit: 1})
		requireRepoOK(t, err)
		if len(list.Items) != 1 || list.Items[0].ID != want.id || list.HasMore != want.hasMore ||
			list.Page != want.page || list.Limit != 1 {
			t.Fatalf("address page %d = %+v, want %+v", want.page, list, want)
		}
	}

	requireRepoOK(t, r.DeleteAddress(ctx, a.ID))
	if _, err := r.GetAddress(ctx, a.ID); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("get removed address error = %v, want not found", err)
	}
	if _, err := r.SaveAddress(ctx, a); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("save removed address error = %v, want not found", err)
	}
}

func TestV2Repository_CategoryPersistence_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	root := v2FixtureCategory(t, nil)
	empty := ""
	c, err := r.InsertCategory(ctx, d.Category{ParentID: &root.ID, Name: root.Name + "-1", Description: &empty})
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM categories WHERE id=$1", c.ID) })
	if c.ID <= 0 || c.ParentID == nil || *c.ParentID != root.ID {
		t.Fatalf("inserted category = %+v", c)
	}
	if _, err := r.InsertCategory(ctx, d.Category{Name: c.Name}); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("duplicate category error = %v, want conflict", err)
	}

	next := v2FixtureCategory(t, &root.ID)
	for _, want := range []struct {
		page int
		ids  []int64
		more bool
	}{
		{page: 1, ids: []int64{c.ID}, more: true},
		{page: 2, ids: []int64{next.ID}},
		{page: 3, ids: []int64{}},
	} {
		children, err := r.ListCategories(ctx, d.CategoryFilter{Page: d.Page{Page: want.page, Limit: 1}, ParentID: &root.ID})
		requireRepoOK(t, err)
		gotIDs := make([]int64, 0, len(children.Items))
		for _, child := range children.Items {
			gotIDs = append(gotIDs, child.ID)
		}
		if !slices.Equal(gotIDs, want.ids) || children.HasMore != want.more {
			t.Fatalf("child categories of %d on page %d = %+v, want %+v", root.ID, want.page, children, want)
		}
	}
	found, err := r.ListCategories(ctx, d.CategoryFilter{Page: d.Page{Page: 1, Limit: 100}, Search: strings.ToUpper(root.Name), Root: true})
	requireRepoOK(t, err)
	if !slices.ContainsFunc(found.Items, func(v d.Category) bool { return v.ID == root.ID }) ||
		slices.ContainsFunc(found.Items, func(v d.Category) bool { return v.ID == c.ID }) {
		t.Fatalf("root search should include %d and exclude %d: %+v", root.ID, c.ID, found)
	}

	c.ParentID, c.Name, c.Description = nil, root.Name+"-2", nil
	_, err = r.SaveCategory(ctx, c)
	requireRepoOK(t, err)
	got, err := r.GetCategory(ctx, c.ID)
	requireRepoOK(t, err)
	if got.Name != c.Name || got.ParentID != nil || got.Description != nil {
		t.Fatalf("updated category = %+v, want %+v", got, c)
	}
	requireRepoOK(t, r.DeleteCategory(ctx, c.ID))
	if _, err := r.GetCategory(ctx, c.ID); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("get removed category error = %v, want not found", err)
	}
	if _, err := r.SaveCategory(ctx, c); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("save removed category error = %v, want not found", err)
	}
}

func TestV2Repository_SellerPersistence_Integration(t *testing.T) {
	ctx, r := newV2RepoFixture(t)
	u := v2FixtureUser(t, m.RoleSeller)
	blank := ""
	seller, err := r.InsertSeller(ctx, d.Seller{UserID: u.ID, CompanyName: "s1", Description: &blank})
	requireRepoOK(t, err)
	t.Cleanup(func() { cleanupExec(t, "DELETE FROM sellers WHERE id=$1", seller.ID) })
	if seller.ID <= 0 || seller.UserID != u.ID || seller.CreatedAt.IsZero() || seller.CompanyName != "s1" ||
		seller.Description == nil || *seller.Description != "" {
		t.Fatalf("inserted seller = %+v", seller)
	}

	if _, err := r.InsertSeller(ctx, d.Seller{UserID: u.ID, CompanyName: "s2"}); !errors.Is(err, s.ErrConflict) {
		t.Fatalf("duplicate seller user error = %v, want conflict", err)
	}

	seller.CompanyName, seller.Description = "s2", nil
	_, err = r.SaveSeller(ctx, seller)
	requireRepoOK(t, err)
	for _, lookup := range []func() (d.Seller, error){
		func() (d.Seller, error) { return r.GetSeller(ctx, seller.ID) },
		func() (d.Seller, error) { return r.FindSellerByUser(ctx, u.ID) },
	} {
		got, err := lookup()
		requireRepoOK(t, err)
		if got.ID != seller.ID || got.UserID != u.ID || got.CompanyName != "s2" || got.Description != nil {
			t.Fatalf("persisted seller = %+v, want %+v", got, seller)
		}
	}
	requireRepoOK(t, r.DeleteSeller(ctx, seller.ID))
	if _, err := r.GetSeller(ctx, seller.ID); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("get removed seller error = %v, want not found", err)
	}
	if _, err := r.FindSellerByUser(ctx, u.ID); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("find removed seller error = %v, want not found", err)
	}
	if _, err := r.SaveSeller(ctx, seller); !errors.Is(err, s.ErrNotFound) {
		t.Fatalf("save removed seller error = %v, want not found", err)
	}
}
