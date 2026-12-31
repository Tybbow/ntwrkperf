---
description: Découvrez avec quelle précision les durées sont relevées, enregistrées et affichées, et pourquoi une valeur peut apparaître à 0 ms.
tache: Comprendre une durée affichée à 0 ms
synonymes: [milliseconde, microseconde, arrondi, 0 ms, durée nulle, tiret, phase non exécutée, décimale, unité, Mio, zero duration, rounding, dash]
verifie: 2.6.11
---

Les durées affichées sont arrondies. La valeur enregistrée est plus précise et se lit dans les exports ou par l’API.

## De la mesure à l’affichage

| Étape | Précision |
|---|---|
| Relevé et enregistrement | Millisecondes, avec trois décimales (la microseconde) |
| Affichage sous 10 ms | Une décimale, par exemple 7,3 ms |
| Affichage de 10 ms à 1 s | Milliseconde entière, par exemple 312 ms |
| Affichage au-delà de 1 s | Secondes, avec deux décimales jusqu’à 10 s, puis une seule |

L’[export CSV](../export-csv/fr.md) et les [opérations de l’API](../api-ref-mesures/fr.md) donnent les valeurs en millisecondes, sans l’arrondi de l’affichage.

## Interpréter une durée de 0 ms

| Affichage | Signification |
|---|---|
| 0,0 ms | La phase a eu lieu et a duré moins de 0,05 ms, par exemple une connexion à un serveur du même réseau. |
| « — » sur DNS | Aucune résolution, car l’adresse IP est imposée ou écrite dans l’URL |
| « — » sur TLS | Une adresse en `http://` |
| « — » après une erreur | Le contrôle s’est arrêté avant cette phase. |

Une phase non exécutée n’a pas de durée et n’entre dans aucune moyenne. [Une requête, phase par phase](../requete-phases/fr.md) décrit les cinq états possibles.

> [!NOTE]
> Dans l’export CSV et l’API, une phase non exécutée garde la valeur 0. La colonne `etats_phases` et le champ `phase_states` la distinguent d’une durée nulle. Voir [Exporter les mesures en CSV](../export-csv/fr.md).

## Interpréter de petits écarts

Une différence de quelques millisecondes entre deux contrôles est normale. Elle vient du réseau, de la charge des machines et de l’ordonnancement des programmes. Comparez plusieurs contrôles, ou deux périodes entières, avant de conclure à un changement.

## Tailles

Les tailles sont en octets dans les exports et l’API. L’interface affiche des kibioctets (Kio, 1 024 octets) et des mébioctets (Mio, 1 024 Kio). Voir [Téléchargement et taille de la réponse](../phase-telechargement/fr.md).
