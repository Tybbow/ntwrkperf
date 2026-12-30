---
description: Choisissez la langue par défaut du site et vérifiez dans quelle langue partent les alertes.
tache: Changer la langue du site ou des alertes
synonymes: [langue, traduction, traduire, français, anglais, allemand, espagnol, portugais, translate, change language, language]
verifie: 2.6.11
---

L’interface existe en français, anglais, allemand, espagnol et portugais. Chaque personne choisit sa langue et l’administrateur fixe la langue par défaut.

## Langue des pages

La langue figure dans l’adresse des pages publiques, par exemple `/fr/incidents` ou `/en/incidents`. Le sélecteur de l’en-tête la change et le navigateur retient ce choix.

Pour une adresse sans langue, ntwrkperf suit cet ordre :

1. la dernière langue choisie dans ce navigateur,
2. les langues préférées du navigateur,
3. la langue par défaut du site.

L’administration n’a pas de langue dans son adresse. Elle suit le sélecteur, puis la langue du site.

## Langue par défaut

1. Ouvrez « Paramètres > Site public > Langue du site ».
2. Choisissez une langue, puis enregistrez.

Elle s’applique aux visiteurs dont le navigateur ne propose aucune des cinq langues.

## Langue des e-mails et des connecteurs

| Message | Langue utilisée |
|---|---|
| Alerte à une adresse abonnée depuis le site | Celle de la page où la personne s’est abonnée |
| Alerte à un compte | Celle choisie dans « Mon compte », sinon celle du site |
| Connecteur ou ticket | Celle du site |
| Alerte du système | Celle du site |

Une personne abonnée peut changer la langue de ses e-mails avec le lien « Gérer ou arrêter ces alertes », présent dans chaque message.

## Contenus non traduits

- Les messages d’erreur de l’API et les résultats des tests du proxy et du serveur SMTP restent en français.
- Les causes d’échec techniques, comme `connection refused`, restent en anglais.
- Cette documentation est disponible en français. Les autres langues affichent une documentation en anglais sur une seule page.
- Les pages légales existent en français et en anglais.

> [!NOTE]
> Les traductions allemande, espagnole et portugaise n’ont pas été relues par des personnes dont c’est la langue. Vous pouvez signaler une erreur sur la [page du projet](https://github.com/Tybbow/ntwrkperf/issues).
