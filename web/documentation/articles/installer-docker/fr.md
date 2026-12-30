---
description: Récupérez le code, créez le fichier de configuration, démarrez les services et ouvrez l’administration.
tache: Installer ntwrkperf sur un serveur
synonymes: [docker, installation, install.sh, install.ps1, démarrer, déployer, ouvrir depuis un autre poste, réseau local, adresse IP du serveur]
verifie: 2.6.11
---

Installez ntwrkperf sur votre serveur avec Docker Compose. Cette page va du téléchargement du code à l’ouverture de l’administration.

## Avant de commencer

- Docker et Docker Compose sont installés. Sous Windows et macOS, Docker Desktop fournit les deux.
- Git est installé.
- Le port 3000 est libre sur la machine.

[Prérequis](../prerequis/fr.md) précise la mémoire, l’espace disque et les accès réseau à prévoir.

## Récupérer le code

```bash
git clone https://github.com/Tybbow/ntwrkperf.git
cd ntwrkperf
```

## Créer la configuration

Le script d’installation demande le mode du site et son adresse publique. Si d’autres postes doivent ouvrir le site, indiquez l’adresse du serveur, par exemple `http://192.168.1.20:3000`. Le script crée ensuite le fichier `.env` avec des clés aléatoires, puis propose de démarrer les services.

```bash onglet="Linux et macOS"
./install.sh
```

```powershell onglet="Windows (PowerShell)"
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

À la fin, le script affiche l’adresse de l’administration. Il affiche aussi le mot de passe s’il l’a choisi au hasard. Notez ces deux informations.

> [!WARNING]
> Conservez une copie du fichier `.env` hors du serveur. Sans `SECRETS_KEY` et `PASSWORD_PEPPER`, les identifiants enregistrés et les mots de passe des comptes ne peuvent pas être récupérés.

### Créer le fichier à la main

Si vous préférez ne pas utiliser le script, copiez le modèle et limitez ses droits de lecture.

```bash
cp .env.example .env
chmod 600 .env
```

Renseignez au moins `API_KEY`, `ADMIN_PATH`, `ADMIN_PASSWORD` et `POSTGRES_PASSWORD`. Docker Compose refuse de démarrer sans ces variables. Ajoutez `SECRETS_KEY` pour chiffrer les identifiants et `PASSWORD_PEPPER` pour utiliser les comptes.

La commande `openssl rand -hex 16` produit une valeur aléatoire. [Variables du fichier .env](../variables-env/fr.md) décrit chaque réglage.

## Démarrer les services

Si le script n’a pas démarré les services, lancez cette commande.

```bash
docker compose up -d --build
```

La première construction prend quelques minutes.

> [!NOTE]
> Le mode choisi dans le script n’est appliqué que si le script démarre lui-même les services. Sinon, le site commence en mode Interne et ses mesures sont lisibles sans compte. Changez-le dans l’administration avec [Choisir le mode du site](../mode-site/fr.md).

## Vérifier l’installation

1. Affichez l’état des services.

   ```bash
   docker compose ps --all
   ```

   Les services `db`, `api`, `checker` et `web` doivent être démarrés.

2. Ouvrez l’adresse du site dans un navigateur. Par défaut, c’est `http://localhost:3000`, sur le serveur lui-même.
3. Ouvrez l’adresse de l’administration, composée de l’adresse du site suivie de la valeur de `ADMIN_PATH`.
4. Saisissez le mot de passe `ADMIN_PASSWORD`.

Si une page ne s’affiche pas, consultez les derniers messages du service concerné, par exemple avec `docker compose logs --tail=100 web`.

### Ouvrir le site depuis un autre poste

Le site s’affiche aussi à l’adresse du serveur, par exemple `http://192.168.1.20:3000`. Il refuse pourtant les connexions si `PUBLIC_URL` contient une autre adresse, ou l’adresse par défaut.

1. Indiquez l’adresse du serveur dans le fichier `.env`, avec le port.

   ```bash titre=".env"
   PUBLIC_URL=http://192.168.1.20:3000
   ```

2. Relancez les services.

   ```bash
   docker compose up -d
   ```

3. Ouvrez l’administration à cette adresse et saisissez le mot de passe.

[Adresse publique et référencement](../mode-site/fr.md#adresse-publique-et-referencement) explique cette règle, qui ne concerne pas un site ouvert en HTTPS.

## Après l’installation

- [Ajouter une URL](../url-ajouter/fr.md) pour obtenir une première mesure.
- [Mettre le site en ligne avec HTTPS](../mettre-en-ligne/fr.md) avant de l’ouvrir sur Internet.
- [Sauvegarder et restaurer](../sauvegarde/fr.md) pour protéger la base et le fichier `.env`.

> [!NOTE]
> `POSTGRES_PASSWORD` est enregistré dans la base au premier démarrage. Le modifier ensuite dans `.env` ne change pas le mot de passe de la base.
