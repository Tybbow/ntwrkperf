---
description: Découvrez les phases d’une requête HTTPS, dans l’ordre où ntwrkperf les mesure, pour situer une lenteur.
tache: Comprendre le découpage d’une requête en phases
synonymes: [phases, cascade, latence, temps de réponse, temps total]
verifie: 2.6.11
---

Chaque contrôle d’une adresse HTTPS passe par les mêmes étapes, de la résolution du nom au téléchargement. La phase la plus longue indique où commencer la recherche.

```figure
type: cascade
legende: Dans cet exemple, seule l’attente du premier octet (TTFB) dépasse son seuil de 100 ms. Les autres phases restent sous le leur.
phases: { dns: 8, connect: 14, tls: 31, ttfb: 214, download: 22 }
seuils: { dns: 50, connect: 50, tls: 100, ttfb: 100, download: 100 }
total: 291
```

## L’ordre des phases

Les phases se succèdent dans l’ordre de ce tableau.

| Phase | Ce qui est mesuré | En savoir plus |
|---|---|---|
| DNS | La traduction du nom de domaine en adresse IP, par le serveur DNS configuré. | [Résolution DNS](../phase-dns/fr.md) |
| Connexion | L’ouverture de la connexion TCP avec le serveur, ou avec le proxy s’il y en a un. | [Connexion TCP](../phase-tcp/fr.md) |
| Proxy | La réponse du proxy à la demande `CONNECT`. Cette phase n’existe que pour une adresse HTTPS contrôlée à travers un proxy. | [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md) |
| TLS | La négociation du chiffrement avec le site. | [Négociation TLS](../phase-tls/fr.md) |
| TTFB | L’attente entre la fin de l’envoi de la requête et le premier octet de la réponse. | [Attente du premier octet](../phase-ttfb/fr.md) |
| Téléchargement | La lecture de la réponse, du premier au dernier octet lu. L’interface affiche cette phase sous le nom « Download ». | [Téléchargement et taille de la réponse](../phase-telechargement/fr.md) |

## Temps total

Le temps total est mesuré à part, du début à la fin de la requête. Il est très proche de la somme des phases, sans lui être toujours égal. L’envoi d’un corps volumineux et les courts intervalles entre deux phases n’appartiennent à aucune phase.

Chaque contrôle ouvre une connexion neuve. Les phases DNS, Connexion et TLS sont donc mesurées à chaque fois, comme pour un premier visiteur. Le cache d’un serveur DNS ou d’un CDN peut toutefois raccourcir certaines phases.

## Redirections

Quand l’URL redirige vers une autre adresse, chaque phase additionne les durées de toutes les requêtes nécessaires. L’attente de la réponse de redirection est comptée dans le TTFB. Le code HTTP et l’adresse IP affichés sont ceux de la dernière réponse.

## Phase à zéro ou absente

Une phase à zéro correspond souvent à une étape qui n’a pas eu lieu.

| Ce que vous voyez | Explication |
|---|---|
| DNS à zéro | L’URL a une adresse IP imposée, ou son adresse contient déjà une adresse IP. |
| TLS à zéro | L’adresse commence par `http://`. La requête n’est pas chiffrée. |
| « — » à la place d’une durée | La requête s’est arrêtée avant cette phase. La mention « bloqué ici » désigne la dernière phase atteinte. |

## Situer une lenteur

Une phase élevée indique où le temps est passé. Elle ne suffit pas à prouver la cause. Un TTFB élevé, par exemple, comprend le travail du serveur, mais aussi un aller-retour réseau et le passage par un éventuel CDN.

Pour poursuivre l’examen, suivez [Analyser une lenteur](../cas-lenteur/fr.md).
