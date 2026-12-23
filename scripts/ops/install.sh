#!/usr/bin/env bash
# Installs (or finishes installing) Dream Social on the server it runs on. Safe to run again: what is already set up is
# left as it is. See docs/DEPLOYMENT.md, "Install with the script".
#
#   scripts/ops/install.sh --check   looks only; changes nothing. Run this first.
#   scripts/ops/install.sh           asks what it needs, writes .env, checks DNS, storage and mail, starts, schedules backups
#
# It touches: .env and var/ in this folder, the Docker containers of this project, and the backup schedule
# (systemd units or /etc/cron.d/dream-social, plus /etc/dream-social/backup.env). Nothing else: no packages are
# installed, no firewall rule, web server or other service is changed. Secrets are generated here and never printed.
#
# Every question can also be answered through the environment as DS_ANSWER_<NAME> (see ask below).
set -euo pipefail
cd "$(dirname "$0")/../.."
ROOT=$PWD
ENV_FILE=$ROOT/.env
ETC=${DS_ETC_DIR:-/etc} # tests point this elsewhere
# The public ports, and the local ones used behind another web server. Only tests change them.
PUBLIC_HTTP=${DS_PUBLIC_HTTP_PORT:-80}
PUBLIC_HTTPS=${DS_PUBLIC_HTTPS_PORT:-443}
MODE=install
case "${1:-}" in
  --check) MODE=check ;;
  "") ;;
  *) echo "usage: $0 [--check]" >&2; exit 2 ;;
esac

PROBLEMS=0
say() { printf '%s\n' "$*"; }
step() { printf '\n== %s\n' "$*"; }
ok() { printf '  ok    %s\n' "$*"; }
warn() { printf '  note  %s\n' "$*"; }
bad() { printf '  STOP  %s\n' "$*"; PROBLEMS=$((PROBLEMS + 1)); }
die() { printf 'STOP  %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

# --- .env ------------------------------------------------------------------------------------------------------------
# .env is read as text, never executed.
env_get() {
  [[ -f $ENV_FILE ]] || return 0
  local line value
  line=$(grep -E "^$1=" "$ENV_FILE" | tail -n 1) || return 0
  value=${line#*=}
  if [[ $value == \'*\' ]]; then
    value=${value:1:${#value}-2}
  elif [[ $value == \"*\" ]]; then
    value=${value:1:${#value}-2}
  fi
  printf '%s' "$value"
}

env_set() { # env_set KEY VALUE: replaces or adds one line; the value is taken literally by Docker Compose
  local key=$1 value=$2 quoted tmp
  [[ $value != *$'\n'* ]] || die "$key cannot contain a line break"
  if [[ $value != *\'* ]]; then
    quoted="'$value'"
  else
    [[ $value != *[\"\$\\]* ]] || die "$key cannot contain both ' and one of \" \$ \\ ; choose another value"
    quoted="\"$value\""
  fi
  tmp=$(mktemp "$ENV_FILE.XXXXXX")
  chmod 600 "$tmp"
  local found=0 line
  while IFS= read -r line || [[ -n $line ]]; do
    if [[ $line == "$key="* ]]; then
      if ((!found)); then printf '%s=%s\n' "$key" "$quoted"; fi
      found=1
    else
      printf '%s\n' "$line"
    fi
  done <"$ENV_FILE" >"$tmp"
  if ((!found)); then printf '%s=%s\n' "$key" "$quoted" >>"$tmp"; fi
  mv "$tmp" "$ENV_FILE"
}

example_value() { grep -E "^$1=" .env.example | tail -n 1 | cut -d= -f2- | sed -e 's/^"//' -e 's/"$//' || true; }

# unset_or_example is true while nobody has chosen a value.
unset_or_example() {
  local v
  v=$(env_get "$1")
  [[ -z $v || $v == "$(example_value "$1")" || $v == *change-me* || $v == *REPLACE_WITH* ]]
}

answered() { [[ " $(env_get DS_INSTALL_ANSWERED) " == *" $1 "* ]]; }
mark_answered() { answered "$1" || env_set DS_INSTALL_ANSWERED "$(env_get DS_INSTALL_ANSWERED) $1"; }

# read_answer NAME QUESTION DEFAULT [secret] prints the answer.
read_answer() {
  local name=$1 question=$2 default=$3 secret=${4:-} var="DS_ANSWER_$1" reply
  if [[ -n ${!var+x} ]]; then
    printf '%s' "${!var}"
    return
  fi
  [[ -t 0 ]] || die "$name is needed: run this in a terminal, or set DS_ANSWER_$name"
  if [[ -n $secret ]]; then
    read -r -s -p "  $question (not shown): " reply
    printf '\n' >&2
  else
    read -r -p "  $question${default:+ [$default]}: " reply
  fi
  printf '%s' "${reply:-$default}"
}

# ask KEY QUESTION DEFAULT [secret]: asks once, and never about a value that somebody already set.
ask() {
  local key=$1 value
  if answered "$key" || ! unset_or_example "$key"; then return 0; fi
  value=$(read_answer "$1" "$2" "$3" "${4:-}")
  env_set "$key" "$value"
  mark_answered "$key"
}

random_hex() { od -An -N"$1" -tx1 /dev/urandom | tr -d ' \n'; }
random_base64() { head -c "$1" /dev/urandom | base64 | tr -d '\n'; }

compose() { docker compose "$@"; }
project() { local p; p=$(env_get COMPOSE_PROJECT_NAME); printf '%s' "${p:-${COMPOSE_PROJECT_NAME:-dream-social}}"; }

# by_hand KEY: somebody wrote this value into .env, not this script. The settings that belong to it are then theirs too,
# also where they happen to be the same as in the example (SMTP_TLS=none, no user name, ...).
by_hand() { ! unset_or_example "$1" && ! answered "$1"; }

# --- the server ------------------------------------------------------------------------------------------------------
check_server() {
  step "Server"
  local os_id="" os_version=""
  if [[ -r ${DS_OS_RELEASE:-/etc/os-release} ]]; then
    os_id=$(sed -n 's/^ID=//p' "${DS_OS_RELEASE:-/etc/os-release}" | tr -d '"')
    os_version=$(sed -n 's/^VERSION_ID=//p' "${DS_OS_RELEASE:-/etc/os-release}" | tr -d '"')
  fi
  case "$os_id" in
    ubuntu | debian) ok "system: $os_id $os_version" ;;
    *) warn "system ${os_id:-unknown}: tested are Ubuntu 24.04 and Debian 12" ;;
  esac
  local cpus mem_kb disk_gb
  cpus=$(nproc 2>/dev/null || echo 1)
  mem_kb=$(sed -n 's/^MemTotal: *\([0-9]*\).*/\1/p' "${DS_MEMINFO:-/proc/meminfo}" 2>/dev/null || echo 0)
  ((cpus >= 2)) && ok "processors: $cpus" || bad "processors: $cpus (at least 2)"
  if ((mem_kb >= 3500000)); then ok "memory: $((mem_kb / 1024)) MB"; else bad "memory: $((${mem_kb:-0} / 1024)) MB (at least 4 GB)"; fi
  disk_gb=$(df -Pk "$ROOT" | awk 'NR==2 {print int($4 / 1048576)}')
  if ((disk_gb >= 20)); then ok "free disk: $disk_gb GB"; else bad "free disk: $disk_gb GB (at least 20 GB; images and the database need room)"; fi
  local tool
  for tool in curl git ss; do have "$tool" || bad "$tool is not installed (apt install ${tool/ss/iproute2})"; done

  if ! have docker; then
    bad "Docker is not installed: https://docs.docker.com/engine/install/ (with the Compose plugin)"
  elif ! docker info >/dev/null 2>&1; then
    bad "Docker does not answer: is it running, and may this user use it? (run with sudo)"
  elif ! docker compose version >/dev/null 2>&1; then
    bad "the Docker Compose plugin is missing (apt install docker-compose-plugin)"
  else
    ok "Docker $(docker version --format '{{.Server.Version}}' 2>/dev/null) with Compose"
  fi

  if have timedatectl && [[ $(timedatectl show -p NTPSynchronized --value 2>/dev/null) == yes ]]; then
    ok "clock is synchronised"
  else
    warn "cannot see that the clock is synchronised (timedatectl): posts go out by this clock"
  fi

  local rules=""
  have ufw && rules=$(ufw status 2>/dev/null)
  if [[ $rules == "Status: active"* ]]; then
    grep -qE '(^| )443(/tcp)?[ ,]|Nginx (Full|HTTPS)|WWW Full' <<<"$rules" && ok "firewall (ufw) is on and mentions port 443" ||
      warn "firewall (ufw) is on: check that 80 and 443 are open (this script does not change it)"
  elif have firewall-cmd && firewall-cmd --state >/dev/null 2>&1; then
    warn "firewalld is on: check that 80 and 443 are open (this script does not change it)"
  else
    warn "no firewall seen on this server: check the provider's firewall (80, 443 open; SSH limited)"
  fi
}

# port_user PORT prints nothing when the port is free, "ours" when this project holds it, "container NAME IMAGE" or
# "process NAME" otherwise.
port_user() {
  local port=$1 line
  line=$(ss -ltnpH "sport = :$port" 2>/dev/null | head -n 1) || true
  [[ -n $line ]] || return 0
  if have docker; then
    if [[ -n $(docker ps -q --filter "publish=$port" --filter "label=com.docker.compose.project=$(project)" 2>/dev/null) ]]; then
      printf 'ours'
      return
    fi
    local c
    c=$(docker ps --filter "publish=$port" --format '{{.Names}} {{.Image}}' 2>/dev/null | head -n 1) || true
    if [[ -n $c ]]; then
      printf 'container %s' "$c"
      return
    fi
  fi
  local name
  name=$(sed -n 's/.*users:(("\([^"]*\)".*/\1/p' <<<"$line")
  printf 'process %s' "${name:-unknown}"
}

# Only once the whole setup behind another web server was written: a run that stopped halfway does it again.
behind_proxy() { [[ $(env_get DS_HTTP_PORT) == 127.0.0.1:* && ( -n $(env_get DS_FRONT_KIND) || -f var/install/nginx.conf ) ]]; }

# --- a Traefik that reads container labels ---------------------------------------------------------------------------
# Only the arguments of the Traefik container are read (never its environment, which may hold secrets), and Traefik
# itself is never touched.
traefik_args() { docker inspect -f '{{range .Args}}{{println .}}{{end}}' "$1" 2>/dev/null; }

# find_traefik prints "ID NETWORKMODE" of the Traefik that holds the ports (FRONT) if it reads Docker labels.
find_traefik() {
  [[ $FRONT == "process traefik" || $FRONT == container\ *traefik* ]] || return 0
  local id image mode args
  for id in $(docker ps -q 2>/dev/null); do
    read -r image mode < <(docker inspect -f '{{.Config.Image}} {{.HostConfig.NetworkMode}}' "$id" 2>/dev/null) || continue
    [[ $image == *traefik* ]] || continue
    if [[ $FRONT == "process traefik" ]]; then
      [[ $mode == host ]] || continue
    else
      [[ $(docker inspect -f '{{.Name}}' "$id" 2>/dev/null) == "/$(awk '{print $2}' <<<"$FRONT")" ]] || continue
    fi
    args=$(traefik_args "$id") || continue
    grep -qiE '^--providers\.docker(=true)?$|^--providers\.docker\.' <<<"$args" || continue
    grep -qiE '^--providers\.docker=false$' <<<"$args" && continue
    printf '%s %s' "$id" "$mode"
    return
  done
}

# traefik_entrypoint ARGS prints the name of the entry point that listens on 443.
traefik_entrypoint() { sed -nE 's|^--[Ee]ntry[Pp]oints\.([^.=]+)\.[Aa]ddress=[^ ]*:'"${DS_TRAEFIK_HTTPS_PORT:-443}"'(/tcp)?$|\1|p' <<<"$1" | head -n 1; }
# traefik_resolver ARGS prints the certificate resolver when there is exactly one.
traefik_resolver() {
  local names
  names=$(sed -nE 's|^--[Cc]ertificates[Rr]esolvers\.([^.=]+)\..*|\1|p' <<<"$1" | sort -u)
  [[ $(grep -c . <<<"$names") == 1 ]] && printf '%s' "$names"
  return 0
}

# traefik_taken DOMAIN NAME prints why the domain or the router name belongs to somebody else already. Only labels of
# the running containers are read.
traefik_taken() {
  local domain=$1 name=$2 id owner labels
  for id in $(docker ps -q 2>/dev/null); do
    owner=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$id" 2>/dev/null) || continue
    [[ $owner != "$(project)" ]] || continue
    labels=$(docker inspect -f '{{range $k, $v := .Config.Labels}}{{$k}}={{println $v}}{{end}}' "$id" 2>/dev/null) || continue
    local rules lower
    rules=$(grep -E '^traefik\.http\.routers\.[^=]*\.rule=.*Host' <<<"$labels" | tr 'A-Z' 'a-z') || true
    lower=$(tr 'A-Z' 'a-z' <<<"$domain")
    if [[ $rules == *"\`$lower\`"* || $rules == *"\"$lower\""* ]]; then
      printf 'the domain %s is already served by another container (%s): choose another domain, or remove that rule there' "$domain" "$(docker inspect -f '{{.Name}}' "$id" | tr -d /)"
      return
    fi
    if grep -qE "^traefik\\.http\\.(routers|services)\\.$name\\." <<<"$labels"; then
      printf 'another container (%s) already has a Traefik router or service called %s: set COMPOSE_PROJECT_NAME in .env to another name' "$(docker inspect -f '{{.Name}}' "$id" | tr -d /)" "$name"
      return
    fi
  done
}

# setup_traefik ID NETWORKMODE: Traefik finds this installation by the labels of its caddy container.
setup_traefik() {
  local id=$1 mode=$2 args entrypoint resolver network subnet gateway name d taken join=""
  args=$(traefik_args "$id")
  entrypoint=$(traefik_entrypoint "$args")
  [[ -n $entrypoint ]] || entrypoint=$(read_answer TRAEFIK_ENTRYPOINT "Name of the Traefik entry point for HTTPS (port 443)" websecure)
  resolver=$(traefik_resolver "$args")
  [[ -n $resolver ]] || resolver=$(read_answer TRAEFIK_CERTRESOLVER "Name of the Traefik certificate resolver" letsencrypt)
  [[ $entrypoint =~ ^[A-Za-z0-9_-]+$ && $resolver =~ ^[A-Za-z0-9_-]+$ ]] || die "not a Traefik name: '$entrypoint' '$resolver'"
  grep -qiE "^--entrypoints\.$entrypoint\.forwardedheaders\.insecure(=true)?$" <<<"$args" &&
    warn "your Traefik believes the X-Forwarded-For that visitors send (forwardedHeaders.insecure): limits per address can be dodged"

  if [[ $mode == host ]]; then
    network="$(project)_edge"
    # Traefik on the host's network connects from the gateway of our edge network, and only that is believed.
    gateway=$(docker network inspect -f '{{range .IPAM.Config}}{{.Gateway}} {{end}}' "$network" 2>/dev/null | awk '{print $1}') || true
    if [[ -z $gateway ]]; then
      subnet=$(env_get DS_EDGE_SUBNET)
      subnet=${subnet:-172.30.89.0/24}
      gateway="${subnet%.*}.1"
    fi
    env_set DS_FRONT_PROXY "$gateway/32"
  else
    # The network Traefik was told to use, else the one it is on; ask only when neither says.
    network=$(sed -nE 's|^--providers\.docker\.network=(.+)$|\1|p' <<<"$args" | head -n 1)
    [[ -n $network ]] || network=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$id" 2>/dev/null | tr ' ' '\n' | grep -vxE 'bridge|host|none|[[:space:]]*' | head -n 1) || true
    [[ -n $network ]] || network=$(read_answer PROXY_NETWORK "Docker network Traefik is on" "")
    [[ -n $network ]] || die "Traefik is only on Docker's default network: give it a network of its own, then run again"
    subnet=$(docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' "$network") || die "no such Docker network: $network"
    env_set DS_FRONT_PROXY "$(echo $subnet)"
    join=$network
  fi

  name=$(project | tr -c 'A-Za-z0-9-' '-')
  d=$(domain)
  taken=$(traefik_taken "$d" "$name")
  [[ -z $taken ]] || die "$taken"
  mkdir -p var
  {
    cat <<YML
# Written by scripts/ops/install.sh: the Traefik on this server finds this installation by these labels.
services:
  caddy:
    labels:
      - 'traefik.enable=true'
      - 'traefik.docker.network=$network'
      - 'traefik.http.routers.$name.rule=Host(\`$d\`)'
      - 'traefik.http.routers.$name.entrypoints=$entrypoint'
      - 'traefik.http.routers.$name.tls=true'
      - 'traefik.http.routers.$name.tls.certresolver=$resolver'
      - 'traefik.http.routers.$name.service=$name'
      - 'traefik.http.services.$name.loadbalancer.server.port=80'
YML
    if [[ -n $join ]]; then
      cat <<YML
    networks:
      edge: {}
      frontproxy: {}
networks:
  frontproxy:
    external: true
    name: $join
YML
    fi
  } >var/compose.proxy.yml
  add_compose_file
  env_set DS_FRONT_KIND traefik-labels
  ok "your Traefik is told about $d by container labels (entry point $entrypoint, resolver $resolver); nothing to add by hand"
}

FRONT=""
check_ports() {
  step "Ports 80 and 443"
  if behind_proxy; then
    ok "already set up behind another web server; this installation listens on $(env_get DS_HTTP_PORT) only"
    return
  fi
  local p80 p443
  p80=$(port_user "$PUBLIC_HTTP")
  p443=$(port_user "$PUBLIC_HTTPS")
  if [[ (-z $p80 || $p80 == ours) && (-z $p443 || $p443 == ours) ]]; then
    ok "free for this installation: it gets the certificate itself"
    return
  fi
  FRONT=${p443:-$p80}
  [[ $FRONT == ours ]] && FRONT=$p80
  if [[ -n $(find_traefik) ]]; then
    warn "in use by a Traefik that reads Docker labels. Dream Social will run behind it: Traefik picks it up by itself."
    warn "Traefik is not changed or restarted."
    return
  fi
  warn "in use by $FRONT. Dream Social will run behind it on a local port; that server keeps 80 and 443, and you add"
  warn "one site to it (the script writes the text to add). It is not changed."
}

# free_port FIRST prints the first free port from FIRST on.
free_port() {
  local p=$1
  while [[ -n $(ss -ltnH "sport = :$p" 2>/dev/null) ]]; do p=$((p + 1)); done
  printf '%s' "$p"
}

free_subnet() {
  local used candidate
  used="$(ip route 2>/dev/null; docker network ls -q 2>/dev/null | xargs -r docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' 2>/dev/null)"
  for candidate in 172.30.89 172.31.89 10.213.89 192.168.213; do
    grep -qF "$candidate." <<<"$used" || { printf '%s.0/24' "$candidate"; return; }
  done
  die "no free private subnet found; set DS_EDGE_SUBNET in .env yourself"
}

# --- questions and .env ----------------------------------------------------------------------------------------------
domain() { local u; u=$(env_get APP_URL); u=${u#https://}; printf '%s' "${u%%[:/]*}"; }

write_env() {
  step "Settings (.env)"
  if [[ ! -f $ENV_FILE ]]; then
    if docker volume inspect "$(project)_pgdata" >/dev/null 2>&1; then
      die "a database of this project exists but .env is missing. Put your .env back: new keys could not read its secrets."
    fi
    (umask 077 && cp .env.example "$ENV_FILE")
    ok "created .env"
  fi
  chmod 600 "$ENV_FILE"

  if unset_or_example APP_URL; then
    local d
    d=$(read_answer DOMAIN "Domain of this installation, for example social.example.com" "")
    [[ $d =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}$ ]] || die "not a domain name: '$d'"
    env_set APP_URL "https://$d"
  fi
  env_set APP_ENV production
  env_set COOKIE_SECURE true
  ask ACME_EMAIL "Your e-mail address (certificate notices)" ""

  say "  Mail server (invitations and password resets are only sent by e-mail):"
  if ! by_hand SMTP_HOST; then
    ask SMTP_HOST "SMTP host" ""
    ask SMTP_PORT "SMTP port" 587
    ask SMTP_TLS "Encryption: starttls, tls or none" starttls
    ask SMTP_USERNAME "SMTP user name" ""
    ask SMTP_PASSWORD "SMTP password" "" secret
  fi
  ask MAIL_FROM "Sender, for example Dream Social <no-reply@$(domain)>" "Dream Social <no-reply@$(domain)>"

  say "  File storage (S3 or compatible). Create the bucket first; scripts/ops/s3-json.sh writes its settings."
  local s3_by_hand=0
  by_hand S3_BUCKET && s3_by_hand=1
  ask S3_BUCKET "Bucket name" ""
  ((s3_by_hand)) || ask S3_REGION "Region (R2: auto)" ap-southeast-1
  ((s3_by_hand)) || ask S3_ENDPOINT "Endpoint address; empty for AWS S3" ""
  ask S3_ACCESS_KEY_ID "Access key id" "" secret
  ask S3_SECRET_ACCESS_KEY "Secret access key" "" secret
  ((s3_by_hand)) || ask S3_FORCE_PATH_STYLE "Path-style addresses? true or false (MinIO and similar: true)" false
  env_set MEDIA_DRIVER s3
  if [[ $(env_get S3_ENDPOINT) == http://* ]]; then env_set CSP_MEDIA_ORIGINS "$(env_get S3_ENDPOINT)"; fi

  # Generated secrets: made once, never shown, never replaced.
  if unset_or_example POSTGRES_PASSWORD; then env_set POSTGRES_PASSWORD "$(random_hex 24)"; fi
  if unset_or_example REDIS_PASSWORD; then env_set REDIS_PASSWORD "$(random_hex 24)"; fi
  if unset_or_example ENCRYPTION_KEYS; then env_set ENCRYPTION_KEYS "v1:$(random_base64 32)"; fi
  if [[ -z $(env_get METRICS_TOKEN) ]]; then env_set METRICS_TOKEN "$(random_hex 24)"; fi
  local user db
  user=$(env_get POSTGRES_USER)
  db=$(env_get POSTGRES_DB)
  if unset_or_example DATABASE_URL; then
    env_set DATABASE_URL "postgres://${user:-dream_social}:$(env_get POSTGRES_PASSWORD)@postgres:5432/${db:-dream_social}?sslmode=disable"
  fi
  if unset_or_example REDIS_URL; then env_set REDIS_URL "redis://:$(env_get REDIS_PASSWORD)@redis:6379/0"; fi

  # Publishing to real platforms stays off until the owner turns it on by hand.
  if [[ -z $(env_get ALLOW_REAL_PUBLISHING) ]]; then env_set ALLOW_REAL_PUBLISHING false; fi

  if ! docker network inspect "$(project)_edge" >/dev/null 2>&1 && [[ -z $(env_get DS_EDGE_SUBNET) ]]; then
    env_set DS_EDGE_SUBNET "$(free_subnet)"
  fi
  if [[ -n $FRONT ]] && ! behind_proxy; then setup_front_proxy; fi
  env_set DS_DOMAIN "$(behind_proxy && echo ':80' || domain)"
  ok "settings are in .env (mode 600). Keep a copy of ENCRYPTION_KEYS away from this server and from the backups."
}

# add_compose_file adds our own addition after the files already in use.
add_compose_file() {
  local current
  current=$(env_get COMPOSE_FILE)
  [[ :$current: == *:var/compose.proxy.yml:* ]] || env_set COMPOSE_FILE "${current:-docker-compose.yml}:var/compose.proxy.yml"
}

# setup_front_proxy keeps this installation off ports 80 and 443 and writes what to add to the server that has them.
setup_front_proxy() {
  env_set DS_HTTP_PORT "127.0.0.1:$(free_port "${DS_LOCAL_HTTP_BASE:-8480}")"
  env_set DS_HTTPS_PORT "127.0.0.1:$(free_port "${DS_LOCAL_HTTPS_BASE:-8443}")"
  # The front server writes the visitor's address into X-Forwarded-For; nothing else is believed.
  env_set DS_CLIENT_IP_HEADERS X-Forwarded-For
  local traefik
  traefik=$(find_traefik)
  if [[ -n $traefik ]]; then
    # shellcheck disable=SC2086 # two words: id and network mode
    setup_traefik $traefik
    return
  fi
  local upstream front_net="" subnet
  upstream="http://$(env_get DS_HTTP_PORT)"
  if [[ $FRONT == container\ * ]]; then
    local name
    name=$(awk '{print $2}' <<<"$FRONT")
    front_net=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}' "$name" 2>/dev/null | tr ' ' '\n' | grep -vxE 'bridge|host|none|[[:space:]]*' | head -n 1) || true
    front_net=$(read_answer PROXY_NETWORK "Docker network the web server '$name' is on" "$front_net")
    [[ -n $front_net ]] || die "the web server runs in a container on no network of its own: give it one, then run again"
    subnet=$(docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' "$front_net") || die "no such Docker network: $front_net"
    mkdir -p var
    cat >var/compose.proxy.yml <<YML
# Written by scripts/ops/install.sh: the existing web server reaches this installation on its own network.
services:
  caddy:
    networks:
      edge: {}
      frontproxy:
        aliases: [dream-social]
networks:
  frontproxy:
    external: true
    name: $front_net
YML
    add_compose_file
    upstream="http://dream-social:80"
  else
    # From the host the connection arrives through Docker's bridge of the edge network.
    subnet=$(env_get DS_EDGE_SUBNET)
    subnet=${subnet:-172.30.89.0/24}
  fi
  env_set DS_FRONT_PROXY "$(echo $subnet)"
  write_proxy_snippets "$upstream"
  env_set DS_FRONT_KIND snippets
}

write_proxy_snippets() {
  local upstream=$1 d
  d=$(domain)
  mkdir -p var/install
  cat >var/install/nginx.conf <<CONF
# nginx: put this in a new file in sites-enabled (or conf.d), then get a certificate (certbot --nginx -d $d).
server {
    server_name $d;
    listen 80;
    client_max_body_size 25m;
    location / {
        proxy_pass $upstream;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        # Overwrite, do not append: whatever a visitor sends here must not be believed.
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto \$scheme;
    }
    location /mcp {
        proxy_pass $upstream;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_buffering off;
        proxy_read_timeout 1h;
    }
}
CONF
  cat >var/install/Caddyfile.site <<CONF
# Caddy: add this site to the existing Caddyfile and reload.
$d {
	reverse_proxy $upstream {
		header_up X-Forwarded-For {remote_host}
		flush_interval -1
	}
}
CONF
  cat >var/install/traefik.yml <<CONF
# Traefik (file provider): add to the dynamic configuration; adjust the entry point and certificate resolver names.
http:
  routers:
    dream-social:
      rule: "Host(\`$d\`)"
      entryPoints: [websecure]
      tls: {certResolver: letsencrypt}
      service: dream-social
  services:
    dream-social:
      loadBalancer:
        servers: [{url: "$upstream"}]
CONF
  ok "what to add to your web server is in var/install/ (nginx.conf, Caddyfile.site, traefik.yml)"
}

# --- outside services ------------------------------------------------------------------------------------------------
check_dns() {
  step "DNS"
  local d addresses mine public a
  d=$(domain)
  if [[ -z $d ]]; then warn "no domain yet"; return; fi
  addresses=$(getent ahosts "$d" 2>/dev/null | awk '{print $1}' | sort -u) || true
  if [[ -z $addresses ]]; then bad "$d does not resolve: add the A record, wait a few minutes, run again"; return; fi
  mine=$(hostname -I 2>/dev/null || ip -o addr show scope global | awk '{print $4}' | cut -d/ -f1)
  for a in $addresses; do
    if [[ " $(echo $mine) " == *" $a "* ]]; then ok "$d points at this server ($a)"; return; fi
  done
  public=$(curl -4 -fsS --max-time 10 "${DS_IP_SERVICE:-https://api.ipify.org}" 2>/dev/null) || true
  if [[ -n $public ]] && grep -qxF "$public" <<<"$addresses"; then ok "$d points at this server ($public)"; return; fi
  if [[ ${DS_SKIP_DNS_CHECK:-} == 1 ]]; then warn "$d points elsewhere ($(echo $addresses)); continuing as asked"; return; fi
  bad "$d points at $(echo $addresses), not at this server${public:+ ($public)}. Behind a proxy such as Cloudflare: run with DS_SKIP_DNS_CHECK=1"
}

s3_url() { # s3_url KEY
  local endpoint bucket region
  endpoint=$(env_get S3_ENDPOINT)
  bucket=$(env_get S3_BUCKET)
  region=$(env_get S3_REGION)
  if [[ -z $endpoint ]]; then
    printf 'https://%s.s3.%s.amazonaws.com/%s' "$bucket" "$region" "$1"
  elif [[ $(env_get S3_FORCE_PATH_STYLE) == true ]]; then
    printf '%s/%s/%s' "${endpoint%/}" "$bucket" "$1"
  else
    printf '%s://%s.%s/%s' "${endpoint%%://*}" "$bucket" "$(sed 's|^[a-z]*://||; s|/$||' <<<"$endpoint")" "$1"
  fi
}

# s3 METHOD URL [curl arguments] prints the status code. The keys go to curl on its standard input, not its command line.
s3() {
  local method=$1 url=$2 id secret
  shift 2
  id=$(env_get S3_ACCESS_KEY_ID)
  secret=$(env_get S3_SECRET_ACCESS_KEY)
  id=${id//\\/\\\\}
  secret=${secret//\\/\\\\}
  printf 'user = "%s:%s"\n' "${id//\"/\\\"}" "${secret//\"/\\\"}" |
    curl -K - -sS -o /dev/null -w '%{http_code}' --max-time 30 -X "$method" --aws-sigv4 "aws:amz:$(env_get S3_REGION):s3" \
      -H 'x-amz-content-sha256: UNSIGNED-PAYLOAD' "$@" "$url" 2>/dev/null || true
}

check_s3() { # check_s3 [write]: without "write" nothing is stored
  step "File storage"
  if [[ -z $(env_get S3_BUCKET) || -z $(env_get S3_ACCESS_KEY_ID) ]]; then warn "not set up yet"; return; fi
  local bucket code name origin
  name="dream-social-check-$(random_hex 4).txt"
  bucket=$(env_get S3_BUCKET)
  origin=$(env_get APP_URL)
  code=$(s3 GET "$(s3_url '')?list-type=2&max-keys=1&prefix=incoming%2F")
  [[ $code == 200 ]] && ok "may list incoming/" || bad "cannot list incoming/ (HTTP $code): bucket, region, endpoint, keys or the right s3:ListBucket"
  if [[ ${1:-} == write && $code == 200 ]]; then
    code=$(s3 PUT "$(s3_url "incoming/$name")" -H 'Content-Type: text/plain' --data-binary 'dream social check')
    [[ $code == 200 ]] && ok "may write" || bad "cannot write (HTTP $code): s3:PutObject"
    code=$(s3 PUT "$(s3_url "images/$name")" -H "x-amz-copy-source: /$bucket/incoming/$name")
    [[ $code == 200 ]] && ok "may copy" || bad "cannot copy (HTTP $code): s3:GetObject and s3:PutObject"
    code=$(s3 GET "$(s3_url "images/$name")")
    [[ $code == 200 ]] && ok "may read" || bad "cannot read (HTTP $code): s3:GetObject"
    code=$(s3 DELETE "$(s3_url "incoming/$name")")
    [[ $code == 204 || $code == 200 ]] && ok "may delete" || bad "cannot delete (HTTP $code): s3:DeleteObject"
    s3 DELETE "$(s3_url "images/$name")" >/dev/null
  fi
  local allow
  allow=$(curl -sS -D - -o /dev/null --max-time 30 -X OPTIONS -H "Origin: $origin" -H 'Access-Control-Request-Method: PUT' \
    -H 'Access-Control-Request-Headers: content-type' "$(s3_url "incoming/$name")" 2>/dev/null | tr -d '\r' |
    sed -n 's/^[Aa]ccess-[Cc]ontrol-[Aa]llow-[Oo]rigin: *//p') || true
  [[ $allow == "$origin" || $allow == '*' ]] && ok "CORS lets $origin upload" ||
    bad "CORS does not let $origin upload: set it on the bucket (scripts/ops/s3-json.sh)"
  warn "not checked here: the lifecycle rule for incoming/ and that the bucket is private"
}

check_smtp() { # check_smtp [send]: without "send" it only signs in
  step "Mail"
  local host port tls user pass scheme=smtp args=() to
  host=$(env_get SMTP_HOST)
  port=$(env_get SMTP_PORT)
  tls=$(env_get SMTP_TLS)
  user=$(env_get SMTP_USERNAME)
  pass=$(env_get SMTP_PASSWORD)
  to=$(env_get ACME_EMAIL)
  if [[ -z $host || $host == localhost ]]; then warn "not set up yet"; return; fi
  case "$tls" in
    tls) scheme=smtps ;;
    starttls) args+=(--ssl-reqd) ;;
  esac
  local config=""
  if [[ -n $user ]]; then
    user=${user//\\/\\\\}
    pass=${pass//\\/\\\\}
    config=$(printf 'user = "%s:%s"' "${user//\"/\\\"}" "${pass//\"/\\\"}")
  fi
  if [[ ${1:-} == send ]]; then
    local from message
    from=$(env_get MAIL_FROM)
    from=${from##*<}
    from=${from%>}
    message=$(mktemp)
    printf 'From: %s\r\nTo: %s\r\nSubject: Dream Social installation test\r\n\r\nThe mail server works.\r\n' "$from" "$to" >"$message"
    if printf '%s\n' "$config" | curl -K - -sS --max-time 30 ${args[@]+"${args[@]}"} --mail-from "$from" --mail-rcpt "$to" -T "$message" "$scheme://$host:$port" >/dev/null 2>&1; then
      ok "sent a test message to $to: look for it (also in the spam folder)"
    else
      bad "cannot send mail through $host:$port: check host, port, encryption, user, password and the sender address"
    fi
    rm -f "$message"
  elif printf '%s\n' "$config" | curl -K - -sS --max-time 30 ${args[@]+"${args[@]}"} -X NOOP "$scheme://$host:$port" >/dev/null 2>&1; then
    ok "the mail server accepts the sign-in"
  else
    bad "cannot reach or sign in to $host:$port"
  fi
}

# --- start -----------------------------------------------------------------------------------------------------------
psql_value() {
  local user db
  user=$(env_get POSTGRES_USER)
  db=$(env_get POSTGRES_DB)
  compose exec -T postgres psql -U "${user:-dream_social}" -d "${db:-dream_social}" -Atc "$1"
}

start() {
  step "Build and start (the first build takes 10 to 40 minutes)"
  compose config -q
  compose build
  compose up -d
  local i
  for ((i = 0; i < 120; i++)); do
    if compose exec -T api /app/api healthcheck http://127.0.0.1:8080/readyz >/dev/null 2>&1; then
      ok "the application answers"
      return
    fi
    sleep ${DS_WAIT_STEP:-5}
  done
  die "the application did not become ready. See: docker compose ps -a; docker compose logs migrate api | tail -50"
}

create_owner() {
  step "Owner account"
  if [[ $(psql_value 'SELECT count(*) FROM users') != 0 ]]; then ok "there is an account already"; return; fi
  local email password again zone language
  email=$(read_answer BOOTSTRAP_EMAIL "E-mail of the owner (signs in with it)" "$(env_get ACME_EMAIL)")
  while :; do
    password=$(read_answer BOOTSTRAP_PASSWORD "Password, at least 12 characters" "" secret)
    ((${#password} >= 12)) || { say "  too short"; [[ -t 0 ]] || die "password too short"; continue; }
    [[ -t 0 && -z ${DS_ANSWER_BOOTSTRAP_PASSWORD+x} ]] || break
    again=$(read_answer BOOTSTRAP_PASSWORD_AGAIN "The same again" "" secret)
    [[ $password == "$again" ]] && break
    say "  not the same"
  done
  zone=$(read_answer TIMEZONE "Time zone" "$(timedatectl show -p Timezone --value 2>/dev/null || echo UTC)")
  language=$(read_answer LANGUAGE "Language (en, th, ...)" en)
  # Passed through the environment: not visible in the process list and not written to .env.
  BOOTSTRAP_EMAIL=$email BOOTSTRAP_PASSWORD=$password BOOTSTRAP_TIMEZONE=$zone BOOTSTRAP_LOCALE=$language \
    docker compose run --rm -e BOOTSTRAP_EMAIL -e BOOTSTRAP_PASSWORD -e BOOTSTRAP_TIMEZONE -e BOOTSTRAP_LOCALE api bootstrap
  ok "owner created: $email"
}

schedule_backups() {
  step "Daily backup"
  if [[ $EUID -ne 0 && $ETC == /etc ]]; then warn "not root: set the schedule yourself (docs/DEPLOYMENT.md, Backup & Restore)"; return; fi
  local s3uri=""
  mkdir -p "$ETC/dream-social"
  if [[ ! -f $ETC/dream-social/backup.env ]]; then
    s3uri=$(read_answer BACKUP_S3_URI "Where to copy backups, s3://bucket/path (needs the aws program; empty: keep them here)" "")
    (umask 077 && printf '%s\n' "${s3uri:+BACKUP_S3_URI=$s3uri}" >"$ETC/dream-social/backup.env")
  fi
  local offsite=0
  grep -q '^BACKUP_S3_URI=s3://' "$ETC/dream-social/backup.env" && offsite=1
  if [[ -d ${DS_SYSTEMD_RUNTIME:-/run/systemd/system} ]]; then
    mkdir -p "$ETC/systemd/system"
    sed -e "s|/opt/dream-social|$ROOT|g" -e "s|REQUIRE_OFFSITE=1|REQUIRE_OFFSITE=$offsite|" \
      infrastructure/deployment/backup/dream-social-backup.service >"$ETC/systemd/system/dream-social-backup.service"
    cp infrastructure/deployment/backup/dream-social-backup.timer "$ETC/systemd/system/"
    systemctl daemon-reload
    systemctl enable --now dream-social-backup.timer
    ok "systemd timer dream-social-backup.timer (02:15 every day)"
  else
    mkdir -p "$ETC/cron.d"
    printf 'PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n15 2 * * * root cd %q && set -a && . %q && set +a && scripts/ops/backup.sh >>/var/log/dream-social-backup.log 2>&1\n' \
      "$ROOT" "$ETC/dream-social/backup.env" >"$ETC/cron.d/dream-social"
    ok "cron job in $ETC/cron.d/dream-social (02:15 every day)"
  fi
  if (set -a && . "$ETC/dream-social/backup.env" && set +a && scripts/ops/backup.sh >var/install/first-backup.log 2>&1); then
    ok "first backup made (var/backups/)"
  else
    bad "the first backup failed: see var/install/first-backup.log"
  fi
  ((offsite)) || warn "backups stay on this server: copy them away, or set BACKUP_S3_URI in $ETC/dream-social/backup.env"
}

summary() {
  step "Done. Please test"
  if [[ $(env_get DS_FRONT_KIND) == traefik-labels ]]; then
    say "  1. Open $(env_get APP_URL) (Traefik gets the certificate at the first visit; give it a minute)"
  else
    say "  1. Open $(env_get APP_URL) $(behind_proxy && echo "(after adding the site to your web server, see var/install/)")"
  fi
  say "  2. Sign in; turn on two-factor sign-in (Settings, Security)."
  say "  3. Settings, Server setup: it lists what is still missing."
  say "  4. Upload a picture and a short video in Media."
  say "  5. Invite a second address of yours and check that the mail arrives."
  say "  Copy ENCRYPTION_KEYS from .env to your password manager now: grep ENCRYPTION_KEYS .env"
  say "  Publishing to real platforms is OFF (ALLOW_REAL_PUBLISHING=false). Turn it on in .env when you are ready."
}

stop_on_problems() { ((PROBLEMS == 0)) || die "$PROBLEMS problem(s) above: fix them and run again. $1"; }

main() {
  say "Dream Social installation in $ROOT (${MODE/check/check only: nothing is changed})"
  check_server
  check_ports
  if [[ $MODE == check ]]; then
    if [[ -f $ENV_FILE ]]; then
      check_dns
      check_s3
      check_smtp
    fi
    step "Result"
    if ((PROBLEMS == 0)); then say "  ready. Run $0 to install."; else say "  $PROBLEMS problem(s) to fix first."; exit 1; fi
    return
  fi
  stop_on_problems "Nothing has been changed."
  mkdir -p var/install
  exec 9>var/install/lock
  have flock && { flock -n 9 || die "another run of this script is working"; }
  write_env
  check_dns
  check_s3 write
  check_smtp send
  stop_on_problems "Nothing has been started; .env is kept, edit it if a value is wrong."
  start
  create_owner
  schedule_backups
  summary
  stop_on_problems "The application is running; the problem above still needs attention."
}

main
