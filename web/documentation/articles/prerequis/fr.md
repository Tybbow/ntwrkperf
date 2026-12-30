---
description: Vérifiez les logiciels, la mémoire, les ports et les accès réseau nécessaires avant d’installer ntwrkperf.
tache: Préparer le serveur avant l’installation
synonymes: [configuration requise, mémoire, processeur, espace disque, ports, pare-feu, flux sortants, docker, windows, macos]
verifie: 2.6.11
---

Une seule machine suffit pour le site, l’API, le service de collecte et la base de données.

## Docker et Docker Compose

ntwrkperf s’installe avec Docker et Docker Compose, sur une machine Linux ou avec Docker Desktop sous Windows et macOS. Git sert à récupérer le code et ses mises à jour.

```bash
docker --version
docker compose version
git --version
```

Chaque commande doit afficher un numéro de version. Si `docker compose` est inconnu, installez le module Compose de Docker. L’ancienne commande `docker-compose` ne convient pas aux scripts fournis.

## Mémoire et espace disque

PostgreSQL utilise 1 Go de mémoire par défaut. Vous pouvez réduire ou augmenter cette valeur avec `DB_MEMORY`. Voir [Stockage et ressources PostgreSQL](../base-donnees/fr.md).

La construction des images, à l’installation puis à chaque mise à jour, est l’étape qui demande le plus de mémoire. Prévoyez environ 2 Go libres pour celle du site.

L’espace disque dépend du nombre d’URL, de leur fréquence et de la durée de conservation. Comptez environ 300 octets par mesure, index compris.

| URL | Fréquence | Mesures brutes conservées 40 jours |
|---|---|---|
| 1 | 1 minute | environ 17 Mo |
| 100 | 1 minute | environ 1,7 Go |
| 100 | 5 minutes | environ 350 Mo |

Ajoutez quelques gigaoctets pour les images Docker, les journaux et une sauvegarde.

## Ports et accès réseau

Le serveur doit pouvoir joindre les sites à surveiller et recevoir les visiteurs de l’interface.

| Sens | Port | Usage |
|---|---|---|
| Entrant | 3000 | Interface et API, pour les navigateurs et vos scripts |
| Local | 8080 | API, accessible depuis la machine seulement |
| Local | 5432 | PostgreSQL, accessible depuis la machine seulement |
| Sortant | 80, 443 et les ports de vos URL | Contrôles des sites |
| Sortant | 53 | Résolution DNS, vers 1.1.1.1 par défaut |
| Sortant | 443 | Vérification du réseau de mesure, dates de fin des noms de domaine et connecteurs |
| Sortant | 465 ou 587 | Envoi des e-mails, si vous configurez un serveur SMTP |

Dans un réseau d’entreprise, le DNS public est souvent bloqué et ne connaît pas les noms internes. Prévoyez alors `DNS_SERVER=systeme`. Voir [Choisir le serveur DNS](../dns-serveur/fr.md). Si la sortie passe par un proxy, voir [Configurer un proxy de sortie](../proxy-sortie/fr.md).

## Nom de domaine et certificat

Un nom de domaine et un certificat ne sont nécessaires que pour ouvrir le site hors d’un réseau de confiance. Dans ce cas, prévoyez les éléments suivants.

- Un nom qui pointe vers le serveur, par exemple `supervision.example`.
- Les ports 80 et 443 ouverts vers un serveur HTTPS placé devant ntwrkperf.
- Un certificat Let’s Encrypt ou un certificat de votre organisation.

[Mettre le site en ligne avec HTTPS](../mettre-en-ligne/fr.md) donne la marche à suivre.

Passez ensuite à [Installer avec Docker Compose](../installer-docker/fr.md).
