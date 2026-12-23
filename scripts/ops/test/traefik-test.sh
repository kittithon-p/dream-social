#!/usr/bin/env bash
# Installs for real behind a real Traefik that reads Docker labels, and looks at it from a visitor's side.
# Usage: scripts/ops/test/traefik-test.sh host|bridge   (needs Docker and about 5 GB; runs in a throw-away clone)
#   host:   Traefik on the host network of the Docker machine (the common hosting template)
#   bridge: Traefik on a network of its own with published ports
# Ports above 18000, its own project name; nothing is asked of the internet except image downloads. On the machine
# itself only Docker is used: the Linux tools the installer looks at (ss, getent, df ...) are stand-ins.
set -euo pipefail
mode=${1:?usage: traefik-test.sh host|bridge}
[[ $mode == host || $mode == bridge ]] || exit 2
ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
P=dstr
# the shared network of the "bridge" mode: its name decides which network Docker asks first for a name
proxy=${DS_TEST_PROXY_NET:-$P-proxy}
# DS_TEST_UPGRADE_FROM=<commit>: install with that compose file and Caddyfile first, then upgrade to these
work=${DS_TEST_WORK:-/tmp/dstr-$mode}
domain=social.dsfront.test
FAILED=0
check() { if "${@:2}"; then echo "PASS $1"; else echo "FAIL $1"; FAILED=1; fi; }
has() { [[ $1 == *"$2"* ]]; }
cleanup() {
  [[ -d $work/ds ]] && (cd "$work/ds" && docker compose down -v --remove-orphans >/dev/null 2>&1) || true
  docker rm -f $P-traefik $P-whoami $P-visitor $P-ctl $P-nb-api $P-nb-web $P-thief $P-caddy $P-echo >/dev/null 2>&1 || true
  docker network rm $proxy zzz-$P-visitors >/dev/null 2>&1 || true
  rm -rf "$work"
}
[[ ${DS_TEST_KEEP:-} == 1 ]] || trap cleanup EXIT
cleanup
mkdir -p "$work/stubs"
git clone -q "$(git -C "$ROOT" rev-parse --git-common-dir)" "$work/ds" -b "$(git -C "$ROOT" branch --show-current)"
cp "$ROOT/scripts/ops/install.sh" "$work/ds/scripts/ops/"
cp "$ROOT/infrastructure/deployment/compose.local.yml" "$work/ds/infrastructure/deployment/"
cp "$ROOT/docker-compose.yml" "$work/ds/" && cp "$ROOT/infrastructure/deployment/Caddyfile" "$work/ds/infrastructure/deployment/"

if [[ $mode == host ]]; then http=18080 https=18443 inside_http=18080 inside_https=18443
else http=18080 https=18443 inside_http=80 inside_https=443; fi

docker network create --subnet 10.55.0.0/24 zzz-$P-visitors >/dev/null
docker network create $proxy >/dev/null
# exposedByDefault stays on, as Traefik has it unless told otherwise; the constraint keeps this Traefik away from
# containers on this machine that are not part of the test
args=(--providers.docker=true "--providers.docker.constraints=LabelRegex(\`com.docker.compose.project\`, \`^$P(-other)?$\`)" --entrypoints.websecure.http.tls=true
  "--entrypoints.web.address=:$inside_http" --entrypoints.web.http.redirections.entrypoint.to=websecure
  "--entrypoints.websecure.address=:$inside_https"
  --certificatesresolvers.letsencrypt.acme.httpchallenge=true --certificatesresolvers.letsencrypt.acme.httpchallenge.entrypoint=web
  # no certificate authority is contacted: Traefik serves its own certificate
  --certificatesresolvers.letsencrypt.acme.caserver=https://127.0.0.1:9/directory
  --certificatesresolvers.letsencrypt.acme.email=test@example.test --certificatesresolvers.letsencrypt.acme.storage=/acme.json)
if [[ $mode == host ]]; then place=(--network host); else place=(--network "$proxy" -p "127.0.0.1:$http:80" -p "127.0.0.1:$https:443"); fi
docker run -d --name $P-traefik "${place[@]}" -v /var/run/docker.sock:/var/run/docker.sock:ro traefik:v3.7 "${args[@]}" >/dev/null
# a site that was there before
docker run -d --name $P-whoami --network $proxy -l com.docker.compose.project=$P-other -l com.docker.compose.service=other -l traefik.enable=true -l "traefik.http.routers.other.rule=Host(\`other.dsfront.test\`)" \
  -l traefik.http.routers.other.entrypoints=websecure -l traefik.http.routers.other.tls=true -l traefik.docker.network=$proxy \
  -l traefik.http.services.other.loadbalancer.server.port=80 traefik/whoami >/dev/null

# a container nobody labelled: proves that this Traefik does publish what is not switched off
docker run -d --name $P-ctl --network $proxy -l com.docker.compose.project=$P-other -l com.docker.compose.service=ctl traefik/whoami >/dev/null
if [[ $mode == bridge ]]; then # somebody else's containers on the shared network, with the commonest names there are
  docker run -d --name $P-nb-api --network $proxy --network-alias api traefik/whoami --port 8080 --name neighbour >/dev/null
  docker run -d --name $P-nb-web --network $proxy --network-alias web traefik/whoami --port 3000 --name neighbour >/dev/null
fi
docker run -d --name $P-visitor --network zzz-$P-visitors --ip 10.55.0.9 --entrypoint sleep curlimages/curl:latest 3600 >/dev/null
if [[ $mode == bridge ]]; then docker network connect --ip 10.55.0.2 zzz-$P-visitors $P-traefik; front=10.55.0.2; fport=443
else front=10.55.0.1; fport=$https; fi
visit() { docker exec $P-visitor curl -ks --max-time 20 --resolve $domain:$fport:$front --resolve other.dsfront.test:$fport:$front "$@"; }
other() { visit -o /dev/null -w '%{http_code}' https://other.dsfront.test:$fport/; }
sleep 4
check "the other site works before" test "$(other)" = 200
# hidden HOST PATH: the status Traefik gives a visitor who names one of the containers
hidden() { visit -o /dev/null -w '%{http_code}' -H "Host: $1" "https://$domain:$fport$2"; }
check "an unlabelled container is published by this Traefik" test "$(hidden ctl-$P-other /)" = 200
# a front proxy that keeps the visitor's own X-Forwarded-For (Traefik behind Cloudflare with trustedIPs): only the last
# address counts
docker run -d --name $P-echo --network zzz-$P-visitors --network-alias echo traefik/whoami >/dev/null
docker run -d --name $P-caddy --network zzz-$P-visitors --network-alias front -e DS_DOMAIN=:80 -e ACME_EMAIL=a@example.test -e DS_FRONT_PROXY=10.55.0.9/32 \
  -e DS_CLIENT_IP_HEADERS=X-Forwarded-For -e DS_WEB_UPSTREAM=echo:80 -e DS_API_UPSTREAM=echo:80 \
  -v "$ROOT/infrastructure/deployment/Caddyfile:/etc/caddy/Caddyfile:ro" caddy:2-alpine >/dev/null
sleep 3
seen=$(visit -H 'X-Forwarded-For: 6.6.6.6, 1.2.3.4' http://front/api/x | tr -d '\r' | grep -i '^X-Forwarded-For')
check "caddy takes the last address a trusted front added" test "$seen" = "X-Forwarded-For: 1.2.3.4"
docker rm -f $P-caddy $P-echo >/dev/null
started=$(docker inspect -f '{{.Id}} {{.State.StartedAt}}' $P-traefik)

cd "$work/ds"
cd "$work/stubs"
printf '#!/bin/sh\ncase "$*" in *":%s"|*":%s") echo "LISTEN 0 511 *:%s *:* users:((\\"traefik\\",pid=1,fd=3))";; esac\n' $http $https $https >ss
[[ $mode == bridge ]] && printf '#!/bin/sh\nexit 0\n' >ss
printf '#!/bin/sh\necho "127.0.0.1 STREAM $2"\n' >getent
printf '#!/bin/sh\necho 127.0.0.1\n' >hostname
printf '#!/bin/sh\necho 8\n' >nproc
printf '#!/bin/sh\nexit 0\n' >systemctl
printf '#!/bin/sh\ncase "$*" in *NTP*) echo yes;; *) echo UTC;; esac\n' >timedatectl
printf '#!/bin/sh\necho head; echo "x 100000000 1 52428800 1%% /"\n' >./df
printf 'MemTotal: 8000000 kB\n' >meminfo
if [[ $mode == bridge ]]; then
  # published ports are seen through Docker itself; ss only has to say that something listens
  printf '#!/bin/sh\ncase "$*" in *":%s"|*":%s") echo "LISTEN 0 511 *:%s *:* users:((\\"docker-proxy\\",pid=1,fd=3))";; esac\n' $http $https $https >ss
fi
chmod +x ss getent hostname nproc systemctl timedatectl df
cd "$work/ds"
mkdir -p var
printf 'services:\n  mailpit:\n    ports: ["127.0.0.1:11026:11026"]\n    command: ["--smtp", "0.0.0.0:11026"]\n    networks:\n      backend: {aliases: [smtp.localhost]}\n      edge: {}\n' >var/compose.hosttest.yml
cp .env.example .env
for kv in APP_URL=https://$domain ACME_EMAIL=owner@test.example SMTP_HOST=smtp.localhost SMTP_PORT=11026 SMTP_TLS=none \
  'MAIL_FROM="Dream Social <no-reply@test.example>"' S3_BUCKET=ds-traefik-test S3_REGION=us-east-1 S3_ENDPOINT=http://s3.localhost:19100 \
  S3_ACCESS_KEY_ID=testaccess S3_SECRET_ACCESS_KEY=testsecret-for-the-traefik-run S3_FORCE_PATH_STYLE=true LOCAL_S3_PORT=19100 \
  LOCAL_MAIL_UI_PORT=18026 COMPOSE_PROJECT_NAME=$P DS_IMAGE=$P:local DS_WEB_IMAGE=$P-web:local DS_TRANSCODER_IMAGE=$P-tc:local \
  DS_EDGE_SUBNET=172.30.96.0/24 COMPOSE_FILE=docker-compose.yml:infrastructure/deployment/compose.local.yml:var/compose.hosttest.yml; do
  k=${kv%%=*}
  grep -v "^$k=" .env >.env.new || true
  mv .env.new .env
  printf '%s\n' "$kv" >>.env
done
docker compose up -d s3 mailpit >/dev/null 2>&1
for _ in $(seq 1 30); do
  [[ $(curl -sS -o /dev/null -w '%{http_code}' -X PUT --aws-sigv4 aws:amz:us-east-1:s3 -u testaccess:testsecret-for-the-traefik-run \
    -H 'x-amz-content-sha256: UNSIGNED-PAYLOAD' http://s3.localhost:19100/ds-traefik-test 2>/dev/null) == 200 ]] && break
  sleep 1
done

export DS_MEMINFO=$work/stubs/meminfo DS_ETC_DIR=$work/etc DS_SYSTEMD_RUNTIME=$work/stubs DS_PUBLIC_HTTP_PORT=$http DS_PUBLIC_HTTPS_PORT=$https \
  DS_LOCAL_HTTP_BASE=18480 DS_LOCAL_HTTPS_BASE=18490 DS_TRAEFIK_HTTPS_PORT=$inside_https DS_ANSWER_BOOTSTRAP_EMAIL=owner@test.example \
  DS_ANSWER_BOOTSTRAP_PASSWORD='a long test passphrase' DS_ANSWER_TIMEZONE=UTC DS_ANSWER_LANGUAGE=en DS_ANSWER_BACKUP_S3_URI="" \
  DS_ANSWER_SMTP_USERNAME="" DS_ANSWER_SMTP_PASSWORD=""
run() { PATH=$work/stubs:$PATH scripts/ops/install.sh "$@" </dev/null; }
if [[ -n ${DS_TEST_UPGRADE_FROM:-} ]]; then
  git show "$DS_TEST_UPGRADE_FROM:docker-compose.yml" >docker-compose.yml
  git show "$DS_TEST_UPGRADE_FROM:infrastructure/deployment/Caddyfile" >infrastructure/deployment/Caddyfile
fi
# another project already serves this domain: nothing may be started
docker run -d --name $P-thief --network $proxy -l traefik.enable=true -l "traefik.http.routers.shop.rule=Host(\`www.example.test\`,\`$domain\`)" traefik/whoami >/dev/null
run >"$work/thief.log" 2>&1 && taken=0 || taken=1
check "refuses a domain that another container serves" has "$(cat "$work/thief.log")" "already served by another container"
check "and starts nothing" test $taken = 1 -a -z "$(docker compose ps -q caddy 2>/dev/null)"
docker rm -f $P-thief >/dev/null
run --check >"$work/check.log" 2>&1 || true
check "--check sees a Traefik that reads labels" has "$(cat "$work/check.log")" "Traefik that reads Docker labels"
check "--check writes nothing" test ! -e var/compose.proxy.yml
run >"$work/install.log" 2>&1 || { cat "$work/install.log"; exit 1; }
check "says Traefik is told by labels" has "$(cat "$work/install.log")" "nothing to add by hand"
check "does not ask to add a site by hand" test "$(grep -c 'adding the site' "$work/install.log")" = 0
check "Traefik was not restarted or replaced" test "$(docker inspect -f '{{.Id}} {{.State.StartedAt}}' $P-traefik)" = "$started"

sleep 8
base=https://$domain:$fport
if [[ -n ${DS_TEST_UPGRADE_FROM:-} ]]; then
  sleep 8
  echo "  before the upgrade, login pages that were the neighbour's: $(for _ in $(seq 1 6); do visit $base/login | grep -c neighbour; done | grep -vc '^0') of 6"
  cp "$ROOT/docker-compose.yml" . && cp "$ROOT/infrastructure/deployment/Caddyfile" infrastructure/deployment/
  docker compose build >"$work/upgrade.log" 2>&1 && docker compose up -d >>"$work/upgrade.log" 2>&1
  check "the upgrade needs nothing but build and up" test $? = 0
  sleep 10
fi
check "the site answers" test "$(visit -o /dev/null -w '%{http_code}' $base/login)" = 200
code=$(visit -o /dev/null -w '%{http_code}' -c /tmp/jar -H 'Content-Type: application/json' -H 'X-Forwarded-For: 6.6.6.6' -H 'CF-Connecting-IP: 7.7.7.7' -H 'X-Real-IP: 8.8.8.8' \
  -d '{"email":"owner@test.example","password":"a long test passphrase"}' $base/api/v1/auth/login)
check "/api signs in" test "$code" = 200
sleep 2
line=$(docker compose logs api 2>/dev/null | grep '"path":"/api/v1/auth/login"' | tail -1)
echo "  log: $(grep -o '"status":[0-9]*,.*' <<<"$line")"
check "the log has the visitor's address" has "$line" '"ip":"10.55.0.9"'
check "faked address headers are ignored" test "$(grep -cE '6\.6\.6\.6|7\.7\.7\.7|8\.8\.8\.8' <<<"$line")" = 0
# An AI client signs in the real way (registration, consent, PKCE) and then talks to /mcp.
json() { sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p"; }
ws=$(visit -b /tmp/jar $base/api/v1/me | sed -n 's/.*"workspaces":\[{"id":"\([^"]*\)".*/\1/p')
csrf=$(docker exec $P-visitor sh -c "awk '\$6==\"ds_csrf\"{print \$7}' /tmp/jar")
redirect=http://127.0.0.1:9999/callback
verifier=dream-social-traefik-test-verifier-0123456789abcdefghij
challenge=$(printf %s $verifier | openssl dgst -sha256 -binary | base64 | tr '+/' '-_' | tr -d '=')
client=$(visit -H 'Content-Type: application/json' -d "{\"client_name\":\"traefik test\",\"redirect_uris\":[\"$redirect\"],\"token_endpoint_auth_method\":\"none\"}" $base/oauth/register | json client_id)
resource=https://$domain/mcp
code=$(visit -b /tmp/jar -H 'Content-Type: application/json' -H "X-CSRF-Token: $csrf" -H "Origin: https://$domain" \
  -d "{\"response_type\":\"code\",\"client_id\":\"$client\",\"redirect_uri\":\"$redirect\",\"code_challenge\":\"$challenge\",\"code_challenge_method\":\"S256\",\"scope\":\"social:read\",\"state\":\"s\",\"resource\":\"$resource\",\"approve\":true,\"workspace_id\":\"$ws\",\"scopes\":[\"social:read\"]}" \
  $base/api/v1/oauth/authorize/decision | sed -n 's/.*[?&]code=\([^&"\\]*\).*/\1/p')
token=$(visit -d grant_type=authorization_code -d "code=$code" -d "client_id=$client" --data-urlencode "redirect_uri=$redirect" -d "code_verifier=$verifier" --data-urlencode "resource=$resource" $base/oauth/token | json access_token)
check "/oauth gives an AI client a token" test -n "$token"
reply=$(visit -N -D /tmp/h -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}' $base/mcp)
check "/mcp answers an AI client" has "$reply" serverInfo
echo "  mcp content type: $(docker exec $P-visitor sh -c "grep -i '^content-type' /tmp/h | tr -d '\r'")"
check "the other site still works" test "$(other)" = 200
for name in api web mcp postgres redis worker scheduler s3 mailpit; do
  for path in / /metrics /readyz; do
    code=$(hidden $name-$P $path)
    [[ $code == 404 ]] || { echo "  $name-$P$path answered $code"; FAILED=1; }
  done
done
check "our other containers are not published" test "$(hidden api-$P /metrics)$(hidden web-$P /)" = 404404
echo "  on the site: /metrics $(visit -o /dev/null -w '%{http_code}' $base/metrics), /readyz $(visit -o /dev/null -w '%{http_code}' $base/readyz), body $(visit $base/metrics | head -c 100)"
check "/metrics and /readyz stay closed on the site" test "$(visit -o /dev/null -w '%{http_code}' $base/metrics)$(visit -o /dev/null -w '%{http_code}' $base/readyz)" = 404404
ours=0
for i in $(seq 1 12); do
  reply=$(visit -w ' %{http_code}' -H 'Content-Type: application/json' -d '{"email":"nobody'$i'@example.test","password":"wrong"}' $base/api/v1/auth/login)
  page=$(visit $base/login)
  [[ $reply == *invalid_credentials* && $page != *neighbour* ]] && ours=$((ours + 1))
done
check "every request reaches our own containers" test $ours = 12

cp .env "$work/env.first" && cp var/compose.proxy.yml "$work/proxy.first"
run >"$work/again.log" 2>&1 || { cat "$work/again.log"; exit 1; }
check "a second run changes nothing" cmp -s .env "$work/env.first"
check "a second run keeps the labels" cmp -s var/compose.proxy.yml "$work/proxy.first"
check "the site still answers" test "$(visit -o /dev/null -w '%{http_code}' $base/login)" = 200
grep -E '^DS_(FRONT_PROXY|HTTP_PORT|FRONT_KIND)=|^COMPOSE_FILE=' .env
cat var/compose.proxy.yml
[[ $FAILED == 0 ]] && echo "ALL PASS ($mode)"
exit $FAILED
