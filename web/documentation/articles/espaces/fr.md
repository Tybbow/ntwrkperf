---
description: Ajoutez vos propres URL dans votre espace, partagez-le avec d’autres personnes et choisissez ce qui est public.
tache: Gérer ses propres URL avec un compte
synonymes: [mes url, espace, privé, partage, limite de 10 URL, inviter, équipe, membre, share, teammate, adresse interne ou réservée, plafond d’URL, URL d’espace, mes domaines]
verifie: 2.6.11
---

Chaque compte dispose d’un espace pour surveiller ses propres URL. Vos URL restent privées tant que vous ne les rendez pas publiques.

## Ajouter une URL dans son espace

1. Connectez-vous, ouvrez le menu de votre compte, puis choisissez « Mes URL ».
2. Choisissez « Ajouter une URL ».
3. Saisissez l’adresse et la fréquence.
4. Cochez les alertes « Panne » et « Lenteur » de votre choix.
5. Choisissez « Ajouter ».

Les URL sont réunies par domaine dans « Mes domaines ». Dépliez une ligne pour modifier une URL, la mettre en pause, planifier une maintenance ou la supprimer.

Pour recevoir les alertes, activez-les aussi dans « Mon compte ». Voir [S’abonner aux alertes par e-mail](../abonnement-email/fr.md).

## Formulaire Basique ou Avancé

| Formulaire | Réglages |
|---|---|
| Basique | Adresse, nom, fréquence, texte attendu, visibilité, icône et alertes |
| Avancé | Les mêmes, plus les vérifications de la réponse, le délai, la version d’IP, les redirections et les seuils par phase |

Les deux formulaires partent des [valeurs par défaut](../valeurs-defaut/fr.md) choisies par l’administrateur, y compris pour les réglages que le formulaire basique n’affiche pas. La fréquence proposée respecte le minimum de l’espace.

« Tester sans enregistrer », dans le formulaire avancé, est limité à un essai toutes les 5 secondes.

## Limites d’un espace

| Limite | Valeur par défaut |
|---|---|
| Nombre d’URL | 10 |
| Fréquence | Un contrôle par minute au plus |
| Invitations | 20 par jour |
| Méthodes | GET et HEAD |
| Adresses | Publiques seulement |

L’administrateur peut changer les trois premières. Voir [Inscription libre, Google et Microsoft](../inscription/fr.md#limites-des-espaces).

Les identifiants, les en-têtes, l’adresse IP imposée, le corps de requête et l’acceptation d’un certificat invalide se règlent uniquement dans l’administration. Les contrôles d’un espace ne passent pas par le proxy de sortie.

| Message | Cause |
|---|---|
| « Cet espace a atteint son plafond » | Supprimez une URL ou demandez une limite plus haute. |
| « adresse interne ou réservée » | Le nom mène à une adresse privée, locale ou réservée. L’administrateur peut surveiller cette URL depuis l’administration. Le contrôle échoue avec le même motif si l’URL redirige vers une telle adresse. |
| L’ajout est refusé pour un doublon | La même URL existe déjà dans l’espace. Voir [L’ajout d’une URL est refusé](../cas-409/fr.md). |

## Inviter une personne

1. Dans « Mes URL », ouvrez la partie « Membres ».
2. Saisissez l’adresse e-mail et choisissez un rôle.
3. Choisissez « Inviter ».

| Rôle | Droits |
|---|---|
| Lecture | Consulter les URL de l’espace |
| Admin | Gérer les URL et inviter d’autres personnes |
| Propriétaire | Les mêmes droits. L’espace est supprimé avec son compte. |

Une personne qui a déjà un compte est ajoutée aussitôt. Sinon, elle reçoit un lien pour créer le sien. Si l’e-mail ne part pas, le lien s’affiche et vous le transmettez vous-même.

## Public ou privé

La visibilité se règle pour chaque domaine, avec « Rendre public » ou « Rendre privé ».

| Visibilité | Qui consulte le domaine |
|---|---|
| Privé | Les membres de l’espace |
| Public | Toute personne qui ouvre le site. En mode Privé, ce choix n’ouvre pas le domaine aux autres comptes. |

L’administration du site ne lit pas le contenu privé d’un espace : ni nom de domaine, ni adresse, ni mesure, ni erreur, ni réglage. Elle en connaît les nombres (domaines, URL, incidents ouverts). Un administrateur invité dans l’espace y a les droits de son rôle.

Deux espaces peuvent surveiller le même site. Leurs mesures, leurs alertes et leur visibilité restent séparées.

## Espace suspendu

L’administration du site peut suspendre un espace. Ses membres en sont informés par e-mail quand l’envoi est réglé, et un bandeau le dit dans « Mes URL ».

Pendant la suspension, les URL ne sont plus mesurées et les alertes ne partent plus. Un test d’URL et un contrôle immédiat sont refusés. Les incidents ouverts se ferment avec la mention « Suivi interrompu », sans être annoncés comme un retour à la normale. La période sans mesure ne compte ni comme une panne ni comme une disponibilité.

Rien n’est effacé. Les réglages, la pause de chaque URL et les mesures déjà faites sont gardés, pendant la durée de conservation habituelle. Après la réactivation, les mesures reprennent et les seuils d’alerte se comptent sur des mesures nouvelles. Pour connaître la raison d’une suspension, contactez l’administrateur du site.

## Supprimer

Supprimer une URL efface ses mesures et ses incidents. « Supprimer le domaine » efface toutes ses URL dans cet espace. « Supprimer mon compte », dans « Mon compte », efface l’espace entier. Ces suppressions sont définitives.
