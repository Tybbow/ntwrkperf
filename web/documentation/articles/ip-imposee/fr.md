---
description: Contrôlez un serveur précis derrière un nom de domaine, sans passer par la résolution DNS, ou imposez IPv4 ou IPv6.
tache: Contrôler un serveur par son adresse IP
synonymes: [ip à contacter, ip imposée, curl --resolve, sni, host, ipv4, ipv6, répartiteur de charge, load balancer, serveur précis, backend, avant bascule dns]
verifie: 2.6.11
---

Imposez une adresse IP pour contrôler un serveur donné tout en gardant le nom de domaine du site. Ce réglage sert à comparer les serveurs d’un répartiteur de charge ou à tester un serveur avant de modifier le DNS.

## Renseigner « IP à contacter »

1. Dans l’administration, ajoutez ou modifiez une URL.
2. Ouvrez la partie « Connexion ».
3. Dans « IP à contacter », saisissez une adresse IPv4 ou IPv6, par exemple `192.0.2.10` ou `2001:db8::10`.
4. Choisissez « Tester sans enregistrer ». « Adresse IP » doit afficher l’adresse saisie.
5. Enregistrez l’URL.

Sans nom saisi, la liste ajoute l’adresse IP après celle de l’URL, comme `https://www.example.com/ (192.0.2.10)`. Vous pouvez ajouter la même URL plusieurs fois avec des adresses IP différentes. [Identifier un serveur lent derrière un répartiteur](../cas-repartiteur/fr.md) utilise cette possibilité.

## Effet sur Host et SNI

La connexion part vers l’adresse IP saisie. Le nom d’hôte de l’URL reste utilisé dans l’en-tête `Host`, dans l’indication SNI de la négociation TLS et pour vérifier le certificat. Le serveur traite donc la requête comme celle d’un visiteur du site. La commande `curl --resolve` produit le même effet.

Le port reste celui de l’URL, soit 443 pour HTTPS et 80 pour HTTP si l’adresse n’en précise pas.

L’adresse imposée ne vaut que pour le nom d’hôte de l’URL. Si le serveur redirige vers un autre nom, celui-ci est résolu normalement.

> [!NOTE]
> Une URL avec une adresse IP imposée ne passe jamais par le proxy de sortie. Le serveur ntwrkperf doit pouvoir joindre cette adresse directement.

## Imposer IPv4 ou IPv6

« Version IP » agit après la résolution DNS, sans imposer d’adresse.

| Choix | Connexion |
|---|---|
| Automatique | IPv6 ou IPv4, selon les adresses trouvées et la première connexion établie |
| IPv4 | Adresses IPv4 seulement |
| IPv6 | Adresses IPv6 seulement |

Si le domaine n’a aucune adresse dans la version choisie, le contrôle échoue. Une adresse IP imposée doit correspondre à la version choisie, sinon l’enregistrement est refusé. Voir [Résolution IPv4 et IPv6](../famille-ip/fr.md).

Ce réglage est aussi disponible dans « Mes URL », contrairement à « IP à contacter ».

## Lire la phase DNS

Aucune résolution n’a lieu avec une adresse imposée. La phase DNS vaut zéro et la page de l’URL affiche l’adresse suivie de « imposée, sans DNS ». Un problème de résolution pour les visiteurs ne sera donc pas détecté par cette URL. Gardez une seconde URL sans adresse imposée pour le surveiller.

## Certificat non vérifié

« Ignorer les erreurs de certificat » accepte un certificat autosigné, expiré ou établi pour un autre nom. Le contrôle ne peut alors plus détecter ces défauts. Réservez cette option à un serveur interne dont vous maîtrisez le réseau. Elle n’est pas nécessaire avec « IP à contacter », puisque le nom vérifié reste celui de l’URL.
