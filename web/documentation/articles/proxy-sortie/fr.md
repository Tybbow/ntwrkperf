---
description: Faites passer les contrôles et les connecteurs par le proxy HTTP de votre réseau, excluez les hôtes internes et choisissez l’affichage de ses temps.
tache: Faire passer les contrôles par un proxy
synonymes: [proxy, HTTP_PROXY, NO_PROXY, hôtes exclus, temps proxy, proxy d’entreprise, pare-feu, squid, tester le proxy, corporate proxy, outbound proxy]
verifie: 2.6.11
---

Ce réglage est nécessaire quand le serveur ntwrkperf n’accède pas directement à Internet.

## Avant de commencer

- L’adresse et le port du proxy.
- Un compte et un mot de passe, si le proxy les demande. Leur enregistrement nécessite la variable `SECRETS_KEY`.
- Une autorisation de sortie vers les sites à surveiller, sur leurs ports.

## Renseigner le proxy

1. Ouvrez « Paramètres > Surveillance > Proxy ».
2. Cochez « Utiliser ce proxy ».
3. Dans « Adresse », saisissez `http://hôte:port` ou `https://hôte:port`, sans identifiant.
4. Si le proxy demande une authentification, renseignez « Utilisateur » et « Mot de passe ».
5. Renseignez au besoin « Hôtes exclus ».
6. Choisissez « Tester le proxy », puis enregistrez.

Le réglage s’applique en moins de dix secondes, sans redémarrage. Le mot de passe est chiffré et n’est jamais réaffiché. Pour le conserver lors d’une modification, laissez le champ vide. Si vous modifiez l’adresse ou l’utilisateur, saisissez-le de nouveau, y compris pour un test.

## Exclure des hôtes

Les hôtes exclus sont contactés directement. Séparez les valeurs par des virgules.

| Valeur | Hôtes concernés |
|---|---|
| `wiki.entreprise.example` | Cet hôte et ses sous-domaines |
| `entreprise.example` | Tout le domaine |
| `10.0.0.12` | Les URL qui contiennent cette adresse IP |
| `10.0.0.0/8` | Les URL qui contiennent une adresse IP de ce réseau |
| `*` | Tous les hôtes |

`localhost` et `127.0.0.1` ne passent jamais par le proxy. Un réseau comme `10.0.0.0/8` ne s’applique pas à un nom, même si ce nom désigne une adresse de ce réseau. Excluez alors le nom ou son domaine.

## Tester le proxy

« Tester le proxy » utilise les valeurs du formulaire, avant même leur enregistrement. ntwrkperf se connecte au proxy et lui demande un tunnel vers `example.com:443`.

| Résultat | Action |
|---|---|
| « Proxy joignable », avec les durées | Aucune. Vous pouvez enregistrer. |
| « connexion au proxy impossible » | Vérifiez l’adresse, le port et le pare-feu. |
| « le proxy refuse les identifiants (407) » | Vérifiez l’utilisateur et le mot de passe. |
| « le proxy interdit cette destination (403) » | Le proxy répond, mais filtre `example.com`. Vérifiez que vos sites sont autorisés. |
| « le proxy n’a pas pu joindre la destination » | Le proxy lui-même n’accède pas à Internet. |

Vérifiez ensuite une URL réelle avec « Interroger maintenant ».

## Choisir l’affichage des temps

« Affichage des temps du proxy » choisit où figurent la connexion au proxy et sa réponse dans les graphiques et les tableaux. « Proxy » les réunit dans une phase, « Détaillé » les sépare et « Aucun » les réunit dans une phase nommée Connexion, à la place de la phase TCP.

Les deux durées sont toujours enregistrées. Vous pouvez donc changer d’affichage à tout moment, y compris pour les mesures passées. [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md) décrit ce que chaque phase mesure.

> [!NOTE]
> Les seuils de lenteur fixés avant l’activation du proxy peuvent devenir trop bas. Le seuil TCP compte la connexion au proxy et sa réponse.

## Ce qui passe par le proxy

| Échange | Par le proxy |
|---|---|
| Contrôles planifiés, « Interroger maintenant », « Tester sans enregistrer » | Oui |
| Inspection TLS, icônes et dates de fin des noms de domaine | Oui |
| Connecteurs | Oui |
| URL avec une adresse IP imposée | Non |
| URL des espaces personnels | Non |
| Envoi des e-mails par SMTP | Non |
| Connexion avec Google ou Microsoft | Non |

Derrière un proxy, l’adresse IP enregistrée est celle du proxy. La vérification du réseau de mesure porte alors sur ce proxy. S’il devient injoignable, les contrôles en échec sont écartés et une [alerte du système](../alertes-systeme/fr.md) est envoyée.

## Revenir à un accès direct

Décochez « Utiliser ce proxy » et enregistrez. Les autres valeurs sont conservées. « Revenir à l’environnement » supprime tous les réglages de la page, y compris le mot de passe.

Sans réglage dans l’administration, ntwrkperf utilise les variables `HTTP_PROXY`, `HTTPS_PROXY` et `NO_PROXY` si elles existent dans les conteneurs. Le fichier `docker-compose.yml` fourni ne les transmet pas.
