---
description: Comprenez ce que mesure la phase DNS, ce qui peut l’allonger et pourquoi elle vaut parfois zéro.
tache: Comprendre le temps de résolution DNS
synonymes: [DNS, résolveur, nom de domaine, nom introuvable, 1.1.1.1, no such host, lookup, name resolution]
verifie: 2.6.11
---

Avant de joindre un site, ntwrkperf demande son adresse IP à un serveur DNS. La phase DNS mesure le temps de cette demande.

## Ce qui est mesuré

La mesure commence à l’envoi de la question et se termine quand une adresse est obtenue. ntwrkperf ne garde aucune réponse en mémoire. La résolution est donc refaite à chaque contrôle.

Le serveur interrogé est celui du réglage [Choisir le serveur DNS](../dns-serveur/fr.md), Cloudflare (1.1.1.1) par défaut. Ce serveur peut garder la réponse en cache et répondre alors très vite.

Derrière un proxy, la phase DNS correspond au nom du proxy. C’est le proxy qui résout le nom du site. Voir [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md).

## Lire une valeur élevée

| Observation | Piste à vérifier |
|---|---|
| Toutes les URL ont une phase DNS élevée au même moment | Le serveur DNS ou le réseau qui y mène |
| Une seule URL est concernée | La zone DNS du site, par exemple un alias vers un serveur lent |
| La valeur est élevée par moments, sur une URL peu contrôlée | La réponse n’est plus dans le cache du serveur DNS |
| La valeur dépasse 3 secondes | Le serveur principal ne répond pas et un serveur de secours a pris le relais |

[Analyser un délai de résolution DNS](../cas-dns/fr.md) détaille ces vérifications.

## Serveur DNS de secours

Deux serveurs de secours peuvent être configurés. Ils sont interrogés si le serveur principal renvoie une erreur ou n’a pas répondu après 3 secondes. Cette attente est comprise dans la phase DNS.

Si le serveur répond que le nom n’existe pas, ntwrkperf n’interroge pas les serveurs de secours. Cette réponse est considérée comme valable.

La page de l’URL affiche le serveur qui a répondu, à la ligne « Serveur DNS ».

## Phase DNS non exécutée

« — » remplace la durée quand aucune résolution n’a eu lieu.

- Une [adresse IP est imposée](../ip-imposee/fr.md) dans les réglages de l’URL.
- L’adresse de l’URL contient directement une adresse IP.

## Résolution impossible

Un nom inconnu produit une erreur qui cite le nom et le serveur interrogé.

```text titre="Erreur enregistrée"
Get "https://inconnu.example/": dial tcp: lookup inconnu.example on 1.1.1.1:53: no such host
```

Vérifiez d’abord l’orthographe de l’adresse. Si le nom n’existe que sur votre réseau interne, choisissez un serveur DNS qui le connaît.
