package repository

import (
	"context"
	sq "github.com/Masterminds/squirrel"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/jackc/pgx/v5"
)

func v2ScanUser(row pgx.Row) (d.User, error) {
	var v userRow
	err := row.Scan(&v.ID, &v.Email, &v.PasswordHash, &v.FullName, &v.Phone, &v.Role, &v.CreatedAt, &v.DeletedAt)
	if err != nil {
		return d.User{}, err
	}
	return v.toModel(), nil
}
func (r *V2Repository) GetUser(ctx context.Context, id int64) (d.User, error) {
	return v2One(ctx, r, v2Select("id", "email", "password_hash", "full_name", "phone", "role", "created_at", "deleted_at").From("users").Where(sq.Eq{"id": id}).Where(sq.Eq{"deleted_at": nil}), v2ScanUser)
}
func (r *V2Repository) InsertUser(ctx context.Context, v d.User) (d.User, error) {
	return v2One(ctx, r, v2Insert("users").Columns("email", "password_hash", "full_name", "phone", "role").Values(v.Email, v.PasswordHash, v.FullName, v.Phone, v.Role).Suffix("RETURNING id,email,password_hash,full_name,phone,role,created_at,deleted_at"), v2ScanUser)
}
func (r *V2Repository) SaveUser(ctx context.Context, v d.User) (d.User, error) {
	return v2One(ctx, r, v2Update("users").Set("email", v.Email).Set("password_hash", v.PasswordHash).Set("full_name", v.FullName).Set("phone", v.Phone).Set("role", v.Role).Where(sq.Eq{"id": v.ID, "deleted_at": nil}).Suffix("RETURNING id,email,password_hash,full_name,phone,role,created_at,deleted_at"), v2ScanUser)
}
func (r *V2Repository) DeleteUser(ctx context.Context, id int64) error {
	return r.exec(ctx, v2Update("users").Set("deleted_at", sq.Expr("now()")).Where(sq.Eq{"deleted_at": nil}).Where(sq.Eq{"id": id}))
}

func v2ScanSeller(row pgx.Row) (d.Seller, error) {
	var v sellerRow
	err := row.Scan(&v.ID, &v.UserID, &v.CompanyName, &v.Description, &v.Rating, &v.CreatedAt)
	if err != nil {
		return d.Seller{}, err
	}
	return v.toModel(), nil
}
func (r *V2Repository) GetSeller(ctx context.Context, id int64) (d.Seller, error) {
	return v2One(ctx, r, v2Select("id", "user_id", "company_name", "description", "rating", "created_at").From("sellers").Where(sq.Eq{"id": id}), v2ScanSeller)
}
func (r *V2Repository) InsertSeller(ctx context.Context, v d.Seller) (d.Seller, error) {
	return v2One(ctx, r, v2Insert("sellers").Columns("user_id", "company_name", "description").Values(v.UserID, v.CompanyName, v.Description).Suffix("RETURNING id,user_id,company_name,description,rating,created_at"), v2ScanSeller)
}
func (r *V2Repository) SaveSeller(ctx context.Context, v d.Seller) (d.Seller, error) {
	return v2One(ctx, r, v2Update("sellers").Set("user_id", v.UserID).Set("company_name", v.CompanyName).Set("description", v.Description).Where(sq.Eq{"id": v.ID}).Suffix("RETURNING id,user_id,company_name,description,rating,created_at"), v2ScanSeller)
}
func (r *V2Repository) DeleteSeller(ctx context.Context, id int64) error {
	return r.exec(ctx, v2Delete("sellers").Where(sq.Eq{"id": id}))
}

func v2ScanCategory(row pgx.Row) (d.Category, error) {
	var v categoryRow
	err := row.Scan(&v.ID, &v.ParentID, &v.Name, &v.Description)
	if err != nil {
		return d.Category{}, err
	}
	return v.toModel(), nil
}
func (r *V2Repository) GetCategory(ctx context.Context, id int64) (d.Category, error) {
	return v2One(ctx, r, v2Select("id", "parent_id", "name", "description").From("categories").Where(sq.Eq{"id": id}), v2ScanCategory)
}
func (r *V2Repository) InsertCategory(ctx context.Context, v d.Category) (d.Category, error) {
	return v2One(ctx, r, v2Insert("categories").Columns("parent_id", "name", "description").Values(v.ParentID, v.Name, v.Description).Suffix("RETURNING id,parent_id,name,description"), v2ScanCategory)
}
func (r *V2Repository) SaveCategory(ctx context.Context, v d.Category) (d.Category, error) {
	return v2One(ctx, r, v2Update("categories").Set("parent_id", v.ParentID).Set("name", v.Name).Set("description", v.Description).Where(sq.Eq{"id": v.ID}).Suffix("RETURNING id,parent_id,name,description"), v2ScanCategory)
}
func (r *V2Repository) DeleteCategory(ctx context.Context, id int64) error {
	return r.exec(ctx, v2Delete("categories").Where(sq.Eq{"id": id}))
}

func v2ScanAddress(row pgx.Row) (d.Address, error) {
	var v addressRow
	err := row.Scan(&v.ID, &v.UserID, &v.City, &v.Street, &v.House, &v.ZipCode, &v.IsDefault, &v.CreatedAt)
	if err != nil {
		return d.Address{}, err
	}
	return v.toModel(), nil
}
func (r *V2Repository) GetAddress(ctx context.Context, id int64) (d.Address, error) {
	return v2One(ctx, r, v2Select("id", "user_id", "city", "street", "house", "zip_code", "is_default", "created_at").From("addresses").Where(sq.Eq{"id": id}), v2ScanAddress)
}
func (r *V2Repository) InsertAddress(ctx context.Context, v d.Address) (d.Address, error) {
	return v2One(ctx, r, v2Insert("addresses").Columns("user_id", "city", "street", "house", "zip_code", "is_default").Values(v.UserID, v.City, v.Street, v.House, v.ZipCode, v.IsDefault).Suffix("RETURNING id,user_id,city,street,house,zip_code,is_default,created_at"), v2ScanAddress)
}
func (r *V2Repository) SaveAddress(ctx context.Context, v d.Address) (d.Address, error) {
	return v2One(ctx, r, v2Update("addresses").Set("user_id", v.UserID).Set("city", v.City).Set("street", v.Street).Set("house", v.House).Set("zip_code", v.ZipCode).Set("is_default", v.IsDefault).Where(sq.Eq{"id": v.ID}).Suffix("RETURNING id,user_id,city,street,house,zip_code,is_default,created_at"), v2ScanAddress)
}
func (r *V2Repository) DeleteAddress(ctx context.Context, id int64) error {
	return r.exec(ctx, v2Delete("addresses").Where(sq.Eq{"id": id}))
}

func (r *V2Repository) FindUserByEmail(ctx context.Context, email string) (d.User, error) {
	return v2One(ctx, r, v2Select("id", "email", "password_hash", "full_name", "phone", "role", "created_at", "deleted_at").From("users").Where(sq.Eq{"email": email, "deleted_at": nil}), v2ScanUser)
}
func (r *V2Repository) FindSellerByUser(ctx context.Context, id int64) (d.Seller, error) {
	return v2One(ctx, r, v2Select("id", "user_id", "company_name", "description", "rating", "created_at").From("sellers").Where(sq.Eq{"user_id": id}), v2ScanSeller)
}
func (r *V2Repository) ListUsers(ctx context.Context, f d.UserFilter) (d.List[d.User], error) {
	q := v2Select("id", "email", "password_hash", "full_name", "phone", "role", "created_at", "deleted_at").From("users").Where(sq.Eq{"deleted_at": nil}).OrderBy("id ASC")
	if f.Search != "" {
		q = q.Where(sq.Or{sq.ILike{"email": v2Substring(f.Search)}, sq.ILike{"full_name": v2Substring(f.Search)}})
	}
	if f.Role != nil {
		q = q.Where(sq.Eq{"role": *f.Role})
	}
	return v2List(ctx, r, q, f.Page, v2ScanUser)
}
func (r *V2Repository) ListCategories(ctx context.Context, f d.CategoryFilter) (d.List[d.Category], error) {
	q := v2Select("id", "parent_id", "name", "description").From("categories").OrderBy("id ASC")
	if f.Search != "" {
		q = q.Where(sq.Or{sq.ILike{"name": v2Substring(f.Search)}, sq.ILike{"description": v2Substring(f.Search)}})
	}
	if f.Root {
		q = q.Where(sq.Eq{"parent_id": nil})
	} else if f.ParentID != nil {
		q = q.Where(sq.Eq{"parent_id": *f.ParentID})
	}
	return v2List(ctx, r, q, f.Page, v2ScanCategory)
}
func (r *V2Repository) ListAddresses(ctx context.Context, uid int64, page d.Page) (d.List[d.Address], error) {
	return v2List(ctx, r, v2Select("id", "user_id", "city", "street", "house", "zip_code", "is_default", "created_at").From("addresses").Where(sq.Eq{"user_id": uid}).OrderBy("id ASC"), page, v2ScanAddress)
}

func (r *V2Repository) LockUser(ctx context.Context, id int64) (d.User, error) {
	if err := v2RequireTx(ctx); err != nil {
		return d.User{}, err
	}
	return v2One(ctx, r, v2Select("id", "email", "password_hash", "full_name", "phone", "role", "created_at", "deleted_at").From("users").Where(sq.Eq{"id": id, "deleted_at": nil}).Suffix("FOR UPDATE"), v2ScanUser)
}
