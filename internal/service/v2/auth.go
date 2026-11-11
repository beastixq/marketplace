package v2

import (
	"context"
	"errors"
	"fmt"
	m "github.com/beastixq/marketplace/internal/model"
	d "github.com/beastixq/marketplace/internal/model/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

func validRole(r m.UserRole) bool {
	return r == m.RoleBuyer || r == m.RoleSeller || r == m.RoleAdmin || r == m.RoleAnalyst
}
func NewPasswordValid(p string) bool {
	if len(p) < 8 || len(p) > 72 {
		return false
	}
	for i := range p {
		if p[i] < 32 || p[i] > 126 {
			return false
		}
	}
	return true
}
func textValid(s string, max int) bool {
	return utf8.RuneCountInString(s) >= 1 && utf8.RuneCountInString(s) <= max
}
func emailValid(s string) bool {
	a, e := mail.ParseAddress(s)
	return e == nil && a.Address == s && len(s) <= 255
}
func nullableValid(s *string, max int) bool { return s == nil || utf8.RuneCountInString(*s) <= max }
func ptr[T any](v T) *T                     { return &v }
func applyNullable[T any](p d.Field[T], v **T) {
	if p.Set {
		if p.Null {
			*v = nil
		} else {
			*v = ptr(p.Value)
		}
	}
}
func page(p d.Page) d.Page {
	if p.Page == 0 {
		p.Page = 1
	}
	if p.Limit == 0 {
		p.Limit = 20
	}
	return p
}
func pageValid(p d.Page) bool { return p.Page >= 1 && p.Limit >= 1 && p.Limit <= 100 }
func require(a Actor, roles ...m.UserRole) error {
	if a.UserID <= 0 {
		return ErrUnauthorized
	}
	if !a.HasRole(roles...) {
		return ErrForbidden
	}
	return nil
}
func owner(a Actor, id int64) error {
	if a.UserID <= 0 {
		return ErrUnauthorized
	}
	if a.UserID != id && !a.IsAdmin() {
		return ErrForbidden
	}
	return nil
}
func publicUser(u d.User) d.User { u.PasswordHash = ""; return u }

func (s *Service) RegisterUser(ctx context.Context, c d.UserRegistration) (d.User, error) {
	if c.Role != m.RoleBuyer && c.Role != m.RoleSeller {
		return d.User{}, ErrValidation
	}
	if !emailValid(c.Email) || !NewPasswordValid(c.Password) || !textValid(c.FullName, 255) || !nullableValid(c.Phone, 30) || (c.Phone != nil && *c.Phone == "") {
		return d.User{}, ErrValidation
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), s.config.BcryptCost)
	if err != nil {
		return d.User{}, fmt.Errorf("hash password: %w", err)
	}
	u, err := s.repo.InsertUser(ctx, d.User{Email: c.Email, PasswordHash: string(hash), FullName: c.FullName, Phone: c.Phone, Role: c.Role})
	return publicUser(u), err
}

type tokenClaims struct {
	jwt.RegisteredClaims
	UserID int64
	Role   string
}

func (s *Service) IssueToken(ctx context.Context, email, password string) (d.Token, error) {
	u, e := s.repo.FindUserByEmail(ctx, email)
	if e != nil {
		if errors.Is(e, ErrNotFound) {
			return d.Token{}, ErrUnauthorized
		}
		return d.Token{}, e
	}
	if u.DeletedAt != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return d.Token{}, ErrUnauthorized
	}
	exp := s.config.Clock.Now().Add(s.config.TokenTTL)
	c := tokenClaims{RegisteredClaims: jwt.RegisteredClaims{ID: uuid.NewString(), ExpiresAt: jwt.NewNumericDate(exp)}, UserID: u.ID, Role: string(u.Role)}
	raw, e := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(s.config.JWTSecret))
	return d.Token{AccessToken: raw, ExpiresAt: exp}, e
}
func (s *Service) Authenticate(ctx context.Context, raw string) (Actor, m.TokenClaims, error) {
	c := new(tokenClaims)
	t, e := jwt.ParseWithClaims(raw, c, func(t *jwt.Token) (any, error) { return []byte(s.config.JWTSecret), nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithTimeFunc(s.config.Clock.Now))
	if e != nil || !t.Valid || c.ExpiresAt == nil || c.UserID <= 0 {
		return Actor{}, m.TokenClaims{}, ErrUnauthorized
	}
	jti, e := uuid.Parse(c.ID)
	if e != nil {
		return Actor{}, m.TokenClaims{}, ErrUnauthorized
	}
	if s.revocations == nil {
		return Actor{}, m.TokenClaims{}, ErrUnauthorized
	}
	blocked, e := s.revocations.Contains(ctx, c.ID)
	if e != nil {
		return Actor{}, m.TokenClaims{}, fmt.Errorf("check revocation: %w", e)
	}
	if blocked {
		return Actor{}, m.TokenClaims{}, ErrUnauthorized
	}
	u, e := s.repo.GetUser(ctx, c.UserID)
	if e != nil {
		if errors.Is(e, ErrNotFound) {
			return Actor{}, m.TokenClaims{}, ErrUnauthorized
		}
		return Actor{}, m.TokenClaims{}, e
	}
	if u.DeletedAt != nil || !validRole(u.Role) {
		return Actor{}, m.TokenClaims{}, ErrUnauthorized
	}
	return Actor{UserID: u.ID, Role: u.Role}, m.TokenClaims{UserID: u.ID, Role: u.Role, Exp: c.ExpiresAt.Time, JTI: jti}, nil
}
func (s *Service) RevokeCurrentToken(ctx context.Context, c m.TokenClaims) error {
	if s.revocations == nil {
		return ErrUnauthorized
	}
	remaining := c.Exp.Sub(s.config.Clock.Now())
	if remaining <= 0 {
		return nil
	}
	return s.revocations.Add(ctx, c.JTI.String(), remaining)
}
func (s *Service) GetCurrentUser(ctx context.Context, a Actor) (d.User, error) {
	return s.GetUser(ctx, a, a.UserID)
}
func (s *Service) GetUser(ctx context.Context, a Actor, id int64) (d.User, error) {
	if e := owner(a, id); e != nil {
		return d.User{}, e
	}
	u, e := s.repo.GetUser(ctx, id)
	return publicUser(u), e
}
func (s *Service) ListUsers(ctx context.Context, a Actor, f d.UserFilter) (d.List[d.User], error) {
	if e := require(a, m.RoleAdmin); e != nil {
		return d.List[d.User]{}, e
	}
	f.Page = page(f.Page)
	if !pageValid(f.Page) {
		return d.List[d.User]{}, ErrValidation
	}
	r, e := s.repo.ListUsers(ctx, f)
	for i := range r.Items {
		r.Items[i] = publicUser(r.Items[i])
	}
	return r, e
}
func (s *Service) PatchUser(ctx context.Context, a Actor, id int64, p d.UserPatch) (out d.User, err error) {
	if e := owner(a, id); e != nil {
		return d.User{}, e
	}
	if p.Role.Set && !a.IsAdmin() {
		return d.User{}, ErrForbidden
	}
	if !p.Email.Set && !p.FullName.Set && !p.Phone.Set && !p.Role.Set {
		return d.User{}, ErrValidation
	}
	if p.Email.Set && (p.Email.Null || !emailValid(p.Email.Value)) || p.FullName.Set && (p.FullName.Null || !textValid(p.FullName.Value, 255)) || p.Phone.Set && !p.Phone.Null && !textValid(p.Phone.Value, 30) || p.Role.Set && (p.Role.Null || !validRole(p.Role.Value)) {
		return d.User{}, ErrValidation
	}
	err = s.repo.WithinTx(ctx, func(ctx context.Context) error {
		u, e := s.repo.LockUser(ctx, id)
		if e != nil {
			return e
		}
		if p.Email.Set {
			u.Email = p.Email.Value
		}
		if p.FullName.Set {
			u.FullName = p.FullName.Value
		}
		applyNullable(p.Phone, &u.Phone)
		if p.Role.Set {
			u.Role = p.Role.Value
		}
		out, e = s.repo.SaveUser(ctx, u)
		return e
	})
	return publicUser(out), err
}
func (s *Service) DeleteUser(ctx context.Context, a Actor, id int64) error {
	if e := owner(a, id); e != nil {
		return e
	}
	return s.repo.DeleteUser(ctx, id)
}
func (s *Service) ChangeCurrentPassword(ctx context.Context, a Actor, current, newPassword string) error {
	if a.UserID <= 0 {
		return ErrUnauthorized
	}
	if !NewPasswordValid(newPassword) {
		return ErrValidation
	}
	return s.repo.WithinTx(ctx, func(ctx context.Context) error {
		u, e := s.repo.LockUser(ctx, a.UserID)
		if e != nil {
			return e
		}
		if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
			return ErrUnauthorized
		}
		hash, e := bcrypt.GenerateFromPassword([]byte(newPassword), s.config.BcryptCost)
		if e != nil {
			return fmt.Errorf("hash new password: %w", e)
		}
		u.PasswordHash = string(hash)
		_, e = s.repo.SaveUser(ctx, u)
		return e
	})
}

// AuthorName preserves current names, including names of soft-deleted authors.
func AuthorName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "Покупатель"
	}
	return name
}
