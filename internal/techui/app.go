package techui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	api "github.com/beastixq/marketplace/internal/api/v2"
	client "github.com/beastixq/marketplace/internal/apiclient/v2"
	"github.com/google/uuid"
)

// App owns a console session. Authorization and role decisions remain in the API.
type App struct {
	client       *client.Client
	session      *client.Client
	user         *api.User
	in           *bufio.Reader
	out          io.Writer
	logger       *slog.Logger
	checkoutKey  string
	checkoutBody api.CheckoutRequest
}

func New(c *client.Client, in io.Reader, out io.Writer, logger *slog.Logger) *App {
	if logger == nil {
		logger = slog.Default()
	}
	return &App{client: c, session: c, in: bufio.NewReader(in), out: out, logger: logger}
}

type action struct {
	label string
	run   func(context.Context) error
}

func (a *App) Run(ctx context.Context) error {
	a.println("Marketplace technological UI — API v2")
	a.println("For PATCH: empty input keeps a field; null clears a nullable field. Arrays use JSON, money uses decimal strings.")
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if a.user == nil {
			err := a.menu(ctx, "Guest", []action{{"Register", a.register}, {"Login", a.login}, {"Products catalog", a.listProducts}, {"Product details", a.showProduct}, {"Categories", a.listCategories}, {"Recover access", a.recoverAccess}}, true)
			if err != nil {
				return err
			}
			continue
		}
		user, err := a.session.GetCurrentUser(ctx)
		if err != nil {
			a.report(err)
			if a.user == nil {
				continue
			}
		} else {
			a.user = user
		}
		a.printf("User: id=%d role=%s\n", a.user.ID, a.user.Role)
		if err := a.menu(ctx, "Main", []action{{"Profile", a.profileMenu}, {"Products", a.productsMenu}, {"Categories", a.categoriesMenu}, {"Addresses", a.addressesMenu}, {"Cart and orders", a.ordersMenu}, {"Seller workspace", a.sellerMenu}, {"Reviews", a.reviewsMenu}, {"Admin workspace", a.adminMenu}, {"Logout", a.logout}, {"Reports", a.reportsMenu}}, true); err != nil {
			return err
		}
	}
}
func (a *App) menu(ctx context.Context, title string, actions []action, root bool) error {
	a.println("\n" + title)
	for i, v := range actions {
		a.printf("%d. %s\n", i+1, v.label)
	}
	if root {
		a.println("0. Exit")
	} else {
		a.println("0. Back")
	}
	choice, err := a.readLine("Select")
	if err != nil {
		return err
	}
	if choice == "0" {
		if root {
			return io.EOF
		}
		return nil
	}
	n, err := strconv.Atoi(choice)
	if err != nil || n < 1 || n > len(actions) {
		a.println("Unknown command")
		return nil
	}
	if err := actions[n-1].run(ctx); err != nil {
		if errors.Is(err, io.EOF) {
			return err
		}
		a.report(err)
	}
	return nil
}
func (a *App) report(err error) {
	var problem *client.Error
	if errors.As(err, &problem) {
		a.printf("Error: %s\n", problem.Error())
		for _, v := range problem.Problem.Errors {
			a.printf("%s: %s\n", v.Field, v.Message)
		}
		if problem.Status == http.StatusUnauthorized {
			a.resetSession()
		}
		return
	}
	a.printf("Error: %v\n", err)
	a.logger.Debug("console action failed", "error", err)
}
func (a *App) resetSession() {
	a.user = nil
	a.session = a.client
	a.checkoutKey = ""
	a.checkoutBody = api.CheckoutRequest{}
}
func (a *App) authenticate(ctx context.Context, credentials api.Credentials) error {
	token, err := a.client.IssueToken(ctx, credentials)
	if err != nil {
		return err
	}
	accessToken := token.AccessToken
	if token.ChallengeID != "" {
		code, err := a.readLine("Email confirmation code")
		if err != nil {
			return err
		}
		confirmed, err := a.client.ConfirmToken(ctx, api.ChallengeConfirmation{ChallengeID: token.ChallengeID, Code: code})
		if err != nil {
			return err
		}
		accessToken = confirmed.AccessToken
	}
	if accessToken == "" {
		return fmt.Errorf("sign-in did not return a token")
	}
	session := a.client.WithToken(accessToken)
	user, err := session.GetCurrentUser(ctx)
	if err != nil {
		return err
	}
	a.session = session
	a.user = user
	a.checkoutKey = ""
	a.printf("Authenticated: user_id=%d role=%s\n", user.ID, user.Role)
	return nil
}
func (a *App) register(ctx context.Context) error {
	body, err := form[api.UserRegistration](a, "Registration")
	if err != nil {
		return err
	}
	if _, err = a.client.RegisterUser(ctx, body); err != nil {
		return err
	}
	return a.authenticate(ctx, api.Credentials{Email: body.Email, Password: body.Password})
}
func (a *App) login(ctx context.Context) error {
	body, err := form[api.Credentials](a, "Login")
	if err != nil {
		return err
	}
	return a.authenticate(ctx, body)
}
func (a *App) recoverAccess(ctx context.Context) error {
	body, err := form[api.AccountRecoveryRequest](a, "Recover access")
	if err != nil {
		return err
	}
	if err := a.client.RequestAccountRecovery(ctx, body); err != nil {
		return err
	}
	a.println("If recovery is available, a code has been sent to your email.")
	code, err := a.readLine("Confirmation code")
	if err != nil {
		return err
	}
	if err := a.client.ConfirmAccountRecovery(ctx, api.AccountRecoveryConfirmation{Email: body.Email, Code: code}); err != nil {
		return err
	}
	a.println("Access restored. Sign in with your password.")
	return nil
}
func (a *App) logout(ctx context.Context) error {
	if err := a.session.RevokeCurrentToken(ctx); err != nil {
		return err
	}
	a.resetSession()
	a.println("Logged out")
	return nil
}
func (a *App) profileMenu(ctx context.Context) error {
	return a.menu(ctx, "Profile", []action{
		{"Show profile", func(ctx context.Context) error { v, e := a.session.GetCurrentUser(ctx); return a.result(v, e) }},
		{"Update profile", func(ctx context.Context) error {
			b, e := form[api.UserPatch](a, "Profile patch")
			if e != nil {
				return e
			}
			v, e := a.session.PatchUser(ctx, a.user.ID, b)
			if e == nil {
				a.user = v
			}
			return a.result(v, e)
		}},
		{"Change password", func(ctx context.Context) error {
			b, e := form[api.PasswordPatch](a, "Password")
			if e != nil {
				return e
			}
			return a.done(a.session.ChangeCurrentPassword(ctx, b))
		}},
		{"Delete profile", func(ctx context.Context) error {
			if e := a.session.DeleteUser(ctx, a.user.ID); e != nil {
				return e
			}
			a.resetSession()
			return a.done(nil)
		}},
	}, false)
}
func (a *App) productsMenu(ctx context.Context) error {
	return a.menu(ctx, "Products", []action{
		{"Catalog", a.listProducts}, {"Details", a.showProduct},
		{"Price history", func(ctx context.Context) error {
			id, e := a.readID("Product ID")
			if e != nil {
				return e
			}
			p, e := form[client.ListProductPriceHistoryParams](a, "History filters")
			if e != nil {
				return e
			}
			v, e := a.session.ListProductPriceHistory(ctx, id, p)
			return a.result(v, e)
		}},
		{"Reviews", func(ctx context.Context) error {
			id, e := a.readID("Product ID")
			if e != nil {
				return e
			}
			p, e := form[client.ListProductReviewsParams](a, "Pagination")
			if e != nil {
				return e
			}
			v, e := a.session.ListProductReviews(ctx, id, p)
			return a.result(v, e)
		}},
		{"Create", a.createProduct}, {"Update", a.updateProduct}, {"Delete", a.deleteProduct},
		{"Review eligibility", getAction(a, "Product ID", a.session.GetProductReviewEligibility)},
	}, false)
}
func (a *App) listProducts(ctx context.Context) error {
	p, e := form[client.ListProductsParams](a, "Catalog filters (empty = default)")
	if e != nil {
		return e
	}
	v, e := a.session.ListProducts(ctx, p)
	return a.result(v, e)
}
func (a *App) showProduct(ctx context.Context) error {
	id, e := a.readID("Product ID")
	if e != nil {
		return e
	}
	v, e := a.session.GetProduct(ctx, id)
	if e != nil {
		return e
	}
	a.printf("ETag: %s\n", v.ETag)
	return a.result(v.Product, nil)
}
func (a *App) createProduct(ctx context.Context) error {
	if a.user != nil && a.user.Role == "admin" {
		b, e := form[api.AdminProductCreate](a, "Create product for seller")
		if e != nil {
			return e
		}
		v, e := a.session.CreateAdminProduct(ctx, b)
		if e != nil {
			return e
		}
		return a.result(v.Product, nil)
	}
	b, e := form[api.ProductCreate](a, "Create product")
	if e != nil {
		return e
	}
	v, e := a.session.CreateProduct(ctx, b)
	if e != nil {
		return e
	}
	return a.result(v.Product, nil)
}
func (a *App) updateProduct(ctx context.Context) error {
	id, e := a.readID("Product ID")
	if e != nil {
		return e
	}
	current, e := a.session.GetProduct(ctx, id)
	if e != nil {
		return e
	}
	if e = a.result(current.Product, nil); e != nil {
		return e
	}
	b, e := form[api.ProductPatch](a, "Product patch")
	if e != nil {
		return e
	}
	v, e := a.session.PatchProduct(ctx, id, current.ETag, b)
	if e != nil {
		return e
	}
	return a.result(v.Product, nil)
}
func (a *App) deleteProduct(ctx context.Context) error {
	id, e := a.readID("Product ID")
	if e != nil {
		return e
	}
	v, e := a.session.GetProduct(ctx, id)
	if e != nil {
		return e
	}
	if e = a.result(v.Product, nil); e != nil {
		return e
	}
	yes, e := a.readLine("Delete this product? [yes/no]")
	if e != nil {
		return e
	}
	if yes != "yes" {
		return nil
	}
	return a.done(a.session.DeleteProduct(ctx, id, v.ETag))
}
func (a *App) categoriesMenu(ctx context.Context) error {
	return a.menu(ctx, "Categories", []action{
		{"List/search/direct children", a.listCategories}, {"Details", getAction(a, "Category ID", a.session.GetCategory)},
		{"Create", createAction(a, "Category", a.session.CreateCategory)},
		{"Update", patchAction(a, "Category ID", a.session.PatchCategory)},
		{"Delete", deleteAction(a, "Category ID", a.session.DeleteCategory)},
	}, false)
}
func (a *App) listCategories(ctx context.Context) error {
	p, e := form[client.ListCategoriesParams](a, "Category filters (Parent: root or ID)")
	if e != nil {
		return e
	}
	v, e := a.session.ListCategories(ctx, p)
	return a.result(v, e)
}
func (a *App) addressesMenu(ctx context.Context) error {
	return a.menu(ctx, "Addresses", []action{
		{"List", func(ctx context.Context) error {
			p, e := form[client.ListCurrentAddressesParams](a, "Pagination")
			if e != nil {
				return e
			}
			v, e := a.session.ListCurrentAddresses(ctx, p)
			return a.result(v, e)
		}},
		{"Create", createAction(a, "Address", a.session.CreateCurrentAddress)},
		{"Update", patchAction(a, "Address ID", a.session.PatchCurrentAddress)},
		{"Delete", deleteAction(a, "Address ID", a.session.DeleteCurrentAddress)},
		{"Details", getAction(a, "Address ID", a.session.GetCurrentAddress)},
	}, false)
}
func (a *App) ordersMenu(ctx context.Context) error {
	return a.menu(ctx, "Cart and orders", []action{
		{"Cart", func(ctx context.Context) error { v, e := a.session.GetCurrentCart(ctx); return a.result(v, e) }},
		{"Add product to cart", createAction(a, "Cart item", a.session.CreateCartItem)},
		{"Change product quantity", patchAction(a, "Product ID", a.session.PatchCartItem)},
		{"Remove product from cart", deleteAction(a, "Product ID", a.session.DeleteCartItem)},
		{"Checkout / retry attempt", a.checkout},
		{"Orders", a.listOrders}, {"Order details and items", getAction(a, "Order ID", a.session.GetOrder)},
		{"Order items", getAction(a, "Order ID", a.session.GetOrder)},
		{"Payment link", getAction(a, "Order ID", a.session.GetOrderPaymentLink)},
		{"Process payment callback", a.processPayment},
		{"Pay through mock bank", a.payOrder},
		{"Cancel order", a.orderStatus("cancelled")},
	}, false)
}
func (a *App) listOrders(ctx context.Context) error {
	p, e := form[client.ListOrdersParams](a, "Orders filters")
	if e != nil {
		return e
	}
	v, e := a.session.ListOrders(ctx, p)
	return a.result(v, e)
}
func (a *App) checkout(ctx context.Context) error {
	if a.checkoutKey != "" {
		a.printf("Saved checkout: cart_id=%d address_id=%d key=%s\n", a.checkoutBody.CartID, a.checkoutBody.AddressID, a.checkoutKey)
		mode, e := a.readLine("Attempt [retry/new/back]")
		if e != nil {
			return e
		}
		switch mode {
		case "back":
			return nil
		case "new":
			a.checkoutKey = ""
		case "retry":
		default:
			return fmt.Errorf("choose retry, new or back")
		}
	}
	if a.checkoutKey == "" {
		cart, e := a.session.GetCurrentCart(ctx)
		if e != nil {
			return e
		}
		if e = a.result(cart, nil); e != nil {
			return e
		}
		addressID, e := a.readID("Address ID")
		if e != nil {
			return e
		}
		a.checkoutKey = uuid.NewString()
		a.checkoutBody = api.CheckoutRequest{CartID: cart.ID, AddressID: addressID}
	}
	v, e := a.session.CheckoutCart(ctx, a.checkoutKey, a.checkoutBody)
	if e != nil {
		a.println("Attempt retained. Retry uses the same key and request.")
		return e
	}
	// Keep a completed attempt too: a lost display or an explicit replay must not create another order.
	return a.result(v.CheckoutResult, nil)
}
func (a *App) payOrder(ctx context.Context) error {
	id, e := a.readID("Order ID")
	if e != nil {
		return e
	}
	link, e := a.session.GetOrderPaymentLink(ctx, id)
	if e != nil {
		return e
	}
	if e = a.result(link, nil); e != nil {
		return e
	}
	yes, e := a.readLine("Send mock bank callback? [yes/no]")
	if e != nil {
		return e
	}
	if yes != "yes" {
		return nil
	}
	u, e := url.Parse(link.PaymentURL)
	if e != nil {
		return fmt.Errorf("payment URL: %w", e)
	}
	token := u.Query().Get("token")
	if token == "" {
		return fmt.Errorf("payment URL has no token")
	}
	if e = a.session.ProcessMockBankCallback(ctx, api.PaymentCallback{Token: token}); e != nil {
		return e
	}
	order, e := a.session.GetOrder(ctx, id)
	return a.result(order, e)
}
func (a *App) processPayment(ctx context.Context) error {
	id, e := a.readID("Order ID (to read actual status)")
	if e != nil {
		return e
	}
	token, e := a.readLine("Payment token or payment URL")
	if e != nil {
		return e
	}
	if u, err := url.Parse(token); err == nil && u.Scheme != "" {
		token = u.Query().Get("token")
	}
	if token == "" {
		return fmt.Errorf("payment token is required")
	}
	if e = a.session.ProcessMockBankCallback(ctx, api.PaymentCallback{Token: token}); e != nil {
		return e
	}
	order, e := a.session.GetOrder(ctx, id)
	return a.result(order, e)
}
func (a *App) orderStatus(status string) func(context.Context) error {
	return func(ctx context.Context) error {
		id, e := a.readID("Order ID")
		if e != nil {
			return e
		}
		v, e := a.session.PatchOrderStatus(ctx, id, api.OrderStatusPatch{Status: status})
		return a.result(v, e)
	}
}
func (a *App) sellerMenu(ctx context.Context) error {
	return a.menu(ctx, "Seller", []action{
		{"My seller profile", func(ctx context.Context) error { v, e := a.session.GetCurrentSeller(ctx); return a.result(v, e) }},
		{"Create profile", createAction(a, "Seller", a.session.CreateSellerProfile)},
		{"Seller details", getAction(a, "Seller ID", a.session.GetSeller)},
		{"Update profile", patchAction(a, "Seller ID", a.session.PatchSeller)},
		{"Delete profile", deleteAction(a, "Seller ID", a.session.DeleteSeller)},
		{"Statistics", func(ctx context.Context) error {
			id, e := a.readID("Seller ID")
			if e != nil {
				return e
			}
			p, e := form[client.GetSellerStatisticsParams](a, "Dates (RFC3339)")
			if e != nil {
				return e
			}
			v, e := a.session.GetSellerStatistics(ctx, id, p)
			return a.result(v, e)
		}},
		{"Seller orders", a.listOrders}, {"Ship order", a.orderStatus("shipped")}, {"Deliver order", a.orderStatus("delivered")},
	}, false)
}
func (a *App) reviewsMenu(ctx context.Context) error {
	return a.menu(ctx, "Reviews", []action{
		{"Create product review", func(ctx context.Context) error {
			id, e := a.readID("Product ID")
			if e != nil {
				return e
			}
			b, e := form[api.ReviewCreate](a, "Review")
			if e != nil {
				return e
			}
			v, e := a.session.CreateProductReview(ctx, id, b)
			return a.result(v, e)
		}},
		{"Details", getAction(a, "Review ID", a.session.GetReview)},
		{"Update", patchAction(a, "Review ID", a.session.PatchReview)},
		{"Delete", deleteAction(a, "Review ID", a.session.DeleteReview)},
		{"My reviews / moderation", func(ctx context.Context) error {
			p, e := form[client.ListReviewsParams](a, "Review filters")
			if e != nil {
				return e
			}
			v, e := a.session.ListReviews(ctx, p)
			return a.result(v, e)
		}},
	}, false)
}
func (a *App) adminMenu(ctx context.Context) error {
	return a.menu(ctx, "Administration", []action{
		{"Users (search and role)", func(ctx context.Context) error {
			p, e := form[client.ListUsersParams](a, "User filters")
			if e != nil {
				return e
			}
			v, e := a.session.ListUsers(ctx, p)
			return a.result(v, e)
		}},
		{"User details", getAction(a, "User ID", a.session.GetUser)},
		{"Update user / role", patchAction(a, "User ID", a.session.PatchUser)},
		{"Delete user", deleteAction(a, "User ID", a.session.DeleteUser)},
	}, false)
}
func (a *App) reportsMenu(ctx context.Context) error {
	return a.menu(ctx, "Reports", []action{
		{"Platform", func(ctx context.Context) error { v, e := a.session.GetPlatformReport(ctx); return a.result(v, e) }},
		{"Order dynamics", func(ctx context.Context) error {
			p, e := form[client.GetOrderDynamicsReportParams](a, "Report filters (dates RFC3339)")
			if e != nil {
				return e
			}
			v, e := a.session.GetOrderDynamicsReport(ctx, p)
			return a.result(v, e)
		}},
		{"Category sales", func(ctx context.Context) error {
			p, e := form[client.GetCategorySalesReportParams](a, "Report filters (dates RFC3339)")
			if e != nil {
				return e
			}
			v, e := a.session.GetCategorySalesReport(ctx, p)
			return a.result(v, e)
		}},
	}, false)
}

func getAction[T any](a *App, label string, fn func(context.Context, int64) (*T, error)) func(context.Context) error {
	return func(ctx context.Context) error {
		id, e := a.readID(label)
		if e != nil {
			return e
		}
		v, e := fn(ctx, id)
		return a.result(v, e)
	}
}
func createAction[B, R any](a *App, label string, fn func(context.Context, B) (*R, error)) func(context.Context) error {
	return func(ctx context.Context) error {
		b, e := form[B](a, label)
		if e != nil {
			return e
		}
		v, e := fn(ctx, b)
		return a.result(v, e)
	}
}
func patchAction[B, R any](a *App, label string, fn func(context.Context, int64, B) (*R, error)) func(context.Context) error {
	return func(ctx context.Context) error {
		id, e := a.readID(label)
		if e != nil {
			return e
		}
		b, e := form[B](a, "Fields")
		if e != nil {
			return e
		}
		v, e := fn(ctx, id, b)
		return a.result(v, e)
	}
}
func deleteAction(a *App, label string, fn func(context.Context, int64) error) func(context.Context) error {
	return func(ctx context.Context) error {
		id, e := a.readID(label)
		if e != nil {
			return e
		}
		return a.done(fn(ctx, id))
	}
}
func (a *App) result(v any, err error) error {
	if err != nil {
		return err
	}
	enc := json.NewEncoder(a.out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
func (a *App) done(err error) error {
	if err != nil {
		return err
	}
	a.println("Done")
	return nil
}
func (a *App) readLine(label string) (string, error) {
	a.printf("%s: ", label)
	s, e := a.in.ReadString('\n')
	if e != nil && len(s) == 0 {
		return "", e
	}
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r"), nil
}
func (a *App) readID(label string) (int64, error) {
	s, e := a.readLine(label)
	if e != nil {
		return 0, e
	}
	id, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if e != nil || id <= 0 {
		return 0, fmt.Errorf("%s must be a positive int64", label)
	}
	return id, nil
}
func (a *App) println(args ...any)               { fmt.Fprintln(a.out, args...) }
func (a *App) printf(format string, args ...any) { fmt.Fprintf(a.out, format, args...) }

// Forms follow the DTO fields instead of duplicating the transport schema.
// Validation remains at the HTTP boundary; blank input is sent unchanged for strict commands.
func form[T any](a *App, label string) (T, error) {
	var v T
	a.println(label)
	err := a.readFields(reflect.ValueOf(&v).Elem())
	return v, err
}
func (a *App) readFields(v reflect.Value) error {
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		sf := t.Field(i)
		if sf.Anonymous {
			if err := a.readFields(f); err != nil {
				return err
			}
			continue
		}
		tag := sf.Tag.Get("json")
		name := strings.Split(tag, ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = sf.Name
		}
		patch := strings.Contains(tag, "omitzero")
		hint := ""
		if patch {
			hint = " [empty = unchanged, null = clear]"
		} else if f.Kind() == reflect.Slice {
			hint = " [JSON array]"
		} else if f.Kind() == reflect.Bool {
			hint = " [true/false; empty = false]"
		} else if f.Type() == reflect.TypeOf(time.Time{}) {
			hint = " [RFC3339; empty = omitted]"
		}
		text, err := a.readLine(name + hint)
		if err != nil {
			return err
		}
		if text == "" {
			continue
		}
		if patch {
			raw := []byte(text)
			valueField := f.FieldByName("Value")
			if valueField.Kind() == reflect.String && text != "null" {
				raw, _ = json.Marshal(text)
			}
			if err = json.Unmarshal(raw, f.Addr().Interface()); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			continue
		}
		switch {
		case f.Type() == reflect.TypeOf(time.Time{}):
			dt, e := time.Parse(time.RFC3339, text)
			if e != nil {
				return fmt.Errorf("%s: %w", name, e)
			}
			f.Set(reflect.ValueOf(dt))
		case f.Kind() == reflect.String:
			f.SetString(text)
		case f.Kind() == reflect.Pointer && f.Type().Elem().Kind() == reflect.String:
			if text != "null" {
				p := reflect.New(f.Type().Elem())
				p.Elem().SetString(text)
				f.Set(p)
			}
		default:
			if err = json.Unmarshal([]byte(text), f.Addr().Interface()); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}
