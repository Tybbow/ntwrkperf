---
description: Reliez les réponses du DNS à l’adresse que ntwrkperf contacte et choisissez entre IPv4 et IPv6.
tache: Contrôler une URL en IPv4 ou en IPv6
synonymes: [IPv4, IPv6, enregistrement A, enregistrement AAAA, double pile, dual stack, AAAA record, version ip]
verifie: 2.6.11
---

Un nom de domaine peut avoir des adresses IPv4 (enregistrements A) et IPv6 (enregistrements AAAA). Le réglage « Version IP » d’une URL détermine celles que ntwrkperf utilise.

## Choisir la version

| Version IP | Adresses utilisées |
|---|---|
| « Automatique » | IPv4 et IPv6, comme un navigateur. Si la première adresse tarde à répondre, l’autre famille est essayée. |
| « IPv4 » | Uniquement les enregistrements A |
| « IPv6 » | Uniquement les enregistrements AAAA |

Ce réglage se trouve dans la partie « Connexion » du formulaire. Il s’applique uniquement à cette URL.

> [!NOTE]
> Le service de collecte doit disposer d’une connexion IPv6 pour contrôler une URL en IPv6. Dans Docker, le réseau des conteneurs n’en a pas toujours une.

## Vérifier l’adresse jointe

L’adresse IP contactée est enregistrée avec chaque mesure. Elle apparaît sur la page de l’URL, dans la liste des requêtes et dans l’export CSV. Dans la liste, une adresse différente de celle de la requête précédente est mise en évidence.

Les autres adresses renvoyées par le DNS ne sont pas conservées. Pour les afficher, interrogez le DNS depuis la machine du service de collecte.

```bash titre="Lister les adresses d’un nom"
dig +short A www.example.org
dig +short AAAA www.example.org
```

## Conséquences sur la mesure

Les deux familles peuvent mener à des serveurs différents ou suivre des chemins réseau différents. En « Automatique », deux contrôles successifs peuvent donc joindre deux adresses et donner des durées de connexion différentes.

Pour suivre séparément les deux chemins, créez deux URL avec la même adresse, l’une en « IPv4 », l’autre en « IPv6 ». ntwrkperf l’accepte, car la version IP les distingue. Voir [Comparer les performances en IPv4 et IPv6](../cas-ip/fr.md).

## Erreurs fréquentes

| Erreur | Signification |
|---|---|
| `lookup … no such host` avec « IPv6 » | Le nom n’a pas d’enregistrement AAAA. |
| `network is unreachable` | La machine ou le conteneur n’a pas de route pour cette famille d’adresses. |
