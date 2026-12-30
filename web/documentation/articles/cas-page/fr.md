---
description: Retrouvez la page reçue lors d’un contrôle, lisez ses en-têtes et vérifiez son contenu avant de la transmettre.
tache: Voir ce que le serveur a répondu
synonymes: [page reçue, réponse enregistrée, en-têtes de réponse, corps de la réponse, trace, aperçu, page d’erreur, saved response, response body, response headers]
verifie: 2.6.11
---

Consultez la réponse reçue pendant un contrôle pour comprendre un échec passé. Vous voyez ce que le serveur a envoyé à ce moment, même si le site a changé depuis.

## Savoir si la page est conservée

| Contrôle | Page conservée |
|---|---|
| En échec, avec une réponse du serveur | Oui |
| En maintenance détectée | Oui |
| Réussi | Seulement si « Garder la page de chaque requête » est coché pour cette URL |
| Sans réponse, par exemple après un délai dépassé | Non, il n’y a rien à conserver |
| Lancé avec « Interroger maintenant » | Non |

La page d’un échec est gardée autant que sa mesure, celle d’un contrôle réussi 48 heures par défaut. Voir [Conservation des mesures et des pages reçues](../conservation/fr.md).

## Retrouver le contrôle

1. Ouvrez la page de l’URL et descendez jusqu’à « Requêtes ».
2. Cherchez le contrôle à son heure, à son code et à son résultat. « Afficher les requêtes précédentes » charge les plus anciens.
3. Choisissez « Page » au bout de la ligne.

Le bouton n’apparaît que sur les contrôles dont la page est conservée. Si la fenêtre indique « Cette page n’est plus conservée ou n’est pas accessible », sa durée de conservation vient de se terminer.

## Lire les en-têtes et le contenu

La fenêtre « Page reçue » rappelle l’heure, le code, le protocole et la taille, puis propose jusqu’à trois affichages.

| Affichage | Contenu |
|---|---|
| « Aperçu » | La page HTML, sans ses scripts, ses images ni ses feuilles de style externes. Sa présentation diffère donc de celle d’un navigateur. |
| « Texte » | Le code source reçu, à utiliser pour chercher un texte attendu |
| « En-têtes » | Les en-têtes de la réponse, avec leur valeur ou la mention `[masqué]` |

Une image ou un fichier binaire n’a que l’affichage « En-têtes ». Au-delà de 1 Mio, seul le début de la page est conservé et la fenêtre l’indique.

| Élément | Ce qu’il aide à trouver |
|---|---|
| Le titre et le message de la page | L’application ou l’équipement qui a produit l’erreur |
| `Server`, `Via` | Le serveur ou l’intermédiaire qui a répondu |
| `Content-Type` | Une page HTML renvoyée à la place d’un document JSON, par exemple |
| `Age`, `Cache-Control` | Une réponse fournie par un cache |
| `Retry-After` | Le délai demandé avant un nouvel essai |

Pour une validation en échec, cherchez le texte attendu dans l’affichage « Texte », en respectant les majuscules et les accents. Voir [Valider la réponse](../reponse-valider/fr.md).

## Relire la page avant de la partager

Dans les en-têtes, ntwrkperf masque les valeurs des cookies, des jetons, des en-têtes d’authentification et des paramètres d’adresse. Le contenu de la page est conservé tel quel. Une page d’erreur peut contenir un nom, une adresse e-mail, un jeton, une adresse interne ou des détails sur l’application.

> [!WARNING]
> Copiez seulement l’extrait utile et relisez-le avant de l’envoyer. En mode Public ou Interne, toute personne qui ouvre le site peut lire les pages conservées des URL qu’elle voit.

Par l’API, [Lire la page reçue d’un contrôle](../api-ref-mesures/fr.md#get-api-monitors-id-checks-check-trace) renvoie les mêmes informations.
