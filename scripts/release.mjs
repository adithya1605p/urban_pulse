#!/usr/bin/env node
// Builds Linux release bundles for the two-instance AWS layout and renders
// their configuration from DEPLOY_* variables in the root .env.
//
//   node scripts/release.mjs            build and bundle into release/<version>/
//   node scripts/release.mjs --check    validate DEPLOY_* settings only
//   node scripts/release.mjs --env-file <path>
//
// Output per release:
//   urbanpulse-api-<v>.tar.gz   private instance: API, admin CLI, api.env, unit, installer
//   urbanpulse-web-<v>.tar.gz   public instance: web server, dist, web.env, Nginx, unit, installer
//   urbanpulse-processor.zip    Lambda bootstrap; processor-env.json when DEPLOY_DATA_BUCKET is set
//   urbanpulse-collector.zip    Lambda bootstrap; collector-env.json when DEPLOY_DATA_BUCKET is set
//   iam/*.json                  least-privilege role policies when DEPLOY_AWS_ACCOUNT_ID is set
//   scheduler-input.json        EventBridge Scheduler target input for the city sweep
//   urbanpulse-catalog-layer.zip when DEPLOY_LIVE_CATALOG_FILE is set (mounted at /opt/catalog)
//
// Only DEPLOY_* keys are read for rendering. The OpenAQ key is never copied
// anywhere; it is read solely to prove it is absent from the browser bundle.
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import net from 'node:net';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const args = process.argv.slice(2);
const checkOnly = args.includes('--check');
const envFileIndex = args.indexOf('--env-file');
const envFile = envFileIndex >= 0 ? path.resolve(args[envFileIndex + 1] ?? '') : path.join(root, '.env');

function fail(message) {
  console.error(`release: ${message}`);
  process.exit(1);
}

/** Parses KEY=VALUE lines, keeping only the requested keys. */
export function parseEnv(text, keep) {
  const out = {};
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith('#')) continue;
    const eq = line.indexOf('=');
    if (eq < 1) continue;
    const name = line.slice(0, eq).trim();
    if (!keep(name)) continue;
    let value = line.slice(eq + 1).trim();
    if ((value.startsWith('"') && value.endsWith('"')) || (value.startsWith("'") && value.endsWith("'"))) {
      value = value.slice(1, -1);
    }
    out[name] = value;
  }
  return out;
}

const hostnamePattern = /^(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/i;
const tablePattern = /^[A-Za-z0-9_.-]{3,255}$/;
const regionPattern = /^[a-z]{2}(?:-[a-z]+)+-\d$/;

function privateIPv4(value) {
  if (net.isIPv4(value) !== true) return false;
  const [a, b] = value.split('.').map(Number);
  return a === 10 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168);
}

function validCIDRList(value) {
  return value.split(',').every((part) => {
    const [ip, bits] = part.trim().split('/');
    const n = Number(bits);
    return net.isIPv4(ip) && Number.isInteger(n) && n >= 8 && n <= 32;
  });
}

/** Validates settings and returns the normalized deployment description. */
export function resolveSettings(env) {
  const s = {
    arch: env.DEPLOY_ARCH || 'amd64',
    region: env.DEPLOY_AWS_REGION || '',
    fqdn: (env.DEPLOY_PUBLIC_FQDN || '').toLowerCase(),
    apiIP: env.DEPLOY_API_PRIVATE_IP || '',
    trustedProxies: env.DEPLOY_TRUSTED_PROXY_CIDRS || '10.42.1.0/24',
    authTable: env.DEPLOY_AUTH_TABLE || 'urbanpulse-dev-auth',
    telemetryTable: env.DEPLOY_TELEMETRY_TABLE || 'urbanpulse-dev-telemetry',
    opsTable: env.DEPLOY_OPS_TABLE || 'urbanpulse-dev-ops',
    dataBucket: env.DEPLOY_DATA_BUCKET || '',
    dataBucketOwner: env.DEPLOY_DATA_BUCKET_OWNER || '',
    rawQueueArn: env.DEPLOY_RAW_QUEUE_ARN || '',
    catalogFile: env.DEPLOY_LIVE_CATALOG_FILE || '',
    logLevel: env.DEPLOY_LOG_LEVEL || 'info',
    tlsCert: env.DEPLOY_TLS_CERT || '',
    tlsKey: env.DEPLOY_TLS_KEY || '',
    accountId: env.DEPLOY_AWS_ACCOUNT_ID || '',
    openaqKeyParameter: env.DEPLOY_OPENAQ_KEY_PARAMETER || '/urbanpulse/dev/source/openaq-key',
  };
  const problems = [];
  if (!['amd64', 'arm64'].includes(s.arch)) problems.push('DEPLOY_ARCH must be amd64 or arm64');
  if (!regionPattern.test(s.region)) problems.push('DEPLOY_AWS_REGION must be an AWS region such as ap-south-1');
  if (!hostnamePattern.test(s.fqdn)) problems.push('DEPLOY_PUBLIC_FQDN must be the public DNS name the site is served on');
  if (!privateIPv4(s.apiIP)) problems.push('DEPLOY_API_PRIVATE_IP must be the private IPv4 address of the API instance');
  if (!validCIDRList(s.trustedProxies)) problems.push('DEPLOY_TRUSTED_PROXY_CIDRS must be IPv4 CIDRs (/8 to /32)');
  for (const [name, value] of [['DEPLOY_AUTH_TABLE', s.authTable], ['DEPLOY_TELEMETRY_TABLE', s.telemetryTable], ['DEPLOY_OPS_TABLE', s.opsTable]]) {
    if (!tablePattern.test(value)) problems.push(`${name} is not a valid DynamoDB table name`);
  }
  if (!/^\/[A-Za-z0-9_.\-/]+$/.test(s.openaqKeyParameter)) problems.push('DEPLOY_OPENAQ_KEY_PARAMETER must be an SSM parameter name starting with /');
  if (s.dataBucket && !/^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$/.test(s.dataBucket)) problems.push('DEPLOY_DATA_BUCKET is not a valid bucket name');
  if (s.rawQueueArn && !/^arn:aws:sqs:[a-z0-9-]+:\d{12}:[A-Za-z0-9_-]+$/.test(s.rawQueueArn)) problems.push('DEPLOY_RAW_QUEUE_ARN is not an SQS queue ARN');
  if (s.accountId && !/^\d{12}$/.test(s.accountId)) problems.push('DEPLOY_AWS_ACCOUNT_ID must be 12 digits');
  if (!['debug', 'info', 'warn', 'error'].includes(s.logLevel)) problems.push('DEPLOY_LOG_LEVEL must be debug, info, warn or error');
  if (s.catalogFile) {
    s.catalogPath = path.resolve(root, s.catalogFile);
    if (!fs.existsSync(s.catalogPath)) problems.push('DEPLOY_LIVE_CATALOG_FILE does not exist');
    s.catalogName = path.basename(s.catalogPath);
    if (!/^[A-Za-z0-9._-]+\.json$/.test(s.catalogName)) problems.push('DEPLOY_LIVE_CATALOG_FILE must be a .json file with a plain name');
  }
  if (s.dataBucket && (!s.rawQueueArn || !s.dataBucketOwner)) {
    problems.push('DEPLOY_DATA_BUCKET also needs DEPLOY_DATA_BUCKET_OWNER and DEPLOY_RAW_QUEUE_ARN for the processor');
  }
  s.tlsCert ||= `/etc/letsencrypt/live/${s.fqdn}/fullchain.pem`;
  s.tlsKey ||= `/etc/letsencrypt/live/${s.fqdn}/privkey.pem`;
  for (const value of [s.tlsCert, s.tlsKey]) {
    if (!/^\/[A-Za-z0-9._/-]+$/.test(value)) problems.push('DEPLOY_TLS_CERT and DEPLOY_TLS_KEY must be absolute paths');
  }
  return { settings: s, problems };
}

/** Replaces ${NAME} placeholders and refuses to leave any unresolved. */
export function render(template, values) {
  const output = template.replace(/\$\{([A-Z_]+)\}/g, (match, name) => {
    if (!(name in values)) throw new Error(`template placeholder ${name} has no value`);
    return values[name];
  });
  return output;
}

function envFileText(entries) {
  return Object.entries(entries).map(([k, v]) => {
    if (/[\s"'$`\\]/.test(v)) throw new Error(`${k} contains characters not allowed in an env file`);
    return `${k}=${v}`;
  }).join('\n') + '\n';
}

export function apiEnv(s) {
  const env = {
    APP_ENV: 'dev',
    HTTP_ADDR: '0.0.0.0:8080',
    APP_ORIGIN: `https://${s.fqdn}`,
    AWS_REGION: s.region,
    LOG_LEVEL: s.logLevel,
    AUTH_TABLE: s.authTable,
    TRUSTED_PROXY_CIDRS: s.trustedProxies.replace(/\s+/g, ''),
  };
  if (s.catalogName) {
    // Public LIVE reads need the reviewed catalog and the telemetry table together.
    env.LIVE_CATALOG_PATH = `/etc/urbanpulse/catalog/${s.catalogName}`;
    env.TELEMETRY_TABLE = s.telemetryTable;
  }
  return env;
}

export function webEnv() {
  return { HOST: '127.0.0.1', PORT: '3000', DIST_DIR: '/opt/urbanpulse/web/current/dist', NODE_ENV: 'production' };
}

export function processorEnv(s) {
  if (!s.dataBucket) return null;
  const env = {
    DATA_BUCKET: s.dataBucket, DATA_BUCKET_OWNER: s.dataBucketOwner, RAW_QUEUE_ARN: s.rawQueueArn,
    TELEMETRY_TABLE: s.telemetryTable, OPS_TABLE: s.opsTable,
  };
  if (s.catalogName) env.LIVE_CATALOG_PATH = `/opt/catalog/${s.catalogName}`;
  return { Variables: env };
}

export function collectorEnv(s) {
  if (!s.dataBucket) return null;
  const env = { DATA_BUCKET: s.dataBucket, DATA_BUCKET_OWNER: s.dataBucketOwner, OPENAQ_KEY_PARAMETER: s.openaqKeyParameter, LOG_LEVEL: s.logLevel };
  if (s.catalogName) env.LIVE_CATALOG_PATH = `/opt/catalog/${s.catalogName}`;
  return { Variables: env };
}

/** Maintenance input that lets completed hours close even when collection pauses. */
export const recomputeInput = { kind: 'RECOMPUTE_DIRTY_HOURS' };

/** EventBridge Scheduler target input; the <aws.scheduler.*> tokens are substituted by Scheduler. */
export const schedulerInput = {
  type: 'scheduled-sweep',
  scheduledAt: '<aws.scheduler.scheduled-time>',
  scheduleArn: '<aws.scheduler.schedule-arn>',
  executionId: '<aws.scheduler.execution-id>',
  attempt: '<aws.scheduler.attempt-number>',
};

/** Least-privilege policies for the Lambda-side roles. Needs account, bucket and queue. */
export function pipelinePolicies(s) {
  if (!s.accountId || !s.dataBucket || !s.rawQueueArn) return null;
  const arn = (service, resource) => `arn:aws:${service}:${s.region}:${s.accountId}:${resource}`;
  const table = (name) => arn('dynamodb', `table/${name}`);
  const bucket = `arn:aws:s3:::${s.dataBucket}`;
  const logs = (fn) => ({ Sid: 'OwnLogs', Effect: 'Allow', Action: ['logs:CreateLogGroup', 'logs:CreateLogStream', 'logs:PutLogEvents'],
    Resource: [arn('logs', `log-group:/aws/lambda/${fn}`), arn('logs', `log-group:/aws/lambda/${fn}:log-stream:*`)] });
  return {
    'collector-role-policy.json': { Version: '2012-10-17', Statement: [
      { Sid: 'SourceKey', Effect: 'Allow', Action: 'ssm:GetParameter', Resource: arn('ssm', `parameter${s.openaqKeyParameter}`) },
      { Sid: 'RawOutput', Effect: 'Allow', Action: 's3:PutObject', Resource: `${bucket}/raw/live/*` },
      { Sid: 'TickLease', Effect: 'Allow', Action: ['s3:PutObject', 's3:GetObject'], Resource: `${bucket}/leases/live/*` },
      logs('urbanpulse-dev-collector'),
    ] },
    'processor-role-policy.json': { Version: '2012-10-17', Statement: [
      { Sid: 'ReceiveRaw', Effect: 'Allow', Action: ['sqs:ReceiveMessage', 'sqs:DeleteMessage', 'sqs:GetQueueAttributes'], Resource: s.rawQueueArn },
      { Sid: 'ReadRaw', Effect: 'Allow', Action: ['s3:GetObject', 's3:GetObjectVersion'], Resource: `${bucket}/raw/live/*` },
      { Sid: 'ProcessData', Effect: 'Allow', Action: ['dynamodb:GetItem', 'dynamodb:BatchGetItem', 'dynamodb:Query', 'dynamodb:PutItem', 'dynamodb:UpdateItem', 'dynamodb:DeleteItem', 'dynamodb:ConditionCheckItem'], Resource: [table(s.telemetryTable), table(s.opsTable)] },
      logs('urbanpulse-dev-processor'),
    ] },
    'scheduler-role-trust.json': { Version: '2012-10-17', Statement: [{
      Effect: 'Allow', Principal: { Service: 'scheduler.amazonaws.com' }, Action: 'sts:AssumeRole',
      Condition: { StringEquals: { 'aws:SourceAccount': s.accountId, 'aws:SourceArn': arn('scheduler', 'schedule-group/urbanpulse-dev-schedules') } },
    }] },
    'scheduler-role-policy.json': { Version: '2012-10-17', Statement: [
      { Sid: 'InvokeCollector', Effect: 'Allow', Action: 'lambda:InvokeFunction', Resource: [arn('lambda', 'function:urbanpulse-dev-collector'), arn('lambda', 'function:urbanpulse-dev-collector:*')] },
      { Sid: 'InvokeHourlyRecompute', Effect: 'Allow', Action: 'lambda:InvokeFunction', Resource: [arn('lambda', 'function:urbanpulse-dev-processor'), arn('lambda', 'function:urbanpulse-dev-processor:*')] },
    ] },
  };
}

/** Least-privilege policy for the API instance role. */
export function apiInstancePolicy(s) {
  if (!s.accountId) return null;
  const table = (name) => `arn:aws:dynamodb:${s.region}:${s.accountId}:table/${name}`;
  const statements = [{
    Sid: 'AuthTable',
    Effect: 'Allow',
    Action: ['dynamodb:GetItem', 'dynamodb:PutItem', 'dynamodb:UpdateItem', 'dynamodb:DeleteItem', 'dynamodb:Query', 'dynamodb:ConditionCheckItem'],
    Resource: table(s.authTable),
  }];
  if (s.catalogName) {
    statements.push({ Sid: 'TelemetryRead', Effect: 'Allow', Action: ['dynamodb:BatchGetItem'], Resource: table(s.telemetryTable) });
  }
  return { Version: '2012-10-17', Statement: statements };
}

function run(command, commandArgs, options = {}) {
  const result = spawnSync(command, commandArgs, { stdio: 'inherit', shell: process.platform === 'win32', ...options });
  if (result.status !== 0) fail(`${command} ${commandArgs.join(' ')} failed`);
}

function capture(command, commandArgs) {
  const result = spawnSync(command, commandArgs, { cwd: root, encoding: 'utf8', shell: process.platform === 'win32' });
  return result.status === 0 ? result.stdout.trim() : '';
}

function sha256(file) {
  return createHash('sha256').update(fs.readFileSync(file)).digest('hex');
}

function writeSums(dir, files) {
  const lines = files.map((file) => `${sha256(path.join(dir, file))}  ${file}`);
  fs.writeFileSync(path.join(dir, 'SHA256SUMS'), lines.join('\n') + '\n');
}

function walk(dir, base = dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full, base) : [path.relative(base, full).split(path.sep).join('/')];
  });
}

/** Fails if the private source key appears anywhere in the browser bundle. */
function assertKeyAbsent(distDir) {
  if (!fs.existsSync(envFile)) return;
  const key = parseEnv(fs.readFileSync(envFile, 'utf8'), (name) => name === 'OPENAQ_API_KEY').OPENAQ_API_KEY;
  if (!key || key.length < 8) return;
  for (const file of walk(distDir)) {
    if (fs.readFileSync(path.join(distDir, file)).includes(key)) {
      fail(`the OpenAQ key was found in the browser bundle (${file}); release aborted`);
    }
  }
}

function main() {
  if (!fs.existsSync(envFile)) fail(`no env file at ${envFile}; copy .env.example to .env and fill DEPLOY_*`);
  const env = parseEnv(fs.readFileSync(envFile, 'utf8'), (name) => name.startsWith('DEPLOY_'));
  const { settings: s, problems } = resolveSettings(env);
  if (problems.length) fail(`fix these DEPLOY_* settings in .env:\n  - ${problems.join('\n  - ')}`);
  if (checkOnly) {
    console.log(`DEPLOY_* settings are valid: https://${s.fqdn} -> API ${s.apiIP}:8080 (${s.arch}, ${s.region})`);
    if (!s.catalogName) console.log('note: no DEPLOY_LIVE_CATALOG_FILE, so public LIVE endpoints answer 503 until a reviewed catalog is set');
    return;
  }

  const sha = capture('git', ['rev-parse', '--short', 'HEAD']) || 'nogit';
  const dirty = capture('git', ['status', '--porcelain', '--untracked-files=no']) ? '-dirty' : '';
  const stamp = new Date().toISOString().replace(/[-:]/g, '').replace(/\.\d+Z$/, 'Z');
  const version = `${stamp}-${sha}${dirty}`;
  const out = path.join(root, 'release', version);
  const apiDir = path.join(out, `urbanpulse-api-${version}`);
  const webDir = path.join(out, `urbanpulse-web-${version}`);
  fs.mkdirSync(apiDir, { recursive: true });
  fs.mkdirSync(webDir, { recursive: true });
  if (dirty) console.warn('release: warning: the worktree has uncommitted changes; version is marked -dirty');

  // Go artifacts: static Linux binaries; the private instance has no internet.
  const backend = path.join(root, 'backend');
  const goEnv = { ...process.env, GOOS: 'linux', GOARCH: s.arch, CGO_ENABLED: '0' };
  run('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', path.join(apiDir, 'urbanpulse-api'), './cmd/api'], { cwd: backend, env: goEnv });
  run('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', path.join(apiDir, 'urbanpulse-admin'), './cmd/adminctl'], { cwd: backend, env: goEnv });
  const bootstrap = path.join(out, 'bootstrap');
  run('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', bootstrap, './cmd/processor'], { cwd: backend, env: goEnv });
  run('go', ['run', './cmd/packlambda', bootstrap, path.join(out, 'urbanpulse-processor.zip')], { cwd: backend });
  fs.rmSync(bootstrap);
  run('go', ['build', '-trimpath', '-tags', 'lambda.norpc', '-ldflags=-s -w', '-o', bootstrap, './cmd/collector-lambda'], { cwd: path.join(root, 'ingestion'), env: goEnv });
  run('go', ['run', './cmd/packlambda', bootstrap, path.join(out, 'urbanpulse-collector.zip')], { cwd: backend });
  fs.rmSync(bootstrap);

  // Frontend: frozen install, checks, build with only allowlisted VITE_ values.
  const frontend = path.join(root, 'frontend');
  const webBuildEnv = Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('VITE_') && k !== 'OPENAQ_API_KEY'));
  webBuildEnv.VITE_API_BASE = '/api/v1';
  webBuildEnv.NODE_ENV = 'production';
  run('bun', ['install', '--frozen-lockfile', '--ignore-scripts'], { cwd: frontend });
  run('bun', ['run', 'lint'], { cwd: frontend });
  run('bun', ['run', 'test'], { cwd: frontend });
  run('bun', ['run', 'build'], { cwd: frontend, env: webBuildEnv });
  assertKeyAbsent(path.join(frontend, 'dist'));
  fs.cpSync(path.join(frontend, 'dist'), path.join(webDir, 'dist'), { recursive: true });
  const bunTarget = s.arch === 'amd64' ? 'bun-linux-x64' : 'bun-linux-arm64';
  run('bun', ['build', '--compile', '--production', `--target=${bunTarget}`, 'server/index.ts', '--outfile', path.join(webDir, 'urbanpulse-web')], { cwd: frontend });

  // Configuration rendered from DEPLOY_*.
  const deploy = path.join(root, 'deploy');
  const templateValues = { API_PRIVATE_IP: s.apiIP, PUBLIC_FQDN: s.fqdn, TLS_CERT: s.tlsCert, TLS_KEY: s.tlsKey };
  fs.writeFileSync(path.join(apiDir, 'api.env'), envFileText(apiEnv(s)));
  fs.copyFileSync(path.join(deploy, 'systemd', 'urbanpulse-api.service'), path.join(apiDir, 'urbanpulse-api.service'));
  fs.copyFileSync(path.join(deploy, 'install', 'install-api.sh'), path.join(apiDir, 'install-api.sh'));
  fs.writeFileSync(path.join(apiDir, 'VERSION'), version + '\n');
  const apiFiles = ['urbanpulse-api', 'urbanpulse-admin', 'api.env', 'urbanpulse-api.service', 'install-api.sh', 'VERSION'];
  if (s.catalogName) {
    fs.mkdirSync(path.join(apiDir, 'catalog'));
    fs.copyFileSync(s.catalogPath, path.join(apiDir, 'catalog', s.catalogName));
    apiFiles.push(`catalog/${s.catalogName}`);
    const layer = path.join(out, 'layer');
    fs.mkdirSync(path.join(layer, 'catalog'), { recursive: true });
    fs.copyFileSync(s.catalogPath, path.join(layer, 'catalog', s.catalogName));
    const layerZip = path.join(out, 'urbanpulse-catalog-layer.zip');
    // Windows tar writes ZIP with -a; elsewhere use zip.
    if (process.platform === 'win32') run('tar', ['-a', '-cf', layerZip, 'catalog'], { cwd: layer });
    else run('zip', ['-qr', layerZip, 'catalog'], { cwd: layer });
    fs.rmSync(layer, { recursive: true });
  }
  writeSums(apiDir, apiFiles);

  fs.writeFileSync(path.join(webDir, 'web.env'), envFileText(webEnv()));
  fs.writeFileSync(path.join(webDir, 'edge.env'), envFileText({ PUBLIC_FQDN: s.fqdn, TLS_CERT: s.tlsCert, TLS_KEY: s.tlsKey }));
  fs.writeFileSync(path.join(webDir, 'urbanpulse.conf'), render(fs.readFileSync(path.join(deploy, 'nginx', 'urbanpulse.conf.template'), 'utf8'), templateValues));
  fs.writeFileSync(path.join(webDir, 'urbanpulse-bootstrap.conf'), render(fs.readFileSync(path.join(deploy, 'nginx', 'urbanpulse-bootstrap.conf.template'), 'utf8'), templateValues));
  fs.copyFileSync(path.join(deploy, 'systemd', 'urbanpulse-web.service'), path.join(webDir, 'urbanpulse-web.service'));
  fs.copyFileSync(path.join(deploy, 'install', 'install-web.sh'), path.join(webDir, 'install-web.sh'));
  fs.writeFileSync(path.join(webDir, 'VERSION'), version + '\n');
  const webFiles = ['urbanpulse-web', 'web.env', 'edge.env', 'urbanpulse.conf', 'urbanpulse-bootstrap.conf', 'urbanpulse-web.service', 'install-web.sh', 'VERSION',
    ...walk(path.join(webDir, 'dist')).map((f) => `dist/${f}`)];
  writeSums(webDir, webFiles);

  const policy = apiInstancePolicy(s);
  if (policy) fs.writeFileSync(path.join(out, 'api-instance-policy.json'), JSON.stringify(policy, null, 2) + '\n');
  const collector = collectorEnv(s);
  if (collector) fs.writeFileSync(path.join(out, 'collector-env.json'), JSON.stringify(collector, null, 2) + '\n');
  fs.writeFileSync(path.join(out, 'scheduler-input.json'), JSON.stringify(schedulerInput, null, 2) + '\n');
  fs.writeFileSync(path.join(out, 'recompute-input.json'), JSON.stringify(recomputeInput) + '\n');
  const policies = pipelinePolicies(s);
  if (policies) {
    fs.mkdirSync(path.join(out, 'iam'));
    for (const [name, doc] of Object.entries(policies)) fs.writeFileSync(path.join(out, 'iam', name), JSON.stringify(doc, null, 2) + '\n');
  }
  const processor = processorEnv(s);
  if (processor) fs.writeFileSync(path.join(out, 'processor-env.json'), JSON.stringify(processor, null, 2) + '\n');

  const bundles = [];
  for (const dir of [apiDir, webDir]) {
    const name = `${path.basename(dir)}.tar.gz`;
    run('tar', ['-czf', path.join(out, name), '-C', out, path.basename(dir)]);
    fs.rmSync(dir, { recursive: true });
    bundles.push(name);
  }
  const topFiles = walk(out).filter((f) => f !== 'SHA256SUMS').sort();
  writeSums(out, topFiles);
  fs.writeFileSync(path.join(root, 'release', 'LATEST'), version + '\n');
  console.log(`\nrelease ${version} ready in ${path.relative(root, out)}:`);
  for (const file of topFiles) console.log(`  ${file}`);
  console.log('\nnext: node scripts/deploy.mjs all');
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main();
}
