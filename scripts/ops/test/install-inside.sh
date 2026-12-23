#!/usr/bin/env bash
# Runs inside a plain Ubuntu container (scripts/ops/test/install-test.sh). Docker, ss, systemctl and the DNS lookup are
# stand-ins that record what they are asked; the storage and mail server are real throw-away containers.
set -uo pipefail
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq >/dev/null && apt-get install -y -qq --no-install-recommends curl ca-certificates git iproute2 >/dev/null || exit 1
FAILED=0
check() { if "${@:2}"; then echo "PASS $1"; else echo "FAIL $1"; FAILED=1; fi; }
has() { grep -qF -- "$2" "$1"; }
hasnt() { ! grep -qF -- "$2" "$1"; }

mkdir -p /stubs /state
cat >/stubs/docker <<'STUB'
#!/usr/bin/env bash
echo "docker $*" >>/state/calls
case "$*" in
  info) exit 0 ;;
  version*) echo 29.0.0 ;;
  "compose version") exit 0 ;;
  "volume inspect "*) [[ -f /state/volume ]] ;;
  "network inspect "*_edge) exit 1 ;;
  "network ls -q") ;;
  "network inspect -f "*) echo "172.20.0.0/16 " ;;
  "ps -q") [[ -f /state/traefik-args ]] && echo t1; [[ -f /state/labels ]] && echo x1 ;;
  "inspect -f {{index .Config.Labels "*) echo someone-else ;;
  "inspect -f {{range \$k, \$v := .Config.Labels}}"*) [[ ${*: -1} == x1 ]] && cat /state/labels ;;
  "inspect -f {{.Config.Image}} "*) echo "traefik:v3.7 $(cat /state/traefik-mode 2>/dev/null)" ;;
  "inspect -f {{range .Args}}"*) cat /state/traefik-args 2>/dev/null ;;
  "inspect -f {{.Name}} "*) echo /traefik ;;
  "inspect -f "*) echo "bridge web " ;;
  "ps -q "*) ;;
  "ps --filter publish="*) cat /state/ps 2>/dev/null ;;
  "compose exec -T postgres psql"*) [[ -f /state/owner ]] && echo 1 || echo 0 ;;
  "compose run --rm -e BOOTSTRAP"*)
    [[ -n ${BOOTSTRAP_PASSWORD:-} && -n ${BOOTSTRAP_EMAIL:-} ]] || exit 1
    touch /state/owner ;;
  "compose "*) exit 0 ;;
  *) echo "unexpected: docker $*" >>/state/unexpected; exit 1 ;;
esac
STUB
printf '#!/bin/sh\necho "systemctl $*" >>/state/calls\n' >/stubs/systemctl
printf '#!/bin/sh\necho "timedatectl $*" >>/state/calls\ncase "$*" in *NTPSync*) echo yes;; *) echo Asia/Bangkok;; esac\n' >/stubs/timedatectl
printf '#!/bin/sh\necho "172.99.0.10 STREAM $2"\n' >/stubs/getent
printf '#!/bin/sh\necho 172.99.0.10\n' >/stubs/hostname
printf '#!/bin/sh\necho 4\n' >/stubs/nproc
printf 'MemTotal:       8000000 kB\n' >/state/meminfo
chmod +x /stubs/*
export PATH=/stubs:$PATH DS_MEMINFO=/state/meminfo DS_ETC_DIR=/state/etc DS_SYSTEMD_RUNTIME=/state DS_WAIT_STEP=0

fresh() { # a fresh checkout of the branch under test
  cd / && rm -rf /opt/ds /state/etc /state/calls /state/owner /state/ps /state/volume /state/unexpected /state/traefik-args /state/traefik-mode /state/labels
  git -c safe.directory='*' clone -q /src /opt/ds && cp /under-test/*.sh /opt/ds/scripts/ops/ && cp /under-test/Caddyfile /opt/ds/infrastructure/deployment/ && cp /under-test/docker-compose.yml /opt/ds/
  cd /opt/ds || exit 1
  # the backup itself is tested by its own tests
  printf '#!/bin/sh\nexit 0\n' >scripts/ops/backup.sh
  : >/state/calls
}

answers() {
  export DS_ANSWER_DOMAIN=social.test.example DS_ANSWER_ACME_EMAIL=owner@test.example DS_ANSWER_SMTP_HOST=mail DS_ANSWER_SMTP_PORT=1025 \
    DS_ANSWER_SMTP_TLS=none DS_ANSWER_SMTP_USERNAME= DS_ANSWER_SMTP_PASSWORD= DS_ANSWER_MAIL_FROM='Dream Social <no-reply@test.example>' \
    DS_ANSWER_S3_BUCKET=ds-install-test DS_ANSWER_S3_REGION=us-east-1 DS_ANSWER_S3_ENDPOINT=http://s3:9000 DS_ANSWER_S3_ACCESS_KEY_ID=testaccess \
    DS_ANSWER_S3_SECRET_ACCESS_KEY="it's-a-test-secret-123" DS_ANSWER_S3_FORCE_PATH_STYLE=true DS_ANSWER_BOOTSTRAP_EMAIL=owner@test.example \
    DS_ANSWER_BOOTSTRAP_PASSWORD='a long test passphrase' DS_ANSWER_TIMEZONE=Asia/Bangkok DS_ANSWER_LANGUAGE=th DS_ANSWER_BACKUP_S3_URI=
}
forget() { unset "${!DS_ANSWER_@}"; }
value() { grep "^$1=" .env | tail -1 | cut -d= -f2- | sed "s/^['\"]//; s/['\"]$//"; }
snapshot() { find /opt/ds /state/etc -type f -not -path '*/.git/*' -exec md5sum {} + 2>/dev/null | sort; }

curl -sS -o /dev/null --retry 20 --retry-delay 1 --retry-all-errors -X PUT --aws-sigv4 aws:amz:us-east-1:s3 -u "testaccess:it's-a-test-secret-123" -H 'x-amz-content-sha256: UNSIGNED-PAYLOAD' http://s3:9000/ds-install-test

echo "--- check mode on an untouched checkout"
fresh
before=$(snapshot)
scripts/ops/install.sh --check </dev/null >/state/out 2>&1; code=$?
check "check mode succeeds" test $code = 0
check "check mode changes nothing" test "$before" = "$(snapshot)"
check "check mode runs no changing command" hasnt /state/calls "compose up"

echo "--- first installation"
answers
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "install succeeds" test $code = 0
check ".env is private" test "$(stat -c %a .env)" = 600
check "real publishing stays off" test "$(value ALLOW_REAL_PUBLISHING)" = false
check "database password was generated" test "$(value POSTGRES_PASSWORD | tr -d "\n" | wc -c)" = 48
check "key is 32 bytes" test "$(value ENCRYPTION_KEYS | cut -d: -f2 | base64 -d | wc -c)" = 32
for s in "$(value POSTGRES_PASSWORD)" "$(value REDIS_PASSWORD)" "$(value ENCRYPTION_KEYS | cut -d: -f2)" "it's-a-test-secret-123" "a long test passphrase"; do
  hasnt /state/out "$s" || { echo "FAIL a secret was printed"; FAILED=1; }
  hasnt /state/calls "$s" || { echo "FAIL a secret was on a command line"; FAILED=1; }
done
check "storage was really tried" has /state/out "may copy"
check "test mail sent" test "$(curl -sS http://mail:8025/api/v1/messages | grep -o 'installation test' | wc -l)" -ge 1
check "built and started" has /state/calls "docker compose up -d"
check "owner created" test -f /state/owner
check "timer installed for this folder" has /state/etc/systemd/system/dream-social-backup.service "/opt/ds/scripts/ops/backup.sh"
check "timer enabled" has /state/calls "systemctl enable --now dream-social-backup.timer"
check "own certificate: domain given to Caddy" test "$(value DS_DOMAIN)" = social.test.example

echo "--- run again"
forget
cp .env /state/env.first; : >/state/calls
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "second run succeeds without questions" test $code = 0
check "second run keeps .env" cmp -s .env /state/env.first
check "second run makes no second owner" hasnt /state/calls "compose run"

echo "--- settings written by hand are not asked for again"
fresh; answers
unset DS_ANSWER_SMTP_HOST DS_ANSWER_SMTP_PORT DS_ANSWER_SMTP_TLS DS_ANSWER_SMTP_USERNAME DS_ANSWER_SMTP_PASSWORD DS_ANSWER_S3_REGION DS_ANSWER_S3_ENDPOINT DS_ANSWER_S3_BUCKET DS_ANSWER_S3_FORCE_PATH_STYLE
cp .env.example .env
sed -i 's|^SMTP_HOST=.*|SMTP_HOST=mail|; s|^S3_BUCKET=.*|S3_BUCKET=ds-install-test|; s|^S3_REGION=.*|S3_REGION=us-east-1|; s|^S3_ENDPOINT=.*|S3_ENDPOINT=http://s3:9000|; s|^S3_FORCE_PATH_STYLE=.*|S3_FORCE_PATH_STYLE=true|' .env
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "installs with a hand-written .env" test $code = 0
check "keeps the value that equals the example" test "$(value SMTP_TLS)" = none

echo "--- wrong storage key stops before anything starts"
fresh; answers
DS_ANSWER_S3_SECRET_ACCESS_KEY=wrong scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
check "stops" test $code != 0
check "says why" has /state/out "cannot list incoming/"
check "nothing was started" hasnt /state/calls "compose up"

echo "--- data of an earlier installation but no .env"
fresh; answers; touch /state/volume
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
check "refuses to make new keys" test $code != 0 -a ! -f .env
check "says to restore .env" has /state/out "Put your .env back"

echo "--- nginx on the host has ports 80 and 443"
fresh; answers
cat >/stubs/ss <<'STUB'
#!/bin/sh
case "$*" in *":80"|*":443") echo 'LISTEN 0 511 0.0.0.0:80 0.0.0.0:* users:(("nginx",pid=1,fd=6))';; esac
STUB
chmod +x /stubs/ss
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "installs behind nginx" test $code = 0
check "listens on loopback only" test "$(value DS_HTTP_PORT)" = 127.0.0.1:8480
check "plain HTTP inside" test "$(value DS_DOMAIN)" = :80
check "trusts only the front network" test "$(value DS_FRONT_PROXY)" = 172.30.89.0/24
check "nginx text overwrites the visitor header" has var/install/nginx.conf 'X-Forwarded-For $remote_addr;'

echo "--- Traefik in a container has ports 80 and 443"
fresh; answers
echo 'traefik traefik:v3' >/state/ps
export DS_ANSWER_PROXY_NETWORK=web
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "installs behind Traefik" test $code = 0
check "joins the proxy network" has var/compose.proxy.yml "name: web"
check "compose reads the addition" test "$(value COMPOSE_FILE)" = docker-compose.yml:var/compose.proxy.yml
check "upstream by name" has var/install/traefik.yml "http://dream-social:80"

cat >/stubs/ss <<'STUB'
#!/bin/sh
case "$*" in *":80"|*":443") echo 'LISTEN 0 511 *:80 *:* users:(("traefik",pid=1,fd=3))';; esac
STUB
chmod +x /stubs/ss
# What a common hosting template runs: Traefik on the host's network that reads Docker labels.
labelled() { printf '%s
' --providers.docker=true --providers.docker.exposedbydefault=false --entrypoints.web.address=:80   --entrypoints.websecure.address=:443 --certificatesresolvers.letsencrypt.acme.httpchallenge=true >/state/traefik-args; }
echo "--- a Traefik on the host network that reads labels"
fresh; answers; labelled; echo host >/state/traefik-mode
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "installs behind it" test $code = 0
check "labels name the site" has var/compose.proxy.yml 'routers.dream-social.rule=Host(`social.test.example`)'
check "entry point and resolver come from its arguments" has var/compose.proxy.yml 'tls.certresolver=letsencrypt'
check "Traefik finds it on the edge network" has var/compose.proxy.yml 'traefik.docker.network=dream-social_edge'
check "no network is joined" hasnt var/compose.proxy.yml 'external: true'
check "only the gateway is believed" test "$(value DS_FRONT_PROXY)" = 172.30.89.1/32
check "no site to add by hand" hasnt /state/out "adding the site"
check "no file snippet" test ! -e var/install/traefik.yml
cp .env /state/env.first; cp var/compose.proxy.yml /state/proxy.first; forget
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
check "second run succeeds" test $code = 0
check "second run changes nothing" cmp -s .env /state/env.first
check "second run keeps the labels" cmp -s var/compose.proxy.yml /state/proxy.first

echo "--- another container already serves the domain"
fresh; answers; labelled; echo host >/state/traefik-mode
echo 'traefik.http.routers.shop.rule=Host(`social.test.example`)' >/state/labels
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
check "stops" test $code != 0
check "says who has the domain" has /state/out "already served by another container"
check "writes no labels and starts nothing" test ! -e var/compose.proxy.yml
check "nothing was started" hasnt /state/calls "compose up"
echo 'traefik.http.services.dream-social.loadbalancer.server.port=1' >/state/labels
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
check "stops on a router name somebody else uses" has /state/out "already has a Traefik router or service"

echo "--- a Traefik on its own network that reads labels"
fresh; answers; labelled; echo web >/state/traefik-mode; echo 'traefik traefik:v3.7' >/state/ps
scripts/ops/install.sh </dev/null >/state/out 2>&1; code=$?
[[ $code == 0 ]] || cat /state/out
check "installs behind it" test $code = 0
check "joins its network" has var/compose.proxy.yml 'name: web'
check "labels say which network" has var/compose.proxy.yml 'traefik.docker.network=web'
rm /stubs/ss

echo "--- only allowed commands"
cat /state/calls >>/state/all 2>/dev/null
check "no unexpected docker command" test ! -s /state/unexpected
bad=$(grep -vE '^(docker (info|version .*|ps( -q)?( --filter .*)?|volume inspect .*|network (inspect|ls) .*|inspect -f .*|compose (version|config -q|build|up -d|exec -T (api /app/api healthcheck .*|postgres psql .*)|run --rm -e BOOTSTRAP_.* api bootstrap))|systemctl (daemon-reload|enable --now dream-social-backup.timer)|timedatectl show .*)$' /state/calls || true)
check "every command is on the list" test -z "$bad"
[[ -z $bad ]] || echo "$bad"
[[ $FAILED == 0 ]] && echo ALL PASS
exit $FAILED
