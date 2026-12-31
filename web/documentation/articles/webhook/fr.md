---
description: Recevez les alertes en JSON sur votre propre serveur et vérifiez leur signature avant de les traiter.
tache: Recevoir les alertes dans un script ou un autre outil
synonymes: [webhook, signature, HMAC, JSON, intégration, GLPI, astreinte, automatisation, x-ntwrkperf-signature, callback]
verifie: 2.6.11
---

Un connecteur « Webhook (JSON) » envoie chaque alerte à l’adresse de votre choix par une requête POST. Utilisez-le pour relier ntwrkperf à un outil qui n’a pas de connecteur dédié.

## Créer le webhook

Suivez [Envoyer les alertes vers Slack, Teams ou un autre service](../connecteurs/fr.md) et choisissez le type « Webhook (JSON) ». Deux champs sont propres à ce type.

| Champ | Valeur |
|---|---|
| Adresse du webhook | Une adresse en `http://` ou `https://`. Une adresse de votre réseau interne est acceptée. |
| Clé de signature (facultative) | Une valeur secrète que votre serveur connaît aussi. Elle permet de vérifier l’origine du message. |

## Format du message

Voici le corps reçu lors d’une panne sur un site d’essai.

```json titre="Corps de la requête"
{
  "source": "ntwrkperf",
  "status": "down",
  "title": "Panne : boutique.example",
  "text": "Panne : boutique.example\n\n  Recherche\n  https://www.boutique.example/recherche\n  En panne depuis 07:30 (3 échecs consécutifs)\n  Cause : statut 503\n  Mesures : DNS 5 ms, TCP < 1 ms, TLS 1 ms, TTFB 130 ms, Téléchargement < 1 ms\n  Détail : https://supervision.example/monitors/DFrYqGoeVd",
  "link": "https://supervision.example/monitors/DFrYqGoeVd",
  "mass": false,
  "sent_at": "2026-12-30T06:31:31Z",
  "alerts": [
    {
      "event": "down",
      "domain": "boutique.example",
      "monitor_id": "DFrYqGoeVd",
      "name": "Recherche",
      "url": "https://www.boutique.example/recherche",
      "cause": "statut 503",
      "started_at": "2026-12-30T07:30:11.966654+01:00",
      "link": "https://supervision.example/monitors/DFrYqGoeVd"
    }
  ]
}
```

| Champ | Contenu |
|---|---|
| `status` | Le type du message. Voir le tableau suivant. |
| `title`, `text` | Un titre et un texte prêts à afficher, dans la langue du site |
| `link` | La page à ouvrir, si elle existe |
| `mass` | `true` si l’alerte annonce une panne générale probable |
| `sent_at` | L’heure d’envoi, en UTC |
| `alerts` | Une entrée par URL ou par groupe concerné. La liste est vide pour un test et pour les alertes du système. |

| `status` | Signification |
|---|---|
| `down`, `slow` | Une panne ou une lenteur commence. |
| `resolved` | Un ou plusieurs incidents sont terminés, ou le système fonctionne de nouveau. |
| `closed` | Le suivi d’une lenteur s’est arrêté, sans retour à la normale constaté. |
| `certificate`, `domain` | Un certificat ou un nom de domaine approche de son expiration. |
| `checker_down`, `network_down` | Le service de collecte est arrêté, ou son réseau est coupé. |
| `test` | Message du bouton « Tester » |

Dans `alerts`, le champ `event` précise le cas de chaque entrée.

| `event` | Champs particuliers |
|---|---|
| `down` | `cause`, `started_at`. Si la requête s’est arrêtée avant la fin, `failed_phase` donne la phase et `failed_step` son étape dans le parcours. |
| `slow` | `cause`, `started_at` |
| `resolved`, `slow_resolved` | `started_at`, `resolved_at` |
| `slow_closed` | `started_at`, `resolved_at`, et `closed_reason` qui vaut `scope_changed` |
| `certificate` | `expires_at`, `host` et `level`. `host` cite les hôtes du domaine qui présentent ce certificat, séparés par une virgule. `level` vaut `warn` au seuil orange, `crit` au seuil rouge et `changed` après un changement d’autorité, décrit dans `cause`. |
| `domain` | `expires_at`, et `level` qui vaut `warn` ou `crit`. |
| `group_down`, `group_slow`, `group_resolved`, `group_slow_resolved`, `group_slow_closed` | `name` contient le nom du groupe. `domain` et `url` sont vides. |

`failed_phase` vaut `dns`, `connect`, `proxy`, `tls`, `ttfb` ou `download`. En dehors d’une phase, il vaut `setup` pour la préparation de la requête, `send` pour son envoi ou `redirect` pour une redirection refusée. L’étape 1 est la première requête et chaque redirection suivie en ajoute une.

Un certificat donne une seule entrée par domaine et par seuil, même si plusieurs URL le rencontrent. `monitor_id`, `name` et `url` désignent alors l’une d’elles.

> [!NOTE]
> `slow_closed` est envoyé après un changement du périmètre de la mesure. Si votre outil ferme une alerte à la réception de `slow_resolved`, prévoyez aussi ce cas. Voir [Suivi interrompu](../incident-cycle/fr.md#suivi-interrompu).

## Vérifier la signature

Avec une clé de signature, chaque requête contient l’en-tête `X-Ntwrkperf-Signature`. Sa valeur est `sha256=` suivi du HMAC-SHA256 du corps, en hexadécimal.

Calculez la signature sur le corps reçu, avant de le lire comme du JSON. Un corps réécrit donne une signature différente.

```python titre="Vérifier et lire un message"
import hashlib, hmac, json, os

CLE = os.environ["CLE_WEBHOOK"].encode()


def lire_alerte(corps: bytes, entete: str) -> dict:
    """corps : les octets reçus. entete : la valeur de X-Ntwrkperf-Signature."""
    attendue = "sha256=" + hmac.new(CLE, corps, hashlib.sha256).hexdigest()
    if not hmac.compare_digest(attendue, entete or ""):
        raise ValueError("signature invalide")
    return json.loads(corps)
```

Refusez la requête avec un code 401 si la signature est absente ou incorrecte.

## Réponse attendue et nouvelles tentatives

Répondez avec un code 2xx en moins de 10 secondes. Placez les traitements longs dans une file et répondez aussitôt.

Tout autre code, une redirection ou un délai dépassé compte comme un échec. ntwrkperf envoie de nouveau le message pendant 24 heures, à intervalles de 30 secondes à 15 minutes.

> [!NOTE]
> Si votre serveur traite le message mais que sa réponse se perd, il le recevra une seconde fois. Utilisez `monitor_id`, `event` et `started_at` pour reconnaître un message déjà traité. Pour un certificat ou un nom de domaine, utilisez `domain`, `expires_at` et `level`.

La requête passe par le [proxy de sortie](../proxy-sortie/fr.md) s’il est actif. Ajoutez l’hôte aux exclusions pour un serveur interne.
