---
description: Choisissez la méthode HTTP, le délai maximum, les en-têtes et le corps envoyés à chaque contrôle.
tache: Régler la requête envoyée au serveur
synonymes: [get, post, head, put, patch, timeout, délai dépassé, user-agent, en-tête personnalisé, content-type, json, formulaire, corps de requête, payload]
verifie: 2.6.11
---

La partie « Requête » du formulaire d’une URL décrit ce que ntwrkperf envoie au serveur à chaque contrôle. Les réglages d’origine conviennent à une page web classique.

## Méthode et corps

« Méthode » se choisit à l’ajout de l’URL et ne se modifie plus ensuite dans l’interface.

| Méthode | Usage |
|---|---|
| GET | Lire une page ou une API. C’est la méthode par défaut. |
| HEAD | Vérifier que le serveur répond sans télécharger le contenu. Les vérifications de texte et de JSON n’ont alors rien à examiner. |
| POST, PUT, PATCH | Contrôler un point d’accès qui attend des données. |

DELETE n’est pas proposé, car un contrôle ne doit rien supprimer.

Avec POST, PUT ou PATCH, les champs « Format » et « Corps de la requête » apparaissent. Le format détermine l’en-tête `Content-Type`, sauf si vous le définissez vous-même.

| Format | Content-Type envoyé |
|---|---|
| Aucun | Aucun |
| JSON | `application/json` |
| Formulaire (x-www-form-urlencoded) | `application/x-www-form-urlencoded` |
| Texte brut | `text/plain; charset=utf-8` |

Un corps JSON incorrect est refusé à l’enregistrement.

> [!WARNING]
> Le serveur reçoit cette requête à chaque contrôle, soit 288 fois par jour avec une fréquence de 300 secondes. Choisissez un point d’accès prévu pour les tests, sans commande ni message créé à chaque appel.

## Délai maximum

« Délai maximum (s) » limite la durée totale du contrôle, de la résolution DNS au dernier octet reçu. La valeur va de 1 à 300 secondes. Au-delà, ntwrkperf abandonne la requête et la compte en échec. La phase en cours au moment de l’arrêt reste visible et montre où le temps a été perdu.

Un délai trop court transforme une lenteur en panne. Partez d’une valeur nettement supérieure au temps habituel, puis utilisez les [seuils de lenteur](../seuils/fr.md) pour être averti plus tôt.

« Tester sans enregistrer » et « Interroger maintenant » acceptent un délai de 60 secondes au plus.

## En-têtes envoyés

Choisissez « Ajouter un en-tête », puis saisissez son nom et sa valeur. Un en-tête que vous définissez remplace celui que ntwrkperf aurait envoyé.

Après une redirection, vos en-têtes ne sont envoyés qu’avec le même protocole, le même hôte et le même port. Voir [Ce que reçoit chaque étape](../redirections-http/fr.md#ce-que-recoit-chaque-etape).

L’en-tête `Host` change le site demandé au serveur, mais pas l’adresse contactée. Pour viser un serveur précis, utilisez [Imposer une adresse IP de destination](../ip-imposee/fr.md).

Les valeurs saisies ici sont enregistrées telles quelles dans la base et visibles des administrateurs. Pour une clé ou un jeton, créez un identifiant chiffré. Voir [Surveiller une URL protégée](../url-authentification/fr.md).

## En-têtes d’un navigateur

Certains sites répondent 403 ou 429 aux requêtes qui ne ressemblent pas à celles d’un navigateur. « Envoyer les en-têtes d’un navigateur » est donc coché par défaut. ntwrkperf envoie alors les en-têtes de Chrome sous Windows.

| En-tête | Valeur ou rôle |
|---|---|
| `User-Agent` | Navigateur Chrome sous Windows |
| `Accept` | Types de contenu acceptés par un navigateur |
| `Accept-Language` | Français, puis anglais |
| `Sec-Ch-Ua` et `Sec-Fetch` | Informations qu’un navigateur joint à l’ouverture d’une page |

Pour reconnaître les contrôles dans les journaux du serveur, ajoutez votre propre `User-Agent` dans « En-têtes envoyés ». Il remplace celui du navigateur.

Ces en-têtes ne suffisent pas devant un site qui bloque toute requête automatique. Surveillez alors une page légère, comme `/robots.txt`. Voir [Diagnostiquer les erreurs HTTP 403 et 429](../cas-403/fr.md).

## Taille lue

ntwrkperf lit au plus les 10 premiers Mio de la réponse. La mesure du téléchargement s’arrête à cette limite. Par l’API, `max_body_bytes` accepte de 1 octet à 100 Mio.

## Réglages disponibles dans « Mes URL »

Une URL d’espace accepte GET et HEAD seulement. Elle n’envoie ni corps, ni en-tête personnalisé, ni identifiant. L’administrateur peut aussi imposer un intervalle minimal entre deux contrôles.
