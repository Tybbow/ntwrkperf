---
description: Retrouvez dans quelle page de paramètres se fait chaque réglage et l’article qui l’explique.
tache: Retrouver un réglage
synonymes: [paramètres, réglage, configuration, option, menu paramètres, où régler, settings]
verifie: 2.6.11
---

Les paramètres de l’administration sont répartis en six thèmes. Chaque page de paramètres affiche une aide sur le côté.

![Les paramètres de l’administration, répartis en six cartes](/captures/fr/parametres.webp "Les six thèmes des paramètres")

Un réglage enregistré s’applique en quelques secondes, sans redémarrage. Ceux qui viennent du fichier `.env` sont affichés en lecture seule. Voir [Variables du fichier .env](../variables-env/fr.md).

## Surveillance

| Page | Ce que vous y réglez | Article |
|---|---|---|
| Identifiants | Les accès aux URL protégées | [Surveiller une URL protégée](../url-authentification/fr.md) |
| Valeurs par défaut | Les valeurs proposées à l’ajout d’une URL | [Valeurs par défaut des nouvelles URL](../valeurs-defaut/fr.md) |
| Résolution DNS | Le serveur DNS des contrôles | [Choisir le serveur DNS](../dns-serveur/fr.md) |
| Proxy | Le proxy de sortie et l’affichage de ses temps | [Configurer un proxy de sortie](../proxy-sortie/fr.md) |

## Notifications

| Page | Ce que vous y réglez | Article |
|---|---|---|
| Alertes | La sensibilité aux lenteurs | [Régler les seuils de lenteur](../seuils/fr.md) |
| Alertes | Les certificats et les noms de domaine | [Expiration des certificats et des noms de domaine](../certificats-domaines/fr.md) |
| Alertes | La vérification du réseau de mesure et les alertes du système | [Alertes du système et panne du réseau de mesure](../alertes-systeme/fr.md) |
| Alertes par groupe | Les règles et les destinataires de chaque groupe | [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md) |
| Envoi des e-mails | Le serveur SMTP | [Configurer l’envoi des e-mails](../envoi-email/fr.md) |
| Connecteurs | Slack, Teams, webhook, tickets | [Envoyer les alertes vers Slack, Teams ou un autre service](../connecteurs/fr.md) |
| Abonnés | Les adresses abonnées aux alertes | [S’abonner aux alertes par e-mail](../abonnement-email/fr.md) |

## Site public

| Page | Ce que vous y réglez | Article |
|---|---|---|
| Mode du site | Public, Interne ou Privé | [Choisir le mode du site](../mode-site/fr.md) |
| Langue du site | La langue par défaut | [Langue du site et des e-mails](../langue-site/fr.md) |
| Affichages | Les vues proposées aux visiteurs | [Liste, grille, ruche et favicons](../affichages/fr.md) |
| Adresse et référencement | Lecture de `PUBLIC_URL` et contrôle de l’adresse | [Choisir le mode du site](../mode-site/fr.md#adresse-publique-et-referencement) |

## Données

| Page | Ce que vous y réglez | Article |
|---|---|---|
| Base de données | La durée de conservation, et la taille de chaque table | [Conservation des mesures et des pages reçues](../conservation/fr.md) |
| Pages gardées | La durée de conservation des pages reçues | [Conservation des mesures et des pages reçues](../conservation/fr.md#pages-recues) |

## Accès et sécurité

| Page | Ce que vous y réglez | Article |
|---|---|---|
| Accès à l’administration | Lecture des règles de session | [Accéder à l’espace d’administration](../acces-admin/fr.md) |
| Inscription et connexion | L’inscription libre, Google, Microsoft et les limites des espaces | [Inscription libre, Google et Microsoft](../inscription/fr.md) |
| Comptes, Groupes d’utilisateurs | Les personnes et leurs droits | [Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md) |
| Clés et chiffrement | Présence de `API_KEY` et de `SECRETS_KEY`, sans leur valeur | [Variables du fichier .env](../variables-env/fr.md) |

## Exploitation

| Page | Ce que vous y réglez | Article |
|---|---|---|
| Utilisation de la plateforme | Lecture de ce que consomment le site et chaque espace : domaines, URL, contrôles sur 24 heures, quotas | [Santé, statistiques et journaux](../api-ref-exploitation/fr.md#get-api-admin-usage) |
| Santé de la plateforme | L’envoi des alertes du système | [Santé de la plateforme](../sante/fr.md) |
| Journaux | Le niveau, les fichiers et l’archive pour le support | [Journaux et archive pour le support](../journaux/fr.md) |
| Version et état | Lecture de la version et du dernier signal du service de collecte | [Mettre à jour ntwrkperf](../mettre-a-jour/fr.md) |

## Réglages hors des paramètres

Les réglages propres à une URL se trouvent dans « URL surveillées », avec les boutons « Modifier », « Maintenance » et « Alerte ». Ceux d’un groupe se trouvent dans l’onglet « Groupes ».
