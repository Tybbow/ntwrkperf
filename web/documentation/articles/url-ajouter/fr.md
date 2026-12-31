---
description: Saisissez l’adresse à surveiller, testez-la sans l’enregistrer, puis choisissez la fréquence de ses contrôles.
tache: Ajouter une première URL à surveiller
synonymes: [ajouter un site, nouvelle url, première url, surveiller un site, créer]
verifie: 2.6.11
---

Ajoutez une URL pour que ntwrkperf la contrôle à intervalle régulier et mesure chaque phase de sa réponse. La procédure suivante part de l’administration.

> [!NOTE]
> Avec un compte, ajoutez vos URL depuis « Mes URL ». Le formulaire « Basique » demande moins de réglages. Un espace personnel accepte 10 URL par défaut. Voir [Espaces personnels et « Mes URL »](../espaces/fr.md).

## Ouvrir le formulaire

1. Ouvrez l’administration, puis « URL surveillées ».
2. Choisissez « Ajouter une URL ».
3. Dans « URL à surveiller », saisissez l’adresse complète de la page, avec `http://` ou `https://`.
4. Dans « Fréquence (secondes) », indiquez l’intervalle entre deux contrôles. La valeur `60` correspond à un contrôle par minute.

![Formulaire « Ajouter une URL » avec l’adresse https://boutique.example/, le nom, l’icône du domaine et la fréquence.](/captures/fr/ajouter-une-url.webp "Les autres champs sont facultatifs. Sans nom, les listes affichent l’adresse de l’URL.")

> [!WARNING]
> Toute personne qui peut consulter l’URL voit son adresse complète, paramètres compris. N’y placez ni clé ni jeton. Utilisez un identifiant chiffré. Voir [Surveiller une URL protégée](../url-authentification/fr.md).

## Tester sans enregistrer

Choisissez « Tester sans enregistrer » pour envoyer une requête réelle depuis le serveur ntwrkperf. « Résultat du test » affiche le code HTTP, la durée de chaque phase, la taille de la réponse et l’adresse IP contactée. Si le test suit des redirections, il donne aussi la durée de chaque étape. Le test ne crée ni URL ni mesure.

| Résultat | Suite à donner |
|---|---|
| Code 2xx ou 3xx | Le serveur a répondu. Vous pouvez enregistrer l’URL. |
| « Cette adresse redirige vers … » | Le suivi des redirections est désactivé, et le résultat est celui de la première réponse. Pour contrôler la destination finale, cochez « Suivre les redirections HTTP » dans « Réponse attendue ». Voir [Suivre les redirections HTTP](../redirections-http/fr.md). |
| Code 403 ou 429 | Le site refuse peut-être les requêtes automatiques. Voir [Diagnostiquer les erreurs HTTP 403 et 429](../cas-403/fr.md). |
| Code 5xx | Le serveur a répondu par une erreur. Ouvrez la page dans un navigateur avant d’enregistrer l’URL. |
| Aucun code | La requête s’est arrêtée avant la réponse. Le message précise la raison, par exemple un nom de domaine inconnu ou un certificat invalide. |

## Enregistrer l’URL

1. Vérifiez la fréquence et le « Délai maximum (s) ».
2. Ouvrez « Réponse attendue » si un code 2xx ou 3xx ne suffit pas à confirmer que la page fonctionne. Vous pouvez exiger un texte, un en-tête ou une valeur JSON. Voir [Valider la réponse](../reponse-valider/fr.md).
3. Choisissez « Ajouter ».

Le premier contrôle a lieu dans les secondes qui suivent. Le domaine est créé à partir du nom d’hôte s’il n’existe pas encore.

> [!WARNING]
> L’interface ne permet pas de modifier l’adresse, la méthode HTTP ni le code attendu d’une URL enregistrée. Pour les changer, supprimez l’URL et ajoutez-la de nouveau. La suppression efface aussi ses mesures et ses incidents.

## Vérifier le premier contrôle

Ouvrez la page de l’URL. « Dernière requête » affiche l’heure du contrôle, le code HTTP et la durée de chaque phase. L’état « En ligne » indique que la réponse correspond à ce qui est attendu.

Si l’état est « En échec », lisez le message affiché sous l’état avant de modifier un réglage. [Interpréter les résultats d’un contrôle](../premier-controle/fr.md) décrit les cas les plus courants.

## Valeurs initiales

Sans changement dans [Valeurs par défaut des nouvelles URL](../valeurs-defaut/fr.md), le formulaire propose les réglages suivants.

| Réglage | Valeur initiale | Valeurs acceptées |
|---|---|---|
| Fréquence | 300 secondes | de 5 à 86 400 secondes |
| Délai maximum | 10 secondes | de 1 à 300 secondes |
| Réponse attendue | code 2xx ou 3xx | codes, texte, en-têtes, conditions JSON |
| Redirections | suivies, parcours complet mesuré | suivies ou non, parcours complet ou requête finale |
| Alertes | pannes, après 3 contrôles consécutifs | de 1 à 20 contrôles |
