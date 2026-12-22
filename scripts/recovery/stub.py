"""A Mastodon-compatible stub that remembers every status it created: the truth about what was posted."""
import json, os, ssl, sys, threading, time, uuid
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlparse

LOCK = threading.Lock()
STATE = {'statuses': [], 'keys': {}, 'replays': 0, 'delay': 0.0, 'mode': 'ok'}  # mode: ok | drop_response | error500
DATA = os.environ.get('STUB_DATA', '/data/state.json')

def save():
    with open(DATA + '.tmp', 'w') as f:
        json.dump(STATE, f)
    os.replace(DATA + '.tmp', DATA)

class API(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'
    def log_message(self, *a): pass
    def reply(self, code, body):
        raw = json.dumps(body).encode()
        self.send_response(code)
        self.send_header('Content-Type', 'application/json')
        self.send_header('Content-Length', str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)
    def body(self):
        return self.rfile.read(int(self.headers.get('Content-Length') or 0))
    def do_GET(self):
        p = urlparse(self.path).path
        if p == '/.well-known/oauth-authorization-server':
            return self.reply(200, {'scopes_supported': ['profile', 'read:statuses', 'write:statuses', 'write:media']})
        if p == '/api/v1/accounts/verify_credentials':
            n = (self.headers.get('Authorization') or '-0').rsplit('-', 1)[1]
            return self.reply(200, {'id': n, 'username': 'tester' + n, 'display_name': 'Tester ' + n, 'avatar': ''})
        if p.startswith('/api/v1/accounts/') and p.endswith('/statuses'):
            with LOCK:
                return self.reply(200, list(reversed(STATE['statuses']))[:40])
        if p.startswith('/api/v1/media/'):
            return self.reply(200, {'id': p.rsplit('/', 1)[1]})
        self.reply(404, {'error': 'Record not found'})
    def do_POST(self):
        p = urlparse(self.path).path
        raw = self.body()
        if p == '/api/v1/apps':
            return self.reply(200, {'client_id': 'stub-client', 'client_secret': 'stub-secret'})
        if p == '/oauth/token':
            n = parse_qs(raw.decode()).get('code', ['c-0'])[0].rsplit('-', 1)[1]
            return self.reply(200, {'access_token': 'stub-token-' + n, 'token_type': 'Bearer', 'scope': 'profile write:statuses'})
        if p == '/api/v2/media':
            return self.reply(200, {'id': uuid.uuid4().hex})
        if p != '/api/v1/statuses':
            return self.reply(404, {'error': 'not found'})
        with LOCK:
            delay, mode = STATE['delay'], STATE['mode']
        time.sleep(delay / 2)
        if mode == 'error500':
            return self.reply(500, {'error': 'stub failure'})
        key = self.headers.get('Idempotency-Key') or ''
        with LOCK:
            post = STATE['keys'].get(key)
            if post:
                STATE['replays'] += 1  # a real server answers with the same status
            else:
                text = json.loads(raw or b'{}').get('status', '')
                post = {'id': str(len(STATE['statuses']) + 1), 'url': 'https://mastodon.dsrecover.test/@tester/%d' % (len(STATE['statuses']) + 1),
                        'content': text, 'created_at': time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime()), 'application': {'name': 'Dream Social'}}
                STATE['statuses'].append(post)
                if key:
                    STATE['keys'][key] = post
            save()
        time.sleep(delay / 2)  # the status exists, the answer is still on the way
        if mode == 'drop_response':
            self.close_connection = True
            return
        self.reply(200, post)

class Control(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        q = parse_qs(urlparse(self.path).query)
        with LOCK:
            if 'delay' in q: STATE['delay'] = float(q['delay'][0])
            if 'mode' in q: STATE['mode'] = q['mode'][0]
            raw = json.dumps({'statuses': STATE['statuses'], 'replays': STATE['replays'], 'delay': STATE['delay'], 'mode': STATE['mode']}).encode()
            save()
        self.send_response(200)
        self.send_header('Content-Length', str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

if os.path.exists(DATA):
    STATE.update(json.load(open(DATA)))
tls = ThreadingHTTPServer(('0.0.0.0', 443), API)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
ctx.load_cert_chain('/certs/server.pem', '/certs/server.key')
tls.socket = ctx.wrap_socket(tls.socket, server_side=True)
threading.Thread(target=tls.serve_forever, daemon=True).start()
ThreadingHTTPServer(('0.0.0.0', 8081), Control).serve_forever()
