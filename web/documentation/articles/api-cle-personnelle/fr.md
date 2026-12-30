---
description: Créez une clé qui permet à un script de lire les mesures que vous voyez sur le site, puis révoquez-la quand elle ne sert plus.
tache: Donner à un script un accès en lecture
synonymes: [clé personnelle, clé api, créer une clé, révoquer, ntw_, X-API-Key, lecture seule, Mon compte]
verifie: 2.6.11
---

Une clé personnelle donne à un script les droits de lecture de votre compte. Elle ne permet aucune modification.

## Créer une clé depuis son compte

1. Connectez-vous, puis ouvrez « Mon compte ».
2. Dans « Clés d’API », saisissez un nom qui désigne le script, par exemple « Rapport mensuel ».
3. Choisissez « Créer une clé ».
4. Copiez la clé affichée et placez-la dans un fichier protégé. ntwrkperf ne l’affiche qu’une fois.

Une clé personnelle commence par `ntw_`. Un compte peut en avoir cinq au plus.

## Tester une lecture dans son périmètre

Envoyez la clé dans l’en-tête `X-API-Key`.

```bash onglet="curl"
export NTWRKPERF_URL="https://supervision.example"
read -rs API_KEY && export API_KEY
curl -s "$NTWRKPERF_URL/api/domains" -H "X-API-Key: $API_KEY"
```

```powershell onglet="PowerShell"
$env:NTWRKPERF_URL = "https://supervision.example"
$env:API_KEY = Read-Host "Clé d’API"
(Invoke-RestMethod "$env:NTWRKPERF_URL/api/domains" -Headers @{ "X-API-Key" = $env:API_KEY }) | Select-Object id, name
```

La réponse contient les domaines publics et ceux auxquels votre compte a accès. En mode Privé, elle se limite aux domaines de votre compte.

## Comprendre les restrictions d’écriture

L’API répond 403 à toute modification et à toute lecture de données d’administration, même si la clé appartient à un administrateur.

```json titre="Réponse 403, extrait"
{
  "statusCode": 403,
  "statusMessage": "Une clé personnelle permet seulement de lire les domaines, les URL et leurs mesures."
}
```

Un script qui crée ou modifie des URL utilise la clé de l’installation. [S’authentifier avec une clé d’API](../api-authentification/fr.md) compare les deux clés.

## Révoquer une clé

1. Ouvrez « Mon compte », puis « Clés d’API ».
2. Repérez la clé à l’aide de son nom et de sa date de dernière utilisation.
3. Choisissez « Révoquer » et confirmez.

La clé cesse immédiatement de fonctionner et l’API répond 401. Changer le mot de passe du compte ne révoque pas ses clés.
