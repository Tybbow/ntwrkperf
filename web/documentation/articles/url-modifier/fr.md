---
description: Changez les réglages d’une URL, lancez un contrôle immédiat, suspendez sa surveillance ou supprimez-la avec son historique.
tache: Modifier, mettre en pause ou supprimer une URL
synonymes: [éditer, suspendre, reprendre, désactiver, effacer, interroger maintenant, changer la fréquence, changer l’adresse, arrêter la surveillance]
verifie: 2.6.11
---

Modifiez, suspendez ou supprimez une URL depuis « URL surveillées », dans l’administration. Les boutons se trouvent sous chaque ligne.

| Bouton | Action |
|---|---|
| Modifier | Ouvre tous les réglages de l’URL. |
| Maintenance | Planifie une intervention et affiche les précédentes. Voir [Planifier une maintenance](../maintenance-planifier/fr.md). |
| Alerte | Ouvre directement la partie « Alertes » des réglages. |
| Supprimer | Efface l’URL et son historique après confirmation. |
| Mettre en pause ou Reprendre | Suspend les contrôles ou les relance. |

Pour retrouver une URL, saisissez une partie de son nom, de son adresse ou de son domaine dans « Rechercher une URL ou un domaine ». Les boutons « En échec », « Lentes », « En pause » et « En maintenance » filtrent la liste. La recherche et le filtre restent dans l’adresse de la page, que vous pouvez partager avec un autre administrateur.

## Modifier les réglages

1. Choisissez « Modifier » sous l’URL.
2. Changez les réglages voulus. Les parties « Connexion », « Réponse attendue » et « Alertes » s’ouvrent d’un clic.
3. Choisissez « Tester sans enregistrer » pour vérifier l’effet du changement.
4. Choisissez « Enregistrer ».

Le service de collecte applique les nouveaux réglages en une dizaine de secondes, sans redémarrage, puis lance un contrôle.

Si vous changez « Suivre les redirections HTTP » ou « Périmètre de la mesure », les durées suivantes ne couvrent plus les mêmes requêtes. ntwrkperf les calcule alors à part. Voir [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).

> [!WARNING]
> L’adresse, la méthode HTTP et les codes acceptés ne se modifient pas dans l’interface. Pour les changer, supprimez l’URL et ajoutez-la de nouveau. Son historique est alors perdu.

## Interroger maintenant

En haut de la page de modification, « Interroger maintenant » lance un contrôle sans attendre le prochain. Le résultat s’affiche sous le titre et rejoint l’historique comme un contrôle planifié. L’incident éventuel s’ouvre ou se ferme au contrôle planifié suivant.

| Refus | Raison |
|---|---|
| « Une mesure vient d’être faite » | Il faut attendre 10 secondes entre deux contrôles immédiats de la même URL. |
| « Le délai maximum de cette URL est de … s » | Un contrôle immédiat n’est possible que si le délai maximum ne dépasse pas 60 secondes. |
| « Maintenance planifiée » | Les contrôles sont suspendus jusqu’à la fin de l’intervention. |

## Mettre en pause et reprendre

Choisissez « Mettre en pause » pour arrêter les contrôles d’une URL sans perdre son historique. Les requêtes cessent en une dizaine de secondes et l’URL prend l’état {etat:paused} « En pause ». Aucune nouvelle alerte n’est envoyée. Un incident encore ouvert se ferme à ce moment, car aucun contrôle ne pourrait constater le retour à la normale.

La période de pause ne contient aucune mesure. Elle ne compte ni comme disponible, ni comme indisponible. Choisissez « Reprendre » pour relancer les contrôles.

Pour une intervention dont vous connaissez la durée, préférez une maintenance planifiée. Elle se termine seule et reste visible dans l’historique. [Effets sur les mesures et les alertes](../maintenance-effets/fr.md) compare les deux solutions.

## Supprimer

1. Choisissez « Supprimer » sous l’URL ou en bas de sa page de modification.
2. Relisez le nom affiché, puis choisissez « Supprimer définitivement ».

La suppression efface l’URL, ses mesures, ses pages enregistrées et ses incidents. Le domaine disparaît avec sa dernière URL, ainsi que sa place dans les groupes et les abonnements qui le visaient.

Pour garder une trace des mesures, [exportez-les en CSV](../export-csv/fr.md) avant la suppression. Si vous hésitez, mettez l’URL en pause.

## Modifier une URL de « Mes URL »

Un compte retrouve les boutons « Modifier », « Maintenance », « Pause » et « Supprimer » à côté de chaque URL de son espace. « Interroger maintenant » se trouve en haut de la page « Modifier ». Voir [Espaces personnels et « Mes URL »](../espaces/fr.md).
