import exec from "k6/execution";
import http from "k6/http";
import { Counter, Rate } from "k6/metrics";
import { logStages, requireCheck, ScenarioError } from "./scenario-utils.js";

const profile = JSON.parse(open(__ENV.PROFILE_FILE));
const workload = __ENV.LOAD_WORKLOAD;
const baseURL = (__ENV.BASE_URL || "http://nginx").replace(/\/+$/, "") + "/api/v2";
const catalogPath = "/products?page=1&limit=20";
const cartPath = "/users/me/cart/items";
const target = profile.stages[0].target;
const writers = workload === "catalog-read" ? 0 : workload === "mixed" ? target / 5 : target;
const completed = new Counter("load_iterations_completed");
const failed = new Rate("load_iteration_failed");
const catalogLoadParams = {
    headers: { Accept: "application/json" },
    redirects: 0,
    tags: { name: "catalog" },
    responseCallback: http.expectedStatuses(200),
    responseType: "none",
};
let needsRecovery = false;

export const options = {
    scenarios: {
        catalog_cart: {
            executor: "ramping-vus",
            startVUs: target,
            stages: profile.stages.map(({ seconds, target }) => ({ duration: seconds + "s", target })),
            gracefulRampDown: "0s",
            gracefulStop: "0s",
        },
    },
    thresholds: profile.minCompleted > 0 ? {
        checks: ["rate==1"],
        http_req_failed: ["rate==0"],
        load_iteration_failed: ["rate==0"],
        load_iterations_completed: ["count>=" + profile.minCompleted],
    } : {},
};

function request(method, path, name, { token, body, statuses = [200] } = {}) {
    const headers = { Accept: "application/json" };
    if (token) headers.Authorization = "Bearer " + token;
    if (body !== undefined) {
        headers["Content-Type"] = method === "PATCH" ? "application/merge-patch+json" : "application/json";
    }
    const response = http.request(method, baseURL + path, body === undefined ? null : JSON.stringify(body), {
        headers, redirects: 0, tags: { name }, responseCallback: http.expectedStatuses(...statuses),
    });
    requireCheck(name + " status", statuses.includes(response.status));
    if (response.status === 204 || response.status === 404) return null;
    let payload;
    try {
        payload = response.json();
    } catch {
        throw new ScenarioError(name + " returned invalid JSON");
    }
    requireCheck(name + " JSON", payload !== null && typeof payload === "object");
    return payload;
}

function catalog() {
    const result = request("GET", catalogPath, "catalog");
    requireCheck("catalog contains 20 products", Array.isArray(result.items) && result.items.length === 20);
    return result.items;
}

function readCatalog() {
    if (profile.minCompleted > 0) {
        catalog();
        return;
    }
    // The full catalog contract is checked in setup and smoke. During
    // measurement the response is received, but its body is not needed.
    const response = http.get(baseURL + catalogPath, catalogLoadParams);
    requireCheck("catalog status", response.status === 200);
}

export function setup() {
    const items = catalog();
    if (writers === 0) return [];
    const products = items.filter(p => p.available_quantity >= 2);
    if (products.length < writers) throw new Error("Not enough eligible products on first page.");
    const accounts = [];
    for (let i = 0; i < writers; i++) {
        const login = request("POST", "/tokens", "setup_login", {
            body: { email: `p${i + 1}@lab4.test`, password: __ENV.BUYER_PASSWORD }, statuses: [201],
        });
        requireCheck("login returned token", typeof login.access_token === "string" && login.access_token.length > 0);
        accounts.push({ token: login.access_token, product: products[i].id });
    }
    return accounts;
}

function writeCart({token, product}) {
    const path = cartPath + "/" + product;
    if (needsRecovery) {
        request("DELETE", path, "cart_recover", { token, statuses: [204, 404] });
        needsRecovery = false;
    }
    const added = request("POST", cartPath, "cart_add", {
        token, body: { product_id: product, quantity: 1 }, statuses: [201],
    });
    requireCheck("added expected product and quantity", added.product_id === product && added.quantity === 1);
    const updated = request("PATCH", path, "cart_update", { token, body: { quantity: 2 } });
    requireCheck("updated expected quantity", updated.product_id === product && updated.quantity === 2);
    request("DELETE", path, "cart_remove", { token, statuses: [204] });
    const cart = request("GET", "/users/me/cart", "cart_verify", { token, statuses: [200, 404] });
    requireCheck("cart is empty", cart === null || (Array.isArray(cart.items) && cart.items.length === 0));
}

export default function (accounts) {
    if (exec.scenario.iterationInTest === 0) logStages(profile, exec.scenario.startTime);
    const index = exec.vu.idInTest - 1;
    // A mixed run has a fixed 80/20 split; only the read-only diagnostic profile ramps.
    const writing = writers > 0 && index < writers;
    try {
        if (writing) writeCart(accounts[index]);
        else readCatalog();
        completed.add(1);
        failed.add(false);
    } catch (error) {
        if (!(error instanceof ScenarioError)) throw error;
        failed.add(true);
        if (writing) needsRecovery = true;
    }
}
