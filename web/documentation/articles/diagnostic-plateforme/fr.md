---
description: Associez chaque raison affichée dans « Santé de la plateforme » à une vérification sur le serveur.
tache: Diagnostiquer ntwrkperf lui-même
synonymes: [dégradé, arrêté, données périmées, inconnu, créneaux manqués, écritures perdues, partition absente, tâche en échec, base lente, erreur 5xx, disque plein, troubleshooting, platform health]
verifie: 2.6.11
---

Relevez d’abord les composants qui ne sont pas « Normal » et la raison écrite sous leur nom.

Si la page elle-même ne s’affiche pas, commencez par [Base de données](#base-de-donnees), puis [Envois et API](#envois-et-api).

Lancez les commandes dans le dossier de ntwrkperf. Celles-ci donnent une première vue d’ensemble.

```bash titre="État des services, ressources et disque"
docker compose ps --all
docker stats --no-stream
df -h
```

## Service de collecte

| État | Vérification |
|---|---|
| « Arrêté » | Suivez [La collecte est interrompue](../cas-collecte/fr.md). |
| « Données périmées » | Le signal est en retard. Vérifiez le processeur, la mémoire et l’aller-retour de la base. |
| « Dégradé », réseau interrompu | [Vérifiez le réseau de mesure](../cas-collecte/fr.md#verifier-le-reseau-de-mesure). |
| « Inconnu » | La base est injoignable et le signal ne peut pas être lu. Le service n’est pas forcément arrêté. Passez à [Base de données](#base-de-donnees). |

## Collecte

Ces raisons concernent les contrôles prévus, pas les échecs des sites.

| Raison affichée | Cause probable | Action |
|---|---|---|
| Aucun contrôle n’a démarré | Le service donne un signal, mais ne lance plus de contrôle. | Lisez les journaux du service, puis `docker compose restart checker`. |
| Créneaux manqués | Des contrôles durent plus longtemps que leur intervalle. | Réduisez le délai maximum de ces URL ou espacez leurs contrôles. |
| Contrôles écartés | Le réseau du serveur a été coupé. | Comparez avec la « Chronologie ». |
| Écritures perdues, ou aucun résultat enregistré | La base a refusé ou retardé l’enregistrement. | Passez à [Base de données](#base-de-donnees). Ces mesures ne sont pas récupérables. |
| Retard au démarrage | Le serveur est trop chargé, souvent par des URL contrôlées toutes les quelques secondes. | Réduisez ces fréquences ou donnez plus de processeur à la machine. |

[Couverture des mesures](../couverture/fr.md) définit chaque type de créneau.

## Base de données

1. Vérifiez que le service fonctionne et lisez ses messages.

   ```bash
   docker compose ps --all db
   docker compose logs --tail=100 db
   ```

2. Vérifiez l’espace libre avec `df -h`. Quand le disque est plein, PostgreSQL n’enregistre plus rien et peut s’arrêter.
3. Si le service est arrêté, relancez-le avec `docker compose up -d db`.

| Raison affichée | Vérification |
|---|---|
| PostgreSQL ne répond pas | Le service, le disque et la mémoire du serveur |
| Aller-retour ou écriture lente | La charge du disque, puis la mémoire accordée. Voir [Stockage et ressources PostgreSQL](../base-donnees/fr.md). |
| Attente d’une connexion | Des consultations lourdes ou des rapports lancés en même temps |
| Partition du jour absente | La tâche « Partitions », dans la section suivante. Cette table reçoit les mesures du jour. |

> [!WARNING]
> Ne supprimez aucun fichier du volume de PostgreSQL pour libérer de la place. Supprimez plutôt d’anciennes sauvegardes ou des images Docker inutilisées, puis raccourcissez la [conservation](../conservation/fr.md).

## Tâches de fond

Relevez le nom de la tâche, sa dernière réussite et son nombre d’échecs, puis cherchez son erreur.

```bash titre="Afficher les erreurs du service de collecte"
docker compose logs --no-log-prefix --since 3h checker | grep 'level=ERROR'
```

| Tâche en échec | Conséquence |
|---|---|
| « Partitions » | Les tables des prochains jours ne sont pas préparées. ntwrkperf essaie encore de les créer à l’arrivée d’une mesure. Si cet essai échoue aussi, la mesure est perdue. À traiter en premier. |
| « Cumuls » | Les agrégats ne sont plus calculés et la purge est suspendue. |
| « Purge des mesures » | La base continue de grandir. |
| « Échéances des domaines », « Inspections TLS », « Icônes » | Des informations ne sont plus actualisées. Les contrôles continuent. |

Ces tâches recommencent seules à leur prochain passage. Un échec isolé pendant une sauvegarde ou un redémarrage ne demande aucune action.

## Envois et API

| Raison affichée | Vérification |
|---|---|
| Un canal attend un nouvel essai | Pour un connecteur, choisissez « Tester » dans « Paramètres > Notifications > Connecteurs ». Pour les e-mails, suivez [Les e-mails d’alerte n’arrivent pas](../cas-emails/fr.md). |
| Réponses 5xx de l’API | `docker compose logs --no-log-prefix api`, en cherchant `requête en erreur` |
| Requêtes au-delà du délai | L’état de la base, puis les périodes longues ouvertes au même moment |
| Appels relayés sans réponse | Le service `api`, arrêté ou en cours de redémarrage |

## Demander de l’aide

Réunissez la version installée, l’heure du problème, le texte des raisons affichées et une [archive des journaux](../journaux/fr.md#preparer-une-archive) anonymisée. Relisez l’archive avant de l’envoyer.
