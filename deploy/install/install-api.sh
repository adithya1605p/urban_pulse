#!/usr/bin/env bash
# Installs one API bundle on the private instance. Run from inside the
# unpacked bundle: sudo ./install-api.sh
# The instance needs no internet: everything is in the bundle, and AWS is
# reached through the VPC's DynamoDB gateway endpoint with the instance role.
set -euo pipefail
umask 022
[[ $EUID -eq 0 ]] || { echo "run as root (sudo)" >&2; exit 1; }
cd "$(dirname "$0")"
sha256sum --quiet -c SHA256SUMS

version=$(cat VERSION)
[[ $version =~ ^[A-Za-z0-9._-]+$ ]] || { echo "bad VERSION" >&2; exit 1; }
base=/opt/urbanpulse/api
release=$base/releases/$version

id urbanpulse-api >/dev/null 2>&1 || useradd --system --no-create-home --home-dir /nonexistent --shell /sbin/nologin urbanpulse-api

install -d -m 0755 /opt/urbanpulse "$base" "$base/releases"
install -d -m 0750 -o root -g urbanpulse-api /etc/urbanpulse /etc/urbanpulse/catalog
rm -rf "$release.tmp"
install -d -m 0755 "$release.tmp"
install -m 0755 urbanpulse-api urbanpulse-admin "$release.tmp/"
rm -rf "$release" && mv "$release.tmp" "$release"

shopt -s nullglob
for catalog in catalog/*.json; do
  install -m 0640 -o root -g urbanpulse-api "$catalog" "/etc/urbanpulse/catalog/$(basename "$catalog")"
  "$release/urbanpulse-admin" validate-catalog "/etc/urbanpulse/catalog/$(basename "$catalog")"
done
install -m 0640 -o root -g urbanpulse-api api.env /etc/urbanpulse/api.env
install -m 0644 urbanpulse-api.service /etc/systemd/system/urbanpulse-api.service

ln -sfn "$release" "$base/current.new"
mv -Tf "$base/current.new" "$base/current"
systemctl daemon-reload
systemctl enable urbanpulse-api.service >/dev/null
systemctl restart urbanpulse-api.service

for _ in $(seq 1 20); do
  if curl -fsS -o /dev/null http://127.0.0.1:8080/healthz; then
    echo "urbanpulse-api $version is live"
    readyz=$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8080/readyz || true)
    echo "readyz: $readyz (503 until the telemetry table and catalog are configured)"
    # Keep the five newest releases for rollback.
    ls -1dt "$base"/releases/*/ | tail -n +6 | xargs -r rm -rf
    exit 0
  fi
  sleep 0.5
done
echo "urbanpulse-api did not become healthy; see: journalctl -u urbanpulse-api -n 50" >&2
exit 1
