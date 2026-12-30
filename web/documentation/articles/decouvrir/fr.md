---
description: Découvrez ce que ntwrkperf mesure sur vos sites, les services qui le composent et ce qu’il ne fait pas.
tache: Savoir ce que fait ntwrkperf
synonymes: [à quoi ça sert, fonctionnement, services, composants, ping, point de mesure unique]
verifie: 2.6.11
---

ntwrkperf contrôle des adresses HTTP et HTTPS à intervalle régulier et mesure chaque étape de leur réponse. Il s’installe sur votre propre serveur et conserve les mesures dans votre base de données.

## Ce que mesure chaque contrôle

Un contrôle envoie une requête au site et chronomètre séparément la résolution DNS, la connexion TCP, la négociation TLS, l’attente du premier octet et le téléchargement. Vous voyez ainsi quelle étape ralentit ou échoue. [Une requête, phase par phase](../requete-phases/fr.md) décrit chaque durée.

Le contrôle relève aussi le code HTTP, la taille de la réponse, l’adresse IP contactée, le serveur DNS utilisé et la date d’expiration du certificat.

ntwrkperf compare ensuite la réponse à ce que vous attendez. Il ouvre un incident après plusieurs échecs consécutifs et prévient les personnes abonnées.

## Les quatre services

Une installation réunit quatre services, démarrés ensemble par Docker Compose.

| Service | Nom technique | Rôle |
|---|---|---|
| Service de collecte | `checker` | Envoie les requêtes à la fréquence de chaque URL, enregistre les mesures, ouvre et ferme les incidents, puis envoie les alertes. |
| Base de données | `db` | Conserve les mesures, les incidents et les réglages dans PostgreSQL 17. |
| API | `api` | Calcule les états, les statistiques et les courbes. L’interface et vos scripts lisent les données par son intermédiaire. |
| Interface | `web` | Affiche les données et porte l’espace d’administration. |

Si le service de collecte s’arrête, le site reste consultable, mais aucune nouvelle mesure n’arrive. Un bandeau rouge le signale en haut des pages.

## À qui s’adresse l’outil

ntwrkperf convient à une équipe qui exploite des sites ou des applications web et veut savoir d’où vient un ralentissement. Le mode du site adapte l’accès à votre situation.

- Pour des applications internes consultées par toute l’entreprise, choisissez le mode Interne.
- Pour publier la disponibilité de vos services, choisissez le mode Public.
- Pour que chaque équipe ne voie que ses domaines, choisissez le mode Privé et créez des comptes.

[Choisir le mode du site](../mode-site/fr.md) décrit l’effet de chaque mode.

## Limites de la version installée

- Les contrôles utilisent HTTP et HTTPS. ntwrkperf n’envoie pas de ping, ne teste pas un port TCP seul et n’interroge pas directement une base de données. Pour surveiller une base, contrôlez une page qui s’y connecte et répond par un texte attendu.
- Tous les contrôles partent de la machine du service de collecte. Pour comparer deux lieux, il faut deux installations. Voir [Choisir le point de mesure](../point-mesure/fr.md).
- Un contrôle observe le site à un instant précis. Une panne plus courte que l’intervalle entre deux contrôles peut passer inaperçue. Voir [Ce qu’un contrôle périodique peut détecter](../limites-sondage/fr.md).
- L’espace d’administration s’ouvre avec un seul mot de passe. Les comptes donnent des droits plus précis, par groupe de domaines ou par espace.
- L’historique d’une URL commence à son premier contrôle. L’import de mesures passées n’est pas disponible.

## Pour commencer

1. [Installer avec Docker Compose](../installer-docker/fr.md), si ntwrkperf n’est pas encore en service.
2. [Ajouter une URL](../url-ajouter/fr.md) pour obtenir une première mesure.
3. [Interpréter les résultats d’un contrôle](../premier-controle/fr.md) pour lire cette mesure.
