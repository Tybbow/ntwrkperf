---
description: Indiquez un terme présent sur votre page de maintenance pour que ntwrkperf la reconnaisse sans ouvrir d’incident.
tache: Reconnaître une page de maintenance
synonymes: [mot de maintenance, terme de maintenance, page de maintenance, 503, travaux en cours, maintenance page, site en travaux, bientôt de retour]
verifie: 2.6.11
---

Quand votre site affiche une page de maintenance, ntwrkperf peut la reconnaître à un terme qu’elle contient. L’URL passe alors en maintenance, quel que soit le code HTTP reçu.

## Choisir un terme

1. Modifiez l’URL et ouvrez la partie « Réponse attendue ».
2. Dans « Maintenance », saisissez un terme qui figure sur la page de maintenance et sur aucune page normale.
3. Enregistrez.

| Terme | Convient |
|---|---|
| `Site en maintenance, de retour à` | Oui. La phrase n’existe que sur cette page. |
| `maintenance` | Rarement. Le mot peut figurer dans un menu, un article ou un script. |

La recherche porte sur le texte reçu, sans tenir compte des majuscules. Elle s’arrête à la taille maximale lue, 10 Mio par défaut. Le terme compte 200 caractères au plus.

> [!NOTE]
> Le texte ajouté par JavaScript après le chargement de la page n’est pas vu. Vérifiez que le terme figure dans le code source de la page.

## Vérifier la règle

Choisissez « Tester sans enregistrer » pendant que le site affiche sa page normale. Le résultat ne doit pas mentionner de maintenance. Si vous pouvez afficher la page de maintenance, recommencez le test. Le résultat commence alors par « En maintenance ».

## Ce que change la détection

| Élément | Pendant la détection |
|---|---|
| État de l’URL | « En maintenance », en violet, dès le premier contrôle concerné |
| Incidents et alertes | Aucun incident ne s’ouvre et aucun ne se ferme |
| Autres vérifications | Non effectuées pour ce contrôle |
| Disponibilité | Contrôle compté dans la part « Maintenance » |
| Durées | Exclues des moyennes et du p95, visibles sur la courbe |

La maintenance se termine au premier contrôle dont la réponse ne contient plus le terme. Voir [Effets sur les mesures et les alertes](../maintenance-effets/fr.md).

## Consulter la page reçue

ntwrkperf conserve la page de chaque contrôle en maintenance. Ouvrez-la depuis le tableau des requêtes, sur la page de l’URL. Voir [Examiner une réponse HTTP enregistrée](../cas-page/fr.md).

## Choisir entre détection et planification

| | Détectée | Planifiée |
|---|---|---|
| Déclenchement | Le terme figure dans la réponse | Une date et une heure |
| Site qui ne répond plus | Compté comme un échec | Pas d’incident pendant la plage |
| Réglage | Une fois, dans la fiche de l’URL | Pour chaque intervention, ou en série |

Les deux se complètent. Pour une intervention qui coupe complètement le site, voir [Planifier une maintenance](../maintenance-planifier/fr.md).
