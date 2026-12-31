---
description: Choisissez combien de jours avant l’expiration vous êtes prévenu pour un certificat ou un nom de domaine.
tache: Être prévenu avant l’expiration d’un certificat
synonymes: [certificat expiré, certificat bientôt expiré, certificat d’une redirection, RDAP, renouvellement, renouveler, nom de domaine, expiration, whois, seuil orange, seuil rouge, expired certificate, renewal, domain expiry]
verifie: 2.6.11
---

ntwrkperf prévient quand un certificat HTTPS ou un nom de domaine approche de sa date de fin. Deux seuils déterminent l’envoi des alertes et la couleur de la date dans l’interface.

## Régler les seuils

Ouvrez « Paramètres > Notifications > Alertes ». Les parties « Certificats » et « Noms de domaine » se règlent séparément.

| Réglage | Par défaut | Effet |
|---|---|---|
| Orange | 30 jours | Première alerte. La date s’affiche en orange. |
| Rouge (urgent) | 7 jours | Seconde alerte. La date s’affiche en rouge. |
| Alerte d’expiration | Cochée | Décochée, elle arrête les alertes. Pour les noms de domaine, la date n’est alors plus relue. |

Le seuil rouge doit être inférieur au seuil orange. À chaque seuil, ntwrkperf envoie une seule alerte par domaine pour un même certificat, et une seule par date de fin pour un nom de domaine. Un renouvellement remet les deux seuils à zéro.

## Conditions d’envoi

- Pour un certificat, l’alerte « Panne » doit être cochée pour une URL au moins dont les contrôles le rencontrent.
- Pour un nom de domaine, une URL au moins de ce domaine doit avoir cette alerte.
- Les alertes partent vers les abonnés du domaine et les connecteurs concernés. Elles ne créent pas de ticket Jira ou ServiceNow.
- Une maintenance planifiée ne les suspend pas.

## Certificats

Chaque contrôle relève le certificat des destinations HTTPS qu’il rencontre. Pour une URL qui [suit les redirections](../redirections-http/fr.md), ce sont l’adresse de départ, les étapes intermédiaires et la destination finale. Ces informations viennent du contrôle lui-même, sans requête supplémentaire.

La page de l’URL et celle du domaine affichent l’échéance la plus proche avec le nom de l’hôte concerné. La liste complète se trouve dans le [détail du certificat](../certificat-tls/fr.md).

| Situation | Conséquence |
|---|---|
| Plusieurs URL ou plusieurs hôtes d’un domaine présentent le même certificat | Une seule alerte est envoyée. Elle cite les hôtes après « Présenté par ». |
| Deux domaines présentent le même certificat | Chaque domaine a son alerte, car leurs abonnés peuvent être différents. |
| Le certificat a déjà expiré | L’alerte indique « A expiré le » et la date, même si le contrôle a refusé ce certificat. |
| Les contrôles n’ont plus rencontré l’hôte depuis 24 heures | Son certificat n’est plus suivi. |
| Les contrôles passent par un proxy en `https://` | Le certificat du proxy n’est pas suivi. |

Un changement d’autorité, par exemple de Let’s Encrypt à une autre, envoie aussi une alerte. Il peut être voulu, mais signale parfois une erreur de configuration ou une interception. Un renouvellement par la même autorité est seulement noté dans le détail du certificat. Cette comparaison porte sur l’hôte des URL surveillées. Pour l’étendre à la destination d’une redirection, ajoutez une URL sur cet hôte.

## Noms de domaine

La date de fin est lue une fois par jour dans l’annuaire public du registre, avec le protocole RDAP. Seul le nom du domaine principal est transmis, même si vous surveillez un sous-domaine. La date s’affiche sur la page du domaine.

| Situation | Conséquence |
|---|---|
| Le registre ne publie pas la date | Le champ reste vide et aucune alerte n’est envoyée. ntwrkperf vérifie de nouveau chaque semaine. |
| Le registre ne répond pas | La dernière date connue est conservée. Un nouvel essai a lieu après une heure. |
| Le domaine appartient à un espace personnel | La date n’est pas recherchée. |

> [!NOTE]
> Le renouvellement d’un nom de domaine dépend de votre bureau d’enregistrement. ntwrkperf ne peut que signaler l’échéance. Gardez aussi un rappel dans votre calendrier pour les extensions qui ne publient pas leur date.
