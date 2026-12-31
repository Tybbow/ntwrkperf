# Matrice de suivi de la documentation

Fichier produit par `node docs/documentation/matrice.ts` à partir de `web/documentation` et de [suivi.yaml](suivi.yaml). Ne le modifiez pas
à la main. Les codes E1, E2… renvoient à [ecarts.md](ecarts.md), la suite du chantier est dans [passation.md](passation.md).

- **Pages** : 14 rubriques, 134 articles et la page Rapport, qui garde son adresse. Textes écrits : fr 149, en 0, de 0, es 0, pt 0.
- **Langues ouvertes** : fr. Les autres gardent l’ancienne page à `/<langue>/documentation`. L’adresse d’un article y mène à la section indiquée dans la colonne « Ancienne section ».
- **Images** : 8 pages en ont, 36 propositions pour l’étape 3.
- **Routes** : 146, dont 128 documentées et 18 exclues avec leur raison (publique 32, authentifiee 33, administrative 71, interne 10).

Colonnes : « Public » indique à qui la page s’adresse, sans exprimer un droit. Les droits de chaque appel sont dans `routes.yaml`.
« Sources » reprend les préfixes de l’arborescence : `site:` pour l’ancienne page, `admin:` pour ADMIN.md, `install:` pour INSTALL.md.
« Essais » ne cite que ce qui a été exécuté ou mesuré, en plus de la comparaison de chaque texte avec le code. « Tests » ne cite que
les tests propres à une page : `web/tests/documentation.test.ts` contrôle toutes les pages, leurs liens et la liste des routes.

## Pages

### Premiers pas

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `premiers-pas` | Premiers pas<br>`/fr/documentation/premiers-pas` | rubrique |  | `#fonctionnement` | fr |  |  |  |  |  |
| `decouvrir` | Découvrir ntwrkperf<br>`/fr/documentation/decouvrir-ntwrkperf` | visiteur | site:fonctionnement/(intro)<br>site:fonctionnement/Checker<br>site:fonctionnement/Base de données<br>site:fonctionnement/API<br>site:fonctionnement/Interface<br>readme:Pourquoi cet outil<br>readme:Limites de cette version | `#fonctionnement` | fr |  |  |  |  | figure, le trajet d'une mesure du service de collecte à l'interface |
| `visiter` | Présentation de l’interface<br>`/fr/documentation/presentation-de-l-interface` | visiteur | site:fonctionnement/Les pages<br>site:fonctionnement/Domaine<br>site:fonctionnement/URL<br>site:fonctionnement/Incidents<br>site:fonctionnement/Rapport<br>site:fonctionnement/Administration<br>site:fonctionnement/Période et actualisation<br>site:fonctionnement/Liens directs | `#fonctionnement` | fr |  |  |  |  | capture, page Domaines avec le choix de la période |
| `compte-creer` | Créer un compte<br>`/fr/documentation/creer-un-compte` | visiteur | admin:Espaces personnels<br>admin:Inscription libre, Google et Microsoft | `#fonctionnement` | fr |  | connexion et invitation, à la bonne adresse et à une autre |  | connexion avec Google et Microsoft. E1, E3 |  |
| `premier-controle` | Interpréter les résultats d’un contrôle<br>`/fr/documentation/interpreter-les-resultats-d-un-controle` | visiteur | site:requete/Également relevé<br>site:requete/Code HTTP<br>site:requete/Taille<br>site:requete/Adresse IP<br>site:requete/Serveur DNS<br>site:reussite/(intro) | `#requete` | fr | figure cascade |  |  |  | capture, fiche d'une URL après ses premiers contrôles |

### Installation et mises à jour

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `installation-mises-a-jour` | Installation et mises à jour<br>`/fr/documentation/installation-et-mises-a-jour` | rubrique |  |  | fr |  |  |  |  |  |
| `prerequis` | Prérequis<br>`/fr/documentation/prerequis` | serveur | install:Installation |  | fr |  |  |  |  |  |
| `installer-docker` | Installer avec Docker Compose<br>`/fr/documentation/installer-avec-docker-compose` | serveur | install:1. Récupérer le code<br>install:2. Créer le fichier de configuration<br>install:3. Démarrer<br>install:4. Ajouter une première URL |  | fr |  | install.sh et install.ps1 sans démarrage des services, connexion depuis une autre adresse |  | construction complète sur une machine neuve. E1, E2 |  |
| `variables-env` | Variables du fichier .env<br>`/fr/documentation/variables-env` | serveur | install:Réglages du fichier .env<br>site:administration/(intro) | `#administration` | fr |  | effet de PUBLIC_URL sur la connexion |  | E1, E13 |  |
| `mode-site` | Choisir le mode du site<br>`/fr/documentation/choisir-le-mode-du-site` | administration | site:administration/Mode du site<br>site:administration/Interne<br>site:administration/Public<br>site:administration/Site public<br>admin:Public ou interne | `#administration` | fr |  | droits relevés dans les trois modes, connexion selon l'adresse ouverte |  | E1 |  |
| `mettre-en-ligne` | Mettre le site en ligne avec HTTPS<br>`/fr/documentation/mettre-en-ligne-https` | serveur | install:5. Mettre en ligne (facultatif)<br>site:administration/Mettre le site en ligne | `#administration` | fr |  | fichier nginx de la page lancé devant le site (transmission, compression, en-têtes) |  | Certbot et Caddy, qui demandent un nom de domaine public |  |
| `mettre-a-jour` | Mettre à jour ntwrkperf<br>`/fr/documentation/mettre-a-jour` | serveur | install:Mettre à jour |  | fr |  |  |  | procédure non rejouée sur une installation réelle |  |

### Domaines et URL

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `domaines-et-url` | Domaines et URL<br>`/fr/documentation/domaines-et-url` | rubrique |  | `#gestion` | fr |  |  |  |  |  |
| `url-ajouter` | Ajouter une URL<br>`/fr/documentation/ajouter-une-url` | administration | site:gestion/Ajouter<br>site:gestion/(intro)<br>interface:adm.form | `#gestion` | fr | capture ajouter-une-url.webp | doublon refusé, même adresse acceptée avec une autre version IP |  |  |  |
| `url-modifier` | Modifier, mettre en pause ou supprimer une URL<br>`/fr/documentation/modifier-une-url` | administration | site:gestion/Modifier<br>site:gestion/Mettre en pause<br>site:gestion/Supprimer | `#gestion` | fr |  |  |  |  |  |
| `domaines-notions` | Comprendre les domaines et les URL<br>`/fr/documentation/comprendre-domaines-et-url` | visiteur | site:fonctionnement/Domaines et URL | `#fonctionnement` | fr |  |  |  |  |  |
| `page-accueil` | Page d’accueil et icône d’un domaine<br>`/fr/documentation/page-d-accueil-et-icone` | administration | site:gestion/Page d’accueil<br>site:gestion/Icône du domaine | `#gestion` | fr |  |  |  |  |  |
| `requete-parametres` | Méthode, délai, en-têtes et corps<br>`/fr/documentation/methode-delai-en-tetes-corps` | administration | interface:adm.form.request<br>site:api/Écriture | `#api` | fr |  |  |  |  |  |
| `reponse-valider` | Valider la réponse<br>`/fr/documentation/valider-la-reponse` | administration | site:reussite/(intro)<br>interface:adm.form.expected | `#reussite` | fr |  | contrôles réels sur des serveurs en échec |  |  |  |
| `url-authentification` | Surveiller une URL protégée<br>`/fr/documentation/surveiller-une-url-protegee` | administration | site:administration/Surveillance<br>interface:adm.form.credential | `#administration` | fr |  |  |  |  |  |
| `ip-imposee` | Imposer une adresse IP de destination<br>`/fr/documentation/imposer-une-adresse-ip` | administration | interface:adm.form.targetIpHelp | `#gestion` | fr |  |  |  |  | figure, chemin direct vers un serveur derrière un répartiteur |
| `valeurs-defaut` | Valeurs par défaut des nouvelles URL<br>`/fr/documentation/valeurs-par-defaut` | administration | site:administration/Surveillance<br>code:PUT /api/settings/defaults | `#administration` | fr |  | mêmes valeurs relevées dans l'administration, « Mes URL », l'API et un test, sur une installation neuve et sur des installations réglées |  |  |  |
| `url-import-csv` | Importer des URL depuis un fichier CSV<br>`/fr/documentation/importer-des-url-csv` | api | code:POST /api/monitors<br>site:api/Écriture | `#api` | fr |  | 100 lignes importées par chaque script, doublons, interruption et reprise, sorties identiques | importScripts.test.ts | Windows PowerShell 5.1 |  |
| `alertes-plusieurs-url` | Régler les alertes de plusieurs URL<br>`/fr/documentation/alertes-de-plusieurs-url` | administration | site:incidents/(intro)<br>code:POST /api/monitors/alerts | `#incidents` | fr |  | appel exécuté sur deux URL |  |  | capture, sélection de plusieurs URL et barre d'actions |

### Groupes et visualisation

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `groupes-et-visualisation` | Groupes et visualisation<br>`/fr/documentation/groupes-et-visualisation` | rubrique |  | `#etats` | fr |  |  |  |  |  |
| `groupes-creer` | Créer un groupe et des sous-groupes<br>`/fr/documentation/creer-un-groupe` | administration | site:administration/Groupes<br>admin:Groupes<br>admin:Sous-groupes | `#administration` | fr |  |  |  |  | capture, arbre des groupes et des sous-groupes |
| `regles-et-ou` | Règles ET / OU et alertes d’un groupe<br>`/fr/documentation/regles-et-ou` | administration | admin:Alertes d'un groupe | `#etats` | fr |  |  |  |  | figure, état du groupe selon la règle et le nombre de domaines en échec |
| `dependances` | Dépendances entre groupes<br>`/fr/documentation/dependances-entre-groupes` | administration | admin:Dépendances entre groupes | `#etats` | fr |  |  |  | E23 | capture, dépendance entre deux groupes sur la carte |
| `affichages` | Liste, grille, ruche et favicons<br>`/fr/documentation/affichages` | visiteur | site:fonctionnement/Domaines<br>admin:Affichages<br>admin:Affichage par groupe | `#fonctionnement` | fr |  |  |  | E16 | captures, les cinq affichages du même jeu de domaines |
| `carte` | Lire la carte<br>`/fr/documentation/lire-la-carte` | visiteur | site:fonctionnement/Domaines<br>admin:Dépendances entre groupes | `#fonctionnement` | fr |  |  |  | E27 | capture, branches développées et réduites |
| `etats-url` | États d’une URL, d’un domaine et d’un groupe<br>`/fr/documentation/etats` | visiteur | site:etats/(intro) | `#etats` | fr |  | états relevés sur sept URL d'essai |  | anomalie 7 de l'API |  |

### Métrologie HTTP

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `metrologie-http` | Métrologie HTTP<br>`/fr/documentation/metrologie-http` | rubrique |  | `#requete` | fr |  |  |  |  |  |
| `requete-phases` | Une requête, phase par phase<br>`/fr/documentation/requete-phase-par-phase` | visiteur | site:requete/(intro) | `#requete` | fr | figure cascade |  |  |  |  |
| `phase-dns` | Résolution DNS<br>`/fr/documentation/resolution-dns` | visiteur | site:requete/(intro)<br>site:donnees/(intro) | `#requete` | fr |  | nom inconnu, erreur du serveur DNS, serveur muet et serveur de secours |  |  | figure, cascade avec la phase DNS mise en évidence |
| `phase-tcp` | Connexion TCP<br>`/fr/documentation/connexion-tcp` | visiteur | site:requete/(intro) | `#requete` | fr |  | connexion refusée, sans réponse et réseau inaccessible |  |  | figure, cascade avec la phase Connexion mise en évidence |
| `proxy-connect` | Connexion au proxy et méthode HTTP CONNECT<br>`/fr/documentation/connexion-au-proxy-et-methode-connect` | visiteur | site:requete/(intro)<br>admin:Proxy | `#requete` | fr | figure proxy | faux proxys qui refusent les identifiants, la destination ou ne la joignent pas |  | E9 |  |
| `phase-tls` | Négociation TLS<br>`/fr/documentation/negociation-tls` | visiteur | site:requete/(intro) | `#requete` | fr |  | certificat expiré, autosigné, incomplet ou pour un autre nom, version TLS trop ancienne |  |  | figure, cascade avec la phase TLS mise en évidence |
| `phase-ttfb` | Attente du premier octet<br>`/fr/documentation/attente-du-premier-octet` | visiteur | site:requete/(intro) | `#requete` | fr |  |  |  |  | figure, cascade avec la phase TTFB mise en évidence |
| `phase-telechargement` | Téléchargement et taille de la réponse<br>`/fr/documentation/telechargement` | visiteur | site:requete/(intro)<br>site:requete/Taille<br>site:indicateurs/Taille de la réponse | `#requete` | fr |  |  |  |  | figure, cascade avec la phase Téléchargement mise en évidence |
| `certificat-tls` | Certificat et configuration TLS<br>`/fr/documentation/certificat-et-configuration-tls` | visiteur | site:requete/Certificat<br>site:requete/Certificat et TLS | `#requete` | fr |  | certificats valable, expiré, autosigné et chaîne incomplète |  |  | capture, détail d'un certificat sur la fiche d'une URL |
| `point-mesure` | Choisir le point de mesure<br>`/fr/documentation/choisir-le-point-de-mesure` | visiteur | site:requete/(intro)<br>admin:Proxy<br>site:administration/Surveillance | `#requete` | fr |  |  |  |  |  |
| `versions-http` | HTTP/1.1 et HTTP/2<br>`/fr/documentation/http-1-1-et-http-2` | visiteur | site:requete/(intro)<br>site:reussite/(intro)<br>interface:adm.form.browserHeadersHelp | `#requete` | fr |  | commande exécutée en HTTP/1.1 et HTTP/2 |  |  |  |
| `redirections-http` | Suivre les redirections HTTP<br>`/fr/documentation/suivre-les-redirections-http` | visiteur | interface:adm.form.request<br>site:api/Écriture<br>site:requete/(intro) | `#api` | fr |  | codes 301, 302, 303, 307 et 308 avec un POST, boucle de redirections, site qui attend un cookie, parcours de 150, 250 et 100 ms dans les deux périmètres, changement de périmètre |  |  |  |
| `famille-ip` | Résolution IPv4 et IPv6<br>`/fr/documentation/resolution-ipv4-et-ipv6` | visiteur | site:requete/(intro)<br>site:donnees/(intro)<br>interface:adm.form.targetIpHelp | `#requete` | fr |  | IPv6 sans route, depuis la machine et depuis un conteneur |  |  |  |
| `duree-totale` | Comprendre la durée totale<br>`/fr/documentation/comprendre-la-duree-totale` | visiteur | site:requete/(intro) | `#requete` | fr |  |  |  |  |  |
| `precision-mesures` | Unités, précision et arrondis<br>`/fr/documentation/unites-precision-et-arrondis` | visiteur | site:requete/(intro)<br>site:graphiques/Données brutes | `#requete` | fr |  |  |  |  |  |
| `limites-sondage` | Ce qu’un contrôle périodique peut détecter<br>`/fr/documentation/ce-qu-un-controle-periodique-peut-detecter` | visiteur | admin:Santé de la plateforme<br>site:indicateurs/Disponibilité observée<br>site:indicateurs/(intro)<br>site:indicateurs/Disponibilité | `#indicateurs` | fr |  |  |  |  |  |

### Indicateurs et graphiques

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `indicateurs-et-graphiques` | Indicateurs et graphiques<br>`/fr/documentation/indicateurs-et-graphiques` | rubrique |  | `#graphiques` | fr |  |  |  |  |  |
| `disponibilite` | Disponibilité<br>`/fr/documentation/disponibilite` | visiteur | site:indicateurs/(intro)<br>site:indicateurs/Disponibilité<br>site:indicateurs/Disponibilité observée<br>site:indicateurs/Indisponibilité<br>site:indicateurs/Échecs | `#indicateurs` | fr |  |  |  |  | figure, répartition des 100 % entre disponibilité, indisponibilité et maintenance |
| `couverture` | Couverture des mesures<br>`/fr/documentation/couverture-des-mesures` | administration | admin:Santé de la plateforme<br>site:indicateurs/Disponibilité observée | `#indicateurs` | fr |  |  |  |  | figure, contrôles prévus et contrôles enregistrés |
| `p95` | Comprendre le p95<br>`/fr/documentation/comprendre-le-p95` | visiteur | site:indicateurs/p95<br>site:indicateurs/p99<br>site:indicateurs/Minimum, maximum | `#indicateurs` | fr | figure p95 | p95 recalculé depuis les mesures brutes, identique à celui de l'API |  |  |  |
| `moyennes` | Moyenne, médiane et moyenne tronquée<br>`/fr/documentation/moyenne-mediane-moyenne-tronquee` | visiteur | site:indicateurs/Médiane<br>site:indicateurs/Moyenne<br>site:indicateurs/Moyenne tronquée | `#indicateurs` | fr |  | exemple chiffré recalculé |  |  |  |
| `agregats` | Agrégats et valeurs estimées<br>`/fr/documentation/agregats-et-valeurs-estimees` | visiteur | site:indicateurs/Valeurs estimées (≈)<br>site:indicateurs/Période de calcul<br>site:donnees/(intro) | `#indicateurs` | fr |  |  |  |  |  |
| `graphique-latence` | Lire le graphique de latence<br>`/fr/documentation/lire-le-graphique-de-latence` | visiteur | site:graphiques/(intro)<br>site:graphiques/Tranches<br>site:graphiques/Minimum, Moyenne, Maximum<br>site:graphiques/p95 et moyenne tronquée<br>site:graphiques/Zoom vertical<br>site:graphiques/Survol<br>site:graphiques/Légende<br>site:graphiques/Ligne orange | `#graphiques` | fr |  |  |  |  | figure annotée, courbes, pointillés et bande de maintenance |
| `donnees-brutes` | Afficher les données brutes<br>`/fr/documentation/afficher-les-donnees-brutes` | visiteur | site:graphiques/Données brutes | `#graphiques` | fr |  |  |  |  | capture, bouton « Données brutes » activé |
| `zoom-selection` | Zoom et navigation temporelle<br>`/fr/documentation/zoom-et-navigation-temporelle` | visiteur | site:graphiques/Agrandir une période<br>site:graphiques/Déplacer et étirer la plage<br>site:graphiques/Statistiques de la sélection | `#graphiques` | fr |  |  |  |  | capture, période sélectionnée sur une courbe |
| `historique` | Barres d’historique<br>`/fr/documentation/barres-d-historique` | visiteur | site:etats/Barres d’historique | `#etats` | fr |  |  |  |  | figure, signification des couleurs d'une barre |
| `population-latences` | Quelles mesures entrent dans les calculs ?<br>`/fr/documentation/quelles-mesures-entrent-dans-les-calculs` | visiteur | site:indicateurs/p95<br>site:indicateurs/p99<br>site:indicateurs/Minimum, maximum<br>site:incidents/Maintenance planifiée | `#indicateurs` | fr |  |  |  |  |  |
| `extremes` | Lire les valeurs minimales et maximales<br>`/fr/documentation/lire-les-valeurs-minimales-et-maximales` | visiteur | site:indicateurs/Valeurs estimées (≈)<br>site:indicateurs/Période de calcul<br>site:donnees/(intro)<br>site:requete/(intro) | `#indicateurs` | fr |  |  |  |  |  |
| `absence-donnees` | Interpréter une période sans données<br>`/fr/documentation/interpreter-une-periode-sans-donnees` | visiteur | admin:Santé de la plateforme<br>site:indicateurs/Disponibilité observée<br>site:graphiques/Données brutes<br>site:fonctionnement/Période et actualisation | `#indicateurs` | fr |  |  |  |  |  |

### Incidents et alertes

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `incidents-et-alertes` | Incidents et alertes<br>`/fr/documentation/incidents-et-alertes` | rubrique |  | `#mails` | fr |  |  |  |  |  |
| `incident-cycle` | Ouverture et fermeture d’un incident<br>`/fr/documentation/ouverture-et-fermeture-d-un-incident` | visiteur | site:incidents/(intro)<br>site:incidents/Panne<br>site:incidents/Lenteur | `#incidents` | fr |  |  |  |  | figure, du premier échec au rétablissement |
| `seuils` | Régler les seuils de lenteur<br>`/fr/documentation/regler-les-seuils-de-lenteur` | administration | site:incidents/Lenteur<br>site:administration/Notifications<br>admin:Alertes | `#incidents` | fr |  |  |  |  |  |
| `notifications-site` | Centre de notifications<br>`/fr/documentation/centre-de-notifications` | visiteur | site:incidents/(intro) | `#incidents` | fr |  |  |  |  | capture, cloche ouverte avec un incident |
| `abonnement-email` | S’abonner aux alertes par e-mail<br>`/fr/documentation/s-abonner-aux-alertes` | visiteur | site:mails/(intro)<br>site:mails/S’abonner<br>admin:Mails et abonnés | `#mails` | fr |  | e-mails d'alerte reçus par un serveur SMTP d'essai |  |  |  |
| `envoi-email` | Configurer l’envoi des e-mails<br>`/fr/documentation/configurer-l-envoi-des-e-mails` | administration | site:mails/Configurer l’envoi<br>install:6. Alertes par mail (facultatif) | `#mails` | fr |  | envoi réussi et envoi impossible, avec les lignes de journal |  | fournisseurs SMTP réels |  |
| `connecteurs` | Envoyer les alertes vers Slack, Teams ou un autre service<br>`/fr/documentation/connecteurs` | administration | admin:Connecteurs | `#mails` | fr |  |  |  | Slack, Discord, Teams, Telegram et ntfy réels |  |
| `webhook` | Recevoir les alertes sur un webhook<br>`/fr/documentation/webhook` | administration | admin:Connecteurs | `#mails` | fr |  | signature du message reçu contrôlée avec le code Python de la page |  |  |  |
| `tickets` | Créer des tickets Jira ou ServiceNow<br>`/fr/documentation/tickets-jira-servicenow` | administration | admin:Connecteurs | `#mails` | fr |  |  |  | Jira et ServiceNow réels |  |
| `certificats-domaines` | Expiration des certificats et des noms de domaine<br>`/fr/documentation/expiration-des-certificats-et-domaines` | administration | admin:Alertes<br>site:mails/(intro) | `#mails` | fr |  |  |  | E17 |  |
| `alertes-systeme` | Alertes du système et panne du réseau de mesure<br>`/fr/documentation/alertes-du-systeme` | administration | admin:Fiabilité de la surveillance<br>admin:Alertes internes | `#mails` | fr |  |  |  |  |  |

### Maintenances

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `maintenances` | Maintenances<br>`/fr/documentation/maintenances` | rubrique |  |  | fr |  |  |  |  |  |
| `maintenance-planifier` | Planifier une maintenance<br>`/fr/documentation/planifier-une-maintenance` | administration | site:gestion/Maintenance<br>admin:Maintenance planifiée | `#gestion` | fr |  |  |  |  | capture, formulaire d'une maintenance hebdomadaire |
| `maintenance-detectee` | Détecter une page de maintenance<br>`/fr/documentation/detecter-une-page-de-maintenance` | administration | site:incidents/Maintenance<br>site:indicateurs/Maintenance | `#incidents` | fr |  |  |  |  |  |
| `maintenance-effets` | Effets sur les mesures et les alertes<br>`/fr/documentation/effets-d-une-maintenance` | visiteur | site:incidents/Maintenance planifiée<br>site:indicateurs/Maintenance planifiée<br>site:graphiques/Maintenance | `#incidents` | fr |  |  |  |  | figure, contrôles avant, pendant et après une plage |

### Rapports et données

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `rapports-et-donnees` | Rapports et données<br>`/fr/documentation/rapports-et-donnees` | rubrique |  | `#donnees` | fr |  |  |  |  |  |
| `export-csv` | Exporter les mesures en CSV<br>`/fr/documentation/exporter-en-csv` | visiteur | site:gestion/Exporter<br>code:GET /api/monitors/{id}/export | `#gestion` | fr |  | commande et exports par jour, avec deux fuseaux |  | E4 | capture, menu « Exporter » |
| `rapport` | Rapport de disponibilité et Power BI<br>`/fr/rapport` | visiteur | page:Rapport |  | fr |  |  |  | page conservée. Phrase sur la disponibilité après une maintenance corrigée en français et en anglais |  |
| `conservation` | Conservation des mesures et des pages reçues<br>`/fr/documentation/conservation-des-donnees` | administration | site:donnees/(intro)<br>site:administration/Données<br>admin:Conservation des données | `#donnees` | fr |  |  |  |  |  |
| `rapport-generer` | Produire un rapport de disponibilité<br>`/fr/documentation/produire-un-rapport-de-disponibilite` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  | scripts Python et PowerShell sur les mêmes données, 1 298 042 valeurs comparées sans différence | reportScripts.test.ts, reportScriptsRun.test.ts |  |  |
| `rapport-config` | Configurer le fichier config.ini<br>`/fr/documentation/configurer-le-fichier-config-ini` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  |  | reportScripts.test.ts |  |  |
| `rapport-filtre` | Limiter le périmètre du rapport<br>`/fr/documentation/limiter-le-perimetre-du-rapport` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  | identifiants inconnus seuls, puis mêlés à des identifiants valables |  |  |  |
| `rapport-powershell` | Exécuter le rapport avec PowerShell<br>`/fr/documentation/executer-le-rapport-avec-powershell` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  | PowerShell 7.6.6 |  | Windows PowerShell 5.1 |  |
| `rapport-python` | Exécuter le rapport avec Python<br>`/fr/documentation/executer-le-rapport-avec-python` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  | exécution complète et relances |  |  |  |
| `rapport-fichiers` | Comprendre les dossiers et les fichiers CSV<br>`/fr/documentation/comprendre-les-dossiers-et-les-fichiers-csv` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  | fichiers et colonnes relevés sur un export réel |  |  |  |
| `rapport-powerbi` | Importer les rapports dans Power BI<br>`/fr/documentation/importer-les-rapports-dans-power-bi` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  |  |  | import et mesures DAX dans Power BI Desktop | captures de Power BI, à faire sur un poste Windows |
| `rapport-windows` | Planifier un rapport sous Windows<br>`/fr/documentation/planifier-un-rapport-sous-windows` | serveur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  |  |  | Planificateur de tâches Windows |  |
| `rapport-cron` | Planifier un rapport avec cron<br>`/fr/documentation/planifier-un-rapport-avec-cron` | serveur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  |  |  |  |  |
| `rapport-reprise` | Archiver les exports et reprendre après un échec<br>`/fr/documentation/archiver-les-exports-et-reprendre-apres-un-echec` | visiteur | page:Rapport<br>code:web/app/assets/scripts/rapport_ntwrkperf.py<br>code:web/app/assets/scripts/rapport_ntwrkperf.ps1 | `#donnees` | fr |  | serveur arrêté, clé refusée, réponse 429, export coupé et mois modifié |  |  |  |

### Comptes et administration

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `comptes-et-administration` | Comptes et administration<br>`/fr/documentation/comptes-et-administration` | rubrique |  | `#administration` | fr |  |  |  |  |  |
| `acces-admin` | Accéder à l’espace d’administration<br>`/fr/documentation/ouvrir-l-administration` | administration | site:administration/Adresse secrète<br>site:administration/Connexion<br>site:administration/Accès et sécurité<br>admin:Accès et sécurité | `#administration` | fr |  | connexion selon l'adresse ouverte |  | E1 |  |
| `reglages` | Paramètres d’administration<br>`/fr/documentation/parametres-d-administration` | administration | admin:Ce que contient l'administration | `#administration` | fr | capture parametres.webp |  |  |  |  |
| `tableau-bord` | Lire le tableau de bord<br>`/fr/documentation/lire-le-tableau-de-bord` | administration | site:administration/Contenu<br>admin:Tableau de bord | `#administration` | fr |  |  |  |  | capture, tableau de bord avec un incident |
| `comptes-droits` | Comptes, droits et groupes d’utilisateurs<br>`/fr/documentation/comptes-et-droits` | administration | admin:Comptes | `#administration` | fr |  | droits de quatre types d'accès sur les 145 routes, dans les trois modes |  | E3 |  |
| `espaces` | Espaces personnels et « Mes URL »<br>`/fr/documentation/espaces-personnels` | compte | site:gestion/(intro)<br>admin:Espaces personnels | `#gestion` | fr |  |  |  |  | capture, « Mes URL » avec un espace partagé |
| `inscription` | Inscription libre, Google et Microsoft<br>`/fr/documentation/inscription-google-microsoft` | administration | admin:Inscription libre, Google et Microsoft | `#administration` | fr |  |  |  | connexion avec Google et Microsoft. E6 |  |
| `langue-site` | Langue du site et des e-mails<br>`/fr/documentation/langue-du-site` | administration | site:administration/Langues<br>admin:Langues | `#administration` | fr |  |  |  | la phrase « documentation en français » changera à l'étape 4 |  |

### Exploitation

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `exploitation` | Exploitation<br>`/fr/documentation/exploitation` | rubrique |  |  | fr |  |  |  |  |  |
| `sante` | Santé de la plateforme<br>`/fr/documentation/sante-de-la-plateforme` | administration | admin:Santé de la plateforme<br>admin:Version et état<br>site:administration/Exploitation | `#administration` | fr |  | base figée, base arrêtée, API arrêtée, bloc nginx de /health |  | E14, E22 | capture, page Santé avec une vérification en échec |
| `metriques` | Métriques et seuils de la plateforme<br>`/fr/documentation/metriques-et-seuils` | administration | admin:Dictionnaire des métriques<br>admin:Seuils |  | fr |  |  |  |  |  |
| `journaux` | Journaux et archive pour le support<br>`/fr/documentation/journaux` | administration | admin:Journaux<br>install:Journaux |  | fr |  | archive téléchargée, lignes retrouvées par URL et par contrôle |  |  | capture, réglage des niveaux |
| `base-donnees` | Stockage et ressources PostgreSQL<br>`/fr/documentation/base-de-donnees` | serveur | install:Mémoire de PostgreSQL |  | fr |  | tune.sh lancé avec cinq tailles de mémoire |  |  |  |
| `sauvegarde` | Sauvegarder et restaurer<br>`/fr/documentation/sauvegarder-et-restaurer` | serveur | install:Sauvegarder<br>install:Restaurer |  | fr |  | sauvegarde et restauration par les deux méthodes, nombres de lignes identiques |  | docker compose cp sur une machine Windows |  |
| `proxy-sortie` | Configurer un proxy de sortie<br>`/fr/documentation/configurer-un-proxy` | administration | admin:Proxy<br>site:administration/Surveillance | `#administration` | fr |  | messages de « Tester le proxy » avec de faux proxys |  | E13 |  |
| `dns-serveur` | Choisir le serveur DNS<br>`/fr/documentation/choisir-le-serveur-dns` | administration | site:donnees/(intro)<br>site:administration/Surveillance | `#donnees` | fr |  | ordre des serveurs et délai du serveur de secours |  |  |  |

### API REST

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `api-rest` | API REST<br>`/fr/documentation/api-rest` | rubrique |  | `#api` | fr |  |  |  |  |  |
| `api-premier-appel` | Effectuer une première requête API<br>`/fr/documentation/effectuer-une-premiere-requete-api` | visiteur | site:api/(intro)<br>site:api/Adresse<br>site:api/Format<br>site:api/Lecture | `#api` | fr |  | tous les blocs de code exécutés |  |  |  |
| `api-authentification` | S’authentifier avec une clé d’API<br>`/fr/documentation/cles-d-api` | api | site:api/Authentification<br>site:api/Clé personnelle<br>admin:Clé d'API et scripts | `#api` | fr |  | tous les blocs de code exécutés |  |  |  |
| `api-cle-personnelle` | Créer et révoquer une clé personnelle<br>`/fr/documentation/creer-et-revoquer-une-cle-personnelle` | compte | code:internal/httpapi/actor.go | `#api` | fr |  | tous les blocs de code exécutés |  |  | capture, clé affichée une seule fois dans « Mon compte » |
| `api-masse` | Opérations en masse<br>`/fr/documentation/operations-en-masse` | api | code:POST /api/monitors<br>code:POST /api/monitors/alerts<br>site:api/Écriture | `#api` | fr |  | tous les blocs de code exécutés |  |  |  |
| `api-periodes` | Choisir une période et parcourir les résultats<br>`/fr/documentation/periodes-et-pagination` | visiteur | site:api/Période<br>site:api/Choisir la période<br>site:api/Lecture | `#api` | fr |  | tous les blocs de code exécutés |  | E4 et E11 |  |
| `api-erreurs` | Erreurs et limites de l’API<br>`/fr/documentation/erreurs-de-l-api` | api | site:api/Erreurs<br>code:web/server/utils/relay.ts | `#api` | fr |  | refus provoqués à l'adresse du site et sur le port de l'API |  | E12 et anomalies 2 à 4 de l'API |  |
| `api-recettes` | Scripts d’exemple<br>`/fr/documentation/scripts-d-exemple` | api | site:api/Scripts d’exemple | `#api` | fr |  | tous les blocs de code exécutés |  |  |  |
| `api-ref-url` | URL surveillées<br>`/fr/documentation/api-url-surveillees` | api | site:api/Lecture<br>site:api/Écriture<br>site:api/Champs principaux | `#api` | fr |  | opérations appelées et exemples rejoués |  | anomalies 2 à 6 de l'API |  |
| `api-ref-mesures` | Mesures et exports<br>`/fr/documentation/api-mesures-et-exports` | visiteur | site:api/Lecture<br>site:api/Champs principaux | `#api` | fr |  | opérations appelées et exemples rejoués |  | E4 |  |
| `api-ref-domaines` | Domaines<br>`/fr/documentation/api-domaines` | visiteur | site:api/Lecture<br>site:api/Champs principaux | `#api` | fr |  | opérations appelées et exemples rejoués |  |  |  |
| `api-ref-groupes` | Groupes et dépendances<br>`/fr/documentation/api-groupes` | api | site:api/Lecture<br>site:api/Écriture | `#api` | fr |  | opérations appelées et exemples rejoués |  |  |  |
| `api-ref-incidents` | Incidents<br>`/fr/documentation/api-incidents` | visiteur | site:api/Lecture | `#api` | fr |  | opérations appelées et exemples rejoués |  |  |  |
| `api-ref-maintenances` | Maintenances<br>`/fr/documentation/api-maintenances` | api | site:api/Écriture<br>code:internal/httpapi/maintenance.go | `#api` | fr |  | opérations appelées et exemples rejoués |  | E10 et anomalie 1 de l'API |  |
| `api-ref-abonnements` | Abonnés et connecteurs<br>`/fr/documentation/api-abonnes-et-connecteurs` | api | site:api/Écriture<br>code:internal/httpapi/channels.go | `#api` | fr |  | opérations appelées et exemples rejoués |  |  |  |
| `api-ref-comptes` | Comptes et espaces<br>`/fr/documentation/api-comptes-et-espaces` | api | site:api/Lecture<br>code:internal/httpapi/auth.go | `#api` | fr |  | opérations appelées et exemples rejoués |  | E6 |  |
| `api-ref-plateforme` | Configuration de la plateforme<br>`/fr/documentation/api-configuration-de-la-plateforme` | api | site:api/Lecture<br>site:api/Écriture | `#api` | fr |  | opérations appelées |  | E7 |  |
| `api-ref-reseau` | Infrastructure réseau et messagerie<br>`/fr/documentation/api-infrastructure-reseau-et-messagerie` | api | site:api/Lecture<br>site:api/Écriture | `#api` | fr |  | opérations appelées |  |  |  |
| `api-ref-donnees` | Exploitation et conservation des données<br>`/fr/documentation/api-exploitation-et-conservation-des-donnees` | api | site:api/Lecture<br>site:api/Écriture | `#api` | fr |  | opérations appelées |  |  |  |
| `api-ref-surveillance` | Paramètres de surveillance<br>`/fr/documentation/api-parametres-de-surveillance` | api | site:api/Lecture<br>site:api/Écriture | `#api` | fr |  | opérations appelées |  |  |  |
| `api-ref-identifiants` | Identifiants d’authentification<br>`/fr/documentation/api-identifiants-d-authentification` | api | site:api/Lecture<br>site:api/Écriture | `#api` | fr |  | opérations appelées et exemples rejoués |  |  |  |
| `api-ref-exploitation` | Santé, statistiques et journaux<br>`/fr/documentation/api-sante-statistiques-et-journaux` | api | site:api/Lecture<br>admin:Santé de la plateforme | `#api` | fr |  | opérations appelées et exemples rejoués |  |  |  |

### Cas pratiques et dépannage

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `cas-pratiques` | Cas pratiques et dépannage<br>`/fr/documentation/cas-pratiques-et-depannage` | rubrique |  |  | fr |  |  |  |  |  |
| `cas-lenteur` | Analyser une lenteur<br>`/fr/documentation/analyser-une-lenteur` | visiteur | site:requete/(intro)<br>site:indicateurs/p95<br>site:graphiques/(intro) | `#requete` | fr | figure comparaison |  |  |  |  |
| `cas-redirections` | Identifier une lenteur due aux redirections<br>`/fr/documentation/identifier-une-lenteur-due-aux-redirections` | visiteur | interface:adm.form.request<br>site:requete/(intro) | `#requete` | fr | figure comparaison | commandes et règle nginx exécutées, parcours de 150, 250 et 100 ms mesuré |  |  |  |
| `cas-repartiteur` | Identifier un serveur lent derrière un répartiteur<br>`/fr/documentation/identifier-un-serveur-lent-derriere-un-repartiteur` | administration | interface:adm.form.targetIpHelp<br>site:requete/(intro)<br>site:indicateurs/p95<br>site:graphiques/(intro) | `#requete` | fr |  | commandes exécutées |  |  |  |
| `cas-proxy` | Comparer un accès direct et un accès par proxy<br>`/fr/documentation/comparer-un-acces-direct-et-un-acces-par-proxy` | administration | site:requete/(intro)<br>admin:Proxy<br>site:administration/Surveillance | `#requete` | fr |  | commandes exécutées |  | E9 |  |
| `cas-dns` | Analyser un délai de résolution DNS<br>`/fr/documentation/analyser-un-delai-de-resolution-dns` | visiteur | site:requete/(intro)<br>site:donnees/(intro)<br>site:administration/Surveillance | `#requete` | fr |  | commandes exécutées |  |  |  |
| `cas-tls` | Diagnostiquer un échec de négociation TLS<br>`/fr/documentation/diagnostiquer-un-echec-de-negociation-tls` | visiteur | site:requete/(intro)<br>site:requete/Certificat<br>site:requete/Certificat et TLS | `#requete` | fr |  | commandes exécutées |  |  |  |
| `cas-ip` | Comparer les performances en IPv4 et IPv6<br>`/fr/documentation/comparer-les-performances-en-ipv4-et-ipv6` | visiteur | site:requete/(intro)<br>site:donnees/(intro)<br>interface:adm.form.targetIpHelp | `#requete` | fr |  | commandes exécutées |  |  |  |
| `cas-ttfb` | Expliquer un délai élevé avant le premier octet<br>`/fr/documentation/expliquer-un-delai-eleve-avant-le-premier-octet` | visiteur | site:requete/(intro)<br>interface:adm.form.targetIpHelp<br>site:indicateurs/p95<br>site:graphiques/(intro) | `#requete` | fr |  | commandes exécutées, écart avec curl mesuré |  |  | figure, TTFB élevé avant et après correction |
| `cas-intermittent` | Analyser une lenteur intermittente<br>`/fr/documentation/analyser-une-lenteur-intermittente` | visiteur | site:graphiques/Agrandir une période<br>site:graphiques/Déplacer et étirer la plage<br>site:graphiques/Statistiques de la sélection<br>admin:Santé de la plateforme | `#graphiques` | fr |  |  |  |  |  |
| `cas-comparaison` | Pourquoi deux outils donnent-ils des résultats différents ?<br>`/fr/documentation/pourquoi-deux-outils-donnent-ils-des-resultats-differents` | visiteur | site:requete/(intro)<br>admin:Proxy<br>site:administration/Surveillance<br>site:graphiques/Données brutes | `#requete` | fr |  | commandes exécutées |  |  |  |
| `cas-403` | Diagnostiquer les erreurs HTTP 403 et 429<br>`/fr/documentation/erreur-403-ou-429` | administration | site:reussite/(intro)<br>interface:adm.form.browserHeadersHelp | `#reussite` | fr |  |  |  |  |  |
| `cas-409` | L’ajout d’une URL est refusé<br>`/fr/documentation/ajout-d-une-url-refuse` | administration | site:fonctionnement/Domaines et URL<br>site:gestion/Page d’accueil<br>code:internal/httpapi/monitors.go | `#fonctionnement` | fr |  |  |  |  |  |
| `cas-maintenance-200` | Reconnaître une page de maintenance qui renvoie HTTP 200<br>`/fr/documentation/reconnaitre-une-page-de-maintenance-qui-renvoie-http-200` | visiteur | site:incidents/Maintenance<br>site:indicateurs/Maintenance<br>site:reussite/(intro)<br>interface:adm.form.expected | `#incidents` | fr |  |  |  |  | capture, contrôle réussi dont la page annonce une maintenance |
| `cas-page` | Examiner une réponse HTTP enregistrée<br>`/fr/documentation/examiner-une-reponse-http-enregistree` | visiteur | site:donnees/(intro)<br>site:administration/Données<br>admin:Conservation des données<br>site:reussite/(intro) | `#donnees` | fr |  |  |  |  | capture, réponse enregistrée d'un contrôle en échec |
| `cas-mesures-absentes` | Mesures absentes ou graphique interrompu<br>`/fr/documentation/mesures-absentes` | visiteur | site:graphiques/Données brutes<br>site:fonctionnement/Période et actualisation<br>admin:Fiabilité de la surveillance | `#graphiques` | fr |  |  |  |  |  |
| `cas-collecte` | La collecte est interrompue<br>`/fr/documentation/collecte-interrompue` | administration | site:fonctionnement/Période et actualisation<br>admin:Fiabilité de la surveillance | `#fonctionnement` | fr |  | service arrêté, base injoignable et mot de passe de base erroné |  |  |  |
| `cas-emails` | Les e-mails d’alerte n’arrivent pas<br>`/fr/documentation/e-mails-non-recus` | administration | site:mails/Configurer l’envoi<br>site:mails/S’abonner | `#mails` | fr |  | envoi impossible et message du journal |  |  |  |
| `diagnostic-plateforme` | Diagnostiquer la plateforme<br>`/fr/documentation/diagnostiquer-la-plateforme` | serveur | admin:Guide de diagnostic |  | fr |  |  |  |  |  |

### Glossaire et versions

| Identifiant | Page | Public | Sources | Ancienne section | Textes | Images | Essais | Tests | À vérifier | À illustrer |
|---|---|---|---|---|---|---|---|---|---|---|
| `glossaire-et-versions` | Glossaire et versions<br>`/fr/documentation/glossaire-et-versions` | rubrique |  |  | fr |  |  |  |  |  |
| `glossaire` | Glossaire<br>`/fr/documentation/glossaire` | visiteur | glossaire:docs/glossaire.md |  | fr |  |  |  |  |  |
| `versions` | Notes de version<br>`/fr/documentation/notes-de-version` | visiteur | changelog:CHANGELOG.md |  | fr |  |  |  | à compléter à chaque version publiée |  |

## Anciennes sections de la page unique

### #fonctionnement

L’ancien lien mène à « Découvrir ntwrkperf » (`/fr/documentation/decouvrir-ntwrkperf`).

| Sujet | Pages |
|---|---|
| Introduction | `decouvrir` |
| Checker | `decouvrir` |
| Base de données | `decouvrir` |
| API | `decouvrir` |
| Interface | `decouvrir` |
| Les pages | `visiter` |
| Domaine | `visiter` |
| URL | `visiter` |
| Incidents | `visiter` |
| Rapport | `visiter` |
| Administration | `visiter` |
| Période et actualisation | `visiter`, `absence-donnees`, `cas-mesures-absentes`, `cas-collecte` |
| Liens directs | `visiter` |
| Domaines et URL | `domaines-notions`, `cas-409` |
| Domaines | `affichages`, `carte` |

### #etats

L’ancien lien mène à « États d’une URL, d’un domaine et d’un groupe » (`/fr/documentation/etats`).

| Sujet | Pages |
|---|---|
| Introduction | `etats-url` |
| Barres d’historique | `historique` |

### #requete

L’ancien lien mène à « Une requête, phase par phase » (`/fr/documentation/requete-phase-par-phase`).

| Sujet | Pages |
|---|---|
| Également relevé | `premier-controle` |
| Code HTTP | `premier-controle` |
| Taille | `premier-controle`, `phase-telechargement` |
| Adresse IP | `premier-controle` |
| Serveur DNS | `premier-controle` |
| Introduction | `requete-phases`, `phase-dns`, `phase-tcp`, `proxy-connect`, `phase-tls`, `phase-ttfb`, `phase-telechargement`, `point-mesure`, `versions-http`, `redirections-http`, `famille-ip`, `duree-totale`, `precision-mesures`, `extremes`, `cas-lenteur`, `cas-redirections`, `cas-repartiteur`, `cas-proxy`, `cas-dns`, `cas-tls`, `cas-ip`, `cas-ttfb`, `cas-comparaison` |
| Certificat | `certificat-tls`, `cas-tls` |
| Certificat et TLS | `certificat-tls`, `cas-tls` |

### #reussite

L’ancien lien mène à « Valider la réponse » (`/fr/documentation/valider-la-reponse`).

| Sujet | Pages |
|---|---|
| Introduction | `premier-controle`, `reponse-valider`, `versions-http`, `cas-403`, `cas-maintenance-200`, `cas-page` |

### #indicateurs

L’ancien lien mène à « Indicateurs et graphiques » (`/fr/documentation/indicateurs-et-graphiques`).

| Sujet | Pages |
|---|---|
| Taille de la réponse | `phase-telechargement` |
| Disponibilité observée | `limites-sondage`, `disponibilite`, `couverture`, `absence-donnees` |
| Introduction | `limites-sondage`, `disponibilite` |
| Disponibilité | `limites-sondage`, `disponibilite` |
| Indisponibilité | `disponibilite` |
| Échecs | `disponibilite` |
| p95 | `p95`, `population-latences`, `cas-lenteur`, `cas-repartiteur`, `cas-ttfb` |
| p99 | `p95`, `population-latences` |
| Minimum, maximum | `p95`, `population-latences` |
| Médiane | `moyennes` |
| Moyenne | `moyennes` |
| Moyenne tronquée | `moyennes` |
| Valeurs estimées (≈) | `agregats`, `extremes` |
| Période de calcul | `agregats`, `extremes` |
| Maintenance | `maintenance-detectee`, `cas-maintenance-200` |
| Maintenance planifiée | `maintenance-effets` |

### #graphiques

L’ancien lien mène à « Lire le graphique de latence » (`/fr/documentation/lire-le-graphique-de-latence`).

| Sujet | Pages |
|---|---|
| Données brutes | `precision-mesures`, `donnees-brutes`, `absence-donnees`, `cas-comparaison`, `cas-mesures-absentes` |
| Introduction | `graphique-latence`, `cas-lenteur`, `cas-repartiteur`, `cas-ttfb` |
| Tranches | `graphique-latence` |
| Minimum, Moyenne, Maximum | `graphique-latence` |
| p95 et moyenne tronquée | `graphique-latence` |
| Zoom vertical | `graphique-latence` |
| Survol | `graphique-latence` |
| Légende | `graphique-latence` |
| Ligne orange | `graphique-latence` |
| Agrandir une période | `zoom-selection`, `cas-intermittent` |
| Déplacer et étirer la plage | `zoom-selection`, `cas-intermittent` |
| Statistiques de la sélection | `zoom-selection`, `cas-intermittent` |
| Maintenance | `maintenance-effets` |

### #incidents

L’ancien lien mène à « Incidents et alertes » (`/fr/documentation/incidents-et-alertes`).

| Sujet | Pages |
|---|---|
| Introduction | `alertes-plusieurs-url`, `incident-cycle`, `notifications-site` |
| Maintenance planifiée | `population-latences`, `maintenance-effets` |
| Panne | `incident-cycle` |
| Lenteur | `incident-cycle`, `seuils` |
| Maintenance | `maintenance-detectee`, `cas-maintenance-200` |

### #mails

L’ancien lien mène à « S’abonner aux alertes par e-mail » (`/fr/documentation/s-abonner-aux-alertes`).

| Sujet | Pages |
|---|---|
| Introduction | `abonnement-email`, `certificats-domaines` |
| S’abonner | `abonnement-email`, `cas-emails` |
| Configurer l’envoi | `envoi-email`, `cas-emails` |

### #gestion

L’ancien lien mène à « Domaines et URL » (`/fr/documentation/domaines-et-url`).

| Sujet | Pages |
|---|---|
| Ajouter | `url-ajouter` |
| Introduction | `url-ajouter`, `espaces` |
| Modifier | `url-modifier` |
| Mettre en pause | `url-modifier` |
| Supprimer | `url-modifier` |
| Page d’accueil | `page-accueil`, `cas-409` |
| Icône du domaine | `page-accueil` |
| Maintenance | `maintenance-planifier` |
| Exporter | `export-csv` |

### #administration

L’ancien lien mène à « Comptes et administration » (`/fr/documentation/comptes-et-administration`).

| Sujet | Pages |
|---|---|
| Introduction | `variables-env` |
| Mode du site | `mode-site` |
| Interne | `mode-site` |
| Public | `mode-site` |
| Site public | `mode-site` |
| Mettre le site en ligne | `mettre-en-ligne` |
| Surveillance | `url-authentification`, `valeurs-defaut`, `point-mesure`, `proxy-sortie`, `dns-serveur`, `cas-proxy`, `cas-dns`, `cas-comparaison` |
| Groupes | `groupes-creer` |
| Notifications | `seuils` |
| Données | `conservation`, `cas-page` |
| Adresse secrète | `acces-admin` |
| Connexion | `acces-admin` |
| Accès et sécurité | `acces-admin` |
| Contenu | `tableau-bord` |
| Langues | `langue-site` |
| Exploitation | `sante` |

### #api

L’ancien lien mène à « API REST » (`/fr/documentation/api-rest`).

| Sujet | Pages |
|---|---|
| Écriture | `requete-parametres`, `url-import-csv`, `redirections-http`, `api-masse`, `api-ref-url`, `api-ref-groupes`, `api-ref-maintenances`, `api-ref-abonnements`, `api-ref-plateforme`, `api-ref-reseau`, `api-ref-donnees`, `api-ref-surveillance`, `api-ref-identifiants` |
| Introduction | `api-premier-appel` |
| Adresse | `api-premier-appel` |
| Format | `api-premier-appel` |
| Lecture | `api-premier-appel`, `api-periodes`, `api-ref-url`, `api-ref-mesures`, `api-ref-domaines`, `api-ref-groupes`, `api-ref-incidents`, `api-ref-comptes`, `api-ref-plateforme`, `api-ref-reseau`, `api-ref-donnees`, `api-ref-surveillance`, `api-ref-identifiants`, `api-ref-exploitation` |
| Authentification | `api-authentification` |
| Clé personnelle | `api-authentification` |
| Période | `api-periodes` |
| Choisir la période | `api-periodes` |
| Erreurs | `api-erreurs` |
| Scripts d’exemple | `api-recettes` |
| Champs principaux | `api-ref-url`, `api-ref-mesures`, `api-ref-domaines` |

### #donnees

L’ancien lien mène à « Conservation des mesures et des pages reçues » (`/fr/documentation/conservation-des-donnees`).

| Sujet | Pages |
|---|---|
| Introduction | `phase-dns`, `famille-ip`, `agregats`, `extremes`, `conservation`, `dns-serveur`, `cas-dns`, `cas-ip`, `cas-page` |

## Titres d’ADMIN.md et d’INSTALL.md

Ces deux guides restent dans le dépôt. Les pages du site reprennent leurs sujets et y renvoient pour le reste.

### ADMIN.md

| Titre | Pages |
|---|---|
| Espaces personnels | `compte-creer`, `espaces` |
| Inscription libre, Google et Microsoft | `compte-creer`, `inscription` |
| Public ou interne | `mode-site` |
| Groupes | `groupes-creer` |
| Sous-groupes | `groupes-creer` |
| Alertes d'un groupe | `regles-et-ou` |
| Dépendances entre groupes | `dependances`, `carte` |
| Affichages | `affichages` |
| Affichage par groupe | `affichages` |
| Proxy | `proxy-connect`, `point-mesure`, `proxy-sortie`, `cas-proxy`, `cas-comparaison` |
| Santé de la plateforme | `limites-sondage`, `couverture`, `absence-donnees`, `sante`, `api-ref-exploitation`, `cas-intermittent` |
| Alertes | `seuils`, `certificats-domaines` |
| Mails et abonnés | `abonnement-email` |
| Connecteurs | `connecteurs`, `webhook`, `tickets` |
| Fiabilité de la surveillance | `alertes-systeme`, `cas-mesures-absentes`, `cas-collecte` |
| Alertes internes | `alertes-systeme` |
| Maintenance planifiée | `maintenance-planifier` |
| Conservation des données | `conservation`, `cas-page` |
| Accès et sécurité | `acces-admin` |
| Ce que contient l'administration | `reglages` |
| Tableau de bord | `tableau-bord` |
| Comptes | `comptes-droits` |
| Langues | `langue-site` |
| Version et état | `sante` |
| Dictionnaire des métriques | `metriques` |
| Seuils | `metriques` |
| Journaux | `journaux` |
| Clé d'API et scripts | `api-authentification` |
| Guide de diagnostic | `diagnostic-plateforme` |

### INSTALL.md

| Titre | Pages |
|---|---|
| Installation | `prerequis` |
| 1. Récupérer le code | `installer-docker` |
| 2. Créer le fichier de configuration | `installer-docker` |
| 3. Démarrer | `installer-docker` |
| 4. Ajouter une première URL | `installer-docker` |
| Réglages du fichier .env | `variables-env` |
| 5. Mettre en ligne (facultatif) | `mettre-en-ligne` |
| Mettre à jour | `mettre-a-jour` |
| 6. Alertes par mail (facultatif) | `envoi-email` |
| Journaux | `journaux` |
| Mémoire de PostgreSQL | `base-donnees` |
| Sauvegarder | `sauvegarde` |
| Restaurer | `sauvegarde` |

## Routes de l’API

| Route | Catégorie | Statut | Page et ancre, ou raison |
|---|---|---|---|
| `GET /api/overview` | publique | documentée | `api-ref-domaines`, `#get-api-overview` |
| `GET /api/domains` | publique | documentée | `api-ref-domaines`, `#get-api-domains` |
| `GET /api/domains/series` | publique | documentée | `api-ref-domaines`, `#get-api-domains-series` |
| `GET /api/domains/stats` | publique | documentée | `api-ref-domaines`, `#get-api-domains-stats` |
| `GET /api/domains/{id}` | publique | documentée | `api-ref-domaines`, `#get-api-domains-id` |
| `GET /api/domains/{id}/stats` | publique | documentée | `api-ref-domaines`, `#get-api-domains-id-stats` |
| `GET /api/domains/{id}/series` | publique | documentée | `api-ref-domaines`, `#get-api-domains-id-series` |
| `GET /api/domains/{id}/icon` | publique | documentée | `api-ref-domaines`, `#get-api-domains-id-icon` |
| `GET /api/domains/{id}/tls` | publique | documentée | `api-ref-domaines`, `#get-api-domains-id-tls` |
| `GET /api/groups` | publique | documentée | `api-ref-groupes`, `#get-api-groups` |
| `GET /api/groups/overview` | publique | documentée | `api-ref-groupes`, `#get-api-groups-overview` |
| `GET /api/groups/series` | publique | documentée | `api-ref-groupes`, `#get-api-groups-series` |
| `GET /api/groups/incidents` | publique | documentée | `api-ref-incidents`, `#get-api-groups-incidents` |
| `GET /api/groups/dependencies` | publique | documentée | `api-ref-groupes`, `#get-api-groups-dependencies` |
| `GET /api/monitors` | publique | documentée | `api-ref-url`, `#get-api-monitors` |
| `GET /api/monitors/{id}` | publique | documentée | `api-ref-url`, `#get-api-monitors-id` |
| `GET /api/monitors/{id}/checks` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-checks` |
| `GET /api/monitors/{id}/checks/{check}/trace` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-checks-check-trace` |
| `GET /api/monitors/{id}/export` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-export` |
| `GET /api/monitors/{id}/stats` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-stats` |
| `GET /api/monitors/{id}/series` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-series` |
| `GET /api/monitors/{id}/errors` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-errors` |
| `GET /api/monitors/{id}/codes` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-codes` |
| `GET /api/monitors/{id}/tls` | publique | documentée | `api-ref-mesures`, `#get-api-monitors-id-tls` |
| `GET /api/monitors/{id}/alert` | publique | documentée | `api-ref-url`, `#get-api-monitors-id-alert` |
| `GET /api/incidents` | publique | documentée | `api-ref-incidents`, `#get-api-incidents` |
| `POST /api/subscriptions` | publique | documentée | `api-ref-abonnements`, `#post-api-subscriptions` |
| `GET /api/subscription` | publique | documentée | `api-ref-abonnements`, `#get-api-subscription` |
| `POST /api/subscription/confirm` | publique | documentée | `api-ref-abonnements`, `#post-api-subscription-confirm` |
| `POST /api/subscription/unsubscribe` | publique | documentée | `api-ref-abonnements`, `#post-api-subscription-unsubscribe` |
| `POST /api/subscription/language` | publique | documentée | `api-ref-abonnements`, `#post-api-subscription-language` |
| `GET /api/site` | publique | documentée | `api-ref-plateforme`, `#get-api-site` |
| `POST /api/probe` | authentifiee | documentée | `api-ref-url`, `#post-api-probe` |
| `POST /api/monitors` | authentifiee | documentée | `api-ref-url`, `#post-api-monitors` |
| `PATCH /api/monitors/{id}` | authentifiee | documentée | `api-ref-url`, `#patch-api-monitors-id` |
| `DELETE /api/monitors/{id}` | authentifiee | documentée | `api-ref-url`, `#delete-api-monitors-id` |
| `POST /api/monitors/{id}/poll` | authentifiee | documentée | `api-ref-url`, `#post-api-monitors-id-poll` |
| `GET /api/monitors/{id}/settings` | authentifiee | documentée | `api-ref-url`, `#get-api-monitors-id-settings` |
| `GET /api/monitors/{id}/maintenance` | authentifiee | documentée | `api-ref-maintenances`, `#get-api-monitors-id-maintenance` |
| `POST /api/monitors/{id}/maintenance` | authentifiee | documentée | `api-ref-maintenances`, `#post-api-monitors-id-maintenance` |
| `POST /api/monitors/{id}/maintenance/preview` | authentifiee | documentée | `api-ref-maintenances`, `#post-api-monitors-id-maintenance-preview` |
| `PATCH /api/monitors/{id}/maintenance/{series}` | authentifiee | documentée | `api-ref-maintenances`, `#patch-api-monitors-id-maintenance-series` |
| `DELETE /api/monitors/{id}/maintenance/{series}` | authentifiee | documentée | `api-ref-maintenances`, `#delete-api-monitors-id-maintenance-series` |
| `POST /api/monitors/{id}/maintenance/{series}/suspend` | authentifiee | documentée | `api-ref-maintenances`, `#post-api-monitors-id-maintenance-series-suspend` |
| `POST /api/monitors/{id}/maintenance/{series}/resume` | authentifiee | documentée | `api-ref-maintenances`, `#post-api-monitors-id-maintenance-series-resume` |
| `POST /api/monitors/{id}/maintenance/{series}/stop` | authentifiee | documentée | `api-ref-maintenances`, `#post-api-monitors-id-maintenance-series-stop` |
| `PATCH /api/monitors/{id}/maintenance/{series}/occurrences/{start}` | authentifiee | documentée | `api-ref-maintenances`, `#patch-api-monitors-id-maintenance-series-occurrences-start` |
| `GET /api/spaces` | authentifiee | documentée | `api-ref-comptes`, `#get-api-spaces` |
| `GET /api/spaces/{id}/members` | authentifiee | documentée | `api-ref-comptes`, `#get-api-spaces-id-members` |
| `POST /api/spaces/{id}/members` | authentifiee | documentée | `api-ref-comptes`, `#post-api-spaces-id-members` |
| `PATCH /api/spaces/{id}/members/{user}` | authentifiee | documentée | `api-ref-comptes`, `#patch-api-spaces-id-members-user` |
| `DELETE /api/spaces/{id}/members/{user}` | authentifiee | documentée | `api-ref-comptes`, `#delete-api-spaces-id-members-user` |
| `PATCH /api/domains/{id}` | authentifiee | documentée | `api-ref-domaines`, `#patch-api-domains-id` |
| `DELETE /api/domains/{id}` | authentifiee | documentée | `api-ref-domaines`, `#delete-api-domains-id` |
| `GET /api/auth/account` | authentifiee | exclue | raison « compte » |
| `GET /api/auth/keys` | authentifiee | documentée | `api-ref-comptes`, `#get-api-auth-keys` |
| `POST /api/auth/keys` | authentifiee | documentée | `api-ref-comptes`, `#post-api-auth-keys` |
| `DELETE /api/auth/keys/{id}` | authentifiee | documentée | `api-ref-comptes`, `#delete-api-auth-keys-id` |
| `POST /api/auth/password` | authentifiee | exclue | raison « compte » |
| `POST /api/auth/profile` | authentifiee | exclue | raison « compte » |
| `GET /api/auth/subscriptions` | authentifiee | exclue | raison « compte » |
| `PUT /api/auth/subscriptions` | authentifiee | exclue | raison « compte » |
| `POST /api/auth/preferences` | authentifiee | exclue | raison « compte » |
| `POST /api/auth/views` | authentifiee | exclue | raison « compte » |
| `DELETE /api/auth/account` | authentifiee | exclue | raison « compte » |
| `POST /api/favicon` | administrative | documentée | `api-ref-url`, `#post-api-favicon` |
| `GET /api/groups/alerts` | administrative | documentée | `api-ref-groupes`, `#get-api-groups-alerts` |
| `POST /api/groups/dependencies` | administrative | documentée | `api-ref-groupes`, `#post-api-groups-dependencies` |
| `PATCH /api/groups/dependencies/{id}` | administrative | documentée | `api-ref-groupes`, `#patch-api-groups-dependencies-id` |
| `DELETE /api/groups/dependencies/{id}` | administrative | documentée | `api-ref-groupes`, `#delete-api-groups-dependencies-id` |
| `PUT /api/groups/{id}/alerts` | administrative | documentée | `api-ref-groupes`, `#put-api-groups-id-alerts` |
| `POST /api/groups` | administrative | documentée | `api-ref-groupes`, `#post-api-groups` |
| `PATCH /api/groups/{id}` | administrative | documentée | `api-ref-groupes`, `#patch-api-groups-id` |
| `DELETE /api/groups/{id}` | administrative | documentée | `api-ref-groupes`, `#delete-api-groups-id` |
| `PUT /api/groups/{id}/domains` | administrative | documentée | `api-ref-groupes`, `#put-api-groups-id-domains` |
| `PUT /api/groups/{id}/parent` | administrative | documentée | `api-ref-groupes`, `#put-api-groups-id-parent` |
| `PUT /api/monitors/{id}/alert` | administrative | documentée | `api-ref-url`, `#put-api-monitors-id-alert` |
| `GET /api/maintenance/next` | administrative | documentée | `api-ref-maintenances`, `#get-api-maintenance-next` |
| `GET /api/subscribers` | administrative | documentée | `api-ref-abonnements`, `#get-api-subscribers` |
| `PATCH /api/subscribers/{id}` | administrative | documentée | `api-ref-abonnements`, `#patch-api-subscribers-id` |
| `DELETE /api/subscribers/{id}` | administrative | documentée | `api-ref-abonnements`, `#delete-api-subscribers-id` |
| `GET /api/settings/logs` | administrative | documentée | `api-ref-donnees`, `#get-api-settings-logs` |
| `PUT /api/settings/logs` | administrative | documentée | `api-ref-donnees`, `#put-api-settings-logs` |
| `DELETE /api/settings/logs` | administrative | documentée | `api-ref-donnees`, `#delete-api-settings-logs` |
| `GET /api/logs/preview` | administrative | documentée | `api-ref-exploitation`, `#get-api-logs-preview` |
| `GET /api/logs/download` | administrative | documentée | `api-ref-exploitation`, `#get-api-logs-download` |
| `GET /api/settings/proxy` | administrative | documentée | `api-ref-reseau`, `#get-api-settings-proxy` |
| `PUT /api/settings/proxy` | administrative | documentée | `api-ref-reseau`, `#put-api-settings-proxy` |
| `DELETE /api/settings/proxy` | administrative | documentée | `api-ref-reseau`, `#delete-api-settings-proxy` |
| `POST /api/settings/proxy/test` | administrative | documentée | `api-ref-reseau`, `#post-api-settings-proxy-test` |
| `GET /api/settings/mail` | administrative | documentée | `api-ref-reseau`, `#get-api-settings-mail` |
| `PUT /api/settings/mail` | administrative | documentée | `api-ref-reseau`, `#put-api-settings-mail` |
| `DELETE /api/settings/mail` | administrative | documentée | `api-ref-reseau`, `#delete-api-settings-mail` |
| `POST /api/settings/mail/test` | administrative | documentée | `api-ref-reseau`, `#post-api-settings-mail-test` |
| `GET /api/credentials` | administrative | documentée | `api-ref-identifiants`, `#get-api-credentials` |
| `POST /api/credentials` | administrative | documentée | `api-ref-identifiants`, `#post-api-credentials` |
| `PATCH /api/credentials/{id}` | administrative | documentée | `api-ref-identifiants`, `#patch-api-credentials-id` |
| `DELETE /api/credentials/{id}` | administrative | documentée | `api-ref-identifiants`, `#delete-api-credentials-id` |
| `GET /api/channels` | administrative | documentée | `api-ref-abonnements`, `#get-api-channels` |
| `POST /api/channels` | administrative | documentée | `api-ref-abonnements`, `#post-api-channels` |
| `POST /api/channels/test` | administrative | documentée | `api-ref-abonnements`, `#post-api-channels-test` |
| `PATCH /api/channels/{id}` | administrative | documentée | `api-ref-abonnements`, `#patch-api-channels-id` |
| `DELETE /api/channels/{id}` | administrative | documentée | `api-ref-abonnements`, `#delete-api-channels-id` |
| `PUT /api/settings/site` | administrative | documentée | `api-ref-plateforme`, `#put-api-settings-site` |
| `GET /api/admin/stats` | administrative | documentée | `api-ref-exploitation`, `#get-api-admin-stats` |
| `GET /api/admin/dashboard` | administrative | exclue | raison « tableau » |
| `GET /api/admin/system` | administrative | documentée | `api-ref-exploitation`, `#get-api-admin-system` |
| `GET /api/admin/tables` | administrative | documentée | `api-ref-exploitation`, `#get-api-admin-tables` |
| `GET /api/admin/platform` | administrative | documentée | `api-ref-exploitation`, `#get-api-admin-platform` |
| `GET /api/settings/platform` | administrative | documentée | `api-ref-plateforme`, `#get-api-settings-platform` |
| `PUT /api/settings/platform` | administrative | documentée | `api-ref-plateforme`, `#put-api-settings-platform` |
| `GET /api/settings/dns` | administrative | documentée | `api-ref-reseau`, `#get-api-settings-dns` |
| `PUT /api/settings/dns` | administrative | documentée | `api-ref-reseau`, `#put-api-settings-dns` |
| `GET /api/settings/traces` | administrative | documentée | `api-ref-donnees`, `#get-api-settings-traces` |
| `PUT /api/settings/traces` | administrative | documentée | `api-ref-donnees`, `#put-api-settings-traces` |
| `GET /api/settings/retention` | administrative | documentée | `api-ref-donnees`, `#get-api-settings-retention` |
| `PUT /api/settings/retention` | administrative | documentée | `api-ref-donnees`, `#put-api-settings-retention` |
| `DELETE /api/settings/retention` | administrative | documentée | `api-ref-donnees`, `#delete-api-settings-retention` |
| `GET /api/settings/alerts` | administrative | documentée | `api-ref-surveillance`, `#get-api-settings-alerts` |
| `PUT /api/settings/alerts` | administrative | documentée | `api-ref-surveillance`, `#put-api-settings-alerts` |
| `DELETE /api/settings/alerts` | administrative | documentée | `api-ref-surveillance`, `#delete-api-settings-alerts` |
| `POST /api/monitors/alerts` | administrative | documentée | `api-ref-url`, `#post-api-monitors-alerts` |
| `GET /api/settings/defaults` | administrative | documentée | `api-ref-surveillance`, `#get-api-settings-defaults` |
| `PUT /api/settings/defaults` | administrative | documentée | `api-ref-surveillance`, `#put-api-settings-defaults` |
| `DELETE /api/settings/defaults` | administrative | documentée | `api-ref-surveillance`, `#delete-api-settings-defaults` |
| `GET /api/settings/accounts` | administrative | documentée | `api-ref-plateforme`, `#get-api-settings-accounts` |
| `PUT /api/settings/accounts` | administrative | documentée | `api-ref-plateforme`, `#put-api-settings-accounts` |
| `GET /api/users` | administrative | documentée | `api-ref-comptes`, `#get-api-users` |
| `POST /api/users` | administrative | documentée | `api-ref-comptes`, `#post-api-users` |
| `PATCH /api/users/{id}` | administrative | documentée | `api-ref-comptes`, `#patch-api-users-id` |
| `DELETE /api/users/{id}` | administrative | documentée | `api-ref-comptes`, `#delete-api-users-id` |
| `POST /api/users/{id}/invite` | administrative | documentée | `api-ref-comptes`, `#post-api-users-id-invite` |
| `GET /api/user-groups` | administrative | documentée | `api-ref-comptes`, `#get-api-user-groups` |
| `POST /api/user-groups` | administrative | documentée | `api-ref-comptes`, `#post-api-user-groups` |
| `PATCH /api/user-groups/{id}` | administrative | documentée | `api-ref-comptes`, `#patch-api-user-groups-id` |
| `DELETE /api/user-groups/{id}` | administrative | documentée | `api-ref-comptes`, `#delete-api-user-groups-id` |
| `GET /health` | interne | documentée | `api-ref-exploitation`, `#get-health` |
| `POST /api/logs/ingest` | interne | exclue | raison « journaux » |
| `POST /api/auth/login` | interne | exclue | raison « session » |
| `POST /api/auth/register` | interne | exclue | raison « inscription » |
| `POST /api/auth/oidc/start` | interne | exclue | raison « oidc » |
| `POST /api/auth/oidc/callback` | interne | exclue | raison « oidc » |
| `POST /api/auth/logout` | interne | exclue | raison « session » |
| `GET /api/auth/me` | interne | exclue | raison « session » |
| `GET /api/auth/invite` | interne | exclue | raison « inscription » |
| `POST /api/auth/invite/accept` | interne | exclue | raison « inscription » |

### Raisons des exclusions

| Raison | Explication |
|---|---|
| session | Ouvre, lit ou ferme la session du navigateur. Le site traite lui-même cette adresse et pose un cookie. Un script utilise une clé. |
| inscription | Étape de l’inscription ou de l’invitation, que la personne accomplit sur une page du site. Le guide « Créer un compte » décrit cette page. |
| oidc | Échange entre le serveur web et l’API pendant une connexion avec Google ou Microsoft. Le site répond 405 à cette adresse. |
| compte | Réglage de « Mon compte » ou de « Mes abonnements ». Seule la session du navigateur convient, aucune clé n’est acceptée, et ces deux pages permettent déjà de tout régler. |
| journaux | Le serveur web y dépose ses propres journaux. Le site ne relaie pas cette adresse et un script n’a rien à y envoyer. |
| tableau | Compose une seule page, le tableau de bord de l’administration. Ses champs suivent l’affichage de cette page et peuvent changer avec elle. Un script lit les incidents, les URL et la santé de la plateforme avec leurs propres routes, qui sont documentées. |
