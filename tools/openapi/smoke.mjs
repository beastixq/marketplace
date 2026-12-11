import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createServer } from 'node:net';
import { mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { createHash } from 'node:crypto';
import { root, loadContract, operations, createValidator, dereference, exampleValues } from './check-contract.mjs';

const validators = new WeakMap();
function validator(spec) {
  if (!validators.has(spec)) validators.set(spec, createValidator(spec));
  return validators.get(spec);
}
function endpoint(spec, id) {
  const found = operations(spec).find(entry => entry.operation.operationId === id);
  if (!found) throw new Error(`Unknown operationId: ${id}`);
  return found;
}
function valid(spec, schema, data, label) {
  const checked = validator(spec)(schema, data);
  if (!checked.valid) throw new Error(`${label}: ${checked.errors.join('; ')}`);
}

export async function checkResponse(spec, id, status, response) {
  if (response.status !== status) throw new Error(`${id}: status ${response.status}, expected ${status}`);
  const reference = endpoint(spec, id).operation.responses[String(status)];
  if (!reference) throw new Error(`${id}: undeclared status ${status}`);
  const definition = dereference(spec, reference);
  for (const [name, headerRef] of Object.entries(definition.headers ?? {})) {
    const header = dereference(spec, headerRef);
    const value = response.headers.get(name);
    if (value === null) {
      if (header.required) throw new Error(`${id}: missing ${name}`);
      continue;
    }
    valid(spec, header.schema, value, `${id}/${name}`);
  }
  const text = await response.text();
  if (status === 204 || !definition.content) {
    if (text !== '') throw new Error(`${id}: ${status} must have no body`);
    return undefined;
  }
  const media = response.headers.get('content-type')?.split(';')[0].trim().toLowerCase();
  const content = definition.content?.[media];
  if (!content) throw new Error(`${id}: unexpected Content-Type ${media}`);
  const body = JSON.parse(text);
  valid(spec, content.schema, body, `${id}/response schema`);
  if (media === 'application/problem+json' && body.status !== status) throw new Error(`${id}: Problem.status != HTTP status`);
  return body;
}

export async function runOrderTransitions(request, orderId, authorization) {
  for (const status of ['shipped', 'delivered', 'cancelled']) {
    const transitioned = (await request('patchOrderStatus', 200, status, {
      path: { order_id: orderId }, body: { status },
      authorization: status === 'cancelled' ? authorization.buyer : authorization.seller,
    })).body;
    assert.equal(transitioned.status, status, 'transition response status must match the requested result');
  }
}

async function assertPortFree(port) {
  const probe = createServer();
  await new Promise((ok, fail) => {
    probe.once('error', fail);
    probe.listen(port, '127.0.0.1', ok);
  });
  await new Promise((ok, fail) => probe.close(error => error ? fail(error) : ok()));
}

export async function smoke({ contractPath = resolve(root, 'api/openapi.yaml') } = {}) {
  const { spec, source } = await loadContract(contractPath);
  const origin = 'http://127.0.0.1:4010';
  await assertPortFree(4010); // Never reuse or kill someone else's server.
  const artifacts = resolve(root, 'artifacts/weblab3');
  await mkdir(artifacts, { recursive: true });
  const child = spawn(resolve(root, 'tools/openapi/node_modules/.bin/prism'), [
    'mock', contractPath, '--host', '127.0.0.1', '--port', '4010',
  ], { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] });
  let log = '';
  let spawnError;
  child.on('error', error => { spawnError = error; });
  const closed = new Promise(ok => child.once('close', ok));
  for (const stream of [child.stdout, child.stderr]) stream.on('data', chunk => { log = (log + chunk).slice(-1_000_000); });
  const steps = [];
  let failure;
  let authorization = 'Bearer mock-only-not-a-real-jwt';
  const interrupted = new AbortController();
  const onSignal = signal => {
    const error = new Error(`Interrupted by ${signal}`);
    error.exitCode = signal === 'SIGINT' ? 130 : 143;
    failure ??= error;
    interrupted.abort(error);
  };
  const onInterrupt = () => onSignal('SIGINT');
  const onTerminate = () => onSignal('SIGTERM');
  process.once('SIGINT', onInterrupt);
  process.once('SIGTERM', onTerminate);
  try {
    let ready = false;
    for (let attempt = 0; attempt < 100; attempt++) {
      interrupted.signal.throwIfAborted();
      if (spawnError) throw spawnError;
      if (child.exitCode !== null || child.signalCode !== null) throw new Error(`Prism exited with ${child.exitCode ?? child.signalCode}: ${log.slice(-1500)}`);
      try {
        const response = await fetch(`${origin}/api/v2/categories`, {
          signal: AbortSignal.any([interrupted.signal, AbortSignal.timeout(500)]),
        });
        if (response.status === 200) { ready = true; break; }
      } catch { /* Bounded startup polling of our own child. */ }
      await delay(100, undefined, { signal: interrupted.signal });
    }
    if (!ready) throw new Error('Prism did not start within 10 seconds');

    async function request(id, status, example, options = {}) {
      interrupted.signal.throwIfAborted();
      const { path, method, operation, item } = endpoint(spec, id);
      const headers = { Accept: status >= 400 ? 'application/problem+json' : 'application/json',
        Prefer: `code=${status}${example ? `, example=${example}` : ''}`, ...options.headers };
      const suppliedAuthorization = Object.hasOwn(options, 'authorization') ? options.authorization : authorization;
      if ((operation.security ?? spec.security)?.some(rule => rule.bearerAuth) && suppliedAuthorization) {
        headers.Authorization = suppliedAuthorization;
      }
      let target = path;
      const query = new URLSearchParams();
      for (const paramRef of [...(item.parameters ?? []), ...(operation.parameters ?? [])]) {
        const param = dereference(spec, paramRef);
        let value;
        if (param.in === 'path') {
          value = options.path?.[param.name];
          target = target.replace(`{${param.name}}`, String(value));
        } else if (param.in === 'query') {
          value = options.query?.[param.name];
          if (value !== undefined) query.set(param.name, Array.isArray(value) ? value.join(',') : String(value));
        } else if (param.in === 'header') value = headers[param.name];
        if (value === undefined && param.required) throw new Error(`${id}: request misses ${param.name}`);
        if (value !== undefined) valid(spec, param.schema, value, `${id}/request/${param.name}`);
      }
      let body;
      if (operation.requestBody) {
        const definition = dereference(spec, operation.requestBody);
        const [media, content] = Object.entries(definition.content)[0];
        headers['Content-Type'] = media;
        const selected = exampleValues(spec, content).find(([name]) => name === options.requestExample)?.[1];
        body = options.body ?? selected;
        if (body === undefined) throw new Error(`${id}: no request example/body`);
        valid(spec, content.schema, body, `${id}/request body`);
      }
      const url = `${origin}${target}${query.size ? `?${query}` : ''}`;
      const response = await fetch(url, { method: method.toUpperCase(), headers,
        body: body === undefined ? undefined : JSON.stringify(body),
        signal: AbortSignal.any([interrupted.signal, AbortSignal.timeout(5000)]) });
      const rawBody = await response.clone().text();
      const result = await checkResponse(spec, id, status, response);
      const definition = dereference(spec, operation.responses[String(status)]);
      if (example && status !== 204) {
        const media = status >= 400 ? 'application/problem+json' : 'application/json';
        const expected = exampleValues(spec, definition.content[media]).find(([name]) => name === example)?.[1];
        if (expected === undefined) throw new Error(`${id}: missing response example ${example}`);
        assert.deepEqual(result, expected, `${id}: Prism must return the selected declared example`);
      }
      steps.push({ operationId: id, method: method.toUpperCase(), path: target, status,
        example, request: body, response: rawBody ? JSON.parse(rawBody) : null,
        headers: Object.fromEntries(response.headers), forced_error_example: status >= 400 });
      console.log(`${steps.length}. ${id} -> ${status}${example ? ` (${example})` : ''}`);
      return { body: result, headers: response.headers };
    }

    const page = { page: 1, limit: 20 };
    const categories = (await request('listCategories', 200, 'electronics', { query: page, authorization: null })).body;
    assert.equal(categories.items[0].id, 1);
    const catalog = (await request('listProducts', 200, 'checkoutCatalog', { query: { ...page, category_ids: [categories.items[0].id] }, authorization: null })).body;
    assert.deepEqual(catalog.items.map(product => product.id), [101, 202]);
    const phone = (await request('getProduct', 200, 'phone', { path: { product_id: catalog.items[0].id }, authorization: null })).body;
    assert.equal(Object.hasOwn(phone, 'stock_quantity'), false);
    assert.equal(Object.hasOwn(phone, 'reserved_quantity'), false);
    await request('listProductPriceHistory', 200, 'reduction', { path: { product_id: phone.id }, query: page });
    for (const bounds of [
      { date_from: '2026-10-13T00:00:00Z' },
      { date_to: '2026-10-14T00:00:00Z' },
      { date_from: '2026-10-13T00:00:00Z', date_to: '2026-10-14T00:00:00Z' },
    ]) {
      await request('listProductPriceHistory', 200, 'reduction', {
        path: { product_id: phone.id }, query: { ...page, ...bounds },
      });
    }
    const token = (await request('issueToken', 201, 'buyer', { requestExample: 'buyer' })).body;
    authorization = `Bearer ${token.access_token}`;
    const eligibility = (await request('getProductReviewEligibility', 200, 'eligible', { path: { product_id: phone.id } })).body;
    assert.equal(eligibility.can_review, true);
    await request('getProductReviewEligibility', 200, 'ineligible', { path: { product_id: phone.id } });
    await request('createCartItem', 201, 'phone', { body: { product_id: phone.id, quantity: 1 } });
    const caseCatalog = (await request('listProducts', 200, 'checkoutCatalog', { query: { ...page, name: 'Чехол' } })).body;
    const caseProduct = (await request('getProduct', 200, 'case', { path: { product_id: caseCatalog.items.find(product => product.id === 202).id } })).body;
    await request('createCartItem', 201, 'case', { body: { product_id: caseProduct.id, quantity: 1 } });
    await request('getCurrentCart', 200, 'beforeQuantity');
    await request('patchCartItem', 200, 'threeCases', { path: { product_id: caseProduct.id }, body: { quantity: 3 } });
    const cart = (await request('getCurrentCart', 200, 'ready')).body;
    assert.equal(cart.id, 700);
    assert.equal(cart.items.find(item => item.product_id === caseProduct.id).quantity, 3);
    await request('listCurrentAddresses', 200, 'empty', { query: page });
    const address = (await request('createCurrentAddress', 201, 'defaultAddress', { requestExample: 'defaultAddress' })).body;
    await request('listCurrentAddresses', 200, 'own', { query: page });
    const key = '26f15be8-7b87-4539-912c-7ebf133fbf13';
    const checkoutOptions = { body: { cart_id: cart.id, address_id: address.id }, headers: { 'Idempotency-Key': key } };
    const orders = (await request('checkoutCart', 201, 'twoSellers', checkoutOptions)).body.orders;
    assert.deepEqual(orders.map(order => [order.id, order.seller_id, order.total_amount]), [[9001, 10, '3500.00'], [9002, 20, '900.00']]);
    assert.equal(orders[0].address.id, address.id);
    assert.equal(orders[1].items[0].quantity, 3);
    const originalAddress = structuredClone(orders[0].address);
    const changedAddress = (await request('patchCurrentAddress', 200, 'changeHouse', {
      path: { address_id: address.id }, body: { house: '2' },
    })).body;
    assert.equal(changedAddress.house, '2');
    await request('listOrders', 200, 'pending', { query: page });
    for (const [index, name] of ['phone', 'case'].entries()) {
      const order_id = orders[index].id;
      const pendingOrder = (await request('getOrder', 200, index ? 'pendingCase' : 'pendingPhone', { path: { order_id } })).body;
      assert.deepEqual(pendingOrder.address, originalAddress, 'chosen order example keeps its checkout address snapshot');
      const link = (await request('getOrderPaymentLink', 200, name, { path: { order_id } })).body;
      assert.equal(link.expires_at, orders[index].payment_expires_at);
      const callbackToken = new URL(link.payment_url).searchParams.get('token');
      const decoded = JSON.parse(Buffer.from(callbackToken, 'base64').toString('utf8'));
      assert.equal(decoded.order_id, order_id);
      assert.equal(decoded.amount, orders[index].total_amount);
      // Mock Bank HTML click is intentionally not a REST request to Prism.
      await request('processMockBankCallback', 204, undefined, { body: { token: callbackToken } });
      await request('getOrder', 200, index ? 'paidCase' : 'paidPhone', { path: { order_id } });
    }

    // Contract examples of full Product CRUD, not persistence/concurrency assertions.
    const sellerAuthorization = 'Bearer mock-only-seller';
    const adminAuthorization = 'Bearer mock-only-admin';
    const created = await request('createProduct', 201, 'created', { requestExample: 'phone', authorization: sellerAuthorization });
    const managed = await request('getProduct', 200, 'managed', { path: { product_id: created.body.id }, authorization: sellerAuthorization });
    const administered = await request('getProduct', 200, 'managed', { path: { product_id: created.body.id }, authorization: adminAuthorization });
    assert.equal(administered.body.stock_quantity, 10);
    assert.equal(administered.body.reserved_quantity, 0);
    for (const actor of [null, authorization, 'Bearer mock-only-analyst', 'Bearer mock-only-other-seller']) {
      const publicProduct = (await request('getProduct', 200, 'publicCurrent', {
        path: { product_id: created.body.id }, authorization: actor,
      })).body;
      assert.equal(Object.hasOwn(publicProduct, 'stock_quantity'), false);
      assert.equal(Object.hasOwn(publicProduct, 'reserved_quantity'), false);
      assert.equal(publicProduct.price, managed.body.price);
    }
    const patched = await request('patchProduct', 200, 'priceAndCategories', {
      path: { product_id: created.body.id }, requestExample: 'priceAndCategories', headers: { 'If-Match': managed.headers.get('etag') },
      authorization: sellerAuthorization,
    });
    assert.equal(patched.body.price, '3500.00');
    assert.equal(patched.body.stock_quantity, managed.body.stock_quantity);
    await request('deleteProduct', 204, undefined, { path: { product_id: created.body.id }, headers: { 'If-Match': patched.headers.get('etag') }, authorization: sellerAuthorization });

    // Prefer forces examples: these check error shapes/headers, NOT the causes/authorization.
    await request('listUsers', 401, 'unauthorized', { query: page });
    await request('patchProduct', 403, 'forbidden', { path: { product_id: 101 },
      body: { price: '3500.00' }, headers: { 'If-Match': '"product-101-v1"' } });
    await request('getProduct', 404, 'notFound', { path: { product_id: 9999 } });
    await request('checkoutCart', 409, 'insufficientStock', checkoutOptions);
    await request('getOrderPaymentLink', 410, 'paymentExpired', { path: { order_id: 9001 } });
    const patchOptions = { path: { product_id: 101 }, requestExample: 'priceAndCategories', headers: { 'If-Match': '"product-101-v0"' } };
    await request('patchProduct', 412, 'staleProduct', patchOptions);
    await request('createProductReview', 422, 'validation', { path: { product_id: 101 }, requestExample: 'deliveredPurchase' });
    await request('createCartItem', 409, 'insufficientStock', { body: { product_id: 101, quantity: 2147483647 } });
    await request('patchCartItem', 409, 'insufficientStock', { path: { product_id: 101 }, body: { quantity: 2147483647 } });
    const legacy = (await request('getOrder', 200, 'legacy', { path: { order_id: 8001 } })).body;
    assert.equal(legacy.checked_out_at, null);
    await request('patchProduct', 428, 'missingIfMatch', patchOptions);
    await runOrderTransitions(request, 9001, { buyer: authorization, seller: 'Bearer mock-only-seller' });
  } catch (error) {
    failure = interrupted.signal.aborted ? interrupted.signal.reason : error;
    throw failure;
  } finally {
    try {
      if (child.exitCode === null && child.signalCode === null) {
        child.kill('SIGTERM');
        await Promise.race([closed, delay(2000)]);
        if (child.exitCode === null && child.signalCode === null) child.kill('SIGKILL');
      }
      await closed;
      await writeFile(resolve(artifacts, 'prism.log'), log);
      const writeReport = () => writeFile(resolve(artifacts, 'smoke.json'), `${JSON.stringify({
        checked_at: new Date().toISOString(), sha256: createHash('sha256').update(source).digest('hex'),
        mode: 'static-contract-examples-not-business-logic', passed: !failure, error: failure?.message, steps,
      }, null, 2)}\n`);
      const reportedFailure = failure;
      await writeReport();
      if (failure !== reportedFailure) await writeReport();
    } finally {
      process.removeListener('SIGINT', onInterrupt);
      process.removeListener('SIGTERM', onTerminate);
    }
  }
  if (failure) throw failure;
  console.log(`smoke: PASS (${steps.length} requests); own Prism stopped`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  smoke().catch(error => { console.error(`smoke: FAIL: ${error.message}`); process.exitCode = error.exitCode ?? 1; });
}
