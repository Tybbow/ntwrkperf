---
description: Vérifiez si un serveur a répondu en HTTP/1.1 ou en HTTP/2 et découvrez les limites de cette information.
tache: Connaître la version HTTP utilisée par un site
synonymes: [HTTP/2, HTTP/1.1, HTTP/3, QUIC, ALPN, h2, protocole négocié, protocol version]
verifie: 2.6.11
---

ntwrkperf propose HTTP/2 à chaque serveur HTTPS. Le serveur l’accepte ou répond en HTTP/1.1. Aucun réglage n’impose une version.

## Protocoles proposés

| Adresse | Protocole |
|---|---|
| `https://` | HTTP/2 si le serveur l’accepte, HTTP/1.1 sinon. Le choix se fait pendant la négociation TLS. |
| `http://` | HTTP/1.1 |

HTTP/3 n’est pas utilisé. Un site qui le propose est contrôlé en HTTP/2 ou en HTTP/1.1.

Chaque contrôle n’envoie qu’une requête sur une connexion neuve. Le principal avantage de HTTP/2, qui est de charger plusieurs fichiers en même temps, n’apparaît donc pas dans les mesures.

## Lire le protocole négocié

Le protocole est affiché à deux endroits.

- « Résultat du test », dans le formulaire d’une URL, après un clic sur « Tester sans enregistrer »
- L’en-tête d’une [page reçue](../cas-page/fr.md), à côté du code HTTP

La fenêtre du cadenas présente aussi la configuration TLS de l’hôte. Voir [Certificat et configuration TLS](../certificat-tls/fr.md).

## Ce qui n’est pas enregistré

Le protocole n’est pas gardé avec chaque mesure. Vous ne pouvez donc pas savoir, pour un contrôle ancien sans page reçue, si le serveur avait répondu en HTTP/2. Les exports CSV ne contiennent pas cette information.

## Comparer deux versions

Utilisez un outil externe depuis la même machine que ntwrkperf, par exemple `curl`.

```bash titre="Comparer HTTP/1.1 et HTTP/2"
for v in --http1.1 --http2; do
  curl -s -o /dev/null $v -w '%{http_version} : premier octet à %{time_starttransfer} s, total %{time_total} s\n' https://www.example.org/
done
```

Répétez la commande plusieurs fois avant de conclure. Une seule mesure peut être influencée par le cache du serveur ou par le réseau.
