#!/bin/sh
# Installs the YaRTC receiver on a Linux server with systemd. Run as root from
# the unpacked YARTC-vds-linux-<arch> directory:
#
#   ./install.sh            install or update in place (data is kept)
#   ./install.sh --remove   stop, remove the program; data stays in /var/lib/yartc-exit
#   ./install.sh --purge    the same, and delete the data too
set -eu
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo 'Run as root'; exit 1; }
command -v systemctl >/dev/null || { echo 'systemd is required'; exit 1; }

UNIT=/etc/systemd/system/yartc-exit.service
case "${1:-}" in
--remove|--purge)
 systemctl disable --now yartc-exit.service 2>/dev/null || true
 rm -f "$UNIT" /usr/local/bin/yartc-exit /usr/local/libexec/yartc-exit-core
 systemctl daemon-reload
 if [ "$1" = --purge ]; then
  rm -rf /var/lib/yartc-exit
  userdel yartc 2>/dev/null || true
 fi
 echo 'Removed'
 exit 0
 ;;
'') ;;
*) echo 'Usage: install.sh [--remove|--purge]'; exit 2;;
esac

[ -x ./yartc-exit-core ] || { echo 'yartc-exit-core is missing next to install.sh'; exit 1; }
if ! id yartc >/dev/null 2>&1; then
 useradd --system --home-dir /var/lib/yartc-exit --no-create-home --shell /usr/sbin/nologin yartc
fi
was_active=0
systemctl is-active --quiet yartc-exit.service && was_active=1
install -d -m 755 /usr/local/libexec /usr/local/bin
install -m 755 ./yartc-exit-core /usr/local/libexec/yartc-exit-core
install -m 755 ./yartc-exit /usr/local/bin/yartc-exit
install -m 644 ./yartc-exit.service "$UNIT"
install -d -m 700 -o yartc -g yartc /var/lib/yartc-exit
systemctl daemon-reload
[ "$was_active" = 0 ] || systemctl restart yartc-exit.service

echo 'Installed.'
if [ ! -s /var/lib/yartc-exit/dashboard.json ]; then
 echo 'Next:'
 echo '  yartc-exit setup dashboard-setup.json exit.json'
 echo '  yartc-exit enable'
 echo '  yartc-exit pair <public-ip>:8789'
 echo 'Open TCP 8789 in the firewall for the app.'
fi
