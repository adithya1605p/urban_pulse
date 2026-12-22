// Local-only entry point. Read .env as data and pass each process only its settings.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, statSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { parseEnv } from 'node:util';

const root = resolve(import.meta.dirname, '..');
const file = join(root, '.env');
const command = process.argv[2] ?? 'check';

function run(component, binary, args, settings = {}, capture = false) {
  const env = { ...process.env };
  // Ignore stale PowerShell values, including paths copied from examples.
  for (const key of ['OPENAQ_API_KEY', 'LIVE_CATALOG_PATH', 'LOCAL_CATALOG_PATH', 'LOCAL_AUTH_ACCOUNTS_PATH', 'TEST_COLLECTOR_OUTPUT_DIR']) {
    delete env[key];
  }
  const result = spawnSync(binary, args, {
    cwd: join(root, component), env: { ...env, ...settings },
    stdio: ['inherit', capture ? 'pipe' : 'inherit', 'inherit'], encoding: 'utf8',
  });
  if (result.error) throw result.error;
  if (capture) process.stdout.write(result.stdout);
  if (result.status !== 0) throw new Error(binary + ' stopped. Check the message above.');
  return result.stdout;
}

function verify(catalog, batch) {
  run('ingestion', 'go', ['run', './cmd/collector-cli', 'verify', batch]);
  return run('backend', 'go', ['run', './cmd/adminctl', 'verify-live-archive', catalog, batch], {}, true);
}

function offline() {
  console.log('Fictional pipeline test only. No OpenAQ, AWS, dashboard updates or alerts.');
  const dir = mkdtempSync(join(tmpdir(), 'urbanpulse-fixture-'));
  try {
    run('ingestion', 'go', ['test', '-count=1', './internal/collector', '-run', '^TestCollectorArchive$'],
      { TEST_COLLECTOR_OUTPUT_DIR: dir });
    const batches = readdirSync(dir, { recursive: true }).filter(name => name.endsWith('.json.gz'));
    if (batches.length !== 1) throw new Error('Expected exactly one test archive.');
    const result = verify(join(root, 'ingestion/testdata/catalog.fixture.json'), join(dir, batches[0]));
    if (!result.includes('inserted=1 duplicates=0 rejected=0 skipped=0')) throw new Error('Unexpected test result.');
    console.log('Fictional pipeline test passed. The temporary data will be removed.');
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

function main() {
  if (command === 'offline') return offline();
  if (!existsSync(file)) throw new Error('Create the root .env with Copy-Item .env.example .env');
  const { APP_ENV, HTTP_ADDR, APP_ORIGIN, LOG_LEVEL, VITE_ENABLE_PROTOTYPE,
    OPENAQ_API_KEY, LIVE_CATALOG_PATH, LOCAL_AUTH_ACCOUNTS_PATH } = parseEnv(readFileSync(file, 'utf8'));
  if (APP_ENV !== 'local' || !/^127\.0\.0\.1:\d+$/.test(HTTP_ADDR) ||
      !/^http:\/\/127\.0\.0\.1:\d+$/.test(APP_ORIGIN)) {
    throw new Error('Use the local loopback settings from .env.example.');
  }
  const catalog = LIVE_CATALOG_PATH ? resolve(root, LIVE_CATALOG_PATH) : '';
  // Hashed local accounts stay inside the Git-ignored .local/ directory.
  const accounts = LOCAL_AUTH_ACCOUNTS_PATH ? resolve(root, LOCAL_AUTH_ACCOUNTS_PATH) : '';
  if (accounts && !accounts.startsWith(join(root, '.local') + (process.platform === 'win32' ? '\\' : '/'))) {
    throw new Error('LOCAL_AUTH_ACCOUNTS_PATH must be inside the .local folder.');
  }
  function requireKey() {
    if (!OPENAQ_API_KEY) throw new Error('Add OPENAQ_API_KEY to the root .env privately. No catalog needed for discovery.');
  }
  function validate() {
    if (!catalog) throw new Error('LIVE collection is disabled. Review the Hyderabad draft in ingestion/out/review or run node scripts/local.mjs discover to create one.');
    if (!statSync(catalog, { throwIfNoEntry: false })?.isFile()) {
      throw new Error('LIVE_CATALOG_PATH does not point to a file. Leave it empty until a reviewed catalog exists.');
    }
    if (/(\.draft|\.fixture|seed_registry)\.json$/i.test(catalog)) {
      throw new Error('Use a reviewed project catalog. Drafts, seeds and test fixtures cannot activate LIVE.');
    }
    run('backend', 'go', ['run', './cmd/adminctl', 'validate-catalog', catalog]);
  }

  switch (command) {
    case 'check':
      console.log('Local public view at ' + APP_ORIGIN + ' with API at http://' + HTTP_ADDR);
      console.log(OPENAQ_API_KEY ? 'OpenAQ key present. This check is offline.' : 'OpenAQ key missing. Discovery is pending.');
      if (catalog) validate();
      else console.log('Reference stations only. LIVE collection needs a reviewed station and sensor catalog.');
      return;
    case 'api':
      if (catalog) validate();
      return run('backend', 'go', ['run', './cmd/api'], {
        APP_ENV, HTTP_ADDR, APP_ORIGIN, LOG_LEVEL: LOG_LEVEL || 'info', LOCAL_CATALOG_PATH: catalog,
        LOCAL_INGESTION_DIR: catalog ? join(root, 'ingestion/out') : '',
        LOCAL_AUTH_ACCOUNTS_PATH: accounts,
      });
    case 'account': {
      // Creates one local account; the password prompt hides input.
      const [username, role, ward] = process.argv.slice(3);
      if (!accounts) throw new Error('Set LOCAL_AUTH_ACCOUNTS_PATH=.local/accounts.json in the root .env first.');
      if (!username || !['ADMIN', 'WARD_OPERATOR'].includes(role)) {
        throw new Error('Usage: node scripts/local.mjs account <username> ADMIN | <username> WARD_OPERATOR <verifiedWardId>');
      }
      const wardArgs = role === 'WARD_OPERATOR' ? ['--ward', ward ?? '', '--catalog', catalog] : [];
      if (role === 'WARD_OPERATOR' && !catalog) throw new Error('WARD_OPERATOR accounts need a reviewed LIVE_CATALOG_PATH with verified wards.');
      return run('backend', 'go', ['run', './cmd/adminctl', 'seed', '--accounts', accounts, '--username', username, '--role', role, ...wardArgs]);
    }
    case 'web':
      return run('frontend', 'bun', ['run', 'vite', '--host', '127.0.0.1', '--strictPort', '--port', APP_ORIGIN.split(':').at(-1)], {
        URBANPULSE_API_TARGET: 'http://' + HTTP_ADDR,
        VITE_ENABLE_PROTOTYPE: VITE_ENABLE_PROTOTYPE === 'true' ? 'true' : 'false',
      });
    case 'discover':
    case 'review': {
      const refresh = command === 'discover';
      if (refresh) requireKey();
      return run('ingestion', 'go', ['run', './cmd/collector-cli', 'network', '-registry',
        join(root, 'backend/internal/query/seed_registry.json'), ...(refresh ? [] : ['-cached'])],
        refresh ? { OPENAQ_API_KEY } : {});
    }
    case 'probe':
    case 'watch':
      validate();
      requireKey();
      return run('ingestion', 'go', ['run', './cmd/collector-cli', command],
        { OPENAQ_API_KEY, LIVE_CATALOG_PATH: catalog });
    case 'collect': {
      validate();
      requireKey();
      const output = run('ingestion', 'go', ['run', './cmd/collector-cli', 'collect', '-output', 'out'],
        { OPENAQ_API_KEY, LIVE_CATALOG_PATH: catalog }, true);
      const batch = /^LIVE archive (.+\.json\.gz) records=/m.exec(output)?.[1];
      if (!batch) throw new Error('The collector did not report a LIVE archive.');
      verify(catalog, resolve(root, 'ingestion', batch));
      console.log('Verification is separate. A running local API with this catalog imports the archive automatically.');
      return;
    }
    default:
      throw new Error('Usage: node scripts/local.mjs check|api|web|offline|discover|review|probe|collect|watch');
  }
}

try {
  main();
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
