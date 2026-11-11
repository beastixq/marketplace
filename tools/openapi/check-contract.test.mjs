import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { createValidator, checkExamples, checkCoverage, loadContract, dereference, exampleValues, operations, checkExactIdMaximum } from './check-contract.mjs';

// Hand-derived data: scripts must catch invalid nested fields, formats and table links.
const fixture = {
  openapi: '3.1.0',
  components: { schemas: {
    Price: { type: 'string', pattern: '^(?!0\\.00$)(0|[1-9][0-9]*)\\.[0-9]{2}$' },
    Item: { type: 'object', additionalProperties: false, required: ['price', 'created_at'], properties: {
      price: { $ref: '#/components/schemas/Price' },
      created_at: { type: 'string', format: 'date-time' },
    } },
    Patch: { type: 'object', additionalProperties: false, minProperties: 1, properties: {
      comment: { type: ['string', 'null'] },
    } },
  } },
  paths: { '/api/v2/items': { get: {
    operationId: 'listItems', 'x-access': ['guest'], 'x-requirements': ['F-1'], security: [],
    responses: { '200': { content: { 'application/json': {
      schema: { $ref: '#/components/schemas/Item' },
      examples: { good: { value: { price: '3.50', created_at: '2026-10-13T12:00:00Z' } } },
    } } } },
  } } },
};

test('nested $ref and date-time are validated, money is not coerced', () => {
  const validate = createValidator(fixture);
  const schema = { $ref: '#/components/schemas/Item' };
  assert.equal(validate(schema, { price: '3.50', created_at: '2026-10-13T12:00:00Z' }).valid, true);
  for (const price of [3.5, '3.5', '0.00']) {
    assert.equal(validate(schema, { price, created_at: '2026-10-13T12:00:00Z' }).valid, false);
  }
  assert.equal(validate(schema, { price: '3.50', created_at: 'not-a-date' }).valid, false);
  assert.equal(validate(schema, { created_at: '2026-10-13T12:00:00Z' }).valid, false);
});

test('Merge Patch permits optional null, rejects unknown fields and empty patches', () => {
  const validate = createValidator(fixture);
  const schema = { $ref: '#/components/schemas/Patch' };
  assert.equal(validate(schema, { comment: null }).valid, true);
  assert.equal(validate(schema, {}).valid, false);
  assert.equal(validate(schema, { role: 'admin' }).valid, false);
});

test('example checking traverses response schemas and rejects wrong bodies', () => {
  const valid = checkExamples(fixture);
  assert.equal(valid.errors.length, 0);
  assert.ok(valid.count >= 1);
  const broken = structuredClone(fixture);
  broken.paths['/api/v2/items'].get.responses['200'].content['application/json'].examples.good.value.price = 3.5;
  assert.ok(checkExamples(broken).errors.length > 0);
});

test('Problem.status must match the declared HTTP status', () => {
  const broken = structuredClone(fixture);
  broken.paths['/api/v2/items'].get.responses['403'] = { content: { 'application/problem+json': {
    schema: { type: 'object', properties: { status: { type: 'integer' } } },
    examples: { wrong: { value: { status: 404 } } },
  } } };
  assert.ok(checkExamples(broken).errors.some(error => error.includes('status')));
});

test('schema samples/defaults are validated in parameters, headers and media containers', () => {
  for (const where of ['parameter', 'header', 'request', 'response']) {
    const broken = structuredClone(fixture);
    const op = broken.paths['/api/v2/items'].get;
    if (where === 'parameter') {
      op.parameters = [{ name: 'limit', in: 'query', example: 20,
        schema: { type: 'integer', maximum: 100, default: 101, examples: [101] } }];
    } else if (where === 'header') {
      op.responses['200'].headers = { Trace: { example: 'ok',
        schema: { type: 'string', minLength: 2, default: 'x', examples: ['x'] } } };
    } else if (where === 'request') {
      broken.paths['/api/v2/items'].post = { operationId: 'createItem', requestBody: {
        content: { 'application/json': { schema: {
          type: 'object', properties: { price: { type: 'string', default: 3.5 } },
        }, example: { price: '3.50' } } },
      }, responses: {} };
    } else {
      op.responses['200'].content['application/json'].schema = {
        $ref: '#/components/schemas/Item',
        examples: [{ price: 3.5, created_at: '2026-10-13T12:00:00Z' }],
      };
    }
    const checked = checkExamples(broken);
    assert.ok(checked.errors.length > 0, `${where}: invalid schema annotation must be rejected`);
  }
});

test('coverage rejects unknown operations and missing scenario steps', () => {
  const incomplete = '<!-- scenario-map:start -->\n| 1 | 1 | Прочитать | `unknownOperation` |\n<!-- scenario-map:end -->';
  const result = checkCoverage(fixture, incomplete);
  assert.ok(result.errors.some(error => error.includes('unknownOperation')));
  assert.ok(result.errors.some(error => error.includes('2')));
});

test('base64 contentSchema is checked rather than silently treated as an annotation', () => {
  const validate = createValidator(fixture);
  const schema = { type: 'string', contentEncoding: 'base64', contentMediaType: 'application/json',
    contentSchema: { type: 'object', required: ['amount'], properties: { amount: { $ref: '#/components/schemas/Price' } } } };
  assert.equal(validate(schema, 'eyJhbW91bnQiOiIzLjUwIn0=').valid, true);
  assert.equal(validate(schema, 'eyJhbW91bnQiOjMuNX0=').valid, false);
  assert.equal(validate(schema, 'not-base64').valid, false);
});

test('Mock Bank URL-safe base64 keeps padding and validates decoded content', () => {
  const validate = createValidator(fixture);
  const schema = { type: 'string', contentEncoding: 'base64url', contentMediaType: 'application/json',
    contentSchema: { type: 'object', required: ['amount'], properties: { amount: { $ref: '#/components/schemas/Price' } } } };
  assert.equal(validate(schema, 'eyJhbW91bnQiOiIzLjUwIn0=').valid, true);
  assert.equal(validate(schema, 'eyJhbW91bnQiOjMuNX0=').valid, false);
  assert.equal(validate(schema, 'eyJhbW91bnQiOiIzLjUwIn0').valid, false);
});

test('Money represents exact line amount of valid maximum price and quantity', async () => {
  const { spec } = await loadContract();
  const validate = createValidator(spec);
  const product = { name: 'Граничный товар', price: '9999999999.99', stock_quantity: 2147483647, category_ids: [1] };
  const input = { product_id: 101, quantity: 2147483647 };
  assert.equal(validate({ $ref: '#/components/schemas/ProductCreate' }, product).valid, true);
  assert.equal(validate({ $ref: '#/components/schemas/CartItemCreate' }, input).valid, true);
  // Integer cents give the hand-derived product exactly, without float arithmetic.
  const cents = 999999999999n * 2147483647n;
  const lineAmount = `${cents / 100n}.${String(cents % 100n).padStart(2, '0')}`;
  assert.equal(lineAmount, '21474836469978525163.53');
  const item = { ...input, seller_id: 10, name: product.name, unit_price: product.price, line_amount: lineAmount, deleted_at: null };
  assert.equal(validate({ $ref: '#/components/schemas/CartItem' }, item).valid, true);
  for (const amount of ['-1.00', '1.0', '01.00', 1]) {
    assert.equal(validate({ $ref: '#/components/schemas/Money' }, amount).valid, false);
  }
});

test('coverage detects deletion of each required alternative and of all alternatives', async () => {
  const { spec } = await loadContract();
  const markdown = await readFile(new URL('../../docs/openapi-spec.md', import.meta.url), 'utf8');
  assert.deepEqual(checkCoverage(spec, markdown).errors, []);
  const expected = ['1/alt7', '1/alt9', '1/alt11', '2/alt', '3/alt4', '4/alt'];
  const withoutAll = markdown.split('\n').filter(line => !/^\| [1-4] \| alt/.test(line)).join('\n');
  const missingAll = checkCoverage(spec, withoutAll).errors;
  for (const key of expected) {
    assert.ok(missingAll.includes(`Missing scenario alternative ${key}`), key);
    const [scenario, step] = key.split('/');
    const withoutOne = markdown.split('\n').filter(line => !line.startsWith(`| ${scenario} | ${step} |`)).join('\n');
    assert.ok(checkCoverage(spec, withoutOne).errors.includes(`Missing scenario alternative ${key}`), key);
  }
});

test('registration Location identifies the created canonical user', async () => {
  const { spec } = await loadContract();
  const response = dereference(spec, spec.paths['/api/v2/users'].post.responses['201']);
  const user = exampleValues(spec, response.content['application/json'])[0][1];
  const location = dereference(spec, response.headers.Location).example;
  assert.equal(location, `/api/v2/users/${user.id}`);
});

test('PATCH response examples reflect edits and canonical null clearing', async () => {
  const { spec } = await loadContract();
  const cases = [
    ['/api/v2/users/me/addresses/{address_id}', 'changeHouse', 'changeHouse'],
    ['/api/v2/users/{user_id}', 'role', 'role'],
    ['/api/v2/sellers/{seller_id}', 'clearDescription', 'clearDescription'],
    ['/api/v2/reviews/{review_id}', 'edit', 'edit'],
    ['/api/v2/reviews/{review_id}', 'clearComment', 'clearComment'],
  ];
  for (const [path, requestName, responseName] of cases) {
    const op = spec.paths[path].patch;
    const body = dereference(spec, op.requestBody).content['application/merge-patch+json'];
    const patch = exampleValues(spec, body).find(([name]) => name === requestName)[1];
    const response = dereference(spec, op.responses['200']).content['application/json'];
    const result = exampleValues(spec, response).find(([name]) => name === responseName)[1];
    for (const [field, value] of Object.entries(patch)) assert.deepEqual(result[field], value, `${path}/${field}`);
  }
});

test('Lab 3 contract exposes 51 unique operations and current-origin Swagger', async () => {
  const { spec } = await loadContract();
  const ids = operations(spec).map(({ operation }) => operation.operationId);
  assert.equal(ids.length, 51);
  assert.equal(new Set(ids).size, 51);
  assert.equal(spec.servers[0].url, '/');
  const eligibility = spec.paths['/api/v2/products/{product_id}/review-eligibility'].get;
  assert.equal(eligibility.operationId, 'getProductReviewEligibility');
  assert.deepEqual(eligibility['x-access'], ['buyer']);
});

test('price history supports independent optional RFC3339 period bounds', async () => {
  const { spec } = await loadContract();
  const validate = createValidator(spec);
  const operation = spec.paths['/api/v2/products/{product_id}/price-history'].get;
  const parameters = operation.parameters.map(parameter => dereference(spec, parameter));
  assert.deepEqual(parameters.map(parameter => parameter.name), ['page', 'limit', 'date_from', 'date_to']);
  for (const name of ['date_from', 'date_to']) {
    const parameter = parameters.find(parameter => parameter.name === name);
    assert.equal(parameter.in, 'query');
    assert.equal(parameter.required, false);
    assert.equal(validate(parameter.schema, '2026-10-13T12:00:00Z').valid, true);
    assert.equal(validate(parameter.schema, '2026-10-13T15:00:00+03:00').valid, true);
    for (const value of ['', '2026-10-13', '2026-10-13T12:00:00', 'invalid', null]) {
      assert.equal(validate(parameter.schema, value).valid, false, `${name}: ${value}`);
    }
  }
  assert.ok(operation.responses['400']);
});

test('MaxInt64 source is checked without Number rounding', async () => {
  const { source } = await loadContract();
  assert.doesNotThrow(() => checkExactIdMaximum(source));
  for (const replacement of ['9223372036854775808', '9223372036854776000', '9223372036854775806', "'9223372036854775807'"]) {
    assert.throws(() => checkExactIdMaximum(source.replace('maximum: 9223372036854775807', `maximum: ${replacement}`)), /exact integer/);
  }
});

test('new passwords require printable ASCII while login and current password allow legacy Unicode', async () => {
  const { spec } = await loadContract();
  const validate = createValidator(spec);
  const ref = name => ({ $ref: `#/components/schemas/${name}` });
  for (const password of ['12345678', 'a '.repeat(36)]) {
    assert.equal(validate(ref('UserRegistration'), { email: 'p1@example.test', password, full_name: 'p1', role: 'buyer' }).valid, true);
    assert.equal(validate(ref('PasswordPatch'), { current_password: 'я'.repeat(50), new_password: password }).valid, true);
  }
  for (const password of ['1234567', 'a'.repeat(73), 'пароль123', 'abcdefgh\n', 'abcd\u007fefgh']) {
    assert.equal(validate(ref('UserRegistration'), { email: 'p1@example.test', password, full_name: 'p1', role: 'buyer' }).valid, false, password);
    assert.equal(validate(ref('PasswordPatch'), { current_password: 'p1', new_password: password }).valid, false, password);
  }
  assert.equal(validate(ref('Credentials'), { email: 'p1@example.test', password: 'я'.repeat(50) }).valid, true);
});

test('read compatibility preserves strict writes, snapshots and checkout results', async () => {
  const { spec } = await loadContract();
  const validate = createValidator(spec);
  const valid = (name, value) => validate({ $ref: `#/components/schemas/${name}` }, value).valid;
  const user = { ...spec.components.examples.Buyer.value, email: 'p1', full_name: '' };
  assert.equal(valid('User', user), true);
  assert.equal(valid('UserPatch', { email: 'p1' }), false);
  assert.equal(valid('UserPatch', { full_name: '' }), false);
  assert.equal(valid('Seller', { ...spec.components.examples.Seller.value, company_name: '' }), true);
  assert.equal(valid('SellerPatch', { company_name: '' }), false);
  const address = { ...spec.components.examples.Address.value, house: '' };
  assert.equal(valid('Address', address), true);
  const { id: addressId, ...addressInput } = address;
  assert.equal(valid('AddressCreate', addressInput), false);
  assert.equal(valid('OrderAddressSnapshot', address), false);
  const strict = spec.components.examples.PendingPhoneOrder.value;
  const legacy = spec.components.examples.LegacyPhoneOrder.value;
  assert.equal(valid('OrderRead', strict), true);
  assert.equal(valid('OrderRead', legacy), true);
  assert.equal(valid('Order', legacy), false);
  assert.equal(valid('LegacyOrder', strict), false);
  assert.equal(valid('LegacyOrder', { ...legacy, seller_id: null, address: null }), true);
  assert.equal(valid('OrderRead', { ...strict, checked_out_at: null, address }), true);
  assert.equal(valid('OrderRead', { ...strict, checked_out_at: 'invalid' }), false);
  assert.equal(valid('CheckoutResult', { orders: [strict] }), true);
  assert.equal(valid('CheckoutResult', { orders: [legacy] }), false);
  assert.equal(valid('PublicProduct', { ...spec.components.examples.Phone.value, category_ids: [] }), true);
  assert.equal(valid('ProductCreate', { name: 'p1', price: '1.00', stock_quantity: 1, category_ids: [] }), false);
});

test('CategoryPatch, deleted cart items and review author projection are explicit', async () => {
  const { spec } = await loadContract();
  const validate = createValidator(spec);
  const valid = (name, value) => validate({ $ref: `#/components/schemas/${name}` }, value).valid;
  for (const patch of [{ parent_id: null }, { parent_id: 1 }, { description: null }, { name: 'c1' }]) {
    assert.equal(valid('CategoryPatch', patch), true);
  }
  for (const patch of [{}, { name: null }, { parent_id: 0 }, { id: 1 }]) assert.equal(valid('CategoryPatch', patch), false);
  const item = spec.components.examples.PhoneCartItem.value;
  assert.equal(valid('CartItem', { ...item, deleted_at: '2026-11-10T12:00:00Z' }), true);
  const { deleted_at, ...missing } = item;
  assert.equal(valid('CartItem', missing), false);
  assert.equal(valid('Review', { ...spec.components.examples.Review.value, author_name: '' }), false);
  assert.equal(valid('ReviewEligibility', { can_review: false }), true);
  assert.equal(valid('ReviewEligibility', { can_review: true, author_id: 1 }), false);
  for (const [path, method] of [['/api/v2/users/me/cart/items', 'post'], ['/api/v2/users/me/cart/items/{product_id}', 'patch']]) {
    const response = dereference(spec, spec.paths[path][method].responses['409']);
    const examples = exampleValues(spec, response.content['application/problem+json']);
    assert.ok(examples.some(([, value]) => value.code === 'insufficient_stock'));
  }
});
