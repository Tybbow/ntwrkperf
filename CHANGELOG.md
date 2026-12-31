# Changelog

## 2.7.0 (31 décembre 2026)

Mise à jour : les trois services. La base se met à jour seule au démarrage (des tables et des colonnes sont ajoutées, les mesures déjà enregistrées ne sont pas réécrites) et `docker-compose.yml` ne change pas. **Cette version corrige des défauts de sécurité : mettez à jour sans tarder.**

**À vérifier après la mise à jour :**

- **Scripts qui utilisent la clé d’installation** : ils ne listent plus les URL privées des espaces personnels, reçoivent 404 sur les appels qui les désignent et ne lisent ni ne changent plus les membres d’un espace. Les clés personnelles d’un compte suivent les droits de ce compte.
- **Abonnés** : les droits de chaque adresse sont relus avant chaque envoi, et un abonnement qui n’est plus permis est suspendu sans être effacé. En mode Privé, une adresse sans compte ne reçoit plus rien tant qu’un administrateur ne l’a pas autorisée dans **Paramètres > Notifications > Abonnés**.
- **Redirections** : les en-têtes, l’identifiant et le corps définis pour une URL ne sont plus envoyés vers un autre protocole, un autre hôte ou un autre port. Une URL qui en dépendait peut passer en erreur : donnez-lui alors l’adresse finale.
- **Compte « Gestion »** : la requête d’une URL qui contient un identifiant, des en-têtes ou un corps se modifie désormais avec des droits d’administrateur.
- **Mots de passe et jetons enregistrés** (envoi des e-mails, proxy, connecteurs) : ils restent liés à leur destination et à leur compte. Si vous les changez, saisissez de nouveau le secret.

### Redirections et mesure

- **Périmètre au choix** : parcours complet (par défaut, comme avant) ou requête finale uniquement. Après un changement, les durées ne mélangent pas les deux : la rupture est signalée dans les pages, les graphiques, les exports et les rapports.
- **Chaque requête est mesurée à part** : « Tester sans enregistrer » détaille chaque étape, et une phase non exécutée ou interrompue se distingue d’une phase de 0 ms.
- **Part des redirections** : dans la liste « Requêtes » d’une URL, « 2 redirections » ouvre la répartition entre redirections et requête finale.
- **Nombre maximal de redirections** réglable pour toutes les URL, de 1 à 10 (9 par défaut), avec un message distinct pour la limite, la boucle, l’adresse invalide, la destination refusée et le délai dépassé.
- **Nouvelles URL** : les mêmes valeurs par défaut partout, redirections suivies à l’origine. Les URL et les valeurs déjà enregistrées ne changent pas.
- **Messages d’erreur** : les valeurs des cookies, des jetons et des paramètres d’adresse sont remplacées par « [masqué] ».
- Les phases s’appellent « TCP » et « Téléchargement » dans toute l’application.

### Certificats

- Le certificat de **chaque destination HTTPS** d’un contrôle est relevé, redirections comprises, sans requête de plus. L’échéance la plus proche et son hôte sont affichés.
- **Une alerte par certificat, par seuil et par domaine**, au lieu d’une par URL.

### Administration

- **Espaces personnels** : l’administration n’en reçoit plus le contenu privé, seulement des nombres. Les domaines rendus publics restent visibles selon le mode du site.
- **Utilisation de la plateforme** (Paramètres > Exploitation) : domaines, URL, contrôles sur 24 heures, fréquences, quotas et abonnements du site et de chaque espace.
- **Suspension réversible d’un espace** : ses URL ne sont plus mesurées et ses alertes ne partent plus, sans rien effacer. Les membres sont prévenus.
- **Abonnés** : pour chaque adresse, la présence d’un compte et les domaines, groupes et URL couverts. L’abonnement à un domaine d’espace, qui n’envoyait rien, n’est plus proposé.
- **Mode Privé** : « URL surveillées », « Groupes » et plusieurs réglages de l’administration affichent toutes leurs données.
- Les cases « Panne » et « Lenteur » en tête de la liste des URL ne modifient plus les URL des espaces personnels.

### Documentation

- La documentation française devient un **portail en pages** avec menu, recherche par tâche et référence de l’API. Les anciens liens mènent aux nouvelles pages. Les autres langues gardent l’ancienne page en anglais.
- **Import d’URL depuis un fichier CSV** : deux scripts à télécharger, en Python et en PowerShell.
- « Service de collecte » remplace « checker » et « sonde » dans les textes.

## 2.6.11 (29 décembre 2026)

Mise à jour : le site, l’API et les scripts. Une table est ajoutée à la base au démarrage, rien à faire à la main et `docker-compose.yml` ne change pas. **Les scripts de rapport changent** : téléchargez de nouveau le script et `config.ini` depuis la page Rapport pour en profiter. Les scripts déjà en place continuent de fonctionner. Avec les nouveaux, les fichiers sont rangés par domaine : mettez `layout=flat` si des requêtes Power BI lisent les anciens fichiers communs.

- **Clés d’API personnelles** : chaque compte crée, dans « Mon compte », jusqu’à 5 clés qui lisent ses domaines et ses URL, domaines privés compris, sans rien pouvoir modifier. Elles passent dans l’en-tête `X-API-Key` et se mettent dans `apiKey` du `config.ini` des scripts de rapport, sans autre modification. La clé n’est montrée qu’à sa création et se révoque à tout moment.
- La page Confidentialité mentionne ce que le serveur garde pour ces clés.
- **Progression** : chaque appel est annoncé avant et après, avec le domaine, l’URL, la période et les fichiers écrits. `--quiet` (Python), `-Quiet` (PowerShell) ou `progress=false` l’éteignent. Le résumé JSON reste la seule sortie standard.
- **Un domaine à la fois, un dossier par domaine** : les deux CSV d’une période sont publiés dès que le domaine est terminé. `urls.csv` reste à la racine. Les anciens fichiers communs ne sont ni déplacés ni écrasés.
- **Archives protégées** : un manifeste vérifie chaque paire. Un mois complet n’est pas téléchargé de nouveau, une archive plus complète n’est jamais remplacée (les nouveaux fichiers vont dans `_secours/`), et des fichiers abîmés sont mis de côté avant d’être refaits.
- **Erreurs** : une URL en échec n’arrête plus le script. Les autres domaines continuent, aucune paire partielle n’est publiée, le résumé liste les échecs dans `echecs` et le code de retour est 1. Un export tronqué est détecté. Ctrl+C ne laisse ni fichier de travail ni paire à moitié écrite.
- **Page Rapport** : commandes, exemple de progression, arborescence, import dans Power BI et passage des anciens fichiers aux nouveaux.
- **Motif des refus** : dans les scripts, une demande refusée affiche son motif (« Clé d’API invalide. ») au lieu de « True ».

## 2.6.10 (29 décembre 2026)

Mise à jour : interface et API, rien à faire côté base ni dans `docker-compose.yml`.

- **Mes URL, ajout basique ou avancé** : l’ajout a sa page. « Basique » reprend le formulaire précédent avec le texte présent dans la réponse et les alertes. « Avancé » est le formulaire de l’administration, essai sans enregistrer compris, sans les réglages refusés aux URL d’espace (méthodes autres que GET et HEAD, corps, en-têtes, identifiant, IP imposée, certificat non vérifié, icône saisie, groupes du site).
- **Mes URL, modification et maintenance** : chaque URL a ses boutons « Modifier » (dont les seuils de lenteur par phase) et « Maintenance ». Une note explique d’où viennent les cases « Panne » et « Lenteur ».
- **Carte** : « Pourquoi cet état ? » s’ouvre dans une fenêtre, sans déplacer la carte. « Tout développer » devient « Tout réduire » quand tout est ouvert.
- **Pied de page** : lien « Carte » dans « Explorer ».
- **Image de partage** : reprise avec le titre actuel du site.
- **Capture des favicons** du README : prise sur le site en production.
- **API** : `GET /api/monitors/{id}/settings` est ajoutée. `POST /api/probe` et les maintenances sont ouvertes au compte qui gère l’URL, avec les restrictions des URL d’espace et un essai toutes les 5 secondes.
- **Téléphone** : le choix du rôle d’une invitation ne fait plus déborder « Mes URL ».



## 2.6.9 (24 décembre 2026)

Mise à jour : les trois services. La base se met à jour seule au démarrage (deux tables et quelques colonnes ajoutées, les mesures ne sont pas réécrites), et les résumés par heure et par jour sont recalculés une fois tant que les mesures brutes existent. Rien à changer dans `docker-compose.yml`. Le niveau des journaux réglé est conservé. Une installation faite depuis le dépôt avant ce complément de la 2.6.9 se met à jour de la même façon : une colonne est ajoutée aux résumés, qui sont recalculés une fois. **Les journaux changent de contenu** : les noms, URL, adresses IP et textes d’erreur n’y figurent plus. Un outil ou un filtre (fail2ban par exemple) qui lisait l’adresse IP d’une connexion refusée à l’administration ne la trouvera plus : utilisez le journal d’accès du serveur placé devant le site.

### Maintenance planifiée et état violet

- **Maintenance planifiée par URL** : nouveau bouton « Maintenance » dans la liste des URL. Ponctuelle ou récurrente (jour, semaine, mois), dans un fuseau choisi, avec l’aperçu des prochaines occurrences. Occurrence ignorée, modifiée ou annulée, série suspendue, intervention terminée avant l’heure.
- **Deux modes** : continuer les contrôles sans alerte, ou suspendre les contrôles. Pas d’incident ni d’alerte pendant la plage, et rien n’est rejoué après.
- **État violet** dans la liste, la grille, la ruche, les favicons, la carte, les pages de domaine et d’URL, le tableau de bord. L’URL en maintenance détectée prend elle aussi cet état.
- **Barres d’historique corrigées** : les maintenances détectées restaient vertes, y compris sur l’historique déjà enregistré. Elles sont violettes, en proportion dans les tranches mêlées.
- **Liste des URL** : les actions sont sous chaque ligne, dans l’ordre Modifier, Maintenance, Alerte, Supprimer, Mettre en pause. Le menu « ⋯ » disparaît.
- **Santé de la plateforme** : les créneaux suspendus par une maintenance sont comptés à part des créneaux manqués.
- **Retour d’onglet** : les pages se relisent dès que l’onglet redevient visible.

Définitions : un contrôle réalisé pendant une plage planifiée compte en maintenance, quel que soit son résultat : un 503 n’est pas un échec. Les latences des réponses réussies se calculent comme d’habitude. Détail dans `ADMIN.md`.

### Journaux

- **Niveau Trace** : sixième niveau, sous Débogage. Il détaille chaque étape d’un contrôle (DNS, connexion, TLS, réponse, écriture en base, décision d’incident, envois), d’une requête de l’application et des tâches de fond.
- **Suivre une exécution** : chaque contrôle a un `run_id`, chaque tâche un `job_id`, chaque requête un `request_id` commun au serveur web et à l’API, et `seq` donne le rang des lignes. Incidents et envois se relient par `incident_id`.
- **Débogage** : une synthèse par contrôle (résultat de la cible, durées, état de l’enregistrement, décision d’incident), même quand le contrôle est annulé ou écarté, et une ligne pour chaque créneau manqué.
- **Écriture et cumul distincts** : une mesure enregistrée dont le cumul en retard échoue se lit `raw_write=confirmed rollup=failed`.
- **Confidentialité** : seuls des champs prévus sortent, sur la sortie des conteneurs, dans les fichiers, l’aperçu et l’archive. Les erreurs sont réduites à une catégorie et au code PostgreSQL. Les lignes écrites avant cette version peuvent encore contenir ces valeurs : l’anonymisation de l’archive reste utile.
- **Lignes perdues** (disque plein, file pleine) : comptées, annoncées dans les journaux et affichées dans **Paramètres > Exploitation > Journaux** pour l’API.
- **Coût** : au niveau Informations, pas d’écart de durée par contrôle. Débogage écrit environ 370 octets par contrôle au lieu de 140, Trace 3,4 Ko. Détail dans `docs/journalisation.md`.

### Téléphone, courbes et zoom

Sur ordinateur, côté interface, seul change le cadre du zoom sur la fiche d’une URL, devenu saisissable, et la courbe reste dessinée pendant les maintenances.

- **En-tête sur téléphone et tablette** : deux lignes, avec un bouton **Menu** qui réunit les rubriques, la langue et le compte. Domaines ou Groupes et la période occupent la seconde ligne. La fraîcheur des données reste visible au-dessus du titre. L’administration suit le même principe et affiche la rubrique ouverte à côté du logo.
- **Listes sans défilement horizontal** : domaines, groupes, incidents et URL d’un domaine s’affichent en fiches. Les filtres, la recherche et le choix de l’affichage partagent les mêmes bords, les favicons sont centrés, et les filtres comme les actions des URL surveillées sont rangés sur une grille.
- **Ruche** : elle tient entière dans la largeur. **Agrandir** et **Vue entière** permettent de zoomer. Toucher une alvéole affiche le nom, l’état, la disponibilité et un lien vers la fiche.
- **Débordements corrigés** : fiche d’un incident, d’une URL et d’un domaine, rapport, documentation et formulaire de maintenance.
- **Graphique de latence pendant une maintenance** : les phases (DNS, connexion, TLS, TTFB, téléchargement) restent dessinées, au lieu d’un trou au-dessus de la barre violette. L’infobulle indique que la mesure a été faite pendant une maintenance. Cela vaut aussi pour le graphique des domaines et celui de la taille. Les indicateurs, l’export, les alertes et les références ne changent pas. Les maintenances déjà enregistrées retrouvent leur courbe tant que leurs mesures brutes existent. Celles dont les mesures brutes sont déjà purgées restent vides.
- **Zoom déplaçable depuis la barre de disponibilité** : sur la fiche d’une URL agrandie, le cadre posé sur la barre se saisit. Son centre déplace la plage sans changer sa durée, ses deux poignées changent le début ou la fin, et le graphique suit pendant le geste, à la souris, au doigt et au clavier. Chaque geste compte pour un « Zoom précédent ». Aucune requête n’est envoyée. En mode moyenné, la plage ainsi déplacée peut couper une tranche : les nombres de contrôles sont alors précédés de « ≈ ».

## 2.6.4 (22 décembre 2026)

Mise à jour : interface seulement, rien à faire côté base.

- **Graphique de latence allégé** : « Zoom précédent » et « Réinitialiser » se posent dans l’angle supérieur gauche du graphique, seulement quand il est agrandi. La ligne « Période affichée » au-dessus et la phrase sous la barre d’historique disparaissent.
- **Statistiques de la sélection** : le titre donne la durée sélectionnée, la dernière ligne le premier et le dernier contrôle exploités. Un « i » détaille les bornes, les comptes (dont les mesures exclues des latences) et les règles de calcul.
- **Sélecteur de période** : le bouton reprend sa place à droite du bandeau, et sa liste s’ouvre centrée sous lui.

## 2.6.3 (22 décembre 2026)

**Mise à jour** : interface seulement, rien à faire côté base.

- **Sélecteur de période** : un menu aux couleurs du site remplace la liste du navigateur, avec une horloge, une coche sur la période active et le clavier complet. Il se place au milieu du bandeau, ou au milieu d’une seconde ligne entre 961 et 1 259 px de large. « Périodes principales » devient « Périodes usuelles ».
- **Zoom du graphique** : « Retour » et « Réinitialiser » deviennent deux petites icônes à gauche de la période affichée, avec leur infobulle. Ils ne prennent plus de place en haut du graphique.

## 2.6.2 (22 décembre 2026)

**Mise à jour** : interface et API, rien à faire côté base. Deux routes de lecture sont ajoutées, aucune ne change.

- **13 périodes** : un seul menu en haut de page, de 15 minutes à 30 jours (15 min, 30 min, 1, 2, 4, 6, 12, 24, 48 et 72 h, 7, 14 et 30 jours). Les anciens liens restent valables.
- **Disponibilité et p95 sur la période choisie** : la liste, la grille, la ruche, les favicons, les groupes, la page d’un domaine et la barre de gauche affichaient les dernières 24 heures, quelle que soit la période. Ils suivent maintenant le sélecteur, tris et infobulles compris, et donnent tous le même chiffre. Pendant un changement de période, les anciennes valeurs ne restent plus sous le nouveau libellé.
- **Zoom horizontal** sur le graphique de latence d’une URL : un glissement à la souris ou au doigt agrandit la plage, « Retour » et « Réinitialiser » reviennent en arrière. Une saisie au clavier existe. Aucune requête n’est envoyée.
- **Statistiques de la sélection** : contrôles, échecs et, en données brutes, minimum, moyenne, maximum, médiane et p95 de la plage affichée.
- **Données brutes sur toutes les périodes**, dès 15 minutes, et bien plus rapides sur les longues : au-delà de 4 000 points à l’écran, seuls le minimum et le maximum réels de chaque colonne sont tracés. Un trou de mesures interrompt la courbe au lieu d’être comblé.
- **Moteurs de recherche** : la page d’une URL inexistante répond 404 au lieu de 200, une page d’erreur n’annonce plus d’adresse canonique, et les pages d’URL (`/monitors/…`) ne sont plus indexées. Les pages de domaines le restent.
- **Inscription** : le bouton « S’inscrire » quitte l’en-tête. La page de connexion le propose sous le formulaire, en grand bouton, quand l’inscription est ouverte.
- **API** : `GET /api/domains/stats?range=` et `GET /api/domains/{id}/stats?range=`. Les champs `_24h` gardent leur sens.

## 2.6.1 (22 décembre 2026)

**Mise à jour** : interface seulement, rien à faire côté base.

- **Tableau de bord en volets** : « Incidents à traiter », « Maintenances détectées », « Groupes à examiner » et « Derniers rétablissements » sont quatre volets fermés. La ligne de chaque volet dit s’il y a quelque chose à voir ; un clic l’ouvre, comme les liens de la synthèse. Les derniers rétablissements ont toujours leur volet, même sans incident.
- **Carte** : « Comment utiliser la carte ? » ouvre une fenêtre au lieu de pousser la carte vers le bas.

## 2.6.0 (21 décembre 2026)

**Mise à jour** : interface de l’administration seulement, rien à faire côté base. Aucune adresse ne change.

- **Confirmation avant de détruire** : suppression d’une dépendance, d’un compte, d’un groupe, d’un connecteur ou d’un identifiant, et retour aux valeurs d’origine (base, alertes, journaux, valeurs par défaut, proxy, DNS) posent la question sur place, avec la conséquence. Raccourcir la durée de conservation aussi. Les fenêtres du navigateur sont remplacées, sauf au moment de quitter une page avec des changements non enregistrés.
- **Liste des URL** : « Modifier » reste visible, « Mettre en pause » et « Supprimer » passent dans un menu « ⋯ ». Plus de boutons hors écran entre 761 et 1 100 px, et les cases « Panne » et « Lenteur » de toute la liste existent aussi sur petit écran.
- **Page d’une URL** : mise en pause, suppression et annulation sont sur place, « Interroger maintenant » et « Voir la page de cette URL » près du titre.
- **Tableau de bord** : les incidents, maintenances, groupes et rétablissements mènent à l’administration. Les liens qui en sortent sont marqués. Les raccourcis internes ne cachent plus leur titre sous l’en-tête.
- **Groupes** : actions alignées, bouton « Domaines », flèches nommées, enregistrement sous la colonne du groupe.
- **En-tête, menus, flèches** : deux rangées au plus sur ordinateur et tablette, et sur téléphone il défile avec la page. Un seul dessin de flèche et de chevron. Lien de retour sur les pages d’URL et, sur petit écran, sur les paramètres.
- **`/llms.txt`** (mode Public) : le guide pour les assistants IA décrit maintenant les fonctions (mesures, incidents, groupes, carte, dépendances, comptes) et les limites de l’outil.
- **Divers** : listes d’accès des groupes d’utilisateurs affichant « Aucun accès » au lieu de rester vides, libellés des réglages alignés sur leur champ, ajout placé après la liste, bordures de boutons plus lisibles.

## 2.5.8 (21 décembre 2026)

**Mise à jour** : interface et API seulement, rien à faire côté base. Une route de lecture est ajoutée (`GET /api/admin/dashboard`, administration seule).

- **Tableau de bord refait** : en cinq secondes, la collecte fonctionne-t-elle, quels services demandent une intervention, quelles URL sont en maintenance. Une ligne d'état distingue la dernière mesure reçue, le dernier signal du service de collecte et la dernière actualisation de l'écran. Quatre compteurs (URL surveillées, groupes affectés, incidents ouverts, maintenance) disent chacun ce qu'ils comptent et mènent à une liste. Les incidents à traiter viennent en premier (gravité, puis ancienneté), avec leur dernier constat et leur durée depuis l'ouverture ; les signaux à surveiller (« 2 échecs consécutifs sur 3 requis ») sont à part et ne comptent pas parmi les incidents ouverts. À droite : les maintenances détectées et les groupes à examiner (chemin, règle ET / OU, membres touchés). Dessous : l'activité sur 24 h (incidents ouverts par heure, une heure sans mesure reste inconnue et non nulle), les derniers rétablissements et un bandeau d'exploitation avec les liens vers Santé de la plateforme, Journaux et Base de données.
- **Aucun bilan rassurant sur des chiffres périmés** : collecte interrompue, signal en retard, mesures en retard ou réseau du service coupé, un bandeau donne l'heure du dernier résultat fiable et renvoie vers la santé de la plateforme, et les blocs gardent leurs dernières valeurs avec « Données anciennes » (jamais « Aucun incident ouvert »).
- **« URL par état »** : la barre segmentée comptait des URL sous l'intitulé « Domaines par état ». Les 107 domaines d'une installation de 153 URL (150 en ligne, 2 en échec, 1 en pause) restent un nombre à part.
- **Maintenance détectée** : une URL dont la dernière mesure, récente, a reconnu la maintenance (même avec un code 200), sans jamais afficher le mot configuré ni la réponse. « Dont N en maintenance » est un attribut des URL en ligne, pas un état de plus. Une URL en pause ou sans mesure récente n'est pas en maintenance. La page des URL gagne le filtre « En maintenance ». Les fenêtres de maintenance planifiées n'existent pas dans ntwrkperf : le tableau de bord n'en montre pas.
- **Lien « Voir les incidents » corrigé** : il menait à `/incidents`, une page inexistante (404) hors préfixe de langue. Il ouvre maintenant les incidents ouverts dans la langue de la page (`/fr/incidents?status=open`), y compris un incident ouvert depuis plus de 24 h, et ne révèle jamais l'adresse de l'administration. Les autres raccourcis suivent `settingsPath` (Exploitation et Accès et sécurité partagent le dossier `systeme`).
- **Une seule lecture, bornée** : la synthèse est calculée côté serveur avec les règles existantes (état d'une URL, état d'un groupe ET / OU, santé de la plateforme), sans requête par groupe ni par URL. Elle remplace trois appels du navigateur (`admin/stats`, `overview`, `settings/mail`) par un seul et n'envoie jamais de réglage de messagerie. Une section qui échoue le dit à sa place avec « Réessayer » (relecture de cette seule section), les autres gardent leur dernier état, et une réponse plus ancienne ne remplace jamais une plus récente.
- **Accessible** : navigation au clavier complète, intitulés distincts pour chaque lien, état toujours dit en texte, histogramme doublé d'un tableau pour les lecteurs d'écran, aucun débordement horizontal de 360 à 1 440 px. Les liens ne préchargent leur destination qu'à l'interaction (les fiches d'URL et leurs graphiques, plus de 600 Kio de JavaScript, arrivaient dès l'ouverture).
- Mesures, recette et limites : `docs/tableau-de-bord.md`. Guide : ADMIN.md, section « Tableau de bord ».

## 2.5.7 (19 décembre 2026)

**Mise à jour** : interface et documentation seulement, rien à faire côté base. Aucune adresse ne change.

- **Paramètres réorganisés** : la carte « Système et sécurité » est scindée en deux. **Accès et sécurité** regroupe Accès à l'administration, Inscription et connexion, Comptes, Groupes d'utilisateurs, Clés et chiffrement. **Exploitation** regroupe Santé de la plateforme, Journaux, Version et état, avec sa propre icône. Le sommaire affiche six cartes, en deux rangées de trois sur grand écran, en deux colonnes quand la largeur le permet et en une seule sur mobile. L'ordre de lecture au clavier suit celui de l'écran. Les adresses ne bougent pas (`…/parametres/systeme/sante`, `…/journaux`, `…/version`, `…/comptes`…) : le classement est séparé du chemin. Un test vérifie que chaque page apparaît une seule fois, à son adresse d'avant, et qu'elle a son fichier.
- **Documentation** : chemins de navigation corrigés partout (« Paramètres > Exploitation > Journaux », « Paramètres > Accès et sécurité > Comptes »…), tableaux des thèmes refaits, procédures pas à pas pour Santé de la plateforme, Journaux et Version et état. La partie anglaise d'ADMIN.md cite désormais les libellés de l'interface anglaise. Le README anglais ne dit plus que l'interface est en français. Les deux README mentionnent les cinq affichages et la carte, et ne disent plus qu'il n'y a pas de comptes.
- **Captures refaites** sur une instance de démonstration (domaines `.example`, données fictives) : README, ADMIN.md, page de présentation et documentation du site. Les images du site existent dans les cinq langues, celles des guides en français et en anglais. Nouvelles images : carte, Santé de la plateforme, Journaux, Version et état. Commande et prérequis : `docs/captures.md` (`scripts/captures/captures.sh`).
- Corrections constatées sur les écrans illustrés : le libellé « Poll » de la fiche d'une URL devient « Fréquence » (cinq langues), l'aide de Version et état décrit le vrai critère (signal de présence, arrêt après 3 minutes sans signal), le menu des paramètres ramène l'entrée ouverte dans sa zone visible. Bilan : `docs/administration-documentation.md`.

## 2.5.6 (19 décembre 2026)

**Mise à jour** : une table ajoutée (`group_dependencies`), créée seule au démarrage, vide. Retour arrière possible : une version antérieure l'ignore (voir ADMIN.md, « Dépendances entre groupes »). Sans dépendance déclarée, rien ne change. La réponse de `GET /api/groups/overview` gagne un champ `why` (ajout : les anciens clients l'ignorent).

- **Carte : pourquoi cet état ?** Le bouton « i » de la racine et de chaque groupe ouvre une explication tirée du calcul lui-même : heure du calcul, règle appliquée (échec et lenteur, au niveau du domaine puis du groupe), membres comptés, membres en échec ou lents, et ceux que l'affichage masque (branche réduite, filtre, recherche, « Sans groupe »). « Afficher » révèle le chemin d'un élément sans toucher aux choix, « Restaurer ma vue » le masque de nouveau. Un état que les données n'expliquent pas est annoncé comme tel (« Origine de l'état non déterminée »). Cas de départ : une racine en échec avec des groupes visibles en ligne s'explique par un domaine en échec dans un groupe dont la règle ET n'est pas atteinte, ou par un domaine sans groupe masqué. La racine prend l'état le plus grave des domaines du lecteur, sans appliquer les règles des groupes, comme avant.
- **Symboles** : chaque point porte un symbole en plus de sa couleur (coche, point d'exclamation, croix, deux barres, point d'interrogation, horloge pour des mesures trop anciennes). Une URL en maintenance passe en bleu avec une clé. Légende repliable, choix retenu par le navigateur.
- **Branches** : le point d'un groupe le réduit aussi (avant, seuls les domaines se repliaient). Une branche réduite affiche la synthèse de son contenu, chaque domaine compté une seule fois même s'il est rangé dans plusieurs sous-groupes (« 3 domaines · 2 en ligne · 1 en échec »), en forme courte sur mobile. « Réduire les branches sans anomalie » laisse développés les chemins vers une anomalie (y compris sous un groupe en ligne), une maintenance ou une pause. Une anomalie apparue sous une branche réduite ne la déplie plus : un cercle rouge et « nouvelle anomalie » la signalent, sans déplacer la carte, et la mention disparaît au rétablissement.
- **Filtre et recherche** : « Anomalies uniquement » garde aussi les éléments sans données récentes (un état inconnu n'est jamais compté comme un bon fonctionnement). Sur la carte par groupe, la recherche porte sur les groupes et les domaines et garde les groupes qui situent chaque résultat, sans changer les branches réduites.
- **Accessibilité** : « Version texte » présente la même arborescence en listes imbriquées (clavier, lecteur d’écran). « Comment utiliser la carte ? » ouvre l’aide. Le focus revient au bouton après la fermeture d’une explication, et les commandes du dessin ont toutes un nom et une cible tactile élargie.
- **Actualisation en échec** : la carte dit depuis quand date l'état affiché.
- Correctif au passage : la largeur des noms se mesurait avec une police générique (variable CSS mal nommée), les cadenas pouvaient se décaler.
- **Dépendances entre groupes** : l'administration déclare qu'un groupe dépend d'un autre (Groupes > Dépendances entre groupes), avec un libellé facultatif et un caractère indispensable ou facultatif. Sont refusés un groupe qui dépendrait de lui-même, un doublon, un groupe inconnu et une boucle, chemin à l'appui (« Authentification → Boutique → API → Authentification »). Un groupe supprimé emporte ses dépendances.
- **Carte** : « Afficher les dépendances » (par groupe) dessine ces relations en flèches violettes (A → B : A dépend de B), avec leur légende, et signale l'impact potentiel d'un groupe touché sur ceux qui en dépendent : « risque lié à Authentification » pour une dépendance directe, « dépendance indirecte à examiner » sinon. L'explication d'un groupe sépare ce qui est observé (« Des lenteurs sont observées »), ce que signalent ses dépendances (« Une dépendance indirecte est en échec : Authentification. Chemin : Boutique → API → Authentification. ») et les groupes qu'il peut toucher. Jamais « causé par » : un lien déclaré oriente l'investigation, il ne prouve pas la cause. « Seulement celles du groupe expliqué » limite les flèches.
- **Aucun effet sur les mesures** : ni l'état des groupes, ni la disponibilité, ni les p95, ni les incidents, ni les alertes ne changent, et aucune notification n'est envoyée ou retirée (test d'API dédié).
- **Périmètre** : un compte ordinaire ne voit que les dépendances dont les deux groupes sont dans son périmètre, et l'impact n'est calculé que sur ces groupes. Seule l'administration les écrit.
- **Réglage** : Paramètres > Site public > Affichages coupe la couche sans effacer les dépendances.
- API : `GET /api/groups/dependencies` (lecture, limitée au périmètre), `POST /api/groups/dependencies`, `PATCH` et `DELETE /api/groups/dependencies/{id}` (administration), champ `dependencies` de `PUT /api/settings/site`. Le calcul de l'impact (un parcours en largeur par groupe, chaque groupe visité une fois) tient aussi sur des boucles héritées écrites à la main dans la base.
- Mesures sur 50, 500 et 2 000 domaines fictifs, et bilan des deux lots : `docs/cartographie.md`.

## 2.5.3 (19 décembre 2026)

**Mise à jour** : interface, mails et documentation seulement, rien à faire côté base.

- **Français révisé** : le catalogue de l'interface (`fr.json`) intègre la relecture professionnelle fournie, vérifiée écran par écran. Quelques corrections : un nom d'hôte abîmé par le passage à « e-mail » (`pro1.mail.ovh.net`), « L'e-mail », l'aide des journaux qui citait encore « Aucun ». Les pages écrites à la main (documentation, rapport, pages juridiques) et les mails suivent la même convention : apostrophes typographiques, « e-mail », « 3 échecs consécutifs », « Service rétabli à 14:51 ».
- **Traductions** : l'anglais, l'allemand, l'espagnol et le portugais sont retraduits directement depuis ce français pour les 532 textes qui avaient changé, avec les termes déjà en place dans chaque interface (check / Prüfung / comprobación / verificação). Les messages de la page Santé qui comptent quelque chose ont désormais leurs pluriels dans les cinq langues.
- **Journaux** : le niveau « Désactivé » s'affiche seul, et la note de chaque autre niveau passe sous son libellé au lieu de « Libellé · Phrase ».
- **Santé de la plateforme** : « Données mises à jour il y a 3 s » au lieu de « Âge des données : 3 s ». Les recommandations parlent du « service de collecte », avec la commande Docker à lancer.
- **Liste des domaines sur mobile** : le sélecteur de vues passe à la ligne au lieu de déborder (anglais et espagnol à 360 px).
- Bilan, points à arbitrer et contrôles : `docs/traductions.md`.

## 2.5.2 (18 décembre 2026)

**Mise à jour** : interface et messages seulement, rien à faire côté base.

- **Fiche d'une URL en données brutes** : le graphique se trace plus vite après l'arrivée des mesures (correctif issu d'un diagnostic externe). Les phases affichées sont choisies une fois au lieu d'une fois par point, l'échelle verticale ne trie plus toutes les valeurs (seuls le maximum et le nombre de valeurs comptent), les points sont préparés une fois et réutilisés au survol, les mesures brutes ne sont plus rendues réactives une à une. Sur le banc, de la dernière réponse au dernier tracé : 527 → 145 ms sur 7 jours, 1 642 → 716 ms sur 30 jours. Les points donnés au graphique sont identiques (données brutes 1 h, 6 h, 7 j, 30 j, moyennes, phase isolée, filtre 5xx).
- **Santé de la plateforme** : la raison d'un état, l'âge des données et la recommandation s'affichent sur trois lignes distinctes, au lieu d'être collés (« …en échec.données d'il y a 3 sPiste : … »). Le préfixe « Piste : » disparaît : chaque recommandation est une phrase complète. Les messages qui comptent quelque chose accordent leur pluriel (« Une requête a dépassé le délai imparti », « 3 requêtes ont… »). Test de rendu sur les huit combinaisons (`web/tests/platformWhy.test.ts`).
- **Révision des textes français** (relecture complète de `fr.json`, de la documentation, du rapport et des messages de l'API) : phrases complètes, vouvoiement pour les actions, vocabulaire du glossaire (contrôle, créneau, écarté), tournures orales remplacées. Espaces insécables avant « : ? ! », dans les guillemets et entre un nombre et son unité, aussi dans les durées et tailles mises en forme (toutes langues). Bilan : `docs/revision-editoriale.md`.
- **Textes qui contredisaient le fonctionnement** : une lenteur envoie bien un mail aux abonnés quand la case Lenteur de l'URL est cochée (la page Envoi des mails et la présentation disaient le contraire, corrigé dans les cinq langues). La page d'un échec reste aussi longtemps que sa mesure (et non « 30 jours »). La durée de conservation de 40 jours est une valeur par défaut. « Données du il y a 3 min » devient « Actualisation en échec, dernière mise à jour il y a 3 min ».
- **Unités** : les tailles calculées en puissances de 1 024 s'écrivent Kio, Mio, Gio (KiB, MiB, GiB dans les autres langues). La page Journaux n'écrit plus « Mo » et « Go » en dur, et le bouton « Fetch favicon » est traduit (« Chercher le favicon »).
- **Paramètres sur mobile** : un tableau large défile dans sa carte au lieu d'élargir la page (Santé de la plateforme débordait de 270 px à 360 px de large).
- Reste lent : survoler une entrée de la légende en données brutes sur 30 jours fige la page une douzaine de secondes (le graphique redessine 260 000 points pour la surbrillance), avant comme après.

## 2.5.1 (18 décembre 2026)

**Mise à jour** : une table ajoutée (`rollup_dirty`, les tranches à refaire), créée seule au démarrage ; aucun recalcul. Retour arrière possible : une version antérieure l'ignore (voir ADMIN.md, « Conservation des données »).

Correctif issu d'une contre-expertise indépendante de la 2.5.0 :

- **Mesure écrite en retard pendant la publication d'un résumé** : si une mesure datée d'une heure arrivait alors que le résumé de cette heure était calculé pour la première fois (déjà lu, pas encore publié), elle n'y était jamais comptée, et l'historique de cette heure le reprenait (exemple reproduit : 100 % de réussite affichés pour 50 % mesurés). Une mesure écrite plus de 5 minutes après la fin de son heure marque désormais son heure et son jour, dans la même requête qu'elle : l'heure se lit dans les mesures brutes tant qu'elle est marquée, et le passage horaire suivant refait les résumés. Aucun symptôme établi en production (la situation suppose une écriture plus de 10 minutes après la fin de son heure) ; les insertions courantes ne changent pas. Tests : le cas de la contre-expertise, le même sur le résumé du jour, une heure d'abord vide, un recalcul en échec.
- `docs/vitesse.md` rectifié : la charge du banc pendant les lectures (dix écritures puis 100 ms de pause, 84 écritures par seconde mesurées, et non « 10 URL chaque seconde »), la seconde lecture de `/api/monitors` sur la carte (elle n'avait lieu que selon le moment de la réponse du rendu serveur), le nombre de lectures économisées sur la fiche en données brutes (il dépend des données). Le débit d'ingestion du banc est maintenant mesuré et affiché.

## 2.5.0 (18 décembre 2026)

**Mise à jour** : une colonne ajoutée aux résumés par heure et par jour (`limits`, les seuils de lenteur avec lesquels ils ont été calculés), créée seule au démarrage. Les résumés passent en version 5 : ceux dont les mesures brutes existent encore (40 jours) sont recalculés une fois, au premier passage horaire du checker (4 secondes pour 460 000 mesures sur le banc). D'ici là, tout se lit dans les mesures brutes, comme avant. Retour arrière possible : une version antérieure ignore la colonne et refait ses propres résumés (voir ADMIN.md, « Conservation des données »).

Vitesse, sans changement de résultat : chaque lecture a été comparée à l'ancien code sur des cas difficiles (503 avec et sans durée, maintenance en 200, proxy, trous, URL muette, mesure en retard, seuil changé, mesures et résumés purgés) ; comptes, instants, minimum, maximum, médiane et p95 identiques au bit près, moyennes à 1e-9 près (ordre des additions). Le JSON servi est identique (les instants des tranches sont désormais toujours écrits en UTC, comme ils l'étaient déjà dans les conteneurs).

- **Historiques des listes et des groupes sur 7 et 30 jours** : une heure terminée se lit dans son résumé quand il donne exactement le même résultat (les comptes s'additionnent ; seuils actuels, résumé complet, non purgé), sinon dans les mesures brutes. Sur le banc (10 URL à la minute) : `/api/domains/series` sur 30 jours passe de 271 à 12 ms, `/api/groups/series` de 193 à 10 ms.
- **Export par heure** d'une URL : de 147 à 8 ms sur 30 jours (une tranche d'une heure est son résumé).
- **Fiche d'une URL et page d'un domaine** : le p95 et la moyenne tronquée se calculent sur les durées exactes, sans faire trier toutes les mesures par la base. Série de la fiche sur 30 jours de 139 à 61 ms, statistiques de 68 à 34 ms (une requête au lieu de deux), page d'un domaine de 475 à 340 ms. Le p95 de plusieurs heures se lit toujours dans les mesures brutes : il ne se déduit pas des p95 de chaque heure.
- **Lectures inutiles retirées de l'API** : les séries des domaines et des groupes, la page TLS d'un domaine et les abonnements d'un compte ne calculent plus la disponibilité et le p95 sur 24 h de tous les domaines pour n'en garder que la liste ; l'état des groupes (`/api/groups/overview`) ne lit plus que l'état de chaque URL (de 29 à 3 ms, 6 requêtes SQL au lieu de 9).
- **Appels en double retirés de l'interface** : la liste des domaines ne lit plus l'historique des domaines en affichage par groupe ni sur la carte, ni l'historique des groupes sur la carte ; changer de période en affichage par groupe ne relit plus l'état des groupes (1 appel au lieu de 3) ; la carte ouverte directement ne lit plus les URL une fois de plus pendant le rendu serveur ; la fiche ouverte en données brutes ne lit plus toutes les mesures une seconde fois pendant le rendu serveur (14 lectures au lieu de 28 sur 7 jours). Une donnée qui redevient utile (retour à la liste) est relue aussitôt.
- **Compte connecté** : le serveur web vérifiait la session auprès de l'API avant chaque appel relayé, que l'API vérifie elle-même (8 vérifications de plus par page, 12 par cycle d'actualisation). Le jeton part désormais avec l'appel ; une session fermée ou expirée repasse en visiteur, comme avant.
- Une mesure enregistrée après le résumé de son heure refait ce résumé ; après un changement de seuil, le passage horaire refait les résumés concernés.
- Outils : banc de vitesse (`go test -tags vitesse`, base jetable), test navigateur des appels par écran (`scripts/appels-web.sh`), rapport et commandes dans `docs/vitesse.md`.

## 2.4.2 (18 décembre 2026)

**Correction importante** : une installation neuve des versions 2.3.1 à 2.4.1 ne démarrait pas (le schéma ajoutait une colonne à la table `users` avant de la créer : « relation "users" does not exist »). Les bases existantes n'étaient pas touchées. Le schéma est désormais testé sur une base vide, deux fois de suite.

Maintenabilité, sans changement de résultat :

- Une seule définition des populations de latence (contrôles réussis hors maintenance, contrôles chronométrés hors maintenance) pour les statistiques, les listes, les graphiques, les cumuls et le temps habituel (`internal/db/populations.go`).
- Une seule définition du battement du checker et de ses seuils (15 s, périmé à 45 s, arrêté à 3 min), partagée par le checker, le watchdog, le bandeau et la santé de la plateforme.
- Contrat JSON entre l'API et l'interface : des réponses de référence produites par Go (mesure nominale, maintenance, erreur HTTP, proxy, données absentes, statistiques estimées, domaine sans inspection), comparées aux types TypeScript. Les colonnes des scripts de rapport Python et PowerShell sont comparées entre elles et à la documentation.
- Test de caractérisation de l'état d'une URL (`ComputeStatus`), qui n'en avait pas.
- 10 clés de traduction inutilisées retirées (restes de l'ancienne carte du certificat).
- `scripts/check.sh` : tous les contrôles (gofmt, vet, tests Go avec -race sur une base PostgreSQL jetable, tests web, typage strict, construction) ; un test Go ignoré faute de base fait échouer le contrôle. Même script dans un workflow GitHub Actions, sans déploiement.
- Documentation : guide de reprise (`docs/reprise.md` : chemin d'une mesure, règles sensibles et leurs tests, décisions, diagnostic), restauration d'une sauvegarde vérifiée (INSTALL.md).

## 2.4.1 (17 décembre 2026)

**Mise à jour** : deux tables nouvelles (`platform_samples`, `platform_events`), créées seules au démarrage. Le battement du checker porte en plus son état détaillé (champ `telemetry`). Retour arrière possible sans rien défaire : une version antérieure ignore ces tables et ce champ (voir ADMIN.md, « Retour arrière »).

- **Santé de la plateforme** (Paramètres > Système) : ntwrkperf se surveille lui-même. L'état de chaque composant (checker, collecte, base, tâches de fond, envois, API, serveur web : normal, dégradé, arrêté, inconnu ou données périmées), l'âge des données, la raison d'un état dégradé et une piste de vérification. En dessous : le parcours des créneaux, le réseau de la sonde, la base, les tâches, les envois, les ressources de chaque processus, les tendances (1 h à 14 jours) et la chronologie.
- **Contrat de comptage des créneaux** : attendus, manqués (une mesure plus longue que l'intervalle fait perdre des tops au minuteur : ils étaient invisibles), démarrés, en cours, enregistrés, écartés (réseau du checker), écritures perdues, abandonnés (modification ou arrêt). Les comptes se rapprochent toujours, et un 503 enregistré est un contrôle réalisé : les échecs des sites ne baissent pas la couverture de la collecte. Retard au démarrage, durée d'une mesure et écriture d'un résultat en histogrammes. Le planning des mesures ne change pas.
- **Coût** : des compteurs en mémoire, sans écriture ni appel réseau par mesure (170 à 260 ns par mesure ; sur 200 URL toutes les 5 s, même débit, même temps processeur, +0,6 Mo de mémoire). Un échantillon par processus toutes les 5 minutes, gardé 14 jours ; la chronologie 30 jours. Aucune URL, adresse ni message d'erreur publié : des catégories fermées.
- **Alertes internes** : en observation seule par défaut (chronologie et journaux). En mode « prévenir », un message à l'ouverture d'un épisode (5 minutes de dégradation) et un à son retour (après une minute normale), jamais en boucle. Le checker arrêté et son réseau interrompu gardent leurs messages ; une panne de la collecte n'ouvre aucun incident sur les sites.
- API : `GET /api/admin/platform`, `GET/PUT /api/settings/platform`. `GET /health`, `/api/admin/stats`, `/system` et `/tables` gardent leur forme.
- ADMIN.md : dictionnaire des métriques, seuils justifiés, guide de diagnostic, volume et coût, ce qui demande une surveillance externe.
- **Vocabulaire** : l'état d'une URL dont le dernier contrôle a échoué s'appelle « En échec » (et non plus « En panne ») : un seul échec suffit, la panne n'est confirmée qu'à l'incident (N échecs de suite). « Panne » reste réservé aux incidents et aux alertes.
- Carte : « Anomalies uniquement », « Tout développer », « Réduire les branches sans anomalie », et une aide en trois lignes (point d'un domaine, nom, cadenas).
- « contrôle » remplace « check » dans les textes français ; « Actualisation en pause » (la page) n'est plus confondue avec une URL en pause ; « Certificat TLS du domaine » ; « alerte désactivée » ; infobulle de « Mettre en pause ».
- Précision des mesures : la disponibilité repose sur les contrôles effectués (une interruption entre deux contrôles peut passer inaperçue, exemple dans la documentation) ; le p95 des listes et des indicateurs est celui des contrôles réussis hors maintenance ; la phase Proxy comprend la négociation TLS avec un proxy https ; le début d'un incident est le premier échec observé.
- Cloche et page Notifications : une lecture en échec ne s'affiche plus comme « aucune notification ».
- Glossaire du vocabulaire : `docs/glossaire.md`.

## 2.4.0 (17 décembre 2026)

**Mise à jour** : aucune table ni colonne à ajouter (le calcul des bornes se fait sans nouvelle requête). Les résumés par heure et par jour passent en version 4. Ceux dont les mesures brutes existent encore (40 jours) sont recalculés une fois au démarrage, ce qui peut prendre un moment sur une grande base. Les plus anciens gardent leurs durées d'avant : la maintenance y reste comptée.

- Les requêtes **en maintenance** (la réponse contient le mot de maintenance de l'URL) ne comptent plus dans les durées : moyennes par phase, médiane, p95, p99, moyenne tronquée, minimum, maximum, p95 24 h du domaine, graphiques et résumés par heure et par jour. Une page de maintenance qui répond 200 en quelques millisecondes faussait le p95. Elles restent comptées dans la disponibilité, comme avant (la maintenance est une part à part qui fait 100 % avec disponible et indisponible).
- **Transparence de la période de calcul** : quand les mesures brutes sont purgées, une période se lit dans des résumés par heure ou par jour, lus en entier ; la période réellement analysée peut alors différer de celle demandée (demandée de 00:30 à 01:30, lue de 01:00 à 02:00). `GET /api/monitors/{id}/stats` gagne un objet `coverage` : `effective_from` et `effective_to` (UTC, [de, à[), `resolutions` (`raw`, `hourly`, `daily`), `segments` (le détail d'une période qui mêle plusieurs résolutions) et `bounds_adjusted`. `since` et `until` restent les bornes demandées. Aucun calcul ne change : mêmes valeurs qu'avant, seules les bornes sont dites. Les bornes viennent du plan de lecture réellement exécuté, sans requête de plus.
- Page d'une URL : un bouton « Période de calcul » au-dessus des indicateurs, seulement quand les bornes ont été déplacées. Il donne la période demandée, la période effectivement analysée et la résolution, dans le fuseau et le format du navigateur. Il ne concerne que ces indicateurs, pas les graphiques (découpés en tranches entières), et ne se confond pas avec « ≈ » (estimation du p95).
- Documentation (Indicateurs et API) : la différence entre période demandée et période analysée, avec un exemple chiffré.

## 2.3.3 (17 décembre 2026)

Aucune mise à jour particulière : seulement l'interface.

- Fenêtre du certificat : une seule barre de défilement (celle du corps) au lieu de deux ; le titre et le bouton « Fermer » restent en haut.

## 2.3.2 (17 décembre 2026)

Aucune mise à jour particulière : seulement l'interface.

- Carte : le cadenas se place toujours au même écart après le nom du domaine, quelle que soit sa longueur (la largeur du nom est maintenant mesurée avec la vraie police).
- Carte : « Seulement ce qui ne va pas » cherche aussi dans « Sans groupe », masqué par défaut : une panne d'un domaine sans groupe ne restait pas cachée mais n'apparaissait pas. La case « Domaines sans groupe » est grisée tant que ce filtre est actif.
- Ruche et favicons par groupe : seuls les groupes du premier niveau sont montrés. Un clic sur un groupe qui a des sous-groupes ouvre leur niveau (fil « Tous les groupes › … » pour remonter, et lien vers les domaines du groupe) ; un groupe sans sous-groupe ouvre toujours la liste de ses domaines. Une recherche les montre tous, à plat.
- Fenêtre du certificat : fermer la fenêtre ne suit plus le lien de la tuile ou de la ligne depuis lesquelles on l'a ouverte, et son texte a la même taille partout.
- Page d'un domaine : un bloc « SSL du domaine surveillé » avec un bouton « Voir le certificat et la configuration TLS », au-dessus des URL surveillées, à la place du petit cadenas du titre.

## 2.3.1 (17 décembre 2026)

**Mise à jour** : nouvelle colonne `users.hidden_views`, ajoutée toute seule au démarrage.

- Certificat : un **cadenas** vert, jaune ou rouge à côté du nom de chaque domaine (liste, grille, page du domaine, carte) et sur la fiche d'une URL, à la place de la grande carte « Certificat et TLS ». Un clic ouvre une fenêtre, hôte par hôte : le résumé de la chaîne (ordre, nom commun, émis par, jours restants, état), le détail de chaque certificat (validité, émis par, émis pour, noms couverts, organisation et unité, empreinte SHA-256, signature, clé), la configuration TLS et les changements de certificat.
- Certificat : rouge pour un certificat en défaut ou sous le seuil rouge, jaune pour une faiblesse réelle (TLS 1.0 ou 1.1, RC4, 3DES, clé ou signature faible) ou sous le seuil orange. Les suites CBC, l'échange de clé RSA et l'absence de TLS 1.3 sont seulement notés : ils coloraient presque tous les sites en jaune.
- Carte : les certificats ne sont plus des nœuds (le cadenas après le nom du domaine les remplace), et une case **Domaines sans groupe** les ajoute ou les retire de l'affichage par groupe (masqués par défaut, choix gardé dans le navigateur). La racine garde l'état de tout le site.
- Affichages : le choix de chacun passe dans **Mon compte > Affichages** (gardé avec le compte, plus dans le navigateur), et **Paramètres > Site public > Affichages** peut remettre à zéro les choix de tous les comptes. Le bouton à côté des affichages de la liste disparaît.
- API : `GET /api/domains/{id}/tls`, résumé `tls` (worst, findings, not_after, hosts) dans `GET /api/domains`, `POST /api/auth/views` {hidden_views}, `hidden_views` dans `GET /api/auth/me`, `reset_user_views` dans `PUT /api/settings/site`.

## 2.3.0 (16 décembre 2026)

Trois chantiers inspirés d'une visite de ManageEngine Applications Manager : le certificat comme objet à part entière, les sous-groupes et la vue Carte.

**Mise à jour** : nouvelles tables `tls_reports` et `tls_changes`, nouvelles colonnes `domain_groups.parent_id` et `cert_alerts.detail`, ajoutées toutes seules au démarrage. Les premières inspections TLS ont lieu deux minutes après le démarrage du checker, puis dix hôtes toutes les cinq minutes.

### Certificat et TLS
- Le checker inspecte chaque hôte https une fois par jour, et aussitôt qu'une mesure voit un certificat d'une autre empreinte, par le même chemin que la mesure (DNS, IP imposée, proxy ; adresses publiques seulement pour une URL d'espace). Quelques négociations TLS, sans requête HTTP.
- Fiche d'une URL : carte « Certificat et TLS » avec la chaîne servie (émetteur, noms couverts, validité, clé, signature, empreinte SHA-256 de chaque certificat), la version et la suite négociées, les versions acceptées et les constats : certificat expiré ou pas encore valable, nom non couvert, autosigné, chaîne incomplète, autorité inconnue, signature ou clé faible, TLS 1.0 ou 1.1 acceptés, suites RC4, 3DES ou CBC acceptées, échange de clé RSA, TLS 1.3 refusé. L'historique des changements de certificat est gardé un an.
- Un certificat qui change d'autorité (Let's Encrypt → une autre) envoie une alerte de certificat (mail, comptes, connecteurs) ; un renouvellement par la même autorité est seulement noté.
- API : `GET /api/monitors/{id}/tls`, et un résumé `tls` (worst, findings) pour chaque URL de `GET /api/monitors`.

### Sous-groupes
- Un groupe peut en contenir d'autres, sur trois niveaux au plus (« Dans » sur chaque groupe, ou à la création). Une boucle et un quatrième niveau sont refusés. Supprimer un groupe remonte ses sous-groupes au premier niveau.
- Les domaines d'un groupe comprennent ceux de ses sous-groupes : filtre de la liste, décomptes, historique et accès des comptes.
- Règles d'alerte ET / OU : chaque sous-groupe compte comme un membre, touché selon ses propres règles (même si ses alertes sont coupées) ; l'état remonte de proche en proche, dans le checker comme à l'écran.
- Un abonnement, un connecteur ou un accès de compte sur un groupe couvre aussi ses sous-groupes.
- Liste par groupe et filtre « Groupe » rangés en arbre.
- API : `parent_id` et `all_domain_ids` dans `GET /api/groups`, `parent_id` dans `POST /api/groups`, `PUT /api/groups/{id}/parent`.

### Vue Carte et affichages
- Nouvel affichage **Carte** : la liste dessinée en arbre, de gauche à droite (le site, ses groupes et sous-groupes ou ses domaines, leurs URL, le certificat de chaque URL https). Chaque point a la couleur de son état ; ce qui va bien est replié, ce qui est touché est déplié jusqu'à la cause ; « Seulement ce qui ne va pas » ne garde que les branches touchées.
- **Paramètres > Site public > Affichages** : l'administration choisit les affichages proposés (au moins un) et celui par défaut. Chacun masque ensuite ceux qu'il ne veut pas voir, avec un bouton à côté des affichages ; le choix reste dans son navigateur (cookie `monitoring-vues-masquees`).
- API : `views` et `default_view` dans `GET /api/site` et `PUT /api/settings/site`.

## 2.2.1 (16 décembre 2026)

- Correction : au rafraîchissement de la liste des domaines, le sélecteur montrait « Domaines » et « Mes sites », puis le bouton « Groupes » arrivait et décalait les autres. Les groupes sont maintenant lus pendant le rendu serveur, comme le compte et les domaines : les trois boutons arrivent ensemble.

## 2.2.0 (16 décembre 2026)

Corrections issues de deux nouvelles revues : un second audit technique (sessions, comptes, espaces, confidentialité) et un audit métrologique de la chaîne de mesure, rejoué sur son banc d'essai (23 écarts sur la 2.0.9, 8 restants, tous des choix de définition documentés).

**Mise à jour** : les résumés par heure et par jour passent en version 3 (nouvelles colonnes `maintenance`, `px_connect_ms` et `ok_px_connect_ms`, ajoutées toutes seules). Ceux dont les mesures brutes existent encore sont recalculés une fois au premier entretien ; les plus anciens affichent la maintenance « Inconnue ». Un redémarrage du service web ferme les sessions d'administration.

### Mesures
- Proxy en `https://` : la négociation TLS avec le proxy comptait deux fois (dans la phase Proxy et dans le TLS du site), et la somme des phases dépassait le total. Elle compte maintenant dans la phase Proxy seulement ; la phase TLS reste celle du site, et la date d'expiration relevée n'est plus jamais celle du certificat du proxy.
- Test du proxy dans l'administration : un proxy en `https://` est joint en TLS, avec vérification du certificat, comme dans les mesures (il échouait toujours). Le résultat nomme la destination de l'essai (`example.com:443`).
- Connexion : avec des tentatives IPv6 et IPv4 simultanées, le temps de connexion n'est plus compté deux fois.
- Lecture du corps : la mesure s'arrête au plafond de lecture, qu'une règle de contenu (mot de maintenance, texte attendu…) soit réglée ou non. Activer une règle ne change plus la durée mesurée.
- Affichage « une seule phase Proxy » : sur une moyenne, seule la connexion des requêtes passées par le proxy rejoint la phase (celle des requêtes directes y passait aussi).

### Statistiques et conservation
- Une tranche dont la purge a retiré une partie des mesures brutes se lit dans son résumé, une tranche complète dans les mesures brutes. Une journée lue dans son résumé par jour, sans résumés par heure, ne perd plus ses 21 premières heures.
- La maintenance est comptée dans les résumés : elle ne passe plus à 0 % (ni dans « disponible ») au-delà des mesures brutes. Pour un résumé plus ancien, elle s'affiche « Inconnue » (`maintenance_unknown` dans l'API).
- Le p95 et la moyenne tronquée tirés des résumés sont marqués comme des estimations : « ≈ » sur la fiche, avec une aide, et `estimated` dans `/api/monitors/{id}/stats`.
- Pourcentages : 100 % et 0 % sont réservés aux valeurs exactes. Un échec sur 43 200 requêtes s'affiche « > 99,99 % » et « < 0,01 % ».
- Une heure n'est résumée que 10 minutes après sa fin : une mesure longue, enregistrée après la fin de l'heure, n'est plus perdue.

### Comptes, espaces et confidentialité
- Administration : modifier les groupes d'un compte le retirait de tous ses espaces, le sien compris. Seuls les groupes du site sont touchés.
- Une panne de la base n'efface plus une session valide : seule une session absente déconnecte.
- Le sitemap ne lit plus que les domaines publics, et répond « indisponible » plutôt que de publier une liste incomplète.
- Page d'accueil d'un domaine : chaque espace a la sienne (le contrôle ignorait l'espace et nommait l'URL d'un autre).
- Changement de mot de passe (avec la fermeture des autres sessions) et suppression d'un compte (avec ses abonnements) se font d'un bloc.
- Dernier administrateur : le contrôle passe sous un verrou et compte les comptes connectés par Google ou Microsoft.
- Ajouter le propriétaire d'un espace comme simple membre est refusé (il perdait son rôle).
- Changer de mode (privé, présentation) se fait d'un bloc ; la présentation reste impossible en mode privé, et un mode illisible est traité comme privé. Les compteurs de la présentation ne comptent que le public.
- Les réponses relayées ne sont plus gardées par un cache partagé, et l'API masque elle-même les réglages privés d'une URL hors administration.
- Un redémarrage du service web ferme les sessions d'administration (une session fermée redevenait valable). Le contrôle d'origine des écritures compare l'origine complète.
- Déconnexion : si l'API ne peut pas fermer la session, elle n'est plus annoncée comme faite.

### Interface et API
- Supprimer un domaine passe par une seule requête, en une transaction (`DELETE /api/domains/{id}`).
- « Interroger maintenant » : refus clair au-delà d'un délai de 60 s.
- Mes abonnements n'est plus marquée « modifiée » à tort. « Mes sites », la cloche et la page Notifications signalent une liste qui n'a pas pu être lue au lieu de la montrer vide.
- « Mis à jour il y a… » signale un échec d'actualisation. La session est lue une seule fois à la fois, et les pages du compte sont protégées dès le rendu serveur.
- Graphique : une phrase descriptive pour les lecteurs d'écran.
- Checker : une nouvelle configuration d'URL attend la fin de l'ancienne mesure. API : délais de lecture (30 s) et d'inactivité (2 min).
- Documentation : définitions du TTFB, du téléchargement, du temps total et de la phase Proxy précisées ; la promesse « la somme des phases fait toujours le temps total » est retirée (l'envoi de la requête n'appartient à aucune phase) ; valeurs estimées, disponibilité comme part des requêtes faites.
- Dépendances `h3` et `ofetch` déclarées, script `npm run typecheck`.

## 2.1.0 (14 décembre 2026)

Corrections issues d'une revue de code complète (39 constats vérifiés un à un).

- Statistiques : une mesure ne compte plus deux fois quand une période se lit en partie dans les résumés par heure ou par jour. Une URL créée depuis moins de 7 jours et regardée sur 7 jours était touchée (sa fin de premier jour était relue) ; elle se lit maintenant entièrement dans les mesures brutes, médiane et p99 compris.
- Statistiques d'une URL : les durées (moyennes, p95, minimum, maximum, moyenne tronquée) restent celles des requêtes réussies, même au-delà des mesures brutes. Les résumés gardent maintenant ces valeurs à part (nouvelles colonnes `ok_*` et `v` dans `checks_hourly` et `checks_daily`, ajoutées toutes seules). Les résumés déjà faits sont recalculés une fois, au premier entretien, tant que leurs mesures brutes existent ; les plus anciens gardent leur valeur approchée. Les graphiques ne changent pas.
- Conservation : un réglage illisible n'est plus remplacé en silence par 40 jours. Le checker ne cumule ni ne purge plus rien et la page Base de données le signale, jusqu'à ce qu'il soit corrigé.
- Export par heure (7 et 30 jours) : il se calcule comme les graphiques, depuis les mesures brutes puis les résumés. Il n'est plus vide quand les résumés d'une heure sont désactivés.
- Journal des requêtes : la page suivante reprend après la date et l'identifiant de la dernière reçue (`before` et `before_id` sur `/api/monitors/{id}/checks`). Deux requêtes de même date ne se perdent plus entre deux pages, ni dans l'export CSV de la fiche.
- Écritures : deux ajouts simultanés de la même URL n'en créent plus qu'une (l'autre reçoit 409), et deux modifications simultanées ne s'écrasent plus (une pause n'est plus annulée par un renommage). Le plafond d'URL d'un espace tient aussi face à deux ajouts simultanés. L'ajout d'une URL, la visibilité de son domaine, ses groupes et l'icône saisie s'enregistrent d'un bloc.
- Incidents : une panne qui suit une lenteur s'ouvre sur la requête qui ferme la lenteur (et l'inverse) ; avec un seuil de 1, une panne d'une seule requête pouvait passer inaperçue. Une requête en maintenance au milieu d'échecs ne casse plus la série, comme pour les groupes.
- Seuil d'incident : 20 requêtes de suite au plus, la profondeur que lisent les listes pour calculer l'état. Un seuil plus grand est ramené à 20.
- Mails aux abonnés : un mail refusé pour une raison passagère n'est plus perdu quand d'autres sont partis. Seuls les abonnés qui ne l'ont pas reçu sont relancés, pendant 24 heures, jamais deux fois (nouvelle table `subscriber_deliveries`). Une adresse refusée définitivement n'est pas retentée. Les envois des abonnés, des groupes et des comptes ont chacun leur attente après une erreur.
- Tickets Jira et ServiceNow : un ticket créé dont la référence n'a pas pu être enregistrée n'est plus recréé à la reprise.
- Checker : les résumés et les purges horaires tournent à part et ne retardent plus la prise en compte d'une pause ou d'une reprise. Une grosse migration au démarrage n'est plus coupée au bout de 30 secondes.
- Pages gardées : une page coupée par la taille maximale lue est dite coupée.
- API : à l'arrêt, elle laisse 10 secondes aux requêtes en cours pour finir (`stop_grace_period: 15s` dans `docker-compose.yml` : si vous l'avez modifié à la main, `git stash`, `git pull`, `git stash pop`). Un export interrompu échoue au lieu de laisser un fichier coupé qui aurait l'air complet, et un export long n'est plus coupé au bout de 90 secondes. Le bandeau d'état ne calcule plus que les états des URL.
- Journaux : les adresses des destinataires sont masquées (`a…@exemple.fr`), et une écriture de réglage refusée est notée « réglage refusé » et non « réglage modifié ».
- Compte : quand l'API ne répond pas, « Mon compte », « Mes URL » et « Mes abonnements » le disent avec un bouton « Réessayer » au lieu de renvoyer à la connexion, et l'en-tête ne propose pas « Se connecter ». Une déconnexion non confirmée par le serveur est signalée. Le lien d'une invitation n'est plus déclaré périmé quand le service est seulement indisponible.
- Mes URL : le minimum de fréquence réglé par l'administration est toujours proposé (90 s, 2 h…), au lieu d'une liste vide au-delà d'une heure. Les espaces, domaines et membres ne sont plus lus deux fois, et une réponse arrivée après le choix d'un autre espace est écartée.
- Mes abonnements : la liste « Mes sites » suit les abonnements enregistrés sans recharger la page, un abonnement à tous les domaines y compte, et un changement de compte ne garde plus les données du précédent.
- Actualisation automatique : une seule horloge par mise en page. La page Notifications, la cloche et la barre de gauche s'actualisent aussi sur les pages qui n'en avaient pas (Notifications, Documentation…). Les historiques de groupes ne sont plus demandés dans la vue par domaine, et ils sont calculés une fois par pas au lieu d'une fois par groupe.
- Notifications : « Tout marquer comme lu » couvre toute la liste (la cloche et la page tronquaient à 300, en perdant les plus récentes).
- Incidents : « Aucun incident » ne s'affiche plus sous une panne de groupe ou d'URL en attente.
- Fiche d'une URL : les requêtes chargées avec « Voir plus » restent à l'actualisation, et un changement d'URL pendant un chargement ou un export ne mélange plus deux URL.
- Accessibilité : un seul `<main>` par page, le lien du pied de page est souligné, et les zones qui défilent de côté (tableaux, code) se parcourent au clavier.
- Tests : la course signalée par `go test -race` dans le test DNS est corrigée ; README : la commande de test (base dédiée, `-p 1`). `go.mod` rangé (`go mod tidy`, aucune version changée).

## 2.0.10 (14 décembre 2026)

- Correction : au rafraîchissement d'une page, l'en-tête montrait « Se connecter » un instant avant de basculer sur le compte connecté. Le compte est maintenant lu pendant le rendu serveur dès qu'un cookie de session est présent (plugin `app/plugins/user.ts`), et la page arrive directement dans le bon état. Sans cookie, aucun appel n'est fait. Une page rendue pour un compte connecté est envoyée avec `Cache-Control: private, no-store`, pour qu'aucun cache intermédiaire ne la resserve à quelqu'un d'autre.

## 2.0.9 (13 décembre 2026)

- Liste des domaines, affichage **Mes sites** : une case **Y compris mes abonnements** ajoute les domaines auxquels le compte est abonné, directement ou par un groupe auquel il est abonné. Elle est dans l'adresse (`&abonnements=1`) et retenue par le navigateur.
- L'adresse de l'affichage devient `?affichage=perso` au lieu de `?affichage=mes`. Les anciens liens en `mes` continuent de marcher.
- Correction : en rafraîchissant la page sur « Mes sites » ou « Groupes », la liste des domaines s'affichait un instant avant de basculer. La page attend maintenant ce qu'elle doit montrer (« … »), le bon bouton est enfoncé dès le départ et le titre ne change plus. Sans comptes activés, ou une fois connue l'absence de compte connecté, « Mes sites » retombe sur les domaines.

## 2.0.8 (13 décembre 2026)

- Nouvelle page **Mes abonnements** (`/mes-abonnements`, dans le menu du compte) : deux rectangles et des flèches, comme la composition d'un groupe, pour choisir les domaines et les groupes dont on reçoit les alertes par mail. L'adresse du compte étant vérifiée, l'abonnement est confirmé d'emblée. La sélection reste affichée quand la recherche change, « Tout sélectionner » ne touche que les résultats de la recherche, un bouton enregistre et une notification le confirme, et une sortie de page avec des changements non enregistrés demande confirmation. Composant réutilisable `ItemShuttle`.
- API : `GET` et `PUT /api/auth/subscriptions` (compte connecté) : le compte ne voit et ne choisit que ce qui est dans son périmètre, et un abonnement à ce qu'il ne voit pas (posé par l'adresse seule) n'est pas touché. Un abonné sans plus aucun abonnement disparaît. `domain_id` est ajouté aux incidents de `GET /api/incidents`.
- Notifications du site (cloche et page Notifications) : une case **Aussi tout ce qui est public** pour un compte connecté, hors mode privé, cochée par défaut. Décochée, seuls les incidents des domaines de ses espaces restent, sans les groupes. Le choix est gardé dans le navigateur.
- `mes-abonnements` est une adresse réservée (`ADMIN_PATH` ne peut pas la prendre), dans les deux scripts d'installation aussi.

## 2.0.7 (13 décembre 2026)

- Page « Mes URL » : une seule liste, **Mes domaines**. Chaque domaine se déplie avec une flèche (ou au clavier) sur ses URL, avec leurs cases Panne et Lenteur, Pause et Supprimer. Les boutons du domaine (rendre public ou privé, supprimer le domaine) restent sur sa ligne, avec un lien « Voir le domaine ». Avec un seul domaine, ses URL sont montrées d'emblée.

## 2.0.6 (13 décembre 2026)

- En-tête : sur « Mes URL », « Mon compte », la connexion, l'inscription, l'invitation et les notifications, aucun onglet n'est plus souligné (« Domaines » l'était à tort), et le sélecteur de période, sans objet là, disparaît.
- Page « Mes URL » : « Mes domaines » (public ou privé, nombre d'URL, **suppression du domaine** avec toutes ses URL, après confirmation) et « Mes URL » (une liste plate : alertes Panne et Lenteur, pause, **suppression**). Les résultats s'affichent en notification.
- « Mon compte » > Alertes par mail : un bouton **Enregistrer les alertes** (actif seulement s'il y a un changement) et une notification quand c'est fait ; plus d'enregistrement à chaque case cochée. Les autres résultats de la page (pseudo, mot de passe) passent aussi en notification.
- Alertes par mail d'un compte : la case **Aussi tout ce qui est public** (éteinte par défaut) ajoute les domaines du site, ceux que d'autres comptes ont rendus publics et les groupes. Sans effet en mode privé. À l'activation, les incidents déjà en cours ne sont pas annoncés (nouvelles colonnes `users.alert_public` et `users.alert_public_since`, ajoutées toutes seules).
- Console du navigateur : l'avertissement « I18n `baseUrl` is required to generate valid SEO tag links » disparaît. `docker-compose.yml` transmet `NUXT_PUBLIC_I18N_BASE_URL` (la valeur de `PUBLIC_URL`) au service web : si vous l'avez modifié à la main, `git stash`, `git pull`, `git stash pop`.

## 2.0.5 (13 décembre 2026)

- En-tête d'un compte connecté : « Mes URL / Mon compte / Se déconnecter » devient un rond avec la première lettre du pseudo (ou de l'adresse) et un menu déroulant (clavier : flèches, Échap, Début et Fin). La cloche des notifications passe à gauche du compte. Le pseudo s'affiche à côté du rond sur grand écran.
- Pseudo : facultatif, demandé en choisissant son mot de passe à l'invitation et à l'inscription, modifiable dans « Mon compte » (2 à 30 caractères : lettres, chiffres, espaces et `. _ ' -`). Il n'est montré qu'à la personne. Nouvelle colonne `users.display_name`, ajoutée toute seule au démarrage.
- Après avoir choisi son mot de passe, ou s'être connecté sans page demandée, on arrive sur la liste des domaines (`/domaines` en mode Public) et non sur la page d'accueil.
- Liste des domaines : un troisième affichage, **Mes sites**, à côté de Domaines et Groupes, qui ne garde que les domaines des espaces dont on est propriétaire (`?affichage=mes`). Visible dès qu'un compte est connecté, même sans groupe.
- Ajout d'une URL dans « Mes URL » : une case **Chercher l'icône du site (favicon)**, cochée par défaut. La recherche est restreinte : aucune adresse interne (la page, ses redirections et l'image), et pas de proxy. Les icônes des URL d'un espace ne se saisissent toujours pas.
- API : `POST /api/auth/profile {display_name}` (compte connecté), `display_name` sur `POST /api/auth/invite/accept`, `fetch_icon` sur `POST /api/monitors` (URL d'espace).

## 2.0.4 (12 décembre 2026)

- Mails : l'authentification SMTP suit ce que le serveur annonce, PLAIN de préférence, sinon LOGIN. Les serveurs Exchange (OVH Email Pro `pro1.mail.ovh.net`, Microsoft 365) ne proposent que LOGIN et refusaient PLAIN avec « 504 5.7.4 Unrecognized authentication type ». LOGIN n'envoie le mot de passe que sur une connexion chiffrée. Un serveur qui ne propose ni l'un ni l'autre est nommé dans le message d'erreur, avec ce qu'il propose.
- Mails : chaque mail accepté par le serveur d'envoi (mail de test, confirmation d'abonnement, invitation…) est noté dans les journaux, au niveau Info, avec le destinataire et le serveur. Un mail de test réussi laissait jusqu'ici aucune trace.
- Aide de la page Envoi des mails et ADMIN.md : les serveurs OVH (`ssl0.ovh.net` port 465 pour MX Plan, `pro1.mail.ovh.net` port 587 pour Email Pro).

## 2.0.3 (12 décembre 2026)

- Paramètres > Données > Base de données : les trois colonnes des tables (nom, taille, lignes) ont des largeurs fixes et s'alignent à droite, et le nombre de partitions n'est plus affiché.

## 2.0.2 (12 décembre 2026)

- Mode Public : un `llms.txt` (`/llms.txt`), guide du site pour les assistants IA au format llmstxt.org : ce qu'est l'outil, les pages de documentation, du rapport et des domaines, le code source et les guides d'installation et d'administration. Il est en anglais, avec des liens absolus (il demande `PUBLIC_URL`), et n'existe qu'en mode Public, comme le `sitemap.xml`.
- Paramètres > Données > Base de données : la liste des tables tient sur trois colonnes (nom, taille, lignes), une ligne par table au lieu de deux. Sur téléphone, le nombre de lignes passe sous le nom.

## 2.0.1 (12 décembre 2026)

- Page Notifications (`/notifications`, lien « Voir toutes les notifications » de la cloche) : tous les incidents d'URL et de groupe, le nombre de non lues, un filtre par catégorie (toutes, pannes, lenteurs, groupes), « Tout marquer comme lu » et « Tout supprimer » sur la catégorie affichée, la suppression d'une seule notification, « Non lues seulement », et un affichage qui se déroule au fil du défilement (500 incidents par type au plus). L'état lu et supprimé est gardé dans le navigateur, partagé avec la cloche, qui ne montre plus ce qui a été supprimé.
- Installation : `install.sh` (Linux, macOS) et `install.ps1` (Windows PowerShell 5.1 et PowerShell 7) demandent le mode du site (Interne, Public ou Privé), l'adresse publique, et si l'on veut saisir soi-même l'adresse secrète et les mots de passe de l'administration et de la base. Ils créent le `.env` avec des secrets aléatoires de 32 caractères (`API_KEY`, `SECRETS_KEY`, `PASSWORD_PEPPER` et ce qui n'a pas été saisi), lisible par son seul propriétaire, démarrent les conteneurs et règlent le mode par l'API. Un `.env` existant n'est jamais écrasé : le script propose seulement de compléter `SECRETS_KEY` et `PASSWORD_PEPPER` s'ils sont vides. `--no-start` (`-NoStart`) crée le fichier sans rien démarrer. Copier `.env.example` reste possible (INSTALL.md décrit les deux façons).
- Mails : les variables `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM` et `MAIL_TZ` du `.env` ne servent plus, l'envoi se règle dans l'administration (Paramètres > Notifications > Envoi des mails). Au premier démarrage, l'API les copie une seule fois dans l'administration si rien n'y est enregistré, puis invite à les retirer du `.env`. Un mot de passe SMTP demande `SECRETS_KEY` pour être copié. « Revenir au .env » devient « Effacer les réglages » (avec confirmation). `PUBLIC_URL` reste dans le `.env`, et sert aux liens des mails quand l'adresse de l'interface est laissée vide dans l'administration.
- Inscription libre : une vraie page « S'inscrire » (`/inscription`) et deux liens dans l'en-tête, « Se connecter » et « S'inscrire », à la place d'un formulaire caché sous celui de connexion. Le lien n'apparaît que si l'inscription est ouverte, que les mails partent et que l'adresse de l'interface est connue ; sinon la page répond que l'inscription n'est pas ouverte. L'adresse est toujours confirmée par un lien reçu par mail. `/inscription` est aussi une adresse réservée.
- Adresse de l'administration : `ADMIN_PATH` ne peut plus valoir `compte`, `connexion`, `inscription`, `invitation`, `mes-urls` ou `notifications`, des pages du site. Un test vérifie désormais que chaque page est une adresse réservée.
- `docker-compose.yml` change (variables de mail) : si vous l'avez modifié à la main, `git stash`, `git pull`, `git stash pop`.

## 2.0.0 (12 décembre 2026)

Version majeure : les comptes, les droits par groupe de domaines, les espaces personnels et l'inscription libre changent le modèle de sécurité. **Rien ne change pour une installation existante tant que vous ne les activez pas** : sans `PASSWORD_PEPPER`, les comptes sont désactivés, le mode du site reste Public ou Interne, et l'inscription libre est éteinte.

- Mise à jour : la base se migre au démarrage (nouvelles tables et colonnes ; l'unicité du nom d'un domaine devient « par espace »). Faire un `pg_dump` avant, comme pour toute version. `docker-compose.yml` transmet `PASSWORD_PEPPER` à l'API : si vous l'avez modifié à la main, `git stash`, `git pull`, `git stash pop`. Nouvelles dépendances Go : `golang.org/x/crypto`, `golang.org/x/oauth2`, `coreos/go-oidc`.
- Pour activer les comptes : définir `PASSWORD_PEPPER` dans le `.env` (voir INSTALL.md), relancer l'API, puis Paramètres > Système et sécurité > Comptes.
- Comptes : Paramètres > Système et sécurité > Comptes et Groupes d'utilisateurs. Un compte par adresse mail, créé par l'administrateur, qui reçoit un lien d'invitation (7 jours, une seule utilisation) pour choisir son mot de passe. Pages `/connexion` et `/invitation`, session de 12 heures, essais de connexion limités par adresse IP, par compte et pour tout le site. Le mot de passe n'est jamais gardé : seule son empreinte (argon2id) l'est, avec le poivre `PASSWORD_PEPPER`. Sans cette variable, les comptes sont désactivés et rien ne change.
- Comptes : le groupe « Administrateurs » existe toujours, il est unique, et le dernier administrateur actif ne peut être ni supprimé ni retiré du groupe.
- Droits : un groupe d'utilisateurs reçoit des groupes de domaines avec un niveau, Lecture ou Gestion (modifier, mettre en pause, interroger, supprimer les URL de ces domaines). Un domaine sans groupe n'est visible que des administrateurs. Réglages, comptes, abonnés, connecteurs et journaux restent aux administrateurs.
- Mode Privé (Paramètres > Site public > Mode du site) : connexion obligatoire, rien n'est référencé, et chaque compte ne voit que son périmètre : liste des domaines, page d'un domaine ou d'une URL, mesures, statistiques, export, incidents, groupes, vue d'ensemble. L'adresse directe d'une URL d'une autre équipe répond « introuvable ». Le mode demande `PASSWORD_PEPPER`. Une installation existante ne change pas de mode.
- Le bouton « Se déconnecter » apparaît dans l'en-tête en mode Privé.
- Espaces personnels : chaque compte a son espace (page « Mes URL »), où il ajoute ses URL, les rend publiques ou privées (privées par défaut, par domaine) et invite d'autres personnes comme Utilisateur (lit) ou Admin (gère les URL et invite). Un domaine est propre à son espace. Un domaine privé n'est vu que de ses membres, en tous modes : un visiteur et un compte étranger ne le voient ni dans les listes ni par son adresse.
- URL d'espace : 10 URL, une mesure par minute au plus, GET ou HEAD, ni identifiant, ni en-tête, ni IP imposée, pas de recherche d'icône, jamais d'adresse interne (localhost, réseaux privés, métadonnées du cloud), vérifié à la connexion donc aussi après une redirection ou un changement de DNS, et sans passer par le proxy de sortie. Aucune alerte du site pour ces URL. 20 invitations par espace et par jour.
- Les liens « Connexion » et « Mes URL » apparaissent dans l'en-tête dès que les comptes sont activés.
- Inscription libre (Paramètres > Système et sécurité > Inscription et connexion, éteinte par défaut) : n'importe qui crée un compte par son adresse mail (lien de confirmation qui sert à choisir le mot de passe, limité par adresse IP et pour tout le site), ou se connecte avec **Google** ou **Microsoft** (comptes personnels : hotmail, outlook, live). L'identifiant et le secret du client se saisissent dans l'administration, le secret est chiffré avec `SECRETS_KEY`, et la page affiche l'adresse de retour à déclarer chez le fournisseur.
- Connexion par un fournisseur : flux « code d'autorisation » avec PKCE, état lié au navigateur par un cookie, `nonce`, jeton d'identité vérifié (signature, émetteur, destinataire, expiration). Un compte n'est créé ou lié que si le fournisseur garantit l'adresse : Google si elle est vérifiée, Microsoft pour un compte personnel seulement. Nouvelles dépendances : `coreos/go-oidc` et `golang.org/x/oauth2`.
- Limites des espaces réglables dans l'administration : URL par espace, fréquence minimale, invitations par jour.
- Alertes par mail d'un compte (« Mon compte »), un mail par passage regroupé par domaine : les pannes, lenteurs et retours à la normale des URL de ses espaces et des domaines des groupes ouverts à ses groupes d'utilisateurs (selon les cases Panne et Lenteur de chaque URL, nouvelles dans « Mes URL »), les certificats et les noms de domaine qui expirent, et les alertes des groupes de domaines ouverts à ses groupes. Chaque type se choisit dans « Mon compte », ainsi que la **langue des mails** (celle du site par défaut). Les incidents nés avant l'activation ne sont pas annoncés.
- Page « Mon compte » (`/compte`) : mot de passe, façons de se connecter, suppression du compte (son espace, ses URL, leurs mesures et ses abonnements aux alertes).
- CGU et page de confidentialité : comptes, espaces, URL publiques, connexion Google et Microsoft, cookies de session.
- Nouvelle dépendance : `golang.org/x/crypto` (argon2id). `docker-compose.yml` transmet `PASSWORD_PEPPER` à l'API : si vous l'avez modifié à la main, `git stash`, `git pull`, `git stash pop`.

## 1.10.1 (12 décembre 2026)

- Langues : la documentation, la page Rapport et les trois pages légales (CGU, confidentialité, mentions légales) existent en français et en anglais. L'allemand, l'espagnol et le portugais affichent la version anglaise avec une phrase qui le dit. Les pages légales gardent la version française comme référence. Les scripts de rapport et les noms de leurs fichiers restent en français, c'est le format que lit Power BI.
- Documentation : `POST /api/subscription/language`, `language` à l'abonnement et sur `PUT /api/settings/site`, et un chapitre sur les langues.
- Confidentialité : le cookie `lang` et la langue des mails d'un abonné sont indiqués.

## 1.10.0 (12 décembre 2026)

- Langues : l'interface existe en français, anglais, allemand, espagnol et portugais. La langue est dans l'adresse (`/fr/`, `/en/`, `/de/`, `/es/`, `/pt/`), avec un sélecteur dans l'en-tête et dans l'administration. Une adresse sans langue (`/` et les anciens liens) mène à la langue du navigateur, mémorisée dans un cookie, sinon à la langue par défaut du site. Les balises `lang`, `canonical` et `hreflang` et le plan du site suivent la langue.
- Langues : Paramètres > Site public > Langue règle la langue par défaut du site (interface, mails et alertes du système). L'administration garde son adresse secrète sans préfixe : sa langue suit le cookie, sinon la langue du site. `ADMIN_PATH` ne peut plus être un code de langue.
- Langues : l'administration est traduite en entier (menus, formulaires, 18 pages de paramètres, fenêtres, notifications).
- Langues : les mails d'alerte partent dans la langue de l'abonné, choisie sur la page où il s'abonne et modifiable sur la page « Mon abonnement ». Les alertes du système, les connecteurs et les tickets utilisent la langue du site. Dates, durées, décimales et pluriels suivent la langue.
- Langues : la cause d'une lenteur, enregistrée en français, est traduite à l'affichage et dans les mails.
- Langues : restent en français les messages de validation et d'erreur de l'API, les erreurs des connecteurs et les résultats des essais (proxy, SMTP).
- Langues : l'allemand, l'espagnol et le portugais sont écrits sans relecture par une personne dont c'est la langue.
- Icône d'un domaine : un site protégé par une page anti-robot (Imperva, Cloudflare, DataDome, HUMAN, Sucuri, Akamai) qui répond 200 avec cette page au lieu de la sienne est reconnu, et le message le dit au lieu de « Aucune icône trouvée sur ce site ».
- Icône d'un domaine : une adresse d'image saisie à la main se vérifie avec le bouton « Vérifier l'icône » (aperçu, ou la raison du refus) au lieu de relancer la recherche sur le site. `POST /api/favicon` accepte `icon_url`.
- Alertes par groupe : textes plus clairs (« Destinataires de toutes les alertes », « Alertes propres aux URL : alerte de panne cochée sur 4 URL sur 4, alerte de lenteur sur aucune »).

## 1.9.4.1 (12 décembre 2026)

- Correction : le bouton « Tester sans enregistrer » de l'ajout d'une URL répondait « requête invalide » depuis l'ajout des groupes à ce formulaire. Il n'envoie plus la liste des groupes, et `/api/probe` accepte et ignore `group_ids`.

## 1.9.4 (12 décembre 2026)

- Ajout d'une URL : le formulaire propose les groupes (sélecteur avec recherche, liste défilante et pastilles, fait pour des dizaines de groupes), et le domaine de l'URL les rejoint. `POST /api/monitors` accepte `group_ids` (400 si un groupe n'existe pas, sans rien créer).
- Page « Alertes par groupe » (Paramètres > Notifications), en lecture seule : les règles de chaque groupe en clair, les cases d'alerte des URL (avec un avertissement de double alerte), les connecteurs et les abonnés qui reçoivent, et ceux qui reçoivent tout. `GET /api/groups/alerts` (clé d'API).
- Groupes : le bouton « Alertes » de la liste (à côté de Renommer et Supprimer) ouvre une fenêtre de réglage des alertes de groupe, et la liste indique les alertes actives de chaque groupe.
- Groupes : alertes de groupe. Deux règles ET / OU par type d'alerte (panne, lenteur) : un domaine est touché quand une ou toutes ses URL le sont, le groupe quand un ou tous ses domaines le sont. L'état d'une URL se lit dans ses mesures, sans tenir compte de ses cases Panne et Lenteur. Un incident de groupe apparaît dans la page Incidents et dans la cloche, et il est annoncé par mail et par connecteur.
- Abonnés par mail : on peut suivre un groupe (administration > Notifications > Abonnés, page des liens des mails). Les connecteurs peuvent aussi suivre des groupes.
- Affichage par groupe : un sélecteur Domaines / Groupes à côté de la période montre la liste par groupe dans les quatre affichages, avec l'entrée « Sans groupe » (`?groupe=aucun` filtre les domaines sans groupe).
- API : `PUT /api/groups/{id}/alerts`, `GET /api/groups/overview`, `/api/groups/series` et `/api/groups/incidents`, et `alerts` dans `GET /api/groups`. `POST /api/subscriptions` accepte `group_id`.
- Correction de la documentation : le titre « Alerts » de ADMIN.md en anglais avait disparu.
- Proxy de sortie (Paramètres > Surveillance > Proxy) : adresse, identifiants chiffrés avec `SECRETS_KEY`, hôtes exclus, bouton « Tester le proxy ». Les mesures, le test d'une URL, la recherche d'icônes, l'annuaire des noms de domaine et les connecteurs en tiennent compte. Sans réglage, `HTTP_PROXY` et `HTTPS_PROXY` s'appliquent comme avant.
- Mesures par un proxy : la réponse du proxy à sa demande `CONNECT` est une phase de plus, « Proxy » (colonnes `proxy_ms` et `via_proxy`, aussi dans les cumuls, les statistiques et les exports, à la fin des colonnes). Trois affichages au choix, sans perte : détaillé, une seule phase Proxy (défaut) ou aucun (tout dans Connexion). Le seuil de connexion d'une URL compte la connexion et la réponse du proxy.
- Garde-fou « panne de mon réseau » : derrière un proxy, il teste le proxy au lieu d'adresses publiques.
- Journaux (Paramètres > Système > Journaux) : niveau (Aucun, Erreurs, Avertissements, Info, Debug détaillé), un fichier ou un par service (api, worker, web, bdd), rotation (taille et nombre de fichiers), espace libre minimum en pourcentage ou en Go, et archive zip pour le support avec une case « Anonymiser » (domaines, URL, adresses IP, serveurs DNS, adresses mail remplacés par des repères stables) et un aperçu. Les mots de passe, jetons et clés ne sont jamais écrits. Les réglages s'appliquent en 10 secondes, sans redémarrage. `docker-compose.yml` et le `Dockerfile` ajoutent `LOG_DIR` et un volume `logs`.
- Niveaux : une ligne par mesure et par appel de l'API passe de « info » à « debug » ; l'ancienne sortie des conteneurs en « info » ne les montre donc plus. Le serveur web envoie ses lignes à l'API, qui les écrit.
- Connecteurs Jira et ServiceNow : un ticket par incident d'URL ou de groupe, ouvert à l'ouverture et mis à jour (commentaire, puis fermeture) à la résolution, sans doublon à la reprise. « Tester » vérifie l'accès sans créer de ticket. Essayés contre de faux serveurs seulement.

## 1.9.2 (12 décembre 2026)

- Notifications : les résultats d'un bouton « Enregistrer » (réglages, identifiants, connecteurs, groupes, modification d'une URL…) ne s'écrivent plus à côté du bouton. Ils s'affichent dans les petites fenêtres en haut à droite que le site utilisait déjà pour les incidents : même apparence (titre, texte, barre de temps, pause au survol, croix), verte pour une confirmation, rouge pour une erreur. La cloche et l'administration partagent la même pile.
- URL ajoutée : une notification apparaît une fois en arrivant sur la liste, avec un lien vers la page de l'URL, à la place de la bannière. Recharger la page ne la répète pas.
- Groupes : « Tout sélectionner » dans chaque rectangle, et un domaine sélectionné reste affiché quand on change la recherche (chercher, sélectionner, chercher autre chose, sélectionner, puis une seule flèche). Les flèches préparent le groupe, et un bouton « Enregistrer les domaines » l'enregistre (avec « Annuler les modifications », un marqueur « non enregistré » et une confirmation avant de quitter la page).
- Un bouton grisé n'affiche plus le curseur d'attente (l'anneau de chargement) au survol.
- Ajout d'une URL : quand la recherche du favicon échoue parce que le site n'a pas répondu 200, la raison est indiquée (« Le site a répondu 403 (accès refusé, souvent un filtrage des robots). Aucune icône trouvée. »). Même chose quand l'adresse d'icône saisie répond autre chose que 200. `POST /api/favicon` renvoie un champ `reason`.

## 1.9.1 (11 décembre 2026)

- Graphique de latence : Minimum, Moyenne et Maximum ne sont plus désactivés en mode « Données brutes ». C'est l'un ou l'autre : choisir un de ces boutons quitte les données brutes (et ne garde que lui), choisir les données brutes les décoche.
- Page d'une URL : trois nouveaux indicateurs, qui se partagent les requêtes en parts de 100 % : Disponibilité, Indisponibilité et Maintenance (le site a répondu avec le mot de maintenance de l'URL, jusqu'ici comptée comme disponible). Les neuf indicateurs sont plus petits et tiennent sur une ligne. API : `/api/monitors/{id}/stats` ajoute `up_pct`, `down_pct`, `maintenance_pct` et `maintenance` ; `uptime_pct` est inchangé. La maintenance se lit dans les mesures brutes seulement.
- Barre de gauche : un anneau d'état sous la disponibilité montre d'un coup d'œil la part des URL en panne (rouge), lentes (ambre), en ligne (vert éteint) et sans données (gris). Le centre dit le nombre d'URL à surveiller, ou « OK ». Une panne parmi des centaines garde un arc visible. La barre a maintenant trois blocs titrés : État global, Disponibilité et Incidents (« Aucun incident en cours » quand il n'y en a pas).
- Page d'une URL : dans le tableau des erreurs, la colonne « Première fois » vient avant « Dernière fois ».

## 1.9.0 (11 décembre 2026)

- Groupes de domaines : un nouvel onglet « Groupes » dans l'administration. La liste de tous les groupes permet d'en créer, d'en renommer et d'en supprimer, et deux rectangles (chacun avec un champ de recherche) (« Domaines » et le groupe choisi) avec une flèche vers la droite et une vers la gauche versent des domaines dans le groupe ou les en retirent. Un domaine peut être dans plusieurs groupes. La liste des domaines a un sélecteur « Groupe » qui filtre les quatre affichages (`?groupe=`). API : `GET /api/groups` (libre), `POST /api/groups`, `PATCH /api/groups/{id}` (renommer), `PUT /api/groups/{id}/domains` et `DELETE /api/groups/{id}` (clé d'API).
- Le typecheck ne signale plus aucune erreur (4 anciennes corrigées), et le commentaire de `docker-compose.yml` renvoie à INSTALL.md.

## 1.8.9 (10 décembre 2026)

- Graphiques : le point de survol ne ralentit plus les grandes séries. Au-delà de 2 000 points, il n'est créé que sous la souris, au lieu d'un point invisible par mesure. Sur 30 jours de données brutes à une requête toutes les 10 s (259 000 points), chaque mouvement de souris bloquait la page environ deux fois plus longtemps qu'avant la 1.8.7 : c'est revenu au niveau d'avant.
- Page d'un domaine : l'infobulle du graphique affiche la date comme la page d'une URL (`07/12/2026 13:00:00`).
- Présentation (mode public) : nouvelle section « Administration », avec la capture des paramètres et ce que règle chaque thème. L'image de partage (`og.png`) reprend le nouveau titre.
- Documentation : le README est allégé et renvoie vers INSTALL.md (installation, réglages du `.env`, mise en ligne, mémoire de PostgreSQL) et vers un nouveau guide, ADMIN.md (paramètres, alertes, connecteurs, fiabilité, conservation des données, modes public et interne, clé d'API). La page Documentation du site décrit l'export par heure et par jour, la page Rapport, le bandeau du checker, le survol des graphiques et la limite des données brutes très denses, et liste les appels de l'API qui manquaient (conservation, pages gardées).
- Rapport : le script PowerShell fonctionne avec Windows PowerShell 5.1. Il collait les identifiants de tous les domaines dans une seule adresse (`/api/domains/id1 id2 id3`), qui répondait 404. PowerShell 7 n'était pas touché.
- Rapport : `config.ini` a une section `[filter]`. `domainIds` et `urlIds` limitent le rapport à certains domaines (toutes leurs URL) et à certaines URL, par leurs identifiants séparés par des virgules. Vides : tout est relevé. Le résumé JSON liste les identifiants qui ne correspondent à rien.
- Rapidité : la liste des domaines ne demande plus que les comptes de chaque tranche (`/api/domains/series?fields=counts`), au lieu de calculer les moyennes et les p95 de toutes les URL pour ne tracer que des barres. Sur 20 URL à une mesure par minute : 24 h passe de 91 à 30 ms, 7 jours de 331 à 69 ms, 30 jours de 2,2 s à 0,4 s, et la réponse est 4 fois plus légère. La réponse complète reste celle par défaut.
- Rapidité : le journal des mesures (`/api/monitors/{id}/checks`) n'écrit plus les bornes absentes dans sa requête SQL. Avec elles, PostgreSQL parcourait toutes les partitions journalières au lieu de celles de la période.
- Données brutes : 7 et 30 jours se chargent par fenêtres d'un jour, six à la fois, au lieu d'une page après l'autre. Le transfert de 259 000 mesures (30 jours à une requête toutes les 10 s) passe de 2,9 s à 1,0 s en local, avec les mêmes lignes, sans doublon.
- Rapport : les fichiers CSV ne portent plus la période dans leur nom ni dans une colonne : `disponibilite_2026-12-08.csv`, `mesures_2026-11.csv`. La date suffit (un jour est « hier », un mois est « le mois précédent »). Les anciens fichiers `*_hier_*` et `*_mois_precedent_*` d'un dossier de rapport ne sont plus mis à jour : supprimez-les ou déplacez-les.

## 1.8.8 (10 décembre 2026)

- Graphiques : le point de survol est plein, plus petit, et il n'y en a plus qu'un par mesure. Sur la latence par phase, il est gris et posé en haut de la pile, au temps total. Sur les courbes (minimum, maximum, p95, moyenne), il garde la couleur de sa courbe.

## 1.8.7 (10 décembre 2026)

- Graphiques : au survol, un point marque la mesure exacte sur chaque courbe (une par phase sur la latence par phase), avec la date et toutes les valeurs dans l'infobulle.

## 1.8.6 (9 décembre 2026)

- Nouvel onglet **Rapport** : comment récupérer par l'API les domaines, les URL, la disponibilité et les mesures, pourquoi faire des rapports, et une marche à suivre pour Power BI (import des fichiers, relations, premières mesures DAX, pages proposées).
- Deux scripts prêts à l'emploi, en **Python** et en **PowerShell**, à télécharger depuis la page. Une fonction `main` appelle `Get-Domains`, `Get-URLs` puis `Get-Monitors`. Ils affichent un résumé en JSON et écrivent des CSV (urls, disponibilité et mesures, pour `yesterday` et pour `last_month`). Leurs réglages sont dans un `config.ini` à côté du script, le même pour les deux (adresse du site, clé d'API, fuseau horaire, dossier, proxy d'entreprise avec authentification), avec la priorité « ligne de commande > config.ini > valeur par défaut ». Ils fonctionnent sans clé d'API, n'écrivent jamais la configuration privée des URL, et ne refont pas un mois déjà écrit (après le 9 du mois, ses premières mesures détaillées ne sont plus conservées).
- Les exemples de code de la page Documentation et de la page Rapport sont **colorés** (Python, PowerShell, shell, JSON, DAX, INI), avec « Copier » et « Télécharger ».
- Navigation du haut : les quatre onglets tiennent sur une ligne sur un téléphone.

## 1.8.4 (9 décembre 2026)

- Documentation : le sommaire des paramètres de l'administration est en capture (README fr et en, page de documentation), avec ce que permet chaque thème : surveillance, notifications, site public, données, système et sécurité. Les descriptions du tableau de bord et de la liste des URL suivent (bandeau du checker, cases Panne et Lenteur).
- Menu des paramètres : les résumés des pages Alertes, Base de données et Version et état décrivent ce qu'elles font aujourd'hui.
- Page de présentation : le titre parle de la dégradation des performances (« Les performances de votre site se dégradent ? Voyez à quelle étape. »).
- Page d'une URL : la légende du graphique reste à droite, avec le « ? » d'aide tout à droite, au bord du graphique. La fenêtre d'aide présente les cinq phases en liste numérotée (DNS, Connexion, TLS, TTFB, Download), avec pour chacune ce qui s'y passe et où chercher quand elle est lente.

## 1.8.3 (9 décembre 2026)

Attention à la mise à jour : `POSTGRES_PASSWORD` devient obligatoire dans `.env`. Docker Compose refuse de démarrer sans lui, avec un message qui le dit. Une base créée avec l'ancien mot de passe par défaut continue de fonctionner : ajoutez `POSTGRES_PASSWORD=monitoring` à `.env`, rien d'autre ne change. Le guide INSTALL.md explique comment en choisir un meilleur ensuite.

- Page d'une URL : un petit « ? » à côté de la légende ouvre une fenêtre qui explique le graphique : les cinq phases, minimum, moyenne et maximum, p95 et moyenne tronquée, données brutes, filtre par code, légende, seuil, zoom vertical, barre d'historique et lecture au-delà des mesures brutes.
- Export : `precision=hour` ou `precision=day` renvoie les résumés par heure ou par jour (requêtes, réussies, dépassements, moyennes par phase, p95, moyenne tronquée, minimum, maximum, taille), qui remontent bien après les mesures brutes. Un mois entier se relève donc à tout moment (`range=last_month&precision=day`), et pas seulement jusqu'au 9. Le bouton d'export de la page d'une URL propose 7 jours et 30 jours par heure, le mois précédent et 12 mois par jour.
- Bandeau quand le service de mesure ne répond plus ou que son réseau est interrompu, en haut du site (pour tous les visiteurs, les chiffres n'étant plus à jour) et du tableau de bord de l'administration. `GET /api/overview` porte le champ `checker`.

## 1.8.2 (9 décembre 2026)

Fiabilité de la surveillance :

- Garde-fou « panne de mon réseau » : quand une mesure échoue, le checker vérifie qu'il atteint encore Internet (TCP vers 1.1.1.1, 8.8.8.8 et 9.9.9.9, ou vos adresses). Sinon, la mesure est ignorée : ni incident ni alerte, un trou dans le graphique au lieu d'une bande rouge sur tous les sites. Il ne s'active que si ces adresses ont déjà répondu, donc une installation sans accès à Internet garde toutes ses alertes. Une interruption de plus de 2 minutes est annoncée (mail et connecteurs), puis le retour du réseau avec sa durée.
- Battement du checker : il écrit un battement toutes les 15 secondes. Sans nouvelle depuis 3 minutes, l'API prévient par mail (adresses réglées dans Paramètres > Notifications > Alertes) et par les connecteurs qui suivent tous les domaines, puis à nouveau quand il reprend. L'état et le dernier battement s'affichent dans Paramètres > Système > Version et état, et dans `GET /api/admin/system`.
- Expiration des noms de domaine : la date de fin est lue une fois par jour dans l'annuaire du registre (RDAP), seuils orange et rouge réglables (30 et 7 jours), une alerte par seuil, par mail et vers les connecteurs. Elle s'affiche sur la page du domaine (`domain_expiry`). Certaines extensions ne publient pas la date. L'alerte se coupe, et plus rien n'est interrogé.

Autres changements :

- Pages gardées : lisibles par tous, en mode public comme en mode interne (démonstration), et gardées aussi pour les requêtes réussies des URL dont la case « Garder la page de chaque requête » est cochée, quel que soit le mode. Cette case reste le moyen d'exclure une URL dont la réponse contient des données privées.
- Paramètres > Données > Base de données : la taille et le nombre de lignes de chaque table (`GET /api/admin/tables`), les mesures brutes comptées en une seule ligne avec leurs partitions.
- Correction : la taille des cumuls d'une heure et d'un jour s'affichait à zéro dans la page de conservation.
- Captures du README refaites avec des données de démonstration.

## 1.8.0 (9 décembre 2026)

Mise à jour : la table des mesures est convertie en table partitionnée par jour au premier démarrage. C'est automatique, en une transaction (en cas d'échec, rien ne change), et les nouvelles mesures attendent la fin de la copie. Faites une sauvegarde avant et prévoyez de la place libre pour le double de la table des mesures. Voir INSTALL.md.

Alertes :

- Connecteurs d'alerte : webhook JSON (signature HMAC facultative), Slack, Discord, Teams (Workflows), Telegram et ntfy, en plus du mail. Paramètres > Notifications > Connecteurs, avec un bouton « Tester », un filtre par domaine et une configuration chiffrée avec `SECRETS_KEY`.
- Envoi des mails réglable dans l'interface (Paramètres > Notifications > Envoi des mails) : serveur, port, identifiant, mot de passe chiffré, expéditeur, test. Le `.env` sert de repli tant que rien n'est enregistré. Plus de redémarrage nécessaire.
- Lenteurs : une case « Lenteur » par URL, à côté de « Panne », dans la liste des URL et le formulaire. Une URL qui alerte sur les lenteurs envoie « Lenteur » puis « Temps de réponse normal », par mail et par connecteur.
- Temps habituel : sans seuil Total réglé, une URL est comparée à son propre temps habituel (médiane et écart des 7 derniers jours, recalculés chaque heure, 24 h d'apprentissage). Réglage de la sensibilité dans Paramètres > Notifications > Alertes.
- Certificats : une alerte quand un certificat passe sous le seuil orange (30 jours par défaut), une autre sous le seuil rouge (7 jours), une fois par certificat. Les mêmes seuils colorent la date dans l'interface. Un message regroupé par domaine.
- Liste des URL : colonnes Panne et Lenteur avec une case par URL et une case « tout cocher » en tête de chaque colonne. `POST /api/monitors/alerts` pour le faire par l'API.

Surveillance :

- Maintenance : un champ « Maintenance » dans « Réponse attendue ». Si la réponse contient ce mot, quel que soit le code, il n'y a ni incident ni alerte, la page est gardée et un badge s'affiche. Le mot est masqué aux visiteurs du site public.
- DNS de secours : jusqu'à deux serveurs de secours en plus du principal (Paramètres > Résolution DNS, ou une liste dans `DNS_SERVER`). Ils ne servent que si le principal échoue ou reste muet 3 secondes, jamais pour un nom qui n'existe pas. Le temps perdu compte dans la phase DNS et le serveur qui a répondu est noté.
- Pages gardées : la réponse reçue est gardée pour une requête en échec (en public comme en interne) et, pour une URL qui le demande, pour chaque requête réussie en mode interne. Bouton « Page » dans le tableau des requêtes. Durée des succès réglable.
- Tableau des requêtes : colonne « Adresse IP » en deuxième position, avec le changement d'IP marqué.

Conservation des mesures :

- Trois niveaux de précision, réglables dans Paramètres > Données > Base de données : mesures brutes 40 jours (de quoi relever le mois précédent), résumés par heure 6 mois, résumés par jour sans limite. Chaque résumé garde le nombre de requêtes, les moyennes par phase, le minimum, le maximum et le p95, calculés depuis les mesures brutes. Au-delà des mesures brutes, graphiques et statistiques se lisent dans les résumés, sans médiane ni p99.
- Les mesures brutes sont rangées par jour (partitions PostgreSQL) : une lecture 24 h ne touche que 2 jours, et la purge supprime des jours entiers d'un coup. Le réglage `-retention` du checker disparaît.
- API : `range=last_month` (mois civil précédent, selon `tz`) et durées jusqu'à 365 jours. `GET/PUT/DELETE /api/settings/retention`.
- Page d'une URL : le mode « Données brutes » est disponible en 7 j et en 30 j.

## 1.7.1 (7 décembre 2026)

- Dépôt GitHub renommé : `Tybbow/http-monitoring` devient `Tybbow/ntwrkperf`. Les anciennes adresses redirigent vers la nouvelle. Les liens du site (présentation, À propos, pages légales, notes de version de l'administration) et les commandes d'installation des README suivent.
- Nouveau guide d'installation `INSTALL.md`, en français et en anglais : un fichier `.env` généré en une commande avec des valeurs aléatoires, le démarrage, la première URL, la mise en ligne avec nginx (certificat Let's Encrypt avec certbot ou certificat de l'organisme), les alertes par mail, la mise à jour et la sauvegarde. Les README y renvoient.

## 1.7.0 (6 décembre 2026)

Licence : le code de ntwrkperf passe de MIT à GNU AGPL 3.0. Utiliser, installer, modifier et redistribuer restent permis. Une version modifiée, distribuée ou proposée comme service en ligne, doit publier son code source sous la même licence. Les versions publiées jusqu'à la 1.6.3 incluse restent sous licence MIT. Le nom « ntwrkperf » et le logo ne font pas partie de la licence. Le pied de page, les CGU, les mentions légales, À propos, la présentation et les README suivent.

Sécurité (audit du code et de la configuration) :

- Identifiants de connexion de type « en-tête » : ils ne suivent plus une redirection vers un autre site. Un site surveillé (ou une redirection ouverte chez lui) pouvait jusqu'ici faire envoyer la valeur à un tiers. Basic et Bearer étaient déjà protégés par Go.
- Limite d'essais du mot de passe de l'administration : l'adresse du visiteur ne se lit plus dans la première valeur de `X-Forwarded-For`, que le visiteur choisit lui-même. L'en-tête n'est cru que s'il vient d'un serveur placé devant (adresse locale ou privée), et seule sa dernière valeur compte.
- Messages d'erreur publics (dernière erreur, incidents, mails) : ils ne recopient plus les valeurs des vérifications réservées à l'administration (texte interdit, expression régulière, valeur d'en-tête attendue).
- Identifiants publics : le nom du fichier exporté et les messages « déjà surveillée » / « déjà une page d'accueil » montraient le numéro interne de la base ; ils montrent l'identifiant à 10 caractères.
- Export CSV (API et bouton de l'interface) : un texte qui commence comme une formule de tableur (`=`, `+`, `-`, `@`) est préfixé d'une apostrophe.
- Export : deux à la fois au plus (sinon 429), pour qu'une suite d'exports de 90 jours n'occupe pas toutes les connexions à la base.
- `max_body_bytes` plafonné à 100 Mo : avec des vérifications du corps, la réponse est lue en mémoire jusqu'à cette taille.
- En-tête `Content-Security-Policy` minimal sur toutes les pages : aucun cadre, aucun plugin, ni `<base>` ni formulaire vers un autre site.

## 1.6.3 (6 décembre 2026)

- Page d'une URL : le bouton « Tous » du filtre par code HTTP reste à une place fixe quand on choisit une classe (2xx à 5xx) : les codes précis s'ajoutent à sa droite, et la légende reste à droite de la même ligne.
- Pied de page : « Fait avec ♥ par Tybbow » mène à https://www.tybbow.com (et non plus au profil GitHub), en mode interne comme en mode public.

## 1.6.2 (6 décembre 2026)

- Pied de page : simple en mode interne (une ligne), complet en mode public. Le pied de page complet reprend le logo et une description du site, puis trois colonnes : « Explorer » (Liste, Grille, Ruche, Favicons), « Ressources » (incidents, documentation, alertes par mail, à propos, code source) et « Légal ».
- Pages légales, obligatoires pour un site public en France : « Mentions légales » (éditeur, directeur de la publication, hébergeur), « Confidentialité » (données traitées, durées, cookies, droits RGPD) et « CGU ». Les informations de l'éditeur sont dans `web/app/utils/legal.ts` : remplacez-les par les vôtres si vous installez ntwrkperf pour votre propre site public. Ces textes sont un point de départ, à faire relire pour votre situation.
- Textes du site : description du pied de page reformulée, ligne de droits sans le nom de l'éditeur, et plus aucun point-virgule dans les textes affichés (documentation, pages légales, aides, administration). L'objet des mails d'alerte devient « Panne : a.fr - rétabli : b.fr ».

## 1.6.1 (6 décembre 2026)

À lire avant de mettre à jour : les identifiants de l'API (`id`, `domain_id`, `monitor_id`, `credential_id`…) ne sont plus des nombres mais des textes de 10 caractères (`JQnOb8zykC`). Les anciennes adresses (`/monitors/12`) et les scripts qui utilisent des nombres répondent 404 : relisez les identifiants avec `GET /api/monitors` ou `GET /api/domains`. Les données ne changent pas.

- Identifiants opaques, comme sur YouTube : on ne peut plus deviner ni énumérer ceux des autres URL (`/api/monitors/1`, `/2`, `/3`…). L'identifiant est calculé depuis le numéro interne avec une clé tirée au hasard au premier démarrage et rangée dans la base (`app_settings`) : aucune migration, la clé suit les sauvegardes, le checker et l'API partagent la même (les liens des mails mènent aux bonnes pages). Mettre cette clé à la poubelle changerait tous les identifiants affichés, jamais les données.
- Graphique de la page d'une URL : filtre par code HTTP, entre les réglages du graphique et la légende. Les boutons suivent les codes réellement reçus sur la période : « Tous », puis les classes (2xx à 5xx, « Sans réponse »), puis, une classe choisie, ses codes précis (403, 404…). Fonctionne en moyennes comme en données brutes. Les requêtes écartées par le filtre tombent à 0 sur la courbe, au lieu de relier leurs voisines : un trou de 20 minutes reste un trou. `GET /api/monitors/{id}/codes` (codes reçus et nombre) et `status=2xx,404` sur `GET /api/monitors/{id}/series`.
- « Tester sans enregistrer » : le résultat est un tableau (mesure, puis réponse) au lieu d'une liste, avec en plus le protocole, le titre de la page et tous les en-têtes HTTP de la réponse. Réservé à l'administration, rien n'est enregistré.
- Modification d'une URL : le message « Modifications enregistrées. » s'affiche sous le bouton Enregistrer, et non plus tout en haut de la page où on ne le voyait pas.
- Paramètres refaits : un sommaire par thème (Surveillance, Notifications, Site public, Données, Système et sécurité), le menu de tous les thèmes à gauche et, à droite de chaque page, l'aide de chaque option. « Alertes par mail » n'est plus dans le menu du haut : l'envoi des mails et les abonnés sont dans Paramètres > Notifications (l'ancienne adresse redirige). Les réglages venus du `.env` (SMTP, `PUBLIC_URL`, clés) sont affichés en lecture seule, sans jamais montrer un secret.
- Valeurs par défaut des URL (Paramètres > Surveillance) : fréquence, délai, redirections, en-têtes de navigateur et alertes préremplissent l'ajout d'une URL, et servent à l'API quand un champ est absent. `GET/PUT/DELETE /api/settings/defaults`.
- Serveur DNS modifiable dans Paramètres, sans redémarrage : il l'emporte sur `DNS_SERVER`, que « Revenir au .env » rétablit. `GET/PUT /api/settings/dns`. Le checker relit le réglage toutes les dix secondes.
- Nouvelles pages d'information : base de données (taille, mesures, conservation), accès à l'administration, clés (présence de `API_KEY` et `SECRETS_KEY`), version et état du checker. `GET /api/admin/system`.
- Page d'une URL, « Adresse IP » : l'origine de l'adresse est exacte. « résolue par le DNS » seulement si le DNS a été interrogé ; « imposée, sans DNS » avec une IP à contacter ; « sans résolution DNS » quand l'adresse est écrite dans l'URL.
- Une même URL peut être surveillée sur plusieurs IP : le refus des doublons (409) tient maintenant compte de l'IP imposée et de la version IP. Sans nom saisi, le nom de l'URL reprend l'IP imposée (`https://exemple.fr/ (192.0.2.10)`) et la suit si elle change ; un nom saisi à la main n'est jamais modifié.
- Formulaire d'une URL : « Requête » toujours affichée, puis trois panneaux repliés (« Connexion », « Réponse attendue », « Alertes ») au lieu d'un seul bloc « Réglages avancés ». Chaque panneau résume ce qui s'appliquera, et s'ouvre seul si un de ses champs est refusé.

## 1.6.0 (6 décembre 2026)

À lire avant de mettre à jour : le code attendu (`expected_status`) devient un texte dans l'API (`"200,204"`, `"2xx"`, `"200-299"`, vide pour tout 2xx ou 3xx) ; un nombre est encore accepté en entrée, mais la réponse renvoie du texte. Nouvelle variable facultative `SECRETS_KEY` (voir plus bas).

- Fréquence libre : un champ en secondes (5 au minimum, un jour au plus) à la place de la liste de choix.
- « Interroger maintenant » (page de modification d'une URL, `POST /api/monitors/{id}/poll`) : mesure tout de suite, enregistre la mesure comme une mesure normale, une fois toutes les 10 secondes au plus par URL.
- IP à contacter, version IP : la connexion part vers l'adresse imposée (comme `curl --resolve`) ; l'URL garde son nom pour l'en-tête `Host` et le certificat. Seul l'hôte de l'URL est redirigé (une redirection vers un autre site se résout normalement) et le proxy du système est ignoré. IPv4 ou IPv6 peuvent aussi être imposés sans fixer d'adresse.
- En-têtes : éditeur dans le formulaire (ajouter, modifier, retirer). Les en-têtes d'un navigateur envoyés par défaut se désactivent ; un en-tête saisi remplace celui du même nom ; `Host` change l'en-tête `Host`.
- Corps de requête pour `POST`, `PUT`, `PATCH` (méthodes `HEAD`, `PUT` et `PATCH` ajoutées) : JSON (vérifié à l'enregistrement), formulaire ou texte brut, avec le `Content-Type` correspondant.
- Identifiants (Paramètres) : Basic, Bearer ou en-tête personnalisé, créés une fois et choisis dans chaque URL. Valeur chiffrée dans la base (AES-256-GCM, clé `SECRETS_KEY` du `.env`), jamais renvoyée par l'API ; modifier un identifiant relance les URL qui l'utilisent ; en supprimer un encore utilisé est refusé. Sans `SECRETS_KEY` valide, la requête d'une URL qui en dépend ne part pas (l'erreur le dit) plutôt que de partir sans authentification.
- Certificat : case « Ignorer les erreurs de certificat » (serveur interne en certificat auto-signé).
- Vérifications de la réponse : codes attendus en liste, classe ou plage, texte absent, expression régulière, conditions JSON (`$.status == "ok"`, `$.db.latency < 200`, `$.items[0].up == true`) et en-têtes de réponse attendus. Les messages d'erreur ne citent jamais la valeur reçue (ils s'affichent sur les pages publiques).
- Le site public ne reçoit plus que le nom, l'adresse, la méthode, la fréquence et les vérifications simples d'une URL : en-têtes, corps, IP imposée, identifiant et vérifications avancées restent dans l'administration.

## 1.5.0 (3 décembre 2026)

À lire avant de mettre à jour : `API_KEY`, `ADMIN_PATH` et `ADMIN_PASSWORD` sont obligatoires dans le `.env` et vides dans `.env.example` (Docker Compose refuse de démarrer tant que vous n'avez pas choisi des valeurs ; `API_KEY=changez-moi` n'est plus un exemple utilisable, la clé protégeant désormais les écritures), l'API n'écoute plus que sur la machine par défaut (`API_HOST`), et les scripts qui écrivent par le port de l'interface (ajouter, modifier, supprimer une URL…) doivent envoyer la clé d'API dans l'en-tête `X-API-Key`.

- Espace d'administration, à une adresse secrète (`ADMIN_PATH`) et protégé par un mot de passe (`ADMIN_PASSWORD`, 12 caractères au moins). Tableau de bord (domaines, URL actives ou en pause, requêtes sur 24 h, incidents, abonnés, taille de la base), gestion des URL (ajouter, modifier, mettre en pause, supprimer, avec recherche et filtre par état), alertes par mail (l'ancienne page Paramètres : état de l'envoi, mail de test, abonnés) et Paramètres du site. Les textes et menus de l'administration sont réunis dans un seul fichier (`web/app/utils/adminLabels.ts`).
- Sécurité de l'administration : adresse inconnue = 404 ; cookie de session signé, `HttpOnly`, `SameSite=Strict`, limité à l'espace d'administration, valable 8 heures et révoqué à la déconnexion ; cinq mots de passe faux par adresse et par quart d'heure (trente pour tout le site) puis blocage ; écritures acceptées seulement depuis les pages du site (contrôle `Origin`) ; changer le mot de passe ou la clé d'API ferme toutes les sessions. L'adresse secrète n'est dans aucune page publique ni dans `robots.txt`.
- Pages publiques en lecture seule : plus aucun bouton pour ajouter, modifier, mettre en pause ou supprimer une URL ; la section « Configuration » de la page d'une URL reste affichée. La page Paramètres (roue crantée) et la page d'ajout disparaissent du site public.
- API : les écritures et les lectures privées (abonnés, configuration du mail, statistiques de l'administration) demandent la clé d'API (`X-API-Key`) ; les en-têtes et le corps des requêtes des URL ne sont renvoyés qu'avec elle ; la lecture des données publiques reste libre ; l'abonnement aux alertes reste ouvert. Nouveaux appels : `GET /api/site`, `GET /api/admin/stats`, `PUT /api/settings/site`. Essais de clé limités (10 par quart d'heure et par adresse).
- Mode du site, réglé dans les Paramètres de l'administration : **Interne** (par défaut) garde la liste des domaines à l'accueil ; **Public** affiche une page de présentation à l'accueil (la liste passe à `/domaines`).
- Page de présentation : la mesure par phase démontrée avec le vrai composant du produit (requête normale, lente ou bloquée), uptime et downtime, trois vues en captures réelles, alertes par mail avec de vrais exemples de mails, section « Entreprise / PME : outil en interne », questions fréquentes.
- Référencement : titre, description, Open Graph et carte Twitter avec image de partage, adresse canonique, données structurées (site, application, questions fréquentes), `robots.txt` et `sitemap.xml` (mode public ; en mode interne, `robots.txt` interdit l'indexation). L'adresse du site vient de `PUBLIC_URL`.
- En-têtes de sécurité sur toutes les réponses (`X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy`). `WEB_HOST` et `API_HOST` choisissent l'adresse d'écoute de l'interface et de l'API (voir « Mettre en ligne » dans le README).
- Correction : le graphique en mode « Moyenne » ne laisse plus de trou quand toutes les requêtes d'une tranche sont en échec. Les requêtes en échec dont une durée a été mesurée (réponse 503 ou 403, délai dépassé pendant le DNS…) comptent dans les moyennes, minimum, maximum, p95 et moyenne tronquée des graphiques, comme en mode « données brutes ». Les indicateurs chiffrés (moyennes, p95…) ne portent toujours que sur les requêtes réussies.
- Référencement des pages publiques : la liste des domaines et la page d'un domaine sont rendues sur le serveur (titre, titre principal, texte et liens dans le HTML), avec titre, description, adresse canonique sans les paramètres d'affichage et aperçu de partage. La documentation et les incidents ont aussi leurs balises. Le `sitemap.xml` (mode public) liste la page de chaque domaine, pas celles des URL.
- Texte utile pour les moteurs de recherche : la page de chaque domaine se termine par un résumé rédigé à partir de ses mesures (URL surveillées, état actuel, disponibilité et p95 sur 24 h, certificat, incidents) ; la liste des domaines explique comment la lire ; nouvelle page « À propos » (mesures, données, auteur, contact par les tickets GitHub), liée depuis les pieds de page et listée dans le sitemap.
- Ruche : la disponibilité sur 24 h est écrite sous les lettres de chaque alvéole (à partir de 48 px de large). L'infobulle de la ruche et des favicons montre aussi l'historique de la période, sous le certificat, comme en liste.
- Le texte d'aide sous la liste des domaines s'adapte à la vue affichée : « Comprendre la liste des domaines », « la grille », « la ruche », « le mur de favicons ».
- Page d'accueil d'un domaine : une case « Page d'accueil du domaine » dans le formulaire d'une URL (champ `is_home` de l'API) désigne la page dont la disponibilité représente celle du site, au lieu de deviner par le chemin `/`. Une seule par domaine : un second accueil est refusé (409) en nommant le premier. Au passage à cette version, les pages nommées « Accueil » sont reprises (puis, à défaut, la page à la racine du site) ; la liste d'administration les marque d'une étiquette « accueil ».
- README : exemple nginx pour la mise en ligne (compression, en-têtes `X-Forwarded-*` dont dépendent le cookie sécurisé et la limite d'essais).
- L'application s'appelle ntwrkperf : logo, titres des pages et expéditeur par défaut des mails.
- Documentation et README (français et anglais) : administration, modes, clé d'API, mise en ligne derrière HTTPS.

## 1.4.1 (30 novembre 2026)

- Liste des domaines : par défaut, les domaines en panne, puis lents, puis sans données passent en tête, comme dans la grille et la ruche ; une panne ne se perd plus en page 4. Le tri par nom reste disponible sur l'en-tête « Domaine ». Dans la barre de gauche, « en panne » et « lentes » mènent à cette liste.
- URL en échec avant l'ouverture de l'incident : la page de l'URL, la fenêtre « En panne » et la page Incidents disent « Pas encore d'incident : 1 échec de suite sur 3 ». L'API renvoie `fail_streak` pour chaque URL.
- Cause d'une panne écrite en clair (page de l'URL, page du domaine, fenêtre « En panne », Incidents) : l'étape où la requête s'est arrêtée, ou le sens du code reçu quand toutes les phases ont abouti (« Réponse 403 : le serveur refuse l'accès, souvent un filtrage des robots »).
- Barres d'historique « tout va bien » en vert plus sombre : le rouge et l'ambre ressortent. La ruche garde son vert vif.
- Ajouter une URL : méthode, délai, réponse attendue et alertes passent dans « Réglages avancés », replié, dont le résumé donne les valeurs qui s'appliqueront. L'adresse est vérifiée à la sortie du champ, avec le message sous le champ.
- Polices hébergées avec l'application : plus aucun appel à Google Fonts (utile sur un réseau sans Internet).
- Documentation sur téléphone : la page ne défile plus de côté (le bloc `.env` de la section mails n'avait pas le style des autres blocs de code). Paragraphes plus étroits, encadré sans barre latérale.
- Ruche sur téléphone : alvéoles de 40 px au moins (initiales lisibles) ; la ruche défile de côté si besoin.
- Page d'une URL : un peu plus d'espace entre le titre « Latence par phase » et ses boutons.
- README (français et anglais) : captures refaites (liste, ruche, favicons, page d'un domaine, page d'une URL), section « Alertes par mail » (mise en route avec OVH), `shm_size` corrigé à `1024mb`.
- Accessibilité : chiffre de la cloche noir sur rouge (contraste 7:1 au lieu de 3:1), bleu de la phase DNS éclairci (3:1 sur le noir), texte d'aide du champ Icône à 13 px, titre « État global » qui ne précède plus le titre de la page.

## 1.4.0 (29 novembre 2026)

- Alertes de panne par mail. Un mail part à l'ouverture d'une panne, puis à son retour ; les lenteurs n'envoient rien. Un seul mail par abonné et par passage (toutes les 30 s), regroupé par domaine. Pour chaque URL : début de la panne, cause, étape où la requête s'est arrêtée (« bloqué à l'étape TLS »), durée de chaque phase et lien vers la page. Quand au moins 5 domaines et la moitié des domaines suivis tombent ensemble, le mail annonce une panne générale probable côté surveillance.
- Abonnement depuis la page d'un domaine (« Recevoir les pannes de ce domaine par mail ») ou, pour tous les domaines, depuis la page Paramètres. Confirmation obligatoire par un lien envoyé par mail ; chaque mail contient un lien pour arrêter les alertes d'un domaine ou toutes (page `/abonnement`, qui n'agit qu'au clic).
- Roue crantée à côté de la cloche : nouvelle page Paramètres (état de l'envoi, mail de test, liste des abonnés).
- Serveur d'envoi réglé dans le `.env` (`SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `SMTP_FROM`, `PUBLIC_URL`, `MAIL_TZ`), jamais dans l'interface. Port 465 (SSL) ou 587 (STARTTLS) ; le mot de passe ne part jamais en clair. Un serveur injoignable retarde les mails sans les perdre.
- API : `POST /api/subscriptions`, `GET /api/subscription`, `POST /api/subscription/confirm`, `POST /api/subscription/unsubscribe`, `GET /api/subscribers`, `DELETE /api/subscribers/{id}`, `GET /api/settings/mail`, `POST /api/settings/mail/test`.
- Page d'un domaine : l'icône du site à côté du titre.
- Vue Grille : l'icône du site passe en haut à droite de la carte, en plus grand (32 px).
- Correction : pour une URL qui redirige, l'attente de la réponse de redirection n'était comptée dans aucune phase. La somme des phases restait sous le temps total (jusqu'à 200 ms d'écart), et le « Minimum » passait au-dessus de la moyenne empilée. TTFB et Download additionnent désormais tous les sauts, comme DNS, connexion et TLS. Les mesures enregistrées avant cette version sur des URL qui redirigent gardent l'écart.
- Suppression des canaux de notification jamais utilisés (tables `notification_channels` et `monitor_channels`, API `/api/channels`, champ `channel_ids` des réglages d'alerte).

## 1.3.2 (29 novembre 2026)

- Vues Liste et Grille : l'icône du site s'affiche entre la pastille d'état et le nom du domaine (un emplacement vide garde les noms alignés quand un domaine n'a pas d'icône).
- Vue Favicons : le survol d'une icône affiche la même infobulle que la ruche (disponibilité, URL en ligne, en panne, lentes, p95, certificat), au lieu du seul nom.
- Page d'une URL : la fréquence et le délai maximum du polling sont modifiables dans la configuration (« Modifier »). La configuration affiche « Poll : toutes les 300 s, prochain dans… » (sans l'heure) puis « Timeout ».
- Page d'une URL : la ligne « Redirections » n'est plus affichée dans la configuration (l'option reste modifiable) ; l'icône du domaine passe à côté du nom, en tête de page.
- Page d'une URL : le graphique retrouve le même bord gauche que les boutons (la classe `.wrap` du graphique reprenait les 40 px de marge latérale de la page).
- Page d'une URL : la case « Suivre les redirections » est modifiable dans la configuration (« Modifier »).
- Ajouter une URL : « Suivre les redirections » est décochée par défaut, une redirection inattendue (page de connexion…) se voit au lieu d'être suivie. Par l'API, une URL ajoutée sans le champ `follow_redirects` les suit toujours.

## 1.3.1 (29 novembre 2026)

- Favicons : la recherche d'icônes envoie les mêmes en-têtes de navigateur que les requêtes de surveillance, pour la page comme pour les images (pagesjaunes.fr refusait son icône en 403 sans eux). La saisie à la main d'une adresse d'icône les utilise aussi.
- Favicons : les cookies sont gardés le temps d'une recherche, ce qui sort des redirections en boucle que certains sites font tant que leur cookie n'est pas renvoyé.
- Vue « Favicons » : contour vert autour des domaines en ligne, comme dans la ruche (la lueur reste réservée aux pannes et lenteurs), et légende complétée.

## 1.3.0 (29 novembre 2026)

- Page Domaines : nouvel affichage « Favicons » (`?vue=favicons`, à côté de Liste, Grille et Ruche). Un grand rectangle où chaque domaine est représenté par l'icône de son site, sur une tuile claire estompée tant que tout va bien. Contour rouge (panne) ou jaune (lenteur) seulement en cas de problème, domaine en pause grisé, domaines en difficulté en haut à gauche. Le nom apparaît au survol. Sans icône, la tuile affiche les deux premières lettres.
- Icône du domaine : le favicon est cherché sur le site dès l'ajout d'une URL (balises de la page d'accueil, manifeste de l'application web, `/favicon.ico`, `/apple-touch-icon.png`, domaine parent pour un sous-domaine), avec le même serveur DNS que les requêtes. Parmi les images trouvées, la plus nette est gardée (SVG d'abord ; sinon la plus petite d'au moins 128 px). Le contenu est vérifié (une page HTML renvoyée à la place du favicon est écartée) et l'image est servie par `GET /api/domains/{id}/icon`.
- Champ « Icône du domaine » à l'ajout d'une URL et dans sa modification. Dans le formulaire d'ajout, le favicon est cherché dès que l'URL est saisie (une roue crantée tourne pendant la recherche, le champ reste vide si rien n'est trouvé) ; le bouton « Fetch favicon » relance la recherche (`POST /api/favicon`, sans rien enregistrer). On peut aussi donner soi-même l'adresse d'une image (PNG, ICO, SVG, GIF, JPEG ou WebP, 512 Ko au plus). Une icône saisie n'est jamais remplacée par la recherche automatique ; vider le champ relance la recherche.
- Le checker rattrape les domaines sans icône au démarrage, relit les icônes trouvées chaque semaine et réessaie chaque jour les sites où rien n'a été trouvé.
- API : champ `icon_url` à la création et à la modification d'une URL, `icon_v` sur les domaines (0 sans icône, sinon un numéro qui change avec l'image).

## 1.2.4 (28 novembre 2026)

- Erreurs : les messages ne décrivent plus le fonctionnement interne (« Introuvable », « Requête invalide », « Service momentanément indisponible »). Une adresse inconnue affiche une page « Page introuvable ». Les identifiants ne gardent que leurs chiffres en tête (`/monitors/109'` ouvre l'URL 109).
- API : liste blanche pour les paramètres (`range`, `tz`, `format`, `status`, `enabled`, `from`, `to`, `before`, `domain_id`, `monitor_id`). Une valeur non reconnue prend la valeur par défaut au lieu de renvoyer une erreur (`range=..//` donne 24 h).
- Ruche : remplie ligne par ligne, de haut en bas et de gauche à droite, au lieu d'une spirale depuis le centre. Les domaines en difficulté sont en haut à gauche ; les places libres restent en bas (avant, l'anneau incomplet se remplissait par le bas à gauche).
- Pied de page discret sur toutes les pages, sous le contenu : « Fait avec ♥ par Tybbow », centré, avec un lien vers le profil GitHub.
- Page d'une URL, graphique « Latence par phase » : glissière grise à droite pour zoomer depuis la base. En la descendant, le haut de l'axe baisse jusqu'à 5 ms (échelle logarithmique, calée sur les séries affichées dans la légende), pour qu'un timeout isolé (10 s) n'écrase pas les valeurs normales ; l'infobulle garde la valeur exacte. Double clic ou remontée de la glissière pour tout afficher.
- Page d'une URL, « Données brutes » : le graphique couvre toute la période choisie (1 h, 6 h ou 24 h), comme en mode moyenné, au lieu de commencer à la première requête. Le choix est gardé dans l'adresse (`?data=raw`).
- Page d'une URL : la barre d'historique (bulles vertes) a la même largeur que la zone de tracé du graphique, chaque bulle étant sous le point correspondant.
- Ruche : l'abréviation d'un domaine ignore les points (« x. » s'affiche « X »).
- PostgreSQL : mémoire partagée (`shm_size`) portée à 1 Go dans `docker-compose.yml`.

## 1.2.3 (28 novembre 2026)

- Page Domaines : pagination de la liste et de la grille, 25, 50 ou 100 domaines par page (25 par défaut, dernier choix mémorisé). Page et taille sont dans l'adresse (`?page=2&par=50`) ; chercher, trier ou changer d'affichage ramène à la première page. La ruche n'est pas paginée.
- Page d'une URL, configuration : ligne « Prochain poll » sous « Fréquence », avec un compte à rebours et l'heure prévue. « Aucun » quand l'URL est en pause ; en retard au-delà du délai maximum, la ligne le signale en jaune (le checker est peut-être arrêté).
- Graphiques de latence : un point isolé (par exemple le premier poll d'une URL, seul dans sa tranche) s'affiche en rond au lieu de disparaître, sur la page d'un domaine comme sur celle d'une URL.
- Ruche : l'intérieur d'une alvéole reste vert tant que le domaine répond. Avant, une disponibilité 24 h sous 99 % la teintait en rouge sombre jusqu'à 24 h après un retour à la normale ; la valeur reste dans l'infobulle.
- Lectures de l'API : fin des requêtes `NS_BINDING_ABORTED` visibles dans la console réseau (`/api/overview`, `/api/incidents`). Plusieurs composants lisaient la même adresse et chaque actualisation annulait la requête en cours des autres ; ils partagent maintenant la requête en cours.

## 1.2.2 (28 novembre 2026)

- Liste des domaines triable : un clic sur l'en-tête d'une colonne (Domaine, En ligne, Historique, p95, Dispo., En panne, Lente) trie en ordre croissant, un second clic inverse. Le tri est dans l'adresse (`?tri=p95&ordre=desc`) ; les valeurs absentes passent en dernier.
- La page Domaines (`/`) s'ouvre de nouveau sur la liste par défaut ; la ruche reste à un clic et le dernier affichage choisi est mémorisé.
- DNS : `DNS_SERVER` accepte aussi `systeme` (DNS de la machine, indispensable pour les noms internes d'une entreprise) et l'adresse IP d'un serveur DNS (`10.0.0.53`, `10.0.0.53:5353`). Le bouton « Tester » utilise désormais le même serveur DNS que le checker, et les erreurs DNS citent le serveur réellement interrogé. Une valeur vide reste `cloudflare` (le commentaire qui annonçait « vide = DNS du système » était faux).

## 1.2.1 (28 novembre 2026)

- La page Domaines (`/`) s'ouvre par défaut sur la vue Ruche. Le dernier affichage choisi (Liste, Grille ou Ruche) reste mémorisé, et `?vue=` l'emporte.

## 1.2.0 (28 novembre 2026)

- Vue « Ruche » sur la page Domaines (à côté de Liste et Grille, `?vue=ruche`) : une grande alvéole qui grandit avec le nombre de domaines, une alvéole par domaine (deux premières lettres) ; intérieur vert si le site est disponible, contour rouge (panne) ou jaune (lenteur), infobulle avec l'état de l'instant. Les domaines en difficulté sont au centre ; légende en haut.
- Page d'un domaine : le graphique « Latence p95 par URL » s'affiche aussi avec une seule URL, et un histogramme superposé compte les requêtes en échec (rouge) et lentes (jaune) par période.

## 1.1.0 (28 novembre 2026)

- Interface sombre « Veille » par défaut : bandeau en haut, état global à gauche.
- Cloche de notifications : derniers incidents, lu / non lu, fenêtre temporaire (rouge pour une panne, jaune pour une lenteur).
- Historique des domaines : le pas des tranches suit la fréquence de requêtes de chaque domaine et de chaque URL, ce qui supprime les faux « sans données » sur les URL interrogées peu souvent.
- Requête sans réponse (délai dépassé, connexion qui n'aboutit pas) : on affiche les phases atteintes et celle où ça bloque, au lieu de « sans données ». « Sans données » ne reste que pour un manque réel de requêtes.
- Disponibilité d'un domaine = celle de sa page d'accueil (chemin `/`) ; sans page d'accueil surveillée, moyenne des URL. La page du domaine affiche aussi la moyenne des URL. API : `uptime_24h` du domaine suit cette règle, nouveaux champs `uptime_source` et `uptime_urls_24h`. La disponibilité globale est la moyenne des sites.
- Requêtes : en-têtes de navigateur par défaut (User-Agent Chrome, Accept, Accept-Language, Sec-Ch-Ua, Sec-Fetch…) et HTTP/2. Corrige le 403 de leboncoin et le 429 d'Instagram. Les en-têtes d'une URL (`headers`) remplacent ceux par défaut.
- Domaines : le `www.` du début est ignoré (`www.exemple.fr` et `exemple.fr` forment un seul domaine ; les domaines existants sont renommés ou fusionnés au démarrage).
- Une URL déjà surveillée (même adresse, même méthode, même corps) est refusée à l'ajout et à la modification (erreur 409).
- Modification du nom d'une URL depuis « Modifier » (nom vide : l'URL).
- Méthodes HTTP limitées à GET et POST (HEAD, PUT, PATCH, DELETE et OPTIONS retirées de l'ajout d'URL et refusées par l'API).

## 1.0.0

Première version complète.

**Surveillance**
- Checker Go : requêtes HTTP/HTTPS à fréquence réglable par URL, mesure de chaque phase (DNS, connexion, TLS, TTFB, download), IP et serveur DNS (Cloudflare ou Google, variable `DNS_SERVER`).
- Détection d'incidents : panne et lenteur, après N vérifications de suite (réglable par URL).
- Conservation des requêtes 30 jours.

**Interface (Nuxt)**
- Domaines en liste ou en grille, recherche, historique, p95 et disponibilité 24 h, fenêtre au survol des URL en panne ou lentes.
- Page d'un domaine, page d'une URL (graphique par phase, p95, moyenne tronquée, données brutes, export CSV).
- Ajout, test, modification, pause et suppression d'URL.
- Incidents filtrables par état, domaine et période.
- Documentation intégrée (fonctionnement, mesures, API et scripts curl / Python / PowerShell).
- Données chargées depuis le navigateur, avec rond de chargement.

**API**
- Lecture ouverte via le port 3000, périodes `24h`, `yesterday`, `week` ou toute durée, fuseau `tz`.
- `/api/monitors/{id}/export` : toutes les requêtes d'une période en un appel (CSV ou JSON).

**Base de données**
- Index couvrants pour les calculs sur 24 h, réglages PostgreSQL calculés d'après `DB_MEMORY`.

**Limites connues**
- Aucune authentification : qui accède à l'application accède à toutes les données.
- Pas encore de notifications (Discord, webhook) à l'ouverture des incidents.
