---
description: Choisissez le serveur DNS utilisé par les contrôles, ajoutez un secours et surveillez des noms connus seulement de votre réseau interne.
tache: Choisir le serveur DNS des contrôles
synonymes: [DNS_SERVER, cloudflare, google, systeme, DNS interne, résolveur, 1.1.1.1, 8.8.8.8, nom interne introuvable, internal DNS, resolver, DNS de secours]
verifie: 2.6.11
---

Le serveur DNS choisi ici traduit les noms des sites en adresses IP pour chaque contrôle. Il influence la durée de la phase DNS et les noms que ntwrkperf peut surveiller.

## Serveur public ou serveur interne

| Choix | Adresse | Utilisation |
|---|---|---|
| « Cloudflare » | `1.1.1.1` | Sites publics. C’est le choix par défaut. |
| « Google » | `8.8.8.8` | Sites publics |
| « DNS de la machine » | Celle du serveur ntwrkperf | Noms internes, ou réseau qui bloque les DNS publics |
| « Adresse IP » | Celle que vous saisissez | Un serveur DNS précis, par exemple `10.0.0.53` ou `10.0.0.53:5353` |

Un serveur public ne connaît pas les noms internes. Pour surveiller à la fois des sites publics et des noms internes, choisissez le serveur DNS de votre réseau s’il résout les deux.

## Choisir le serveur

1. Ouvrez « Paramètres > Surveillance > Résolution DNS ».
2. Dans « Serveur principal », choisissez un serveur.
3. Enregistrez.

Le changement s’applique en moins de dix secondes, sans redémarrage. Il concerne les contrôles, les tests manuels et la recherche des icônes. Les e-mails et les connecteurs utilisent toujours le DNS de la machine.

Ce choix l’emporte sur la variable `DNS_SERVER` du fichier `.env`. « Revenir au .env » le supprime. Dans ce fichier, la variable accepte `cloudflare`, `google`, `systeme` ou une adresse IP, avec jusqu’à deux secours séparés par des virgules.

## Ajouter un secours

Deux serveurs de secours sont possibles. Ils ne remplacent pas le serveur principal et ne reçoivent une demande que dans deux cas.

- Le serveur précédent renvoie une erreur.
- Il n’a pas répondu après 3 secondes.

Si le serveur principal répond que le nom n’existe pas, la réponse est acceptée et aucun secours n’est interrogé. Un secours ne permet donc pas de combiner un serveur public et un serveur interne.

L’attente du serveur principal est comprise dans la phase DNS. Une phase DNS supérieure à 3 secondes indique souvent qu’un secours a répondu. La page « Santé de la plateforme » compte ces cas dans « Résolutions par un DNS de secours ».

## Noms internes

Avec « DNS de la machine », un conteneur Docker interroge l’adresse `127.0.0.11`. Docker transmet la demande aux serveurs DNS du serveur ntwrkperf. Vérifiez que ce serveur résout le nom.

```bash
docker run --rm alpine nslookup intranet.example
```

La réponse doit contenir l’adresse IP attendue. Si ce n’est pas le cas, corrigez d’abord la configuration DNS du serveur, ou choisissez « Adresse IP » et indiquez le serveur DNS de votre réseau.

Vous pouvez aussi interroger directement ce serveur.

```bash
docker run --rm alpine nslookup intranet.example 10.0.0.53
```

## Vérifier le serveur utilisé

1. Dans « URL surveillées », choisissez « Modifier » sous une URL, puis « Interroger maintenant ».
2. Choisissez « Voir la page de cette URL ».
3. Dans « Configuration », lisez la ligne « Serveur DNS ».

Elle indique l’adresse du serveur qui a réellement répondu. Si le nom est introuvable, le message d’erreur cite le serveur interrogé. [Analyser un délai de résolution DNS](../cas-dns/fr.md) aide à trouver l’origine d’une résolution lente.
