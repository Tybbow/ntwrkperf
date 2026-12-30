---
description: Vérifiez qui refuse la requête, faites autoriser ntwrkperf, espacez les contrôles ou choisissez une adresse plus légère.
tache: Corriger un contrôle refusé par un code 403 ou 429
synonymes: [403, 429, forbidden, too many requests, accès refusé, filtrage des robots, robot bloqué, WAF, pare-feu applicatif, Cloudflare, captcha, rate limit, limite de requêtes, bot protection, Retry-After]
verifie: 2.6.11
---

Un code 403 ou 429 signifie que le serveur a répondu, mais qu’il refuse la requête. Suivez ces étapes pour trouver l’origine du refus et rétablir la surveillance.

## Confirmer le refus

1. Ouvrez l’adresse surveillée dans un navigateur.
2. Dans la liste « Requêtes » de l’URL, choisissez « Page » sur un contrôle en échec.
3. Lisez le message de la page reçue, puis ses en-têtes. Ils nomment souvent le pare-feu ou le service qui a refusé la requête.

| Ce que vous constatez | Cause probable | Suite |
|---|---|---|
| 403 à chaque contrôle, mais la page s’affiche dans le navigateur | Le site filtre les requêtes automatiques ou l’adresse IP du serveur ntwrkperf. | [Faites autoriser les contrôles](#autoriser-les-controles) ou [vérifiez les en-têtes](#verifier-les-en-tetes-d-un-navigateur). |
| 403 aussi dans le navigateur | L’accès à cette page est restreint. | Vérifiez l’adresse et les droits. Voir [Surveiller une URL protégée](../url-authentification/fr.md). |
| 429 par moments | Le site reçoit trop de requêtes de la même adresse IP. | [Réduisez la fréquence](#reduire-la-frequence). |
| Le message commence par « proxy : destination refusée » | Le refus vient du proxy de sortie, pas du site. | Autorisez la destination dans le proxy. Voir [Configurer un proxy de sortie](../proxy-sortie/fr.md). |

## Autoriser les contrôles

Si vous administrez le site, ou connaissez son administrateur, c’est la solution la plus fiable.

1. Relevez l’adresse IP publique du serveur ntwrkperf.
2. Autorisez cette adresse dans le pare-feu ou le service de protection du site, si possible pour les seules pages surveillées.

Pour reconnaître les contrôles dans les journaux du site, ajoutez un en-tête `User-Agent` propre à ntwrkperf dans « En-têtes envoyés ». N’autorisez pas les requêtes sur ce seul en-tête, car n’importe qui peut l’envoyer.

## Vérifier les en-têtes d’un navigateur

Sur un site que vous n’administrez pas, présentez les contrôles comme ceux d’un navigateur.

1. Modifiez l’URL et ouvrez la partie « Requête ».
2. Vérifiez que « Envoyer les en-têtes d’un navigateur » est coché.
3. Dans « En-têtes envoyés », retirez les valeurs que vous aviez ajoutées, en particulier `User-Agent`.
4. Choisissez « Tester sans enregistrer ».

Si le refus persiste, le site vérifie autre chose que les en-têtes. Certaines protections demandent d’exécuter un script ou de résoudre un captcha, ce que ntwrkperf ne fait pas.

## Réduire la fréquence

Les contrôles de toutes les URL d’un même site s’additionnent. Vingt URL contrôlées chaque minute représentent vingt requêtes par minute, depuis la même adresse IP.

1. Augmentez « Fréquence (secondes) » sur ces URL.
2. Mettez en pause celles dont vous n’avez plus besoin.
3. Attendez la fin du blocage avant de tester de nouveau. L’en-tête `Retry-After` de la page reçue en donne parfois la durée.

ntwrkperf ne lit pas `Retry-After` et continue au rythme réglé. « Tester sans enregistrer » et « Interroger maintenant » envoient aussi de vraies requêtes.

## Choisir une page légère

Les protections couvrent souvent les pages, mais pas les fichiers simples. Essayez `/robots.txt`, `/favicon.ico` ou une adresse de vérification fournie par le site. Un tel contrôle prouve que le serveur répond, pas que l’application fonctionne.

Si aucune adresse n’est acceptée, ajoutez de nouveau l’URL avec `200,403` dans « Codes HTTP acceptés ». L’URL sera « En ligne » tant que le serveur répond, même par un refus. Indiquez-le dans son nom pour que personne ne se trompe sur ce qu’elle vérifie.

[Méthode, délai, en-têtes et corps](../requete-parametres/fr.md) décrit les en-têtes envoyés.
