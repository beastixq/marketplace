import { sleep } from "k6";
import http from "k6/http";

import {
    baseURL, buyerPassword, catalogPageSize, pauseSeconds, requireCheck, runBuyer,
} from "./buyer-scenario.js";

export { options, setup } from "./buyer-scenario.js";

const productsPerJourney = 3;
// A product can run out of stock between a read and a write.
const unavailableProducts = new Set();

function jsonBody(response) {
    try {
        return response.json();
    } catch {
        return null;
    }
}

function request(method, path, name, { token, body, statuses = [200], stockProduct, readBody = true, idempotencyKey } = {}) {
    const headers = { Accept: "application/json" };
    if (token) {
        headers.Authorization = "Bearer " + token;
    }
    if (body !== undefined) {
        headers["Content-Type"] = method === "PATCH" ? "application/merge-patch+json" : "application/json";
    }
    if (idempotencyKey) {
        headers["Idempotency-Key"] = idempotencyKey;
    }
    const params = { headers, tags: { name }, redirects: 0 };
    if (!readBody) {
        params.responseType = "none";
    }
    if (statuses.some((status) => status >= 400)) {
        params.responseCallback = http.expectedStatuses(...statuses);
    }
    const response = http.request(
        method, baseURL + "/api/v2" + path, body === undefined ? null : JSON.stringify(body), params,
    );
    const failure = readBody && (response.status === 400 || response.status === 409) ? jsonBody(response)?.code : undefined;
    const stockRejected = stockProduct !== undefined && response.status === 409 && failure === "insufficient_stock";
    if (stockRejected) {
        unavailableProducts.add(stockProduct);
    }
    const detail = stockRejected ? `insufficient stock for product ${stockProduct}` : failure;
    requireCheck(`${name} returned HTTP ${statuses.join(" or ")}`, statuses.includes(response.status),
        detail ? `HTTP ${response.status}, ${detail}` : String(response.status));
    if (response.status === 204 || response.status === 404) {
        return null;
    }
    if (!readBody) {
        requireCheck(`${name} returned JSON`, response.headers["Content-Type"]?.startsWith("application/json"));
        return null;
    }

    const payload = jsonBody(response);
    requireCheck(`${name} returned a JSON object or array`, payload !== null && typeof payload === "object");
    return payload;
}

function getList(path, name, token) {
    const { items } = request("GET", path, name, { token });
    requireCheck(`${name} returned a list`, Array.isArray(items));
    return items;
}

function priceHistoryRange() {
    const from = new Date();
    const to = new Date(from.getTime());
    from.setUTCMonth(from.getUTCMonth() - 3);
    // Include today's changes using the exclusive upper boundary.
    to.setUTCDate(to.getUTCDate() + 1);
    return `date_from=${from.toISOString()}&date_to=${to.toISOString()}`;
}

function selectProduct(catalog, selectedProducts) {
    const eligible = catalog.filter((product) => Number.isSafeInteger(product?.id) && product.id > 0
        && product.available_quantity >= 2 && !unavailableProducts.has(product.id) && !selectedProducts.some((selected) => selected.id === product.id));
    eligible.sort((left, right) => left.id - right.id);
    requireCheck("catalog has another product", eligible.length > 0);
    return eligible[0].id;
}

function readProduct(id, historyRange) {
    const path = "/products/" + id;
    const product = request("GET", path, "product");
    requireCheck("product matches the selected catalog entry", product.id === id
        && Number.isSafeInteger(product.seller_id) && product.seller_id > 0 && !product.deleted_at);
    request("GET", path + "/price-history?" + historyRange, "product_price_history", { readBody: false });
    request("GET", path + "/reviews?page=1&limit=50", "product_reviews", { readBody: false });
    const seller = request("GET", "/sellers/" + product.seller_id, "product_seller");
    requireCheck("seller matches the product", seller.id === product.seller_id);
    return product;
}

function getCart(token, name, allowMissing = false) {
    const cart = request("GET", "/users/me/cart", name, { token, statuses: allowMissing ? [200, 404] : [200] });
    if (cart === null) {
        return null;
    }
    requireCheck("cart is a draft order", Number.isSafeInteger(cart.id) && cart.id > 0
        && cart.status === "draft" && Array.isArray(cart.items));
    return cart;
}

function getCartItems(token, name, allowMissing = false) {
    return getCart(token, name, allowMissing)?.items ?? [];
}

function checkItems(items, expected, name) {
    const byProduct = new Map(items.map((item) => [item.product_id, item]));
    requireCheck(name, items.length === expected.size && byProduct.size === expected.size
        && [...expected].every(([id, quantity]) => byProduct.get(id)?.quantity === quantity));
    return byProduct;
}

function cartItemPath(item) {
    requireCheck("cart item has an ID", Number.isSafeInteger(item.product_id) && item.product_id > 0);
    return "/users/me/cart/items/" + item.product_id;
}

function recoverBuyer(token) {
    const items = getCartItems(token, "recovery_cart", true);
    for (const item of items) {
        request("DELETE", cartItemPath(item), "recovery_remove", { token, statuses: [204] });
    }
    if (items.length > 0) {
        requireCheck("recovery emptied the cart", getCartItems(token, "recovery_cart", true).length === 0);
    }
}

function verifyOrders(orderIDs, products, expectedItems, token) {
    const sellersByProduct = new Map(products.map((product) => [product.id, product.seller_id]));
    const expectedSellers = new Set(sellersByProduct.values());
    requireCheck("checkout returned a new order ID for each seller", Array.isArray(orderIDs)
        && orderIDs.length === expectedSellers.size && new Set(orderIDs).size === expectedSellers.size
        && orderIDs.every((id) => Number.isSafeInteger(id) && id > 0));

    const recentOrders = getList(`/orders?page=1&limit=${orderIDs.length}`, "orders", token);
    const orders = new Map(recentOrders.map((order) => [order.id, order]));
    requireCheck("orders lists the new pending orders", orderIDs.every((id) => orders.get(id)?.status === "pending"));

    const actualItems = [];
    for (const id of orderIDs) {
        sleep(pauseSeconds);
        const path = "/orders/" + id;
        const order = request("GET", path, "order_detail", { token });
        const expectedSeller = expectedSellers.delete(order.seller_id);
        requireCheck("order detail shows the new pending order for its seller",
            order.id === id && order.status === "pending" && expectedSeller);
        const items = order.items;
        requireCheck("order items belong to its seller", Array.isArray(items)
            && items.every((item) => sellersByProduct.get(item.product_id) === order.seller_id));
        actualItems.push(...items);
    }
    checkItems(actualItems, expectedItems, "new orders contain the two remaining products and quantities");
}

function buy(buyer, needsRecovery) {
    sleep(pauseSeconds);
    const { access_token: token } = request("POST", "/tokens", "login", {
        body: { email: buyer.email, password: buyerPassword }, statuses: [201],
    });
    requireCheck("login returned a bearer token", typeof token === "string" && token.length > 0);
    if (needsRecovery) {
        recoverBuyer(token);
    }

    const page = buyer.catalogPage;
    const catalogPath = `/products?page=${page}&limit=${catalogPageSize}&sorting_order=asc`;
    const historyRange = priceHistoryRange();
    const products = [];
    for (let index = 0; index < productsPerJourney; index++) {
        sleep(pauseSeconds);
        const catalog = getList(catalogPath, "catalog");
        sleep(pauseSeconds);
        const product = readProduct(selectProduct(catalog, products), historyRange);
        sleep(pauseSeconds);
        request("POST", "/users/me/cart/items", "cart_add", {
            token, body: { product_id: product.id, quantity: 1 }, statuses: [201], stockProduct: product.id,
        });
        products.push(product);
    }

    const [first, second, third] = products;
    const expectedItems = new Map(products.map((product) => [product.id, 1]));
    sleep(pauseSeconds);
    const cart = checkItems(getCartItems(token, "cart"), expectedItems, "cart contains all three products");
    sleep(pauseSeconds);
    request("DELETE", cartItemPath(cart.get(first.id)), "cart_remove", { token, statuses: [204] });
    expectedItems.delete(first.id);
    const remaining = checkItems(getCartItems(token, "cart_after_remove"), expectedItems, "first product was removed");
    const updatePath = cartItemPath(remaining.get(second.id));

    sleep(pauseSeconds);
    request("PATCH", updatePath, "cart_update", {
        token, body: { quantity: 2 }, statuses: [200], stockProduct: second.id,
    });
    expectedItems.set(second.id, 2);
    const updated = getCart(token, "cart_after_update");
    checkItems(updated.items, expectedItems, "second product quantity changed to two");
    const addresses = getList("/users/me/addresses", "addresses", token);
    requireCheck("buyer has one delivery address", addresses.length === 1
        && Number.isSafeInteger(addresses[0].id) && addresses[0].id > 0);

    sleep(pauseSeconds);
    const { orders } = request("POST", "/orders", "checkout", {
        token, body: { cart_id: updated.id, address_id: addresses[0].id }, statuses: [201],
        idempotencyKey: crypto.randomUUID(),
    });
    requireCheck("checkout returned orders", Array.isArray(orders));
    verifyOrders(orders.map((order) => order.id), [second, third], expectedItems, token);
}

export default function () {
    runBuyer(buy);
}
