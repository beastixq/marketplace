import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { test } from 'node:test';
import { resolve } from 'node:path';
import { once } from 'node:events';
import { root, loadContract } from './check-contract.mjs';
import { createRuntimeRequest } from './runtime.mjs';

const { spec } = await loadContract(resolve(root, 'api/openapi.yaml'));
async function server(t, callback) {
  const app = createServer(callback); app.listen(0, '127.0.0.1'); await once(app, 'listening');
  t.after(() => new Promise(ok => app.close(ok)));
  return `http://127.0.0.1:${app.address().port}`;
}

test('runtime sends actual HTTP parameters and no mock negotiation headers', async t => {
  const origin = await server(t, (req,res) => {
    assert.equal(req.method, 'GET'); assert.equal(req.url, '/api/v2/categories?search=c1&parent=root&page=2');
    assert.equal(req.headers.prefer, undefined); assert.equal(req.headers.authorization, 'Bearer u1');
    res.setHeader('Content-Type','application/json'); res.setHeader('Cache-Control','no-store');
    res.end(JSON.stringify({ items: [], page: 2, limit: 20, has_more: false }));
  });
  const steps = []; const request = createRuntimeRequest(spec, origin, steps);
  const result = await request('listCategories', 200, { token:'u1', query: { search:'c1', parent:'root', page:2 } });
  assert.equal(result.body.page,2); assert.equal(steps.length,1); assert.equal(steps[0].passed,true);
});

test('runtime rejects missing required field on a real HTTP response', async t => {
  const origin = await server(t, (req,res) => {
    res.setHeader('Content-Type','application/json'); res.setHeader('Cache-Control','no-store');
    res.end(JSON.stringify({ items: [], page: 1, limit: 20 }));
  });
  const steps = []; const request = createRuntimeRequest(spec, origin, steps);
  await assert.rejects(request('listCategories',200), /required property 'has_more'/);
  assert.equal(steps[0].passed,false);
});

test('runtime rejects missing required HTTP header independently of valid body', async t => {
  const origin = await server(t, (req,res) => {
    res.setHeader('Content-Type','application/json');
    res.end(JSON.stringify({ items: [], page: 1, limit: 20, has_more: false }));
  });
  await assert.rejects(createRuntimeRequest(spec,origin,[])('getCurrentUser',200), /missing Cache-Control/);
});

test('runtime preserves server status and rejects unexpected success', async t => {
  const origin = await server(t, (req,res) => {res.writeHead(201);res.end('{}');});
  const steps = [];
  await assert.rejects(createRuntimeRequest(spec,origin,steps)('listCategories',200), /status 201, expected 200/);
  assert.equal(steps[0].actualStatus,201);assert.equal(steps[0].passed,false);
});


test('checkout contract accepts plain UUID and rejects quoted or combined values', () => {
  const parameter = spec.components.parameters.IdempotencyKey;
  const pattern = new RegExp(parameter.schema.pattern);
  const key = '26f15be8-7b87-4539-912c-7ebf133fbf13';
  assert.equal(parameter.required, true);
  assert.equal(pattern.test(key), true);
  assert.equal(pattern.test(key.toUpperCase()), true);
  for (const value of ['', 'k1', `"${key}"`, `${key}, ${key}`]) assert.equal(pattern.test(value), false, value);
  assert.equal(parameter.example, key);
});
