---
description: Créez des comptes, réunissez-les en groupes et choisissez les domaines que chaque groupe peut consulter ou gérer.
tache: Donner un accès à une personne
synonymes: [utilisateur, droits, rôle, permission, invitation, inviter, donner accès, collègue, client, invite a user, give access, lecture seule, gestion, administrateur, user management]
verifie: 2.6.11
---

Un compte donne un accès personnel au site. Ses droits viennent des groupes d’utilisateurs auxquels il appartient et de ses propres espaces.

## Activer les comptes

Définissez `PASSWORD_PEPPER` dans le fichier `.env`, avec 16 caractères au moins, puis relancez les services. Voir [Variables du fichier .env](../variables-env/fr.md#cles-et-chiffrement).

Conservez cette valeur avec vos sauvegardes. Si elle change, aucun mot de passe existant ne fonctionne.

## Comprendre les droits

Trois éléments déterminent ce qu’une personne peut faire.

| Élément | Rôle |
|---|---|
| Groupe de domaines | Réunit des domaines, par exemple « Production ». Il se crée dans l’onglet « Groupes ». |
| Groupe d’utilisateurs | Réunit des comptes, par exemple « Équipe réseau » |
| Niveau d’accès | Relie les deux, avec « Lecture » ou « Gestion » |

| Droit | Lecture | Gestion | Administrateurs |
|---|---|---|---|
| Consulter les domaines du groupe | Oui | Oui | Tous les domaines |
| Modifier, mettre en pause ou supprimer leurs URL | Non | Oui | Oui |
| Lancer un contrôle et planifier une maintenance | Non | Oui | Oui |
| Modifier la requête d’une URL qui envoie un identifiant, des en-têtes ou un corps | Non | Non | Oui |
| Régler les alertes de plusieurs URL à la fois | Non | Non | Oui |
| Gérer les groupes, les comptes et les paramètres | Non | Non | Oui |

La requête comprend l’adresse complète, la méthode HTTP, l’adresse IP, les réglages TLS, l’identifiant, les en-têtes et le corps. Pour ces URL, le niveau « Gestion » conserve le nom, la fréquence, le délai, les seuils, la pause et les maintenances.

En mode Public ou Interne, les domaines du site sont visibles de tous. Le niveau « Lecture » n’a alors d’effet que sur les alertes reçues par e-mail. En mode Privé, il décide aussi de ce que la personne peut consulter.

Un domaine du site qui n’appartient à aucun groupe n’est visible, en mode Privé, que des administrateurs.

## Inviter une personne

1. Ouvrez « Paramètres > Accès et sécurité > Comptes », puis choisissez « Ajouter un compte ».
2. Saisissez l’adresse e-mail et cochez les groupes d’utilisateurs.
3. Choisissez « Créer et inviter ».

La personne reçoit un lien valable 7 jours, qui ne sert qu’une fois. Elle choisit son mot de passe, de 12 caractères au moins.

Si l’e-mail ne part pas, l’administration affiche le lien. Transmettez-le vous-même. « Renvoyer l’invitation » crée un nouveau lien pour un compte qui n’est pas encore activé.

## Donner accès à des domaines

1. Dans l’onglet « Groupes », réunissez les domaines dans un groupe. Voir [Créer un groupe et des sous-groupes](../groupes-creer/fr.md).
2. Ouvrez « Paramètres > Accès et sécurité > Groupes d’utilisateurs » et créez un groupe, ou choisissez « Modifier ».
3. Dans « Groupes de domaines visibles », choisissez « Lecture » ou « Gestion » pour chaque groupe de domaines.
4. Enregistrez, puis vérifiez les groupes de chaque personne dans la page « Comptes ».

Un accès donné sur un groupe s’étend à ses sous-groupes. Le changement s’applique immédiatement, sans reconnexion.

## Administrateurs

Le groupe « Administrateurs » existe toujours et ne peut être ni renommé ni supprimé. Depuis leur compte, ses membres gèrent toutes les URL du site : réglages, pause, maintenances et suppression. Ce compte n’ouvre pas l’espace d’administration, où se règlent les comptes, les groupes, les abonnés, les connecteurs et la plateforme. Cet espace demande son propre mot de passe, `ADMIN_PASSWORD`. Le contenu privé d’un [espace personnel](../espaces/fr.md) ne leur est ouvert que s’ils en sont membres. Le dernier administrateur actif ne peut être ni supprimé ni retiré du groupe.

Réservez ce groupe aux personnes qui exploitent ntwrkperf. Pour gérer quelques sites, le niveau « Gestion » suffit.

## Mot de passe oublié

L’administrateur ne peut ni lire ni remplacer le mot de passe d’un compte actif. Si la personne peut se connecter avec Google ou Microsoft à la même adresse, elle retrouve son compte sans saisir de mot de passe. « Mon compte » demande toujours le mot de passe actuel pour en choisir un autre.

Sinon, supprimez le compte et invitez de nouveau la personne. Son espace personnel est perdu.

## Supprimer un compte

Dans « Comptes », choisissez « Supprimer » puis confirmez.

> [!WARNING]
> La suppression efface l’espace personnel du compte, avec ses URL, leurs mesures et leurs incidents. Exportez d’abord ce que vous voulez garder.

Les clés d’API du compte cessent de fonctionner. En mode Privé, les abonnements de son adresse aux alertes sont suspendus. Supprimer un groupe d’utilisateurs ne supprime aucun compte, mais retire les accès donnés par ce groupe.
