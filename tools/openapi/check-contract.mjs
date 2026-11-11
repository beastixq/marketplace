import { readFile, mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { resolve } from 'node:path';
import { createHash } from 'node:crypto';
import Ajv2020 from 'ajv/dist/2020.js';
import addFormats from 'ajv-formats';
import YAML from 'yaml';

export const root = fileURLToPath(new URL('../../', import.meta.url));
const schemaId = 'urn:marketplace:weblab2:schemas';
const methods = new Set(['get', 'post', 'put', 'patch', 'delete', 'head', 'options']);
export function operations(spec) {
  return Object.entries(spec.paths ?? {}).flatMap(([path, item]) =>
    Object.entries(item).filter(([method]) => methods.has(method))
      .map(([method, operation]) => ({ path, method, operation, item })));
}

export function dereference(spec, value) {
  const seen = new Set();
  while (value && typeof value === 'object' && '$ref' in value) {
    const ref = value.$ref;
    if (!ref.startsWith('#/') || seen.has(ref)) throw new Error(`Unsupported/cyclic reference: ${ref}`);
    seen.add(ref);
    value = ref.slice(2).split('/').reduce((node, key) => node?.[key.replaceAll('~1', '/').replaceAll('~0', '~')], spec);
    if (value === undefined) throw new Error(`Unresolved reference: ${ref}`);
  }
  return value;
}

function jsonSchema(value) {
  if (Array.isArray(value)) return value.map(jsonSchema);
  if (!value || typeof value !== 'object') return value;
  return Object.fromEntries(Object.entries(value).map(([key, child]) => {
    if (key === '$ref' && typeof child === 'string' && child.startsWith('#/components/schemas/')) {
      return [key, `${schemaId}#/$defs/${child.slice('#/components/schemas/'.length)}`];
    }
    return [key, jsonSchema(child)];
  }));
}

export function createValidator(spec) {
  const ajv = new Ajv2020({ allErrors: true, strict: true, allowUnionTypes: true, validateFormats: true });
  addFormats(ajv);
  // int64 is an OAS number format, not one of ajv-formats' string formats.
  ajv.addFormat('int64', { type: 'number', validate: Number.isInteger });
  ajv.addSchema({ $id: schemaId, $defs: jsonSchema(spec.components?.schemas ?? {}) });
  const compiled = new Map();
  function validate(schema, data) {
    const key = JSON.stringify(schema);
    if (!compiled.has(key)) compiled.set(key, ajv.compile(jsonSchema(schema)));
    const checker = compiled.get(key);
    const valid = checker(data);
    const errors = valid ? [] : checker.errors.map(error => `${error.instancePath || '/'} ${error.keyword}: ${error.message}`);
    // JSON Schema contentSchema is annotational; the API's base64 JSON needs an explicit second validation.
    function checkContent(current, value, path) {
      current = dereference(spec, current);
      if (!current || typeof current !== 'object') return;
      if (['base64', 'base64url'].includes(current.contentEncoding) && current.contentSchema && typeof value === 'string') {
        try {
          const normalized = current.contentEncoding === 'base64url' ? value.replaceAll('-', '+').replaceAll('_', '/') : value;
          const decoded = Buffer.from(normalized, 'base64');
          if (decoded.toString('base64') !== normalized) throw new Error('non-canonical padded base64');
          const result = validate(current.contentSchema, JSON.parse(decoded.toString('utf8')));
          errors.push(...result.errors.map(error => `${path} decoded: ${error}`));
        } catch (error) { errors.push(`${path} decoded: ${error.message}`); }
      }
      if (value && typeof value === 'object' && !Array.isArray(value)) {
        for (const [name, child] of Object.entries(current.properties ?? {})) {
          if (Object.hasOwn(value, name)) checkContent(child, value[name], `${path}/${name}`);
        }
      }
      if (Array.isArray(value) && current.items) value.forEach((item, index) => checkContent(current.items, item, `${path}/${index}`));
      for (const child of current.allOf ?? []) checkContent(child, value, path);
    }
    checkContent(schema, data, '');
    return { valid: errors.length === 0, errors };
  }
  return validate;
}

export function exampleValues(spec, node) {
  const values = [];
  if (Object.hasOwn(node, 'example')) values.push(['example', node.example]);
  for (const [name, entry] of Object.entries(node.examples ?? {})) {
    const example = dereference(spec, entry);
    if (!Object.hasOwn(example, 'value')) throw new Error(`Example ${name} must have an inline value`);
    values.push([name, example.value]);
  }
  return values;
}

export function checkExamples(spec) {
  const validate = createValidator(spec);
  const errors = [];
  let count = 0;
  function sample(schema, data, label, status) {
    count++;
    try {
      const result = validate(schema, data);
      errors.push(...result.errors.map(error => `${label}: ${error}`));
      if (status && data?.status !== undefined && Number(status) !== data.status) {
        errors.push(`${label}: Problem.status ${data.status} != HTTP status ${status}`);
      }
    } catch (error) { errors.push(`${label}: ${error.message}`); }
  }
  function container(node, label, status, required = true) {
    node = dereference(spec, node);
    if (!node.schema) { errors.push(`${label}: missing schema`); return; }
    const values = exampleValues(spec, node);
    if (required && values.length === 0) errors.push(`${label}: missing examples`);
    values.forEach(([name, data]) => sample(node.schema, data, `${label}/${name}`, status));
    schemaSamples(node.schema, `${label}/schema`);
  }
  function schemaSamples(schema, label, ancestors = new Set()) {
    if (!schema || typeof schema !== 'object') return;
    if (ancestors.has(schema)) return;
    const branch = new Set([...ancestors, schema]);
    (schema.examples ?? []).forEach((data, index) => sample(schema, data, `${label}/examples/${index}`));
    if (Object.hasOwn(schema, 'default')) sample(schema, schema.default, `${label}/default`);
    // Schema $ref siblings are meaningful in OAS 3.1: inspect both the wrapper and its target.
    if (schema.$ref) schemaSamples(dereference(spec, { $ref: schema.$ref }), `${label}/ref`, branch);
    for (const [name, child] of Object.entries(schema.properties ?? {})) schemaSamples(child, `${label}/${name}`, branch);
    if (schema.items) schemaSamples(schema.items, `${label}/items`, branch);
    for (const keyword of ['allOf', 'oneOf', 'anyOf']) (schema[keyword] ?? []).forEach((child, index) => schemaSamples(child, `${label}/${keyword}/${index}`, branch));
  }
  for (const [name, schema] of Object.entries(spec.components?.schemas ?? {})) {
    // Compile every schema, even if it has no own examples or no current references.
    try { validate(schema, undefined); } catch (error) { errors.push(`schema/${name}: ${error.message}`); }
    schemaSamples(schema, `schema/${name}`);
  }
  for (const { operation, item } of operations(spec)) {
    const id = operation.operationId;
    for (const parameter of [...(item.parameters ?? []), ...(operation.parameters ?? [])]) container(parameter, `${id}/parameter`);
    if (operation.requestBody) {
      const body = dereference(spec, operation.requestBody);
      for (const [media, entry] of Object.entries(body.content ?? {})) container(entry, `${id}/request/${media}`);
    }
    for (const [status, reference] of Object.entries(operation.responses ?? {})) {
      const response = dereference(spec, reference);
      if (status === '204' && response.content) errors.push(`${id}/204: body is forbidden`);
      for (const [name, header] of Object.entries(response.headers ?? {})) container(header, `${id}/${status}/header/${name}`);
      for (const [media, entry] of Object.entries(response.content ?? {})) {
        container(entry, `${id}/${status}/${media}`, media === 'application/problem+json' ? status : undefined);
      }
    }
  }
  return { count, errors };
}

export function checkCoverage(spec, markdown) {
  const errors = [];
  const ops = operations(spec);
  const ids = new Set();
  const roles = new Set();
  const requirements = new Set();
  for (const { path, operation } of ops) {
    const id = operation.operationId;
    if (!path.startsWith('/api/v2/')) errors.push(`Unversioned path: ${path}`);
    if (!id || ids.has(id)) errors.push(`Missing/duplicate operationId: ${id}`);
    ids.add(id);
    if (!markdown.includes(id)) errors.push(`Registry misses operationId ${id}`);
    for (const role of operation['x-access'] ?? []) roles.add(role);
    for (const requirement of operation['x-requirements'] ?? []) requirements.add(requirement);
    if (!operation['x-access']?.length || !operation['x-requirements']?.length) errors.push(`${id}: access/requirements missing`);
  }
  for (const role of ['guest', 'buyer', 'seller', 'admin', 'analyst']) if (!roles.has(role)) errors.push(`Role missing: ${role}`);
  for (const requirement of ['F-1', 'F-2', 'F-3', 'F-4', 'F-5', 'F-6']) if (!requirements.has(requirement)) errors.push(`Requirement missing: ${requirement}`);
  const table = markdown.split('<!-- scenario-map:start -->')[1]?.split('<!-- scenario-map:end -->')[0] ?? '';
  const seen = new Set();
  let count = 0;
  for (const line of table.split('\n')) {
    const cells = line.split('|').map(cell => cell.trim());
    if (!/^[1-4]$/.test(cells[1] ?? '')) continue;
    count++;
    const step = `${cells[1]}/${cells[2]}`;
    if (seen.has(step)) errors.push(`Duplicate scenario step: ${step}`);
    seen.add(step);
    const mapped = [...(cells[4] ?? '').matchAll(/`([^`]+)`/g)].map(match => match[1]);
    mapped.forEach(id => { if (!ids.has(id)) errors.push(`Unknown operationId ${id} in ${step}`); });
    if (!mapped.length && !cells[3]?.includes('нет API-операции')) errors.push(`${step}: interface-only step must be explicit`);
  }
  for (const [scenario, last] of [[1, 11], [2, 9], [3, 6], [4, 5]]) {
    for (let step = 1; step <= last; step++) if (!seen.has(`${scenario}/${step}`)) errors.push(`Missing scenario step ${scenario}/${step}`);
  }
  for (const key of ['1/alt7', '1/alt9', '1/alt11', '2/alt', '3/alt4', '4/alt']) {
    if (!seen.has(key)) errors.push(`Missing scenario alternative ${key}`);
  }
  return { count, operations: ops.length, errors };
}

export async function loadContract(path = resolve(root, 'api/openapi.yaml')) {
  const source = await readFile(path, 'utf8');
  checkExactIdMaximum(source);
  return { source, spec: YAML.parse(source) };
}

// Number rounds int64 boundaries. Read this scalar as BigInt before passing
// the remaining JSON Schema to Ajv, whose numeric representation is Number.
export function checkExactIdMaximum(source) {
  const exact = YAML.parseDocument(source, { intAsBigInt: true })
    .getIn(['components', 'schemas', 'Id', 'maximum']);
  if (exact !== 9223372036854775807n) {
    throw new Error('Id.maximum must be the exact integer 9223372036854775807');
  }
}

async function main() {
  const mode = process.argv[2];
  if (!['examples', 'coverage'].includes(mode)) throw new Error('Usage: node check-contract.mjs examples|coverage [--snapshot]');
  const { source, spec } = await loadContract();
  const result = mode === 'examples' ? checkExamples(spec) : checkCoverage(spec, await readFile(resolve(root, 'docs/openapi-spec.md'), 'utf8'));
  const artifacts = resolve(root, 'artifacts/weblab3');
  await mkdir(artifacts, { recursive: true });
  const report = { mode, checked_at: new Date().toISOString(), sha256: createHash('sha256').update(source).digest('hex'), ...result };
  await writeFile(resolve(artifacts, `${mode}.json`), `${JSON.stringify(report, null, 2)}\n`);
  if (process.argv.includes('--snapshot')) {
    // Exclusive create: later checks must never overwrite evidence of the first revision.
    await writeFile(resolve(artifacts, 'openapi.before-review.yaml'), source, { flag: 'wx' });
  }
  if (result.errors.length) {
    console.error(result.errors.join('\n'));
    process.exitCode = 1;
  } else console.log(`${mode}: PASS (${result.count} checked${result.operations ? `; ${result.operations} operations` : ''}); sha256 ${report.sha256}`);
}
if (process.argv[1] && import.meta.url === pathToFileURL(resolve(process.argv[1])).href) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
