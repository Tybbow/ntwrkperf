---
description: Choisissez la clé qui convient à votre script, transmettez-la dans l’en-tête X-API-Key et reconnaissez un refus.
tache: Donner à un script le bon accès à l’API
synonymes: [X-API-Key, API_KEY, clé api, jeton, token, clé de l’installation, clé personnelle, '401', droits]
verifie: 2.6.11
---

Les lectures publiques se font sans clé. Une clé devient nécessaire pour modifier des données, pour lire des données d’administration ou pour lire un site en mode Privé.

| Accès | Usage | Ce qu’il permet |
|---|---|---|
| Sans clé | Lire les données des pages publiques | Domaines, URL, mesures, groupes et incidents, sauf en mode Privé |
| Clé personnelle | Lire avec un script ce que voit un compte | Les mêmes lectures, limitées au périmètre du compte, sans aucune modification |
| Clé de l’installation | Administrer avec un script | Toutes les lectures et toutes les modifications documentées |
| Session | Utiliser le site dans un navigateur | Ce que les droits du compte autorisent |

Dans la référence, chaque opération indique les accès qu’elle accepte.

> [!NOTE]
> Ces clés ouvrent l’API de ntwrkperf. Pour contrôler un site qui demande une authentification, enregistrez un identifiant, comme le décrit [Surveiller une URL protégée](../url-authentification/fr.md).

## Clé de l’installation

La clé de l’installation est la valeur de `API_KEY` dans le fichier `.env` du serveur. Elle donne tous les droits d’administration de l’API sur le site. Réservez-la aux scripts qui modifient des données et gardez-la sur une machine protégée.

Elle n’ouvre pas le contenu privé des [espaces personnels](../espaces/fr.md). Les listes ne contiennent pas leurs URL privées, les appels qui les désignent répondent 404, et la clé ne peut ni ajouter une URL dans un espace ni en lire ou changer les membres. Un script écrit avant ce changement et qui comptait sur ces accès doit utiliser la clé personnelle d’un membre de l’espace.

L’API ne l’affiche jamais. « Paramètres > Accès et sécurité > Clés et chiffrement » indique seulement si elle est définie.

## Clé personnelle

Une clé personnelle commence par `ntw_` et appartient à un compte. Elle lit les domaines, les URL, les mesures, les groupes et les incidents que ce compte voit. L’API refuse toute autre demande, même si le compte est administrateur. [Créer et révoquer une clé personnelle](../api-cle-personnelle/fr.md) décrit les étapes.

## Transmettre la clé

Envoyez la clé dans l’en-tête `X-API-Key`. L’API ne la lit ni dans l’adresse, ni dans l’en-tête `Authorization`. Gardez-la dans une variable d’environnement plutôt que dans le script.

```bash onglet="curl"
export NTWRKPERF_URL="https://supervision.example"
read -rs API_KEY && export API_KEY
curl -s "$NTWRKPERF_URL/api/admin/system" -H "X-API-Key: $API_KEY"
```

```python onglet="Python"
import json
import os
import urllib.request

requete = urllib.request.Request(
    os.environ["NTWRKPERF_URL"] + "/api/admin/system",
    headers={"X-API-Key": os.environ["API_KEY"]},
)
with urllib.request.urlopen(requete, timeout=30) as reponse:
    print(json.load(reponse)["version"])
```

```powershell onglet="PowerShell"
$env:NTWRKPERF_URL = "https://supervision.example"
$env:API_KEY = Read-Host "Clé d’API"
Invoke-RestMethod "$env:NTWRKPERF_URL/api/admin/system" -Headers @{ "X-API-Key" = $env:API_KEY }
```

Cet appel demande la clé de l’installation. Sa réponse contient la version de ntwrkperf, ce qui en fait un bon test.

| Réponse | Signification |
|---|---|
| 200 | La clé de l’installation est acceptée. |
| 401, `Accès réservé : clé d'API requise (en-tête X-API-Key).` | L’en-tête est absent, ou la clé a été envoyée ailleurs. |
| 401, `Clé d'API invalide.` | La clé est fausse ou révoquée. |
| 403, `Une clé personnelle permet seulement de lire les domaines, les URL et leurs mesures.` | La clé est personnelle et cet appel demande celle de l’installation. |
| 429, `Trop de tentatives. Réessayez dans 15 minutes.` | Dix clés fausses sont arrivées de cette adresse IP en 15 minutes. |

> [!WARNING]
> Sans HTTPS, la clé circule en clair sur le réseau. Publiez le site en HTTPS avant d’appeler l’API depuis une autre machine.

## Révoquer une clé

Pour révoquer une clé personnelle, ouvrez « Mon compte », puis « Clés d’API » et choisissez « Révoquer ». Les autres clés du compte continuent de fonctionner. Supprimer un compte supprime aussi ses clés.

Pour remplacer la clé de l’installation :

1. Remplacez la valeur de `API_KEY` dans le fichier `.env`. La commande `openssl rand -hex 32` produit une valeur assez longue.
2. Lancez `docker compose up -d` dans le dossier de l’installation.
3. Mettez à jour les scripts qui utilisaient l’ancienne valeur.

Changer `API_KEY` ferme aussi les sessions de l’administration. Les sessions des comptes et leurs clés personnelles restent valables.
