#!/usr/bin/env bash
set -Eeuo pipefail
umask 022

APP_DIR="/opt/luxury-panel-demo"
UNIT="/etc/systemd/system/luxury-panel-demo.service"
REPO="https://github.com/amiinnoriizade-lang/luxury-panell.git"
PORT="${1:-8088}"
CREATED_DIR=0
CREATED_UNIT=0

log(){ printf '[LUXURY DEMO] %s\n' "$*"; }
die(){ printf '[ERROR] %s\n' "$*" >&2; exit 1; }
cleanup(){
  rc=$?
  if [[ $rc -ne 0 ]]; then
    [[ "$CREATED_UNIT" == 1 ]] && rm -f "$UNIT"
    [[ "$CREATED_DIR" == 1 ]] && rm -rf "$APP_DIR"
    systemctl daemon-reload >/dev/null 2>&1 || true
    log "Failed setup cleaned up its own files."
  fi
}
trap cleanup EXIT

[[ $EUID -eq 0 ]] || die "Run as root: curl -fsSL https://raw.githubusercontent.com/amiinnoriizade-lang/luxury-panell/main/demo-install.sh | sudo bash"
[[ -r /etc/os-release ]] || die "Cannot identify operating system"
. /etc/os-release
[[ "${ID:-}" == ubuntu && "${VERSION_ID:-}" == 24.04 ]] || die "This demo installer supports Ubuntu Server 24.04 only."
[[ "$PORT" =~ ^[0-9]{1,5}$ ]] && (( PORT >= 1024 && PORT <= 65535 )) || die "Port must be between 1024 and 65535."
[[ ! -e "$APP_DIR" && ! -e "$UNIT" ]] || die "Demo path or service already exists; refusing to overwrite."
if ss -H -ltn "sport = :$PORT" | grep -q .; then die "Port $PORT is already in use. Run with another port, e.g. bash demo-install.sh 8099."; fi

log "Checking build prerequisites (will not reinstall existing Node.js/npm)..."
export DEBIAN_FRONTEND=noninteractive

# NodeSource's nodejs package already includes npm. Do not ask Ubuntu APT
# to install its separate npm package: it conflicts with NodeSource nodejs.
MISSING_PACKAGES=()
command -v git >/dev/null 2>&1 || MISSING_PACKAGES+=(git)
command -v node >/dev/null 2>&1 || MISSING_PACKAGES+=(nodejs)
command -v python3 >/dev/null 2>&1 || MISSING_PACKAGES+=(python3)
command -v update-ca-certificates >/dev/null 2>&1 || MISSING_PACKAGES+=(ca-certificates)

if (( ${#MISSING_PACKAGES[@]} > 0 )); then
  log "Installing only missing prerequisites: ${MISSING_PACKAGES[*]}"
  apt-get update
  apt-get install -y --no-install-recommends "${MISSING_PACKAGES[@]}"
else
  log "System prerequisites are already present; skipping APT entirely."
fi

command -v npm >/dev/null 2>&1 || die "npm is missing. Install Node.js 18 or newer from a distribution that includes npm."
node --version | grep -Eq '^v(18|20|22|[2-9][0-9])\.' || die "Node.js 18 or newer is required; found $(node --version)."
log "Downloading the isolated preview source..."
mkdir -p "$APP_DIR"
CREATED_DIR=1
git clone --depth 1 --branch main "$REPO" "$APP_DIR/repo"
cd "$APP_DIR/repo/web"
npm install --no-audit --no-fund
npm run build
DIST="$APP_DIR/repo/internal/webui/dist"
[[ -s "$DIST/demo.html" ]] || die "Build did not produce demo.html; refusing to start an empty preview."

cat > "$UNIT" <<EOF
[Unit]
Description=LUXURY PANEL visual demo (mock data only)
After=network.target

[Service]
Type=simple
User=nobody
Group=nogroup
WorkingDirectory=$DIST
ExecStart=/usr/bin/python3 -m http.server $PORT --bind 0.0.0.0 --directory $DIST
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadOnlyPaths=$DIST

[Install]
WantedBy=multi-user.target
EOF
CREATED_UNIT=1
systemctl daemon-reload
systemctl enable --now luxury-panel-demo
sleep 1
systemctl is-active --quiet luxury-panel-demo || die "The demo service did not start."
PUBLIC_IP="$(curl -4fsS --max-time 8 https://api.ipify.org 2>/dev/null || true)"
log "Preview service is running."
printf '\nOpen this address in your browser:\n'
if [[ -n "$PUBLIC_IP" ]]; then printf '  http://%s:%s/demo.html\n' "$PUBLIC_IP" "$PORT"; else printf '  http://YOUR_SERVER_IP:%s/demo.html\n' "$PORT"; fi
printf '\n'
log "Mock dashboard only. No VPN protocols, database, accounts, or real server metrics are configured."
log "No firewall policy was changed. If access fails, allow TCP $PORT in your provider firewall/UFW yourself."
log "To remove only this demo: systemctl disable --now luxury-panel-demo && rm -f $UNIT && rm -rf $APP_DIR && systemctl daemon-reload"
CREATED_DIR=0
CREATED_UNIT=0
trap - EXIT
