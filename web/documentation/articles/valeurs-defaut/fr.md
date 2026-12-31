---
description: Choisissez la fréquence, le délai, les redirections et les alertes proposés à l’ajout d’une URL, et la limite de redirections commune à toutes.
tache: Changer les réglages proposés à l’ajout d’une URL
synonymes: [fréquence par défaut, délai par défaut, réglages par défaut, changer la fréquence, intervalle, modèle, préremplir, redirections par défaut, nombre maximal de redirections, limite de redirections, périmètre de la mesure, default interval, maximum redirects]
verifie: 2.6.11
---

Les valeurs par défaut préremplissent le formulaire d’ajout d’une URL. Réglez-les avant d’ajouter une série d’URL. Elles ne modifient pas les URL existantes, à l’exception du nombre maximal de redirections.

## Modifier les valeurs

1. Ouvrez « Paramètres > Surveillance > Valeurs par défaut ».
2. Dans l’onglet « Requête », choisissez la fréquence, le délai maximum, les redirections et les en-têtes de navigateur.
3. Dans l’onglet « Alertes », choisissez les alertes, le nombre de contrôles avant un incident et les seuils.
4. Choisissez « Enregistrer ».

| Réglage | Valeur d’origine | Valeurs acceptées |
|---|---|---|
| Fréquence | 300 secondes | de 5 à 86 400 secondes |
| Délai maximum | 10 secondes | de 1 à 300 secondes |
| Suivre les redirections HTTP | Activé | Activé ou désactivé |
| Périmètre de la mesure | Parcours complet, redirections comprises | Parcours complet, redirections comprises, ou requête finale uniquement |
| Nombre maximal de redirections, pour toutes les URL | 9 | de 1 à 10 |
| En-têtes de navigateur | Envoyés | Envoyés ou non |
| Alerter les pannes | Activé | Activé ou désactivé |
| Alerter aussi les lenteurs | Désactivé | Activé ou désactivé |
| Incident après N contrôles consécutifs | 3 | de 1 à 20 |
| Seuils par phase et total | Aucun | Durée en millisecondes |

« Périmètre de la mesure » s’affiche quand les redirections sont suivies. [Suivre les redirections HTTP](../redirections-http/fr.md) explique comment choisir.

La fréquence a un effet direct sur la taille de la base. [Stockage et ressources PostgreSQL](../base-donnees/fr.md) donne le volume à prévoir.

## URL concernées

Les mêmes valeurs s’appliquent à toutes les URL ajoutées ensuite, quel que soit le moyen utilisé.

| Moyen | Usage des valeurs par défaut |
|---|---|
| Formulaire de l’administration | Elles préremplissent les champs, que vous pouvez modifier avant d’ajouter l’URL. |
| [« Mes URL »](../espaces/fr.md) | Elles préremplissent aussi les champs. La fréquence proposée ne descend pas sous le minimum des espaces. |
| API et [import CSV](../url-import-csv/fr.md) | Elles remplacent les champs absents de l’appel. Une valeur présente l’emporte toujours, même `false`. |

Une fois l’URL créée, ses réglages ne suivent plus les valeurs par défaut.

Pour modifier la fréquence ou les seuils d’URL existantes, ouvrez chacune d’elles ou utilisez l’API. Voir [Opérations en masse](../api-masse/fr.md).

> [!NOTE]
> Une mise à jour de ntwrkperf conserve les valeurs enregistrées ici. Si un administrateur a désactivé le suivi des redirections, il reste désactivé. Une installation qui n’a jamais enregistré ces valeurs utilise celles d’origine.

## Limite commune des redirections

« Nombre maximal de redirections » n’est pas une valeur proposée à l’ajout. Il s’applique à tous les contrôles des URL qui suivent les redirections, existantes ou nouvelles, dans l’administration comme dans les espaces personnels. Aucune URL ne peut le dépasser.

Avec la valeur d’origine, un contrôle envoie au plus 10 requêtes, la première puis une par redirection suivie. Au-delà, il échoue. La nouvelle valeur prend effet en moins de dix secondes, sans redémarrage.

> [!WARNING]
> Une valeur plus basse peut mettre en échec une URL dont le parcours est long. Avant de la réduire, consultez le nombre de redirections indiqué dans la liste « Requêtes » de ces URL.

[Nombre maximal de redirections](../redirections-http/fr.md#nombre-maximal-de-redirections) donne des exemples et le sens des messages d’erreur.

## Revenir aux valeurs d’origine

« Rétablir les valeurs d’origine » efface les réglages de cette page après confirmation, y compris le nombre maximal de redirections, qui revient à 9. Le bouton n’apparaît que si des valeurs ont été enregistrées.
