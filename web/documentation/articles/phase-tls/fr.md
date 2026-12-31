---
description: Comprenez ce que mesure la phase TLS et ce qui peut l’allonger ou l’interrompre.
tache: Comprendre le temps de négociation TLS
synonymes: [TLS, SSL, chiffrement, handshake, poignée de main, HTTPS, encryption, bad certificate]
verifie: 2.6.11
---

La phase TLS mesure la mise en place du chiffrement entre ntwrkperf et le site, une fois la connexion ouverte. Pendant cette phase, le serveur présente son certificat et les deux parties choisissent la version de TLS et la suite de chiffrement.

## Ce qui est mesuré

La mesure va du début à la fin de la négociation. Elle comprend la vérification du certificat. ntwrkperf demande TLS 1.2 ou une version plus récente.

Chaque contrôle négocie une nouvelle session. Un navigateur qui revient sur le site peut en reprendre une ancienne et passer moins de temps dans cette phase.

Derrière un proxy, la phase TLS reste celle du site. La négociation avec un proxy en `https://` est comptée dans la phase Proxy.

## Lire une valeur élevée

La négociation demande un ou deux allers-retours réseau. Comparez-la d’abord à la phase TCP, qui en représente environ un.

| Observation | Piste à vérifier |
|---|---|
| TLS et TCP augmentent ensemble | Le réseau entre le service de collecte et le serveur |
| TLS augmente seul | La charge du serveur ou de l’équipement qui porte le certificat |
| TLS est toujours élevé, alors que TCP est faible | Une chaîne de certificats longue, une clé de grande taille ou une configuration ancienne |

[Certificat et configuration TLS](../certificat-tls/fr.md) donne la version négociée, les versions acceptées et le détail de la chaîne.

## Le cas d’une adresse HTTP

Une adresse en `http://` n’est pas chiffrée. La phase TLS n’est pas exécutée et « — » remplace sa durée. Si le site redirige vers `https://` et que l’URL suit les redirections, la phase contient la négociation faite après la redirection.

## Négociation interrompue

Quand la négociation échoue, le contrôle échoue et la phase garde le temps déjà écoulé, avec la mention « en erreur » ou « interrompue ». L’erreur enregistrée indique le plus souvent la raison, par exemple un certificat expiré ou un nom absent du certificat. [Diagnostiquer un échec de négociation TLS](../cas-tls/fr.md) présente les messages et les solutions.
