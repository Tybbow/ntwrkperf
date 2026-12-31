---
description: Créez une liste d’URL à partir d’un fichier CSV, avec un script Python ou PowerShell et la clé d’API de l’installation.
tache: Ajouter 100 URL en une seule fois
synonymes: [bulk, import en masse, import en lot, import csv, ajout en masse, ajouter 100 url, ajouter plusieurs url, liste d’url, liste de sites, importer, tableur, excel, batch, csv import, importer_urls, ajouter plusieurs sites d’un coup, ajouter 200 sites]
verifie: 2.6.11
---

Un script lit le fichier CSV sur votre poste et crée chaque URL avec un appel à l’API. L’interface de ntwrkperf ne propose pas d’import de fichier.

Chaque création est indépendante. Une erreur n’annule pas les URL déjà créées, et le script ne modifie ni ne supprime aucune URL existante.

## Avant de commencer

- Récupérez la clé d’API de l’installation, dans la variable `API_KEY` du fichier `.env`. Une [clé personnelle](../api-cle-personnelle/fr.md) permet seulement de lire.
- Installez Python 3, sans module supplémentaire, ou utilisez PowerShell 5.1 ou 7.
- Vérifiez les [valeurs par défaut des nouvelles URL](../valeurs-defaut/fr.md). ntwrkperf les applique à tout ce que le fichier ne précise pas.

Les URL créées appartiennent au site et non à un espace personnel. En mode Interne ou Public, les visiteurs les voient aussitôt.

> [!WARNING]
> La clé de l’installation permet aussi de modifier et de supprimer des URL. Ne l’écrivez ni dans le fichier CSV, ni dans le script.

## Préparer le fichier CSV

Téléchargez ce modèle, puis remplacez ses deux lignes par vos adresses.

```csv fichier="urls.csv"
```

| Colonne | Champ de l’API | Contenu |
|---|---|---|
| `url` | `url` | Adresse complète, avec `http://` ou `https://`. Cette colonne est obligatoire. |
| `nom` | `name` | Nom affiché dans les listes. Sans nom, l’adresse complète s’affiche. |
| `frequence` | `interval_seconds` | Intervalle entre deux contrôles, de 5 à 86 400 secondes. |
| `redirections` | `follow_redirects` | `oui` pour contrôler la destination finale, `non` pour retenir la première réponse. Voir [Suivre les redirections HTTP](../redirections-http/fr.md). |

- `nom`, `frequence` et `redirections` sont facultatives. Une valeur laissée vide prend la valeur par défaut.
- La première ligne contient le nom des colonnes, dans l’ordre de votre choix.
- Le séparateur est la virgule ou le point-virgule. Le script le reconnaît dans la première ligne.
- Un nom qui contient le séparateur se place entre guillemets, comme `"API, état"`.
- Le fichier est encodé en UTF-8. Dans Excel, choisissez « CSV UTF-8 (délimité par des virgules) ».

> [!WARNING]
> Toute personne qui voit une URL dans ntwrkperf voit son adresse complète, paramètres compris. N’importez pas d’adresse qui contient un jeton. Utilisez un identifiant chiffré, comme l’explique [Surveiller une URL protégée](../url-authentification/fr.md).

## Télécharger le script

Enregistrez l’un des deux scripts dans le dossier du fichier `urls.csv`. Ils appliquent les mêmes règles et affichent les mêmes messages.

```python fichier="importer_urls.py" repli="Script Python, importer_urls.py"
```

```powershell fichier="importer_urls.ps1" repli="Script PowerShell, importer_urls.ps1"
```

Pour voir ce que le script envoie, créez d’abord une seule URL.

```bash titre="Créer une URL avec curl"
curl -s -X POST "$NTWRKPERF_URL/api/monitors" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://www.example.org/", "name": "Accueil", "interval_seconds": 300}'
```

## Vérifier le fichier

L’option `--verifier`, ou `-Verifier` en PowerShell, contrôle le fichier sur votre poste. Le script n’envoie aucune requête et ne demande pas de clé.

```bash onglet="Python"
python3 importer_urls.py urls.csv --verifier
```

```powershell onglet="PowerShell"
powershell -ExecutionPolicy Bypass -File .\importer_urls.ps1 urls.csv -Verifier
```

```text titre="Résultat"
Ligne 14 : ignorée, même adresse que la ligne 2.
Ligne 37 : adresse à corriger. Elle commence par http:// ou https://, sans espace ni identifiant.
Ligne 58 : fréquence à corriger. Indiquez un nombre de 5 à 86400 secondes.
Vérification terminée. Valides : 97. Ignorées : 1. À corriger : 2.
```

Le numéro est celui de la ligne dans le fichier, ligne de titre comprise. Tant qu’une ligne est à corriger, le script ne crée rien.

## Simuler l’import

Indiquez l’adresse de votre site et la clé, puis lancez le script sans option. Il lit la liste des URL surveillées et compare les adresses, sans rien modifier.

```bash onglet="Python"
export NTWRKPERF_URL="https://supervision.example"
read -rs API_KEY && export API_KEY
python3 importer_urls.py urls.csv
```

```powershell onglet="PowerShell"
$env:NTWRKPERF_URL = "https://supervision.example"
$env:API_KEY = Read-Host "Clé d’API"
powershell -ExecutionPolicy Bypass -File .\importer_urls.ps1 urls.csv
```

```text titre="Résultat"
Ligne 2 : à créer, https://www.example.org/
Ligne 3 : déjà surveillée, https://api.example.org/health
Simulation terminée. Aucune URL n’a été créée.
À créer : 1. Déjà surveillées : 1. Ignorées : 0.
```

La simulation ne garantit pas le résultat. Une adresse peut être ajoutée par une autre personne avant l’import, ou être refusée par ntwrkperf.

## Créer les URL

Ajoutez l’option de création à la même commande. Pour un premier essai, gardez deux ou trois lignes dans le fichier.

```bash onglet="Python"
python3 importer_urls.py urls.csv --creer
```

```powershell onglet="PowerShell"
powershell -ExecutionPolicy Bypass -File .\importer_urls.ps1 urls.csv -Creer
```

```text titre="Résultat"
Ligne 2 : créée, https://www.example.org/
Ligne 3 : déjà surveillée, https://api.example.org/health
Import terminé.
Créées : 1. Déjà surveillées : 1. Ignorées : 0. En échec : 0.
```

Le premier contrôle de chaque URL a lieu dans les secondes qui suivent. Les paramètres d’une adresse sont remplacés par `?…` à l’écran, car ils peuvent contenir un jeton.

## Traiter un conflit ou une erreur

| Message | Cause | Que faire |
|---|---|---|
| `ignorée, même adresse que la ligne 2` | L’adresse figure deux fois dans le fichier | Rien. La première ligne est utilisée. |
| `déjà surveillée` | L’adresse existe dans ntwrkperf, ou l’API a répondu 409 | Rien. L’URL garde ses réglages, même si le fichier en indique d’autres. |
| `en échec` avec `Réponse 400` | ntwrkperf refuse cette ligne | Corrigez la valeur citée par le message |
| `créée (confirmée par la liste)` | La réponse s’est perdue, mais l’URL existe | Rien |
| `en échec` avec `Aucune réponse lisible` | La réponse s’est perdue et l’URL n’existe pas | Relancez la commande |
| `résultat inconnu` | Le site a cessé de répondre pendant une création | Attendez son retour, puis relancez la commande |
| `Réponse 401` | La clé est absente ou incorrecte | Vérifiez `API_KEY`. Après 10 clés incorrectes, attendez 15 minutes. |
| `Réponse 403` | La clé est une clé personnelle | Utilisez celle de l’installation |
| `Le site redirige vers une autre adresse` | `NTWRKPERF_URL` contient par exemple `http://` au lieu de `https://` | Indiquez l’adresse finale |

Une erreur sur une ligne n’arrête pas l’import. Une clé refusée, une redirection ou un site injoignable l’arrêtent.

## Reprendre après une interruption

Relancez la même commande avec le même fichier. Le script relit la liste, laisse les URL déjà créées et envoie seulement celles qui manquent. Il ne renvoie jamais une création sans avoir relu la liste.

Le bilan se termine par les lignes à reprendre. Le code de sortie permet à un autre programme de connaître le résultat.

| Code | Signification |
|---|---|
| 0 | Toutes les lignes sont traitées |
| 1 | Au moins une ligne est à corriger ou en échec |
| 2 | L’import n’a pas commencé ou s’est arrêté |

## Contrôler le résultat

1. Relancez la commande sans option. Chaque ligne doit indiquer « déjà surveillée ».
2. Dans l’administration, ouvrez « URL surveillées » et cherchez l’un des domaines du fichier.
3. Vérifiez l’état des URL après leur premier contrôle.

Pour modifier ces URL ou régler leurs alertes en une fois, voir [Opérations en masse](../api-masse/fr.md). Pour des mesures passées, voir [Import de mesures historiques](../api-masse/fr.md#import-de-mesures-historiques).
