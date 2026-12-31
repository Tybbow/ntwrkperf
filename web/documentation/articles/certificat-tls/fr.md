---
description: Lisez le cadenas d’un domaine, la chaîne de certificats, les versions de TLS acceptées et les constats de l’inspection.
tache: Vérifier un certificat et sa chaîne
synonymes: [cadenas, certificat, expiration, chaîne, SHA-256, TLS 1.3, Let’s Encrypt, autorité, émetteur, erreur de certificat, certificate chain, issuer, padlock]
verifie: 2.6.11
---

ntwrkperf inspecte le certificat et la configuration TLS de chaque hôte surveillé en HTTPS. Un cadenas à côté du nom du domaine et sur la page de l’URL résume le résultat. Cliquez dessus pour ouvrir le détail.

## Quand l’inspection a lieu

Elle est faite une fois par jour, une heure après un échec, et dès qu’un contrôle constate un nouveau certificat. Après l’ajout d’une URL, la première inspection a lieu dans les minutes suivantes. Un même certificat ne provoque qu’une inspection par jour, même si plusieurs serveurs en présentent tour à tour des différents.

L’inspection suit le même chemin que les contrôles, avec le même serveur DNS, la même IP imposée et le même proxy. Elle ouvre quelques connexions TLS, sans envoyer de requête HTTP.

## Certificats des redirections

Quand une URL suit les redirections, chaque contrôle relève aussi le certificat des hôtes où elles mènent. ntwrkperf en garde l’émetteur, la date de fin et l’empreinte.

Ces hôtes ne sont pas inspectés. Leur chaîne, leurs versions de TLS et leurs suites ne sont donc pas connues. Pour les obtenir, ajoutez une URL sur l’hôte concerné.

## Couleurs du cadenas

Le cadenas tient compte de toutes les destinations HTTPS des contrôles, redirections comprises.

| Couleur | Signification |
|---|---|
| Rouge | Un certificat est en défaut, a été refusé par un contrôle, ou expire dans moins de 7 jours. |
| Jaune | La configuration présente une faiblesse, ou un certificat expire dans moins de 30 jours. |
| Vert | Aucun défaut ni faiblesse relevé. |

Les deux délais se règlent dans l’administration. Voir [Expiration des certificats et des noms de domaine](../certificats-domaines/fr.md).

Le cadenas ne dépend pas de l’état du site. Un domaine peut être « En ligne » avec un cadenas jaune.

## Défauts et faiblesses

| Constat | Couleur | Action |
|---|---|---|
| Certificat expiré ou pas encore valable | Rouge | Renouvelez le certificat ou vérifiez l’horloge du serveur. |
| Nom d’hôte absent du certificat | Rouge | Faites émettre un certificat qui contient ce nom. |
| Certificat autosigné, autorité inconnue | Rouge | Utilisez une autorité reconnue. |
| Chaîne incomplète | Rouge | Ajoutez le certificat intermédiaire à la configuration du serveur. |
| Signature MD5 ou SHA-1 | Jaune, ou rouge si la vérification la refuse | Faites émettre un nouveau certificat. |
| Clé RSA de moins de 2 048 bits, ou ECDSA de moins de 256 bits | Jaune | Générez une clé plus longue et un nouveau certificat. |
| TLS 1.0 ou TLS 1.1 accepté | Jaune | Désactivez ces versions, après avoir vérifié vos clients. |
| Suites RC4 ou 3DES acceptées | Jaune | Retirez ces suites de la configuration. |

## Lire le détail d’un hôte

Si les contrôles rencontrent plusieurs hôtes, la fenêtre commence par le tableau « Destinations HTTPS ». Il donne l’émetteur, les jours restants et l’état de chaque certificat. « Après une redirection » désigne un hôte qu’aucune URL du domaine ne surveille directement. Choisissez une ligne pour afficher son détail.

| État | Signification |
|---|---|
| Valide | La date de fin est au-delà du seuil orange. |
| Expire bientôt | La date de fin est sous le seuil orange. |
| Expiré | La date de fin est passée. |
| Refusé | Un contrôle a rejeté ce certificat pour une autre raison que sa date, par exemple un nom absent ou une autorité inconnue. |

Si l’URL a l’option « Ignorer les erreurs de certificat », ses contrôles n’en refusent aucun. Seule la date détermine alors l’état d’un hôte atteint par une redirection.

Pour un hôte inspecté, la fenêtre présente aussi les informations suivantes.

- « Résumé de la chaîne » liste les certificats dans l’ordre, avec les jours restants et l’état de chacun.
- Chaque certificat indique son émetteur, ses noms couverts, ses dates, sa clé, sa signature et son empreinte SHA-256.
- « Configuration TLS » donne la version et la suite négociées, les versions acceptées, l’adresse IP inspectée et la date de l’inspection.
- « Changements de certificat » garde l’historique pendant un an.

Un renouvellement par la même autorité est seulement noté. Un changement d’autorité envoie aussi une alerte, si les alertes de certificat sont activées et si une URL de cet hôte a la case « Panne » cochée.

## Constats sans effet sur la couleur

Trois constats sont affichés à titre d’information.

- Suites CBC acceptées en TLS 1.2
- Échange de clé RSA accepté
- TLS 1.3 refusé

De nombreux serveurs conservent ces réglages pour d’anciens clients. Les navigateurs récents négocient une suite plus sûre quand le serveur en propose une.

## Ce que l’inspection ne cherche pas

ntwrkperf ne recherche pas les failles d’implémentation, comme ROBOT, POODLE-TLS ou Heartbleed, ni la compression TLS. Elles demandent un outil spécialisé.

Si l’inspection échoue, la fenêtre garde le dernier résultat obtenu et affiche l’erreur.
