---
description: Choisissez le niveau de détail des journaux, retrouvez toutes les lignes d’un contrôle et préparez une archive anonymisée pour demander de l’aide.
tache: Lire les journaux et préparer une archive
synonymes: [logs, log, trace, débogage, run_id, support, anonymiser, fichiers de log, debug, rotation, LOG_DIR, docker compose logs, pourquoi manque-t-il une mesure]
verifie: 2.6.11
---

Les journaux enregistrent l’activité des services de ntwrkperf. Leurs réglages se trouvent dans « Paramètres > Exploitation > Journaux ».

## Choisir un niveau

Chaque niveau contient les précédents. Un changement prend effet en une dizaine de secondes, sans redémarrage.

| Niveau | Contenu |
|---|---|
| « Aucun » | Aucune ligne |
| « Erreurs » | Les erreurs internes des services. Un site qui répond 503 n’en est pas une. |
| « Avertissements » | Les anomalies, comme un incident ouvert, le recours à un DNS de secours, une connexion refusée à l’administration ou un disque presque plein |
| « Informations » | Les démarrages, les changements de réglage, les incidents et les alertes. C’est le niveau par défaut. |
| « Débogage » | Un résumé de chaque contrôle et de chaque appel de l’application |
| « Trace » | Chaque opération, sa durée et la décision prise |

> [!WARNING]
> « Trace » s’applique à toute l’installation et reste actif après un redémarrage. Il produit environ 15 lignes et 3,6 Ko par contrôle, soit un peu plus de 500 Mo par jour pour 100 URL contrôlées chaque minute. Chaque redirection suivie ajoute environ 8 lignes. Revenez au niveau « Informations » dès que vous avez reproduit le problème.

## Suivre un contrôle

Les lignes d’un même contrôle portent le même `run_id`. Le champ `seq` donne leur ordre.

1. Choisissez « Débogage » ou « Trace », enregistrez, puis attendez un contrôle.
2. Relevez l’identifiant de l’URL dans l’adresse de sa page, après `/monitors/`.
3. Cherchez cet identifiant dans le champ `monitor_id`.

   ```bash
   docker compose logs --no-log-prefix checker | grep 'monitor_id=7ZUayEpVtQ' | tail
   ```

4. Relevez le `run_id` du contrôle, puis affichez toutes ses lignes.

   ```bash
   docker compose logs --no-log-prefix checker | grep 'run_id=3e1074d410a5023f' | sort
   ```

La dernière ligne, `check.finished`, résume le contrôle.

```text titre="Résumé d’un contrôle"
level=DEBUG msg="Contrôle terminé" service=worker event=check.finished run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=16 target_result=unexpected_status raw_write=confirmed incident=opened http_status=503 connect_ms=0.106 ttfb_ms=30.522 download_ms=0.116 measure_scope=path pipeline_ms=40.605
```

Le site a répondu 503, le résultat a été enregistré et un incident s’est ouvert. Une suite qui ne commence pas à `seq=1`, ou qui saute un numéro, est incomplète.

### Suivre un parcours avec redirections

Au niveau « Trace », chaque requête d’un parcours porte le numéro de son étape, `step`. La ligne `http.step_completed` donne sa durée. `http.completed` donne ensuite celle des redirections et du parcours complet.

```text titre="Étapes d’un contrôle, extrait"
msg="Étape terminée" event=http.step_completed duration_ms=151.016 residual_ms=0.141 http_status=301 step=1
msg="Étape terminée" event=http.step_completed duration_ms=251.914 residual_ms=0.154 http_status=302 step=2
msg="Étape terminée" event=http.step_completed duration_ms=102.592 residual_ms=0.064 http_status=200 step=3
msg="Téléchargement terminé" event=http.completed http_status=200 measure_scope=path redirects=2 redirect_ms=402.93 path_ms=505.522
```

Quand la requête s’arrête en route, les champs `phase` et `step` de `check.finished` indiquent où, au niveau « Débogage » comme au niveau « Trace ». Par exemple, `phase=dns step=2` signifie que le nom donné par la première redirection n’a pas été résolu.

### Expliquer une mesure absente

Cherchez l’identifiant de l’URL autour de l’heure voulue.

| Ligne trouvée | Cause |
|---|---|
| `check.missed` | Le contrôle précédent n’était pas terminé. |
| `check.discarded reason=network_down` | Le service de collecte n’avait plus de réseau. |
| `check.discarded reason=reconfigured` | L’URL a été modifiée pendant le contrôle. |
| `db.check.failed` | PostgreSQL a refusé l’enregistrement. |
| `monitor.stopped` | L’URL a été mise en pause ou supprimée. |
| `check.suspended` | Une maintenance planifiée suspendait les contrôles. |
| Aucune, au niveau « Trace » | Le service était arrêté, ou les lignes ont été supprimées par la rotation. |

Le guide [journalisation.md](https://github.com/Tybbow/ntwrkperf/blob/main/docs/journalisation.md) du dépôt décrit tous les événements et tous les champs.

## Rotation et espace disque

Les fichiers se trouvent dans le volume Docker `logs`. Chaque ligne reste aussi sur la sortie des conteneurs, que `docker compose logs` affiche.

| Réglage | Par défaut | Effet |
|---|---|---|
| « Fichiers » | « Un seul fichier » | `ntwrkperf.log` contient tous les services. « Un fichier par service » crée `api.log`, `worker.log`, `web.log` et `bdd.log`. |
| « Taille d’un fichier » | 10 Mio | Au-delà, le fichier est renommé en `.log.1` et un nouveau commence. |
| « Fichiers gardés » | 5 | Le plus ancien est supprimé. Le fichier en cours est compté. |
| « Espace libre minimum » | 10 % | En dessous, les plus anciens fichiers sont supprimés. S’il manque encore de la place, l’écriture dans les fichiers s’arrête jusqu’au retour de l’espace. |

`worker` désigne le service de collecte et `bdd` les opérations des services sur la base. Les journaux propres à PostgreSQL s’affichent avec `docker compose logs db`.

Pour relire un incident le lendemain au niveau « Trace », augmentez la taille ou le nombre de fichiers. Avec les réglages par défaut et 100 URL contrôlées chaque minute, les fichiers ne couvrent que 2 heures environ.

## Préparer une archive

1. Si le problème doit être reproduit, choisissez « Débogage » ou « Trace », enregistrez, puis reproduisez-le.
2. Dans « Archive pour le support », laissez « Anonymiser » cochée.
3. Choisissez « Aperçu » et relisez les dernières lignes.
4. Choisissez « Télécharger les journaux ».
5. Remettez le niveau habituel.

Vous obtenez un fichier ZIP. Les domaines, les URL, les adresses IP et les adresses e-mail y sont remplacés par des repères comme `domaine-001` ou `ip-002`. Une même valeur garde le même repère dans tous les fichiers.

Anonymisée ou non, l’archive remplace par « [espace privé] » les hôtes des domaines privés d’[espaces personnels](../espaces/fr.md) dont vous n’êtes pas membre. Les fichiers gardés sur le serveur ne changent pas. Une destination de redirection ou un domaine supprimé depuis peuvent rester lisibles.

> [!NOTE]
> Relisez l’archive avant de la transmettre. L’anonymisation ne peut pas garantir qu’aucune donnée sensible n’a été oubliée.

## Données absentes des journaux

Depuis la version 2.6.9, aucun niveau n’écrit d’URL, d’adresse IP, de nom de domaine, de nom saisi, d’adresse e-mail, d’en-tête, de secret ni de contenu de page. Les fichiers antérieurs peuvent en contenir jusqu’à leur suppression par la rotation.
