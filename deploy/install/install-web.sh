#!/usr/bin/env bash
# Installs one web bundle on the public instance. Run from inside the
# unpacked bundle: sudo ./install-web.sh
# Optional: CERTBOT_EMAIL=you@example.org obtains the first Let's Encrypt
# certificate automatically when none exists yet.
set -euo pipefail
umask 022
[[ $EUID -eq 0 ]] || { echo "run as root (sudo)" >&2; exit 1; }
cd "$(dirname "$0")"
sha256sum --quiet -c SHA256SUMS
# shellcheck source=/dev/null
source ./edge.env   # PUBLIC_FQDN, TLS_CERT, TLS_KEY

version=$(cat VERSION)
[[ $version =~ ^[A-Za-z0-9._-]+$ ]] || { echo "bad VERSION" >&2; exit 1; }
base=/opt/urbanpulse/web
release=$base/releases/$version

if ! command -v nginx >/dev/null; then
  if command -v dnf >/dev/null; then dnf install -y nginx; else apt-get update && apt-get install -y nginx; fi
fi
if command -v getenforce >/dev/null && [[ $(getenforce) == Enforcing ]]; then
  setsebool -P httpd_can_network_connect 1
fi
id urbanpulse-web >/dev/null 2>&1 || useradd --system --no-create-home --home-dir /nonexistent --shell /sbin/nologin urbanpulse-web

install -d -m 0755 /opt/urbanpulse "$base" "$base/releases" /var/www/letsencrypt
install -d -m 0750 -o root -g urbanpulse-web /etc/urbanpulse
rm -rf "$release.tmp"
install -d -m 0755 "$release.tmp"
install -m 0755 urbanpulse-web "$release.tmp/"
cp -R dist "$release.tmp/dist"
chmod -R a+rX,go-w "$release.tmp/dist"
rm -rf "$release" && mv "$release.tmp" "$release"

install -m 0640 -o root -g urbanpulse-web web.env /etc/urbanpulse/web.env
install -m 0644 urbanpulse-web.service /etc/systemd/system/urbanpulse-web.service
ln -sfn "$release" "$base/current.new"
mv -Tf "$base/current.new" "$base/current"
systemctl daemon-reload
systemctl enable urbanpulse-web.service >/dev/null
systemctl restart urbanpulse-web.service

healthy=no
for _ in $(seq 1 20); do
  if curl -fsS -o /dev/null http://127.0.0.1:3000/healthz; then healthy=yes; break; fi
  sleep 0.5
done
[[ $healthy == yes ]] || { echo "urbanpulse-web did not become healthy; see: journalctl -u urbanpulse-web -n 50" >&2; exit 1; }

if [[ ! -s $TLS_CERT ]]; then
  install -m 0644 urbanpulse-bootstrap.conf /etc/nginx/conf.d/urbanpulse.conf
  nginx -t && systemctl enable --now nginx && systemctl reload nginx
  if [[ -n ${CERTBOT_EMAIL:-} ]]; then
    command -v certbot >/dev/null || { command -v dnf >/dev/null && dnf install -y certbot || apt-get install -y certbot; }
    certbot certonly --webroot -w /var/www/letsencrypt -d "$PUBLIC_FQDN" --email "$CERTBOT_EMAIL" \
      --agree-tos --non-interactive --deploy-hook "systemctl reload nginx"
  else
    echo "No certificate at $TLS_CERT. Point DNS for $PUBLIC_FQDN at this instance, then rerun with" >&2
    echo "  sudo CERTBOT_EMAIL=<email> ./install-web.sh" >&2
    exit 3
  fi
fi

install -m 0644 urbanpulse.conf /etc/nginx/conf.d/urbanpulse.conf
nginx -t
systemctl enable --now nginx
systemctl reload nginx
ls -1dt "$base"/releases/*/ | tail -n +6 | xargs -r rm -rf
echo "urbanpulse-web $version is live at https://$PUBLIC_FQDN"
