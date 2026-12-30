---
description: Choisissez quand un groupe passe en échec ou devient lent, puis qui reçoit son alerte.
tache: Alerter sur un groupe plutôt que sur chaque URL
synonymes: [et, ou, règle, alerte de groupe, incident de groupe, seuil de groupe, redondance, une seule alerte, trop d’alertes, any, all]
verifie: 2.6.11
---

Un groupe a son propre état, calculé à partir de ses domaines. Deux règles successives le déterminent. Elles servent à ne recevoir une alerte que si l’ensemble est réellement touché, par exemple quand deux serveurs se remplacent.

## Les deux règles

| Règle | OU | ET |
|---|---|---|
| Un domaine est en échec quand | une de ses URL l’est | toutes ses URL le sont |
| Le groupe est en échec quand | un de ses domaines l’est | tous ses domaines le sont |

Les mêmes règles existent pour la lenteur et se choisissent séparément. À la création d’un groupe, les quatre règles sont sur OU.

Prenons un groupe de deux domaines. Le premier a deux URL, dont une en échec. Le second fonctionne normalement.

| Règle du domaine | Règle du groupe | État du groupe |
|---|---|---|
| OU | OU | {etat:down} En échec |
| OU | ET | {etat:up} En ligne, car le second domaine fonctionne |
| ET | OU | {etat:up} En ligne, car la seconde URL du premier domaine répond |

Une URL en échec compte aussi comme lente. Avec la règle ET pour l’échec et OU pour la lenteur, un groupe peut donc apparaître « Lent » alors qu’une de ses URL est en panne. Si les deux règles sont remplies, l’échec l’emporte.

## Ce qui n’est pas compté

Une URL en pause ou sans données n’entre pas dans le calcul. Un domaine dont aucune URL n’a d’état connu est ignoré. Une URL en maintenance garde l’état de ses derniers contrôles hors maintenance. Le début d’une intervention ne déclenche donc rien et ne ferme rien.

## Cas des sous-groupes

Un sous-groupe compte comme un seul membre, quel que soit son nombre de domaines. Son état dépend de ses propres règles, même si ses alertes sont désactivées. Un groupe réglé sur ET n’est en échec que si tous ses domaines directs et tous ses sous-groupes le sont.

## Activer les alertes d’un groupe

1. Dans l’administration, ouvrez « Groupes ».
2. Choisissez « Alertes » à côté du groupe.
3. Cochez « Alerter quand le groupe est en panne », « Alerter quand le groupe est lent », ou les deux.
4. Choisissez les règles, puis « Enregistrer les alertes ».

Les règles s’appliquent à l’état affiché même si aucune alerte n’est cochée.

> [!NOTE]
> L’état affiché change dès le premier contrôle en échec. L’alerte attend que l’URL ait échoué autant de fois de suite que son réglage « Incident après », soit 3 contrôles par défaut. Un groupe peut donc apparaître « En échec » quelques minutes sans qu’aucune alerte ne parte.

## Destinataires des alertes

L’incident du groupe apparaît dans la page Incidents et dans la cloche. L’alerte part vers trois destinations.

- Les abonnés du groupe, ou d’un groupe qui le contient
- Les abonnés à tous les domaines
- Les [connecteurs](../connecteurs/fr.md) associés au groupe, à un groupe qui le contient ou à tous les domaines

## Éviter les doubles alertes

Les alertes d’un groupe et celles de ses URL sont indépendantes. Une même panne peut donc produire les deux. Pour ne garder que celle du groupe, décochez « Panne » et « Lenteur » sur ses URL. [Régler les alertes de plusieurs URL](../alertes-plusieurs-url/fr.md) le fait en une fois.

« Paramètres > Notifications > Alertes par groupe » affiche les règles de chaque groupe, les alertes que ses URL envoient de leur côté et tous les destinataires. Cette page signale les doubles alertes possibles.

Pour comprendre l’état d’un groupe au moment où il change, ouvrez [la carte](../carte/fr.md) et sa fenêtre « Pourquoi cet état ? ».
