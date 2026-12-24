// Run with: node --test scripts/release.test.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { apiEnv, apiInstancePolicy, collectorEnv, parseEnv, pipelinePolicies, processorEnv, render, resolveSettings, schedulerInput, webEnv } from './release.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const base = { DEPLOY_AWS_REGION: 'ap-south-1', DEPLOY_PUBLIC_FQDN: 'UrbanPulse.Example.org', DEPLOY_API_PRIVATE_IP: '10.42.2.10' };

test('parseEnv keeps only requested keys and strips quotes', () => {
  const env = parseEnv('# c\nOPENAQ_API_KEY=secret\nDEPLOY_A="x y"\n DEPLOY_B = z \nbad line\n', (k) => k.startsWith('DEPLOY_'));
  assert.deepEqual(env, { DEPLOY_A: 'x y', DEPLOY_B: 'z' });
});

test('defaults follow the integration standard', () => {
  const { settings, problems } = resolveSettings(base);
  assert.deepEqual(problems, []);
  assert.equal(settings.fqdn, 'urbanpulse.example.org');
  assert.equal(settings.authTable, 'urbanpulse-dev-auth');
  assert.equal(settings.trustedProxies, '10.42.1.0/24');
  assert.equal(settings.tlsCert, '/etc/letsencrypt/live/urbanpulse.example.org/fullchain.pem');
});

test('unsafe settings are rejected', () => {
  for (const [name, value] of [
    ['DEPLOY_API_PRIVATE_IP', '54.1.2.3'],
    ['DEPLOY_PUBLIC_FQDN', 'https://x.example.org'],
    ['DEPLOY_TRUSTED_PROXY_CIDRS', '0.0.0.0/0'],
    ['DEPLOY_ARCH', 'x86'],
    ['DEPLOY_AUTH_TABLE', 'bad table'],
    ['DEPLOY_TLS_CERT', 'relative/cert.pem'],
    ['DEPLOY_AWS_ACCOUNT_ID', '12'],
  ]) {
    assert.ok(resolveSettings({ ...base, [name]: value }).problems.length > 0, `${name}=${value}`);
  }
  assert.ok(resolveSettings({ ...base, DEPLOY_DATA_BUCKET: 'b' }).problems.length > 0, 'processor needs owner and queue');
});

test('api env pairs catalog and telemetry, and never carries source keys', () => {
  const plain = apiEnv(resolveSettings(base).settings);
  assert.equal(plain.APP_ENV, 'dev');
  assert.equal(plain.APP_ORIGIN, 'https://urbanpulse.example.org');
  assert.equal(plain.LIVE_CATALOG_PATH, undefined);
  assert.equal(plain.TELEMETRY_TABLE, undefined);
  const withCatalog = apiEnv(resolveSettings({ ...base, DEPLOY_LIVE_CATALOG_FILE: 'ingestion/testdata/catalog.fixture.json' }).settings);
  assert.equal(withCatalog.LIVE_CATALOG_PATH, '/etc/urbanpulse/catalog/catalog.fixture.json');
  assert.equal(withCatalog.TELEMETRY_TABLE, 'urbanpulse-dev-telemetry');
  for (const env of [plain, withCatalog, webEnv()]) {
    assert.ok(!Object.keys(env).some((k) => k.includes('OPENAQ') || k.startsWith('VITE_') || k.startsWith('AWS_ACCESS')));
  }
});

test('processor env and IAM policy are optional', () => {
  assert.equal(processorEnv(resolveSettings(base).settings), null);
  assert.equal(apiInstancePolicy(resolveSettings(base).settings), null);
  const policy = apiInstancePolicy(resolveSettings({ ...base, DEPLOY_AWS_ACCOUNT_ID: '123456789012' }).settings);
  assert.equal(policy.Statement.length, 1);
  assert.equal(policy.Statement[0].Resource, 'arn:aws:dynamodb:ap-south-1:123456789012:table/urbanpulse-dev-auth');
});

test('nginx templates render completely', () => {
  const values = { API_PRIVATE_IP: '10.42.2.10', PUBLIC_FQDN: 'urbanpulse.example.org', TLS_CERT: '/c', TLS_KEY: '/k' };
  for (const name of ['urbanpulse.conf.template', 'urbanpulse-bootstrap.conf.template']) {
    const out = render(fs.readFileSync(path.join(root, 'deploy', 'nginx', name), 'utf8'), values);
    assert.ok(!/\$\{[A-Z_]+\}/.test(out), name);
  }
  const edge = render(fs.readFileSync(path.join(root, 'deploy', 'nginx', 'urbanpulse.conf.template'), 'utf8'), values);
  assert.match(edge, /location \^~ \/api\/v1\/ \{\n\s+proxy_pass http:\/\/urbanpulse_api;/);
  assert.match(edge, /server 10\.42\.2\.10:8080;/);
  assert.throws(() => render('${MISSING}', {}));
});

test('collector env and pipeline policies are scoped to the project', () => {
  const pipeline = { ...base, DEPLOY_AWS_ACCOUNT_ID: '123456789012', DEPLOY_DATA_BUCKET: 'urbanpulse-dev-data-x', DEPLOY_DATA_BUCKET_OWNER: '123456789012',
    DEPLOY_RAW_QUEUE_ARN: 'arn:aws:sqs:ap-south-1:123456789012:urbanpulse-dev-raw-queue', DEPLOY_LIVE_CATALOG_FILE: 'ingestion/testdata/catalog.fixture.json' };
  const { settings, problems } = resolveSettings(pipeline);
  assert.deepEqual(problems, []);
  const env = collectorEnv(settings).Variables;
  assert.equal(env.OPENAQ_KEY_PARAMETER, '/urbanpulse/dev/source/openaq-key');
  assert.equal(env.LIVE_CATALOG_PATH, '/opt/catalog/catalog.fixture.json');
  assert.ok(!Object.keys(env).some((k) => k === 'OPENAQ_API_KEY'), 'the key value never goes into Lambda env');
  const policies = pipelinePolicies(settings);
  const collector = JSON.stringify(policies['collector-role-policy.json']);
  assert.match(collector, /parameter\/urbanpulse\/dev\/source\/openaq-key/);
  assert.ok(!collector.includes('dynamodb'), 'collector gets no DynamoDB access');
  assert.ok(!collector.includes('"*"'), 'no wildcard resources');
  const processor = JSON.stringify(policies['processor-role-policy.json']);
  assert.ok(!processor.includes('ssm') && !processor.includes('urbanpulse-dev-auth'), 'processor never sees the key or auth table');
  assert.equal(schedulerInput.scheduledAt, '<aws.scheduler.scheduled-time>');
  assert.equal(pipelinePolicies(resolveSettings(base).settings), null);
  assert.ok(resolveSettings({ ...pipeline, DEPLOY_RAW_QUEUE_ARN: 'not-an-arn' }).problems.length > 0);
});
