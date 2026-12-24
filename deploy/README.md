# Deploying UrbanPulse to AWS (two EC2 instances)

```
browser ──HTTPS──▶ public EC2 (front-sg: 80/443 from internet)
                    Nginx edge ── /            ──▶ urbanpulse-web 127.0.0.1:3000 (static SPA)
                               ── /api/v1/     ──▶ private EC2 :8080
                               ── other /api   ──▶ JSON 404
                   private EC2 (api-sg: 8080 and 22 from front-sg only, no internet)
                    urbanpulse-api ──▶ DynamoDB through the VPC gateway endpoint, instance role
```

The browser only ever talks to the public origin. The API has no public
address and accepts traffic only from the frontend's security group. Both
services run as unprivileged system users under hardened systemd units.

## 1. AWS resources (created by the deployment owner)

Nothing in this repository provisions AWS. Create these once, in the
region you set as `DEPLOY_AWS_REGION` (proposed: `ap-south-1`):

| Resource | Setting |
| --- | --- |
| VPC | `10.42.0.0/16`; public subnet `10.42.1.0/24` (route to an internet gateway); private subnet `10.42.2.0/24` (no NAT) |
| Gateway endpoints | DynamoDB and S3, associated with the private subnet's route table |
| `urbanpulse-dev-front-sg` | inbound 443 and 80 from `0.0.0.0/0`; 22 from your admin IP only |
| `urbanpulse-dev-api-sg` | inbound 8080 and 22 from `urbanpulse-dev-front-sg` only |
| Front instance | Amazon Linux 2023, public subnet, Elastic IP, front-sg, IMDSv2 required |
| API instance | Amazon Linux 2023, private subnet, no public IP, api-sg, IMDSv2 required, instance role below |
| Auth table | see command below; enable TTL on `ttlEpoch` |
| API instance role | the policy that `release.mjs` writes as `api-instance-policy.json` when `DEPLOY_AWS_ACCOUNT_ID` is set |
| DNS | an A record for `DEPLOY_PUBLIC_FQDN` pointing to the front instance's Elastic IP |

```sh
aws dynamodb create-table --table-name urbanpulse-dev-auth --billing-mode PAY_PER_REQUEST \
  --attribute-definitions AttributeName=PK,AttributeType=S AttributeName=SK,AttributeType=S \
  --key-schema AttributeName=PK,KeyType=HASH AttributeName=SK,KeyType=RANGE \
  --sse-specification Enabled=true
aws dynamodb update-time-to-live --table-name urbanpulse-dev-auth \
  --time-to-live-specification Enabled=true,AttributeName=ttlEpoch
```

Do not put AWS keys or `AWS_PROFILE` on either instance. The API uses the
instance role. The OpenAQ key belongs only to the collector Lambda (SSM
`/urbanpulse/dev/source/openaq-key`); it never goes to either instance or
the browser bundle.

## 2. Fill in `.env`

Set the `DEPLOY_*` block in the root `.env` (template in `.env.example`).
At minimum: `DEPLOY_AWS_REGION`, `DEPLOY_PUBLIC_FQDN`,
`DEPLOY_API_PRIVATE_IP`, `DEPLOY_FRONT_PUBLIC_HOST`, `DEPLOY_SSH_KEY_FRONT` and `DEPLOY_SSH_KEY_API` (or one shared `DEPLOY_SSH_KEY`).
Check it:

```sh
node scripts/release.mjs --check
```

`DEPLOY_LIVE_CATALOG_FILE` stays empty until the team has reviewed and
approved a station catalog. Without it the API starts and sign-in works,
but public LIVE endpoints answer 503 and do not fabricate data.

## 3. Build

Requires Go, Bun and Node on your machine (Linux, macOS or Windows).

```sh
node scripts/release.mjs
```

This runs the frontend checks and tests and builds static Linux binaries
for `DEPLOY_ARCH`. It also checks that the OpenAQ key is absent from the
browser bundle. Output goes to `release/<version>/`, which git ignores:

- `urbanpulse-api-<v>.tar.gz`: API, admin CLI, `api.env`, systemd unit,
  `install-api.sh` and, if configured, the catalog.
- `urbanpulse-web-<v>.tar.gz`: compiled web server, `dist/`, `web.env`,
  Nginx config, systemd unit and `install-web.sh`.
- `urbanpulse-processor.zip`. When `DEPLOY_DATA_BUCKET` is set, also
  `processor-env.json`, which you pass to
  `aws lambda update-function-configuration --environment file://…`.
  When a catalog is configured, also `urbanpulse-catalog-layer.zip`, which
  is mounted at `/opt/catalog`.
- `api-instance-policy.json` when `DEPLOY_AWS_ACCOUNT_ID` is set.

## 4. Deploy

```sh
node scripts/deploy.mjs all
```

This writes `release/ssh_config` with the aliases `urbanpulse-front` and
`urbanpulse-api`; `urbanpulse-api` uses `ProxyJump urbanpulse-front`. It
then uploads each bundle and runs its installer with sudo. Each installer:

1. verifies `SHA256SUMS`;
2. installs into `/opt/urbanpulse/<component>/releases/<version>`;
3. writes `/etc/urbanpulse/<component>.env` (mode 0640);
4. switches the `current` symlink atomically (`current.new`, then `mv -Tf`);
5. restarts the service and waits for `/healthz`;
6. keeps the five newest releases.

On the first web deploy there is no certificate yet. The installer serves
an HTTP-only bootstrap config and exits with code 3 unless
`DEPLOY_CERTBOT_EMAIL` is set, in which case it obtains a Let's Encrypt
certificate by webroot and enables HTTPS. Renewal reloads Nginx.

## 5. Create the first administrator

The password prompt is hidden and asks twice. Nothing is echoed or logged.

```sh
ssh -t -F release/ssh_config urbanpulse-api \
  AWS_REGION=ap-south-1 /opt/urbanpulse/api/current/urbanpulse-admin seed \
  --auth-table urbanpulse-dev-auth --username <name> --role ADMIN
```

Passwords must be 15 to 128 characters. Ward operators need
`--role WARD_OPERATOR --ward <id> --catalog /etc/urbanpulse/catalog/<file>`
and a verified ward in the approved catalog.

## 6. Verify, observe, roll back

```sh
curl -fsS https://<fqdn>/api/v1/public/stations   # 503 until a catalog is configured
ssh -F release/ssh_config urbanpulse-api 'curl -s localhost:8080/readyz; journalctl -u urbanpulse-api -n 50'
ssh -F release/ssh_config urbanpulse-front 'sudo tail -n 50 /var/log/nginx/urbanpulse.access.log'
```

To roll back, point `current` at the previous release and restart:

```sh
sudo ln -sfn /opt/urbanpulse/api/releases/<previous> /opt/urbanpulse/api/current.new \
  && sudo mv -Tf /opt/urbanpulse/api/current.new /opt/urbanpulse/api/current \
  && sudo systemctl restart urbanpulse-api
```

Roll back the API and its catalog together. The Nginx access log records
the method, path, status and timing; it omits query strings and cookies.

## 7. The data pipeline (collector and processor Lambdas)

The release also contains `urbanpulse-collector.zip`, `urbanpulse-processor.zip`,
`catalog-layer.zip` (only when `DEPLOY_LIVE_CATALOG_FILE` is set), `collector-env.json`,
`processor-env.json`, `scheduler-input.json` and `iam/*.json`, once `DEPLOY_DATA_BUCKET`,
`DEPLOY_DATA_BUCKET_OWNER`, `DEPLOY_RAW_QUEUE_ARN` and `DEPLOY_AWS_ACCOUNT_ID` are set.

1. **SSM**: create a SecureString at `DEPLOY_OPENAQ_KEY_PARAMETER`
   (default `/urbanpulse/dev/source/openaq-key`). Paste the key in the console yourself.
   It never goes into `.env` values that are copied, Lambda env, Git or the release.
2. **S3**: private bucket, Block Public Access on, versioning on, SSE-S3, owner enforced.
3. **SQS**: `urbanpulse-dev-raw-dlq`, then `urbanpulse-dev-raw-queue` with a 720 s visibility
   timeout and a redrive to the DLQ after 5 receives. Its access policy allows
   `s3.amazonaws.com` to send, conditioned on the bucket ARN and account.
4. **S3 event notification**: `s3:ObjectCreated:*` with prefix `raw/live/` and suffix `.json.gz`
   to the raw queue.
5. **Roles**: create `urbanpulse-dev-collector-role` and `urbanpulse-dev-processor-role`
   (trusted entity Lambda) with the inline policies `iam/collector-role-policy.json` and
   `iam/processor-role-policy.json`, plus `urbanpulse-dev-scheduler-role` with the trust
   `iam/scheduler-role-trust.json` and the policy `iam/scheduler-role-policy.json`.
6. **Lambdas** (runtime `provided.al2023`, architecture matching `DEPLOY_ARCH`, no VPC):
   - `urbanpulse-dev-collector`: upload `urbanpulse-collector.zip`, 512 MB, 840 s timeout,
     the catalog layer, environment from `collector-env.json`, reserved concurrency 1.
   - `urbanpulse-dev-processor`: upload `urbanpulse-processor.zip`, 120 s timeout,
     environment from `processor-env.json`, SQS trigger on the raw queue with batch size 1
     and "report batch item failures" on.
7. **Scheduler**: group `urbanpulse-dev-schedules`, schedule `cron(0,30 * * * ? *)` in UTC with
   a flexible window off, target the collector, input `scheduler-input.json`, role
   `urbanpulse-dev-scheduler-role`, retries 2. **Create it disabled.** Enable it only after a
   reviewed LIVE catalog is in the layer.

8. **Hourly recompute**: a second schedule in the same group, `cron(15,45 * * * ? *)` UTC, targets
   `urbanpulse-dev-processor` with `recompute-input.json` (`{"kind":"RECOMPUTE_DIRTY_HOURS"}`) and the
   same scheduler role. It closes completed hours (100 per run) even when collection pauses.

A duplicate or retried delivery for the same half-hour returns `SKIPPED_DUPLICATE` without
calling OpenAQ: the collector holds a per-tick lease under `leases/live/` and never
overwrites an archive under `raw/live/`.
