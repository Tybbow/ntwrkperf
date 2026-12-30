---
description: Choisissez ce que voient les visiteurs et les moteurs de recherche avec le mode Interne, Public ou Privé.
tache: Décider qui peut consulter le site
synonymes: [mode interne, mode public, mode privé, connexion obligatoire, robots.txt, sitemap.xml, llms.txt, indexation, page d’accueil du site, visibilité, requête refusée, adresse publique du site]
verifie: 2.6.11
---

Le mode du site décide de la page d’accueil, des personnes qui peuvent consulter les mesures et de l’indexation par les moteurs de recherche. Il ne change pas l’accès à l’espace d’administration.

| Mode | Page d’accueil | Consultation | Moteurs de recherche |
|---|---|---|---|
| Interne | Liste des domaines | Sans connexion | Indexation refusée |
| Public | Présentation de ntwrkperf | Sans connexion | Indexation autorisée |
| Privé | Page de connexion | Avec un compte | Indexation refusée |

Une nouvelle installation utilise le mode choisi dans le script d’installation, ou le mode Interne.

## Choisir le mode

1. Dans l’administration, ouvrez « Paramètres > Site public > Mode du site ».
2. Choisissez « Interne », « Public » ou « Privé ».
3. Choisissez « Enregistrer ».

Le changement s’applique en quelques secondes, sans redémarrage. Ouvrez le site dans une fenêtre de navigation privée pour voir ce que voit un visiteur.

## Mode Interne

L’adresse du site ouvre directement la liste des domaines. Toute personne qui atteint le site lit les états, les mesures et les incidents, y compris par l’API. `robots.txt` demande aux moteurs de recherche de ne rien indexer.

> [!WARNING]
> Le mode Interne ne limite pas l’accès réseau. Si le site est joignable depuis Internet, n’importe qui peut le consulter. Protégez-le par votre réseau ou choisissez le mode Privé.

## Mode Public

L’adresse du site ouvre une page de présentation. La liste des domaines se trouve à l’adresse `/domaines`.

`robots.txt` autorise l’indexation, sauf celle de l’API. `sitemap.xml` liste les pages du site et la page de chaque domaine. `llms.txt` décrit le site en anglais pour les assistants qui lisent ce fichier.

Avant d’ouvrir le site, remplacez le contenu des pages légales par le vôtre. L’éditeur, le contact et l’hébergeur se modifient dans le fichier `web/app/utils/legal.ts`. Reconstruisez ensuite l’interface avec `docker compose up -d --build web`.

## Mode Privé

Un visiteur non connecté ne voit que les pages de connexion, d’inscription et d’invitation, ainsi que les pages ouvertes par les liens des e-mails d’alerte. Chaque compte voit les domaines de son espace et ceux des groupes ouverts à ses groupes d’utilisateurs. Un domaine du site qui n’appartient à aucun groupe n’est visible que des administrateurs.

Les alertes par e-mail suivent les mêmes droits. Une adresse sans compte ne reçoit plus rien, sauf autorisation d’un administrateur. Après le changement de mode, ouvrez « Paramètres > Notifications > Abonnés » pour voir les abonnements suspendus et autoriser ceux que vous voulez garder.

Ce mode demande les comptes. S’il n’est pas proposé, définissez `PASSWORD_PEPPER` dans le fichier `.env`, puis redémarrez l’API. Voir [Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md).

En mode Privé, un script doit envoyer une clé d’API, même pour lire. Voir [S’authentifier avec une clé d’API](../api-authentification/fr.md).

## Adresse publique et référencement

`PUBLIC_URL` donne l’adresse publique du site. Elle sert aux liens des e-mails, aux balises de partage, à l’adresse canonique et à `sitemap.xml`.

Sans HTTPS, elle doit aussi être identique à l’adresse ouverte dans le navigateur, port compris. À une autre adresse, le site s’affiche, mais refuse les connexions et les modifications. L’administration indique alors « Le service est momentanément indisponible » et la page « Connexion » affiche « Requête refusée ». Un site ouvert en HTTPS ou depuis la machine elle-même avec `localhost` n’est pas concerné.

« Paramètres > Site public > Adresse et référencement » affiche l’adresse en vigueur et signale une adresse locale ou sans HTTPS. Pour la modifier, changez la variable dans le fichier `.env`, puis exécutez cette commande.

```bash
docker compose up -d web api checker
```
