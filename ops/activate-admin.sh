#!/usr/bin/env bash
# One-time, explicitly executed by the VPS administrator after deployment.
# Reuses the existing TLS virtual host, never replaces its other locations.
set -Eeuo pipefail
umask 077
cd /root/project/xa4y_vidsave_bot
[[ "$(id -u)" == 0 ]] || { echo "Run as root"; exit 1; }
exec 9>/run/lock/xa4y-admin-ingress.lock
flock -n 9 || { echo "Another activation is running"; exit 1; }
origin=https://xa4y-control.vercel.app
site=/etc/nginx/sites-available/api.xa4y.ru
[[ "$(readlink -f /etc/nginx/sites-enabled/api.xa4y.ru)" == "$site" ]]
[[ -f .env && -f "$site" ]]
git diff --quiet HEAD -- .
[[ "$(git branch --show-current)" == main ]]
# Check that the deployed bot revision matches the checkout before restarting.
revision=$(git rev-parse HEAD)
curl -fsS --max-time 8 http://127.0.0.1:18873/operations | python3 -c 'import json,sys; assert json.load(sys.stdin)["revision"]==sys.argv[1]' "$revision"
curl -fsS --max-time 15 "$origin/" >/dev/null
nginx -t
docker compose config --quiet
backup=$(mktemp -d /root/.xa4y-admin-backup.XXXXXX)
cp -a "$site" "$backup/nginx"
cp -a .env "$backup/env"
committed=0
rollback() {
  result=$?
  trap - EXIT
  if [[ "$committed" != 1 ]]; then
    echo "Activation failed; restoring prior settings and Nginx"
    cp -a "$backup/nginx" "$site"
    cp -a "$backup/env" .env
    nginx -t && systemctl reload nginx || true
    docker compose up -d --no-deps --no-build bot || true
    echo "Backup retained at $backup"
  else
    rm -f "$backup/nginx" "$backup/env"
    rmdir "$backup"
  fi
  exit "$result"
}
trap rollback EXIT
python3 - "$site" "$origin" <<'PY'
from pathlib import Path
import sys
site,origin=Path(sys.argv[1]),sys.argv[2]
text=site.read_text()
begin="    # BEGIN XA4Y CONTROL ADMIN"
end="    # END XA4Y CONTROL ADMIN"
block="""    # BEGIN XA4Y CONTROL ADMIN
    location = /api/admin/v1 { return 404; }
    location ^~ /api/admin/v1/ {
        access_log off;
        client_max_body_size 16k;
        proxy_pass http://127.0.0.1:18874;
        proxy_set_header Host $host;
        proxy_set_header Origin $http_origin;
        proxy_set_header Cookie $http_cookie;
        proxy_set_header X-Forwarded-Proto https;
        proxy_connect_timeout 3s;
        proxy_read_timeout 15s;
        proxy_send_timeout 15s;
        proxy_cache off;
    }
    # END XA4Y CONTROL ADMIN
"""
if begin in text:
    assert text.count(begin)==text.count(end)==1 and block in text, "unexpected existing admin configuration"
else:
    assert "/api/admin/v1" not in text, "conflicting admin route"
    anchor="    server_name api.xa4y.ru;\n"
    assert text.startswith("server {\n"+anchor), "unexpected vhost layout"
    text=text.replace(anchor,anchor+"\n"+block+"\n",1)
    site.write_text(text)
p=Path(".env")
lines=p.read_text().splitlines()
values=dict(l.split("=",1) for l in lines if "=" in l and not l.startswith("#"))
assert values.get("SMART_QUEUE_ENABLED")=="true"
assert values.get("INSTAGRAM_POSTS_ENABLED","false") in ("false","")
assert values.get("ADMIN_TELEGRAM_IDS"), "no configured owner"
lines=[l for l in lines if not l.startswith(("ADMIN_API_ENABLED=","ADMIN_APP_ORIGIN="))]
p.write_text("\n".join(lines+["ADMIN_API_ENABLED=true","ADMIN_APP_ORIGIN="+origin])+"\n")
p.chmod(0o600)
PY
nginx -t
docker compose config --quiet
systemctl reload nginx
docker compose up -d --no-deps --no-build bot
# Fail closed on missing listener, proxy misrouting, Vercel auth or Origin loss.
probe() {
  python3 - "$origin" <<'PY'
import json,sys,urllib.request,urllib.error
origin=sys.argv[1]
def check(url,status,error=None,body=None,header_origin=None):
    headers={"Accept":"application/json"}
    if body is not None: headers["Content-Type"]="application/json"
    if header_origin: headers["Origin"]=header_origin
    req=urllib.request.Request(url,data=body,headers=headers)
    try: resp=urllib.request.urlopen(req,timeout=8)
    except urllib.error.HTTPError as ex: resp=ex
    with resp:
        assert resp.status==status,(url,resp.status,status)
        if error:
            assert json.load(resp).get("error")==error,url
            assert "no-store" in resp.headers.get("Cache-Control",""),url
check("http://127.0.0.1:18873/readyz",200)
for base in ("http://127.0.0.1:18874","https://api.xa4y.ru",origin):
    prefix=base+"/api/admin/v1"
    check(prefix+"/overview",401,"authentication_required")
    check(prefix+"/auth/telegram",401,"invalid_init_data",b'{"init_data":"invalid"}',origin)
    check(prefix+"/auth/telegram",403,"origin_denied",b'{"init_data":"invalid"}',"https://other.invalid")
print("Readiness, HTTPS proxy, origin and unauthenticated denial: OK")
PY
}
ok=0
for attempt in $(seq 1 5); do
  if probe; then ok=1; break; fi
  sleep 3
done
[[ "$ok" == 1 ]]
committed=1
echo "XA4Y Control activated. Verify real owner login via /admin in Telegram."
