#!/usr/bin/env bash
# LUXURY PANEL development installer.
# Production use is disabled until clean-server, upgrade and rollback tests pass.
set -Eeuo pipefail
umask 077

readonly REPO_URL="https://github.com/amiinnoriizade-lang/luxury-panell.git"
readonly INSTALL_DIR="/opt/luxury-panel"
readonly BIN_PATH="/usr/local/bin/luxury-panel"
readonly MENU_PATH="/usr/local/bin/luxury"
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
DB_ROLE_CREATED=0
DB_CREATED=0
SYSTEM_USER_CREATED=0
INSTALL_DIR_CREATED=0
BIN_CREATED=0
MENU_CREATED=0
CONFIG_DIR_CREATED=0
ACME_ROOT_CREATED=0
SERVICE_UNIT_CREATED=0
NGINX_CONFIG_CREATED=0
NGINX_LINK_CREATED=0
CERTBOT_HOOK_CREATED=0
CERTBOT_TIMER_CREATED=0
CERTIFICATE_CREATED=0
UFW_PANEL_RULE_ADDED=0
UFW_HTTP_RULE_ADDED=0
CERTBOT_LINK_CREATED=0

log() { printf '[LUXURY PANEL] %s\n' "$*"; }
die() { printf '[ERROR] %s\n' "$*" >&2; exit 1; }
cleanup() {
  local rc=$?
  trap - EXIT
  set +e
  rm -rf "$TMP_DIR"
  if [[ $rc -ne 0 && $INSTALL_FINISHED -eq 0 ]]; then
    printf '\n[WARNING] Installation failed. Rolling back only resources created by this run.\n' >&2
    if [[ "$SERVICE_UNIT_CREATED" == "1" ]]; then
      systemctl disable --now luxury-panel >/dev/null 2>&1 || true
      rm -f "$SERVICE_FILE"
    fi
    if [[ "$NGINX_LINK_CREATED" == "1" ]]; then rm -f "$NGINX_ENABLED"; fi
    if [[ "$NGINX_CONFIG_CREATED" == "1" ]]; then
      rm -f "$NGINX_AVAILABLE"
      if command -v nginx >/dev/null 2>&1 && nginx -t >/dev/null 2>&1; then
        systemctl reload nginx >/dev/null 2>&1 || true
      fi
    fi
    if [[ "$CERTBOT_HOOK_CREATED" == "1" ]]; then
      rm -f /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload
    fi
    if [[ "$CERTBOT_TIMER_CREATED" == "1" ]]; then
      systemctl disable --now luxury-panel-certbot-renew.timer >/dev/null 2>&1 || true
      rm -f /etc/systemd/system/luxury-panel-certbot-renew.timer /etc/systemd/system/luxury-panel-certbot-renew.service
    fi
    if [[ "$CERTIFICATE_CREATED" == "1" ]]; then
      if [[ -x /snap/bin/certbot ]]; then
        /snap/bin/certbot delete --non-interactive --cert-name "$PANEL_HOST" >/dev/null 2>&1 || true
      elif command -v certbot >/dev/null 2>&1; then
        certbot delete --non-interactive --cert-name "$PANEL_HOST" >/dev/null 2>&1 || true
      fi
    fi
    if [[ "$CERTBOT_LINK_CREATED" == "1" ]]; then rm -f /usr/local/bin/certbot; fi
    if [[ "$UFW_PANEL_RULE_ADDED" == "1" ]] && command -v ufw >/dev/null 2>&1; then
      ufw --force delete allow "$PANEL_PORT/tcp" >/dev/null 2>&1 || true
    fi
    if [[ "$UFW_HTTP_RULE_ADDED" == "1" ]] && command -v ufw >/dev/null 2>&1; then
      ufw --force delete allow 80/tcp >/dev/null 2>&1 || true
    fi
    if [[ "$DB_CREATED" == "1" ]] && command -v dropdb >/dev/null 2>&1; then
      runuser -u postgres -- dropdb --if-exists "$DB_NAME" >/dev/null 2>&1 || true
    fi
    if [[ "$DB_ROLE_CREATED" == "1" ]] && command -v dropuser >/dev/null 2>&1; then
      runuser -u postgres -- dropuser --if-exists "$DB_USER" >/dev/null 2>&1 || true
    fi
    if [[ "$SERVICE_UNIT_CREATED" == "1" || "$CERTBOT_TIMER_CREATED" == "1" ]]; then
      systemctl daemon-reload >/dev/null 2>&1 || true
    fi
    if [[ "$SYSTEM_USER_CREATED" == "1" ]]; then
      userdel --remove luxury-panel >/dev/null 2>&1 || true
      groupdel luxury-panel >/dev/null 2>&1 || true
    fi
    if [[ "$INSTALL_DIR_CREATED" == "1" ]]; then rm -rf "$INSTALL_DIR"; fi
    if [[ "$BIN_CREATED" == "1" ]]; then rm -f "$BIN_PATH"; fi
    if [[ "$MENU_CREATED" == "1" ]]; then rm -f "$MENU_PATH"; fi
    if [[ "$CONFIG_DIR_CREATED" == "1" ]]; then rm -rf "$CONFIG_DIR"; fi
    if [[ "$ACME_ROOT_CREATED" == "1" ]]; then rm -rf "$ACME_ROOT"; fi
    printf '[WARNING] App-owned files, database objects and explicitly added firewall rules were rolled back where possible. OS packages and shared services remain installed.\n' >&2
  fi
  unset ADMIN_PASSWORD SETUP_TOKEN MASTER_KEY DB_PASSWORD API_TOKEN TOKEN_RESPONSE SETUP_RESPONSE SETUP_PAYLOAD CSRF_TOKEN SESSION_COOKIE 2>/dev/null || true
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
[[ ! -e "$INSTALL_DIR" && ! -e "$BIN_PATH" && ! -e "$MENU_PATH" && ! -e "$CONFIG_DIR" && ! -e "$SERVICE_FILE" && ! -e "$NGINX_AVAILABLE" && ! -e "$NGINX_ENABLED" && ! -e /var/lib/luxury-panel && ! -e "$ACME_ROOT" ]] || die "An existing LUXURY PANEL installation path was found; refusing to overwrite it"
if id luxury-panel >/dev/null 2>&1; then die "The luxury-panel system account already exists; refusing to reuse it"; fi

printf '\nLUXURY PANEL — initial installation\n'
random_hex() { openssl rand -hex "$1"; }
read -r -p "Domain (leave blank to use the detected public IP without SSL): " PANEL_HOST
PANEL_HOST="${PANEL_HOST%.}"
if [[ -z "$PANEL_HOST" ]]; then
  PANEL_HOST="$(curl -4fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)"
  [[ -n "$PANEL_HOST" ]] || die "Could not detect the public IPv4 address. Re-run and enter the server IP or a domain."
  SSL_ENABLED="no"
else
  [[ "$PANEL_HOST" != *"/"* && "$PANEL_HOST" != *"://"* ]] || die "Enter a bare domain or IP address without scheme or path"
  if python3 -c 'import ipaddress,sys; ipaddress.ip_address(sys.argv[1])' "$PANEL_HOST" 2>/dev/null; then
    SSL_ENABLED="no"
    log "An IP address was entered; automatic Let's Encrypt issuance is skipped. Use a domain for automatic SSL."
  else
    SSL_ENABLED="no"
    if ask_yes_no "Obtain a Let's Encrypt SSL certificate for this domain?" "y"; then SSL_ENABLED="yes"; fi
  fi
fi

if [[ "$SSL_ENABLED" == "yes" ]]; then DEFAULT_PORT=443; else DEFAULT_PORT=8080; fi
RANDOM_PORT="$(shuf -i 20000-60000 -n 1)"
while ss -H -ltn "sport = :$RANDOM_PORT" | grep -q .; do RANDOM_PORT="$(shuf -i 20000-60000 -n 1)"; done
read -r -p "Panel port [$RANDOM_PORT]: " PANEL_PORT
PANEL_PORT="${PANEL_PORT:-$RANDOM_PORT}"
[[ "$PANEL_PORT" =~ ^[0-9]{1,5}$ ]] || die "Panel port must be numeric"
(( PANEL_PORT >= 1 && PANEL_PORT <= 65535 )) || die "Panel port must be between 1 and 65535"
if [[ "$SSL_ENABLED" == "yes" && "$PANEL_PORT" == "80" ]]; then die "Port 80 is reserved for the HTTP certificate challenge when SSL is enabled"; fi

RANDOM_WEB_PATH="/lp-$(random_hex 6)/"
read -r -p "Panel WebPath [$RANDOM_WEB_PATH]: " WEB_PATH
WEB_PATH="${WEB_PATH:-$RANDOM_WEB_PATH}"
if [[ "$WEB_PATH" != "/" ]]; then
  [[ "$WEB_PATH" == /* ]] || die "WebPath must begin with /"
  [[ "$WEB_PATH" =~ ^(/[A-Za-z0-9._~-]+)+/?$ ]] || die "WebPath contains unsupported characters or path segments"
  [[ "$WEB_PATH" != *".."* ]] || die "WebPath cannot contain .."
  WEB_PATH="${WEB_PATH%/}/"
fi

RANDOM_ADMIN="admin-$(random_hex 3)"
read -r -p "Administrator username [$RANDOM_ADMIN]: " ADMIN_USERNAME
ADMIN_USERNAME="${ADMIN_USERNAME:-$RANDOM_ADMIN}"
(( ${#ADMIN_USERNAME} >= 1 && ${#ADMIN_USERNAME} <= 128 )) || die "Administrator username must be 1–128 characters"
[[ "$ADMIN_USERNAME" != *$'\n'* && "$ADMIN_USERNAME" != *$'\r'* ]] || die "Administrator username cannot contain a newline"
RANDOM_PASSWORD="$(random_hex 18)"
read -r -s -p "Administrator password (leave blank to generate a secure random password): " ADMIN_PASSWORD
printf '\n'
ADMIN_PASSWORD="${ADMIN_PASSWORD:-$RANDOM_PASSWORD}"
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
if [[ "$SSL_ENABLED" == "yes" ]]; then
  [[ ! -e "/etc/letsencrypt/live/$PANEL_HOST" ]] || die "A certificate for this host already exists; refusing to alter it"
  [[ ! -e /usr/local/bin/certbot && ! -L /usr/local/bin/certbot ]] || die "/usr/local/bin/certbot already exists; refusing to replace it"
  [[ ! -e /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload ]] || die "The LUXURY PANEL Certbot deploy hook path already exists"
  [[ ! -e /etc/systemd/system/luxury-panel-certbot-renew.service && ! -e /etc/systemd/system/luxury-panel-certbot-renew.timer ]] || die "LUXURY PANEL Certbot renewal unit files already exist"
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

# Nginx may share an occupied port only when every existing listener belongs to Nginx.
PANEL_LISTENERS="$(ss -H -ltnp "sport = :$PANEL_PORT")"
if [[ -n "$PANEL_LISTENERS" ]] && printf '%s\n' "$PANEL_LISTENERS" | grep -vq nginx; then
  die "Panel port $PANEL_PORT is occupied by a non-Nginx service"
fi
HTTP_LISTENERS="$(ss -H -ltnp 'sport = :80')"
if [[ -n "$HTTP_LISTENERS" ]] && printf '%s\n' "$HTTP_LISTENERS" | grep -vq nginx; then
  die "Port 80 is occupied by a non-Nginx service; the reverse proxy cannot be installed safely"
fi
if ss -H -ltn "sport = :$BACKEND_PORT" | grep -q .; then
  die "Internal API port $BACKEND_PORT is already in use"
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
  ln -s /snap/bin/certbot /usr/local/bin/certbot
  CERTBOT_LINK_CREATED=1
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

log "Building LUXURY PANEL from the main branch"
INSTALL_DIR_CREATED=1
git clone --depth 1 "$REPO_URL" "$INSTALL_DIR"
(
  cd "$INSTALL_DIR/web"
  npm ci
  npm audit --audit-level=high
  npm run build
)
(
  cd "$INSTALL_DIR"
  BIN_CREATED=1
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
DB_ROLE_CREATED=1
runuser -u postgres -- createdb --owner="$DB_USER" "$DB_NAME"
DB_CREATED=1
useradd --system --user-group --home-dir /var/lib/luxury-panel --create-home --shell /usr/sbin/nologin luxury-panel
SYSTEM_USER_CREATED=1
CONFIG_DIR_CREATED=1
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

SERVICE_UNIT_CREATED=1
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

ACME_ROOT_CREATED=1
install -d -m 0755 "$ACME_ROOT"
install -d -m 0755 /etc/nginx/sites-available /etc/nginx/sites-enabled
if [[ "$SSL_ENABLED" == "yes" ]]; then
  NGINX_CONFIG_CREATED=1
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
  NGINX_LINK_CREATED=1
  ln -s "$NGINX_AVAILABLE" "$NGINX_ENABLED"
  nginx -t
  systemctl enable --now nginx
  systemctl reload nginx
  if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
    if ! ufw status | awk '$1 == "80/tcp" && $2 == "ALLOW" && $3 == "IN" { found=1 } END { exit !found }'; then
      ufw allow 80/tcp
      UFW_HTTP_RULE_ADDED=1
    fi
  fi
  CERTIFICATE_CREATED=1
  if [[ "$HOST_IS_IP" == "yes" ]]; then
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --preferred-profile shortlived --webroot --webroot-path "$ACME_ROOT" --ip-address "$PANEL_HOST"
  else
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --webroot -w "$ACME_ROOT" -d "$PANEL_HOST"
  fi
  CERTBOT_HOOK_CREATED=1
  install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
  cat > /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload <<'EOF'
#!/bin/sh
systemctl reload nginx
EOF
  chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload
  if systemctl list-unit-files snap.certbot.renew.timer --no-legend | grep -q snap.certbot.renew.timer; then
    systemctl enable --now snap.certbot.renew.timer
  else
    CERTBOT_TIMER_CREATED=1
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
  NGINX_CONFIG_CREATED=1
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
SERVICE_UNIT_CREATED=1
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
curl -fsS -H "Authorization: Bearer $API_TOKEN" "$API_BASE/integrations/whoami" >/dev/null || die "New API token failed its local verification request"

if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
  if ! ufw status | awk -v rule="$PANEL_PORT/tcp" '$1 == rule && $2 == "ALLOW" && $3 == "IN" { found=1 } END { exit !found }'; then
    ufw allow "$PANEL_PORT/tcp"
    UFW_PANEL_RULE_ADDED=1
  fi
  log "Added only explicitly approved missing UFW allow rules; UFW was not enabled or reset."
fi

# Install the interactive terminal management command.
MENU_CREATED=1
cat > "$MENU_PATH" <<'MENU'
#!/usr/bin/env bash
set -Eeuo pipefail
while true; do
  clear 2>/dev/null || true
  printf '\n  LUXURY PANEL — SERVER MENU\n'
  printf '  --------------------------------\n'
  printf '  1) Service status\n'
  printf '  2) Restart panel\n'
  printf '  3) View recent logs\n'
  printf '  4) Show panel configuration\n'
  printf '  5) Update panel (not yet available)\n'
  printf '  0) Exit\n\n'
  read -r -p '  Select: ' choice
  case "$choice" in
    1) systemctl --no-pager --full status luxury-panel || true; read -r -p 'Press Enter...' _ ;;
    2) systemctl restart luxury-panel && echo 'Panel restarted.'; read -r -p 'Press Enter...' _ ;;
    3) journalctl -u luxury-panel -n 80 --no-pager; read -r -p 'Press Enter...' _ ;;
    4) if [[ -r /etc/luxury-panel/panel.env ]]; then
         grep -E '^(LUXURY_LISTEN_HOST|LUXURY_LISTEN_PORT|LUXURY_WEB_PATH)=' /etc/luxury-panel/panel.env
       else echo 'Configuration file unavailable.'; fi
       read -r -p 'Press Enter...' _ ;;
    5) echo 'Safe in-place upgrades are not implemented yet.'; read -r -p 'Press Enter...' _ ;;
    0) exit 0 ;;
    *) echo 'Invalid selection.'; sleep 1 ;;
  esac
done
MENU
chmod 0755 "$MENU_PATH"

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
printf 'Secret master key: stored in %s; back up this file securely and never share it.\n' "$ENV_FILE"
if [[ "$SSL_ENABLED" != "yes" ]]; then
  printf 'WARNING: SSL is disabled. Do not expose administrator credentials over an untrusted network.\n'
fi
printf 'Service: systemctl status luxury-panel\n'
printf 'Logs:    journalctl -u luxury-panel -n 100 --no-pager\n'

unset ADMIN_PASSWORD SETUP_TOKEN MASTER_KEY DB_PASSWORD API_TOKEN TOKEN_RESPONSE SETUP_RESPONSE SETUP_PAYLOAD CSRF_TOKEN SESSION_COOKIE
\n'* && "$ADMIN_USERNAME" != *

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
if [[ "$SSL_ENABLED" == "yes" ]]; then
  [[ ! -e "/etc/letsencrypt/live/$PANEL_HOST" ]] || die "A certificate for this host already exists; refusing to alter it"
  [[ ! -e /usr/local/bin/certbot && ! -L /usr/local/bin/certbot ]] || die "/usr/local/bin/certbot already exists; refusing to replace it"
  [[ ! -e /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload ]] || die "The LUXURY PANEL Certbot deploy hook path already exists"
  [[ ! -e /etc/systemd/system/luxury-panel-certbot-renew.service && ! -e /etc/systemd/system/luxury-panel-certbot-renew.timer ]] || die "LUXURY PANEL Certbot renewal unit files already exist"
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

# Nginx may share an occupied port only when every existing listener belongs to Nginx.
PANEL_LISTENERS="$(ss -H -ltnp "sport = :$PANEL_PORT")"
if [[ -n "$PANEL_LISTENERS" ]] && printf '%s\n' "$PANEL_LISTENERS" | grep -vq nginx; then
  die "Panel port $PANEL_PORT is occupied by a non-Nginx service"
fi
HTTP_LISTENERS="$(ss -H -ltnp 'sport = :80')"
if [[ -n "$HTTP_LISTENERS" ]] && printf '%s\n' "$HTTP_LISTENERS" | grep -vq nginx; then
  die "Port 80 is occupied by a non-Nginx service; the reverse proxy cannot be installed safely"
fi
if ss -H -ltn "sport = :$BACKEND_PORT" | grep -q .; then
  die "Internal API port $BACKEND_PORT is already in use"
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
  ln -s /snap/bin/certbot /usr/local/bin/certbot
  CERTBOT_LINK_CREATED=1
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

log "Building LUXURY PANEL from the main branch"
INSTALL_DIR_CREATED=1
git clone --depth 1 "$REPO_URL" "$INSTALL_DIR"
(
  cd "$INSTALL_DIR/web"
  npm ci
  npm audit --audit-level=high
  npm run build
)
(
  cd "$INSTALL_DIR"
  BIN_CREATED=1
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
DB_ROLE_CREATED=1
runuser -u postgres -- createdb --owner="$DB_USER" "$DB_NAME"
DB_CREATED=1
useradd --system --user-group --home-dir /var/lib/luxury-panel --create-home --shell /usr/sbin/nologin luxury-panel
SYSTEM_USER_CREATED=1
CONFIG_DIR_CREATED=1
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

SERVICE_UNIT_CREATED=1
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

ACME_ROOT_CREATED=1
install -d -m 0755 "$ACME_ROOT"
install -d -m 0755 /etc/nginx/sites-available /etc/nginx/sites-enabled
if [[ "$SSL_ENABLED" == "yes" ]]; then
  NGINX_CONFIG_CREATED=1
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
  NGINX_LINK_CREATED=1
  ln -s "$NGINX_AVAILABLE" "$NGINX_ENABLED"
  nginx -t
  systemctl enable --now nginx
  systemctl reload nginx
  if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
    if ! ufw status | awk '$1 == "80/tcp" && $2 == "ALLOW" && $3 == "IN" { found=1 } END { exit !found }'; then
      ufw allow 80/tcp
      UFW_HTTP_RULE_ADDED=1
    fi
  fi
  CERTIFICATE_CREATED=1
  if [[ "$HOST_IS_IP" == "yes" ]]; then
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --preferred-profile shortlived --webroot --webroot-path "$ACME_ROOT" --ip-address "$PANEL_HOST"
  else
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --webroot -w "$ACME_ROOT" -d "$PANEL_HOST"
  fi
  CERTBOT_HOOK_CREATED=1
  install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
  cat > /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload <<'EOF'
#!/bin/sh
systemctl reload nginx
EOF
  chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload
  if systemctl list-unit-files snap.certbot.renew.timer --no-legend | grep -q snap.certbot.renew.timer; then
    systemctl enable --now snap.certbot.renew.timer
  else
    CERTBOT_TIMER_CREATED=1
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
  NGINX_CONFIG_CREATED=1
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
SERVICE_UNIT_CREATED=1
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
curl -fsS -H "Authorization: Bearer $API_TOKEN" "$API_BASE/integrations/whoami" >/dev/null || die "New API token failed its local verification request"

if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
  if ! ufw status | awk -v rule="$PANEL_PORT/tcp" '$1 == rule && $2 == "ALLOW" && $3 == "IN" { found=1 } END { exit !found }'; then
    ufw allow "$PANEL_PORT/tcp"
    UFW_PANEL_RULE_ADDED=1
  fi
  log "Added only explicitly approved missing UFW allow rules; UFW was not enabled or reset."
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
printf 'Secret master key: stored in %s; back up this file securely and never share it.\n' "$ENV_FILE"
if [[ "$SSL_ENABLED" != "yes" ]]; then
  printf 'WARNING: SSL is disabled. Do not expose administrator credentials over an untrusted network.\n'
fi
printf 'Service: systemctl status luxury-panel\n'
printf 'Logs:    journalctl -u luxury-panel -n 100 --no-pager\n'

unset ADMIN_PASSWORD SETUP_TOKEN MASTER_KEY DB_PASSWORD API_TOKEN TOKEN_RESPONSE SETUP_RESPONSE SETUP_PAYLOAD CSRF_TOKEN SESSION_COOKIE
\r'* ]] || die "Administrator username cannot contain a newline"
RANDOM_PASSWORD="$(random_hex 18)"
read -r -s -p "Administrator password (leave blank to generate a secure random password): " ADMIN_PASSWORD
printf '\n'
ADMIN_PASSWORD="${ADMIN_PASSWORD:-$RANDOM_PASSWORD}"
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
if [[ "$SSL_ENABLED" == "yes" ]]; then
  [[ ! -e "/etc/letsencrypt/live/$PANEL_HOST" ]] || die "A certificate for this host already exists; refusing to alter it"
  [[ ! -e /usr/local/bin/certbot && ! -L /usr/local/bin/certbot ]] || die "/usr/local/bin/certbot already exists; refusing to replace it"
  [[ ! -e /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload ]] || die "The LUXURY PANEL Certbot deploy hook path already exists"
  [[ ! -e /etc/systemd/system/luxury-panel-certbot-renew.service && ! -e /etc/systemd/system/luxury-panel-certbot-renew.timer ]] || die "LUXURY PANEL Certbot renewal unit files already exist"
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

# Nginx may share an occupied port only when every existing listener belongs to Nginx.
PANEL_LISTENERS="$(ss -H -ltnp "sport = :$PANEL_PORT")"
if [[ -n "$PANEL_LISTENERS" ]] && printf '%s\n' "$PANEL_LISTENERS" | grep -vq nginx; then
  die "Panel port $PANEL_PORT is occupied by a non-Nginx service"
fi
HTTP_LISTENERS="$(ss -H -ltnp 'sport = :80')"
if [[ -n "$HTTP_LISTENERS" ]] && printf '%s\n' "$HTTP_LISTENERS" | grep -vq nginx; then
  die "Port 80 is occupied by a non-Nginx service; the reverse proxy cannot be installed safely"
fi
if ss -H -ltn "sport = :$BACKEND_PORT" | grep -q .; then
  die "Internal API port $BACKEND_PORT is already in use"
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
  ln -s /snap/bin/certbot /usr/local/bin/certbot
  CERTBOT_LINK_CREATED=1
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

log "Building LUXURY PANEL from the main branch"
INSTALL_DIR_CREATED=1
git clone --depth 1 "$REPO_URL" "$INSTALL_DIR"
(
  cd "$INSTALL_DIR/web"
  npm ci
  npm audit --audit-level=high
  npm run build
)
(
  cd "$INSTALL_DIR"
  BIN_CREATED=1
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
DB_ROLE_CREATED=1
runuser -u postgres -- createdb --owner="$DB_USER" "$DB_NAME"
DB_CREATED=1
useradd --system --user-group --home-dir /var/lib/luxury-panel --create-home --shell /usr/sbin/nologin luxury-panel
SYSTEM_USER_CREATED=1
CONFIG_DIR_CREATED=1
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

SERVICE_UNIT_CREATED=1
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

ACME_ROOT_CREATED=1
install -d -m 0755 "$ACME_ROOT"
install -d -m 0755 /etc/nginx/sites-available /etc/nginx/sites-enabled
if [[ "$SSL_ENABLED" == "yes" ]]; then
  NGINX_CONFIG_CREATED=1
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
  NGINX_LINK_CREATED=1
  ln -s "$NGINX_AVAILABLE" "$NGINX_ENABLED"
  nginx -t
  systemctl enable --now nginx
  systemctl reload nginx
  if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
    if ! ufw status | awk '$1 == "80/tcp" && $2 == "ALLOW" && $3 == "IN" { found=1 } END { exit !found }'; then
      ufw allow 80/tcp
      UFW_HTTP_RULE_ADDED=1
    fi
  fi
  CERTIFICATE_CREATED=1
  if [[ "$HOST_IS_IP" == "yes" ]]; then
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --preferred-profile shortlived --webroot --webroot-path "$ACME_ROOT" --ip-address "$PANEL_HOST"
  else
    certbot certonly --non-interactive --agree-tos --email "$LE_EMAIL" --webroot -w "$ACME_ROOT" -d "$PANEL_HOST"
  fi
  CERTBOT_HOOK_CREATED=1
  install -d -m 0755 /etc/letsencrypt/renewal-hooks/deploy
  cat > /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload <<'EOF'
#!/bin/sh
systemctl reload nginx
EOF
  chmod 0755 /etc/letsencrypt/renewal-hooks/deploy/50-luxury-panel-nginx-reload
  if systemctl list-unit-files snap.certbot.renew.timer --no-legend | grep -q snap.certbot.renew.timer; then
    systemctl enable --now snap.certbot.renew.timer
  else
    CERTBOT_TIMER_CREATED=1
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
  NGINX_CONFIG_CREATED=1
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
SERVICE_UNIT_CREATED=1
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
curl -fsS -H "Authorization: Bearer $API_TOKEN" "$API_BASE/integrations/whoami" >/dev/null || die "New API token failed its local verification request"

if [[ "$FIREWALL_ALLOW" == "yes" ]]; then
  if ! ufw status | awk -v rule="$PANEL_PORT/tcp" '$1 == rule && $2 == "ALLOW" && $3 == "IN" { found=1 } END { exit !found }'; then
    ufw allow "$PANEL_PORT/tcp"
    UFW_PANEL_RULE_ADDED=1
  fi
  log "Added only explicitly approved missing UFW allow rules; UFW was not enabled or reset."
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
printf 'Secret master key: stored in %s; back up this file securely and never share it.\n' "$ENV_FILE"
if [[ "$SSL_ENABLED" != "yes" ]]; then
  printf 'WARNING: SSL is disabled. Do not expose administrator credentials over an untrusted network.\n'
fi
printf 'Service: systemctl status luxury-panel\n'
printf 'Logs:    journalctl -u luxury-panel -n 100 --no-pager\n'

unset ADMIN_PASSWORD SETUP_TOKEN MASTER_KEY DB_PASSWORD API_TOKEN TOKEN_RESPONSE SETUP_RESPONSE SETUP_PAYLOAD CSRF_TOKEN SESSION_COOKIE
