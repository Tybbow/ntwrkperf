# Relais compteur entre le serveur Nuxt et l'API Go : chaque appel reçu est transmis tel quel et noté (une ligne JSON par appel)
# dans le journal. Aucun secret n'est écrit : ni la clé d'API, ni le jeton de session (seulement une empreinte de 8 caractères,
# pour distinguer deux comptes). Un fichier de délais (JSON {"morceau d'adresse": millisecondes}) permet de retarder des
# réponses pour simuler des réponses inversées ; un code à la place des millisecondes ({"morceau": "503"}) répond ce code sans
# joindre l'API, pour simuler une panne.
# Usage : python3 -I scripts/compteur-api.py <port d'écoute> <adresse de l'API> <journal> [délais.json]
import hashlib, http.client, json, sys, threading, time, urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

port, target, logpath = int(sys.argv[1]), urllib.parse.urlsplit(sys.argv[2]), sys.argv[3]
delays_path = sys.argv[4] if len(sys.argv) > 4 else None
lock = threading.Lock()
HOP = {'connection', 'keep-alive', 'transfer-encoding', 'te', 'trailer', 'upgrade', 'proxy-connection', 'host'}


def delays():
    if not delays_path:
        return {}
    try:
        with open(delays_path) as f:
            return json.load(f)
    except (OSError, ValueError):
        return {}


class Relay(BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *args):
        pass

    def handle_one(self):
        start = time.time()
        body = self.rfile.read(int(self.headers.get('Content-Length') or 0))
        status, data, out = None, b'', []
        for part, rule in delays().items():
            if part in self.path:
                if isinstance(rule, str):
                    status, data, out = int(rule), b'{"error":"panne simulee"}', [('Content-Type', 'application/json')]
                else:
                    time.sleep(rule / 1000)
        if status is None:
            conn = http.client.HTTPConnection(target.hostname, target.port, timeout=120)
            headers = {k: v for k, v in self.headers.items() if k.lower() not in HOP}
            conn.request(self.command, self.path, body=body or None, headers=headers)
            res = conn.getresponse()
            status, data = res.status, res.read()
            out = [(k, v) for k, v in res.getheaders() if k.lower() not in HOP and k.lower() != 'content-length']
            conn.close()
        self.send_response(status)
        for k, v in out:
            self.send_header(k, v)
        self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        tok = self.headers.get('X-User-Token')
        who = 'compte:' + hashlib.sha256(tok.encode()).hexdigest()[:8] if tok else ('visiteur' if self.headers.get('X-Visitor') == '1' else 'clé')
        line = json.dumps({'t': start, 'm': self.command, 'p': self.path, 'who': who, 'status': status,
                           'ms': round((time.time() - start) * 1000, 1), 'bytes': len(data)})
        with lock, open(logpath, 'a') as f:
            f.write(line + '\n')

    do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = handle_one


ThreadingHTTPServer(('127.0.0.1', port), Relay).serve_forever()
