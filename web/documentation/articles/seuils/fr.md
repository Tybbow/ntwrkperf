---
description: Fixez un temps maximal par phase, ou laissez ntwrkperf comparer chaque URL à son temps de réponse habituel.
tache: Être alerté quand un site ralentit
synonymes: [seuil, sensibilité, temps habituel, faux positif, fausse alerte, trop d’alertes, limite, écart minimal, lenteur, au-delà du seuil, temps de réponse inhabituel, false positive, too many alerts, sensitivity, threshold]
verifie: 2.6.11
---

Un contrôle est considéré comme lent s’il réussit mais dépasse un seuil. Vous pouvez fixer ces seuils vous-même ou laisser ntwrkperf les calculer.

## Choisir une méthode

| Méthode | Quand l’utiliser |
|---|---|
| Seuils fixes | Vous connaissez la limite acceptable, par exemple 500 ms au total pour une API. |
| Temps habituel | Vous voulez être averti d’un changement, sans connaître la bonne valeur. |

Les deux se combinent. Une URL sans seuil Total et dont l’alerte « Lenteur » est cochée est comparée à son temps habituel.

## Fixer un seuil par phase

1. Dans l’administration, ouvrez « URL surveillées ».
2. Choisissez « Alerte » sous l’URL.
3. Saisissez les seuils en millisecondes pour DNS, TCP, TLS, TTFB, Téléchargement ou Total. Laissez vides ceux que vous ne voulez pas surveiller.
4. Dans « Incident après », indiquez le nombre de contrôles consécutifs.
5. Cochez « Alerter aussi les lenteurs », puis enregistrez.

Le nouveau réglage est pris en compte en une dizaine de secondes. Les mesures déjà enregistrées ne changent pas, mais les graphiques et les barres d’historique utilisent les nouveaux seuils.

> [!NOTE]
> Derrière un proxy, le seuil TCP porte sur la connexion au proxy et sur sa réponse. Voir [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md).

### Seuils et redirections

Les seuils s’appliquent aux durées du périmètre choisi pour l’URL. Avec « Parcours complet, redirections comprises », un seuil TLS porte sur la somme des négociations de toutes les étapes. Avec « Requête finale uniquement », le temps des redirections n’est comparé à aucun seuil.

Un changement de périmètre ne modifie pas les seuils. Vérifiez-les, car une même valeur devient plus stricte ou plus large. Voir [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).

### Choisir une valeur

Regardez d’abord le p95 de l’URL sur 7 jours. Un seuil placé juste au-dessus du p95 serait dépassé par une requête sur vingt en temps normal. Prenez une marge, puis ajustez après quelques jours.

## Comparer au temps habituel

Pour chaque URL concernée, ntwrkperf calcule toutes les heures la médiane et le p95 des contrôles réussis des 7 derniers jours. Un contrôle est lent si son temps total dépasse cette limite.

```text titre="Calcul de la limite"
limite = médiane + le plus grand des deux :
           écart minimal
           sensibilité × (p95 − médiane)
```

Avec une médiane de 200 ms, un p95 de 300 ms et les réglages par défaut, la limite est de 200 + 300, soit 500 ms.

La comparaison commence après 24 heures de mesures et au moins 30 contrôles réussis. La page de l’URL affiche la limite calculée à la ligne « Temps habituel ». Après un changement du périmètre de la mesure, le calcul reprend avec les nouveaux contrôles et la même attente.

Un seuil Total saisi à la main remplace cette comparaison.

## Régler la sensibilité

Ces deux réglages se trouvent dans « Paramètres > Notifications > Alertes » et s’appliquent à toutes les URL.

| Réglage | Par défaut | Effet |
|---|---|---|
| Sensibilité | 3 | Une valeur plus grande réduit le nombre d’alertes. |
| Écart minimal | 300 ms | Évite de signaler une faible variation sur un site très rapide. |

## Réduire les fausses alertes

| Situation | Réglage à essayer |
|---|---|
| Des lenteurs d’un seul contrôle | Augmentez « Incident après ». |
| Une URL dont le temps varie beaucoup | Fixez un seuil Total adapté à cette URL. |
| Une page lente à heure fixe, par exemple pendant une sauvegarde | Créez une [maintenance récurrente](../maintenance-planifier/fr.md) sur ce créneau. |
| Trop d’alertes de lenteur sur l’ensemble du site | Augmentez la sensibilité ou l’écart minimal. |

Pour modifier l’alerte de plusieurs URL à la fois, voir [Régler les alertes de plusieurs URL](../alertes-plusieurs-url/fr.md).
