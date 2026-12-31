---
description: Vérifiez si le site a répondu comme prévu et, sinon, à quelle étape la requête s’est arrêtée.
tache: Comprendre le résultat d’un contrôle
synonymes: [résultat, code HTTP, phase interrompue, phase en erreur, adresse IP, statut, échec]
verifie: 2.6.11
---

Après l’ajout d’une URL, ouvrez sa page. « Dernière requête » présente le résultat de son premier contrôle.

## Réussite ou échec

Un contrôle réussit quand ces trois conditions sont remplies.

- La réponse arrive avant le délai maximum de l’URL, fixé à 10 secondes par défaut.
- Le code HTTP est accepté. Sans réglage particulier, tous les codes 2xx et 3xx le sont.
- Le contenu correspond aux vérifications de « Réponse attendue », s’il y en a.

Sinon, le contrôle échoue et la page de l’URL affiche la raison. Un seul échec suffit pour que l’URL passe à l’état « En échec ». L’incident ne s’ouvre qu’après plusieurs échecs consécutifs, 3 par défaut. Voir [Ouverture et fermeture d’un incident](../incident-cycle/fr.md).

## Les durées par phase

« Dernière requête » affiche la durée de chaque phase, de la résolution DNS au téléchargement. Quand la requête s’arrête avant la fin, la phase en cause est en rouge, avec la mention « interrompue » si le délai maximum est atteint, ou « en erreur » dans les autres cas. Les phases suivantes affichent « — », car elles n’ont pas eu lieu.

```figure
type: cascade
legende: Exemple d’un délai dépassé pendant la connexion. Un pare-feu, une coupure du réseau ou un serveur arrêté peuvent produire ce résultat.
interrompue: connect
phases: { dns: 12, connect: 9988, tls: 0, ttfb: 0, download: 0 }
total: 10000
```

[Une requête, phase par phase](../requete-phases/fr.md) décrit ce que mesure chaque phase et ses états possibles.

Si l’URL suit des redirections, une ligne placée au-dessus des phases indique leur nombre et leur durée. Voir [Suivre les redirections HTTP](../redirections-http/fr.md).

## Code, taille, adresse IP et serveur DNS

| Information | Signification |
|---|---|
| Code HTTP | Le code de la réponse finale, après les redirections éventuelles. |
| Taille | Le nombre d’octets lus après décompression, dans la limite de 10 Mio par défaut. |
| Adresse IP | L’adresse contactée. La mention qui la suit précise son origine, par exemple « résolue par le DNS » ou « imposée, sans DNS ». |
| Serveur DNS | Le serveur qui a répondu à la résolution du nom. |

## Que faire après un échec

| Ce que vous lisez | Première vérification |
|---|---|
| Réponse 403 ou 429 | Le site refuse peut-être les requêtes automatiques. Voir [Diagnostiquer les erreurs HTTP 403 et 429](../cas-403/fr.md). |
| Réponse 5xx | Le réseau et le chiffrement ont fonctionné. Consultez les journaux du serveur qui héberge le site. |
| Délai dépassé | Repérez la phase « interrompue ». Le message la nomme aussi, par exemple « délai maximum dépassé (phase TLS) ». |
| Nom de domaine inconnu | Relisez l’adresse saisie, puis vérifiez le serveur DNS utilisé. Un nom interne demande souvent le DNS de l’entreprise. Voir [Choisir le serveur DNS](../dns-serveur/fr.md). |
| Texte attendu introuvable | Comparez le texte saisi dans « Réponse attendue » avec la page reçue. |

Pour lancer un nouveau contrôle sans attendre, choisissez « Modifier » sous l’URL, dans l’administration ou dans « Mes URL », puis « Interroger maintenant ». Le résultat est enregistré dans l’historique.
