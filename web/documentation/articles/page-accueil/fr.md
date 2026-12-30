---
description: Désignez la page dont la disponibilité représente celle du site et choisissez l’icône affichée pour le domaine.
tache: Choisir la page d’accueil ou l’icône d’un domaine
synonymes: [favicon, icône, logo, accueil du domaine, page de référence, image du site, home page]
verifie: 2.6.11
---

La page d’accueil donne la disponibilité affichée pour tout le domaine. L’icône identifie le site dans les listes. Ces deux réglages se trouvent dans le formulaire de chaque URL, dans l’administration.

## Désigner la page d’accueil

1. Dans « URL surveillées », choisissez « Modifier » sous l’URL qui représente le mieux le site.
2. Cochez « Page d’accueil du domaine ».
3. Choisissez « Enregistrer ».

La mention « accueil » apparaît à côté du nom de l’URL dans la liste. La disponibilité du domaine devient celle de cette seule page dans les listes. Les [fichiers de rapport](../rapport-fichiers/fr.md) continuent de donner celle de chaque URL.

| Situation | Disponibilité du domaine |
|---|---|
| Une page d’accueil est désignée | Celle de cette page |
| Aucune page d’accueil | Moyenne de toutes les URL du domaine, avec le même poids pour chacune |
| La page d’accueil n’a aucune mesure sur la période | Inconnue, même si d’autres URL ont des mesures |

Ce réglage ne change pas l’état du domaine. Si une autre URL échoue, le domaine passe « En échec » alors que sa disponibilité peut rester à 100 %.

## Changer de page d’accueil

Un domaine n’a qu’une page d’accueil. Ouvrez d’abord l’ancienne, décochez la case et enregistrez. Cochez-la ensuite sur la nouvelle.

Dans l’ordre inverse, l’enregistrement est refusé avec « Ce domaine a déjà une page d’accueil », suivi du nom et du numéro de l’URL à modifier.

## Recherche automatique de l’icône

À l’ajout d’une URL, ntwrkperf cherche l’icône du site. La recherche part du serveur, avec le même serveur DNS que les contrôles, et fonctionne donc aussi pour un site interne.

Elle consulte la page d’accueil du site, le manifeste de l’application web, puis `/favicon.ico` et `/apple-touch-icon.png`. Un sous-domaine sans icône prend celle de son domaine parent. Parmi les images trouvées, ntwrkperf garde la plus nette et préfère un format vectoriel.

Une icône trouvée est vérifiée de nouveau chaque semaine. Un site sans icône est consulté chaque jour. Dans l’affichage « Favicons », deux lettres du nom remplacent l’icône absente.

Dans le formulaire, « Chercher le favicon » relance la recherche. Un message précise la raison d’un échec, par exemple un site qui répond 403 ou une page de protection contre les robots.

## Donner sa propre icône

1. Dans « Icône du domaine (facultatif) », saisissez l’adresse d’une image.
2. Choisissez « Vérifier l’icône ». L’image s’affiche, ou le message indique pourquoi elle est refusée.
3. Enregistrez l’URL.

L’image doit être au format PNG, ICO, SVG, GIF, JPEG ou WebP et peser 512 Kio au plus. ntwrkperf en garde une copie. La recherche automatique ne la remplace jamais. Pour revenir à la recherche automatique, videz le champ et enregistrez.

L’icône est commune à toutes les URL du domaine.

## Icône d’un domaine de « Mes URL »

Un compte ne peut pas saisir l’adresse d’une image. Il coche « Chercher l’icône du site (favicon) » à l’ajout de l’URL. La recherche se limite alors aux adresses publiques.
