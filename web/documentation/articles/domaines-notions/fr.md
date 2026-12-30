---
description: Comprenez comment ntwrkperf déduit un domaine de chaque URL et reconnaît une adresse déjà surveillée.
tache: Comprendre le rangement des URL par domaine
synonymes: [sous-domaine, www, nom d’hôte, doublon, port, regroupement, hostname]
verifie: 2.6.11
---

Chaque URL surveillée appartient à un domaine, déduit de son nom d’hôte. ntwrkperf crée ce domaine lui-même et refuse de surveiller deux fois la même adresse.

## Du nom d’hôte au domaine

Le domaine correspond au nom d’hôte complet, sans le protocole, le port ni le chemin. Deux sous-domaines forment donc deux domaines distincts.

| URL surveillée | Domaine |
|---|---|
| `https://example.com/` | `example.com` |
| `https://example.com:8443/connexion` | `example.com` |
| `https://api.example.com/health` | `api.example.com` |
| `http://192.0.2.10:8080/` | `192.0.2.10` |

Pour réunir plusieurs domaines d’un même projet, créez un groupe. Voir [Créer un groupe et des sous-groupes](../groupes-creer/fr.md).

## Le cas du préfixe www

Le préfixe `www.` est retiré. `https://www.example.com/` et `https://example.com/` se rangent dans le domaine `example.com`, mais restent deux URL différentes. ntwrkperf envoie toujours la requête à l’adresse que vous avez saisie. Vous pouvez surveiller les deux, par exemple pour vérifier la redirection de l’une vers l’autre.

## État et disponibilité d’un domaine

Un domaine prend l’état de son URL la plus dégradée. Sa disponibilité est celle de sa page d’accueil si vous en avez désigné une, et la moyenne de ses URL dans le cas contraire. Voir [Page d’accueil et icône d’un domaine](../page-accueil/fr.md).

## URL déjà surveillée

ntwrkperf refuse l’ajout d’une URL qui existe déjà avec le message « Cette URL est déjà surveillée », suivi de son nom et de son numéro. L’API répond 409. La comparaison porte sur cinq éléments.

- L’adresse
- La méthode HTTP
- Le corps de la requête
- L’adresse IP imposée
- La version IP

Si un seul de ces éléments change, vous créez une seconde URL. Vous pouvez donc contrôler la même adresse sur deux serveurs, ou en IPv4 puis en IPv6.

| Différence entre deux adresses | Même URL ? |
|---|---|
| Majuscules dans le protocole ou le nom d’hôte | Oui |
| Ancre, comme `#contact` | Oui |
| Barre finale absente après le nom d’hôte | Oui |
| Barre finale absente après un chemin, comme `/aide` et `/aide/` | Non |
| Paramètres différents, comme `?page=1` et `?page=2` | Non |
| Préfixe `www.` présent ou absent | Non |

La comparaison se fait dans un même périmètre. Une URL de l’administration et la même adresse dans un espace personnel sont deux surveillances indépendantes, avec chacune leur domaine, leurs mesures et leurs alertes.

## Création et suppression d’un domaine

Un domaine n’a pas de formulaire de création. Il apparaît avec sa première URL et disparaît avec la dernière. Sa suppression retire aussi sa place dans les groupes et les abonnements qui le visaient. Si vous ajoutez de nouveau la même adresse, le domaine repart sans historique et vous devez le remettre dans ses groupes.
