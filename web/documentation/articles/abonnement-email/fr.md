---
description: Recevez les pannes et les rétablissements par e-mail, comprenez le contenu d’une alerte et arrêtez les envois.
tache: Recevoir une alerte par e-mail
synonymes: [abonnement, e-mail, alerte, être prévenu, recevoir une alerte, désabonnement, se désabonner, se désinscrire, ne plus recevoir, mes abonnements, unsubscribe, get notified, subscribe]
verifie: 2.6.11
---

Abonnez une adresse pour recevoir un e-mail quand un incident s’ouvre, puis quand il se ferme. L’envoi doit être configuré par l’administrateur. Voir [Configurer l’envoi des e-mails](../envoi-email/fr.md).

## S’abonner à un domaine

L’abonnement par adresse porte sur les domaines du site. Les domaines d’un espace personnel ne le proposent pas, même rendus publics. Leurs membres règlent les alertes dans « Mon compte », partie « Alertes par e-mail ». Un abonnement à un domaine d’espace créé avant cette règle reste enregistré, n’envoie rien et peut être retiré.

1. Ouvrez la page du domaine.
2. Saisissez votre adresse dans « Recevoir les alertes de panne de ce domaine par e-mail », puis choisissez « M’abonner ».
3. Ouvrez l’e-mail reçu, suivez le lien, puis choisissez « Confirmer ».

L’adresse ne reçoit aucune alerte avant cette confirmation. Si l’e-mail n’arrive pas, vérifiez les courriers indésirables. Une nouvelle demande dans les 10 minutes n’envoie pas de second message.

## Autres façons de s’abonner

| Moyen | Pour qui |
|---|---|
| « Mes abonnements », dans le menu du compte | Une personne connectée. Elle choisit des domaines du site et des groupes, sans e-mail de confirmation, car son adresse est déjà vérifiée. |
| « Mon compte », partie « Alertes par e-mail » | Une personne connectée. Elle reçoit les alertes de ses propres URL et des groupes qui lui sont ouverts, et choisit chaque type d’alerte. |
| « Paramètres > Notifications > Abonnés » | L’administrateur. Il abonne une adresse à tous les domaines ou à un groupe. La personne doit confirmer. |

L’abonnement à tous les domaines comprend les domaines du site et les groupes, ceux ajoutés plus tard compris. Celui d’un groupe porte sur les incidents du groupe entier, selon ses [règles ET / OU](../regles-et-ou/fr.md).

## Consulter les abonnés

« Paramètres > Notifications > Abonnés » indique pour chaque adresse si un compte la porte, son état, le type d’abonnement, et le nombre de domaines, de groupes et d’URL couverts. La recherche et les filtres « Avec un compte », « Sans compte », « Non confirmées » et « Suspendues » réduisent la liste.

Seuls les abonnements actifs et les domaines du site sont comptés. Un domaine suivi à la fois directement et par un groupe compte une fois. « Détail » sépare les domaines choisis un par un de ceux ajoutés par les groupes. Pour ces derniers, l’adresse reçoit les alertes du groupe, pas celles de chaque URL.

## Droits d’une adresse

ntwrkperf vérifie les droits de l’adresse juste avant chaque envoi.

| Mode du site | Ce qu’une adresse peut suivre |
|---|---|
| Interne ou Public | Les domaines du site et les groupes, avec ou sans compte |
| Privé | Les domaines et les groupes que voit son compte. Une adresse sans compte actif ne reçoit rien. |

Quand un droit est retiré, l’abonnement correspondant est suspendu. Il reste enregistré, n’envoie aucune alerte et reprend si le droit revient. Les alertes retenues pendant la suspension ne sont pas envoyées ensuite.

Un administrateur peut autoriser une adresse sans compte, par exemple celle d’une équipe d’astreinte. Il l’abonne lui-même depuis « Paramètres > Notifications > Abonnés », ou y choisit « Autoriser… » sur un abonnement suspendu. « Retirer l’autorisation… » suspend de nouveau les envois.

## Alertes envoyées

| Événement | Condition |
|---|---|
| Panne et rétablissement | L’alerte « Panne » de l’URL est cochée. |
| Lenteur et retour à un temps normal | L’alerte « Lenteur » de l’URL est cochée. |
| Certificat proche de l’expiration ou expiré, ou autorité changée | Les alertes de certificat sont activées et l’alerte « Panne » d’une URL concernée est cochée. |
| Nom de domaine proche de l’expiration | Les alertes de nom de domaine sont activées. |

## Lire un e-mail d’alerte

Voici un message envoyé pour une panne réelle sur un site d’essai.

```text titre="Panne : boutique.example"
Panne : boutique.example

  Recherche
  https://www.boutique.example/recherche
  En panne depuis 07:30 (3 échecs consécutifs)
  Cause : statut 503
  Mesures : DNS 5 ms, TCP < 1 ms, TLS 1 ms, TTFB 130 ms, Téléchargement < 1 ms
  Détail : https://supervision.example/monitors/DFrYqGoeVd
```

- L’heure est celle du premier échec, dans le fuseau horaire choisi par l’administrateur.
- « Cause » donne le code reçu, l’erreur ou la phase qui a dépassé son seuil. « timeout, phase TLS » indique où la requête s’est arrêtée. Après une redirection, le message ajoute l’étape.
- « Mesures » donne la durée des phases exécutées par le dernier contrôle.

L’e-mail de rétablissement indique l’heure du retour et la durée de la panne, par exemple « Service rétabli à 07:34, après 4 min de panne ».

L’objet « Suivi de la lenteur interrompu » annonce au contraire qu’aucun retour à la normale n’a été constaté, car le périmètre de la mesure a changé. Voir [Suivi interrompu](../incident-cycle/fr.md#suivi-interrompu).

## Regroupement des alertes

ntwrkperf rassemble toutes les 30 secondes les incidents ouverts et fermés depuis l’envoi précédent. Trois URL d’un même domaine en panne ensemble donnent un seul e-mail. Une panne ouverte et refermée entre deux envois n’est pas annoncée.

Si au moins 5 domaines, et au moins la moitié des domaines surveillés, tombent en même temps, l’e-mail annonce une panne générale probable. Vérifiez alors d’abord le réseau du serveur ntwrkperf.

## Se désabonner

Chaque e-mail contient un lien « Gérer ou arrêter ces alertes ». La page permet d’arrêter les alertes d’un domaine, d’un groupe, ou toutes. Elle permet aussi de changer la langue des e-mails.

Le lien ouvre une page et demande un clic. Une messagerie qui analyse les liens automatiquement ne peut donc ni confirmer ni arrêter un abonnement à votre place.

L’administrateur peut aussi retirer une adresse dans « Abonnés », sans que la personne soit prévenue. Supprimer un domaine supprime les abonnements à ce domaine.

Si vous ne recevez rien, suivez [Les e-mails d’alerte n’arrivent pas](../cas-emails/fr.md).
