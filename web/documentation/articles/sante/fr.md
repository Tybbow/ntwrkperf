---
description: Vérifiez que la collecte, la base, les envois et l’API fonctionnent, contrôlez la version installée et surveillez ntwrkperf depuis une autre machine.
tache: Vérifier que ntwrkperf fonctionne
synonymes: [santé, checker, battement, version, /health, état des composants, version installée, quelle version, surveiller ntwrkperf, dernier signal, health check, platform health]
verifie: 2.6.11
---

La page « Santé de la plateforme » indique si ntwrkperf fonctionne, quel que soit l’état des sites surveillés. Elle est réservée à l’administration et se met à jour toutes les 15 secondes.

## Lire l’état des composants

1. Ouvrez « Paramètres > Exploitation > Santé de la plateforme ».
2. Lisez « État des composants » en haut de la page.
3. Pour un composant qui n’est pas « Normal », lisez la raison, l’âge des données et la vérification conseillée sous son nom.
4. Consultez ensuite la partie correspondante, plus bas dans la page.

| Composant | Ce que son état décrit |
|---|---|
| « Service de collecte » | Le service de collecte donne un signal toutes les 15 secondes et accède au réseau. |
| « Collecte » | Les contrôles commencent à l’heure prévue et leurs résultats sont enregistrés. |
| « Base de données » | PostgreSQL répond, enregistre les mesures et dispose de la partition du jour. |
| « Tâches de fond » | Les agrégats, la purge et les autres tâches régulières aboutissent. |
| « Envois » | Les e-mails et les connecteurs acceptent les messages. |
| « API » | Les requêtes reçoivent une réponse, sans erreur interne ni dépassement de délai. |
| « Serveur web » | Les pages obtiennent les réponses de l’API. |

| État | Signification |
|---|---|
| « Normal » | Le composant respecte les seuils prévus. |
| « Dégradé » | Il fonctionne avec un retard, des pertes ou des erreurs. |
| « Arrêté » | Il ne répond plus. |
| « Données périmées » | Son dernier signal est trop ancien pour décrire la situation actuelle, mais trop récent pour conclure à un arrêt. |
| « Inconnu » | Rien ne permet de conclure. Quand la base est injoignable, par exemple, l’état du service de collecte ne peut pas être lu. |

[Métriques et seuils de la plateforme](../metriques/fr.md) donne la limite de chaque état. [Diagnostiquer la plateforme](../diagnostic-plateforme/fr.md) indique les vérifications à faire pour chaque raison affichée.

## Parcours d’un créneau

Chaque contrôle prévu occupe un créneau. La partie « Collecte des mesures » suit ces créneaux, de l’heure prévue à l’enregistrement du résultat.

Prenons 100 créneaux attendus.

| Étape | Nombre |
|---|---|
| Manqués, car le contrôle précédent n’était pas terminé | 3 |
| Démarrés | 97 |
| dont écartés pendant une coupure du réseau de mesure | 2 |
| dont résultat perdu à l’écriture | 1 |
| dont résultat enregistré | 94 |

La couverture est de 94 %. Si 5 des 94 résultats enregistrés sont des réponses HTTP 503, la couverture ne change pas. Ces échecs concernent les sites et réduisent leur disponibilité.

La page vérifie que chaque créneau a une seule issue et l’indique sous le décompte. [Couverture des mesures](../couverture/fr.md) définit chaque type de créneau.

## Version et dernier signal

1. Ouvrez « Paramètres > Exploitation > Version et état ».
2. Comparez « Version » au numéro attendu. « Notes de version » ouvre la liste des changements.
3. Dans « Service de collecte », lisez « État », « Dernier signal de présence » et « Dernière mesure ».

L’état « Actif », un signal de moins de 45 secondes et une mesure récente confirment que la collecte fonctionne. Après 3 minutes sans signal, le service de collecte est considéré comme arrêté. Suivez alors [La collecte est interrompue](../cas-collecte/fr.md).

## Surveiller ntwrkperf de l’extérieur

Si le serveur ou Docker s’arrête, ntwrkperf ne peut pas vous prévenir. Faites contrôler son adresse par un outil installé sur une autre machine.

| Adresse | Accessible depuis | Vérifie |
|---|---|---|
| `https://supervision.example/api/site` | Toute machine qui ouvre le site | Le serveur web, l’API et PostgreSQL |
| `http://127.0.0.1:8080/health` | Le serveur ntwrkperf seulement | L’API et PostgreSQL |

Les deux adresses répondent sans clé, dans les trois modes du site. Attendez le code 200. Le code 503 indique que PostgreSQL ne répond pas, ou que l’API est arrêtée dans le cas de la première adresse.

> [!NOTE]
> Donnez à l’outil un délai maximum, par exemple 10 secondes. Une base bloquée laisse la demande sans réponse au lieu de renvoyer une erreur.

Le site ne transmet pas `/health`. Pour rendre cette adresse accessible par votre serveur HTTPS, ajoutez ce bloc avant `location /`.

```text titre="nginx"
location = /health {
    proxy_pass http://127.0.0.1:8080/health;
}
```

Aucune de ces adresses ne vérifie le service de collecte. Tant que l’API et la base fonctionnent, ce sont les [alertes du système](../alertes-systeme/fr.md) qui signalent son arrêt.
