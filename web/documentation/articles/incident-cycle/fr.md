---
description: Découvrez combien de contrôles ouvrent un incident, comment son début et sa fin sont calculés et ce qui le ferme.
tache: Comprendre quand un incident s’ouvre
synonymes: [incident, panne, coupure, interruption de service, lenteur, contrôles consécutifs, rétablissement, site en panne, hors service, suivi interrompu, timeout, délai dépassé, outage, recovery, incident 1 sur 3]
verifie: 2.6.11
---

Un incident réunit les contrôles en échec ou lents d’une même URL. Il s’ouvre après plusieurs contrôles de suite, pour ne pas réagir à une erreur isolée, et déclenche les alertes.

## Panne et lenteur

| Type | S’ouvre après | Se ferme |
|---|---|---|
| Panne | Plusieurs échecs de suite | Au premier contrôle réussi |
| Lenteur | Plusieurs contrôles réussis de suite, tous au-delà d’un seuil | Au premier contrôle sous les seuils |

Le nombre de contrôles se règle pour chaque URL avec « Incident après », de 1 à 20. Il vaut 3 par défaut et s’applique aux deux types.

Une URL n’a qu’un incident ouvert à la fois. Si une URL lente tombe en panne, l’incident de lenteur se ferme et un incident de panne s’ouvre.

## Avant la confirmation

Entre le premier échec et le troisième, l’URL est déjà « En échec », car son dernier contrôle a échoué. Aucun incident n’est ouvert et aucune alerte n’est envoyée.

La page de l’URL et la page Incidents l’indiquent, par exemple « 1 échec consécutif sur 3 », avec la cause. Si le contrôle suivant réussit, l’URL redevient « En ligne » sans laisser d’incident.

## Début, fin et durée

Le début de l’incident est l’heure du premier échec de la série, pas celle de l’alerte. La fin est l’heure du premier contrôle réussi.

Voici une URL contrôlée chaque minute.

| Heure | Contrôle | Effet |
|---|---|---|
| 10:00 | Réussi | |
| 10:01 | Échec | L’URL passe « En échec ». |
| 10:02 | Échec | |
| 10:03 | Échec | L’incident s’ouvre, avec 10:01 comme heure de début. L’alerte part. |
| 10:08 | Réussi | L’incident se ferme. Sa durée est de 7 minutes. |

Entre deux contrôles, l’état du site reste inconnu. La panne réelle a pu commencer après 10:00 et se terminer après 10:07.

## Suivi interrompu

Un incident de lenteur prend l’état « Suivi interrompu » s’il se ferme juste après un changement du périmètre de la mesure. Les nouvelles durées ne couvrent pas les mêmes requêtes que les précédentes. Elles ne prouvent donc pas que l’URL est redevenue rapide, et l’alerte envoyée le précise.

Si les nouvelles durées dépassent aussi un seuil, l’incident reste ouvert. Les groupes suivent la même règle. Voir [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).

## Cas où aucun incident ne s’ouvre

| Cas | Explication |
|---|---|
| L’alerte « Panne » de l’URL est coupée | Les pannes ne sont pas suivies en incident. |
| Les alertes « Panne » et « Lenteur » sont coupées | Aucun incident n’est suivi. |
| Une maintenance est en cours, détectée ou planifiée | Les contrôles n’ouvrent et ne ferment rien. |
| Le réseau du service de collecte est coupé | Les échecs sont écartés. Voir [Alertes du système et panne du réseau de mesure](../alertes-systeme/fr.md). |

Une lenteur est notée en incident dès que l’une des deux cases est cochée. Elle n’envoie une alerte que si « Lenteur » l’est. Mettre une URL en pause ferme son incident ouvert.

## Consulter les incidents

La page « Incidents » liste les pannes et les lenteurs de la période choisie, pour les URL et pour les groupes. Vous pouvez la filtrer par domaine et par état, « En cours » ou « Résolus ». Les incidents au suivi interrompu figurent parmi les résolus. La colonne « Détail » donne la cause.

| Cause affichée | Signification |
|---|---|
| « délai maximum dépassé (phase TLS) » | Le délai maximum a été atteint pendant cette phase. Les e-mails, l’API et les exports écrivent `timeout`. |
| « … (phase DNS, étape 2) » | L’URL redirige, et la phase a échoué à la deuxième requête du parcours. |
| « statut 503 » | Le serveur a répondu avec un code qui n’était pas attendu. |
| « Au-delà du seuil : TTFB » | Cette phase a dépassé son seuil. |
| « Temps de réponse inhabituel » | Le temps total dépasse nettement le temps habituel de l’URL. |

Les incidents restent enregistrés après la suppression des mesures brutes.

Pour régler ce qui déclenche une lenteur, voir [Régler les seuils de lenteur](../seuils/fr.md). Les incidents d’un groupe suivent ses [règles ET / OU](../regles-et-ou/fr.md).
