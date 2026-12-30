---
description: Autorisez les visiteurs à créer un compte et reliez la connexion à Google ou à Microsoft.
tache: Ouvrir l’inscription aux visiteurs
synonymes: [OIDC, OAuth, SSO, Google, Microsoft, Entra ID, inscription ouverte, single sign-on, adresse de retour, redirect URI, créer un compte sans invitation]
verifie: 2.6.11
---

Par défaut, seul un administrateur peut créer un compte. Vous pouvez laisser les visiteurs s’inscrire eux-mêmes, par e-mail ou avec un compte Google ou Microsoft.

Tous ces réglages se trouvent dans « Paramètres > Accès et sécurité > Inscription et connexion ». Les comptes doivent d’abord être activés. Voir [Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md#activer-les-comptes).

## Ouvrir l’inscription

1. Configurez l’[envoi des e-mails](../envoi-email/fr.md) et l’adresse de l’interface.
2. Vérifiez les limites des espaces, plus bas dans la page.
3. Cochez « Inscription libre », puis « Par adresse e-mail ».
4. Enregistrez.

Un visiteur reçoit alors un lien valable 7 jours pour confirmer son adresse et choisir son mot de passe. Le formulaire donne la même réponse, que l’adresse ait déjà un compte ou non.

| Limite | Valeur |
|---|---|
| Demandes par adresse IP | 5 par heure |
| Demandes pour tout le site | 60 par heure |

> [!WARNING]
> Toute personne qui atteint le site peut alors créer un compte et lancer des contrôles depuis votre serveur. Gardez des limites basses sur un site ouvert à Internet.

Sans envoi d’e-mails, la page « S’inscrire » indique que l’inscription n’est pas ouverte, même si la case est cochée.

## Configurer Google

1. Dans la console Google Cloud, ouvrez « API et services > Identifiants » et créez un « ID client OAuth » de type « Application Web ».
2. Copiez l’« Adresse de retour » affichée par ntwrkperf dans les URI de redirection autorisés.
3. Dans ntwrkperf, cochez « Proposer ce fournisseur » pour Google. Saisissez l’identifiant et le secret du client.
4. Enregistrez, puis essayez dans une fenêtre de navigation privée.

L’adresse de retour a cette forme.

```text titre="Google"
https://supervision.example/api/auth/oidc/google/callback
```

Google doit avoir vérifié l’adresse de la personne.

## Configurer Microsoft

1. Dans le portail Microsoft Entra, ouvrez « Inscriptions d’applications » et créez une application pour les comptes personnels Microsoft.
2. Ajoutez une plateforme « Web » avec l’« Adresse de retour » affichée par ntwrkperf.
3. Créez un secret client et notez sa date de fin.
4. Dans ntwrkperf, cochez « Proposer ce fournisseur » pour Microsoft. Saisissez l’identifiant et le secret du client.
5. Enregistrez, puis essayez dans une fenêtre de navigation privée.

```text titre="Microsoft"
https://supervision.example/api/auth/oidc/microsoft/callback
```

Seuls les comptes personnels, comme Outlook ou Hotmail, sont acceptés. Les comptes professionnels et scolaires sont refusés, car Microsoft ne garantit pas leur adresse e-mail de la même façon.

## Règles communes

| Situation | Résultat |
|---|---|
| L’inscription libre est ouverte | Un compte est créé à la première connexion. |
| L’inscription libre est fermée | Seuls les comptes existants peuvent se connecter avec le fournisseur. |
| Un compte existe déjà avec cette adresse | Le fournisseur lui est associé. |

Le secret est chiffré avec `SECRETS_KEY` et n’est jamais réaffiché. ntwrkperf conserve seulement l’adresse e-mail et l’identifiant donné par le fournisseur.

| Message | Action |
|---|---|
| Le fournisseur signale une adresse de redirection incorrecte | Recopiez l’adresse de retour à l’identique, avec `https`. Elle dépend de `PUBLIC_URL`. |
| « L’inscription est fermée » | Invitez la personne, ou ouvrez l’inscription libre. |
| « Le fournisseur d’identité n’a pas confirmé votre adresse e-mail » | Utilisez un compte dont l’adresse est vérifiée. |

## Limites des espaces

Ces limites s’appliquent à chaque [espace personnel](../espaces/fr.md).

| Réglage | Valeur d’origine | Effet d’une valeur plus permissive |
|---|---|---|
| URL par espace | 10 | Plus de contrôles et de données |
| Intervalle minimal | 60 secondes | Plus de charge sur le serveur et sur les sites contrôlés |
| Invitations par espace et par jour | 20 | Plus d’e-mails envoyés |
