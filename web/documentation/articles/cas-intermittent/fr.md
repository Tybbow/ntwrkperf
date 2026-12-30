---
description: Retrouvez les contrôles à l’origine d’un pic, cherchez leur point commun et vérifiez que la fréquence permet de conclure.
tache: Expliquer des pics de latence isolés
synonymes: [pic, pics de latence, lenteur ponctuelle, lenteur aléatoire, par moments, de temps en temps, instable, spike, intermittent, random slowness, paquet perdu, retransmission, ralentissement soudain]
verifie: 2.6.11
---

Suivez ces étapes quand le graphique montre des pics alors que la plupart des contrôles restent rapides.

## Repérer les pics

1. Ouvrez la page de l’URL et choisissez une période de 24 heures ou de 7 jours.
2. Dans « Latence par phase », affichez « Maximum » en plus de « Moyenne ».
3. Relevez les heures où le maximum s’éloigne nettement de la moyenne.

La moyenne d’une tranche peut masquer un contrôle lent parmi d’autres. Le [p95](../p95/fr.md) reste stable tant que les contrôles lents représentent moins de 5 % du total.

## Isoler les contrôles bruts

1. Choisissez « Données brutes » pour afficher un point par contrôle.
2. Sélectionnez une plage autour d’un pic. « Statistiques de la sélection » donne alors le nombre de contrôles et leurs durées.
3. Dans la légende, cliquez sur une phase pour l’afficher seule, et cherchez celle qui augmente.
4. Dans la liste « Requêtes », notez l’heure, l’adresse IP et les phases de chaque contrôle lent.

Comparez ensuite plusieurs pics entre eux.

| Point commun | Piste à vérifier |
|---|---|
| La même heure chaque jour | Une tâche planifiée, une sauvegarde ou un pic de fréquentation |
| Un intervalle régulier | Un cache qui expire ou une tâche répétée |
| La même adresse IP | Un serveur précis. Voir [Identifier un serveur lent derrière un répartiteur](../cas-repartiteur/fr.md). |
| Une phase DNS d’un peu plus de 3 secondes | Le serveur DNS principal ne répond pas toujours et un secours prend le relais. |
| Une phase Connexion d’un peu plus de 1 seconde | Le premier paquet s’est perdu et le système l’a renvoyé une seconde plus tard. Examinez le réseau ou la charge du serveur. |
| Le même moment sur des sites sans lien entre eux | Le réseau ou la charge du serveur ntwrkperf |

## Vérifier la fréquence et les lacunes

Un contrôle toutes les 5 minutes ne voit qu’une partie des lenteurs brèves. Trois pics dans la journée peuvent correspondre à un ralentissement bien plus fréquent.

- Demandez à l’administrateur de réduire l’intervalle de cette URL, par exemple à 30 secondes, pendant la durée de l’analyse. Rétablissez ensuite la fréquence habituelle.
- Cherchez les interruptions de la courbe. Elles signalent des contrôles absents, pas des contrôles rapides.
- Une lenteur isolée n’ouvre aucun incident, car il faut plusieurs contrôles lents de suite. L’absence d’incident ne prouve donc pas l’absence de pics.

[Ce qu’un contrôle périodique peut détecter](../limites-sondage/fr.md) précise ces limites.

## Conserver les mesures

Les mesures brutes sont supprimées après 40 jours par défaut. Pour garder les contrôles lents, choisissez une période dans « Exporter », puis « Exporter en CSV ». Les périodes de 24 heures ou moins contiennent chaque requête.

Une fois la phase identifiée, poursuivez avec [Analyser une lenteur](../cas-lenteur/fr.md) ou, pour le TTFB, avec [Expliquer un délai élevé avant le premier octet](../cas-ttfb/fr.md).
