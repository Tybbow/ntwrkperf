---
description: Référence des appels qui règlent et testent le serveur DNS, le proxy de sortie et le serveur d’envoi des e-mails.
tache: Régler le DNS, le proxy et l’envoi des e-mails avec l’API
synonymes: [settings, /api/settings, API réglages, API paramètres, smtp, proxy, dns, mail, no_proxy, DNS_SERVER, test proxy API, test SMTP API]
verifie: 2.6.11
---

Ces appels règlent les services dont ntwrkperf dépend sur le réseau. Le serveur DNS et le proxy servent aux contrôles, le serveur SMTP à l’envoi des e-mails.

## Modifier un réglage sans en perdre un autre

Un `PUT` remplace le réglage entier.

| Réglage | Effet d’un champ absent |
|---|---|
| Serveur DNS | `value` est le seul champ, et il est obligatoire. |
| Proxy, e-mails | Le champ reprend sa valeur d’origine. |

1. Lisez le réglage avec `GET`.
2. Reprenez les champs du tableau de l’opération, avec leur valeur actuelle.
3. Changez le champ voulu, puis envoyez le tout avec `PUT`.

La réponse d’un `GET` contient aussi des champs de lecture, comme `source`, `active`, `password_set` ou `secrets_key`. Retirez-les, car un champ inconnu est refusé avec « requête invalide ».

Un secret déjà enregistré n’est jamais renvoyé. Pour les e-mails et le proxy, il reste en place si `password` est absent et si la configuration désigne le même compte.

| Réglage | Champs qui désignent le compte |
|---|---|
| Proxy | `url` (protocole, hôte et port) et `user` |
| E-mails | `host`, `port` et `user` |

Si l’un de ces champs change, envoyez aussi `password`. Sans lui, l’enregistrement et le test répondent 400, avant toute connexion, et les réglages enregistrés ne changent pas. Sans `user`, le mot de passe enregistré est effacé.

Les réglages s’appliquent sans redémarrage.

```operation
get-api-settings-dns
```

L’appel renvoie le serveur DNS utilisé pour les contrôles.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/dns" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "value": "192.0.2.53",
  "source": "env",
  "env": "192.0.2.53",
  "address": "192.0.2.53:53"
}
```

| Champ | Signification |
|---|---|
| `value` | Valeur en vigueur |
| `source` | `interface` pour un choix enregistré, `env` pour la variable `DNS_SERVER` |
| `env` | Valeur de `DNS_SERVER` dans le fichier `.env` |
| `address` | Adresse interrogée. Vide, elle correspond au serveur DNS de la machine. |

```operation
put-api-settings-dns
```

L’appel change le serveur DNS des contrôles, des essais et des icônes.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `value` | texte | obligatoire | `systeme`, `cloudflare`, `google` ou une adresse IP. Trois valeurs au plus, séparées par des virgules. |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/dns" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"value": "cloudflare,google"}'
```

Une valeur vide efface le choix enregistré et rétablit `DNS_SERVER`. Un nom d’hôte est refusé. Voir [Choisir le serveur DNS](../dns-serveur/fr.md).

```operation
get-api-settings-proxy
```

L’appel renvoie le proxy de sortie, sans son mot de passe.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/proxy" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{"active": false, "display": "proxy", "enabled": false, "secrets_key": true}
```

`active` indique si les contrôles passent par un proxy en ce moment. Après un enregistrement, la réponse contient aussi `url`, `user`, `no_proxy` et `password_set`.

```operation
put-api-settings-proxy
```

L’appel remplace la configuration du proxy.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `enabled` | booléen | `false` | Fait passer les contrôles par le proxy |
| `url` | texte | vide | Adresse `http://hôte:port` ou `https://hôte:port`, sans identifiants ni chemin |
| `user` | texte | vide | Identifiant du proxy, 200 caractères au plus |
| `password` | texte | voir plus haut | Mot de passe du proxy, 200 caractères au plus |
| `no_proxy` | texte | vide | Hôtes joints directement, 2 000 caractères au plus |
| `display` | texte | `proxy` | Affichage du temps du proxy, `detailed`, `proxy` ou `none` |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/proxy" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"enabled": false, "url": "http://proxy.exemple.example:3128", "no_proxy": "intranet.example"}'
```

```json titre="Réponse"
{
  "active": false,
  "display": "proxy",
  "enabled": false,
  "no_proxy": "intranet.example",
  "password_set": false,
  "secrets_key": true,
  "url": "http://proxy.exemple.example:3128",
  "user": ""
}
```

Le code 400 signale une adresse absente avec `enabled` à `true`, une adresse sans `http://` ou `https://`, une valeur trop longue, ou un mot de passe à envoyer de nouveau. Voir [Configurer un proxy de sortie](../proxy-sortie/fr.md).

```operation
delete-api-settings-proxy
```

L’appel efface la configuration enregistrée. Les contrôles suivent de nouveau les variables d’environnement du service de collecte, s’il en a.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/settings/proxy" -H "X-API-Key: $API_KEY"
```

```operation
post-api-settings-proxy-test
```

L’appel se connecte au proxy et lui demande un tunnel. Avec `config`, il essaie des réglages sans les enregistrer.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/settings/proxy/test" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"config": {"url": "http://proxy.exemple.example:3128"}}'
```

```json titre="Réponse"
{"message": "connexion au proxy impossible : connect: connection refused", "ok": false}
```

Le code HTTP est 200 même si le proxy ne répond pas. Lisez `ok`. Quand le proxy a répondu, `status` contient son code, `connect_ms` le temps de connexion et `proxy_ms` le temps d’ouverture du tunnel.

```operation
get-api-settings-mail
```

L’appel renvoie la configuration de l’envoi des e-mails, sans le mot de passe.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/mail" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "configured": false,
  "from": "",
  "host": "",
  "password_set": false,
  "port": 465,
  "public_url": "https://supervision.example",
  "secrets_key": true,
  "source": "env",
  "timezone": "Europe/Paris",
  "user": ""
}
```

| Champ | Signification |
|---|---|
| `configured` | Un serveur et un expéditeur sont connus. Les e-mails peuvent partir. |
| `source` | `database` après un enregistrement, `env` avant |
| `password_set` | Un mot de passe est enregistré |
| `secrets_key` | `SECRETS_KEY` est défini. Sans cette variable, aucun mot de passe ne peut être enregistré. |

```operation
put-api-settings-mail
```

L’appel remplace la configuration de l’envoi.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `host` | texte | vide | Nom du serveur SMTP, sans le port. Vide, il arrête les envois. |
| `port` | nombre | `465` | 465 pour TLS dès la connexion, 587 pour STARTTLS |
| `user` | texte | vide | Identifiant SMTP |
| `password` | texte | voir plus haut | Mot de passe SMTP |
| `from` | texte | valeur de `user` | Expéditeur, `adresse` ou `Nom <adresse>` |
| `public_url` | texte | `PUBLIC_URL` | Adresse du site dans les liens des e-mails |
| `timezone` | texte | `Europe/Paris` | Fuseau horaire des dates |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/mail" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"host": "smtp.exemple.example", "port": 587, "user": "supervision@boutique.example",
       "password": "MOT_DE_PASSE", "public_url": "https://supervision.example"}'
```

| Message du code 400 | Que faire |
|---|---|
| « serveur SMTP : le nom seul… » | Retirez le port ou le protocole de `host` |
| « expéditeur requis (ou un identifiant qui est une adresse) » | Ajoutez `from` |
| « expéditeur invalide : … » | Corrigez l’adresse de `from`, ou de `user` si `from` est absent |
| « fuseau horaire inconnu (exemple : Europe/Paris) » | Donnez un nom de la base des fuseaux horaires |
| « port SMTP invalide : … » | Donnez un port de 1 à 65535 |
| « Le mot de passe enregistré appartient à un autre serveur… » | Ajoutez `password`, car `host`, `port` ou `user` a changé |
| « Le mot de passe enregistré est illisible… » | Ajoutez `password`, car la valeur de `SECRETS_KEY` a changé |

```operation
delete-api-settings-mail
```

L’appel efface la configuration. Plus aucun e-mail ne part, y compris les invitations. Les abonnés sont conservés.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/settings/mail" -H "X-API-Key: $API_KEY"
```

```operation
post-api-settings-mail-test
```

L’appel envoie un e-mail de test. Avec `config`, il essaie des réglages sans les enregistrer.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `to` | texte | obligatoire | Destinataire du test |
| `config` | objet | configuration enregistrée | Réglages à essayer, avec les champs de la [modification](#put-api-settings-mail) |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/settings/mail/test" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"to": "claire@boutique.example"}'
```

```json titre="Réponse"
{"status": "sent", "to": "claire@boutique.example"}
```

| Code | Cause | Que faire |
|---|---|---|
| 400 | L’envoi n’est pas configuré, l’adresse est invalide, le mot de passe est à envoyer de nouveau ou la limite de 30 e-mails par heure est atteinte | Suivez le message renvoyé |
| 502 | Le serveur SMTP a refusé l’envoi | Le message reprend sa réponse. Voir [Configurer l’envoi des e-mails](../envoi-email/fr.md). |

Chaque appel réussi envoie un nouvel e-mail.
