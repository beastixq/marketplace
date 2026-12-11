import test from 'node:test';
import assert from 'node:assert/strict';
import { loadContract, operations, dereference } from './check-contract.mjs';
import { checkResponse } from './smoke.mjs';
import * as smokeModule from './smoke.mjs';
import { spawn } from 'node:child_process';
import { createConnection } from 'node:net';
import { readFile, mkdtemp, writeFile, rm } from 'node:fs/promises';
import { resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { pathToFileURL } from 'node:url';
import YAML from 'yaml';
import { setTimeout as delay } from 'node:timers/promises';
import { root } from './check-contract.mjs';

const { spec } = await loadContract();
const page = { items: [{ id: 1, name: 'Электроника', parent_id: null, description: null }], page: 1, limit: 20, has_more: false };
const reply = (body, status = 200, contentType = 'application/json') => new Response(JSON.stringify(body), {
  status, headers: { 'content-type': contentType, 'cache-control': 'no-store', vary: 'Authorization' },
});

async function isolatedSmoke(code, args = []) {
  const child = spawn(process.execPath, ['--input-type=module', '-e', code, ...args], {
    cwd: root, detached: true, stdio: ['ignore', 'pipe', 'pipe'],
  });
  let output = '';
  for (const stream of [child.stdout, child.stderr]) stream.on('data', chunk => { output = (output + chunk).slice(-100000); });
  let timer;
  try {
    return await Promise.race([
      new Promise((ok, fail) => {
        child.once('error', fail);
        child.once('close', (code, signal) => ok({ code, signal, output }));
      }),
      new Promise((_, fail) => { timer = setTimeout(() => fail(new Error(`Smoke timed out: ${output}`)), 15000); }),
    ]);
  } finally {
    clearTimeout(timer);
    try { process.kill(-child.pid, 'SIGTERM'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
    await delay(100);
    try { process.kill(-child.pid, 'SIGKILL'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
  }
}

test('full HTTP smoke keeps transition requests with inline and renamed responses', { timeout: 35000 }, async () => {
  const directory = await mkdtemp(resolve(tmpdir(), 'marketplace-contract-'));
  try {
    for (const shape of ['inline', 'renamed']) {
      const copy = structuredClone(spec);
      // Preserve the exact source boundary when serializing a modified fixture.
      copy.components.schemas.Id.maximum = 9223372036854775807n;
      const op = copy.paths['/api/v2/orders/{order_id}'].patch;
      const response = structuredClone(dereference(copy, op.responses['200']));
      if (shape === 'inline') op.responses['200'] = response;
      else {
        copy.components.responses.EquivalentTransition = response;
        op.responses['200'] = { $ref: '#/components/responses/EquivalentTransition' };
      }
      const filename = resolve(directory, `${shape}.yaml`);
      await writeFile(filename, YAML.stringify(copy));
      const result = await isolatedSmoke(`
        import { smoke } from ${JSON.stringify(pathToFileURL(resolve(root, 'tools/openapi/smoke.mjs')).href)};
        await smoke({contractPath: process.argv[1]}).catch(error => { console.error(error); process.exitCode=error.exitCode??1; });
      `, [filename]);
      assert.equal(result.code, 0, result.output);
      const report = JSON.parse(await readFile(resolve(root, 'artifacts/weblab3/smoke.json'), 'utf8'));
      assert.equal(report.passed, true);
      assert.deepEqual(report.steps.filter(step => step.operationId === 'patchOrderStatus').map(step => step.response.status),
        ['shipped', 'delivered', 'cancelled'], shape);
    }
  } finally { await rm(directory, { recursive: true, force: true }); }
});

test('interrupt during final log write cannot produce a successful report', { timeout: 18000 }, async () => {
  const result = await isolatedSmoke(`
    import fs from 'node:fs/promises';
    import {syncBuiltinESMExports} from 'node:module';
    const original=fs.writeFile;
    fs.writeFile=async (...args) => {
      if(String(args[0]).endsWith('prism.log')) process.emit('SIGINT');
      return original(...args);
    };
    syncBuiltinESMExports();
    const {smoke}=await import(${JSON.stringify(pathToFileURL(resolve(root, 'tools/openapi/smoke.mjs')).href)});
    await smoke().catch(error => { console.error(error.message); process.exitCode=error.exitCode??1; });
  `);
  assert.equal(result.code, 130, result.output);
  const report = JSON.parse(await readFile(resolve(root, 'artifacts/weblab3/smoke.json'), 'utf8'));
  assert.equal(report.passed, false);
  assert.match(report.error, /SIGINT/);
});

test('transition checks always execute three requests and enforce the requested result', async () => {
  assert.equal(typeof smokeModule.runOrderTransitions, 'function', 'transition runner must be independently testable');
  const calls = [];
  const responses = ['shipped', 'delivered', 'cancelled'];
  await smokeModule.runOrderTransitions(async (...args) => {
    calls.push(args);
    return { body: { status: responses.shift() } };
  }, 9001, { seller: 'Bearer seller-demo', buyer: 'Bearer buyer-demo' });
  assert.deepEqual(calls.map(([id, code, name, options]) => [id, code, name, options.path.order_id,
    options.body.status, options.authorization]), [
    ['patchOrderStatus', 200, 'shipped', 9001, 'shipped', 'Bearer seller-demo'],
    ['patchOrderStatus', 200, 'delivered', 9001, 'delivered', 'Bearer seller-demo'],
    ['patchOrderStatus', 200, 'cancelled', 9001, 'cancelled', 'Bearer buyer-demo'],
  ]);
  for (const status of ['pending', 'paid', 'delivered']) {
    await assert.rejects(smokeModule.runOrderTransitions(async () => ({ body: { status } }), 9001,
      { seller: 'Bearer seller-demo', buyer: 'Bearer buyer-demo' }), /status|shipped|transition/);
  }
});

test('interrupting smoke stops its own Prism and records an unsuccessful run', { timeout: 30000 }, async t => {
  for (const [signal, code] of [['SIGINT', 130], ['SIGTERM', 143]]) {
    await t.test(signal, { timeout: 14000 }, async () => {
      const child = spawn(process.execPath, [resolve(root, 'tools/openapi/smoke.mjs')], {
        cwd: root, detached: true, stdio: ['ignore', 'pipe', 'pipe'],
      });
      let output = '';
      child.stdout.on('data', data => { output += data; });
      child.stderr.on('data', data => { output += data; });
      const exited = new Promise(ok => child.once('close', (exitCode, exitSignal) => ok({ exitCode, exitSignal })));
      try {
        const start = Date.now();
        while (!output.includes('1. listCategories -> 200')) {
          if (child.exitCode !== null || child.signalCode !== null) throw new Error(output);
          if (Date.now() - start > 8000) throw new Error(`Smoke readiness timed out: ${output}`);
          await delay(30);
        }
        child.kill(signal);
        const result = await Promise.race([exited, delay(4000).then(() => { throw new Error('Smoke did not stop'); })]);
        assert.deepEqual(result, { exitCode: code, exitSignal: null });
        const listening = await new Promise(ok => {
          const socket = createConnection({ host: '127.0.0.1', port: 4010 });
          socket.once('connect', () => { socket.destroy(); ok(true); });
          socket.once('error', () => ok(false));
        });
        assert.equal(listening, false, 'own Prism must release the port');
        const report = JSON.parse(await readFile(resolve(root, 'artifacts/weblab3/smoke.json'), 'utf8'));
        assert.equal(report.passed, false);
        assert.match(report.error, new RegExp(signal));
      } finally {
        // Only this test's explicitly created process group; never kill a port's owner.
        try { process.kill(-child.pid, 'SIGTERM'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
        await delay(100);
        try { process.kill(-child.pid, 'SIGKILL'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
        await Promise.race([exited, delay(1000)]);
      }
    });
  }
});

test('HTTP checker rejects wrong status, media type and response schema', async () => {
  await assert.rejects(checkResponse(spec, 'listCategories', 200, reply(page, 404)), /status/);
  await assert.rejects(checkResponse(spec, 'listCategories', 200, reply(page, 200, 'text/plain')), /Content-Type/);
  await assert.rejects(checkResponse(spec, 'listCategories', 200, reply({ ...page, limit: 101 })), /maximum/);
  assert.deepEqual(await checkResponse(spec, 'listCategories', 200, reply(page)), page);
});

test('HTTP checker requires declared ETag/Cache-Control headers', async () => {
  // Essential headers must be mandatory in the YAML, not only in this checker.
  for (const { operation } of operations(spec)) {
    for (const responseRef of Object.values(operation.responses)) {
      for (const [name, headerRef] of Object.entries(dereference(spec, responseRef).headers ?? {})) {
        if (['etag', 'cache-control', 'location', 'www-authenticate'].includes(name.toLowerCase())) {
          assert.equal(dereference(spec, headerRef).required, true, `${operation.operationId}/${name}: required`);
        }
      }
    }
  }
  const product = { id: 101, seller_id: 10, name: 'Телефон', description: null, price: '5000.00',
    currency: 'RUB', category_ids: [1], rating: null, available_quantity: 10,
    stock_quantity: 10, reserved_quantity: 0, created_at: '2026-10-01T10:00:00Z' };
  await assert.rejects(checkResponse(spec, 'getProduct', 200, reply(product)), /ETag/);
  const response = new Response(JSON.stringify(product), { status: 200, headers: {
    'content-type': 'application/json', etag: '"product-101-v1"', 'cache-control': 'no-store', vary: 'Authorization',
  } });
  assert.equal((await checkResponse(spec, 'getProduct', 200, response)).stock_quantity, 10);
  const withOptional = structuredClone(spec);
  const definition = structuredClone(dereference(spec, spec.paths['/api/v2/products/{product_id}'].get.responses['200']));
  definition.headers['Optional-Trace'] = { schema: { type: 'string' } };
  withOptional.paths['/api/v2/products/{product_id}'].get.responses['200'] = definition;
  assert.equal((await checkResponse(withOptional, 'getProduct', 200, new Response(JSON.stringify(product), {
    status: 200, headers: { 'content-type': 'application/json', etag: '"product-101-v1"', 'cache-control': 'no-store', vary: 'Authorization' },
  }))).stock_quantity, 10);
});

test('204 response has no body and Problem.status agrees with HTTP', async () => {
  await assert.rejects(checkResponse(spec, 'getProduct', 404, reply({
    type: 'about:blank', title: 'Not found', status: 403, detail: 'Missing', code: 'not_found',
  }, 404, 'application/problem+json')), /Problem.status/);
  await assert.rejects(checkResponse(spec, 'processMockBankCallback', 204, {
    status: 204, headers: new Headers({ 'cache-control': 'no-store' }), text: async () => 'unexpected',
  }), /204/);
});

test('account recovery acceptance has no body regardless of account eligibility', async () => {
  const headers = new Headers({ 'cache-control': 'no-store' });
  assert.equal(await checkResponse(spec, 'requestAccountRecovery', 202, new Response(null, { status: 202, headers })), undefined);
  await assert.rejects(checkResponse(spec, 'requestAccountRecovery', 202, new Response('{}', { status: 202, headers })), /202 must have no body/);
});

test('general Order remains valid for every readable status', async () => {
  const order = {
    id: 9001, buyer_id: 1, seller_id: 10,
    address: { id: 501, city: 'Москва', street: 'Учебная', house: '1', zip_code: '101000', is_default: true },
    status: 'pending', total_amount: '3500.00', currency: 'RUB',
    created_at: '2026-10-13T12:00:00Z', checked_out_at: '2026-10-13T12:00:00Z', payment_expires_at: '2026-10-13T12:02:00Z',
    items: [{ product_id: 101, name: 'Смартфон', quantity: 1, price_at_purchase: '3500.00', line_amount: '3500.00' }],
  };
  for (const status of ['pending', 'paid', 'shipped', 'delivered', 'cancelled']) {
    assert.equal((await checkResponse(spec, 'patchOrderStatus', 200, reply({ ...order, status }))).status, status);
  }
});
