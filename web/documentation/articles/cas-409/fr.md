---
description: Reconnaissez une URL déjà surveillée ou une page d’accueil déjà choisie, puis corrigez la demande.
tache: Corriger une erreur 409 à l’ajout d’une URL
synonymes: ['409', déjà surveillée, doublon, conflit, refusé]
verifie: 2.6.11
---

Le code 409 signale un conflit avec une URL déjà enregistrée. La demande refusée ne modifie aucune donnée existante.

## URL déjà surveillée

```text titre="Message affiché"
Cette URL est déjà surveillée : « Accueil » (n° 4Do8O5NmrP)
```

ntwrkperf refuse une URL quand cinq éléments sont identiques à ceux d’une autre URL du site ou du même espace.

- L’adresse
- La méthode HTTP
- Le corps de requête
- L’adresse IP imposée
- La version IP

Le nom, les en-têtes et le code attendu ne comptent pas. Le message indique le nom et l’identifiant de l’URL existante.

1. Dans l’administration, ouvrez « URL surveillées ».
2. Recherchez le nom indiqué dans le message.
3. Choisissez « Modifier » pour changer sa fréquence, son délai ou ses vérifications.

Pour contrôler la même adresse sur un autre serveur, renseignez « IP à contacter ». Les deux URL sont alors distinctes. Voir [Identifier un serveur lent derrière un répartiteur](../cas-repartiteur/fr.md).

## Page d’accueil déjà choisie

```text titre="Message affiché"
Ce domaine a déjà une page d'accueil : « Accueil » (n° 4Do8O5NmrP). Retirez-lui d'abord ce statut.
```

Un domaine n’a qu’une page d’accueil, dont la disponibilité représente celle du site. Pour en choisir une autre, libérez d’abord ce statut.

1. Ouvrez l’URL indiquée dans le message, puis choisissez « Modifier ».
2. Décochez « Page d’accueil du domaine » et enregistrez.
3. Recommencez l’ajout avec la case cochée.

## Autres refus

Ces refus portent le code 400. Le message désigne la valeur à corriger.

| Message | Correction |
|---|---|
| `url invalide (http:// ou https:// et un hôte requis)` | Saisissez l’adresse complète, avec `http://` ou `https://`. |
| `interval_seconds doit être entre 5 et 86400 (un jour)` | Indiquez une fréquence comprise entre 5 et 86 400 secondes. |
| `timeout_seconds doit être entre 1 et 300` | Indiquez un délai maximum compris entre 1 et 300 secondes. |

Pour les erreurs reçues par un script, voir [Erreurs et limites de l’API](../api-erreurs/fr.md).
