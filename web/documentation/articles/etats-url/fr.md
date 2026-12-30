---
description: Découvrez ce que signifient les six états, à quel moment ils changent et comment se calcule l’état d’un domaine ou d’un groupe.
tache: Comprendre l’état affiché d’une URL
synonymes: [en ligne, hors ligne, lent, en échec, sans données, en pause, en maintenance, couleur, vert, jaune, orange, rouge, violet, gris, pastille, statut, offline, status colours]
verifie: 2.6.11
---

L’état résume les derniers contrôles d’une URL. Il ne dépend pas de la période choisie en haut de la page.

## Les six états d’une URL

| État | Condition |
|---|---|
| {etat:up} En ligne | Le dernier contrôle a réussi, sans lenteur répétée. |
| {etat:degraded} Lent | Les derniers contrôles ont réussi, mais ont tous dépassé un seuil. Leur nombre se règle pour chaque URL et vaut 3 par défaut. |
| {etat:down} En échec | Le dernier contrôle a échoué. Un seul échec suffit. |
| {etat:maintenance} Maintenance | Une maintenance planifiée est en cours, ou la dernière réponse contient le terme de maintenance de l’URL. |
| {etat:nodata} Sans données | Aucun contrôle récent n’est disponible. |
| {etat:paused} En pause | La surveillance de l’URL est suspendue. |

La pause l’emporte sur tous les autres états. La maintenance planifiée vient ensuite, quel que soit le résultat des contrôles.

> [!NOTE]
> « En échec » ne veut pas dire qu’une alerte est partie. L’incident ne s’ouvre qu’après plusieurs échecs de suite. Voir [Ouverture et fermeture d’un incident](../incident-cycle/fr.md).

## Quand une URL passe « Sans données »

Une URL n’a pas encore de données juste après son ajout. Elle perd ensuite son état quand le dernier contrôle est trop ancien. Le délai vaut deux fois la fréquence, plus le délai maximum, plus 30 secondes. Avec une fréquence de 300 secondes et un délai de 10 secondes, l’état change donc après 640 secondes, soit un peu moins de 11 minutes.

Après une maintenance planifiée qui suspendait les contrôles, l’URL reste « Sans données » jusqu’au premier contrôle.

Cet état n’est ni une panne, ni une preuve que le site fonctionne. Voir [Mesures absentes ou graphique interrompu](../cas-mesures-absentes/fr.md).

## Couleurs selon l’affichage

| Affichage | En ligne | Lent | En échec | Maintenance | Sans données et En pause |
|---|---|---|---|---|---|
| Liste et grille | Pastille verte | Pastille jaune | Pastille rouge | Carré violet | Contour gris, en tirets sans données |
| Ruche | Fond et contour verts | Contour jaune | Contour rouge | Fond et contour violets | Fond et contour gris |
| Favicons | Contour vert | Contour jaune | Contour rouge | Contour violet | Tuile assombrie |
| Carte | Coche verte | Point d’exclamation jaune | Croix rouge | Clé violette | Symbole gris différent pour chacun |

Les barres d’historique suivent une autre règle, car elles portent sur une période. Voir [Barres d’historique](../historique/fr.md).

## État d’un domaine

Un domaine prend l’état de son URL la plus dégradée, dans l’ordre suivant.

1. En échec
2. Lent
3. Sans données
4. En ligne
5. Maintenance
6. En pause

Un domaine n’affiche donc « Maintenance » que si ses autres URL sont toutes en maintenance ou en pause. Si une URL est en maintenance et une autre en ligne, le domaine reste « En ligne ».

## État d’un groupe

L’état d’un groupe dépend de ses règles ET / OU. Il peut rester « En ligne » alors qu’un de ses domaines est en échec. Voir [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md).
