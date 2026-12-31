---
description: Définissez les codes, les textes, les en-têtes et les conditions JSON qu’une réponse doit respecter pour réussir.
tache: Vérifier le contenu d’une réponse
synonymes: [codes acceptés, texte attendu, mot attendu, contenu de la page, jsonpath, expression régulière, regex, redirection, 200, faux positif, statut inattendu, content check]
verifie: 2.6.11
---

Une page peut répondre 200 et afficher une erreur. La partie « Réponse attendue » du formulaire vérifie aussi le contenu. Le contrôle réussit seulement si toutes les conditions sont remplies.

ntwrkperf examine la réponse dans l’ordre de ce tableau et s’arrête au premier écart. Le message affiché correspond à cet écart.

| Vérification | Message en cas d’échec |
|---|---|
| Codes HTTP acceptés | « statut 503 » |
| En-têtes de réponse attendus | « en-tête attendu absent » ou « valeur différente de celle attendue » |
| Texte présent dans la réponse | « texte attendu introuvable dans la réponse » |
| Texte absent de la réponse | « texte interdit présent dans la réponse » |
| Expression régulière | « expression régulière sans correspondance dans la réponse » |
| Conditions JSON | « valeur introuvable » ou « condition non remplie » |

## Codes HTTP acceptés

Sans réglage, tout code 2xx ou 3xx convient. Pour être plus strict, saisissez une liste séparée par des virgules.

| Saisie | Codes acceptés |
|---|---|
| `200` | 200 seulement |
| `200,204` | 200 et 204 |
| `2xx` | De 200 à 299 |
| `200-299,401` | De 200 à 299, et 401 |

Accepter 401 permet par exemple de vérifier qu’une page protégée répond bien, sans fournir d’identifiant. Les codes se choisissent à l’ajout de l’URL et ne se modifient plus ensuite dans l’interface.

## Texte présent ou absent

« Texte présent dans la réponse » exige un texte précis, « Texte absent de la réponse » en interdit un. La recherche porte sur le code source de la page, tient compte des majuscules et ne fait aucune conversion. Un `é` écrit `&eacute;` dans la page ne correspond pas à `é`.

Choisissez un texte propre au bon fonctionnement de la page, comme un bouton ou un pied de page. Évitez le titre du site, souvent présent aussi sur la page d’erreur.

> [!NOTE]
> Un contenu ajouté par JavaScript après le chargement n’est pas visible. ntwrkperf lit la réponse du serveur et n’exécute pas la page.

## Expression régulière et conditions JSON

« Expression régulière » demande au moins une correspondance dans la réponse. La syntaxe est celle du langage Go. Commencez par `(?i)` pour ignorer les majuscules. Les recherches avant et arrière, comme `(?=…)`, ne sont pas prises en charge.

« Conditions JSON » accepte une condition par ligne. Toutes doivent être vraies.

| Condition | Signification |
|---|---|
| `$.status == "ok"` | Le champ `status` vaut `ok`. |
| `$.db.latency < 200` | Le nombre est inférieur à 200. |
| `$.items[0].up == true` | Le premier élément de la liste est actif. |
| `$["nom complet"] != null` | Le champ, dont le nom contient une espace, n’est pas nul. |
| `$.version` | Le champ existe et ne vaut ni `null` ni `false`. |

Les opérateurs sont `==`, `!=`, `<`, `<=`, `>` et `>=`. Écrivez les textes entre guillemets droits. Un champ absent fait échouer la condition, même avec `!=`.

## En-têtes attendus

Saisissez une condition par ligne dans « En-têtes de réponse attendus ». `Cache-Control` vérifie que l’en-tête est présent. `Content-Type: json` vérifie que sa valeur contient `json`, sans tenir compte des majuscules.

## Redirections

« Suivre les redirections HTTP » détermine la réponse examinée.

| Réglage | Réponse examinée |
|---|---|
| Case cochée | La dernière, dans la limite du [nombre maximal de redirections](../redirections-http/fr.md#nombre-maximal-de-redirections) |
| Case décochée | La première. Un code 3xx réussit si vous n’avez pas limité les codes acceptés. |

Laissez la case décochée pour remarquer une redirection inattendue, par exemple vers une page de connexion. Voir [Suivre les redirections HTTP](../redirections-http/fr.md).

## Page de maintenance

Le champ « Maintenance » est examiné avant les autres vérifications. Si la réponse contient le terme choisi, l’URL passe « En maintenance » et les autres conditions ne sont pas évaluées. Voir [Détecter une page de maintenance](../maintenance-detectee/fr.md).

## Portée et confidentialité

Les vérifications portent sur les 10 premiers Mio de la réponse. Une réponse JSON plus longue ne peut pas être analysée et le contrôle échoue.

> [!WARNING]
> Le message d’échec est visible de toute personne qui consulte le site et figure dans les alertes. Il cite le texte attendu et la condition JSON qui a échoué. N’y mettez aucune donnée confidentielle. Le texte interdit, l’expression régulière et la valeur attendue d’un en-tête n’y figurent jamais.
