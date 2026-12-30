---
description: Trouvez rapidement une information grâce au rôle de chaque page, au choix de la période et aux liens qui rouvrent un affichage précis.
tache: Se repérer dans le site et partager un affichage
synonymes: [période, sélecteur de période, actualisation automatique, lien direct, paramètres d’adresse, menu, barre de gauche, tri, filtre]
verifie: 2.6.11
---

Trouvez la page qui contient une information, choisissez la période à afficher et partagez le résultat.

## Les pages du site

| Page | Ce que vous y trouvez |
|---|---|
| Domaines | Tous les domaines, avec leur état, leur historique, leur disponibilité et leur p95. [Liste, grille, ruche et favicons](../affichages/fr.md) et [Lire la carte](../carte/fr.md) présentent les cinq affichages. |
| Page d’un domaine | Les URL du domaine avec le détail de leur dernière requête, la latence p95 comparée et le champ d’abonnement aux alertes. |
| Page d’une URL | Les indicateurs, la latence par phase, la dernière requête, la configuration, les erreurs, la taille de la réponse et le journal des requêtes. |
| Incidents | Les pannes et les lenteurs, avec un filtre par état, par domaine et par période. |
| Rapport | Deux scripts, en Python et en PowerShell, qui exportent les disponibilités et les mesures. |
| Mes URL | Les URL de votre espace, si vous êtes connecté à un compte. |

La cloche, en haut à droite, liste les derniers incidents. Voir [Centre de notifications](../notifications-site/fr.md).

Aucune page du site ne mène à l’espace d’administration. Le script d’installation affiche son adresse. Voir [Accéder à l’espace d’administration](../acces-admin/fr.md).

### La barre de gauche

« État global » reste visible sur toutes les pages de supervision d’un écran large. Il compte les URL en échec, lentes et en ligne, donne la disponibilité sur la période choisie et le nombre d’incidents en cours. Un clic sur « en échec » ou « lentes » ouvre la liste des domaines, ceux en difficulté en tête.

## Choisir une période

Le sélecteur en haut de la page propose 13 périodes. La période choisie s’applique aux listes, aux pages d’un domaine et d’une URL, aux graphiques et aux incidents.

| Groupe | Périodes |
|---|---|
| Périodes usuelles | 1 h, 6 h, 24 h, 7 j et 30 j |
| Autres périodes | 15 min, 30 min, 2 h, 4 h, 12 h, 48 h, 72 h et 14 j |

Une période se termine à l’instant présent. « 24 dernières heures » remonte donc exactement 24 heures en arrière et ne commence pas à minuit.

L’état d’une URL ne dépend pas de la période. Il décrit toujours les derniers contrôles.

## Actualisation des données

Le site relit les données toutes les 30 secondes. En bas de la barre de gauche, « Mis à jour il y a… » indique l’ancienneté de la dernière lecture réussie.

- Choisissez « Mis à jour il y a… » pour suspendre l’actualisation, puis « Actualisation en pause » pour la reprendre.
- Un onglet masqué ne relit rien. Il s’actualise quand vous y revenez.
- « Actualisation en échec » signale que la dernière lecture n’a pas abouti. Les valeurs affichées datent de l’heure indiquée.

Un bandeau en haut des pages signale que les mesures elles-mêmes sont interrompues. Voir [La collecte est interrompue](../cas-collecte/fr.md).

## Partager un affichage

Les filtres figurent dans l’adresse de la page. Copiez cette adresse pour rouvrir le même affichage ou l’envoyer à une autre personne. L’adresse `/fr?vue=grille&domaine=wiki&range=7d` ouvre par exemple la grille des domaines dont le nom contient « wiki », sur 7 jours. En mode Public, la liste se trouve à l’adresse `/fr/domaines`.

### Paramètres de la page Domaines

| Paramètre | Valeurs | Effet |
|---|---|---|
| `range` | `15m`, `30m`, `1h`, `2h`, `4h`, `6h`, `12h`, `24h`, `48h`, `72h`, `7d`, `14d`, `30d` | Choisit la période. Ce paramètre fonctionne aussi sur les pages d’un domaine, d’une URL et des incidents. |
| `vue` | `liste`, `grille`, `ruche`, `favicons`, `carte` | Choisit l’affichage, parmi ceux que le site propose. |
| `affichage` | `groupes`, `perso` | Affiche une entrée par groupe, ou seulement vos sites. |
| `abonnements` | `1` | Avec `affichage=perso`, ajoute les domaines que vous suivez. |
| `domaine` | texte libre | Ne garde que les domaines dont le nom contient ce texte. |
| `groupe` | identifiant d’un groupe, ou `aucun` | Ne garde que les domaines du groupe, ou ceux qui n’ont pas de groupe. |
| `tri` | `domaine`, `en-ligne`, `historique`, `p95`, `dispo`, `panne`, `lente` | Trie la liste. Sans valeur, elle est triée par état. |
| `ordre` | `asc`, `desc` | Choisit le sens du tri. |
| `page` | numéro | Choisit la page affichée en liste et en grille. |
| `par` | `25`, `50`, `100` | Choisit le nombre de domaines par page. |

### Paramètres des autres pages

| Paramètre | Page | Effet |
|---|---|---|
| `status` | Incidents | `resolved` affiche les incidents résolus et `all` tous les incidents. Sans valeur, la page affiche ceux en cours. |
| `domain` | Incidents | Limite la liste au domaine dont vous donnez l’identifiant. |
| `data` | Page d’une URL | `raw` ouvre le graphique de latence en données brutes. |

Une valeur inconnue est ignorée. Le zoom d’un graphique ne figure pas dans l’adresse.

> [!NOTE]
> Un lien ne donne aucun droit. En mode Privé, la personne qui l’ouvre doit se connecter et avoir accès au domaine.
