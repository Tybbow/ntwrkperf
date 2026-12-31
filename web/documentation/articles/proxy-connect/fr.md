---
description: Distinguez le temps passé par le proxy de celui du site surveillé, et choisissez la façon de l’afficher.
tache: Comprendre le temps du proxy
synonymes: [CONNECT, temps proxy, tunnel, phase proxy, '407']
verifie: 2.6.11
---

Quand les contrôles passent par un [proxy de sortie](../proxy-sortie/fr.md), une partie du temps mesuré vient de ce proxy et non du site.

```figure
type: proxy
legende: La même requête selon l’affichage choisi. Les durées enregistrées ne changent pas.
phases: { dns: 4, connect: 18, proxy: 146, tls: 38, ttfb: 92, download: 11 }
total: 312
```

## Ce qui est mesuré

1. ntwrkperf résout le nom du proxy. La phase DNS correspond à cette résolution, pas à celle du site.
2. Il ouvre une connexion TCP avec le proxy. La phase TCP correspond à cette ouverture.
3. Pour une adresse HTTPS, il envoie la demande `CONNECT`. La phase Proxy va de la fin de la connexion à la réception des en-têtes de la réponse du proxy.
4. La négociation TLS avec le site commence ensuite, à travers le tunnel ouvert par le proxy.

Pendant la phase Proxy, le proxy résout le nom du site et s’y connecte. ntwrkperf ne peut pas séparer ces deux opérations. Avec un proxy en `https://`, la négociation TLS avec le proxy est comprise dans cette phase.

Quand un test suit des redirections ou échoue, « Détail des redirections » ou « Détail de la requête » sépare ces durées pour chaque étape.

| Ligne du détail | Ce qui est mesuré |
|---|---|
| Connexion TCP au proxy | L’ouverture de la connexion avec le proxy |
| Négociation TLS avec le proxy | Le chiffrement entre ntwrkperf et un proxy en `https://` |
| Réponse du proxy à la demande CONNECT | L’attente entre la demande de tunnel et la réponse du proxy |

La colonne TLS du tableau reste celle du site, à travers le tunnel.

## Les trois affichages

Dans « Paramètres > Surveillance > Proxy », le réglage « Affichage des temps du proxy » propose trois choix.

| Affichage | Ce que montrent les graphiques et les tableaux |
|---|---|
| « Détaillé » | La connexion au proxy et sa réponse sont deux phases distinctes, TCP et Proxy. |
| « Proxy » (par défaut) | Les deux durées sont réunies dans la phase Proxy. |
| « Aucun » | Les deux durées sont réunies dans une phase nommée Connexion, qui remplace la phase TCP. |

Les deux durées sont toujours enregistrées séparément. Vous pouvez changer d’affichage sans perdre de données. Pour comparer deux périodes, choisissez « Détaillé ».

## Effet sur les seuils

Le seuil TCP s’applique à la somme de la connexion et de la réponse du proxy, quel que soit l’affichage. Un dépassement est annoncé sous le nom « TCP et proxy ». Si vous activez un proxy, relevez les nouvelles durées avant de conserver un seuil fixé sans proxy.

## Lire une valeur élevée

Une phase Proxy élevée indique que le proxy a tardé à ouvrir le tunnel. Le délai peut venir du proxy, de sa résolution DNS ou de sa connexion au site.

1. Comparez avec une autre URL HTTPS contrôlée à travers le même proxy.
2. Si les deux phases Proxy augmentent au même moment, examinez d’abord le proxy et ses journaux.
3. Si une seule URL est concernée, vérifiez depuis le proxy l’accès à ce site.

## Réponses du proxy en erreur

| Code | Signification | Action |
|---|---|---|
| 407 | Le proxy refuse les identifiants. | Vérifiez « Utilisateur » et « Mot de passe » dans les réglages du proxy. |
| 403 | Le proxy interdit la destination. | Autorisez le site sur le proxy, ou ajoutez son nom à « Hôtes exclus » s’il est joignable directement. |
| 502, 503 ou 504 | Le proxy n’a pas pu joindre le site. | Vérifiez depuis le proxy la résolution du nom et l’ouverture du port. |

« Tester le proxy » demande un tunnel et affiche la réponse reçue. Utilisez ce test après chaque changement.
