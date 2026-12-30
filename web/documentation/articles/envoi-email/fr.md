---
description: Renseignez le serveur SMTP, envoyez un e-mail de test et activez les alertes et les invitations.
tache: Configurer le serveur d’envoi des e-mails
synonymes: [SMTP, STARTTLS, SSL, port 587, port 465, e-mail de test, tester le serveur de messagerie, expéditeur, serveur de messagerie, OVH, Microsoft 365, SPF, DKIM, mail server]
verifie: 2.6.11
---

ntwrkperf envoie ses e-mails par un serveur SMTP que vous renseignez dans l’administration. Sans ce réglage, aucune alerte par e-mail ne part et les visiteurs ne peuvent pas s’abonner.

## Avant de commencer

- La variable `SECRETS_KEY` doit être définie dans le fichier `.env`. Elle chiffre le mot de passe SMTP. Voir [Variables du fichier .env](../variables-env/fr.md).
- Demandez à votre fournisseur le nom du serveur, le port et l’identifiant.

## Renseigner le serveur

1. Ouvrez « Paramètres > Notifications > Envoi des e-mails ».
2. Remplissez les champs suivants.
3. Envoyez un e-mail de test, puis enregistrez.

| Champ | Valeur attendue |
|---|---|
| Serveur SMTP | Le nom du serveur, sans le port |
| Port | 465 pour un chiffrement dès la connexion, 587 pour STARTTLS |
| Identifiant | Le plus souvent l’adresse e-mail complète. Vide pour un relais interne sans authentification. |
| Mot de passe | Chiffré à l’enregistrement et jamais réaffiché. Laissez le champ vide pour conserver l’actuel. Il est à saisir de nouveau si vous modifiez le serveur, le port ou l’identifiant, y compris pour un test. |
| Expéditeur | `supervision@boutique.example` ou `ntwrkperf <supervision@boutique.example>`. Si le champ est vide, l’identifiant est utilisé. |
| Adresse de l’interface | L’adresse publique du site, utilisée dans les liens. Si le champ est vide, ntwrkperf utilise `PUBLIC_URL`. |
| Fuseau horaire | Le fuseau des heures écrites dans les e-mails, `Europe/Paris` par défaut |

Les changements s’appliquent en quelques secondes, sans redémarrage.

> [!NOTE]
> Sans adresse de l’interface, l’abonnement par e-mail est désactivé, car les liens de confirmation ne peuvent pas être créés.

## Envoyer un e-mail de test

Dans « Envoyer un e-mail de test », saisissez une adresse et choisissez « Envoyer ». Le test utilise les valeurs du formulaire, même si elles ne sont pas enregistrées. En cas d’échec, le message affiché est celui du serveur.

| Message ou symptôme | Vérification |
|---|---|
| Authentification refusée | L’identifiant et le mot de passe. Certains fournisseurs demandent un mot de passe d’application. |
| Connexion impossible ou délai dépassé | Le nom du serveur, le port et le pare-feu du serveur ntwrkperf |
| STARTTLS non proposé | Le port. ntwrkperf refuse d’envoyer un mot de passe sur une connexion non chiffrée. |
| Le test réussit, mais l’e-mail n’arrive pas | Les courriers indésirables, puis les enregistrements SPF et DKIM du domaine de l’expéditeur |

Exemples de valeurs pour OVH.

| Offre | Serveur | Port |
|---|---|---|
| MX Plan ou boîte incluse dans un hébergement | `ssl0.ovh.net` | 465 |
| Email Pro | Celui de votre espace client, par exemple `pro1.mail.ovh.net` | 587 |

## Limiter le classement en indésirable

Publiez pour le domaine de l’expéditeur un enregistrement SPF qui autorise votre serveur d’envoi, et activez la signature DKIM chez votre fournisseur. Ces réglages se font hors de ntwrkperf.

## Serveur injoignable

Un e-mail refusé pour une raison temporaire est renvoyé après 30 secondes, puis à intervalles plus longs jusqu’à 15 minutes, pendant 24 heures. Une adresse refusée définitivement n’est pas essayée de nouveau. Un destinataire qui a déjà reçu le message ne le reçoit pas une seconde fois.

L’API limite les e-mails de confirmation et de test à 30 par heure. Les alertes ne sont pas concernées.

## Arrêter les envois

« Effacer les réglages » supprime la configuration et arrête tous les e-mails, y compris les invitations. Les abonnés sont conservés.

Les anciennes variables `SMTP_*` du fichier `.env` ne sont plus lues. Leurs valeurs ont été copiées une fois dans l’administration lors de la mise à jour.
