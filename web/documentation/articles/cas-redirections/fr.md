---
description: Mesurez la part des redirections dans le temps de réponse d’une URL, trouvez l’étape la plus longue et supprimez celles qui sont inutiles.
tache: Savoir si les redirections ralentissent un site
synonymes: [redirections lentes, redirection lente, temps des redirections, part des redirections, trop d’étapes, http vers https, sans www vers www, application rapide mais temps élevé, slow redirect, redirect time, redirect latency, redirect overhead]
verifie: 2.6.11
---

Une application rapide peut donner un temps de réponse élevé si son adresse redirige plusieurs fois. Suivez ces étapes quand le temps total d’une URL dépasse nettement la durée de traitement notée par le serveur.

## Vérifier si l’URL redirige

Ouvrez la page de l’URL. Dans « Dernière requête », lisez la ligne placée au-dessus des phases.

| Ce que vous lisez | Interprétation |
|---|---|
| « 2 redirections comprises dans la mesure, soit 400 ms (80 % du parcours). » | Le temps total comprend les redirections. La réponse de l’application n’en représente que 20 %. |
| « Après 2 redirections de 400 ms au total, non comptées dans la mesure. » | Le temps total ne porte que sur la requête finale. Un visiteur attend 400 ms de plus. |
| « La réponse demande une redirection, que l’URL ne suit pas. » | Le temps total est celui de la réponse de redirection. |
| Aucune de ces lignes | L’adresse ne redirige pas. Suivez [Analyser une lenteur](../cas-lenteur/fr.md). |

Pour un contrôle plus ancien, survolez la mention « 2 redirections » dans la liste « Requêtes ». Elle donne la durée des redirections, celle de la requête finale et leur part du parcours.

## Mesurer chaque étape

1. Choisissez « Modifier » sous l’URL, puis « Tester sans enregistrer ».
2. Comparez « Durée cumulée des redirections » et « Durée de la requête finale ».
3. Ouvrez « Détail des redirections ».

Voici le tableau obtenu pour `http://boutique.example/`, en millisecondes. Les valeurs sont données en exemple.

| Étape | Destination | HTTP | DNS | TCP | TLS | TTFB | Téléchargement | Total |
|---|---|---|---|---|---|---|---|---|
| 1 | http://boutique.example/ | 301 | 5 | 10 | — | 130 | 5 | 150 |
| 2 | https://boutique.example/ | 302 | 5 | 10 | 20 | 210 | 5 | 250 |
| 3 | https://www.boutique.example/ | 200 | 5 | 10 | 20 | 60 | 5 | 100 |

```figure
type: comparaison
legende: Les deux redirections occupent 400 ms sur 500, soit 80 % du parcours. L’application répond en 60 ms.
avant: { titre: Les deux redirections, phases: { dns: 10, connect: 20, tls: 20, ttfb: 340, download: 10 }, total: 400 }
apres: { titre: La requête finale, phases: { dns: 5, connect: 10, tls: 20, ttfb: 60, download: 5 }, total: 100 }
```

Rendre l’application deux fois plus rapide ferait gagner 30 ms. Supprimer la deuxième redirection en ferait gagner 250.

## Trouver la cause

| Ce que vous constatez | Piste à vérifier |
|---|---|
| Un TTFB long sur une réponse de redirection | La redirection vient de l’application, qui démarre un traitement complet pour l’envoyer. Déplacez la règle vers le serveur web ou le CDN. |
| Une étape vers `https://`, puis une autre vers `www` | Deux règles se suivent. Redirigez directement vers l’adresse finale. |
| Une phase DNS longue à une étape intermédiaire | La zone DNS de ce nom. Voir [Analyser un délai de résolution DNS](../cas-dns/fr.md). |
| Une étape vers une page de connexion, de langue ou de consentement | Le site l’impose à un premier visiteur. Surveillez aussi la page d’arrivée, avec sa propre URL. |

ntwrkperf ouvre une connexion neuve à chaque étape. Un navigateur garde la sienne quand deux étapes ont le même protocole, le même hôte et le même port. Son parcours peut donc être plus court.

## Rediriger en une seule étape

Envoyez directement chaque ancienne adresse vers l’adresse finale. Avec nginx, cette règle remplace les deux redirections de l’exemple.

```text titre="nginx, une seule redirection"
server {
    listen 80;
    server_name boutique.example www.boutique.example;
    return 301 https://www.boutique.example$request_uri;
}
```

Une règle semblable est nécessaire pour `https://boutique.example/`, avec un certificat valable pour ce nom. Corrigez aussi les liens et les favoris qui contiennent l’ancienne adresse, car une redirection supprimée est plus rapide qu’une redirection optimisée.

Relancez ensuite « Tester sans enregistrer ». Le résultat doit indiquer une seule redirection.

## Choisir ce que vous surveillez

| Objectif | Réglage de l’URL |
|---|---|
| Suivre l’attente d’un visiteur | « Parcours complet, redirections comprises » |
| Suivre la réponse de l’application | « Requête finale uniquement » |
| Vérifier que l’ancienne adresse redirige toujours | « Suivre les redirections HTTP » décoché, avec `301` dans les codes HTTP acceptés |

ntwrkperf enregistre les deux durées dans les deux premiers cas. L’[export CSV](../export-csv/fr.md) les donne dans les colonnes `parcours_ms` et `requete_finale_ms`. Avant de changer le périmètre d’une URL existante, lisez [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).
