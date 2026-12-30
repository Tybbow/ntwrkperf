---
description: Installez une nouvelle version sans perdre vos données, puis vérifiez qu’elle est bien en service.
tache: Installer une nouvelle version de ntwrkperf
synonymes: [upgrade, git pull, nouvelle version, conflit git, docker-compose.yml, git stash, retour arrière, revenir en arrière, rollback]
verifie: 2.6.11
---

Installez une nouvelle version de ntwrkperf depuis le dossier où vous l’avez récupérée. Les mesures, les incidents et les réglages sont conservés.

## Sauvegarder avant la mise à jour

Faites une copie de la base et du fichier `.env`. C’est le seul moyen de retrouver l’état exact d’avant la mise à jour. [Sauvegarder et restaurer](../sauvegarde/fr.md) donne les commandes.

Lisez aussi les notes de la version dans le [CHANGELOG](https://github.com/Tybbow/ntwrkperf/blob/main/CHANGELOG.md). Elles signalent les variables à ajouter et les conversions qui demandent du temps ou de l’espace disque.

## Installer la nouvelle version

```bash
git pull
docker compose up -d --build
```

La base est adaptée au démarrage des services. Les contrôles s’interrompent pendant le redémarrage, ce qui laisse un court vide dans les graphiques.

## Vérifier la version en service

1. Dans l’administration, ouvrez « Paramètres > Exploitation > Version et état ».
2. Comparez la version affichée au numéro attendu.
3. Dans « Service de collecte », vérifiez que l’état est « Actif » et que « Dernière mesure » est récente.

Si un service ne démarre pas, lisez ses derniers messages.

```bash
docker compose ps --all
docker compose logs --tail=100 api checker web
```

## Régler un conflit Git

`git pull` s’arrête si vous avez modifié un fichier qui change aussi dans la nouvelle version, souvent `docker-compose.yml`. Mettez votre modification de côté, récupérez la version, puis reprenez votre modification.

```bash
git stash
git pull
git stash pop
```

Si la dernière commande signale un conflit, ouvrez le fichier indiqué et choisissez les lignes à garder entre les marques `<<<<<<<` et `>>>>>>>`. Relancez ensuite les services.

## Revenir à la version précédente

Une version antérieure démarre sur une base déjà mise à jour. Elle ignore ce qu’elle ne connaît pas. Pour retrouver exactement l’état d’avant la mise à jour, restaurez la sauvegarde faite juste avant.

> [!NOTE]
> Une installation antérieure à la version 1.8.3 doit ajouter `POSTGRES_PASSWORD` au fichier `.env`. Avant la version 1.8, prévoyez un espace libre égal à deux fois la taille de la table des mesures, qui est convertie pendant la mise à jour.
