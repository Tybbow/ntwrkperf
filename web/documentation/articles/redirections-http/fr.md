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
| Cochée | La page d’arrivée, en 10 requêtes au plus | Vérifier la page que voit un visiteur |

> [!WARNING]
> Sans suivi, un site qui redirige vers une page d’erreur paraît « En ligne ». Contrôlez l’adresse d’arrivée, ou cochez la case et ajoutez un texte attendu.

## Ce qui est conservé

Seule la dernière réponse est enregistrée, avec son code, son adresse IP et sa page. Les réponses intermédiaires ne sont pas gardées. La validation porte aussi sur la dernière réponse.

## Méthode et corps de la requête

Après un code 301, 302 ou 303, une requête POST, PUT ou PATCH devient une requête GET sans corps. Après un code 307 ou 308, elle garde sa méthode et son corps.

Le corps n’est envoyé qu’avec le même protocole, le même hôte et le même port que l’URL. Pour toute autre destination, ntwrkperf ne suit pas la redirection et le contrôle échoue avec le message « redirection 308 vers … non suivie ». Surveillez alors directement l’adresse indiquée.

## Durées additionnées

Avec le suivi, chaque phase additionne les durées de toutes les étapes. Une redirection vers un autre domaine ajoute une résolution DNS, une connexion et une négociation TLS. L’attente de chaque réponse de redirection compte dans le TTFB.

Pour mesurer uniquement la page d’arrivée, surveillez directement son adresse.

## Ce que reçoit chaque étape

ntwrkperf compare le protocole, le nom d’hôte et le port de chaque étape à ceux de l’URL. Un sous-domaine, un autre port et le passage de `http://` à `https://` sont des destinations différentes.

| Réglage de l’URL | Mêmes protocole, hôte et port | Destination différente |
|---|---|---|
| Identifiant | Envoyé | Non envoyé |
| En-têtes personnalisés | Envoyés | Non envoyés, sauf `Accept`, `Accept-Encoding`, `Accept-Language`, `Cache-Control` et `Pragma` |
| `User-Agent` personnalisé | Envoyé | Remplacé par celui d’un navigateur |

L’en-tête `Referer` suit la règle des navigateurs. Il contient l’adresse complète de l’étape précédente si la destination est la même, et seulement son protocole, son hôte et son port sinon.

Si la chaîne revient à l’adresse de départ après être passée ailleurs, les en-têtes personnalisés sont de nouveau envoyés, mais pas l’identifiant.

> [!NOTE]
> Si la page d’arrivée demande un identifiant ou un en-tête personnalisé, surveillez son adresse finale, par exemple `https://www.example.org/` au lieu de `http://example.org/`. Voir [Surveiller une URL protégée](../url-authentification/fr.md).

## Lire la chaîne complète

`curl` affiche chaque étape, avec son code et sa destination.

```bash titre="Afficher les redirections"
curl -sIL https://www.example.org/ | grep -iE '^(HTTP|location)'
```

## Refus après dix requêtes

L’erreur « trop de redirections » signale que la dixième réponse redirige encore. Il s’agit presque toujours d’une boucle, par exemple entre `http://` et `https://`, ou entre l’adresse avec `www` et l’adresse sans. Corrigez la règle de redirection du site, puis relancez un contrôle.
