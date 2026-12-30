---
description: Vérifiez la version installée, les actions à prévoir avant une mise à jour et les principaux changements des dernières versions.
tache: Savoir ce qui change d’une version à l’autre
synonymes: [changelog, nouveautés, version, évolutions, changements, release notes, what’s new, 2.6.11, 2.6.10, 2.6.9]
verifie: 2.6.11
---

Seuls les changements qui demandent une action ou modifient l’utilisation de ntwrkperf figurent ici. Le [CHANGELOG](https://github.com/Tybbow/ntwrkperf/blob/main/CHANGELOG.md) du dépôt contient le détail complet de chaque version.

## Version installée

Ouvrez « Paramètres > Exploitation > Version et état ». La ligne « Version » donne le numéro en service. ntwrkperf ne signale pas la publication d’une nouvelle version. Consultez le CHANGELOG pour savoir si elle existe.

## Actions à prévoir

La base est adaptée automatiquement au démarrage. Lisez en plus les lignes dont la version est plus récente que la vôtre, puis suivez [Mettre à jour ntwrkperf](../mettre-a-jour/fr.md).

| Version | Action |
|---|---|
| 2.6.11 | Téléchargez de nouveau le script de rapport et son fichier `config.ini` pour ranger les fichiers par domaine. Les anciens scripts continuent de fonctionner. Voir [Comprendre les dossiers et les fichiers CSV](../rapport-fichiers/fr.md). |
| 2.6.9 | Si un outil lit les journaux, adaptez ses recherches. Les noms, les adresses et le texte des erreurs n’y figurent plus. |
| 2.1.0 | `docker-compose.yml` change. Si vous l’avez modifié, voir [Régler un conflit Git](../mettre-a-jour/fr.md#regler-un-conflit-git). Les versions 2.0.0, 2.0.1 et 2.0.6 le changent aussi. |
| 2.0.1 | Vérifiez « Envoi des e-mails » dans l’administration. Les variables `SMTP_*` du fichier `.env` y sont copiées une fois, puis ne servent plus. |
| 2.0.0 | Ajoutez `PASSWORD_PEPPER` au fichier `.env` si vous voulez utiliser les comptes. |
| 1.8.3 | Ajoutez `POSTGRES_PASSWORD` au fichier `.env`. Pour une base créée avec l’ancien mot de passe par défaut, sa valeur est `monitoring`. |
| 1.8.0 | Sauvegardez la base et prévoyez un espace libre égal à deux fois la table des mesures, qui est convertie au premier démarrage. |

Les versions 2.2.0, 2.4.0, 2.5.0 et 2.6.9 recalculent une fois les agrégats. Sur une grande base, prévoyez quelques minutes de charge supplémentaire après le démarrage.

## Versions précédentes

| Version | Date | Principaux changements |
|---|---|---|
| 2.6.11 | 29 décembre 2026 | Clés d’API personnelles en lecture seule ([création](../api-cle-personnelle/fr.md)). Scripts de rapport par domaine, avec progression et archives vérifiées. |
| 2.6.10 | 29 décembre 2026 | Formulaires « Basique » et « Avancé », modification et maintenance dans « Mes URL ». |
| 2.6.9 | 24 décembre 2026 | Maintenances planifiées et état violet ([planification](../maintenance-planifier/fr.md)). Niveau « Trace » et suivi d’un contrôle dans les journaux. |
| 2.6.2 | 22 décembre 2026 | Treize périodes, [zoom](../zoom-selection/fr.md) et statistiques d’une sélection. |
| 2.6.0 | 21 décembre 2026 | Confirmation avant chaque suppression dans l’administration. Boutons et menus revus. |
| 2.5.8 | 21 décembre 2026 | Nouveau [tableau de bord](../tableau-bord/fr.md) de l’administration. |
| 2.5.7 | 19 décembre 2026 | Paramètres répartis en six rubriques. |
| 2.5.6 | 19 décembre 2026 | [Dépendances entre groupes](../dependances/fr.md) et explication de l’état d’un groupe sur la carte. |
| 2.5.0 | 18 décembre 2026 | Affichage plus rapide des périodes de 7 et 30 jours. |
| 2.4.1 | 17 décembre 2026 | [Santé de la plateforme](../sante/fr.md). L’état « En panne » devient « En échec ». |
| 2.3.0 | 16 décembre 2026 | Inspection des [certificats](../certificat-tls/fr.md), sous-groupes et [carte](../carte/fr.md). |
| 2.2.0 | 16 décembre 2026 | Part « Maintenance » conservée dans les agrégats. Valeurs estimées signalées par « ≈ ». |
| 2.0.0 | 12 décembre 2026 | Comptes et droits ([présentation](../comptes-droits/fr.md)), espaces personnels, mode Privé et inscription libre. |

Les versions intermédiaires corrigent des défauts ou ajustent l’interface.
