---
description: Réunissez des domaines sous un nom, organisez-les en sous-groupes et utilisez-les pour filtrer, alerter ou ouvrir un accès.
tache: Réunir des domaines dans un groupe
synonymes: [groupe, sous-groupe, production, clients, environnement, ranger, classer, regrouper, équipe, arborescence, organize domains]
verifie: 2.6.11
---

Un groupe réunit des domaines sous un nom, par exemple « Production » ou un nom de client. Il sert à filtrer les listes, à recevoir une seule alerte pour un ensemble et à choisir ce que voit un compte.

Les groupes se gèrent dans l’onglet « Groupes » de l’administration.

## Créer un groupe

1. Ouvrez « Groupes ».
2. Saisissez le nom du groupe, 60 caractères au plus.
3. Dans « Dans », gardez « Premier niveau » ou choisissez le groupe qui le contiendra.
4. Choisissez « Créer le groupe ».

Deux groupes ne peuvent pas porter le même nom, même avec des majuscules différentes. Une installation accepte 200 groupes au plus.

## Ajouter ou retirer des domaines

1. Dans « Tous les groupes », choisissez le groupe à modifier.
2. Dans le cadre « Domaines », sélectionnez un ou plusieurs domaines. La recherche limite la liste sans annuler votre sélection.
3. Choisissez « Ajouter ». Pour l’opération inverse, sélectionnez les domaines dans le cadre du groupe, puis choisissez « Retirer ».
4. Choisissez « Enregistrer les domaines ».

Tant que vous n’avez pas enregistré, le groupe porte la mention « non enregistré ». Un même domaine peut appartenir à plusieurs groupes.

À l’ajout d’une URL, le champ « Groupes » du formulaire range directement son domaine dans les groupes cochés. Il s’applique au domaine entier, donc aussi aux autres URL de ce domaine.

## Ranger un groupe dans un autre

Le choix « Dans », à côté de chaque groupe, le déplace dans un autre groupe ou au premier niveau. Le changement est enregistré aussitôt. L’arborescence compte trois niveaux au plus, par exemple « Monde », « Europe » et « France ».

Un groupe comprend toujours les domaines de ses sous-groupes. Cette règle vaut pour les fonctions suivantes.

| Fonction | Effet sur les sous-groupes |
|---|---|
| Filtre des listes | Affiche les domaines du groupe et de ses sous-groupes. |
| Abonnés et connecteurs | Reçoivent aussi les alertes des sous-groupes. |
| Accès d’un groupe d’utilisateurs | S’étend aux domaines des sous-groupes. |
| Règles d’alerte | Chaque sous-groupe compte comme un seul membre. Voir [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md). |

## Supprimer un groupe

« Supprimer » efface le groupe après confirmation. Ses domaines, leurs URL et leurs mesures ne changent pas. Ses sous-groupes remontent au premier niveau. Les dépendances qui le citent sont supprimées, et les abonnés, connecteurs et comptes qui suivaient ce groupe ne le suivent plus.

## Refus possibles

| Message | Solution |
|---|---|
| « un groupe porte déjà ce nom » | Choisissez un autre nom ou utilisez le groupe existant. |
| « trois niveaux de groupes au plus » | Rangez le groupe plus haut dans l’arborescence. |
| « un groupe ne peut pas aller dans l’un de ses sous-groupes » | Déplacez d’abord le sous-groupe au premier niveau. |
| « Un domaine d’espace ne rejoint pas les groupes du site. » | Le domaine appartient à l’espace d’un compte. Pour le surveiller dans un groupe, ajoutez son URL depuis l’administration. |

## Utiliser un groupe

Quand un groupe existe, un sélecteur apparaît à côté de la recherche dans la liste des domaines. Le bouton « Groupes » affiche une entrée par groupe à la place des domaines. Voir [Liste, grille, ruche et favicons](../affichages/fr.md).

Pour réserver un groupe à certains comptes, passez par [Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md).
