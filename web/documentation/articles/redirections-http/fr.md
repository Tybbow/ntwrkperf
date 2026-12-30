---
description: Choisissez si une URL suit les redirections et découvrez ce que ntwrkperf mesure et conserve dans ce cas.
tache: Contrôler une adresse qui redirige
synonymes: [301, 302, 303, 307, 308, redirection, redirigé, chaîne de redirections, Location, trop de redirections, redirect chain, too many redirects]
verifie: 2.6.11
---

Une adresse peut renvoyer vers une autre avec un code 301, 302, 303, 307 ou 308. Vous choisissez pour chaque URL si ntwrkperf suit cette redirection.

## Suivre ou non les redirections

La case « Suivre les redirections » se trouve dans le formulaire de l’URL. Elle est décochée dans une installation neuve et peut être modifiée dans les [valeurs par défaut des nouvelles URL](../valeurs-defaut/fr.md).

| Case | Ce qui est contrôlé | Usage |
|---|---|---|
| Décochée | La réponse de redirection elle-même. Un code 301 est considéré comme un succès si aucun code n’est attendu. | Vérifier qu’une ancienne adresse redirige toujours |
| Cochée | La page d’arrivée, après 10 redirections au plus | Vérifier la page que voit un visiteur |

> [!WARNING]
> Sans suivi, un site qui redirige vers une page d’erreur paraît « En ligne ». Contrôlez l’adresse d’arrivée, ou cochez la case et ajoutez un texte attendu.

## Ce qui est conservé

Seule la dernière réponse est enregistrée, avec son code, son adresse IP et sa page. Les réponses intermédiaires ne sont pas gardées. La validation porte aussi sur la dernière réponse.

Une requête POST devient une requête GET sans corps après un code 301, 302 ou 303. Elle garde sa méthode et son corps après un code 307 ou 308.

## Durées additionnées

Avec le suivi, chaque phase additionne les durées de toutes les étapes. Une redirection vers un autre domaine ajoute une résolution DNS, une connexion et une négociation TLS. L’attente de chaque réponse de redirection compte dans le TTFB.

Pour mesurer uniquement la page d’arrivée, surveillez directement son adresse.

## Authentification et redirections

L’[identifiant](../url-authentification/fr.md) d’une URL n’est envoyé qu’au site de départ et à ses sous-domaines. Une redirection vers un autre site ne le reçoit pas.

## Lire la chaîne complète

`curl` affiche chaque étape, avec son code et sa destination.

```bash titre="Afficher les redirections"
curl -sIL https://www.example.org/ | grep -iE '^(HTTP|location)'
```

## Refus après dix redirections

L’erreur « trop de redirections » signale une chaîne de plus de 10 étapes. Il s’agit presque toujours d’une boucle, par exemple entre `http://` et `https://`, ou entre l’adresse avec `www` et l’adresse sans. Corrigez la règle de redirection du site, puis relancez un contrôle.
