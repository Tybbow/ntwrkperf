---
description: Comprenez ce que mesure la phase TCP, pourquoi elle dépend surtout du réseau et pourquoi elle se répète à chaque contrôle.
tache: Comprendre le temps de connexion TCP
synonymes: [TCP, SYN, connexion, distance réseau, connexion neuve, connexion réutilisée, keep-alive, reused connection, new connection, connexion refusée, connection refused, i/o timeout, dial tcp]
verifie: 2.6.11
---

La phase TCP mesure l’ouverture de la connexion avec le serveur du site. Sa durée est proche d’un aller-retour réseau entre le service de collecte et ce serveur.

## Ce qui est mesuré

La mesure va de la première tentative de connexion à la première connexion établie. Si le nom du site correspond à plusieurs adresses, ntwrkperf peut en essayer une autre avant de réussir. Ces essais sont compris dans la phase.

Derrière un proxy, il s’agit de la connexion au proxy, pas au site. Si l’administrateur a choisi de ne pas distinguer le proxy, la phase s’appelle « Connexion » et comprend aussi sa réponse. Voir [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md).

## Lire une valeur élevée

| Observation | Piste à vérifier |
|---|---|
| La valeur est stable et élevée | La distance entre le service de collecte et le serveur. Un site hébergé sur un autre continent peut demander plus de 100 ms. |
| La valeur augmente pour toutes les URL | Le réseau du service de collecte |
| La valeur augmente pour une seule URL | Le trajet réseau vers ce serveur, ou un serveur saturé qui accepte les connexions lentement |
| Un pic isolé proche de 1 ou 3 secondes | Un paquet perdu, renvoyé après un délai |

Le travail de l’application n’intervient pas dans cette phase. Il est mesuré par l’[attente du premier octet](../phase-ttfb/fr.md).

## Une connexion neuve à chaque contrôle

ntwrkperf ouvre une connexion pour chaque contrôle et la ferme ensuite. Un navigateur réutilise au contraire la même connexion pour plusieurs requêtes vers un site. Le temps mesuré correspond donc à celui d’un premier visiteur et peut être plus long que celui affiché par un navigateur déjà connecté.

Cette méthode permet de comparer les contrôles entre eux, car aucun ne profite de la connexion du précédent.

## Phase absente et durée nulle

| Affichage | Signification |
|---|---|
| « — » | Aucune connexion n’a été ouverte. Le contrôle s’est arrêté avant, par exemple pendant la résolution DNS. |
| 0,0 ms | La connexion a duré moins de 0,05 ms. Cela arrive quand le serveur est sur la même machine ou le même réseau. Voir [Unités, précision et arrondis](../precision-mesures/fr.md). |

## Connexion impossible

| Erreur | Signification |
|---|---|
| `connect: connection refused`, avec la mention « en erreur » sur TCP | La machine répond, mais aucun programme n’écoute sur ce port. Vérifiez le port de l’URL et l’état du service. |
| « délai maximum dépassé », avec la mention « interrompue » sur TCP | Aucune réponse avant le délai maximum. Vérifiez le pare-feu, le routage et l’adresse IP. |
| `no route to host` | Le réseau ne sait pas joindre cette adresse. |
