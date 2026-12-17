#!/usr/bin/env bash
# LUXURY PANEL development installer.
# Production use is disabled until clean-server, upgrade and rollback tests pass.
set -Eeuo pipefail
umask 077

readonly REPO_URL="https://github.com/amiinnoriizade-lang/luxury-panell.git"
readonly INSTALL_DIR="/opt/luxury-panel"
readonly BIN_PATH="/usr/local/bin/luxury-panel"
readonly CONFIG_DIR="/etc/luxury-panel"
readonly ENV_FILE="${CONFIG_DIR}/panel.env"
readonly SERVICE_FILE="/etc/systemd/system/luxury-panel.service"
readonly NGINX_AVAILABLE="/etc/nginx/sites-available/luxury-panel.conf"
readonly NGINX_ENABLED="/etc/nginx/sites-enabled/luxury-panel.conf"
readonly ACME_ROOT="/var/www/luxury-panel-acme"
readonly DB_NAME="luxury_panel"
readonly DB_USER="luxury_panel"
readonly BACKEND_PORT="8787"

TMP_DIR="$(mktemp -d)"
INSTALL_FINISHED=0

log() { printf '[LUXURY PANEL] %s\n' "$*"; }
die() { printf '[ERROR] %s\n' "$*" >&2; exit 1; }
cleanup() {
  local rc=$?
  rm -rf "$TMP_DIR"
  if [[ $rc -ne 0 && $INSTALL_FINISHED -eq 0 ]]; then
    printf '\n[WARNING] Installation stopped before completion. Existing firewall policy was not flushed.\n' >&2
    printf 'Review resources created under %s, %s and %s before retrying. No automatic destructive rollback was attempted.\n' "$INSTALL_DIR" "$CONFIG_DIR" "$NGINX_AVAILABLE" >&2
  fi
}
trap cleanup EXIT

ask_yes_no() {
  local prompt="$1" default="${2:-n}" answer
  if [[ "$default" == "y" ]]; then
    read -r -p "$prompt [Y/n]: " answer
    answer="${answer:-y}"
  else
    read -r -p "$prompt [y/N]: " answer
    answer="${answer:-n}"
  fi
  [[ "$answer" =~ ^[Yy]$ ]]
}

[[ $EUID -eq 0 ]] || die "Run as root: curl -fsSL .../install.sh | sudo bash"
[[ -r /etc/os-release ]] || die "Cannot identify operating system"
. /etc/os-release
[[ "${ID:-}" == "ubuntu" && "${VERSION_ID:-}" == "24.04" ]] || die "Only Ubuntu Server 24.04 LTS is supported by this development installer"
[[ "$(uname -m)" == "x86_64" ]] || die "Only x86_64 is supported by this development installer"
[[ ! -e "$INSTALL_DIR" && ! -e "$BIN_PATH" && ! -e "$CONFIG_DIR" && ! -e "$SERVICE_FILE" && ! -e "$NGINX_AVAILABLE" && ! -e "$NGINX_ENABLED" && ! -e /var/lib/luxury-panel ]] || die "An existing LUXURY PANEL installation path was found; refusing to overwrite it"
if id luxury-panel >/dev/null 2>&1; then die "The luxury-panel system account already exists; refusing to reuse it"; fi

printf '\nLUXURY PANEL — initial installation\n'
read -r -p "Domain or IP address: " PANEL_HOST
PANEL_HOST="${PANEL_HOST%.}"
[[ -n "$PANEL_HOST" && "$PANEL_HOST" != *"/"* && "$PANEL_HOST" != *"://"* ]] || die "Enter a bare domain or IP address without scheme or path"

SSL_ENABLED="no"
if ask_yes_no "Obtain a Let's Encrypt SSL certificate?" "y"; then
  SSL_ENABLED="yes"
fi

DEFAULT_PORT=8080
if [[ "$SSL_ENABLED" == "yes" ]]; then DEFAULT_PORT=443; fi
read -r -p "Panel port [$DEFAULT_PORT]: " PANEL_PORT
PANEL_PORT="${PANEL_PORT:-$DEFAULT_PORT}"
[[ "$PANEL_PORT" =~ ^[0-9]{1,5}$ ]] || die "Panel port must be numeric"
(( PANEL_PORT >= 1 && PANEL_PORT <= 65535 )) || die "Panel port must be between 1 and 65535"
if [[ "$SSL_ENABLED" == "yes" && "$PANEL_PORT" == "80" ]]; then
  die "Port 80 is reserved for the HTTP certificate challenge when SSL is enabled"
fi

read -r -p "Panel WebPath [/amin/]: " WEB_PATH
WEB_PATH="${WEB_PATH:-/amin/}"
if [[ "$WEB_PATH" != "/" ]]; then
  [[ "$WEB_PATH" == /* ]] || die "WebPath must begin with /"
  [[ "$WEB_PATH" =~ ^(/[A-Za-z0-9._~-]+)+/?$ ]] || die "WebPath contains unsupported characters or path segments"
  [[ "$WEB_PATH" != *".."* ]] || die "WebPath cannot contain .."
  WEB_PATH="${WEB_PATH%/}/"
fi

read -r -p "Administrator username [admin]: " ADMIN_USERNAME
ADMIN_USERNAME="${ADMIN_USERNAME:-admin}"
(( ${#ADMIN_USERNAME} >= 1 && ${#ADMIN_USERNAME} <= 128 )) || die "Administrator username must be 1–128 characters"
[[ "$ADMIN_USERNAME" != *$'\n'* && "$ADMIN_USERNAME" != *$'\r'* ]] || die "Administrator username cannot contain a newline"
read -r -s -p "Administrator password (no artificial length limit): " ADMIN_PASSWORD
printf '\n'
[[ -n "$ADMIN_PASSWORD" ]] || die "Administrator password cannot be empty"

LE_EMAIL=""
if [[ "$SSL_ENABLED" == "yes" ]]; then
  read -r -p "Let's Encrypt email: " LE_EMAIL
  [[ "$LE_EMAIL" == *@*.* ]] || die "A valid email address is required for certificate issuance"
fi

FIREWALL_ALLOW="no"
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  if ask_yes_no "UFW is active. Add allow rules for the panel port and HTTP certificate challenge only?"; then
    FIREWALL_ALLOW="yes"
  fi
else
  log "UFW is not active. The installer will not enable a firewall or modify nftables/iptables."
fi

python3 - "$PANEL_HOST" <<'PY'
import ipaddress, re, sys
host = sys.argv[1]
try:
    ipaddress.ip_address(host)
except ValueError:
    if len(host) > 253 or not re.fullmatch(r"(?=.{1,253}$)(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}", host):
        raise SystemExit("Enter a valid DNS hostname or IP address.")
PY
if python3 -c 'import ipaddress,sys; ipaddress.ip_address(sys.argv[1])' "$PANEL_HOST" 2>/dev/null; then
  HOST_IS_IP="yes"
else
  HOST_IS_IP="no"
  PANEL_HOST="${PANEL_HOST,,}"
fi
if [[ "$PANEL_HOST" == *:* ]]; then
  DISPLAY_HOST="[$PANEL_HOST]"
  NGINX_SERVER_NAME="_"
else
  DISPLAY_HOST="$PANEL_HOST"
  NGINX_SERVER_NAME="$PANEL_HOST"
fi

if [[ -e "$INSTALL_DIR" || -e "$CONFIG_DIR" || -e "$SERVICE_FILE" || -e "$NGINX_AVAILABLE" || -e "$NGINX_ENABLED" ]]; then
  die "An installation resource appeared during preflight; refusing to overwrite it"
fi

log "Installing operating-system dependencies"
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y ca-certificates curl git build-essential golang-go nginx postgresql postgresql-contrib python3 openssl iproute2 util-linux snapd
curl -fsSL https://deb.nodesource.com/setup_22.x | bash -
apt-get install -y nodejs
if [[ "$SSL_ENABLED" == "yes" ]]; then
  systemctl enable --now snapd.socket
  if ! snap list core >/dev/null 2>&1; then snap install core; fi
  snap refresh core
  if snap list certbot >/dev/null 2>&1; then snap refresh certbot; else snap install --classic certbot; fi
  ln -sf /snap/bin/certbot /usr/local/bin/certbot
  CERTBOT_VERSION="$(certbot --version | awk '{print $2}')"
  python3 - "$CERTBOT_VERSION" <<'PY'
import re, sys
version = tuple(int(part) for part in re.findall(r"\d+", sys.argv[1])[:3])
if version < (5, 4, 0):
    raise SystemExit("Certbot 5.4.0 or newer is required for webroot-based IP certificates.")
PY
fi

node_major="$(node -p 'process.versions.node.split(".")[0]')"
(( node_major >= 22 )) || die "Node.js 22 or newer is required"
export GOTOOLCHAIN=auto

if ss -H -ltn "sport = :$PANEL_PORT" | grep -q .; then
  die "Panel port $PANEL_PORT is already in use; no service on that port was changed"
fi
if [[ "$SSL_ENABLED" == "yes" ]] && ss -H -ltnp 'sport = :80' | grep -q .; then
  if ! ss -H -ltnp 'sport = :80' | grep -q nginx; then
    die "Port 80 is occupied by a non-Nginx service; certificate issuance cannot proceed safely"
  fi
fi

log "Building LUXURY PANEL from the main branch"
git clone --depth 1 "$REPO_URL" "$INSTALL_DIR"
(
  cd "$INSTALL_DIR/web"
  npm ci
  npm audit --audit-level=high
  npm run build
)
(
  cd "$INSTALL_DIR"
  GOTOOLCHAIN=auto go build -trimpath -ldflags="-s -w" -o "$BIN_PATH" ./cmd/server
)

log "Preparing the dedicated PostgreSQL role and database"
systemctl enable --now postgresql
for _ in $(seq 1 30); do
  if pg_isready -q; then break; fi
  sleep 2
done
pg_isready -q || die "PostgreSQL did not become ready"
if runuser -u postgres -- psql -tAc "SELECT 1 FROM pg_roles WHERE rolname='$DB_USER'" | grep -q 1; then
  die "PostgreSQL role $DB_USER already exists; refusing to reuse it"
fi
if runuser -u postgres -- psql -tAc "SELECT 1 FROM pg_database WHERE datname='$DB_NAME'" | grep -q 1; then
  die "PostgreSQL database $DB_NAME already exists; refusing to reuse it"
fi
DB_PASSWORD="$(openssl rand -hex 32)"
# Keep the generated database password out of process arguments and shell history.
runuser -u postgres -- psql -v ON_ERROR_STOP=1 <<SQL
CREATE ROLE $DB_USER LOGIN PASSWORD '$DB_PASSWORD';
SQL
runuser -u postgres -- createdb --owner="$DB_USER" "$DB_NAME"
useradd --system --user-group --home-dir /var/lib/luxury-panel --create-home --shell /usr/sbin/nologin luxury-panel
install -d -m 0750 -o root -g luxury-panel "$CONFIG_DIR"
install -d -m 0750 -o luxury-panel -g luxury-panel /var/lib/luxury-panel
SETUP_TOKEN="$(openssl rand -hex 32)"
MASTER_KEY="$(openssl rand -hex 32)"
COOKIE_SECURE="true"
if [[ "$SSL_ENABLED" != "yes" ]]; then COOKIE_SECURE="false"; fi
cat > "$ENV_FILE" <<EOF
LUXURY_LISTEN_HOST=127.0.0.1
LUXURY_LISTEN_PORT=$BACKEND_PORT
LUXURY_WEB_PATH=$WEB_PATH
LUXURY_DATABASE_URL=postgres://$DB_USER:$DB_PASSWORD@127.0.0.1:5432/$DB_NAME?sslmode=disable
LUXURY_SETUP_TOKEN=$SETUP_TOKEN
LUXURY_MASTER_KEY=$MASTER_KEY
LUXURY_COOKIE_SECURE=$COOKIE_SECURE
EOF
chmod 0640 "$ENV_FILE"
chown root:luxury-panel "$ENV_FILE"

cat > "$SERVICE_FILE" <<EOF
[Unit]
Description=LUXURY PANEL API
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
Type=simple
User=luxury-panel
Group=luxury-panel
WorkingDirectory=$INSTALL_DIR
EnvironmentFile=$ENV_FILE
ExecStart=$BIN_PATH
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
StateDirectory=luxury-panel
ReadWritePaths=/var/lib/luxury-panel
LockPersonality=true
RestrictSUIDSGID=true

[Install]
WantedBy=multi-user.target
EOF

install -d -m 0755 "$ACME_ROOT"
install -d -m 0755 /etc/nginx/sites-available /etc/nginx/sites-enabled
if [[ "$SSL_ENABLED" == "yes" ]]; then
  cat > "$NGINX_AVAILABLE" <<EOF
server {
    listen 80;
    listen [::]:80;
    server_name $NGINX_SERVER_NAME;
    location ^~ /.well-known/acme-challenge/ {
        root $ACME_ROOT;
        try_files \$uri =404;
    }
    location / { return 404; }
}
EOF
  ln -s "$NGINX_AVAILABLE" "$NGINX_ENABLED"
  nginx -t
  systemctl enable --now nginx
  systemctl reload nginx
  if [[ "$FIREWALL_ALLOW" == "yes" ]]; then ufw allow 80/tcp; fi
  if [[ "$HOST_IS_IP" == "yes" ]]; then
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --preferred-profile shortlived --webroot --webroot-path "$ACME_ROOT" --ip-address "$PANEL_HOST"
  else
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --webroot -w "$ACME_ROOT" -d "$PANEL_HOST"
  fi
  install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
  cat > /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload <<'EOF'
#!/bin/sh
systemctl reload nginx
EOF
  chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload
  if systemctl list-unit-files snap.certbot.renew.timer --no-legend | grep -q snap.certbot.renew.timer; then
    systemctl enable --now snap.certbot.renew.timer
  else
    cat > /etc/systemd/system/luxury-panel-certbot-renew.service <<'EOF'
[Unit]
Description=Renew LUXURY PANEL TLS certificates

[Service]
Type=oneshot
ExecStart=/snap/bin/certbot renew -q
EOF
    cat > /etc/systemd/system/luxury-panel-certbot-renew.timer <<'EOF'
[Unit]
Description=Run Certbot renewal twice daily

[Timer]
OnBootSec=10min
OnUnitActiveSec=12h
RandomizedDelaySec=1h
Persistent=true

[Install]
WantedBy=timers.target
EOF
    systemctl daemon-reload
    systemctl enable --now luxury-panel-certbot-renew.timer
  fi
else
  systemctl enable --now nginx
fi

write_proxy_location() {
  if [[ "$WEB_PATH" == "/" ]]; then
    cat <<'EOF'
    location / {
        proxy_pass http://127.0.0.1:8787;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 60s;
    }
EOF
  else
    local bare_path="${WEB_PATH%/}"
    cat <<EOF
    location = $bare_path { return 308 $WEB_PATH; }
    location ^~ $WEB_PATH {
        proxy_pass http://127.0.0.1:8787;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 60s;
    }
EOF
  fi
}

if [[ "$SSL_ENABLED" == "yes" ]]; then
  PORT_SUFFIX=""
  if [[ "$PANEL_PORT" != "443" ]]; then PORT_SUFFIX=":$PANEL_PORT"; fi
  cat > "$NGINX_AVAILABLE" <<EOF
server {
    listen 80;
    listen [::]:80;
    server_name $NGINX_SERVER_NAME;
    location ^~ /.well-known/acme-challenge/ {
        root $ACME_ROOT;
        try_files \$uri =404;
    }
    location / { return 301 https://$DISPLAY_HOST$PORT_SUFFIX$WEB_PATH; }
}

server {
    listen $PANEL_PORT ssl;
    listen [::]:$PANEL_PORT ssl;
    server_name $NGINX_SERVER_NAME;
    ssl_certificate /etc/letsencrypt/live/$PANEL_HOST/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/$PANEL_HOST/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_session_cache shared:LuxurySSL:10m;
    ssl_session_timeout 1d;
    client_max_body_size 2m;
EOF
  write_proxy_location >> "$NGINX_AVAILABLE"
  printf '}\n' >> "$NGINX_AVAILABLE"
  PANEL_URL="https://$DISPLAY_HOST$PORT_SUFFIX$WEB_PATH"
else
  cat > "$NGINX_AVAILABLE" <<EOF
server {
    listen $PANEL_PORT;
    listen [::]:$PANEL_PORT;
    server_name $NGINX_SERVER_NAME;
    client_max_body_size 2m;
EOF
  write_proxy_location >> "$NGINX_AVAILABLE"
  printf '}\n' >> "$NGINX_AVAILABLE"
  if [[ "$PANEL_PORT" == "80" ]]; then
    PANEL_URL="http://$DISPLAY_HOST$WEB_PATH"
  else
    PANEL_URL="http://$DISPLAY_HOST:$PANEL_PORT$WEB_PATH"
  fi

fi

nginx -t
systemctl reload nginx

systemctl daemon-reload
systemctl enable --now luxury-panel

log "Waiting for the local API to become healthy"
for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:$BACKEND_PORT${WEB_PATH}healthz" >/dev/null; then break; fi
  sleep 2
done
curl -fsS "http://127.0.0.1:$BACKEND_PORT${WEB_PATH}healthz" >/dev/null || die "LUXURY PANEL API did not become healthy"

API_BASE="http://127.0.0.1:$BACKEND_PORT${WEB_PATH}api/v1"
SETUP_PAYLOAD="$(SETUP_TOKEN="$SETUP_TOKEN" ADMIN_USERNAME="$ADMIN_USERNAME" ADMIN_PASSWORD="$ADMIN_PASSWORD" python3 - <<'PY'
import json, os
print(json.dumps({
    "setup_token": os.environ["SETUP_TOKEN"],
    "username": os.environ["ADMIN_USERNAME"],
    "password": os.environ["ADMIN_PASSWORD"],
}))
PY
)"
log "Creating the first administrator and one-time API token"
printf '%s' "$SETUP_PAYLOAD" | curl -fsS -D "$TMP_DIR/setup.headers" -o "$TMP_DIR/setup.body" -H 'Content-Type: application/json' --data-binary @- "$API_BASE/setup"
SETUP_RESPONSE="$(cat "$TMP_DIR/setup.body")"
SESSION_COOKIE="$(awk 'tolower($1) == "set-cookie:" { sub(/;.*/, "", $2); print $2; exit }' "$TMP_DIR/setup.headers")"
[[ -n "$SESSION_COOKIE" ]] || die "Initial setup did not return a session cookie"
CSRF_TOKEN="$(printf '%s' "$SETUP_RESPONSE" | python3 -c 'import json,sys; print(json.load(sys.stdin)["csrf_token"])')"

sed -i '/^LUXURY_SETUP_TOKEN=/d' "$ENV_FILE"
systemctl restart luxury-panel
curl -fsS "http://127.0.0.1:$BACKEND_PORT${WEB_PATH}healthz" >/dev/null || die "Service failed after disabling the initial setup endpoint"

TOKEN_PAYLOAD='{"label":"installation-owner","expires_in_days":0,"scopes":["panel:read","nodes:read","nodes:write","accounts:read","accounts:write","protocols:read","protocols:write"]}'
# The Secure cookie is sent explicitly only over loopback during this bootstrap call.
TOKEN_RESPONSE="$(printf '%s' "$TOKEN_PAYLOAD" | curl -fsS -H "Cookie: $SESSION_COOKIE" -H 'Content-Type: application/json' -H "X-CSRF-Token: $CSRF_TOKEN" --data-binary @- "$API_BASE/api-tokens")"
API_TOKEN="$(printf '%s' "$TOKEN_RESPONSE" | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])')"

if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
  ufw allow "$PANEL_PORT/tcp"
  log "Added only the explicitly approved UFW allow rules; UFW was not enabled or reset."
fi

INSTALL_FINISHED=1
printf '\n'
printf 'LUXURY PANEL installation completed.\n'
printf 'Panel URL:       %s\n' "$PANEL_URL"
printf 'Panel port:      %s\n' "$PANEL_PORT"
printf 'WebPath:         %s\n' "$WEB_PATH"
printf 'Administrator:  %s\n' "$ADMIN_USERNAME"
printf 'Admin password: %s\n' "$ADMIN_PASSWORD"
printf 'API Token:       %s\n' "$API_TOKEN"
printf '\nCopy the API Token now. It is stored as a hash and cannot be displayed again.\n'
printf 'The initial setup token has been removed from the service environment.\n'
if [[ "$SSL_ENABLED" != "yes" ]]; then
  printf 'WARNING: SSL is disabled. Do not expose administrator credentials over an untrusted network.\n'
fi
printf 'Service: systemctl status luxury-panel\n'
printf 'Logs:    journalctl -u luxury-panel -n 100 --no-pager\n'

unset ADMIN_PASSWORD SETUP_TOKEN MASTER_KEY DB_PASSWORD API_TOKEN TOKEN_RESPONSE SETUP_RESPONSE SETUP_PAYLOAD CSRF_TOKEN SESSION_COOKIE
