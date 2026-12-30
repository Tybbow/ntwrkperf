---
description: Ajoutez la même adresse pour chaque serveur, avec une IP imposée, puis comparez leurs temps de réponse à ceux du répartiteur.
tache: Comparer plusieurs serveurs derrière un répartiteur
synonymes: [répartiteur de charge, load balancer, serveur lent, plusieurs serveurs, backend, nœud, curl --resolve, SNI]
verifie: 2.6.11
---

Derrière un répartiteur de charge, un seul serveur lent suffit à ralentir une partie des réponses. Des mesures séparées permettent de le trouver.

> [!NOTE]
> « IP à contacter » est réservé à l’administration. Le formulaire de « Mes URL » ne propose pas ce réglage.

## Créer une URL par serveur avec « IP à contacter »

1. Dans l’administration, ouvrez « URL surveillées », puis choisissez « Ajouter une URL ».
2. Saisissez l’adresse publique du site, par exemple `https://boutique.example/`.
3. Dans « Nom (facultatif) », désignez le serveur, par exemple « Boutique, serveur 1 ».
4. Ouvrez « Connexion » et saisissez l’adresse du premier serveur dans « IP à contacter ».
5. Choisissez « Tester sans enregistrer », puis « Ajouter ».
6. Recommencez pour chaque serveur, avec la même adresse et la même fréquence.

ntwrkperf accepte ces ajouts, car deux URL dont l’IP imposée diffère ne sont pas des doublons.

## Comparer les serveurs avec le même nom d’hôte et le même SNI

La connexion part vers l’adresse IP indiquée. Le nom de l’URL reste utilisé pour l’en-tête `Host` et pour le SNI. Chaque serveur reçoit donc la même demande et présente le même certificat que pour un visiteur.

## Tester le chemin via le répartiteur

Ajoutez une dernière URL avec l’adresse du répartiteur dans « IP à contacter ». Une URL avec une IP imposée ne passe jamais par le proxy de sortie. Si vous laissez le champ vide et qu’un proxy est configuré, vous comparez deux chemins réseau différents.

| URL | IP à contacter | Ce qu’elle mesure |
|---|---|---|
| Boutique, serveur 1 | `192.0.2.11` | Le premier serveur, sans le répartiteur |
| Boutique, serveur 2 | `192.0.2.12` | Le second serveur, sans le répartiteur |
| Boutique, répartiteur | `192.0.2.10` | Le répartiteur et le serveur qu’il choisit |

Après plusieurs heures, ouvrez chaque URL sur la même période et comparez la médiane et le p95.

| Ce que vous constatez | Suite de l’examen |
|---|---|
| Un serveur a un TTFB plus élevé que les autres. | Comparez sa charge et ses journaux avec ceux d’un autre serveur. |
| Un serveur a une phase Connexion plus élevée. | Vérifiez le trajet réseau entre ntwrkperf et ce serveur. |
| Le répartiteur est plus lent que tous les serveurs. | Examinez le répartiteur et sa file d’attente. |
| Toutes les URL ralentissent ensemble. | Cherchez une cause commune, par exemple la base de données. |

## Contrôler les biais de charge et de cache

- Les contrôles ne partent pas au même instant. Comparez des périodes de plusieurs heures, pas deux mesures isolées.
- Le serveur interrogé directement reçoit aussi le trafic que lui envoie le répartiteur. Un écart peut venir de sa charge, et non de sa configuration.
- Un serveur retiré du répartiteur ne reçoit plus que les contrôles. Son cache peut être moins rempli que celui des autres.
- ntwrkperf ne conserve pas les cookies entre deux contrôles. Un répartiteur qui associe chaque visiteur à un serveur traite donc chaque contrôle comme une première visite.

[Comprendre le p95](../p95/fr.md) explique comment comparer deux séries de mesures.
