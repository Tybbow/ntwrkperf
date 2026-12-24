#!/usr/bin/env python3
"""Données de démonstration des captures : groupes et URL créés par l'API, puis 24 h d'historique écrites en SQL.

Usage : demo-data.py <adresse de l'API> <fichier SQL à écrire>   (clé d'API dans la variable API_KEY)

Les sites sont ceux de demo-site.py (noms .example, servis en local). L'historique imite leur comportement, une mesure toutes
les 5 minutes sur 24 h : le checker prend ensuite le relais, une mesure par minute. À lancer sur une base de TEST vide.
"""
import json
import os
import random
import sys
import urllib.error
import urllib.parse
import urllib.request

API, OUT = sys.argv[1].rstrip('/'), sys.argv[2]
KEY = os.environ['API_KEY']
random.seed(20261219)  # mêmes courbes d'une génération à l'autre


def call(method, path, body=None):
    req = urllib.request.Request(f'{API}/api/{path}', method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={'X-API-Key': KEY, 'Content-Type': 'application/json'})
    try:
        with urllib.request.urlopen(req) as r:
            raw = r.read()
            return json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        sys.exit(f'{method} {path} : {e.code} {e.read().decode(errors="replace")}')


# Groupes : (nom, parent). « Sites vitrines » contient « Contenus ».
GROUPS = [('Boutique en ligne', None), ('Outils internes', None), ('Sites vitrines', None), ('Contenus', 'Sites vitrines'), ('Partenaires', None)]
# URL : (adresse, nom, groupe, réglages). Le comportement de chaque site est dans demo-site.py.
URLS = [
    ('https://boutique.example/', 'Accueil', 'Boutique en ligne', {}),
    ('https://boutique.example/panier', 'Panier', 'Boutique en ligne', {}),
    ('https://boutique.example/api/sante', 'API', 'Boutique en ligne', {}),
    ('https://paiement.example/', 'Accueil', 'Boutique en ligne', {}),
    ('https://intranet.example/', 'Accueil', 'Outils internes', {}),
    ('https://wiki.example/', 'Accueil', 'Outils internes', {'max_total_ms': 900, 'alert_slow': True}),
    ('https://messagerie.example/', 'Webmail', 'Outils internes', {}),
    ('https://vitrine.example/', 'Accueil', 'Sites vitrines', {}),
    ('https://vitrine.example/contact', 'Contact', 'Sites vitrines', {}),
    ('https://blog.example/', 'Accueil', 'Contenus', {}),
    ('https://docs.example/', 'Accueil', 'Contenus', {}),
    ('https://partenaire-a.example/', 'Accueil', 'Partenaires', {}),
    ('https://partenaire-b.example/', 'Accueil', 'Partenaires', {'maintenance_word': 'maintenance'}),
    ('https://statut.example/', 'Accueil', None, {}),
]
# Profil des mesures passées, par hôte : temps avant la réponse (ms) et échecs. Le webmail tombe 40 minutes avant la fin.
PROFILE = {
    'boutique.example': (70, 160), 'paiement.example': (90, 210), 'intranet.example': (40, 110), 'wiki.example': (1150, 1500),
    'messagerie.example': (30, 80), 'vitrine.example': (60, 140), 'blog.example': (110, 260), 'docs.example': (50, 120),
    'partenaire-a.example': (140, 300), 'partenaire-b.example': (80, 180), 'statut.example': (30, 70),
}

ids = {}
for name, parent in GROUPS:
    g = call('POST', 'groups', {'name': name, 'parent_id': ids.get(parent)})
    ids[name] = g['id']
# Les groupes alertent : panne et lenteur, un domaine suffit.
for name in ids:
    call('PUT', f'groups/{ids[name]}/alerts', {'down': True, 'slow': True})

monitors = []
for url, name, group, extra in URLS:
    body = {'url': url, 'name': name, 'interval_seconds': 60, 'timeout_seconds': 10, 'enabled': True, 'follow_redirects': True,
            'browser_headers': True, 'alert_enabled': True, 'failure_threshold': 3, 'group_ids': [ids[group]] if group else []}
    body['is_home'] = urllib.parse.urlsplit(url).path == '/'  # l'accueil de chaque domaine : sa disponibilité est celle du site
    body.update(extra)
    m = call('POST', 'monitors', body)
    monitors.append((m['id'], url))

# Dépendance : la boutique en ligne dépend des outils internes (comptes clients).
call('POST', 'groups/dependencies', {'group_id': ids['Boutique en ligne'], 'depends_on': ids['Outils internes'], 'label': 'comptes clients'})

# Historique : 24 h, une mesure toutes les 5 minutes, jusqu'à 2 minutes avant maintenant. Les identifiants de l'API sont
# chiffrés : la requête retrouve chaque URL par son adresse.
rows = []
for _, url in monitors:
    host = url.split('/')[2]
    lo, hi = PROFILE[host]
    for k in range(288, 0, -1):
        minutes = k * 5 + 2
        dns, connect, tls = random.uniform(4, 15), random.uniform(0.2, 0.6), random.uniform(3, 9)
        ttfb = random.uniform(lo, hi) * (1.35 if 160 < k < 190 else 1)  # un pic l'après-midi
        download = random.uniform(6, 24)
        total = dns + connect + tls + ttfb + download
        ok, code, err = 'true', 200, ''
        if host == 'messagerie.example' and minutes <= 40:
            ok, code, err = 'false', 503, 'statut 503'
        if host == 'partenaire-a.example' and k in (100, 101):  # une courte panne la nuit
            ok, code, err = 'false', 0, 'timeout'
            total = 10000
        maint = 'true' if host == 'partenaire-b.example' else 'false'
        rows.append(f"((SELECT id FROM monitors WHERE url = '{url}'), now() - interval '{minutes} minutes', {ok}, {code}, '{err}', "
                    f"{dns:.2f}, {connect:.2f}, {tls:.2f}, {ttfb:.2f}, {download:.2f}, {total:.2f}, 48000, {maint})")
with open(OUT, 'w') as f:
    f.write('BEGIN;\n')
    # Une base neuve n'a pas de partition pour les jours passés : celles que l'historique fictif (24 h) touche.
    f.write("DO $$ BEGIN FOR i IN 1..2 LOOP EXECUTE format('CREATE TABLE IF NOT EXISTS %I PARTITION OF checks FOR VALUES FROM (%L) TO (%L)', "
            "'checks_' || to_char((now() AT TIME ZONE 'UTC')::date - i, 'YYYYMMDD'), "
            "((now() AT TIME ZONE 'UTC')::date - i)::text || ' 00:00+00', ((now() AT TIME ZONE 'UTC')::date - i + 1)::text || ' 00:00+00'); "
            "END LOOP; END $$;\n")
    for i in range(0, len(rows), 500):
        f.write('INSERT INTO checks (monitor_id, checked_at, success, status_code, error, dns_ms, connect_ms, tls_ms, ttfb_ms, '
                'download_ms, total_ms, size_bytes, maintenance) VALUES\n' + ',\n'.join(rows[i:i + 500]) + ';\n')
    f.write("UPDATE domains SET expiry_checked_at = now();\nCOMMIT;\n")
print(f'{len(ids)} groupes, {len(monitors)} URL, {len(rows)} mesures passées → {OUT}')
