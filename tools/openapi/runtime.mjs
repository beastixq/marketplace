import assert from 'node:assert/strict';
import { randomUUID, createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { root, loadContract, operations } from './check-contract.mjs';
import { checkResponse } from './smoke.mjs';

// This runner talks only to a real API. It never launches Prism or uses examples.
export function createRuntimeRequest(spec, origin, steps, transport = fetch) {
  const ops = operations(spec);
  return async (id, status, { path = {}, query = {}, token, body, headers = {} } = {}) => {
    const op = ops.find(v => v.operation.operationId === id);
    assert.ok(op, `Unknown operation ${id}`);
    let pathname = op.path.replace(/\{([^}]+)\}/g, (_, key) => {
      assert.ok(path[key] !== undefined, `Missing ${key} for ${id}`);
      return encodeURIComponent(path[key]);
    });
    const url = new URL(pathname, origin);
    for (const [key, value] of Object.entries(query)) if (value !== undefined) url.searchParams.set(key, value);
    const requestHeaders = { Accept: 'application/json, application/problem+json', ...headers };
    if (token) requestHeaders.Authorization = `Bearer ${token}`;
    if (body !== undefined) requestHeaders['Content-Type'] ??= op.method === 'patch' ? 'application/merge-patch+json' : 'application/json';
    const response = await transport(url, { method: op.method.toUpperCase(), headers: requestHeaders,
      body: body === undefined ? undefined : JSON.stringify(body), signal: AbortSignal.timeout(10_000), redirect: 'manual' });
    const record = { operationId: id, method: op.method.toUpperCase(), path: pathname, expectedStatus: status, actualStatus: response.status };
    steps.push(record);
    let payload;
    try { payload = await checkResponse(spec, id, status, response); record.passed = true; }
    catch (error) { record.passed = false; record.error = error.message; throw error; }
    return { body: payload, headers: response.headers };
  };
}

export async function runtime({ origin = process.env.V2_RUNTIME_URL ?? 'http://127.0.0.1:18083', databaseURL = process.env.V2_RUNTIME_DATABASE_URL,
  artifactDir = resolve(root, 'artifacts/weblab3/runtime') } = {}) {
  const { spec, source } = await loadContract(resolve(root, 'api/openapi.yaml'));
  const sourceSHA256=createHash('sha256').update(source).digest('hex');
  let servedSHA256;
  const steps = [];
  const request = createRuntimeRequest(spec, origin, steps);
  const stamp = Date.now().toString(36);
  const password = 'password1';
  const legacySteps = [];
  const mpaSteps = [];
  async function legacy(path, status, { method = 'GET', token, body } = {}) {
    const response = await fetch(new URL(path, origin), { method, headers: { ...(token ? {Authorization: `Bearer ${token}`} : {}), ...(body ? {'Content-Type':'application/json'} : {}) }, body: body ? JSON.stringify(body) : undefined, signal: AbortSignal.timeout(10_000) });
    legacySteps.push({ path, method, expectedStatus: status, actualStatus: response.status });
    assert.equal(response.status, status, `legacy ${method} ${path}`);
    const raw = await response.text(); return raw ? JSON.parse(raw) : undefined;
  }
  const fixtures = {};
  const dates = { date_from: '2020-01-01T00:00:00Z', date_to: '2100-01-01T00:00:00Z' };
  const p = (name, value) => ({ [name]: value });
  let failure;
  try {
    assert.ok(databaseURL, 'V2_RUNTIME_DATABASE_URL must name the dedicated migrated QA database');
    assert.match(new URL(origin).hostname, /^(127\.0\.0\.1|localhost)$/u, 'Runtime is restricted to loopback');
    const servedSpec=await fetch(new URL('/swagger/openapi.yaml',origin));assert.equal(servedSpec.status,200);servedSHA256=createHash('sha256').update(await servedSpec.text()).digest('hex');assert.equal(servedSHA256,sourceSHA256,'served YAML must equal source bytes');
    async function user(name, role = 'buyer') {
      const email = `${name}.${stamp}@example.test`;
      const created = (await request('registerUser', 201, { body: { email, password, full_name: name, role } })).body;
      const token = (await request('issueToken', 201, { body: { email, password } })).body.access_token;
      return { ...created, token, email };
    }
    const admin = fixtures.a1 = await user('a1');
    // Role bootstrap is isolated to the exact newly created account. No global data reset.
    assert.ok(Number.isSafeInteger(admin.id));
    execFileSync('psql', [databaseURL, '-X', '-v', 'ON_ERROR_STOP=1', '-c', `UPDATE users SET role='admin' WHERE id=${admin.id}`], { stdio: 'pipe' });
    const buyer = fixtures.u1 = await user('u1');
    const other = fixtures.u2 = await user('u2');
    await legacy('/api/v1/admin/users', 403, { token: admin.token });
    await legacy('/api/v1/addresses', 200, { token: admin.token });
    await legacy('/api/v1/auth/logout', 204, { method: 'POST', token: other.token });
    await request('getCurrentUser', 200, { token: other.token });
    const sellerUser = fixtures.s1 = await user('s1', 'seller');
    const analyst = fixtures.a2 = await user('a2');
    await request('patchUser', 200, { token: admin.token, path: p('user_id', analyst.id), body: { role: 'analyst' } });
    await request('getCurrentUser', 200, { token: buyer.token });
    await request('getUser', 200, { token: buyer.token, path: p('user_id', buyer.id) });
    await request('getUser', 403, { token: other.token, path: p('user_id', buyer.id) });
    await request('listUsers', 200, { token: admin.token, query: { role: 'buyer', search: 'u1', limit: 1 } });
    await request('listUsers', 403, { token: buyer.token });
    await request('patchUser', 200, { token: buyer.token, path: p('user_id', buyer.id), body: { phone: '1'.repeat(30) } });
    await request('registerUser', 201, { body: {email: `u3.${stamp}@example.test`, password, full_name:'u3', role:'buyer', phone:'1'.repeat(30)} });
    const nullableUser = await request('patchUser', 200, { token: buyer.token, path: p('user_id', buyer.id), body: { phone: null } });
    assert.equal(nullableUser.body.phone, null); assert.equal(nullableUser.body.full_name, 'u1');
    await request('patchUser', 403, { token: buyer.token, path: p('user_id', buyer.id), body: { role: 'buyer' } });
    await request('changeCurrentPassword', 204, { token: buyer.token, body: { current_password: password, new_password: 'password2' } });
    await request('issueToken', 401, { body: { email: buyer.email, password } });
    await request('issueToken', 201, { body: { email: buyer.email, password: 'password2' } });

    const categoryName = `c${Number(execFileSync('psql', [databaseURL, '-X', '-At', '-c', 'SELECT COALESCE(MAX(id),0)+1 FROM categories'], { encoding: 'utf8' }).trim())}`;
    const category = fixtures.c1 = (await request('createCategory', 201, { token: admin.token, body: { name: categoryName, description: '' } })).body;
    await request('createCategory', 422, { token: admin.token, body: { name: categoryName, parent_id: 9223372036854775000 } });
    await request('getCategory', 200, { path: p('category_id', category.id) });
    await request('patchCategory', 200, { token: admin.token, path: p('category_id', category.id), body: { description: null, parent_id: null } });
    const categories = (await request('listCategories', 200, { query: { parent: 'root', search: categoryName, limit: 1 } })).body;
    assert.equal(categories.items.length, 1); assert.equal(categories.limit, 1);
    await request('listCategories', 400, { query: { limit: 101 } });
    await request('getCategory', 404, { path: p('category_id', 9223372036854775000) });
    await request('createCategory', 403, { token: buyer.token, body: { name: 'c1' } });
    const seller = fixtures.seller = (await request('createSellerProfile', 201, { token: sellerUser.token, body: { company_name: 's1', description: '' } })).body;
    await request('getCurrentSeller', 200, { token: sellerUser.token });
    await request('getSeller', 200, { path: p('seller_id', seller.id) });
    await request('patchSeller', 200, { token: sellerUser.token, path: p('seller_id', seller.id), body: { description: null } });

    const product = fixtures.p1 = await request('createProduct', 201, { token: sellerUser.token,
      body: { name: 'p1', description: '', price: '9999999999.99', stock_quantity: 10, category_ids: [category.id] } });
    assert.equal(product.body.price, '9999999999.99');
    let managedTag = product.headers.get('etag');
    const legacyWarm=await legacy(`/api/v1/products/${product.body.id}`,200);
    const productPage=await fetch(new URL(`/products/${product.body.id}`,origin),{headers:{Cookie:`token=${buyer.token}`}});const productHTML=await productPage.text();mpaSteps.push({path:`/products/${product.body.id}`,status:productPage.status});assert.equal(productPage.status,200);assert.ok(productHTML.includes('p1')&&!productHTML.includes('Template error'),'real MPA product rendered');
    const publicProduct = await request('getProduct', 200, { path: p('product_id', product.body.id) });
    assert.ok(!('stock_quantity' in publicProduct.body)); assert.notEqual(publicProduct.headers.get('etag'), managedTag);
    await request('listProducts', 200, { query: { category_ids: category.id, sorting_order: 'desc', limit: 1 } });
    await request('patchProduct', 428, { token: sellerUser.token, path: p('product_id', product.body.id), body: { name: 'p1' } });
    await request('patchProduct',412,{token:sellerUser.token,path:p('product_id',product.body.id),headers:{'If-Match':'W/'+managedTag},body:{name:'p1'}});
    await request('patchProduct',400,{token:sellerUser.token,path:p('product_id',product.body.id),headers:{'If-Match':'*'},body:{name:'p1'}});
    await request('patchProduct',415,{token:sellerUser.token,path:p('product_id',product.body.id),headers:{'If-Match':managedTag,'Content-Type':'application/json'},body:{name:'p1'}});
    for (const body of [{},{name:null},{rating:5},{category_ids:null}]) await request('patchProduct',422,{token:sellerUser.token,path:p('product_id',product.body.id),headers:{'If-Match':managedTag},body});
    await request('listProducts',400,{query:{min_price:'2.00',max_price:'1.00'}});
    const updated = await request('patchProduct', 200, { token: sellerUser.token, path: p('product_id', product.body.id),
      headers: { 'If-Match': managedTag }, body: { description: null, price: '3.25' } });
    await request('patchProduct', 412, { token: sellerUser.token, path: p('product_id', product.body.id), headers: { 'If-Match': managedTag }, body: { name: 'p1' } });
    managedTag = updated.headers.get('etag');
    const legacyStale=await legacy(`/api/v1/products/${product.body.id}`,200);assert.equal(legacyStale.price,legacyWarm.price,'legacy product cache staleness preserved across v2 update');
    const history = (await request('listProductPriceHistory', 200, { token: sellerUser.token, path: p('product_id', product.body.id) })).body;
    const changedAt = history.items[0].changed_at;
    const historyFrom = (await request('listProductPriceHistory', 200, { token: sellerUser.token, path: p('product_id', product.body.id), query:{date_from:changedAt} })).body;
    assert.ok(historyFrom.items.some(v => v.id === history.items[0].id),'history includes lower bound');
    const historyTo = (await request('listProductPriceHistory', 200, { token: sellerUser.token, path: p('product_id', product.body.id), query:{date_to:changedAt} })).body;
    assert.ok(!historyTo.items.some(v => v.id === history.items[0].id),'history excludes upper bound');
    await request('listProductPriceHistory',200,{token:sellerUser.token,path:p('product_id',product.body.id),query:dates});
    for (const query of [{date_from:'invalid'},{date_from:changedAt,date_to:changedAt},{date_from:'2100-01-01T00:00:00Z',date_to:'2020-01-01T00:00:00Z'}]) await request('listProductPriceHistory',400,{token:sellerUser.token,path:p('product_id',product.body.id),query});
    const secondProduct = await request('createProduct',201,{token:sellerUser.token,body:{name:'p2',price:'3.25',stock_quantity:1,category_ids:[category.id]}});
    const ascending = (await request('listProducts',200,{query:{seller_id:seller.id,sorting_order:'asc',limit:1}})).body;
    const descending = (await request('listProducts',200,{query:{seller_id:seller.id,sorting_order:'desc',limit:1}})).body;
    assert.equal(ascending.items[0].id,product.body.id);assert.equal(descending.items[0].id,secondProduct.body.id);assert.equal(ascending.has_more,true);
    await request('deleteProduct',204,{token:sellerUser.token,path:p('product_id',secondProduct.body.id),headers:{'If-Match':secondProduct.headers.get('etag')}});
    await request('getProductReviewEligibility', 200, { token: buyer.token, path: p('product_id', product.body.id) });
    await request('createProductReview', 403, { token: buyer.token, path: p('product_id', product.body.id), body: { rating: 5, comment: '' } });
    await request('listProductReviews', 200, { path: p('product_id', product.body.id) });

    const address = fixtures.address = (await request('createCurrentAddress', 201, { token: buyer.token,
      body: { city: 'c1', street: 's1', house: '1', zip_code: '1', is_default: true } })).body;
    await request('listCurrentAddresses', 200, { token: buyer.token });
    await request('getCurrentAddress', 200, { token: buyer.token, path: p('address_id', address.id) });
    await request('getCurrentAddress', 403, { token: other.token, path: p('address_id', address.id) });
    await request('patchCurrentAddress', 200, { token: buyer.token, path: p('address_id', address.id), body: { street: 's2' } });
    await request('createCartItem', 422, { token: buyer.token, body: { product_id: 9223372036854775000, quantity: 1 } });
    await request('createCartItem', 201, { token: buyer.token, body: { product_id: product.body.id, quantity: 1 } });
    await request('createCartItem', 409, { token: buyer.token, body: { product_id: product.body.id, quantity: 1 } });
    await request('patchCartItem', 409, { token: buyer.token, path: p('product_id', product.body.id), body: { quantity: 11 } });
    await request('patchCartItem', 200, { token: buyer.token, path: p('product_id', product.body.id), body: { quantity: 2 } });
    let cart = (await request('getCurrentCart', 200, { token: buyer.token })).body;
    assert.equal(cart.total_amount, '6.50');
    await request('deleteCartItem', 204, { token: buyer.token, path: p('product_id', product.body.id) });
    await request('createCartItem', 201, { token: buyer.token, body: { product_id: product.body.id, quantity: 2 } });
    const key = randomUUID();
    const checkoutOptions = { token: buyer.token, headers: { 'Idempotency-Key': key }, body: { cart_id: cart.id, address_id: address.id } };
    for (const headers of [{}, {'Idempotency-Key': 'k1'}, {'Idempotency-Key': `"${key}"`}, {'Idempotency-Key': `${key}, ${key}`}]) {
      await request('checkoutCart', 400, { ...checkoutOptions, headers });
    }
    const checkout = await request('checkoutCart', 201, checkoutOptions);
    const order = fixtures.order = checkout.body.orders[0];
    assert.equal(order.total_amount, '6.50'); assert.equal(order.address.street, 's2');
    const replay = await request('checkoutCart', 201, checkoutOptions); assert.deepEqual(replay.body, checkout.body);
    const afterReplay = (await request('listOrders', 200, { token: buyer.token })).body;
    assert.deepEqual(afterReplay.items.map(value => value.id), [order.id], 'same-key replay must create exactly one order');
    const afterReplayProduct = (await request('getProduct', 200, { token: sellerUser.token, path: p('product_id', product.body.id) })).body;
    assert.equal(afterReplayProduct.reserved_quantity, 2, 'same-key replay must reserve stock only once');
    await request('checkoutCart', 409, { ...checkoutOptions, body: { cart_id: cart.id, address_id: address.id + 1 } });
    await request('patchCurrentAddress', 200, { token: buyer.token, path: p('address_id', address.id), body: { street: 's3' } });
    const readOrder = (await request('getOrder', 200, { token: buyer.token, path: p('order_id', order.id) })).body;
    assert.equal(readOrder.address.street, 's2');
    await request('listOrders', 200, { token: buyer.token });
    await request('getOrder', 403, { token: other.token, path: p('order_id', order.id) });
    const payment = (await request('getOrderPaymentLink', 200, { token: buyer.token, path: p('order_id', order.id) })).body;
    assert.equal(payment.expires_at, order.payment_expires_at);
    const bankURL=new URL(payment.payment_url);assert.equal(bankURL.pathname,'/mock_bank/payment');
    const bankPage=await fetch(bankURL,{headers:{Cookie:`token=${buyer.token}`}});mpaSteps.push({path:bankURL.pathname,status:bankPage.status});assert.equal(bankPage.status,200);const bankHTML=await bankPage.text();assert.ok(bankHTML.includes('6.5')&&!bankHTML.includes('Invalid payment token'));
    const bankSubmit=await fetch(new URL('/mock_bank/payment',origin),{method:'POST',redirect:'manual',headers:{Cookie:`token=${buyer.token}`,'Content-Type':'application/x-www-form-urlencoded'},body:new URLSearchParams({token:bankURL.searchParams.get('token'),result:'approved'})});mpaSteps.push({path:'/mock_bank/payment',method:'POST',status:bankSubmit.status,location:bankSubmit.headers.get('location')});assert.equal(bankSubmit.status,303);assert.equal(bankSubmit.headers.get('location'),`/orders/${order.id}?payment=success`);
    const callbackToken = Buffer.from(JSON.stringify({ order_id: order.id, amount: order.total_amount, success: true })).toString('base64');
    await legacy('/api/v1/payments/callback/mock-bank', 200, { method: 'POST', body: { token: callbackToken } });
    await request('processMockBankCallback', 204, { body: { token: callbackToken } });
    await request('processMockBankCallback', 204, { body: { token: callbackToken } });
    await request('patchOrderStatus', 200, { token: sellerUser.token, path: p('order_id', order.id), body: { status: 'shipped' } });
    await request('patchOrderStatus', 200, { token: sellerUser.token, path: p('order_id', order.id), body: { status: 'delivered' } });
    await request('patchOrderStatus', 409, { token: buyer.token, path: p('order_id', order.id), body: { status: 'cancelled' } });
    const eligibility = (await request('getProductReviewEligibility', 200, { token: buyer.token, path: p('product_id', product.body.id) })).body;
    assert.equal(eligibility.can_review, true);
    const review = fixtures.review = (await request('createProductReview', 201, { token: buyer.token, path: p('product_id', product.body.id), body: { rating: 5, comment: '' } })).body;
    assert.equal(review.author_name, 'u1');
    await request('patchUser',200,{token:buyer.token,path:p('user_id',buyer.id),body:{full_name:'u2'}});
    const currentAuthors=(await request('listProductReviews',200,{path:p('product_id',product.body.id)})).body;assert.equal(currentAuthors.items[0].author_name,'u2');
    await request('patchUser',200,{token:buyer.token,path:p('user_id',buyer.id),body:{full_name:'u1'}});
    await request('getReview', 200, { token: buyer.token, path: p('review_id', review.id) });
    await request('listReviews', 200, { token: buyer.token });
    await request('patchReview', 200, { token: buyer.token, path: p('review_id', review.id), body: { comment: null } });
    await request('createProductReview', 409, { token: buyer.token, path: p('product_id', product.body.id), body: { rating: 5 } });
    await request('getSellerStatistics', 200, { token: sellerUser.token, path: p('seller_id', seller.id), query: dates });
    for (const id of ['getPlatformReport', 'getOrderDynamicsReport', 'getCategorySalesReport']) await request(id, 200, { token: analyst.token, query: id === 'getPlatformReport' ? {} : dates });

    const validBodies = {
      createCategory: {name: categoryName}, patchCategory: {description:null},
      createSellerProfile: {company_name:'s2'}, patchSeller: {description:null},
      createProduct: {name:'p2',price:'1.00',stock_quantity:1,category_ids:[category.id]}, patchProduct: {name:'p2'},
      createCurrentAddress: {city:'c1',street:'s1',house:'1',zip_code:'1',is_default:false}, patchCurrentAddress: {street:'s2'},
      createCartItem: {product_id:product.body.id,quantity:1}, patchCartItem: {quantity:1},
      checkoutCart: {cart_id:cart.id,address_id:address.id}, patchOrderStatus: {status:'shipped'},
      createProductReview: {rating:5}, patchReview: {comment:null},
    };
    const matrixPaths = {user_id:buyer.id,seller_id:seller.id,category_id:category.id,product_id:product.body.id,address_id:address.id,order_id:order.id,review_id:review.id};
    for (const {operation} of operations(spec)) {
      const access = operation['x-access'] ?? [];
      if (operation.security?.length === 0 || operation.security?.some(v => Object.keys(v).length === 0) || access.includes('authenticated')) continue;
      for (const [role, actor] of [['buyer',buyer],['seller',sellerUser],['admin',admin],['analyst',analyst]]) {
        if (access.includes(role)) continue;
        await request(operation.operationId,403,{token:actor.token,path:matrixPaths,body:validBodies[operation.operationId],
          headers:{'If-Match':managedTag,'Idempotency-Key':randomUUID()},
          query:['getSellerStatistics','getOrderDynamicsReport','getCategorySalesReport'].includes(operation.operationId) ? dates : {}});
      }
    }

    // Every protected operation must reject missing credentials at its real route.
    for (const { operation } of operations(spec)) {
      if (operation.security?.length === 0 || operation.security?.some(v => Object.keys(v).length === 0)) continue;
      if (!operation.security && !spec.security?.length) continue;
      const path = Object.fromEntries(['user_id','seller_id','category_id','product_id','address_id','order_id','review_id'].map(k => [k, 1]));
      await request(operation.operationId, 401, { path });
    }
    await request('deleteReview', 204, { token: buyer.token, path: p('review_id', review.id) });
    const fresh = await request('getProduct', 200, { token: sellerUser.token, path: p('product_id', product.body.id) });
    await request('deleteProduct', 204, { token: sellerUser.token, path: p('product_id', product.body.id), headers: { 'If-Match': fresh.headers.get('etag') } });
    await request('deleteCurrentAddress', 409, { token: buyer.token, path: p('address_id', address.id) });
    const unusedAddress = (await request('createCurrentAddress', 201, { token: buyer.token, body: { city: 'c1', street: 's1', house: '1', zip_code: '1', is_default: false } })).body;
    await request('deleteCurrentAddress', 204, { token: buyer.token, path: p('address_id', unusedAddress.id) });
    await request('deleteCategory', 204, { token: admin.token, path: p('category_id', category.id) });
    await request('deleteSeller', 409, { token: admin.token, path: p('seller_id', seller.id) });
    const unusedSellerUser = await user('s2', 'seller');
    const unusedSeller = (await request('createSellerProfile', 201, { token: unusedSellerUser.token, body: { company_name: 's2', description: '' } })).body;
    await request('deleteSeller', 204, { token: admin.token, path: p('seller_id', unusedSeller.id) });
    await request('revokeCurrentToken', 204, { token: other.token });
    await request('getCurrentUser', 401, { token: other.token });
    await legacy('/api/v1/users/me', 200, { token: other.token });
    await request('deleteUser', 204, { token: admin.token, path: p('user_id', other.id) });
    const expected = operations(spec).map(v => v.operation.operationId).sort();
    const successes = new Set(steps.filter(v => v.passed && v.actualStatus < 300).map(v => v.operationId));
    assert.deepEqual(expected.filter(id => !successes.has(id)), [], 'Missing successful runtime operation coverage');
  } catch (error) { failure = error; }
  await mkdir(artifactDir, { recursive: true });
  const successfulOperations = [...new Set(steps.filter(v => v.passed && v.actualStatus < 300).map(v => v.operationId))].sort();
  const result = { origin, passed: !failure, operationCount: operations(spec).length, successfulOperations, sourceSHA256, servedSHA256, steps, legacySteps, mpaSteps,
    fixtures: Object.fromEntries(Object.entries(fixtures).map(([key,value]) => [key, { id: value.id ?? value.body?.id }])), error: failure?.stack };
  await writeFile(resolve(artifactDir, 'runtime.json'), JSON.stringify(result, null, 2) + '\n');
  if (failure) throw failure;
  return result;
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  runtime().then(r => console.log(`Runtime PASS: ${r.successfulOperations.length}/${r.operationCount} operations, ${r.steps.length} HTTP checks`))
    .catch(error => { console.error(error.stack); process.exitCode = 1; });
}
