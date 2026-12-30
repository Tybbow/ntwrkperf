---
description: Soyez prévenu si la collecte s’arrête et évitez de fausses pannes quand le réseau de mesure est coupé.
tache: Être prévenu si ntwrkperf s’arrête
synonymes: [garde-fou, checker arrêté, battement, panne générale, réseau, surveillance arrêtée, adresses de test, heartbeat, watchdog, monitoring down]
verifie: 2.6.11
---

Les alertes du système concernent ntwrkperf lui-même, pas les sites surveillés. Elles préviennent quand la collecte s’arrête ou quand son réseau est coupé.

## Choisir les adresses à prévenir

1. Ouvrez « Paramètres > Notifications > Alertes ».
2. Dans « Alertes du système », saisissez jusqu’à 5 adresses, séparées par des virgules.
3. Enregistrez.

L’[envoi des e-mails](../envoi-email/fr.md) doit être configuré. Les connecteurs associés à « Tous les domaines » reçoivent aussi ces alertes, sans autre réglage.

## Arrêt du service de collecte

Le service de collecte enregistre un signal toutes les 15 secondes. Sans signal pendant 3 minutes, l’API envoie une alerte et un bandeau apparaît en haut du site. Un second message indique la reprise.

Pendant l’arrêt, aucun contrôle n’a lieu. Aucune panne de vos sites ne peut être détectée. Suivez [La collecte est interrompue](../cas-collecte/fr.md) pour rétablir le service.

> [!WARNING]
> Cette alerte est envoyée par l’API. Si tout le serveur ntwrkperf s’arrête, personne n’est prévenu. Surveillez l’adresse du site depuis une autre machine. Voir [Santé de la plateforme](../sante/fr.md).

## Réseau de mesure interrompu

Quand un contrôle échoue, ntwrkperf vérifie son propre accès au réseau. Il tente une connexion TCP vers trois adresses, `1.1.1.1:443`, `8.8.8.8:443` et `9.9.9.9:443` par défaut.

| Résultat | Conséquence |
|---|---|
| Une adresse répond | Le réseau fonctionne. L’échec du site est enregistré. |
| Aucune ne répond | Le réseau du serveur ntwrkperf est coupé. Les contrôles en échec sont écartés, sans incident ni alerte de site. |

Les graphiques présentent alors une interruption. Après 2 minutes de coupure, une alerte du système est envoyée, puis une seconde au rétablissement.

### Adapter les adresses de test

Cette vérification commence après une première réponse de l’une des adresses. Une installation sans accès à Internet conserve donc tous ses échecs et toutes ses alertes.

Pour surveiller des sites internes, remplacez les adresses par défaut dans « Adresses de test ». Choisissez une machine toujours disponible de votre réseau, par exemple la passerelle, au format `hôte:port`. Cinq adresses sont acceptées.

Derrière un [proxy de sortie](../proxy-sortie/fr.md), ntwrkperf teste le proxy à la place de ces adresses.

Pour enregistrer tous les échecs, même en cas de coupure du réseau de mesure, décochez « Ne pas compter les pannes quand le réseau du service de collecte est interrompu ».

## Panne générale probable

Quand au moins 5 domaines et au moins la moitié des domaines surveillés tombent en même temps, l’e-mail d’alerte parle d’une panne générale probable. Le réseau de mesure répond encore, mais une cause commune est plus vraisemblable que des pannes séparées. Vérifiez le DNS, le proxy et la connexion du serveur ntwrkperf avant d’examiner chaque site.

## Autres symptômes de la plateforme

Une collecte en retard, une base lente ou des envois en échec ne sont pas annoncés par défaut. Pour les recevoir, choisissez « Prévenir les alertes du système » dans « Santé de la plateforme ». Voir [Métriques et seuils de la plateforme](../metriques/fr.md).
