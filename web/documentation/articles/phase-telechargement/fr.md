---
description: Comprenez ce que mesure la phase Téléchargement, quelle quantité de données est lue et ce que révèle un changement de taille.
tache: Comprendre le temps de téléchargement et la taille de la réponse
synonymes: [download, débit, taille, octets, 10 Mio, bande passante, page lourde, poids de la page, bandwidth, response size]
verifie: 2.6.11
---

La phase Téléchargement mesure la lecture de la réponse, du premier au dernier octet lu. L’interface l’affiche sous le nom « Download ».

## Ce qui est mesuré

Sa durée dépend du poids de la réponse, du débit et de la vitesse à laquelle le serveur envoie les données. Un serveur qui produit sa page morceau par morceau allonge cette phase, même si la page est légère.

ntwrkperf lit uniquement la réponse à l’adresse surveillée. Il ne charge ni les images, ni les styles, ni les scripts de la page, et n’exécute pas de JavaScript. La durée est donc plus courte que l’affichage complet dans un navigateur.

## Taille maximale lue

La lecture s’arrête quand la taille maximale de l’URL est atteinte, soit 10 Mio par défaut. La mesure s’arrête au même moment. Le contrôle n’échoue pas pour autant, mais la durée et la taille ne concernent que la partie lue.

Cette limite se règle par l’API, de 1 octet à 100 Mio, avec le champ `max_body_bytes`. Le formulaire ne la propose pas. Voir [URL surveillées](../api-ref-url/fr.md).

> [!NOTE]
> Une limite trop basse peut faire échouer une validation. Un texte attendu situé après la partie lue n’est pas trouvé et un document JSON coupé n’est pas lisible.

## Suivre la taille de la réponse

La taille enregistrée est celle de la réponse après décompression. Elle ne correspond pas au trafic réseau, souvent plus faible.

La page d’une URL contient un graphique « Taille de la réponse », avec les valeurs du début et de la fin de la période, et leur écart. Une baisse soudaine signale souvent une page d’erreur renvoyée avec un code 200, ou une page incomplète. Une hausse durable peut expliquer un téléchargement plus long.

Pour qu’un tel changement fasse échouer le contrôle, ajoutez un texte attendu. Voir [Valider la réponse](../reponse-valider/fr.md).

## Lire une valeur élevée

| Observation | Piste à vérifier |
|---|---|
| La taille a augmenté au même moment | Le contenu de la page |
| La taille n’a pas changé | Le débit entre le service de collecte et le site, ou un serveur qui envoie sa réponse lentement |
| TTFB très court et téléchargement long | Une réponse provisoire ou une page envoyée par morceaux. Voir [Attente du premier octet](../phase-ttfb/fr.md). |
| La phase s’arrête sur une erreur `unexpected EOF` | Le serveur ou un intermédiaire a coupé la connexion avant la fin |
