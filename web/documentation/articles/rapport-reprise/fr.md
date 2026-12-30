---
description: Repérez un export incomplet, relancez le script et gardez les anciens fichiers intacts.
tache: Reprendre un rapport en échec
synonymes: [_secours, export incomplet, relancer, doublons, archive, échec du rapport, retry, incomplete export, mois déjà écrit, manifeste, mesures ne sont plus conservées]
verifie: 2.6.11
---

Relancez le script après un échec. Il conserve les fichiers complets et refait ceux qui manquent, sans créer de doublon.

## Identifier les exports incomplets

| Indice | Signification |
|---|---|
| Le code de sortie vaut 1 | Au moins un export a échoué. La liste figure dans `echecs`. |
| Aucun fichier `manifeste_` pour la période | Le domaine n’a pas été exporté pour cette période. |
| `complet` vaut `false` dans le manifeste | Une partie des mesures avait déjà été supprimée du serveur. |

Un fichier CSV n’est mis en place qu’une fois terminé. Une coupure pendant l’export ne laisse donc pas de fichier partiel. Un arrêt brutal peut laisser un fichier `.tmp-ntwrkperf-…`. Une exécution suivante le supprime s’il date de plus d’un jour.

## Relancer et vérifier les doublons

| Période | À la nouvelle exécution |
|---|---|
| Veille | Téléchargée de nouveau, à la place des fichiers précédents |
| Mois précédent complet | Conservé, sans téléchargement |
| Mois précédent absent ou en échec | Téléchargé |

La progression affiche « Archive complète déjà présente, conservée » pour les mois gardés.

> [!NOTE]
> Une exécution oubliée ne se rattrape pas avec le script, car il traite seulement la veille et le mois précédent. Les jours manquants figureront dans le fichier du mois.

Pour refaire un mois volontairement, supprimez ses deux fichiers CSV et son manifeste, puis relancez le script. Vérifiez d’abord que le serveur conserve encore toutes les mesures de ce mois.

## Protéger les fichiers existants

Les mesures d’un mois disparaissent du serveur après 40 jours par défaut. Une archive complète est donc parfois la seule copie. Le script ne la remplace pas par un fichier moins complet.

| Situation | Destination des nouveaux fichiers |
|---|---|
| Le filtre ou le fuseau a changé, et l’archive contient plus de données | `_secours/<domaine>/<empreinte>/` |
| Les fichiers en place ont été modifiés ou tronqués | Les anciens sont déplacés dans `_secours/<domaine>/<date>_ancien_…/`, puis refaits |

Un avertissement donne l’emplacement exact.

```text titre="Fichier modifié à la main"
ATTENTION : boutique.example : fichiers de 2026-11 incomplets ou modifiés, mis de côté dans rapport/_secours/boutique.example/2026-11_ancien_20261230-074026
```

Ouvrir et enregistrer un fichier dans un tableur suffit à le modifier. Travaillez sur une copie.

## Archiver

Copiez le dossier entier, manifestes compris. Ils permettent de vérifier plus tard que les fichiers n’ont pas changé.

`resume.json` est remplacé à chaque exécution. Ajoutez la date à son nom si vous voulez garder l’historique des bilans.
