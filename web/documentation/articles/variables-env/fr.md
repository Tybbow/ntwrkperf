---
description: Consultez le rôle et la valeur par défaut de chaque variable du fichier .env, puis appliquez un changement.
tache: Modifier une variable du fichier .env
synonymes: [.env, environnement, configuration, changer le port, changer le mot de passe, openssl, docker compose up, WEB_PORT, CORS_ORIGIN]
verifie: 2.6.11
---

Le fichier `.env` contient les réglages lus au démarrage des services. Il se trouve dans le dossier de ntwrkperf. Les autres réglages se modifient dans l’administration, sans redémarrage.

## Variables obligatoires

Docker Compose refuse de démarrer si l’une de ces variables est vide.

| Variable | Rôle | Valeur attendue |
|---|---|---|
| `API_KEY` | Clé d’API de l’installation. Elle protège les écritures et sert à vos scripts d’administration. | Une longue valeur aléatoire |
| `ADMIN_PATH` | Adresse secrète de l’espace d’administration. | De 6 à 40 caractères parmi les minuscules, les chiffres, `-` et `_` |
| `ADMIN_PASSWORD` | Mot de passe de l’espace d’administration. | 12 caractères au moins |
| `POSTGRES_PASSWORD` | Mot de passe de la base, enregistré au premier démarrage. | Une longue valeur aléatoire |

> [!WARNING]
> Changer `POSTGRES_PASSWORD` dans le fichier `.env` ne change pas le mot de passe enregistré dans la base. Les services ne peuvent alors plus s’y connecter. Voir [Changer le mot de passe de la base](#changer-le-mot-de-passe-de-la-base).

## Clés et chiffrement

| Variable | Rôle | Sans valeur |
|---|---|---|
| `SECRETS_KEY` | Chiffre les identifiants, les mots de passe et les jetons enregistrés dans l’administration. 16 caractères au moins. | Aucun identifiant, connecteur ni mot de passe SMTP ne peut être enregistré. |
| `PASSWORD_PEPPER` | Active les comptes et protège l’empreinte de leurs mots de passe. 16 caractères au moins. | Les comptes et le mode Privé sont indisponibles. |

Conservez une copie de ces deux valeurs hors du serveur. Si vous perdez `SECRETS_KEY`, les secrets enregistrés doivent être ressaisis. Si vous changez `PASSWORD_PEPPER`, aucun mot de passe existant ne fonctionne et il faut renvoyer les invitations.

La commande suivante produit une valeur aléatoire.

```bash
openssl rand -hex 32
```

## Ports et adresses d’écoute

| Variable | Défaut | Rôle |
|---|---|---|
| `WEB_PORT` | `3000` | Port de l’interface. |
| `WEB_HOST` | `0.0.0.0` | Adresse d’écoute de l’interface. Indiquez `127.0.0.1` derrière un serveur HTTPS installé sur la même machine. |
| `API_PORT` | `8080` | Port de l’API. |
| `API_HOST` | `127.0.0.1` | Adresse d’écoute de l’API, limitée à la machine. Vos scripts passent par l’adresse de l’interface. |
| `CORS_ORIGIN` | `*` | Origine autorisée à appeler l’API directement depuis un navigateur. |
| `PUBLIC_URL` | `http://localhost:3000` | Adresse publique du site. Elle figure dans les liens des e-mails, les balises de référencement et `sitemap.xml`. Sans HTTPS, [les connexions ne sont acceptées qu’à cette adresse](../mode-site/fr.md#adresse-publique-et-referencement). |

## DNS et base de données

| Variable | Défaut | Rôle |
|---|---|---|
| `DNS_SERVER` | `cloudflare` | Serveur DNS des contrôles. Le choix fait dans l’administration l’emporte. Voir [Choisir le serveur DNS](../dns-serveur/fr.md). |
| `DB_MEMORY` | `1g` | Mémoire accordée à PostgreSQL. Voir [Stockage et ressources PostgreSQL](../base-donnees/fr.md). |

Les variables `HTTP_PROXY`, `HTTPS_PROXY` et `NO_PROXY` ne figurent pas dans le fichier `docker-compose.yml` fourni. Réglez plutôt le proxy dans l’administration. Voir [Configurer un proxy de sortie](../proxy-sortie/fr.md).

Les anciennes variables `SMTP_*` et `MAIL_TZ` ne sont plus utilisées. Leurs valeurs ont été copiées une seule fois dans l’administration lors de la mise à jour. Vous pouvez les retirer du fichier.

## Appliquer un changement

1. Modifiez le fichier `.env`.
2. Relancez les services concernés.

   ```bash
   docker compose up -d
   ```

3. Vérifiez leur état.

   ```bash
   docker compose ps --all
   ```

Docker Compose ne recrée que les services dont une variable a changé. Changer `ADMIN_PASSWORD` ou `API_KEY` ferme toutes les sessions de l’administration.

Si une variable obligatoire manque, la commande s’arrête et le message nomme la variable à définir.

## Changer le mot de passe de la base

1. Changez le mot de passe dans la base, en remplaçant `nouveau` par votre valeur.

   ```bash
   docker compose exec db psql -U monitoring -c "ALTER USER monitoring PASSWORD 'nouveau'"
   ```

2. Reportez la même valeur dans `POSTGRES_PASSWORD`.
3. Relancez les services avec `docker compose up -d`.

Une base créée avant la version 1.8.3 peut encore utiliser l’ancien mot de passe par défaut. Indiquez dans ce cas `POSTGRES_PASSWORD=monitoring`, puis suivez cette procédure pour en choisir un autre.

Le guide [INSTALL.md](https://github.com/Tybbow/ntwrkperf/blob/main/INSTALL.md#réglages-du-fichier-env) du dépôt reprend la liste complète des variables.
