---
description: Choisissez si une URL suit les redirections, ce que couvrent alors ses durées, et lisez le temps passé à chaque étape.
tache: Contrôler une adresse qui redirige
synonymes: [301, 302, 303, 307, 308, redirection, redirigé, chaîne de redirections, Location, trop de redirections, périmètre de la mesure, périmètre modifié, parcours complet, requête finale, première réponse, redirect chain, too many redirects, measurement scope, final request]
verifie: 2.6.11
---

Une adresse peut renvoyer vers une autre avec un code 301, 302, 303, 307 ou 308. Pour chaque URL, vous choisissez si ntwrkperf suit la redirection et si les durées comprennent le temps passé en redirections.

Dans cette page, une étape est une requête du parcours. La dernière étape est la requête finale.

## Suivre ou non les redirections

La case « Suivre les redirections HTTP » se trouve dans la partie « Réponse attendue » du formulaire de l’URL. Elle est décochée dans une installation neuve et peut être modifiée dans les [valeurs par défaut des nouvelles URL](../valeurs-defaut/fr.md).

| Case | Ce qui est contrôlé | Usage |
|---|---|---|
| Décochée | La réponse de redirection elle-même. Un code 301 est considéré comme un succès si aucun code n’est attendu. | Vérifier qu’une ancienne adresse redirige toujours |
| Cochée | La réponse de la requête finale, après 9 redirections au plus | Vérifier la page que voit un visiteur |

> [!WARNING]
> Sans suivi, un site qui redirige vers une page d’erreur paraît « En ligne ». Contrôlez l’adresse d’arrivée, ou cochez la case et ajoutez un texte attendu.

## Choisir le périmètre de la mesure

Quand la case est cochée, « Périmètre de la mesure » décide des requêtes comprises dans les durées.

| Choix | Durées retenues | Usage |
|---|---|---|
| « Parcours complet, redirections comprises », par défaut | Toutes les requêtes. Chaque phase additionne ses durées à chaque étape. | Suivre l’attente d’un visiteur qui ouvre l’adresse d’origine |
| « Requête finale uniquement » | La dernière requête seulement | Suivre la réponse de l’application, sans les redirections |

Prenons une adresse qui redirige deux fois.

| Étape | Adresse | Code | Durée |
|---|---|---|---|
| 1 | `http://example.org/` | 301 | 150 ms |
| 2 | `https://example.org/` | 302 | 250 ms |
| 3 | `https://www.example.org/` | 200 | 100 ms |

Le code et le temps enregistrés dépendent des deux réglages.

| Réglages de l’URL | Code | Temps total |
|---|---|---|
| Redirections non suivies | 301 | 150 ms |
| Redirections suivies, parcours complet | 200 | 500 ms |
| Redirections suivies, requête finale uniquement | 200 | 100 ms |

Une redirection vers un autre domaine ajoute une résolution DNS, une connexion et une négociation TLS. Avec le parcours complet, ces durées s’ajoutent à celles des autres étapes et l’attente de chaque réponse de redirection compte dans le TTFB.

Le périmètre s’applique aux graphiques, aux indicateurs, au p95, aux seuils de lenteur, au temps habituel, aux rapports et aux exports. Deux règles ne changent pas.

- La requête finale est la dernière requête envoyée, quel que soit son résultat. Si elle échoue ou reçoit un code 503, ntwrkperf l’enregistre telle quelle.
- Le délai maximum de l’URL couvre toujours le parcours entier.

## Lire chaque étape

Choisissez « Tester sans enregistrer » dans le formulaire de l’URL. Si le test suit au moins une redirection, le résultat indique le temps retenu pour la surveillance et quatre valeurs.

| Valeur | Calcul |
|---|---|
| Durée du parcours complet | Du départ de la première requête à la fin de la dernière |
| Durée cumulée des redirections | Du départ de la première requête au départ de la requête finale |
| Durée de la requête finale | Du départ de la requête finale à sa fin |
| Part du temps consacré aux redirections | Durée des redirections ÷ durée du parcours × 100 |

« Détail des redirections » s’ouvre sur un tableau qui donne le code et la durée de chaque phase, étape par étape. Choisissez une étape pour lire sa méthode, son protocole, l’adresse IP contactée, la destination demandée, le certificat et les en-têtes reçus. Les cookies, les jetons et les valeurs des paramètres d’adresse y sont masqués.

Si le parcours s’interrompt, la dernière étape indique la phase en cause et l’erreur. Toutes ces informations viennent du test lui-même, sans requête supplémentaire.

[Identifier une lenteur due aux redirections](../cas-redirections/fr.md) présente un exemple complet.

## Ce qui est conservé

Un contrôle planifié enregistre la dernière réponse, avec son code, son adresse IP et sa page. La validation porte aussi sur cette réponse. Le nombre de redirections suivies, leur durée cumulée et le périmètre appliqué sont enregistrés avec la mesure.

Le détail des étapes n’est pas conservé. Pour l’obtenir, lancez un test. Seul le dernier certificat relevé pour chaque destination HTTPS est gardé. Il figure dans le [détail du certificat](../certificat-tls/fr.md) et peut déclencher une [alerte d’expiration](../certificats-domaines/fr.md).

Sur la page de l’URL, « Dernière requête » résume le parcours, par exemple « 2 redirections comprises dans la mesure, soit 400 ms (80 % du parcours). » Avec « Requête finale uniquement », la ligne devient « Après 2 redirections de 400 ms au total, non comptées dans la mesure. »

La liste « Requêtes » donne la répartition de chaque contrôle. Survolez la mention « 2 redirections », touchez-la ou atteignez-la avec la touche Tab.

| Ligne de l’infobulle | Contenu |
|---|---|
| « 2 redirections » | Durée cumulée des redirections et leur part du parcours |
| « Requête finale » | Durée de la dernière requête et sa part du parcours |
| « Durée totale » | Durée du parcours complet, même si l’URL ne mesure que la requête finale |
| « Périmètre mesuré » | Périmètre appliqué à ce contrôle, donc à la colonne « Total » |

« Dernière tentative » remplace « Requête finale » si le contrôle s’est arrêté avant la fin de la dernière réponse. L’infobulle indique alors la phase et l’étape de l’arrêt.

## Modifier le périmètre d’une URL

Le nouveau périmètre s’applique aux contrôles suivants. Les mesures déjà enregistrées ne changent pas et ntwrkperf ne mélange pas les deux dans un même calcul. Cocher ou décocher « Suivre les redirections HTTP » a les mêmes effets.

| Élément | Après le changement |
|---|---|
| Disponibilité et échecs | Tous les contrôles de la période restent comptés. |
| Moyenne, médiane, p95, minimum et maximum | Ils portent sur les contrôles du dernier périmètre. Une note sous les indicateurs donne la date du changement, les bornes utilisées et le nombre de contrôles exclus. |
| Graphique de latence | Un trait « Périmètre modifié » marque le changement. La courbe s’interrompt à cet endroit. |
| Temps habituel | Le calcul reprend avec les nouvelles mesures. Il faut 24 heures et 30 contrôles réussis avant une nouvelle comparaison. |
| Seuils fixes | Ils gardent leur valeur. Vérifiez qu’elle convient au nouveau périmètre. |
| Incident de lenteur en cours | Il reste ouvert si les nouvelles durées dépassent aussi un seuil. Sinon, il se ferme avec l’état « Suivi interrompu », car aucun retour à la normale n’a été constaté. |
| Exports et rapports | Une colonne donne le périmètre de chaque ligne. |

Un contrôle qui n’a rencontré aucune redirection a la même durée dans tous les périmètres. Il reste donc compté après le changement.

> [!NOTE]
> Les mesures enregistrées avant l’ajout de ce réglage n’indiquent pas leur périmètre. Elles restent comptées tant que celui de l’URL n’a pas changé, ou s’il revient à sa valeur d’origine.

## Méthode et corps de la requête

Après un code 301, 302 ou 303, une requête POST, PUT ou PATCH devient une requête GET sans corps. Après un code 307 ou 308, elle garde sa méthode et son corps.

Le corps n’est envoyé qu’avec le même protocole, le même hôte et le même port que l’URL. Pour toute autre destination, ntwrkperf ne suit pas la redirection et le contrôle échoue avec le message « redirection 308 vers … non suivie ». Surveillez alors directement l’adresse indiquée.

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

ntwrkperf ne renvoie pas les cookies reçus pendant le parcours. Un site qui pose un cookie, puis redirige vers la même adresse, produit donc cette erreur même s’il s’affiche dans un navigateur. Surveillez une autre page, ou ajoutez le cookie attendu dans « En-têtes envoyés ».
