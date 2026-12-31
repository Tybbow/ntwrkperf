---
description: Vérifiez le point de mesure, la connexion et les définitions avant de conclure qu’un des deux outils se trompe.
tache: Comprendre l’écart entre deux outils de mesure
synonymes: [résultats différents, autre outil, écart de mesure, navigateur, curl, autre supervision, different results, other tool, Lighthouse, PageSpeed, time_starttransfer]
verifie: 2.6.11
---

Deux outils peuvent mesurer correctement le même site et afficher des durées différentes. Vérifiez les points suivants, dans cet ordre, avant de conclure à une anomalie.

## Aligner les points de mesure

Lancez l’autre outil depuis la machine qui héberge ntwrkperf, sur la même adresse et au même moment.

| À comparer | Où le lire dans ntwrkperf | Effet d’une différence |
|---|---|---|
| L’adresse IP contactée | « Adresse IP », sur la page de l’URL | Les deux outils mesurent deux serveurs. |
| Le serveur DNS | « Serveur DNS », sur la même page | Il peut fournir une autre adresse. |
| Le proxy | La phase Proxy, si son affichage est détaillé | Un outil lancé à la main n’utilise pas toujours le proxy de ntwrkperf. |

`curl` donne des durées comptées depuis le début de la requête. Calculez les écarts pour retrouver les phases.

```bash titre="Relever les durées avec curl"
curl -s -o /dev/null https://www.boutique.example/ -w '%{remote_ip} en HTTP/%{http_version}
dns=%{time_namelookup} connexion=%{time_connect} tls=%{time_appconnect}
pret=%{time_pretransfer} premier=%{time_starttransfer} total=%{time_total}\n'
```

| Phase de ntwrkperf | Calcul avec les valeurs de curl |
|---|---|
| DNS | `dns` |
| TCP | `connexion` moins `dns` |
| TLS | `tls` moins `connexion` |
| TTFB | `premier` moins `pret` |
| Téléchargement | `total` moins `premier` |

Ces calculs valent pour un accès direct, sans proxy ni redirection.

## Vérifier protocole et réutilisation

| Différence | Effet |
|---|---|
| Un navigateur réutilise ses connexions et ses fichiers en cache. | Il saute souvent les phases DNS, TCP et TLS. ntwrkperf les refait à chaque contrôle. |
| Un navigateur charge aussi les images, les styles et les scripts. | Son temps décrit la page entière. ntwrkperf mesure une seule réponse. |
| Un navigateur peut utiliser HTTP/3. | ntwrkperf s’arrête à HTTP/2. Voir [HTTP/1.1 et HTTP/2](../versions-http/fr.md). |
| La méthode, les en-têtes ou les cookies diffèrent. | Le serveur peut renvoyer une autre page, plus lourde ou plus légère. |
| Un seul des outils suit les redirections, ou les compte dans ses durées. | Il additionne plusieurs requêtes. Avec `curl -L`, `total` correspond au parcours complet et les autres valeurs à la dernière requête. Voir [Suivre les redirections HTTP](../redirections-http/fr.md). |

Comparez aussi la taille des réponses. Deux tailles éloignées indiquent souvent deux pages différentes.

## Comparer définitions et fenêtres temporelles

| Valeur | Règle de ntwrkperf |
|---|---|
| Moyenne, médiane et p95 | Contrôles réussis hors maintenance. Voir [Quelles mesures entrent dans les calculs ?](../population-latences/fr.md). |
| Disponibilité | Part des contrôles réussis, et non durée sans incident. Voir [Disponibilité](../disponibilite/fr.md). |
| Période de 24 heures | Les 24 dernières heures, et non la journée depuis minuit |
| Export « par jour » | Jours comptés en UTC |
| Période ancienne | Valeurs estimées à partir d’[agrégats](../agregats/fr.md) |

Vérifiez enfin la fréquence. Un outil qui mesure chaque minute voit des pics qu’un contrôle toutes les 5 minutes manque.

## Conclure

1. Relevez dix mesures avec chaque outil, dans la même demi-heure.
2. Comparez leurs médianes, phase par phase.
3. Si une seule phase diffère, reprenez le point qui la concerne ci-dessus.

Un écart de quelques millisecondes est normal. Voir [Unités, précision et arrondis](../precision-mesures/fr.md).
