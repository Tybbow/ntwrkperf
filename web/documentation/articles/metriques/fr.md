---
description: Trouvez la définition, l’unité et le seuil de chaque métrique de la page Santé, et choisissez quand ntwrkperf doit vous prévenir.
tache: Comprendre une métrique de la page Santé
synonymes: [métrique, seuil, dictionnaire, retard, écritures perdues, partitions, tâches de fond, goroutines, mémoire, alertes internes, metrics, thresholds]
verifie: 2.6.11
---

Les compteurs repartent de zéro au démarrage de chaque service. Une valeur inconnue s’affiche « non mesuré » ou « — », jamais zéro. Les p95 de cette page sont estimés à partir de tranches de durée fixes, de 1 ms à 60 s. Ce sont donc des ordres de grandeur.

## Collecte

Les créneaux « Attendus », « Manqués », « Écartés » et les autres sont définis dans [Couverture des mesures](../couverture/fr.md).

| Métrique | Définition | Unité |
|---|---|---|
| « Couverture de la collecte » | Part des créneaux terminés dont le résultat a été enregistré | % |
| « Échecs des sites mesurés » | Contrôles en échec, répartis en délai, DNS, connexion, TLS, proxy, réponse et autre | nombre |
| « Retard au démarrage » | Écart entre l’heure prévue d’un contrôle et son démarrage | ms |
| « Écriture d’un résultat » | Durée de l’enregistrement d’une mesure dans la base | ms |
| « Mesures à la demande » | Contrôles lancés avec « Interroger maintenant », comptés à part | nombre |
| « Garde-fou réseau » | État de la connexion du service de collecte, et nombre de coupures depuis son démarrage | état |
| « Résolutions par un DNS de secours » | Demandes DNS auxquelles un serveur de secours a répondu | nombre |

## Base de données

| Métrique | Définition | Unité |
|---|---|---|
| « Aller-retour vu de l’API » | Durée d’un échange minimal entre l’API et PostgreSQL | ms |
| « Partitions de mesures » | Nombre de tables journalières de mesures, et dernier jour couvert | nombre, date |
| « Ouvertes », « Utilisées » | Connexions à la base ouvertes par le service, et en cours d’utilisation | nombre |
| « Attentes », « Temps d’attente » | Demandes qui ont attendu une connexion libre, et durée totale de ces attentes | nombre, ms |

## Tâches et envois

Le service de collecte exécute des tâches régulières. La page indique pour chacune la dernière exécution, la dernière réussite, les échecs et la durée.

| Tâche | Rôle | Intervalle |
|---|---|---|
| « Partitions » | Crée à l’avance les tables journalières de mesures | 1 heure |
| « Cumuls » | Calcule les agrégats par heure et par jour | 1 heure |
| « Purge des mesures » | Supprime les données arrivées à la fin de leur conservation | 1 heure |
| « Entretien de la base » | Enchaîne les trois tâches précédentes et supprime les autres données expirées | 1 heure |
| « Temps habituel » | Calcule la durée habituelle de chaque URL, qui sert à détecter les lenteurs | 1 heure |
| « Connecteurs », « E-mails aux abonnés », « E-mails des groupes », « E-mails des comptes » | Envoient les alertes en attente | 30 secondes |
| « Icônes » | Actualise les icônes des domaines | 1 heure |
| « Échéances des domaines » | Lit la date de fin des noms de domaine | 10 minutes |
| « Inspections TLS » | Relève la configuration TLS des sites | 5 minutes |

« non suivie » signale une tâche qui ne transmet pas ses erreurs. Consultez les [journaux](../journaux/fr.md) pour vérifier son résultat.

La partie « Envois » compte les passages réussis et en échec de chaque canal, les envois en attente d’un nouvel essai et l’âge du plus ancien.

## API et ressources

| Métrique | Définition | Unité |
|---|---|---|
| « Requêtes », « 4xx », « 5xx » | Appels reçus par groupe de routes, et réponses en erreur | nombre |
| « Délais dépassés », « Durée moyenne » | Appels interrompus par leur délai, et temps de réponse moyen | nombre, ms |
| « Serveur web, 5 dernières minutes » | Appels transmis par le site à l’API, sans réponse ou hors délai | nombre |
| « Mémoire résidente » | Mémoire occupée par le service sur la machine | octets |
| « Mémoire des objets », « Goroutines », « Ramasse-miettes » | Mémoire, traitements simultanés et pauses de l’environnement Go | octets, nombre, ms |
| « Temps processeur » | Temps de calcul utilisé depuis le démarrage | s |
| « Limites du conteneur » | Processeur et mémoire accordés par Docker | cœurs, octets |

« Tendances » affiche une courbe par signal sur 1 heure, 24 heures, 7 jours ou 14 jours. Chaque service enregistre un relevé toutes les 5 minutes, conservé 14 jours. La « Chronologie » garde les changements d’état pendant 30 jours.

## Seuils

| Composant | Limite | État |
|---|---|---|
| « Service de collecte » | Dernier signal de plus de 45 secondes | « Données périmées » |
| « Service de collecte » | Aucun signal depuis plus de 3 minutes | « Arrêté » |
| « Service de collecte » | Réseau du service de collecte coupé | « Dégradé » |
| « Collecte » | Aucun contrôle démarré, ou aucun résultat enregistré, depuis deux intervalles et une minute | « Dégradé » |
| « Collecte » | Une écriture perdue | « Dégradé » |
| « Collecte » | Couverture inférieure à 90 %, à partir de 10 créneaux | « Dégradé » |
| « Collecte » | p95 du retard supérieur à 10 secondes et à la moitié de l’intervalle le plus court | « Dégradé » |
| « Base de données » | PostgreSQL ne répond pas à l’API | « Arrêté » |
| « Base de données » | Aller-retour supérieur à 500 ms, ou p95 de l’écriture supérieur à 1 seconde | « Dégradé » |
| « Base de données » | Partition du jour absente, ou plus d’une seconde d’attente d’une connexion | « Dégradé » |
| « Tâches de fond » | Dernière exécution en échec | « Dégradé » |
| « Tâches de fond » | Aucune réussite, ou une exécution en cours, depuis deux intervalles et 15 minutes | « Dégradé » |
| « Envois » | Un envoi en échec depuis plus de 15 minutes | « Dégradé » |
| « API », « Serveur web » | Plus de 5 % d’erreurs, à partir de 20 requêtes, ou un délai dépassé | « Dégradé » |

L’intervalle pris en compte est celui de l’URL active contrôlée le plus souvent. Ces seuils sont fixes.

## Alertes internes

Le réglage « Quand la plateforme est dégradée », en bas de la page, choisit ce que fait ntwrkperf.

| Choix | Effet |
|---|---|
| « Ne rien faire » | Les épisodes ne sont ni enregistrés ni annoncés. |
| « Chronologie seulement (par défaut) » | Les épisodes figurent dans la « Chronologie ». |
| « Prévenir les alertes du système » | Un message part à l’ouverture d’un épisode et un autre au retour à la normale. |

Un épisode s’ouvre après 5 minutes de dégradation et se ferme après une minute à l’état normal. Il regroupe tous les symptômes présents. Les destinataires sont ceux des [alertes du système](../alertes-systeme/fr.md).

L’arrêt du service de collecte et la coupure de son réseau ont leurs propres messages. Ils ne sont donc pas annoncés une seconde fois.
