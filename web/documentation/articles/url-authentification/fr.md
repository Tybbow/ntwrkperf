---
description: Enregistrez un nom d’utilisateur, un jeton ou une clé, puis utilisez-les pour contrôler une page ou une API protégée.
tache: Contrôler une page qui demande une authentification
synonymes: [basic, bearer, jeton, token, clé d’api du site surveillé, identifiant, mot de passe, page protégée, login, 401, secrets_key, x-api-key]
verifie: 2.6.11
---

Enregistrez un identifiant pour que ntwrkperf s’authentifie auprès du site contrôlé. Un même identifiant peut servir à plusieurs URL. Son secret est chiffré dans la base et n’est plus jamais affiché.

Cette fonction est réservée à l’administration et demande une clé de chiffrement `SECRETS_KEY` dans le fichier `.env`. Voir [Variables du fichier .env](../variables-env/fr.md).

Un identifiant n’ouvre pas l’API de ntwrkperf, qui utilise ses propres clés. Voir [S’authentifier avec une clé d’API](../api-authentification/fr.md). Pour gérer les identifiants avec un script, voir [Identifiants d’authentification](../api-ref-identifiants/fr.md).

## Créer un identifiant

1. Ouvrez « Paramètres > Surveillance > Identifiants ».
2. Choisissez « Ajouter un identifiant ».
3. Donnez-lui un nom facile à reconnaître dans la liste.
4. Choisissez le type demandé par le site, puis remplissez les champs.
5. Choisissez « Enregistrer ».

| Type | Champs | En-tête envoyé |
|---|---|---|
| Basic | Utilisateur et mot de passe | `Authorization: Basic …` |
| Bearer | Jeton | `Authorization: Bearer …` |
| En-tête personnalisé | Nom de l’en-tête et valeur | Celui que vous indiquez, comme `X-Api-Key` |

## L’associer à une URL

1. Ajoutez ou modifiez une URL.
2. Dans la partie « Requête », choisissez l’identifiant.
3. Choisissez « Tester sans enregistrer ». Un code 401 ou 403 signifie en général que le site refuse l’identifiant.
4. Enregistrez l’URL.

Préférez un compte technique limité à la lecture. ntwrkperf envoie l’identifiant à chaque contrôle.

> [!WARNING]
> Avec une adresse en `http://`, l’identifiant circule en clair sur le réseau. Utilisez `https://` et laissez la vérification du certificat active.

## Remplacer un identifiant

Choisissez « Modifier », saisissez le nouveau secret et enregistrez. Un champ laissé vide conserve la valeur actuelle. Toutes les URL associées utilisent la nouvelle valeur en une dizaine de secondes.

Un identifiant encore utilisé ne peut pas être supprimé. Le message cite les URL à modifier d’abord.

## Chiffrement et portée

Les secrets sont chiffrés avec `SECRETS_KEY`. Si cette clé change ou disparaît, ils deviennent illisibles. Le contrôle échoue alors avec « identifiant … illisible » et aucune requête ne part, pour éviter qu’un refus 401 passe pour une panne du site. Remettez l’ancienne clé ou saisissez de nouveau chaque secret.

Après une redirection, l’identifiant n’est envoyé que si le protocole, l’hôte et le port restent ceux de l’URL. Un sous-domaine ne le reçoit pas, ni la version `https://` d’une adresse surveillée en `http://`. Voir [Ce que reçoit chaque étape](../redirections-http/fr.md#ce-que-recoit-chaque-etape).

## Pages protégées par un formulaire

ntwrkperf ne remplit pas de formulaire de connexion et ne garde pas de session d’un contrôle à l’autre. Pour une application qui s’ouvre sur un formulaire, contrôlez la page de connexion elle-même, ou un point d’accès de l’API qui accepte un jeton.
