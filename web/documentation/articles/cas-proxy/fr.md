---
description: Mesurez la même adresse avec et sans le proxy de sortie, puis isolez la connexion au proxy et sa réponse à la requête CONNECT.
tache: Isoler le temps ajouté par le proxy
synonymes: [temps proxy, délai du proxy, accès direct, CONNECT, sans proxy, proxy lent]
verifie: 2.6.11
---

Comparez un accès direct et un accès par le proxy de sortie pour savoir quelle part du délai vient du proxy. Cette comparaison demande que le serveur ntwrkperf puisse joindre le site des deux façons.

## Créer une URL par le proxy et une URL avec une IP imposée

Une URL avec une IP imposée ne passe jamais par le proxy. Vous pouvez donc mesurer les deux chemins au même moment, avec deux URL.

1. Dans « Paramètres > Surveillance > Proxy », réglez « Affichage des temps du proxy » sur « Détaillé ».
2. Ajoutez l’adresse du site sans remplir « IP à contacter ». Ses contrôles passent par le proxy.
3. Ajoutez la même adresse avec l’IP du site dans « Connexion > IP à contacter ». Ses contrôles partent directement.
4. Donnez la même fréquence aux deux URL et un nom qui indique le chemin suivi.

> [!WARNING]
> Vérifiez que le site ne figure pas dans « Hôtes exclus ». Dans ce cas, les deux URL suivraient le chemin direct.

## Isoler la connexion et la réponse CONNECT

Les phases ne désignent pas la même étape selon le chemin. Ce tableau vaut pour une adresse en `https://`.

| Phase | Par le proxy | Accès direct |
|---|---|---|
| DNS | Résolution du nom du proxy | Aucune, l’adresse est imposée |
| Connexion | Connexion TCP au proxy | Connexion TCP au site |
| Proxy | Réponse à la requête `CONNECT`, qui comprend la résolution du nom et la connexion au site faites par le proxy | Aucune |
| TLS | Négociation avec le site, à travers le tunnel | Négociation avec le site |
| TTFB | Attente du premier octet, à travers le tunnel | Attente du premier octet |

La phase Connexion par le proxy indique le temps nécessaire pour joindre le proxy. La phase Proxy indique le temps qu’il met à ouvrir le tunnel. ntwrkperf ne peut pas séparer, dans cette phase, le travail du proxy et sa connexion au site.

## Interpréter les écarts de trajet

Comparez la médiane de chaque phase sur la même période de plusieurs heures.

| Ce que vous constatez | Interprétation |
|---|---|
| Connexion élevée par le proxy | Le trajet entre ntwrkperf et le proxy est long, ou le proxy tarde à accepter la connexion. |
| Proxy élevé, connexion directe rapide | Le délai vient du proxy, de sa résolution DNS ou de son propre trajet vers le site. |
| Proxy et connexion directe élevés | Le site est lui-même lent à accepter une connexion. |
| TTFB plus élevé par le proxy, TLS comparable | Vérifiez si le proxy inspecte le trafic chiffré. |

Un écart ne prouve pas à lui seul la cause. Confirmez-le avec les journaux du proxy, sur les mêmes heures. [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md) décrit chaque mesure en détail.
