---
description: Repérez un site en travaux dont la réponse HTTP 200 donne l’impression qu’il fonctionne normalement.
tache: Une page de maintenance est comptée comme un succès
synonymes: [page de maintenance, code 200 pendant une maintenance, faux positif, travaux, maintenance page, false positive, site en travaux affiché en ligne]
verifie: 2.6.11
---

Certains sites affichent une page de maintenance avec le code 200. Sans vérification du contenu, ntwrkperf considère ce contrôle comme réussi et l’URL reste « En ligne ».

## Reconnaître la situation

Comparez les contrôles récents avec ceux d’une période normale, dans le tableau des requêtes de l’URL.

| Indice | Pourquoi |
|---|---|
| La taille change brusquement et reste stable | La page de maintenance est toujours la même. |
| Le TTFB devient très court | Le serveur envoie une page fixe, sans exécuter l’application. |
| Le code reste 200 | La page de maintenance n’utilise pas le code 503. |

Un déploiement peut aussi changer la taille et la vitesse d’une page. Ces indices ne suffisent pas. Ouvrez l’adresse dans un navigateur ou affichez la page reçue avant de conclure.

## Régler la détection

1. Affichez la page de maintenance et relevez une phrase qui n’existe pas sur la page normale.
2. Modifiez l’URL et ouvrez « Réponse attendue ».
3. Saisissez cette phrase dans « Maintenance ».
4. Enregistrez.

Le contrôle suivant passe « En maintenance », en violet. Voir [Détecter une page de maintenance](../maintenance-detectee/fr.md) pour le choix du terme.

## Vérifier sur une page normale

Une fois le site rétabli, choisissez « Tester sans enregistrer » dans le formulaire de l’URL. Le résultat attendu est « Réponse 200 ». S’il indique une maintenance, le terme figure aussi sur la page normale. Choisissez une phrase plus précise.

## Contrôler les indicateurs

| Contrôle | Résultat attendu |
|---|---|
| Part « Maintenance » de l’URL | Augmente pendant l’intervention |
| p95 et moyennes | Ne tiennent plus compte de la page de maintenance |
| Mesures antérieures au réglage | Inchangées. Elles restent comptées comme disponibles. |

> [!NOTE]
> Vous pouvez aussi demander que la page normale contienne un texte précis, avec « Texte présent dans la réponse ». L’absence de ce texte ouvre alors un incident. Utilisez cette règle pour détecter une page inattendue, et la détection de maintenance pour les travaux prévus. Voir [Valider la réponse](../reponse-valider/fr.md).

Si vous administrez le site, renvoyez un code 503 pendant les travaux. Les moteurs de recherche et les autres outils de surveillance comprennent alors que l’arrêt est temporaire.
