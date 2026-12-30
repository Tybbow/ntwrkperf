---
description: Lancez le rapport chaque nuit avec le Planificateur de tâches et vérifiez que la dernière exécution a réussi.
tache: Automatiser le rapport sous Windows
synonymes: [planificateur de tâches, tâche planifiée, automatiser un rapport, tous les jours, Task Scheduler, scheduled report, schtasks, dernier résultat]
verifie: 2.6.11
---

Le Planificateur de tâches de Windows peut lancer le script chaque nuit. Le rapport de la veille est alors prêt chaque matin.

Vérifiez d’abord que le script fonctionne à la main. Voir [Exécuter le rapport avec PowerShell](../rapport-powershell/fr.md).

## Compte d’exécution et droits

Utilisez un compte de service plutôt que votre compte personnel. Un changement de mot de passe ou un départ arrêterait sinon la tâche.

Ce compte doit pouvoir :

- lire `config.ini` et le script,
- écrire dans le dossier des rapports,
- ouvrir l’adresse du site ntwrkperf.

## Créer la tâche

Lancez cette commande dans une invite ouverte en tant qu’administrateur. Elle crée une tâche quotidienne à 0 h 15.

```powershell titre="Création"
schtasks /Create /SC DAILY /ST 00:15 /TN "Rapport ntwrkperf" /TR "powershell -NoProfile -ExecutionPolicy Bypass -File C:\rapports\rapport_ntwrkperf.ps1 -Quiet"
```

Pour utiliser un compte de service, ajoutez `/RU DOMAINE\compte /RP *`. Windows demande alors son mot de passe.

Choisissez une heure après minuit dans le fuseau de `config.ini`. Une exécution à 23 h 45 porterait sur la veille de ce jour, avec un jour de retard.

## Emplacement du fichier config.ini

Le script lit `config.ini` dans son propre dossier. Il n’est pas nécessaire de renseigner « Démarrer dans » dans la tâche. Un chemin relatif dans `folder` part aussi du dossier du script.

Pour que Power BI actualise le rapport, choisissez un dossier synchronisé avec SharePoint ou OneDrive, ou un dossier lu par une passerelle de données.

## Vérifier la dernière exécution

```powershell titre="État de la tâche"
schtasks /Query /TN "Rapport ntwrkperf" /V /FO LIST
```

| Dernier résultat | Signification |
|---|---|
| `0` | Le script s’est terminé sans échec. |
| `1` | Un export a échoué ou le site n’a pas répondu. |

Pour connaître la cause, lancez la même commande à la main, sans `-Quiet`. Vérifiez aussi que le dossier contient un fichier `manifeste_` à la date de la veille.

> [!NOTE]
> Si l’ordinateur est éteint à l’heure prévue, la tâche n’a pas lieu et la veille n’est pas exportée. Dans les paramètres de la tâche, cochez « Exécuter la tâche dès que possible si un démarrage planifié est manqué ».
