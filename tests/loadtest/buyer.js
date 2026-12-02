import { sleep } from "k6";
import http from "k6/http";
import { Counter } from "k6/metrics";

import {
    baseURL, buyerPassword, errorPercent, pauseSeconds, requireCheck, runBuyer,
} from "./buyer-scenario.js";

export { options, setup } from "./buyer-scenario.js";

const loginForm = 'form[action="/login"]';
const catalogPage = ".filters__form";
const cartPage = 'form[action="/cart/checkout"]';
const ordersPage = 'a[href="/orders?tab=current"]';

// Each VU remembers the last set of visible orders.
let seenOrders = new Set();

const operations = new Counter("buyer_operations");
const errorOperations = new Counter("buyer_error_operations");
const rejectedOperations = new Counter("buyer_error_operations_rejected");

let totalOperations = 0;
let attemptedErrors = 0;

function recordOperation(expectedError = false) {
    totalOperations++;
    operations.add(1);
    if (expectedError) {
        attemptedErrors++;
        errorOperations.add(1);
    }
}

function checkPage(response, name, selector) {
    requireCheck(name + " returned HTTP 200", response.status === 200, String(response.status));
    const html = response.html();
    const expectedPage = html.find(selector).size() === 1;
    const detail = expectedPage ? response.url : response.url + ": " + html.find(".alert--error").text().trim();
    requireCheck(name + " contains the expected page", expectedPage, detail);
    return { response, html };
}

function visit(path, name, selector) {
    recordOperation();
    const response = http.get(baseURL + path, { tags: { name } });
    return checkPage(response, name, selector);
}

function submit(page, formSelector, fields, name, pageSelector, expectedError = false) {
    const form = page.html.find(formSelector);
    const action = form.attr("action");
    requireCheck(name + " has a local POST form", form.size() === 1 && form.attr("method") === "POST"
        && typeof action === "string" && /^\/(?!\/)/.test(action));
    recordOperation(expectedError);
    const response = http.post(baseURL + action, { ...form.serializeObject(), ...fields }, {
        tags: { name }, responseType: pageSelector ? "text" : "none",
    });
    return pageSelector ? checkPage(response, name, pageSelector) : response;
}

function tryDuplicateAdds(product, addForm, path) {
    // Keep the attempted-error fraction close to the configured share of
    // logical operations, including errors and recovery. Carry any remainder
    // across iterations; at most two retries at one opportunity avoid bursts.
    for (let attempt = 0; attempt < 2
        && (attemptedErrors + 1) * 100 <= errorPercent * (totalOperations + 1); attempt++) {
        sleep(pauseSeconds);
        const response = submit(product, addForm, { quantity: "1" }, "cart_add_duplicate", undefined, true);
        requireCheck("duplicate cart add was rejected", response.status === 200
            && response.url === baseURL + path + "?notice=already-in-cart", response.url);
        rejectedOperations.add(1);
    }
}

function selectProduct(catalog, selectedProducts, minimumStock) {
    const cards = catalog.html.find(".product-card").toArray().map((card) => ({
        path: card.find(".product-card__name a").attr("href"),
        stock: Number(card.find(".product-card__stock").text().replace("Available:", "").trim()),
    }));
    const eligible = cards.filter(({ path, stock }) => /^\/products\/\d+$/.test(path)
        && stock >= minimumStock && !selectedProducts.some((product) => product.path === path));
    const productID = (card) => Number(card.path.slice("/products/".length));
    eligible.sort((left, right) => productID(left) - productID(right));
    requireCheck("catalog has another in-stock product", eligible.length > 0);
    return eligible[0].path;
}

function checkCart(cart, expected, name) {
    const rows = cart.html.find(".cart-item").toArray();
    const items = new Map(rows.map((row) => {
        const path = row.find(".cart-item__name").attr("href");
        return [path, {
            quantity: Number(row.find('input[name="quantity"]').attr("value")),
            removeAction: row.find('form[action$="/remove"]').attr("action"),
            updateAction: row.find('form[action$="/update"]').attr("action"),
        }];
    }));
    requireCheck(name, rows.length === expected.size && [...expected].every(
        ([path, quantity]) => items.get(path)?.quantity === quantity,
    ));
    return items;
}

function verifyOrders(page, remainingProducts, expectedItems) {
    const visibleOrders = page.html.find(".orders-list .order-card").toArray().map((card) => ({
        path: card.find(".order-card__id").attr("href"),
        status: card.find(".order-card__status").text().trim(),
    }));
    const newOrders = visibleOrders.filter((order) => !seenOrders.has(order.path));

    const sellerCount = new Set(remainingProducts.map((product) => product.seller)).size;
    requireCheck("Current lists the new pending orders", newOrders.length === sellerCount
        && newOrders.every((order) => /^\/orders\/\d+$/.test(order.path) && order.status === "pending"));

    const actualItems = [];
    for (const order of newOrders) {
        sleep(pauseSeconds);
        const detail = visit(order.path, "order_detail", ".order-card__status--pending");
        for (const row of detail.html.find("tbody tr").toArray()) {
            actualItems.push([
                row.find('a[href^="/products/"]').attr("href"),
                Number(row.find("td").eq(2).text().trim()),
            ]);
        }
    }

    requireCheck("new orders contain the two remaining products and quantities",
        actualItems.length === expectedItems.size && new Map(actualItems).size === expectedItems.size
        && actualItems.every(([path, quantity]) => expectedItems.get(path) === quantity));
    seenOrders = new Set(visibleOrders.map((order) => order.path));
}

function recoverBuyer() {
    let cart = visit("/cart", "recovery_cart", "main h1");
    requireCheck("recovery opened the buyer cart", cart.response.url === baseURL + "/cart");
    const removalForms = cart.html.find('.cart-item form[action$="/remove"]').toArray();
    for (const form of removalForms) {
        const action = form.attr("action");
        requireCheck("recovery found a cart removal form", /^\/cart\/items\/\d+\/remove$/.test(action));
        cart = submit(cart, 'form[action="' + action + '"]', {}, "recovery_remove", "main h1");
    }
    requireCheck("recovery emptied the cart", cart.response.url === baseURL + "/cart"
        && cart.html.find(".cart-item").size() === 0);

    // An order can have committed even when the checkout response was lost.
    const orders = visit("/orders", "recovery_orders", ordersPage);
    seenOrders = new Set(orders.html.find(".orders-list .order-card__id").toArray().map((link) => link.attr("href")));
}

function buy(buyer, needsRecovery) {
    const catalogPath = "/?page=" + buyer.catalogPage + "&sorting_order=asc";
    const login = visit("/login", "login_page", loginForm);
    sleep(pauseSeconds);
    const signedIn = submit(login, loginForm, {
        email: buyer.email,
        password: buyerPassword,
    }, "login", catalogPage);
    requireCheck("signed in as buyer", signedIn.html.find('nav a[href="/cart"]').size() === 1);
    if (needsRecovery) {
        recoverBuyer();
    }

    const products = [];
    for (const minimumStock of [1, 2, 1]) {
        sleep(pauseSeconds);
        const catalog = visit(catalogPath, "catalog", catalogPage);
        sleep(pauseSeconds);
        const path = selectProduct(catalog, products, minimumStock);
        const addForm = 'form[action="/cart/add"]';
        const product = visit(path, "product", addForm);
        const seller = product.html.find('.product-detail__meta a[href^="/sellers/"]').attr("href");
        requireCheck("product page shows its seller", /^\/sellers\/\d+$/.test(seller));
        requireCheck("product page shows the needed stock",
            Number(product.html.find(addForm + ' input[name="quantity"]').attr("max")) >= minimumStock);
        sleep(pauseSeconds);
        const added = submit(product, addForm, { quantity: "1" }, "cart_add");
        requireCheck("cart_add returned to the product with a success notice", added.status === 200
            && added.url === baseURL + path + "?notice=added-to-cart", added.url);
        products.push({ path, seller });
        tryDuplicateAdds(product, addForm, path);
    }

    const [first, second, third] = products;
    const expectedCart = new Map(products.map((product) => [product.path, 1]));
    sleep(pauseSeconds);
    let cart = visit("/cart", "cart", cartPage);
    const items = checkCart(cart, expectedCart, "cart contains all three products");
    sleep(pauseSeconds);
    cart = submit(cart, 'form[action="' + items.get(first.path).removeAction + '"]', {}, "cart_remove", cartPage);
    expectedCart.delete(first.path);
    const remaining = checkCart(cart, expectedCart, "first product was removed");
    const updateForm = 'form[action="' + remaining.get(second.path).updateAction + '"]';

    sleep(pauseSeconds);
    cart = submit(cart, updateForm, { quantity: "2" }, "cart_update", cartPage);
    expectedCart.set(second.path, 2);
    checkCart(cart, expectedCart, "second product quantity changed to two");

    const addresses = cart.html.find('select[name="address_id"] option');
    requireCheck("buyer has one delivery address", addresses.size() === 1 && /^\d+$/.test(addresses.attr("value")));
    sleep(pauseSeconds);
    const orders = submit(cart, cartPage, { address_id: addresses.attr("value") }, "checkout", ordersPage);
    verifyOrders(orders, [second, third], expectedCart);
}

export default function () {
    runBuyer(buy);
}
