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
| Suivre les redirections HTTP | Désactivé | Activé ou désactivé |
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

Les valeurs enregistrées servent aux URL ajoutées ensuite depuis l’administration, et à celles créées par l’API quand l’appel ne précise pas le champ. Une fois l’URL créée, ses réglages ne suivent plus les valeurs par défaut.

Pour modifier la fréquence ou les seuils d’URL existantes, ouvrez chacune d’elles ou utilisez l’API. Voir [Opérations en masse](../api-masse/fr.md).

> [!NOTE]
> Tant qu’aucune valeur n’est enregistrée ici, le formulaire et l’API diffèrent sur un point. Le formulaire propose de ne pas suivre les redirections, alors qu’une URL créée par l’API sans le champ `follow_redirects` les suit. Enregistrez cette page une fois, ou précisez le champ dans l’appel, pour obtenir le même réglage.

## Limite commune des redirections

« Nombre maximal de redirections » n’est pas une valeur proposée à l’ajout. Il s’applique à tous les contrôles des URL qui suivent les redirections, existantes ou nouvelles, dans l’administration comme dans les espaces personnels. Aucune URL ne peut le dépasser.

Avec la valeur d’origine, un contrôle envoie au plus 10 requêtes, la première puis une par redirection suivie. Au-delà, il échoue. La nouvelle valeur prend effet en moins de dix secondes, sans redémarrage.

> [!WARNING]
> Une valeur plus basse peut mettre en échec une URL dont le parcours est long. Avant de la réduire, consultez le nombre de redirections indiqué dans la liste « Requêtes » de ces URL.

[Nombre maximal de redirections](../redirections-http/fr.md#nombre-maximal-de-redirections) donne des exemples et le sens des messages d’erreur.

## Revenir aux valeurs d’origine

« Rétablir les valeurs d’origine » efface les réglages de cette page après confirmation, y compris le nombre maximal de redirections, qui revient à 9. Le bouton n’apparaît que si des valeurs ont été enregistrées.
