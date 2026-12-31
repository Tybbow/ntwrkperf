---
description: Découvrez les phases d’une requête HTTPS, dans l’ordre où ntwrkperf les mesure, pour situer une lenteur.
tache: Comprendre le découpage d’une requête en phases
synonymes: [phases, cascade, latence, temps de réponse, temps total, état d’une phase, non exécutée, interrompue, en erreur, non attribué, tiret]
verifie: 2.6.11
---

Chaque contrôle d’une adresse HTTPS passe par les mêmes phases, de la résolution du nom au téléchargement. La plus longue indique où commencer la recherche.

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
| TCP | L’ouverture de la connexion avec le serveur, ou avec le proxy s’il y en a un. | [Connexion TCP](../phase-tcp/fr.md) |
| Proxy | La réponse du proxy à la demande `CONNECT`. Cette phase n’existe que pour une adresse HTTPS contrôlée à travers un proxy. | [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md) |
| TLS | La négociation du chiffrement avec le site. | [Négociation TLS](../phase-tls/fr.md) |
| TTFB | L’attente entre la fin de l’envoi de la requête et le premier octet de la réponse. | [Attente du premier octet](../phase-ttfb/fr.md) |
| Téléchargement | La lecture de la réponse, du premier au dernier octet lu. | [Téléchargement et taille de la réponse](../phase-telechargement/fr.md) |

## Temps total

Le temps total est mesuré à part, du début à la fin de la requête. Il est très proche de la somme des phases, sans lui être toujours égal. La préparation et l’envoi de la requête, comme les courts intervalles entre deux phases, n’appartiennent à aucune phase.

« Dernière requête » affiche cette différence à la ligne « Non attribué », sans la répartir entre les phases. Voir [Comprendre la durée totale](../duree-totale/fr.md).

Chaque requête ouvre une connexion neuve. Les phases DNS, TCP et TLS sont donc mesurées à chaque fois, comme pour un premier visiteur. Le cache d’un serveur DNS ou d’un CDN peut toutefois raccourcir certaines phases.

## Redirections

Quand l’URL suit les redirections, le périmètre de la mesure décide des requêtes comptées.

| Périmètre | Durée d’une phase |
|---|---|
| Parcours complet | La somme de ses durées à chaque étape. L’attente d’une réponse de redirection est comptée dans le TTFB. |
| Requête finale uniquement | Sa durée dans la dernière requête |

Le code HTTP et l’adresse IP affichés sont toujours ceux de la dernière requête. [Suivre les redirections HTTP](../redirections-http/fr.md) explique comment choisir le périmètre.

## État d’une phase

Une durée ne suffit pas à savoir si une phase a eu lieu. ntwrkperf enregistre donc aussi l’état de chacune.

| État | Ce que vous voyez | Exemple |
|---|---|---|
| Mesurée | Une durée, qui peut être de 0,0 ms si la phase est très courte | Une connexion à un serveur du même réseau |
| Non exécutée | « — » | La phase DNS avec une adresse IP imposée, ou la phase TLS d’une adresse en `http://` |
| Interrompue | Le temps écoulé, en rouge, avec la mention « interrompue » | Le délai maximum est atteint pendant la phase |
| En erreur | Le temps écoulé, en rouge, avec la mention « en erreur » | Le serveur refuse la connexion |
| Indisponible | « — » | La réponse a commencé avant la fin de l’envoi de la requête. Le TTFB ne peut alors pas être mesuré. |

Placez la souris sur la ligne pour lire son état. Quand une requête s’arrête, les phases suivantes ne sont pas exécutées.

Une phase peut réussir à une étape et échouer à la suivante. Avec le parcours complet, elle est alors affichée « en erreur » ou « interrompue », et sa durée réunit les deux étapes. L’erreur précise l’étape, par exemple « phase DNS, étape 2 ».

> [!NOTE]
> Les mesures enregistrées avant l’ajout de cette information n’ont pas d’état. Une phase sans durée y est affichée « — ».

## Situer une lenteur

Une phase élevée indique où le temps est passé. Elle ne suffit pas à prouver la cause. Un TTFB élevé, par exemple, comprend le travail du serveur, mais aussi un aller-retour réseau et le passage par un éventuel CDN.

Pour poursuivre l’examen, suivez [Analyser une lenteur](../cas-lenteur/fr.md).
