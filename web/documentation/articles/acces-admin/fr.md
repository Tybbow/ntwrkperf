---
description: Connectez-vous à l’espace d’administration et découvrez ce qui protège son adresse et sa session.
tache: Se connecter à l’administration
synonymes: [adresse secrète, ADMIN_PASSWORD, ADMIN_PATH, connexion, mot de passe, session, mot de passe administrateur, admin password, admin login, page introuvable, adresse de l’administration oubliée, connexion refusée, impossible de se connecter, service momentanément indisponible, cannot log in]
verifie: 2.6.11
---

L’espace d’administration se trouve à une adresse choisie lors de l’installation. Il sert à ajouter des URL pour tout le site, à régler les alertes et à gérer les comptes.

## Adresse et mot de passe

| Variable du fichier `.env` | Rôle |
|---|---|
| `ADMIN_PATH` | Adresse de l’administration, sous la forme `https://supervision.example/<ADMIN_PATH>` |
| `ADMIN_PASSWORD` | Mot de passe, d’au moins 12 caractères |

Ouvrez cette adresse, saisissez le mot de passe et choisissez « Se connecter ». Aucun identifiant n’est demandé.

L’adresse n’est écrite dans aucune page du site ni dans `robots.txt`. Une adresse incorrecte affiche une page introuvable, sans autre indication. Enregistrez-la dans vos favoris ou dans un gestionnaire de mots de passe.

> [!WARNING]
> Une adresse secrète ne remplace pas une connexion chiffrée. Sur Internet, placez un serveur HTTPS devant le site. Voir [Mettre le site en ligne avec HTTPS](../mettre-en-ligne/fr.md).

## Durée de la session

La session dure 8 heures. « Se déconnecter » la ferme immédiatement. Elle se ferme aussi dans ces deux cas :

- `ADMIN_PASSWORD` ou `API_KEY` a changé,
- le service web a redémarré.

Le cookie de session est limité à l’administration et aux requêtes venant du site.

## Connexion bloquée

| Message ou symptôme | Cause | Action |
|---|---|---|
| « Mot de passe incorrect. » | Le mot de passe ne correspond pas à `ADMIN_PASSWORD`. | Vérifiez la valeur dans le fichier `.env`. |
| « Trop de tentatives. » | 5 erreurs depuis votre adresse IP, ou 30 pour tout le site. | Attendez un quart d’heure. |
| « Le service est momentanément indisponible. » | Le site est ouvert sans HTTPS à une adresse différente de `PUBLIC_URL`, ou le service web ne répond plus. | Comparez l’adresse du navigateur à [l’adresse publique](../mode-site/fr.md#adresse-publique-et-referencement), puis vérifiez l’état des services. |
| « Votre session a expiré. » | La session a plus de 8 heures ou le service a redémarré. | Reconnectez-vous. |
| Page introuvable | L’adresse est incorrecte, `ADMIN_PATH` est vide ou le mot de passe est trop court. | Vérifiez les deux variables. |
| Tous les utilisateurs sont bloqués ensemble | Le serveur HTTPS ne transmet pas l’adresse des visiteurs. | Vérifiez l’en-tête `X-Forwarded-For`. |

## Changer le mot de passe

1. Modifiez `ADMIN_PASSWORD` dans le fichier `.env`.
2. Relancez le service web.

   ```bash
   docker compose up -d web
   ```

3. Reconnectez-vous avec le nouveau mot de passe.

Toutes les sessions ouvertes sont fermées. Changez `ADMIN_PATH` de la même façon si l’adresse a été divulguée.

## Administration et comptes

Le mot de passe d’administration est partagé par toutes les personnes qui gèrent l’installation. Les comptes sont personnels et servent à consulter le site ou à gérer certains domaines. Voir [Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md).
