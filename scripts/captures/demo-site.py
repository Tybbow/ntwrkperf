#!/usr/bin/env python3
"""Sites de démonstration pour les captures : un DNS et un serveur HTTPS locaux, avec leur propre autorité de certification.

Usage : demo-site.py <dossier de travail> [port DNS=15353] [port HTTPS=443]

- DNS (UDP, 127.0.0.1:<port DNS>) : tout nom en .example répond 127.0.0.1 ; le reste est refusé. Quelques millisecondes de
  délai, pour une phase DNS réaliste.
- HTTPS (127.0.0.1:<port HTTPS>) : un certificat par nom (SNI), signé par l'autorité « ntwrkperf demonstration CA » écrite dans
  <dossier>/ca.pem (à donner au checker et à l'API par SSL_CERT_FILE). vitrine.example a un certificat qui expire bientôt.
  Chaque nom a son comportement (temps de réponse, état HTTP, page de maintenance) et son favicon, voir SITES. Un fichier
  <dossier>/overrides.json le change à chaud (voir overrides()), pour jouer un rétablissement ou une fin de maintenance.

Rien ne sort de la machine : les noms .example sont réservés aux exemples (RFC 2606), et seul 127.0.0.1 est écouté.
"""
import http.server
import io
import json
import os
import random
import socket
import socketserver
import ssl
import struct
import subprocess
import sys
import threading
import time

WORK = sys.argv[1]
DNS_PORT = int(sys.argv[2]) if len(sys.argv) > 2 else 15353
HTTPS_PORT = int(sys.argv[3]) if len(sys.argv) > 3 else 443

# Comportement de chaque site : temps avant la réponse (ms, min-max), taille de la page (Kio), état HTTP, couleur et lettre du
# favicon, mot de maintenance dans la page.
SITES = {
    'boutique.example': dict(ttfb=(70, 160), kib=48, color='#2f78ad', letter='B'),
    'paiement.example': dict(ttfb=(90, 210), kib=12, color='#4caf7d', letter='P'),
    'intranet.example': dict(ttfb=(40, 110), kib=30, color='#8d7be0', letter='I'),
    'wiki.example': dict(ttfb=(1150, 1500), kib=90, color='#f2b33d', letter='W'),
    'messagerie.example': dict(ttfb=(30, 80), kib=2, status=503, color='#ff5d5d', letter='M'),
    'vitrine.example': dict(ttfb=(60, 140), kib=64, color='#67b3ea', letter='V', short_cert=True),
    'blog.example': dict(ttfb=(110, 260), kib=120, color='#e07b39', letter='b'),
    'docs.example': dict(ttfb=(50, 120), kib=40, color='#3ed582', letter='D'),
    'partenaire-a.example': dict(ttfb=(140, 300), kib=24, color='#b39cff', letter='A'),
    'partenaire-b.example': dict(ttfb=(80, 180), kib=8, color='#a3a3a3', letter='B', maintenance=True),
    'statut.example': dict(ttfb=(30, 70), kib=6, color='#e8e6e3', letter='S'),
}


def overrides():
    """Changements de comportement à chaud : <dossier>/overrides.json, par exemple {"messagerie.example": {"status": 200}} rétablit
    le webmail, {"partenaire-b.example": {"maintenance": false}} termine sa maintenance. Lu à chaque requête."""
    try:
        with open(os.path.join(WORK, 'overrides.json')) as f:
            return json.load(f)
    except (OSError, ValueError):
        return {}


def openssl(*args):
    subprocess.run(['openssl', *args], check=True, cwd=WORK, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


def make_certs():
    os.makedirs(WORK, exist_ok=True)
    if not os.path.exists(os.path.join(WORK, 'ca.pem')):
        openssl('req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-keyout', 'ca.key', '-out', 'ca.pem', '-days', '3650',
                '-subj', '/CN=ntwrkperf demonstration CA/O=ntwrkperf demonstration', '-addext', 'basicConstraints=critical,CA:TRUE',
                '-addext', 'keyUsage=critical,keyCertSign,cRLSign')
    for host, s in SITES.items():
        crt = os.path.join(WORK, f'{host}.pem')
        if os.path.exists(crt):
            continue
        openssl('req', '-newkey', 'rsa:2048', '-nodes', '-keyout', f'{host}.key', '-out', f'{host}.csr', '-subj', f'/CN={host}')
        ext = os.path.join(WORK, f'{host}.ext')
        with open(ext, 'w') as f:
            f.write(f'subjectAltName=DNS:{host}\nbasicConstraints=CA:FALSE\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\n')
        openssl('x509', '-req', '-in', f'{host}.csr', '-CA', 'ca.pem', '-CAkey', 'ca.key', '-CAcreateserial', '-out', f'{host}.pem',
                '-days', '12' if s.get('short_cert') else '365', '-sha256', '-extfile', ext)


def favicon(color, letter):
    from PIL import Image, ImageDraw, ImageFont
    im = Image.new('RGBA', (64, 64), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle((2, 2, 62, 62), radius=14, fill=color)
    try:
        font = ImageFont.truetype('DejaVuSans-Bold.ttf', 38)
    except OSError:
        font = ImageFont.load_default()
    d.text((32, 33), letter, fill='#0b0b0b', font=font, anchor='mm')
    out = io.BytesIO()
    im.save(out, 'PNG')
    return out.getvalue()


ICONS = {}


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = 'HTTP/1.1'

    def log_message(self, *a):
        pass

    def do_HEAD(self):
        self.do_GET(head=True)

    def do_GET(self, head=False):
        host = (self.headers.get('Host') or '').split(':')[0].lower()
        s = SITES.get(host)
        if s is not None:
            s = {**s, **overrides().get(host, {})}
        if s is None:
            self.send_error(404)
            return
        if self.path.startswith('/favicon'):
            body = ICONS.setdefault(host, favicon(s['color'], s['letter']))
            self.send_response(200)
            self.send_header('Content-Type', 'image/png')
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            if not head:
                self.wfile.write(body)
            return
        time.sleep(random.uniform(*s['ttfb']) / 1000)
        word = 'maintenance en cours' if s.get('maintenance') else 'bienvenue'
        page = f'<!doctype html><html lang="fr"><head><title>{host}</title><link rel="icon" href="/favicon.png"></head><body><h1>{host}</h1><p>{word}</p>'
        body = page.encode()
        body += b' ' * max(0, s['kib'] * 1024 - len(body)) + b'</body></html>'
        self.send_response(s.get('status', 200))
        self.send_header('Content-Type', 'text/html; charset=utf-8')
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        if head:
            return
        # Le corps part en quelques morceaux : une phase de téléchargement visible.
        step = max(1, len(body) // 4)
        for i in range(0, len(body), step):
            self.wfile.write(body[i:i + step])
            self.wfile.flush()
            time.sleep(random.uniform(2, 8) / 1000)


class Server(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True


def https():
    contexts = {}
    for host in SITES:
        c = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        c.minimum_version = ssl.TLSVersion.TLSv1_2
        c.load_cert_chain(os.path.join(WORK, f'{host}.pem'), os.path.join(WORK, f'{host}.key'))
        contexts[host] = c
    default = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    default.minimum_version = ssl.TLSVersion.TLSv1_2
    first = next(iter(SITES))
    default.load_cert_chain(os.path.join(WORK, f'{first}.pem'), os.path.join(WORK, f'{first}.key'))
    default.sni_callback = lambda sock, name, _: setattr(sock, 'context', contexts.get((name or '').lower(), default)) or None
    srv = Server(('127.0.0.1', HTTPS_PORT), Handler)
    srv.socket = default.wrap_socket(srv.socket, server_side=True, do_handshake_on_connect=False)
    srv.serve_forever()


def dns(s):
    while True:
        data, addr = s.recvfrom(512)
        try:
            tid, flags, qd = struct.unpack('>HHH', data[:6])
            i, labels = 12, []
            while data[i]:
                n = data[i]
                labels.append(data[i + 1:i + 1 + n].decode())
                i += n + 1
            qtype = struct.unpack('>H', data[i + 1:i + 3])[0]
            question = data[12:i + 5]
            name = '.'.join(labels).lower()
            ok = name.endswith('.example') or name == 'example'
            answers = b''
            if ok and qtype == 1:  # A
                answers = b'\xc0\x0c' + struct.pack('>HHIH', 1, 1, 60, 4) + socket.inet_aton('127.0.0.1')
            rcode = 0 if ok else 5
            head = struct.pack('>HHHHHH', tid, 0x8180 | rcode, 1, 1 if answers else 0, 0, 0)
            time.sleep(random.uniform(3, 14) / 1000)
            s.sendto(head + question + answers, addr)
        except (IndexError, struct.error, UnicodeDecodeError):
            continue


if __name__ == '__main__':
    make_certs()
    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    sock.bind(('127.0.0.1', DNS_PORT))  # port pris : arrêt immédiat
    threading.Thread(target=dns, args=(sock,), daemon=True).start()
    print(f'DNS 127.0.0.1:{DNS_PORT}, HTTPS 127.0.0.1:{HTTPS_PORT}, autorité {os.path.join(WORK, "ca.pem")}', flush=True)
    https()
