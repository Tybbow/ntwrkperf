# Installation

[Français](#français) · [English](#english)

## Français

Une installation prend cinq minutes. Il faut une machine Linux avec Docker et Docker Compose.

Ce guide va de l'installation à la mise en ligne. Chaque variable du fichier `.env` est décrite dans [Réglages du fichier .env](#réglages-du-fichier-env), et l'espace d'administration dans [ADMIN.md](ADMIN.md).

### 1. Récupérer le code

```sh
git clone https://github.com/Tybbow/ntwrkperf.git
cd ntwrkperf
```

### 2. Créer le fichier de configuration

Cette commande crée le fichier `.env` avec des valeurs aléatoires :

```sh
cat > .env <<EOF
API_KEY=$(openssl rand -hex 24)
ADMIN_PATH=gestion-$(openssl rand -hex 4)
ADMIN_PASSWORD=$(openssl rand -hex 12)
SECRETS_KEY=$(openssl rand -hex 32)
POSTGRES_PASSWORD=$(openssl rand -hex 16)
EOF
cat .env
```

Notez `ADMIN_PATH` et `ADMIN_PASSWORD`, ils servent à entrer dans l'administration. Gardez une copie du fichier `.env` en lieu sûr, car `SECRETS_KEY` est indispensable pour relire les identifiants enregistrés.

`POSTGRES_PASSWORD` est fixé au premier démarrage. Le changer ensuite dans `.env` ne change pas le mot de passe de la base.

### 3. Démarrer

```sh
docker compose up -d --build
```

La première construction prend quelques minutes. Le site répond ensuite sur <http://localhost:3000> (ou sur `http://<adresse-du-serveur>:3000`).

### 4. Ajouter une première URL

Ouvrez `http://localhost:3000/<ADMIN_PATH>`, saisissez `ADMIN_PASSWORD`, puis **Ajouter une URL**. Les premières mesures arrivent dans la minute.

C'est tout pour un usage interne.

### 5. Mettre en ligne (facultatif)

Sur Internet, placez un serveur HTTPS devant le site, pour que le mot de passe ne circule jamais en clair. L'exemple utilise nginx sur Debian ou Ubuntu, avec le nom `monitoring.exemple.com` à remplacer par le vôtre.

**nginx.** Installez-le, puis créez le fichier `/etc/nginx/sites-available/ntwrkperf` :

```sh
sudo apt install nginx
```

```nginx
server {
    listen 80;
    server_name monitoring.exemple.com;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

Activez-le et vérifiez la configuration :

```sh
sudo ln -s /etc/nginx/sites-available/ntwrkperf /etc/nginx/sites-enabled/
sudo nginx -t && sudo systemctl reload nginx
```

**Certificat Let's Encrypt (gratuit).** Le nom doit déjà pointer vers le serveur, et les ports 80 et 443 doivent être ouverts. Certbot obtient le certificat, ajoute le HTTPS au fichier ci-dessus et redirige le HTTP vers le HTTPS :

```sh
sudo apt install certbot python3-certbot-nginx
sudo certbot --nginx -d monitoring.exemple.com --redirect
sudo certbot renew --dry-run   # vérifie le renouvellement automatique (tous les 90 jours)
```

**Certificat de votre organisme.** Si le certificat vient de votre organisme (autorité interne, certificat acheté), remplacez le contenu du fichier par ceci, avec les chemins de vos fichiers, puis rechargez nginx :

```nginx
server {
    listen 80;
    server_name monitoring.exemple.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    server_name monitoring.exemple.com;
    ssl_certificate     /etc/ssl/ntwrkperf/fullchain.pem;   # certificat suivi des certificats intermédiaires
    ssl_certificate_key /etc/ssl/ntwrkperf/privkey.pem;     # clé privée

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**Puis**, dans les deux cas, ajoutez ces deux lignes dans `.env` et relancez avec `docker compose up -d` :

```sh
WEB_HOST=127.0.0.1
PUBLIC_URL=https://monitoring.exemple.com
```

Les trois lignes `proxy_set_header` comptent. `X-Forwarded-Proto` rend le cookie de session `Secure`. `X-Forwarded-For` donne la vraie adresse du visiteur à la limite d'essais de mot de passe : seule sa dernière valeur compte, et seulement quand la connexion vient d'une adresse locale ou privée, donc un visiteur qui écrit lui-même cet en-tête ne change pas d'adresse. `Host` permet le contrôle de l'origine des écritures. `WEB_HOST=127.0.0.1` fait écouter l'interface sur la machine seulement. L'API et la base n'écoutent déjà que la machine.

L'interface ne compresse pas elle-même ses réponses. Pour que nginx le fasse, ajoutez dans le bloc `server` :

```nginx
gzip on;
gzip_vary on;
gzip_types text/css application/javascript application/json application/xml image/svg+xml;
```

Avec Caddy à la place de nginx, `encode zstd gzip` et `reverse_proxy 127.0.0.1:3000` suffisent, et le certificat est obtenu tout seul.

### 6. Alertes par mail (facultatif)

Le plus simple : renseignez la boîte d'envoi dans l'administration, **Paramètres > Notifications > Envoi des mails** (le mot de passe y est chiffré, et un bouton envoie un mail de test). Sinon, dans `.env`. Exemple avec OVH :

```sh
SMTP_HOST=ssl0.ovh.net
SMTP_PORT=465
SMTP_USER=notification@exemple.com
SMTP_PASSWORD=mot-de-passe-de-la-boite
```

Si vous passez par `.env`, relancez avec `docker compose up -d`, puis envoyez un mail de test depuis la même page de l'administration.

L'abonnement aux alertes, les connecteurs (Slack, Teams, webhook…) et les autres réglages sont décrits dans [ADMIN.md](ADMIN.md).

### Mettre à jour

```sh
git pull
docker compose up -d --build
```

Les données sont conservées. Les nouveautés de chaque version sont dans le [CHANGELOG](CHANGELOG.md).

À partir de la 1.8.3, `POSTGRES_PASSWORD` est obligatoire dans `.env` : Docker Compose refuse de démarrer sans lui. Si votre base a été créée avec l'ancien mot de passe par défaut, ajoutez simplement `POSTGRES_PASSWORD=monitoring` à `.env` : rien d'autre ne change. Pour en choisir un meilleur ensuite : `docker compose exec db psql -U monitoring -c "ALTER USER monitoring PASSWORD 'nouveau'"`, puis le même dans `.env` et `docker compose up -d`.

À la mise à jour vers la 1.8, la table des mesures est convertie en table partitionnée par jour. C'est automatique, en une seule transaction (en cas d'échec, rien ne change), et prend de quelques secondes à quelques minutes selon le volume : les nouvelles mesures attendent la fin. Prévoyez de la place libre pour le double de la table des mesures le temps de la copie, et faites une sauvegarde avant (section suivante).

### Sauvegarder

Gardez le fichier `.env` et une copie de la base :

```sh
docker compose exec -T db pg_dump -U monitoring monitoring | gzip > sauvegarde-$(date +%F).sql.gz
```

### Journaux

Les services écrivent aussi leurs journaux dans des fichiers (volume Docker `logs`, dossier `/var/log/ntwrkperf` dans les conteneurs `api` et `checker`). Niveau, fichiers, rotation et espace libre minimum se règlent dans **Paramètres > Système > Journaux**, qui propose aussi une archive anonymisée à joindre à une demande de support. Sans configuration, le niveau est « Info » et un fichier tourne à 10 Mo, 5 fichiers gardés. Pour lire les fichiers à la main : `docker compose exec api ls /var/log/ntwrkperf` n'est pas possible (l'image n'a pas de shell), utilisez l'archive de l'administration ou `docker run --rm -v <projet>_logs:/l alpine cat /l/ntwrkperf.log`.

### Réglages du fichier .env

| Variable | Défaut | Rôle |
|---|---|---|
| `API_KEY` | *(obligatoire)* | Clé partagée entre l'interface et l'API, jamais envoyée au navigateur. Elle sert aussi aux scripts (en-tête `X-API-Key`). |
| `ADMIN_PATH` | *(obligatoire)* | Adresse secrète de l'espace d'administration (`/<ADMIN_PATH>`) : 6 à 40 caractères, minuscules, chiffres, `-` et `_`. |
| `ADMIN_PASSWORD` | *(obligatoire)* | Mot de passe de l'espace d'administration : 12 caractères au moins. |
| `POSTGRES_PASSWORD` | *(obligatoire)* | Mot de passe de la base, fixé au premier démarrage. Une base créée avant la 1.8.3 avec l'ancien mot de passe par défaut : `POSTGRES_PASSWORD=monitoring`. |
| `SECRETS_KEY` | *(vide)* | Chiffre les identifiants, les mots de passe et les jetons enregistrés dans l'administration : 16 caractères au moins (`openssl rand -base64 32`). Facultative tant que rien de tel n'est enregistré. À sauvegarder avec le `.env` : sans elle, ces valeurs sont illisibles. |
| `PASSWORD_PEPPER` | *(vide)* | Active les comptes (Paramètres > Système > Comptes). Mêlé à chaque mot de passe avant son empreinte : 16 caractères au moins (`openssl rand -base64 32`). Sans lui, les comptes sont désactivés. À sauvegarder avec le `.env` : le changer rend tous les mots de passe des comptes inutilisables (il faut alors renvoyer les invitations). |
| `WEB_PORT` | `3000` | Port de l'interface. |
| `WEB_HOST` | `0.0.0.0` | Adresse d'écoute de l'interface. `127.0.0.1` derrière un serveur HTTPS placé sur la même machine. |
| `API_PORT` | `8080` | Port de l'API. |
| `API_HOST` | `127.0.0.1` | Adresse d'écoute de l'API : la machine seulement par défaut. |
| `DNS_SERVER` | `cloudflare` | `cloudflare`, `google`, `systeme` (le DNS de la machine, pour les noms internes) ou une adresse IP (`10.0.0.53`). Une liste séparée par des virgules ajoute jusqu'à deux serveurs de secours (`systeme,cloudflare`), qui ne servent que si le principal ne répond pas. Réglable aussi dans l'administration. |
| `DB_MEMORY` | `1g` | Mémoire de PostgreSQL : ses réglages s'adaptent tout seuls (voir ci-dessous). |
| `CORS_ORIGIN` | `*` | Origine autorisée à appeler l'API directement. |
| `SMTP_HOST` | *(vide)* | Serveur d'envoi des alertes par mail (OVH : `ssl0.ovh.net`). Vide : aucun mail. Les réglages `SMTP_*`, `PUBLIC_URL` et `MAIL_TZ` servent tant que rien n'est enregistré dans l'administration. |
| `SMTP_PORT` | `465` | `465` (SSL dès la connexion) ou `587` (STARTTLS). |
| `SMTP_USER`, `SMTP_PASSWORD` | *(vides)* | Identifiants de la boîte d'envoi. |
| `SMTP_FROM` | `SMTP_USER` | Expéditeur, par exemple `ntwrkperf <notification@exemple.com>`. |
| `PUBLIC_URL` | `http://localhost:3000` | Adresse du site : liens des mails, balises de référencement, `sitemap.xml`. |
| `MAIL_TZ` | `Europe/Paris` | Fuseau horaire des heures écrites dans les mails. |

Après un changement du `.env`, relancez avec `docker compose up -d`.

### Mémoire de PostgreSQL

PostgreSQL ne tient pas compte de la mémoire accordée à son conteneur : sans réglage, il garde ses valeurs par défaut (128 Mo de cache), même sur une grosse machine. Le script [`db/tune.sh`](db/tune.sh) lit la mémoire du conteneur au démarrage et en déduit les réglages. Pour la changer, modifiez `DB_MEMORY` dans `.env` (`512m`, `1g`, `2g`, `4g`…), puis relancez la base avec `docker compose up -d db`.

| Paramètre | Valeur | Rôle |
|---|---|---|
| `shared_buffers` | 25 % de la mémoire | Cache propre à PostgreSQL. |
| `effective_cache_size` | 70 % de la mémoire | Estimation du cache total (système compris), utilisée pour choisir les plans de requête. |
| `work_mem` | 40 % de la mémoire ÷ 40 connexions (4 à 64 Mo) | Mémoire par tri ou agrégat : les calculs de p95 et des séries trient beaucoup de lignes. |
| `maintenance_work_mem` | 1/16 de la mémoire (32 à 512 Mo) | Nettoyage (`VACUUM`) et création d'index. |
| `max_connections` | 40 | API et checker, avec de la marge. |
| `random_page_cost`, `effective_io_concurrency` | 1.1, 200 | Adaptés à un disque SSD. |
| `wal_compression` | `on` | Journal de transactions plus compact. |

Les valeurs retenues s'affichent avec `docker compose logs db | grep tune.sh` (une ligne de la forme `tune.sh : 1024 Mo -> shared_buffers=256MB …`). Augmentez la mémoire si les pages sur 7 ou 30 jours deviennent lentes avec beaucoup d'URL.

---

## English

Installing takes five minutes. You need a Linux machine with Docker and Docker Compose.

This guide goes from installation to going online. Every variable of the `.env` file is described in [.env settings](#env-settings), and the administration area in [ADMIN.md](ADMIN.md#english).

### 1. Get the code

```sh
git clone https://github.com/Tybbow/ntwrkperf.git
cd ntwrkperf
```

### 2. Create the configuration file

This command creates the `.env` file with random values:

```sh
cat > .env <<EOF
API_KEY=$(openssl rand -hex 24)
ADMIN_PATH=admin-$(openssl rand -hex 4)
ADMIN_PASSWORD=$(openssl rand -hex 12)
SECRETS_KEY=$(openssl rand -hex 32)
POSTGRES_PASSWORD=$(openssl rand -hex 16)
EOF
cat .env
```

Write down `ADMIN_PATH` and `ADMIN_PASSWORD`: you need them to enter the administration area. Keep a copy of the `.env` file somewhere safe, because `SECRETS_KEY` is required to read back saved credentials.

`POSTGRES_PASSWORD` is set on first start. Changing it later in `.env` does not change the database password.

### 3. Start

```sh
docker compose up -d --build
```

The first build takes a few minutes. The site then answers on <http://localhost:3000> (or `http://<server-address>:3000`).

### 4. Add a first URL

Open `http://localhost:3000/<ADMIN_PATH>`, enter `ADMIN_PASSWORD`, then click **Ajouter une URL** (Add a URL). The first measurements arrive within a minute.

That's all for internal use.

### 5. Go online (optional)

On the Internet, put an HTTPS server in front of the site so the password never travels in clear text. The example uses nginx on Debian or Ubuntu, with `monitoring.example.com` to replace with your own name.

**nginx.** Install it, then create the file `/etc/nginx/sites-available/ntwrkperf`:

```sh
sudo apt install nginx
```

```nginx
server {
    listen 80;
    server_name monitoring.example.com;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

Enable it and check the configuration:

```sh
sudo ln -s /etc/nginx/sites-available/ntwrkperf /etc/nginx/sites-enabled/
sudo nginx -t && sudo systemctl reload nginx
```

**Let's Encrypt certificate (free).** The name must already point to the server, and ports 80 and 443 must be open. Certbot gets the certificate, adds HTTPS to the file above and redirects HTTP to HTTPS:

```sh
sudo apt install certbot python3-certbot-nginx
sudo certbot --nginx -d monitoring.example.com --redirect
sudo certbot renew --dry-run   # checks automatic renewal (every 90 days)
```

**Your organization's certificate.** If the certificate comes from your organization (internal authority, purchased certificate), replace the file's content with this, using the paths of your files, then reload nginx:

```nginx
server {
    listen 80;
    server_name monitoring.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    server_name monitoring.example.com;
    ssl_certificate     /etc/ssl/ntwrkperf/fullchain.pem;   # certificate followed by intermediate certificates
    ssl_certificate_key /etc/ssl/ntwrkperf/privkey.pem;     # private key

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**Then**, in both cases, add these two lines to `.env` and restart with `docker compose up -d`:

```sh
WEB_HOST=127.0.0.1
PUBLIC_URL=https://monitoring.example.com
```

The three `proxy_set_header` lines matter. `X-Forwarded-Proto` makes the session cookie `Secure`. `X-Forwarded-For` gives the visitor's real address to the password attempt limit: only its last value counts, and only when the connection comes from a local or private address, so a visitor who writes this header themselves does not change address. `Host` allows the origin check on writes. `WEB_HOST=127.0.0.1` makes the interface listen on the machine only. The API and the database already listen on the machine only.

The interface does not compress its own responses. To let nginx do it, add to the `server` block:

```nginx
gzip on;
gzip_vary on;
gzip_types text/css application/javascript application/json application/xml image/svg+xml;
```

With Caddy instead of nginx, `encode zstd gzip` and `reverse_proxy 127.0.0.1:3000` are enough, and the certificate is obtained automatically.

### 6. Email alerts (optional)

The easiest way: enter the sending mailbox in the administration area, **Paramètres > Notifications > Envoi des mails** (the password is encrypted there, and a button sends a test email). Otherwise, in `.env`. Example with OVH:

```sh
SMTP_HOST=ssl0.ovh.net
SMTP_PORT=465
SMTP_USER=notification@example.com
SMTP_PASSWORD=mailbox-password
```

If you use `.env`, restart with `docker compose up -d`, then send a test email from the same administration page (Settings > Notifications > Sending emails).

Alert subscriptions, connectors (Slack, Teams, webhook…) and the other settings are described in [ADMIN.md](ADMIN.md#english).

### Updating

```sh
git pull
docker compose up -d --build
```

Your data is kept. What's new in each version is in the [CHANGELOG](CHANGELOG.md).

From 1.8.3, `POSTGRES_PASSWORD` is required in `.env`: Docker Compose refuses to start without it. If your database was created with the old default password, just add `POSTGRES_PASSWORD=monitoring` to `.env`: nothing else changes. To pick a better one afterwards: `docker compose exec db psql -U monitoring -c "ALTER USER monitoring PASSWORD 'new'"`, then the same in `.env` and `docker compose up -d`.

When updating to 1.8, the measurements table is converted into a table partitioned by day. This is automatic and done in a single transaction (nothing changes if it fails). It takes from a few seconds to a few minutes depending on the volume, and new measurements wait until it ends. Leave free disk space for twice the size of the measurements table while it is copied, and take a backup first (next section).

### Backing up

Keep the `.env` file and a copy of the database:

```sh
docker compose exec -T db pg_dump -U monitoring monitoring | gzip > backup-$(date +%F).sql.gz
```

### Logs

The services also write their logs to files (Docker volume `logs`, folder `/var/log/ntwrkperf` in the `api` and `checker` containers). Level, files, rotation and minimum free space are set in **Paramètres > Système > Journaux**, which also offers an anonymized archive to attach to a support request. By default the level is "Info" and a file rotates at 10 MB, keeping 5 files. To read the files by hand: `docker compose exec api ls /var/log/ntwrkperf` does not work (the image has no shell), so use the administration archive or `docker run --rm -v <project>_logs:/l alpine cat /l/ntwrkperf.log`.

### .env settings

| Variable | Default | Purpose |
|---|---|---|
| `API_KEY` | *(required)* | Key shared between the interface and the API, never sent to the browser. Scripts also use it (`X-API-Key` header). |
| `ADMIN_PATH` | *(required)* | Secret address of the administration area (`/<ADMIN_PATH>`): 6 to 40 characters, lowercase letters, digits, `-` and `_`. |
| `ADMIN_PASSWORD` | *(required)* | Administration password: at least 12 characters. |
| `POSTGRES_PASSWORD` | *(required)* | Database password, set on the database's first start. A database created before 1.8.3 with the old default password: `POSTGRES_PASSWORD=monitoring`. |
| `SECRETS_KEY` | *(empty)* | Encrypts the credentials, passwords and tokens saved in the administration area: at least 16 characters (`openssl rand -base64 32`). Optional until such a value is saved. Back it up with the `.env`: without it, those values are unreadable. |
| `PASSWORD_PEPPER` | *(empty)* | Enables accounts (Settings > System and security > Accounts). Mixed into every password before it is fingerprinted: at least 16 characters (`openssl rand -base64 32`). Without it, accounts are disabled. Back it up with the `.env`: changing it makes all account passwords unusable (invitations must then be sent again). |
| `WEB_PORT` | `3000` | Interface port. |
| `WEB_HOST` | `0.0.0.0` | Interface listen address. `127.0.0.1` behind an HTTPS server on the same machine. |
| `API_PORT` | `8080` | API port. |
| `API_HOST` | `127.0.0.1` | API listen address: this machine only by default. |
| `DNS_SERVER` | `cloudflare` | `cloudflare`, `google`, `systeme` (the host's resolver, for internal names) or an IP address (`10.0.0.53`). A comma-separated list adds up to two fallback servers (`systeme,cloudflare`), only used when the primary does not answer. Also adjustable in the administration area. |
| `DB_MEMORY` | `1g` | PostgreSQL memory: its settings adapt automatically (see below). |
| `CORS_ORIGIN` | `*` | Origin allowed to call the API directly. |
| `SMTP_HOST` | *(empty)* | Mail server for email alerts (OVH: `ssl0.ovh.net`). Empty: no email is sent. The `SMTP_*`, `PUBLIC_URL` and `MAIL_TZ` settings apply as long as nothing is saved in the administration area. |
| `SMTP_PORT` | `465` | `465` (TLS from the start) or `587` (STARTTLS). |
| `SMTP_USER`, `SMTP_PASSWORD` | *(empty)* | Credentials of the sending mailbox. |
| `SMTP_FROM` | `SMTP_USER` | Sender, for example `ntwrkperf <notification@example.com>`. |
| `PUBLIC_URL` | `http://localhost:3000` | Site address: links in emails, search-engine tags, `sitemap.xml`. |
| `MAIL_TZ` | `Europe/Paris` | Time zone of the times written in emails. |

After changing `.env`, restart with `docker compose up -d`.

### PostgreSQL memory

PostgreSQL ignores the memory given to its container: left alone, it keeps its defaults (128 MB of cache), even on a large machine. The [`db/tune.sh`](db/tune.sh) script reads the container's memory at startup and derives the settings from it. To change it, set `DB_MEMORY` in `.env` (`512m`, `1g`, `2g`, `4g`…), then restart the database with `docker compose up -d db`.

| Parameter | Value | Purpose |
|---|---|---|
| `shared_buffers` | 25 % of memory | PostgreSQL's own cache. |
| `effective_cache_size` | 70 % of memory | Estimate of total cache (OS included), used to choose query plans. |
| `work_mem` | 40 % of memory ÷ 40 connections (4 to 64 MB) | Memory per sort or aggregate: p95 and series computations sort many rows. |
| `maintenance_work_mem` | 1/16 of memory (32 to 512 MB) | Cleanup (`VACUUM`) and index creation. |
| `max_connections` | 40 | API and checker, with headroom. |
| `random_page_cost`, `effective_io_concurrency` | 1.1, 200 | Suited to SSD storage. |
| `wal_compression` | `on` | More compact transaction log. |

The values in use show with `docker compose logs db | grep tune.sh` (a line like `tune.sh : 1024 Mo -> shared_buffers=256MB …`). Increase the memory if the 7- or 30-day pages get slow with many URLs.
