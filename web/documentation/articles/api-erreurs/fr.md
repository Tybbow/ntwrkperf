---
description: Identifiez la cause d’un code d’erreur, d’une limite atteinte ou d’une réponse vide de l’API, puis corrigez l’appel avant de recommencer.
tache: Corriger une erreur renvoyée par l’API
synonymes: ['400', '401', '403', '404', '405', '409', '429', '502', '503', limite, statusMessage, réponse vide, tableau vide, requête invalide, Retry-After, rate limit, empty response, refus, trop de requêtes, réessayez dans un instant]
verifie: 2.6.11
---

Un appel refusé renvoie un code HTTP et un message. Le message suffit souvent à trouver la correction.

## Lire une erreur

Une erreur contient un objet JSON. Lisez `statusMessage` dans le corps de la réponse. La ligne d’état HTTP reprend ce message, mais elle perd les accents.

```json titre="Réponse 409"
{
  "error": true,
  "url": "https://supervision.example/api/monitors",
  "statusCode": 409,
  "statusMessage": "Cette URL est déjà surveillée : « Accueil » (n° 7ZUayEpVtQ)",
  "message": "Cette URL est déjà surveillée : « Accueil » (n° 7ZUayEpVtQ)"
}
```

Si vous appelez directement le port de l’API, le message se trouve dans `error`.

## Codes renvoyés

| Code | Cause | Correction |
|---|---|---|
| 400 | Une valeur est absente, inconnue ou hors limites. « requête invalide » signale un JSON mal formé ou un champ inconnu. | Pour une écriture, le message désigne la valeur. Pour une lecture, il dit seulement « Requête invalide ». Comparez alors vos paramètres avec la référence. |
| 401 | « Accès réservé » signale une clé absente. « Clé d’API invalide. » signale une clé incorrecte ou révoquée. | Vérifiez l’en-tête `X-API-Key`. La clé n’est lue ni dans l’adresse, ni dans `Authorization`. |
| 403 | Une clé personnelle demande autre chose qu’une lecture autorisée. | Utilisez la clé de l’installation. Voir [S’authentifier avec une clé d’API](../api-authentification/fr.md). |
| 404 | L’adresse ou l’identifiant n’existe pas pour cette clé. | [Retrouvez l’identifiant](../api-premier-appel/fr.md#retrouver-un-identifiant). |
| 405 | Cette méthode HTTP n’est pas acceptée à cette adresse. C’est le cas de `POST /api/monitors/bulk`, qui n’existe pas. | Cherchez l’opération dans la référence. |
| 409 | L’URL est déjà surveillée, le domaine a déjà une page d’accueil, ou une maintenance suspend les contrôles. | Suivez [L’ajout d’une URL est refusé](../cas-409/fr.md). |
| 429 | Une [limite](#limites) est atteinte. | Attendez le nombre de secondes donné par `Retry-After`. |
| 502 | Le serveur SMTP ou la destination d’un connecteur a refusé l’envoi. | Corrigez la configuration indiquée par le message. |
| 503 | Le site n’obtient pas de réponse correcte de l’API. | Vérifiez l’état des services. Voir [Diagnostiquer la plateforme](../diagnostic-plateforme/fr.md). |

L’appel répond 200 après une création à l’adresse du site, et 201 sur le port de l’API. Une suppression réussie répond 204, sans contenu. Dans un script, acceptez donc tous les codes de 200 à 299.

## Réponse vide

Une réponse vide n’est pas une erreur. Cherchez sa cause avant de conclure à une absence de mesures.

| Réponse | Cause probable | Vérification |
|---|---|---|
| `[]` pour la liste des domaines ou des URL | Le compte de la clé personnelle ne voit aucun domaine | Demandez un accès à votre administrateur. Voir [Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md). |
| `[]` pour les mesures d’une période | Aucun contrôle n’a eu lieu pendant cette période | Voir [Interpréter une période sans données](../absence-donnees/fr.md) |
| Les dernières 24 heures au lieu de la période voulue | La valeur de `range` n’est pas reconnue | Voir [Valeurs de range](../api-periodes/fr.md#valeurs-de-range) |
| Les mesures les plus récentes au lieu de la période voulue | `from` ou `to` ne contient pas d’heure | Écrivez la date avec l’heure et le fuseau |
| 100 mesures exactement | La réponse contient la première page | [Parcourez les pages](../api-periodes/fr.md#parcourir-les-pages) |
| `null` dans une statistique | Aucun contrôle réussi pendant la période, ou valeur non calculable sur des agrégats | Voir [Quelles mesures entrent dans les calculs ?](../population-latences/fr.md) |

## Limites

| Opération | Limite |
|---|---|
| Appels avec une clé incorrecte | 10 par adresse IP et 60 pour tout le site, sur 15 minutes |
| Contrôle immédiat, `POST /api/monitors/{id}/poll` | 1 toutes les 10 secondes pour chaque URL |
| Export, `GET /api/monitors/{id}/export` | 2 exports simultanés |
| Mesures brutes, `GET /api/monitors/{id}/checks` | 1 000 mesures par page |
| Alertes, `POST /api/monitors/alerts` | 10 000 identifiants par appel |
| E-mails de confirmation et de test | 30 par heure |
| Corps d’une requête | 1 Mio |
| Attente d’une réponse à l’adresse du site | 70 secondes |

Les autres lectures et écritures n’ont pas de limite de fréquence.

> [!NOTE]
> Après 10 clés incorrectes, une clé valide est refusée elle aussi depuis la même adresse IP, jusqu’à la fin du délai indiqué par `Retry-After`.

## Recommencer sans doublon

| Situation | Ce qu’il faut faire |
|---|---|
| Erreur 400, 401, 403, 404 ou 405 | Corrigez la demande. Un nouvel essai identique échouera de la même façon. |
| Erreur 429 | Attendez, puis recommencez le même appel. |
| Erreur 502 ou 503 | Corrigez la cause ou attendez la reprise, puis recommencez. |
| Coupure ou délai dépassé pendant une lecture | Recommencez l’appel. |
| Coupure ou délai dépassé pendant une écriture | L’opération a pu réussir. Relisez l’élément avant de recommencer. |

Un second `POST /api/monitors` identique répond 409 et ne crée pas de doublon. Pour un groupe, un connecteur ou un identifiant, le second appel est refusé si le nom existe déjà. Une maintenance créée deux fois existe en double, sauf si les deux appels contiennent le même `request_key`.
