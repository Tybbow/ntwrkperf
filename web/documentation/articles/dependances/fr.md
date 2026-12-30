---
description: Déclarez qu’un groupe a besoin d’un autre pour fonctionner et repérez sur la carte les services qu’une panne peut toucher.
tache: Déclarer une dépendance entre deux groupes
synonymes: [dépendance, impact, risque lié, flèche, service amont, propagation, cascade, dependency]
verifie: 2.6.11
---

Une boutique en ligne a par exemple besoin du service qui authentifie ses clients. Une fois déclarée, cette relation aide à orienter une recherche lors d’une panne. Elle ne modifie aucune mesure ni aucune alerte.

## Déclarer une dépendance

Il faut au moins deux groupes. Voir [Créer un groupe et des sous-groupes](../groupes-creer/fr.md).

1. Dans l’administration, ouvrez « Groupes », puis descendez jusqu’à « Dépendances entre groupes ».
2. Dans « Groupe », choisissez celui qui a besoin de l’autre, par exemple « Boutique ».
3. Dans « Dépend de », choisissez l’autre groupe, par exemple « Authentification ».
4. Ajoutez un libellé si la raison n’est pas évidente, par exemple « jetons d’accès ».
5. Laissez « Indispensable » coché si le premier groupe ne peut pas fonctionner sans le second.
6. Choisissez « Ajouter la dépendance ».

Le libellé et la case « Indispensable » se modifient ensuite directement dans la liste.

| Refus | Raison |
|---|---|
| « un groupe ne peut pas dépendre de lui-même » | Le même groupe est choisi deux fois. |
| « cette dépendance est déjà déclarée » | La relation existe. Modifiez-la dans la liste. |
| « cette dépendance formerait une boucle » | Le message donne le chemin complet, par exemple « Authentification → Boutique → API → Authentification ». |

## Indispensable ou facultative

| Type | Trait sur la carte | Signification |
|---|---|---|
| Indispensable | Tirets | La panne du second groupe peut rendre le premier indisponible. |
| Facultative | Pointillés | Le premier groupe peut continuer à fonctionner, même partiellement. |

## Lire l’impact potentiel

1. Ouvrez la page « Domaines », choisissez l’affichage « Carte », puis « Groupes ».
2. Cochez « Afficher les dépendances ».

Une flèche de A vers B signifie que A dépend de B. L’impact se propage dans l’autre sens, de B vers A. Un losange et une mention apparaissent à côté des groupes concernés.

| Mention | Signification |
|---|---|
| « risque lié à Authentification » | Une dépendance directe est en échec, lente ou sans données récentes. |
| « dépendance indirecte à examiner » | Le groupe touché se trouve plus loin dans la chaîne. |
| « dépendance facultative touchée » | La dépendance concernée n’est pas indispensable. |

Le bouton « i » d’un groupe donne le chemin exact et les groupes qu’il peut lui-même toucher. « Seulement celles du groupe expliqué » n’affiche que ses relations, ce qui aide sur une carte chargée. Une relation n’est pas dessinée si l’un de ses groupes est masqué ou replié. Un message indique leur nombre.

## Ce que l’impact ne change pas

Une dépendance ne modifie ni l’état d’un groupe, ni sa disponibilité, ni ses incidents, et n’envoie aucune notification.

> [!NOTE]
> Une dépendance touchée n’est pas une preuve. Vérifiez l’heure de début des incidents des deux groupes avant de conclure que l’un a causé l’autre.

Un compte ne voit que les dépendances dont il peut consulter les deux groupes.

## Masquer les dépendances

« Paramètres > Site public > Affichages » contient la case « Proposer la couche des dépendances ». Décochée, elle retire les flèches et l’impact de la carte. Les dépendances déclarées sont conservées et reviennent dès que vous la cochez de nouveau.
