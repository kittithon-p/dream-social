#!/usr/bin/env python3
"""Failure tests against the real Docker stack (docs/RECOVERY.md).
Usage: run.py <repository> <step>... ; steps: build, up, setup, then scenario names or "all", and down.
Only local containers of the compose project "dsrecover" are touched; its application networks have no way out.
Working files (secrets generated for the test, certificates, results) go to DSR_WORK, default /tmp/ds-recover."""
import traceback, base64, json, os, re, secrets, subprocess, sys, time, urllib.error, urllib.request, datetime

SRC = os.path.dirname(os.path.abspath(__file__))
Q = os.path.abspath(os.environ.get('DSR_WORK', '/tmp/ds-recover'))
os.environ.update(DSR_SRC=SRC, DSR_WORK=Q)
WT = os.path.abspath(sys.argv[1])
ENV, STATE = Q + '/env', Q + '/state.json'
API, CTL = 'http://127.0.0.1:18480/api/v1', 'http://127.0.0.1:18481/'
COMPOSE = ['docker', 'compose', '-p', 'dsrecover', '--project-directory', WT, '-f', WT + '/docker-compose.yml', '-f', SRC + '/override.yml', '--env-file', ENV]
TERMINAL = {'PUBLISHED', 'FAILED', 'UNKNOWN', 'PAUSED', 'CANCELLED', 'EXPIRED'}

def log(*a): print(time.strftime('%H:%M:%S'), *a, flush=True)

def sh(cmd, check=True, **kw):
    r = subprocess.run(cmd, capture_output=True, text=True, **kw)
    if check and r.returncode:
        raise RuntimeError('%s\n%s%s' % (' '.join(cmd[-8:]), r.stdout[-2000:], r.stderr[-3000:]))
    return r.stdout

def dc(*a, **kw): return sh(COMPOSE + list(a), **kw)
def name(svc): return 'dsrecover-%s-1' % svc

def write_env(extra=None):
    cur = dict(l.split('=', 1) for l in open(ENV).read().splitlines() if '=' in l) if os.path.exists(ENV) else {}
    if not cur:
        pg, rd = secrets.token_hex(24), secrets.token_hex(24)
        cur = {'POSTGRES_PASSWORD': pg, 'REDIS_PASSWORD': rd, 'POSTGRES_DB': 'dream_social', 'POSTGRES_USER': 'dream_social',
               'DATABASE_URL': 'postgres://dream_social:%s@postgres:5432/dream_social?sslmode=disable' % pg,
               'REDIS_URL': 'redis://:%s@redis:6379/0' % rd, 'ENCRYPTION_KEYS': 'v1:' + base64.b64encode(os.urandom(32)).decode(),
               'ENCRYPTION_ACTIVE_KEY': 'v1', 'APP_URL': 'https://ds.dsrecover.test', 'DS_DOMAIN': 'ds.dsrecover.test', 'ACME_EMAIL': 'qa@dsrecover.test',
               'DS_IMAGE': 'dsrecover:local', 'DS_TRANSCODER_IMAGE': 'dsrecover-transcoder:local', 'DS_EDGE_SUBNET': '172.30.93.0/24',
               'ALLOW_REAL_PUBLISHING': 'true', 'ANALYTICS_COLLECT_ENABLED': 'false', 'MAIL_DRIVER': 'smtp', 'SMTP_HOST': 'mailpit', 'SMTP_PORT': '1025', 'SMTP_TLS': 'none',
               'S3_ENDPOINT': 'http://s3.dsrecover.test:8333', 'S3_BUCKET': 'dsrecover', 'S3_REGION': 'us-east-1', 'S3_FORCE_PATH_STYLE': 'true',
               'S3_ACCESS_KEY_ID': 'recoveraccess', 'S3_SECRET_ACCESS_KEY': 'recoversecretkey0123', 'VIDEO_TRANSCODING': 'true',
               'SSL_CERT_FILE': '/certs/ca.pem', 'LOG_LEVEL': 'info'}
    cur.update(extra or {})
    fd = os.open(ENV, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    os.write(fd, ''.join('%s=%s\n' % kv for kv in cur.items()).encode()); os.close(fd)
    return cur

# --- API -------------------------------------------------------------------------------------------------------------
def state(): return json.load(open(STATE)) if os.path.exists(STATE) else {}
def save(s): json.dump(s, open(STATE, 'w'))

def call(method, path, body=None, expect=None, jar=None, raw=False):
    s = state(); jar = s.get('jar', {}) if jar is None else jar
    req = urllib.request.Request(API + path, method=method, data=json.dumps(body).encode() if body is not None else None)
    if body is not None: req.add_header('Content-Type', 'application/json')
    if jar:
        req.add_header('Cookie', '; '.join('%s=%s' % kv for kv in jar.items()))
        if 'ds_csrf' in jar: req.add_header('X-CSRF-Token', jar['ds_csrf'])
    try: res = urllib.request.urlopen(req, timeout=60)
    except urllib.error.HTTPError as e: res = e
    for h in res.headers.get_all('Set-Cookie') or []:
        k, v = h.split(';', 1)[0].split('=', 1)
        if v: jar[k] = v
    data = res.read()
    if expect and res.status != expect: raise RuntimeError('%s %s -> %s %s' % (method, path, res.status, data[:500]))
    out = json.loads(data) if data and data[:1] in b'{[' else {}
    return out.get('data', out)

def stub(q=''): return json.load(urllib.request.urlopen(CTL + ('?' + q if q else ''), timeout=10))

def psql(sql):
    return dc('exec', '-T', 'postgres', 'psql', '-U', 'dream_social', '-d', 'dream_social', '-Atc', sql).strip()

def wait_ready(limit=180):
    start = time.time()
    while time.time() - start < limit:
        try:
            urllib.request.urlopen('http://127.0.0.1:18480/readyz', timeout=5); return time.time() - start
        except Exception: time.sleep(2)
    return None

def login(s):
    jar = {}
    call('POST', '/auth/login', {'email': 'qa@dsrecover.test', 'password': s['password']}, 200, jar=jar)
    s['jar'] = jar; save(s)

def setup():
    s = {'password': secrets.token_urlsafe(18)}; save(s)
    dc('run', '--rm', '-e', 'BOOTSTRAP_EMAIL=qa@dsrecover.test', '-e', 'BOOTSTRAP_PASSWORD=' + s['password'], '-e', 'BOOTSTRAP_NAME=QA', '-e', 'BOOTSTRAP_WORKSPACE=Recovery', 'api', 'bootstrap')
    login(s)
    s = state()
    s['ws'] = call('GET', '/me', expect=200)['workspaces'][0]['id']
    ws = '/workspaces/' + s['ws']
    brand = call('POST', ws + '/brands', {'name': 'Stub brand', 'publishing_rules': {'min_interval_minutes': 0, 'daily_post_limit': 0, 'reels_min_lead_minutes': 0, 'duplicate_check': False, 'block_expired_content': True},
                                           'approval_policy': {'mode': 'automatic', 'levels': 0, 'require_different_approver': False, 'allow_ai_self_approval': False}}, 201)
    s['brand'] = brand['id']; save(s)
    s['accounts'] = []
    for n in range(8):
        jar = dict(s['jar'])
        start = call('POST', ws + '/social-accounts/connect/mastodon/start', {'brand_id': s['brand'], 'instance': 'mastodon.dsrecover.test'}, 200, jar=jar)
        st = re.search(r'[?&]state=([^&]+)', start['authorize_url']).group(1)
        pending = call('GET', '/social-accounts/callback/mastodon?code=stubcode-%d&state=%s' % (n, st), expect=200, jar=jar)
        acct = call('POST', ws + '/social-accounts/connect/mastodon/finish', {'connection_token': pending['connection_token'], 'external_account_ids': [pending['candidates'][0]['external_account_id']]}, 201, jar=jar)
        s['accounts'].append(acct[0]['id']); save(s)
        call('PATCH', ws + '/social-accounts/' + acct[0]['id'], {'publish_mode': 'live', 'confirm_live': True}, 200)
    log('setup done')

# Every batch gets a name of its own, so that posts of an earlier run on the same stack are never counted with it.
TAGS, FAILURES = {}, []

def unique(tag): return TAGS.get(tag, tag)

# --- load and verification --------------------------------------------------------------------------------------------
def make(tag, i, at=None):
    s = state(); ws = '/workspaces/' + s['ws']
    text = '%s-%03d' % (unique(tag), i)
    post = call('POST', ws + '/posts', {'brand_id': s['brand'], 'title': text, 'content_kind': 'text', 'caption': text,
                                        'targets': [{'social_account_id': s['accounts'][i % len(s['accounts'])], 'content_format': 'text'}]}, 201)
    pid = post['id'] if 'id' in post else post['post']['id']
    call('POST', ws + '/posts/' + pid + '/submit', {}, 200)
    if at is None: call('POST', ws + '/posts/' + pid + '/publish-now', expect=200)
    else: call('POST', ws + '/posts/' + pid + '/schedule', {'mode': 'at', 'at': at.strftime('%Y-%m-%dT%H:%M:%SZ')}, 200)
    return pid

def batch(tag, now=8, later=8, spread=(30, 100)):
    TAGS[tag] = '%s.%s%s' % (tag, time.strftime('%H%M%S'), secrets.token_hex(2))
    base = datetime.datetime.now(datetime.timezone.utc)
    for i in range(later):
        make(tag, 100 + i, base + datetime.timedelta(seconds=spread[0] + (spread[1] - spread[0]) * i // max(1, later)))
    for i in range(now): make(tag, i)

def targets(tag):
    rows = psql("select coalesce(json_agg(json_build_object('t', p.title, 's', t.status, 'r', coalesce(t.status_reason_code, t.status_reason, ''), 'e', coalesce(t.last_error_code,''), "
                "'o', exists (select 1 from publishing_jobs j where j.post_target_id = t.id and j.status in ('queued','retry_wait','dispatched','running','reconciling')))), '[]') "
                "from post_targets t join posts p on p.id = t.post_id where p.title like '%s-%%'" % unique(tag))
    return json.loads(rows)

def verify(tag, limit=420, settle=20):
    start = time.time()
    while True:
        rows = targets(tag)
        # An unknown target whose request is still being repeated is not settled yet.
        if rows and all(r['s'] in TERMINAL and not (r['s'] == 'UNKNOWN' and r['o']) for r in rows): break
        if time.time() - start > limit: break
        time.sleep(5)
    time.sleep(settle)
    rows, got = targets(tag), {}
    for st in stub()['statuses']:
        got[st['content']] = got.get(st['content'], 0) + 1
    res = {'tag': unique(tag), 'targets': len(rows), 'seconds': int(time.time() - start), 'by_status': {}, 'posted_twice': [], 'published_but_not_there': [],
           'there_but_not_published': [], 'stuck': [], 'no_reason': []}
    for r in rows:
        n = got.get(r['t'], 0)
        res['by_status'][r['s']] = res['by_status'].get(r['s'], 0) + 1
        if n > 1: res['posted_twice'].append((r['t'], n))
        if r['s'] == 'PUBLISHED' and n == 0: res['published_but_not_there'].append(r['t'])
        if r['s'] != 'PUBLISHED' and n > 0: res['there_but_not_published'].append((r['t'], r['s'], r['r'] or r['e']))
        if r['s'] not in TERMINAL or (r['s'] == 'UNKNOWN' and r['o']): res['stuck'].append((r['t'], r['s'], r['r'] or r['e']))
        if r['s'] in ('FAILED', 'UNKNOWN', 'PAUSED') and not (r['r'] or r['e']): res['no_reason'].append(r['t'])
    # A post that is at the platform and not marked published is only explained while the target says that nobody
    # knows: unknown, asking for a person to look.
    res['unexplained'] = [t for t in res['there_but_not_published'] if t[1] != 'UNKNOWN']
    res['ok'] = bool(rows) and not (res['posted_twice'] or res['published_but_not_there'] or res['unexplained'] or res['stuck'] or res['no_reason'])
    if not res['ok']: FAILURES.append(res['tag'])
    for k in ('posted_twice', 'published_but_not_there', 'there_but_not_published', 'unexplained', 'stuck', 'no_reason'):
        res[k] = res[k][:5] + ([len(res[k])] if len(res[k]) > 5 else [])
    log('RESULT', json.dumps(res))
    open(Q + '/results.jsonl', 'a').write(json.dumps(res) + '\n')
    return res

# --- faults -------------------------------------------------------------------------------------------------------------
def kill9(svc, pause):
    # SIGKILL through Docker, then start it again after a pause: this tests our recovery, not Docker's restart policy.
    sh(['docker', 'kill', '-s', 'KILL', name(svc)]); log('killed -9', svc, 'down for', pause, 's')
    time.sleep(pause)
    sh(['docker', 'start', name(svc)]); log('started', svc)

def running(svc): return sh(['docker', 'inspect', '-f', '{{.State.Status}} restarts={{.RestartCount}}', name(svc)], check=False).strip()

def net(svc, up, aliases):
    if up:
        sh(['docker', 'network', 'connect'] + [x for a in aliases for x in ('--alias', a)] + ['dsrecover_backend', name(svc)])
    else:
        sh(['docker', 'network', 'disconnect', 'dsrecover_backend', name(svc)])
    log('network', 'restored' if up else 'cut', svc)

def clock(offset):
    open(Q + '/faketime/rc.tmp', 'w').write(offset + '\n'); os.replace(Q + '/faketime/rc.tmp', Q + '/faketime/rc')  # never a half-written file
    time.sleep(1); log('database clock', offset, psql('select now()'), running('postgres'))

def holder(cmd): return dc('exec', '-T', 'holder', 'sh', '-c', cmd, check=False)

def kill_scenario(svc):
    for pause in (2, 20, 90):
        stub('delay=2')
        tag = 'kill-%s-%d' % (svc, pause)
        batch(tag); time.sleep(3)
        kill9(svc, pause); wait_ready(); time.sleep(15); log(svc, running(svc))
        stub('delay=0'); verify(tag)

def redis_flush():
    stub('delay=2'); tag = 'redisflush'; batch(tag); time.sleep(3)
    log(dc('exec', '-T', 'redis', 'sh', '-c', 'redis-cli -a "$REDIS_PASSWORD" --no-auth-warning flushall').strip())
    stub('delay=0'); verify(tag, limit=420)

def pg_disk_full():
    stub('delay=1'); tag = 'pgfull'; batch(tag, now=6, later=10, spread=(20, 60)); time.sleep(2)
    log(holder('dd if=/dev/zero of=/pg/filler bs=1M 2>&1 | tail -2; df -h /pg | tail -1'))
    time.sleep(75)
    log('ready while full:', wait_ready(5), 'postgres', running('postgres'))
    log('log says:', dc('logs', '--since', '80s', 'postgres', 'worker', 'scheduler', check=False).lower().count('no space left'), 'x "no space left"')
    holder('rm -f /pg/filler'); log('space freed'); stub('delay=0'); wait_ready(); verify(tag)

def tmp_disk_full():
    s = state(); ws = '/workspaces/' + s['ws']
    if not os.path.exists(Q + '/clip.mp4'):
        sh(['docker', 'run', '--rm', '-v', Q + ':/o', '--user', '0', '--entrypoint', 'ffmpeg', 'dsrecover-transcoder:local', '-y', '-f', 'lavfi', '-i', 'testsrc=size=640x1136:rate=30', '-t', '6', '-pix_fmt', 'yuv444p', '-c:v', 'libx264', '/o/clip.mp4'])
    data = open(Q + '/clip.mp4', 'rb').read()
    holder('dd if=/dev/zero of=/ttmp/filler bs=1M 2>/dev/null; dd if=/dev/zero of=/wtmp/filler bs=1M 2>/dev/null; true')
    log('temp volumes full:', holder('df -h /ttmp /wtmp | tail -2'))
    up = call('POST', ws + '/media/uploads', {'brand_id': s['brand'], 'filename': 'clip.mp4', 'content_type': 'video/mp4', 'size_bytes': len(data)}, 201)
    url = up['upload']['url'].replace('http://s3.dsrecover.test:8333', 'http://127.0.0.1:18433')
    req = urllib.request.Request(url, data=data, method='PUT', headers=dict(up['upload']['headers'], Host='s3.dsrecover.test:8333'))
    urllib.request.urlopen(req, timeout=60).read()
    mid = up['asset']['id']
    call('POST', ws + '/media/' + mid + '/complete', expect=200)
    def status(): return psql("select status || ' ' || coalesce(processing_error,'') || ' ' || coalesce(metadata->>'video','') from media_assets where id='%s'" % mid)
    time.sleep(90); log('media while full:', status())
    holder('rm -f /ttmp/filler /wtmp/filler'); log('space freed')
    for _ in range(40):
        time.sleep(15)
        if not status().startswith('processing'): break
    log('RESULT media after space freed:', status())
    if '"converted"' not in status(): FAILURES.append('tmpfull: the video was not converted')
    open(Q + '/results.jsonl', 'a').write(json.dumps({'tag': 'tmpfull', 'media': status()}) + '\n')

def clock_jump():
    for label, off in (('clockahead', '+5m'), ('clockback', '-5m')):
        stub('delay=1'); batch(label, now=6, later=10, spread=(40, 120)); time.sleep(3)
        clock(off); time.sleep(100); clock('+0'); stub('delay=0'); verify(label, limit=600)

def partition():
    for svc, aliases in (('redis', ['redis']), ('postgres', ['postgres']), ('stub', ['stub', 'mastodon.dsrecover.test'])):
        stub('delay=3'); tag = 'net-' + svc; batch(tag, now=8, later=8, spread=(15, 50)); time.sleep(3)
        net(svc, False, aliases); time.sleep(75); net(svc, True, aliases)
        time.sleep(5); stub('delay=0'); verify(tag, limit=600)

def lost_response():
    stub('mode=drop_response'); tag = 'lostanswer'; batch(tag, now=8, later=4, spread=(10, 30)); time.sleep(45)
    log('while answers are lost:', sorted({(r['s'], r['r'] or r['e']) for r in targets(tag)}))
    stub('mode=ok'); verify(tag, limit=900); log('idempotent replays at the stub:', stub()['replays'])

def backup_restore():
    s = state(); ws = '/workspaces/' + s['ws']
    batch('before', now=6, later=0); verify('before', limit=120, settle=5)
    batch('pending', now=0, later=6, spread=(150, 180))
    env = dict(os.environ, COMPOSE=' '.join(COMPOSE), BACKUP_DIR=Q + '/backups', POSTGRES_USER='dream_social', POSTGRES_DB='dream_social')
    log(sh([WT + '/scripts/ops/backup.sh'], env=env, cwd=WT)[-400:])
    dumps = sorted(f for f in os.listdir(Q + '/backups') if f.endswith('.dump'))
    dc('--profile', 'video', 'stop', 'api', 'worker', 'scheduler', 'transcoder')
    log(sh([WT + '/scripts/ops/restore.sh', Q + '/backups/' + dumps[-1], 'dream_social'], env=dict(env, RESTORE_CONFIRM='dream_social'), cwd=WT)[-900:])
    dc('--profile', 'video', 'up', '-d', 'api', 'worker', 'scheduler', 'transcoder'); wait_ready()
    before = len(stub()['statuses']); time.sleep(240)
    rows = targets('pending'); posted = len(stub()['statuses']) - before
    log('RESULT after restore: published while paused =', posted, sorted({(r['s'], r['r']) for r in rows}))
    old = state()['jar']
    log('old session after restore:', call('GET', '/me', jar=dict(old)).get('error', {}).get('code', 'STILL SIGNED IN'))
    login(state())
    q = call('GET', '/workspaces/' + s['ws'] + '/queue', expect=200)
    pause = psql("select id from queue_pauses where resumed_at is null limit 1")
    call('POST', ws + '/queue/resume', {'pause_id': pause}, 200); log('resumed')
    res = verify('pending', limit=600)
    open(Q + '/results.jsonl', 'a').write(json.dumps({'tag': 'restore', 'published_while_paused': posted, 'ok': posted == 0 and res['ok']}) + '\n')
    if posted: FAILURES.append('restore: published while paused')

def key_rotation():
    env = write_env()
    old = env['ENCRYPTION_KEYS']
    batch('rot-pending', now=0, later=6, spread=(120, 200))
    both = old + ',v2:' + base64.b64encode(os.urandom(32)).decode()
    write_env({'ENCRYPTION_KEYS': both, 'ENCRYPTION_ACTIVE_KEY': 'v2'})
    dc('up', '-d', 'api', 'worker', 'scheduler'); wait_ready()
    log(dc('run', '--rm', 'api', 'keys', 'rotate'))
    write_env({'ENCRYPTION_KEYS': both.split(',')[1]})
    dc('up', '-d', 'api', 'worker', 'scheduler'); wait_ready(); login(state())
    batch('rot-after', now=6, later=0)
    verify('rot-pending'); verify('rot-after')

SCENARIOS = {
    'worker': lambda: kill_scenario('worker'), 'scheduler': lambda: kill_scenario('scheduler'), 'api': lambda: kill_scenario('api'),
    'redis': lambda: kill_scenario('redis'), 'postgres': lambda: kill_scenario('postgres'), 'redisflush': redis_flush, 'pgfull': pg_disk_full,
    'tmpfull': tmp_disk_full, 'clock': clock_jump, 'partition': partition, 'lost': lost_response, 'restore': backup_restore, 'rotate': key_rotation,
}

def certificates():
    """A throw-away authority and the certificate of the stub platform."""
    d = Q + '/certs'
    os.makedirs(d, exist_ok=True); os.makedirs(Q + '/faketime', exist_ok=True); os.makedirs(Q + '/backups', exist_ok=True)
    open(Q + '/faketime/rc', 'w').write('+0\n')
    if os.path.exists(d + '/server.pem'): return
    open(d + '/ext', 'w').write('subjectAltName=DNS:mastodon.dsrecover.test\nbasicConstraints=CA:FALSE\nextendedKeyUsage=serverAuth\n')
    ssl = lambda *a: sh(['openssl'] + list(a), cwd=d)
    ssl('req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '30', '-subj', '/CN=dsrecover-test-ca', '-keyout', 'ca.key', '-out', 'ca.pem')
    ssl('req', '-newkey', 'rsa:2048', '-nodes', '-subj', '/CN=mastodon.dsrecover.test', '-keyout', 'server.key', '-out', 'server.csr')
    ssl('x509', '-req', '-in', 'server.csr', '-CA', 'ca.pem', '-CAkey', 'ca.key', '-CAcreateserial', '-days', '30', '-extfile', 'ext', '-out', 'server.pem')
    for f in ('ca.pem', 'server.pem', 'server.key'): os.chmod(d + '/' + f, 0o644)

def build():
    certificates(); write_env()
    dc('build', 'postgres', 'api'); log('built app and postgres')
    dc('--profile', 'video', 'build', 'transcoder'); log('built transcoder')

def up():
    certificates()
    dc('up', '-d', 'postgres', 'redis', 'mailpit', 's3', 'stub', 'holder')
    dc('--profile', 'video', 'up', '-d', 'api', 'worker', 'scheduler', 'transcoder')
    log('ready after', wait_ready(), 's')

def down():
    dc('--profile', 'video', '--profile', 'unused', 'down', '-v', '--remove-orphans')

def run_one(n, f):
    log('=== ', n)
    try:
        dc('--profile', 'video', 'up', '-d', 'api', 'worker', 'scheduler', 'transcoder'); wait_ready(); f()
    except Exception as e:
        log('SCENARIO ERROR', n, repr(e)[:2000]); traceback.print_exc(); FAILURES.append(n)
    finally:
        open(Q + '/faketime/rc', 'w').write('+0\n'); wait_ready(); stub('delay=0&mode=ok')

if __name__ == '__main__':
    for step in sys.argv[2:]:
        if step == 'all':
            for n, f in SCENARIOS.items(): run_one(n, f)
        else:
            if step in SCENARIOS: run_one(step, SCENARIOS[step])
            else: {'build': build, 'up': up, 'setup': setup, 'down': down}[step]()
    if FAILURES:
        log('FAILED', ', '.join(FAILURES))
        sys.exit(1)
