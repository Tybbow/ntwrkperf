---
description: Déterminez si un délai vient du serveur DNS, de la zone du site ou de l’adresse obtenue, puis interprétez les erreurs de résolution.
tache: Trouver pourquoi la résolution DNS est lente
synonymes: [DNS lent, résolution lente, nom introuvable, nom non résolu, problème DNS, slow DNS, name not resolved, no such host, server misbehaving, dial tcp lookup, dig, TTL]
verifie: 2.6.11
---

Suivez ces étapes quand la phase DNS est longue ou quand un contrôle échoue sur la résolution du nom.

## Identifier le serveur DNS interrogé

1. Ouvrez la page de l’URL.
2. Dans la légende de « Latence par phase », cliquez sur DNS pour n’afficher que cette phase.
3. Dans « Configuration », lisez la ligne « Serveur DNS ». Elle indique le serveur qui a répondu au dernier contrôle.
4. Ouvrez une autre URL sur la même période et comparez sa phase DNS.

| Ce que vous constatez | Origine à examiner |
|---|---|
| Toutes les URL ralentissent aux mêmes heures. | Le serveur DNS ou le réseau qui y mène |
| Une seule URL ralentit. | La zone DNS de ce nom |
| La phase dépasse 3 secondes et la ligne « Serveur DNS » montre un serveur de secours. | Le serveur principal, qui ne répond plus |
| La phase affiche « — ». | Une autre phase, car aucune résolution n’a eu lieu |

## Comparer les réponses et le cache

ntwrkperf ne garde aucune réponse. Le serveur DNS, lui, la conserve pendant la durée fixée par la zone. Interrogez-le deux fois de suite depuis la machine qui héberge ntwrkperf, avec votre serveur DNS et votre nom.

```bash titre="Interroger le serveur DNS deux fois"
for i in 1 2; do dig @1.1.1.1 www.boutique.example +noall +answer +stats; done
```

```text titre="Extrait d’une réponse"
www.boutique.example.  60  IN  A  192.0.2.10
;; Query time: 148 msec
```

« Query time » est le temps de réponse. Le nombre qui suit le nom est la durée restante en cache, en secondes.

| Première demande | Seconde demande | Interprétation |
|---|---|---|
| Lente | Rapide | La réponse n’était plus en cache et les serveurs de la zone tardent à la fournir. |
| Lente | Lente | Répétez avec un autre nom. S’il est lent aussi, le serveur DNS ou le réseau est en cause. |
| Rapide | Rapide | Le retard est passager. Cherchez les contrôles concernés dans les [données brutes](../donnees-brutes/fr.md). |

Comparez la durée en cache à la fréquence de l’URL. Une réponse gardée 60 secondes a souvent disparu du cache quand l’URL est contrôlée toutes les 5 minutes. Chaque contrôle attend alors une résolution complète.

Pour trouver le serveur lent, suivez la résolution depuis la racine, sans cache.

```bash titre="Suivre toute la résolution"
dig +trace +nodnssec www.boutique.example
```

Chaque étape se termine par une ligne « Received », avec le serveur interrogé et sa durée. Si la dernière étape est la plus longue, transmettez ce résultat à l’hébergeur de la zone. Si le nom est un alias (`CNAME`), répétez la commande avec le nom vers lequel il pointe.

## Contrôler l’adresse retenue

Une résolution rapide peut donner une adresse éloignée ou un serveur qui n’est plus utilisé. Le retard apparaît alors dans la phase TCP.

1. Dans la liste « Requêtes », cherchez une adresse IP mise en évidence. Elle diffère de celle du contrôle précédent.
2. Comparez l’heure de ce changement avec le début de la lenteur.
3. Demandez la même adresse à deux serveurs DNS.

```bash titre="Comparer deux serveurs DNS"
dig @1.1.1.1 +short www.boutique.example
dig @8.8.8.8 +short www.boutique.example
```

Deux réponses différentes sont courantes avec un CDN, qui choisit l’adresse selon l’emplacement du serveur DNS. Pour mesurer toujours le même serveur, [imposez son adresse IP](../ip-imposee/fr.md).

## Interpréter une erreur de résolution

| Erreur affichée | Signification | À vérifier |
|---|---|---|
| `no such host` | Le serveur DNS répond que le nom n’existe pas ou n’a pas d’adresse. | L’orthographe du nom. Pour un nom interne, choisissez un serveur DNS qui le connaît. |
| `server misbehaving` | Le serveur DNS a renvoyé une erreur. | Le même nom auprès d’un autre serveur, puis la zone et sa signature DNSSEC |
| « délai maximum dépassé (phase DNS) » | Aucune réponse n’est arrivée avant le délai maximum. | L’accès au port 53 du serveur DNS, en UDP et en TCP |

Si le message se termine par « étape 2 » ou plus, le nom en cause est celui d’une redirection et non celui de l’URL. L’adresse citée dans l’erreur donne ce nom.

Les serveurs de secours répondent aux deux dernières erreurs, pas à la première. [Choisir le serveur DNS](../dns-serveur/fr.md) explique comment en ajouter ou changer de serveur principal. Vérifiez ensuite la durée du contrôle suivant.
