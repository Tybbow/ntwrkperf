---
description: Placez un serveur HTTPS devant ntwrkperf pour l’ouvrir sur Internet sans exposer le mot de passe d’administration.
tache: Ouvrir le site sur Internet
synonymes: [https, nginx, caddy, certbot, let’s encrypt, reverse proxy, proxy inverse, x-forwarded-for, x-forwarded-proto, compression gzip, publier]
verifie: 2.6.11
---

ntwrkperf répond en HTTP. Sans serveur HTTPS devant lui, le mot de passe d’administration circule en clair sur le réseau.

L’exemple utilise nginx sur Debian ou Ubuntu, installé sur la même machine que ntwrkperf. Remplacez `supervision.example` par votre nom de domaine.

## Avant de commencer

- Le nom de domaine pointe vers le serveur.
- Les ports 80 et 443 sont ouverts.
- Le site répond déjà à l’adresse `http://localhost:3000`.

## Écouter sur la machine seulement

Ajoutez ces deux lignes au fichier `.env`. Le site ne répond alors plus directement sur le port 3000 depuis l’extérieur.

```bash titre=".env"
WEB_HOST=127.0.0.1
PUBLIC_URL=https://supervision.example
```

Relancez ensuite les services.

```bash
docker compose up -d
```

L’API et la base n’écoutent déjà que sur la machine.

## Configurer nginx

1. Installez nginx.

   ```bash
   sudo apt install nginx
   ```

2. Créez le fichier `/etc/nginx/sites-available/ntwrkperf`.

   ```text titre="/etc/nginx/sites-available/ntwrkperf"
   server {
       listen 80;
       server_name supervision.example;

       location / {
           proxy_pass http://127.0.0.1:3000;
           proxy_set_header Host $host;
           proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
           proxy_set_header X-Forwarded-Proto $scheme;
       }
   }
   ```

3. Activez ce fichier, puis vérifiez la configuration.

   ```bash
   sudo ln -s /etc/nginx/sites-available/ntwrkperf /etc/nginx/sites-enabled/
   sudo nginx -t && sudo systemctl reload nginx
   ```

Conservez les trois lignes `proxy_set_header`.

| En-tête | Rôle |
|---|---|
| `Host` | Il transmet le nom demandé par le visiteur. ntwrkperf ne l’utilise que si `PUBLIC_URL` est vide. |
| `X-Forwarded-For` | Il donne l’adresse du visiteur à la limite d’essais de mot de passe. Sans lui, tous les visiteurs partagent la même limite. |
| `X-Forwarded-Proto` | Il réserve le cookie de session aux connexions HTTPS. |

## Obtenir le certificat

Certbot obtient un certificat Let’s Encrypt, l’ajoute à la configuration et redirige HTTP vers HTTPS.

```bash
sudo apt install certbot python3-certbot-nginx
sudo certbot --nginx -d supervision.example --redirect
sudo certbot renew --dry-run
```

La dernière commande vérifie que le renouvellement automatique fonctionne.

Pour utiliser un certificat de votre organisation, ajoutez les directives `listen 443 ssl`, `ssl_certificate` et `ssl_certificate_key`. Le guide [INSTALL.md](https://github.com/Tybbow/ntwrkperf/blob/main/INSTALL.md#5-mettre-en-ligne-facultatif) donne cette configuration complète.

### Avec Caddy

Caddy obtient le certificat sans autre réglage.

```text titre="Caddyfile"
supervision.example {
    encode zstd gzip
    reverse_proxy 127.0.0.1:3000
}
```

## Compresser les réponses

L’interface ne compresse pas ses réponses. Avec nginx, ajoutez ces lignes dans le bloc `server`.

```text
gzip on;
gzip_vary on;
gzip_types text/css application/javascript application/json application/xml image/svg+xml;
```

## Vérifier les en-têtes et le cookie de session

1. Ouvrez `https://supervision.example` dans un navigateur. Aucun avertissement de certificat ne doit apparaître.
2. Vérifiez les en-têtes de sécurité envoyés par l’interface.

   ```bash
   curl -sI https://supervision.example/fr | grep -iE "x-frame-options|x-content-type-options|referrer-policy"
   ```

3. Connectez-vous à l’administration. Dans les outils de développement du navigateur, le cookie de session doit porter la mention « Secure ».
4. Depuis un autre poste, vérifiez que `http://supervision.example:3000` ne répond plus.

Si l’administration refuse la connexion avec « Le service est momentanément indisponible », vérifiez que l’adresse ouverte commence par `https://`. [Adresse publique et référencement](../mode-site/fr.md#adresse-publique-et-referencement) explique ce refus.

Choisissez ensuite ce que voient les visiteurs avec [Choisir le mode du site](../mode-site/fr.md).
