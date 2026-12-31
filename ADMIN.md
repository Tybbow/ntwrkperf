# Administration

[Français](#français) · [English](#english)

## Français

Ce guide décrit l'espace d'administration de ntwrkperf : ce qu'il contient, chaque thème des paramètres, les alertes et la conservation des données. L'installation et le fichier `.env` sont dans [INSTALL.md](INSTALL.md). La page **Documentation** du site explique les mesures, les graphiques et l'API.

![Paramètres de l'administration : six cartes, Surveillance, Notifications, Site public, Données, Accès et sécurité, Exploitation](docs/captures/parametres.png)

### Accès et sécurité

L'espace d'administration est à l'adresse `/<ADMIN_PATH>`. Cette adresse n'est liée depuis aucune page et ne figure pas dans `robots.txt`. Toute autre adresse reçoit une erreur 404 : c'est une première protection, qui double celle du mot de passe.

- **Connexion** : `ADMIN_PASSWORD` seul. Après 5 erreurs, elle est bloquée un quart d'heure.
- **Session** : 8 heures, avec un cookie `HttpOnly` et `SameSite=Strict`, limité à l'espace d'administration. Changer `ADMIN_PASSWORD` ou `API_KEY` ferme toutes les sessions, et un redémarrage du service web aussi (une session fermée ne redevient jamais valable).
- **Écritures** : acceptées seulement depuis les pages du site (contrôle `Origin` en plus du cookie). Les pages publiques n'ont aucun bouton d'écriture.
- **Sur Internet** : placez un serveur HTTPS devant le site, pour que le mot de passe ne circule jamais en clair (voir [INSTALL.md](INSTALL.md), étape 5).

### Ce que contient l'administration

- **Tableau de bord** : l'état de la collecte, les incidents à traiter, les maintenances détectées et les groupes affectés (voir ci-dessous).
- **URL surveillées** : ajouter, modifier, mettre en pause, supprimer. Chaque URL a ses cases **Panne** et **Lenteur**, avec une case « tout cocher » en tête de chaque colonne. « Mettre en pause » et « Supprimer » sont dans le menu « ⋯ » de la ligne et sur la page de modification de l’URL. Toute suppression ou réinitialisation demande confirmation sur place.
- **Groupes** : réunir des domaines sous un nom (voir plus bas).
- **Paramètres** : le sommaire ci-dessus, six cartes sur deux rangées, puis une page par réglage avec son aide à droite. Les réglages qui viennent du `.env` sont affichés en lecture seule. Les autres s'appliquent en quelques secondes, sans redémarrage.

| Thème | Pages | Ce qu'on y règle |
|---|---|---|
| Surveillance | Identifiants, Valeurs par défaut, Résolution DNS, Proxy | Ce qui concerne les cibles suivies. Les identifiants des URL protégées (Basic, Bearer ou en-tête), chiffrés dans la base avec AES-256-GCM et `SECRETS_KEY`, jamais réaffichés. Changer une valeur met à jour toutes les URL qui l'utilisent. Après une redirection, l'identifiant, les en-têtes et le corps d'une URL ne sont envoyés qu'avec le même protocole, le même hôte et le même port. Les valeurs par défaut d'une nouvelle URL (fréquence, délai, redirections, périmètre de la mesure, alertes), les mêmes dans l'administration, dans **Mes URL** et dans l'API. À l'origine, les redirections sont suivies et le parcours complet est mesuré. Sur la même page, le nombre maximal de redirections s'applique à toutes les URL, existantes comprises : 9 par défaut, soit 10 requêtes par contrôle, réglable de 1 à 10. Le serveur DNS principal et jusqu'à deux serveurs de secours, qui l'emportent sur `DNS_SERVER`. Le proxy de sortie (voir Proxy). |
| Notifications | Alertes, Alertes par groupe, Envoi des e-mails, Connecteurs, Abonnés | Les réglages communs des alertes (voir plus bas), les règles de chaque groupe, le serveur SMTP avec un e-mail de test, les connecteurs de messagerie et la liste des abonnés. |
| Site public | Mode du site, Langue du site, Affichages, Adresse et référencement | Le mode Public ou Interne (voir plus bas), la langue par défaut, les affichages de la liste et la couche des dépendances de la carte, l'adresse publique, `robots.txt` et `sitemap.xml`. |
| Données | Base de données, Pages gardées | La taille de chaque table, la durée de conservation des mesures et celle des pages gardées (voir plus bas). |
| Accès et sécurité | Accès à l'administration, Inscription et connexion, Comptes, Groupes d'utilisateurs, Clés et chiffrement | Qui entre et avec quels droits : la session et les essais de mot de passe, l'inscription libre et la connexion par Google ou Microsoft, les comptes et leurs groupes (voir Comptes), la présence des clés (jamais leur valeur). |
| Exploitation | Utilisation de la plateforme, Santé de la plateforme, Journaux, Version et état | Ce que consomment le site et chaque espace personnel (voir Utilisation de la plateforme). Le fonctionnement de ntwrkperf lui-même : repérer une anomalie (service de collecte, base de données, tâches de fond, envois, API, ressources), lire les journaux et préparer l'archive pour le support, puis vérifier la version installée et le dernier signal du service de collecte. |

### Maintenance planifiée

Dans **URL surveillées**, chaque ligne a, dans cet ordre, **Modifier · Maintenance · Alerte · Supprimer · Mettre en pause**. **Maintenance** ouvre `/<espace>/urls/<id>/maintenance` : plage en cours, prochaines occurrences, séries, historique paginé et **Créer une maintenance**.

- *Droits* : l'administration et les comptes qui gèrent l'URL, lecture comprise. Le nom et le commentaire ne sont jamais publiés ni journalisés.
- *Ponctuelle ou récurrente* : début immédiat ou daté, durée ou date de fin. Une série est quotidienne, hebdomadaire (plusieurs jours) ou mensuelle (jour du mois ou rang d'un jour), sans fin, jusqu'à une date ou après N occurrences. L'aperçu donne les cinq prochaines occurrences, calculées par le serveur comme à l'exécution.
- *Heures* : la règle garde son fuseau IANA et l'heure locale de début, la durée écoulée est fixe. Une heure qui n'existe pas (passage à l'heure d'été) est refusée pour une plage ponctuelle, avec une proposition, et sautée pour une série. Une heure répétée ne s'exécute qu'au premier passage. Un mois sans le jour demandé est sauté. Le fuseau proposé est celui du navigateur (les espaces n'en ont pas).
- *Deux modes* : **continuer les contrôles sans envoyer d'alertes** (les mesures restent) ou **suspendre les contrôles** (aucune requête, aucun contrôle inventé, pas de rattrapage). Si plusieurs plages sont actives, la suspension l'emporte.
- *Alertes et incidents* : ni incident, ni alerte de panne ou de lenteur, ni rétablissement pour l'URL pendant la plage, et rien n'est rejoué après. Un incident ouvert le reste jusqu'à une nouvelle mesure concluante. Les alertes de certificat, de nom de domaine et de plateforme ne sont pas coupées. Les mesures faites pendant une plage ne déclenchent pas d'incident de groupe, mais la panne d'une autre URL du groupe alerte normalement.
- *Affichage* : violet dans toutes les vues et les barres d'historique. Après la plage, l'URL est « en attente du prochain contrôle » tant qu'aucune mesure n'est arrivée. La pause manuelle reste prioritaire.
- *Indicateurs* : un contrôle réalisé pendant une plage compte en maintenance, quel que soit son résultat (un 503 n'est pas compté comme un échec). Son code et son erreur restent enregistrés. Les latences des réponses réussies se calculent comme d'habitude. Suspendus, les contrôles ne sont pas attendus par la couverture de la collecte.
- *Précision* : les bornes comptent à la minute, et le collecteur les juge au départ de chaque contrôle. Une nouvelle plage est prise en compte en 10 secondes au plus. Une requête déjà partie va à son terme et garde le contexte de son départ.

### Tableau de bord

![Tableau de bord : collecte opérationnelle, quatre compteurs, incidents à traiter, maintenances, groupes à examiner, activité sur 24 h et exploitation](docs/captures/tableau-de-bord.png)

Le tableau de bord répond en quelques secondes à trois questions : la collecte fonctionne-t-elle, quels services demandent une intervention, quelles URL sont en maintenance. Les anomalies présentes passent avant l'historique.

- *Droits* : l'administration. Une seule lecture côté serveur (`GET /api/admin/dashboard`, réservée à l'administration) porte tous les chiffres : aucune donnée secrète (identifiants d'envoi, mot de maintenance, contenu d'une réponse) n'en sort.
- *Étapes* : ouvrez l'administration (le tableau de bord est la page d'accueil). Lisez la ligne d'état sous le titre, puis le bandeau rouge ou orange s'il y en a un, puis les quatre volets (leur ligne dit s'il y a quelque chose à voir), et ouvrez **Incidents à traiter**. Un clic sur « Ouvrir la fiche » ou « Voir le groupe » mène à l’objet concerné, dans l’administration. Les liens marqués d’une flèche ↗ mènent au site public.
- *Résultat attendu* : en situation normale, « Collecte opérationnelle » et « Aucun incident ouvert » sur la ligne du volet. Le dernier retour à la normale se lit sur le volet « Derniers rétablissements ».

**L'état de la collecte** distingue trois instants : la dernière mesure reçue, le dernier signal du service de collecte et la dernière actualisation de l'écran (toutes les 30 secondes). Une nouvelle réponse de l'API ne prouve pas qu'une nouvelle mesure est arrivée : l'état vient de la santé de la plateforme (signal du service : en retard après 45 secondes, arrêté après 3 minutes) et de l'âge de la dernière mesure (trois fois la fréquence de l'URL la plus rapide, 2 minutes au moins, plus une minute). Quand la collecte est interrompue, en retard ou en démarrage, un bandeau donne l'heure du dernier résultat fiable et renvoie vers **Santé de la plateforme**. Les blocs gardent leurs dernières valeurs avec la mention « Données anciennes » : le tableau de bord n'écrit jamais « Aucun incident ouvert » à partir de valeurs périmées.

**Les quatre compteurs** disent chacun ce qu'ils comptent :

| Bloc | Ce qui est compté | Un clic mène à |
|---|---|---|
| URL surveillées | Les URL, chacune dans un seul état (en ligne, lente, en échec, sans données, en pause), et les domaines distincts. « Dont N en maintenance » est un attribut des URL en ligne, pas un état de plus : il ne s'additionne pas. | La liste des URL, filtrée par état (en échec, lentes, en pause, en maintenance). |
| Groupes affectés | Les groupes évalués, sans « Sans groupe » : combien sont en échec ou lents selon leurs règles ET / OU, racines et sous-groupes distingués. Une URL rangée dans trois groupes reste une seule URL dans le bilan des URL. | La liste des groupes à examiner, plus bas. |
| Incidents ouverts | Le stock actuel : incidents d'URL et incidents de groupes, séparés. « N incidents ouverts au cours des dernières 24 h » est un autre nombre (ouverts pendant la période, résolus ou non). | La liste des incidents à traiter (même total), et la page publique des incidents ouverts. |
| Maintenance | Les URL en maintenance planifiée ou dont la dernière mesure a détecté la maintenance, chacune comptée une fois (voir ci-dessous). | La liste des URL en maintenance. |

**Les incidents à traiter** sont rangés par gravité (panne avant lenteur), puis par ancienneté, dans un ordre stable. Chaque ligne donne l'objet, l'état, le dernier constat (code HTTP et erreur de la dernière mesure, phases au-delà de leur seuil, ou membres touchés d'un groupe) et la durée **depuis l'ouverture de l'incident** (le premier échec observé peut être antérieur). Un incident ouvert depuis plus de 24 h y figure. Les **signaux à surveiller** sont à part et ne comptent pas parmi les incidents ouverts : une URL en échec dont l'incident n'est pas encore ouvert (par exemple « 2 échecs consécutifs sur 3 requis »), ou dont les alertes sont coupées.

**La maintenance détectée** est celle que le moteur a reconnue à la dernière mesure, même avec un code HTTP 200 (le mot de maintenance de l'URL figure dans la réponse). Le tableau de bord affiche la cible, l'heure de la dernière détection et, quand la série tient dans les 24 dernières heures, son début observé. Ni le mot configuré ni le contenu de la réponse ne sont affichés. Une URL en pause, ou dont la dernière mesure est trop ancienne, n'est jamais comptée en maintenance. Dès que la réponse redevient normale, l'URL sort de la liste. La maintenance neutralise les alertes de l'URL, pas l'enregistrement de la mesure. Le volet **Maintenances** réunit aussi les URL en maintenance planifiée, avec l'heure de fin et le mode (voir [Maintenance planifiée](#maintenance-planifiée)).

**Dépendance affectée** : sous la liste des groupes à examiner, les groupes qui vont bien selon leurs propres mesures mais dont une dépendance déclarée (voir « Dépendances entre groupes ») est en échec, lente ou sans données récentes. Le tableau de bord donne le chemin de dépendance et le libellé du lien déclaré. Ces groupes ne comptent pas parmi les groupes affectés : un lien déclaré oriente l'investigation, il ne prouve pas la cause. Rien n'est affiché quand la couche des dépendances est coupée.

**L'activité sur 24 heures** compte les incidents d'URL et de groupes ouverts pendant chaque heure, résolus ou non. Une heure sans aucune mesure est **inconnue** (hachurée) : ce n'est pas zéro. La dernière heure est partielle. Un tableau équivalent est lu par les lecteurs d'écran.

**Exploitation** : mesures des 24 dernières heures et couverture de la collecte, état de l'envoi des e-mails et des connecteurs (un canal configuré ne prouve pas que le dernier envoi a réussi : les connecteurs dont le dernier envoi a échoué sont comptés), abonnés confirmés et en attente, taille de la base, et les liens vers **Santé de la plateforme**, **Journaux** et **Base de données**.

Si une partie ne peut pas être lue, elle le dit à sa place avec un bouton « Réessayer » qui ne relit que cette partie, et les autres restent affichées avec leur dernier état. Rien n'est calculé dans le navigateur : les états, les groupes et les incidents viennent du serveur, avec les règles utilisées partout ailleurs.

### Groupes

Un groupe réunit des domaines sous un nom, par exemple « Production » ou « Clients ». L'onglet **Groupes** de l'administration a deux parties :

- **Tous les groupes** : la liste, avec le nombre de domaines de chacun. On en choisit un en cliquant dessus ou avec « Domaines », on en renomme un avec « Renommer » (Entrée enregistre, Échap annule), on en supprime un avec « Supprimer » (après confirmation : les domaines ne sont pas supprimés), et on en crée un en saisissant son nom (60 caractères au plus, unique sans tenir compte des majuscules, 200 groupes au plus).
- **Deux rectangles** : à gauche « Domaines » (ceux qui ne sont pas dans le groupe choisi), à droite le groupe. Chaque rectangle a un champ de recherche et un bouton « Tout sélectionner » (les domaines qui correspondent à la recherche). Un domaine sélectionné reste affiché quand on change la recherche : on peut chercher, sélectionner, chercher autre chose, sélectionner, puis cliquer une seule fois sur la flèche. On clique sur des domaines pour les sélectionner, puis sur la flèche vers la droite pour les ajouter, ou vers la gauche pour les retirer. Les flèches préparent le groupe : « Enregistrer les domaines » envoie ces seuls ajouts et retraits, et une notification le confirme. Les groupes modifiés et pas encore enregistrés sont marqués « non enregistré », et quitter la page demande confirmation.

À l'**ajout d'une URL**, le formulaire propose les groupes à cocher : le domaine de l'URL les rejoint (sans quitter ses autres groupes). Un domaine peut être dans plusieurs groupes. Supprimer un domaine le retire de ses groupes. Les groupes servent de filtre : quand il en existe, la liste des domaines a un sélecteur « Groupe » à côté de la recherche, qui s'applique aux quatre affichages (`?groupe=<identifiant>` dans l'adresse). La gestion des groupes n'est que dans l'administration, en mode interne comme en mode public, pour ne pas révéler l'adresse secrète.

#### Sous-groupes

Un groupe peut en contenir d'autres, sur **trois niveaux** au plus (« Monde › Europe › France »). Le choix **Dans** de chaque groupe le range dans un autre (ou au premier niveau), et le formulaire de création propose le parent. Une boucle (un groupe dans l'un de ses sous-groupes) et un quatrième niveau sont refusés. Les domaines d'un groupe comprennent ceux de ses sous-groupes : le filtre de la liste, les décomptes, l'historique et l'accès des comptes les comptent. Pour ses règles d'alerte, chaque sous-groupe compte comme **un membre**, touché selon ses propres règles (même si ses alertes sont coupées) : un groupe en ET n'est en panne que si tous ses domaines et tous ses sous-groupes le sont. Un abonné, un connecteur ou un groupe d'utilisateurs qui suit un groupe reçoit aussi les incidents de ses sous-groupes. Supprimer un groupe remonte ses sous-groupes au premier niveau.

#### Dépendances entre groupes

Sous les deux rectangles, **Dépendances entre groupes** déclare qu'un groupe dépend d'un autre (« A → B » : A dépend de B), avec un libellé facultatif et un caractère **indispensable** ou facultatif. Sur la carte (affichage par groupe), la case « Afficher les dépendances » dessine ces relations en flèches violettes et signale l'**impact potentiel** d'un groupe touché (en panne, lent ou sans données) sur ceux qui en dépendent, directement ou non : « risque lié à Authentification », « dépendance indirecte à examiner ». C'est une couche d'affichage : elle ne change ni l'état d'un groupe, ni la disponibilité, ni les incidents, ni les alertes, et n'envoie aucune notification. Un lien déclaré oriente l'investigation, il ne prouve pas la cause.

Sont refusés : un groupe qui dépendrait de lui-même, un doublon, une boucle (le message donne le chemin, par exemple « Authentification → Boutique → API → Authentification ») et un groupe inconnu. Un groupe supprimé emporte ses dépendances. Seule l'administration les écrit ; un compte ordinaire ne voit que celles dont les deux groupes sont dans son périmètre, et l'impact n'est calculé que sur ces groupes. **Paramètres > Site public > Affichages** coupe la couche sans effacer les dépendances.

Les dépendances sont dans la table `group_dependencies`, créée au démarrage (version 2.5.6). Retour arrière : une version antérieure l'ignore ; pour l'effacer, `DROP TABLE group_dependencies;` puis `DELETE FROM app_settings WHERE key = 'map_dependencies';`.

API : `GET /api/groups/dependencies` (`enabled`, `edges`, `impacts` : pour chaque groupe, les groupes touchés atteints, avec le chemin le plus court et `required`), `POST /api/groups/dependencies` (`group_id`, `depends_on`, `label`, `required`), `PATCH` et `DELETE /api/groups/dependencies/{id}`. Chaque écriture réussie est une ligne d'information du journal de l'API (« dépendance ajoutée », « modifiée », « supprimée »).

#### Alertes d'un groupe

Le bouton **Alertes** de chaque groupe (à côté de Renommer et Supprimer) ouvre une fenêtre qui décide quand le groupe entier est en panne ou lent. Deux règles par type d'alerte, **ET** ou **OU** :

- **Un domaine est touché** quand une (OU) ou toutes (ET) de ses URL le sont.
- **Le groupe est touché** quand un (OU) ou tous (ET) de ses domaines le sont.

Exemple : « un domaine est en panne quand une de ses URL l'est » et « le groupe est en panne quand tous ses domaines le sont » alerte seulement quand chaque domaine du groupe a au moins une URL en panne. Les règles de lenteur fonctionnent de même, et une URL en panne compte aussi comme lente. Quand la panne et la lenteur sont toutes deux vraies, la panne l'emporte.

L'état d'une URL pour le groupe se lit dans ses mesures, comme l'ouverture d'un incident d'URL : en panne quand ses N dernières mesures ont échoué, lente quand ses N dernières ont dépassé un seuil (N est le nombre d'échecs de l'URL, 3 par défaut). Il ne dépend pas des cases Panne et Lenteur de l'URL : décochez-les pour ne recevoir que l'alerte du groupe. Les mesures en maintenance et les URL en pause ne comptent pas, ni les URL qui n'ont pas encore assez de mesures.

Un incident de groupe apparaît dans la page Incidents et dans la cloche. Il est annoncé par mail aux abonnés du groupe et à ceux de tous les domaines, et aux connecteurs qui suivent le groupe (page Connecteurs : groupes, en plus des domaines). Les règles servent aussi à l'état du groupe affiché dans la liste, même quand ses alertes sont coupées.

La page **Paramètres > Notifications > Alertes par groupe** montre, en lecture seule, comment chaque groupe alerte : ses règles écrites en clair, les alertes que ses URL envoient de leur côté (avec un avertissement de **double alerte** quand le groupe et ses URL alertent tous deux), les connecteurs qui suivent le groupe, ses abonnés, et les destinataires de toutes les alertes (connecteurs et abonnés « tous les domaines »). Les domaines sans groupe y figurent aussi. « Modifier » ouvre la fenêtre de réglage du groupe.

#### Affichage par groupe

À côté du sélecteur de période, **Domaines / Groupes / Mes sites** (visible quand des groupes existent ou qu'un compte est connecté) change l'affichage. **Mes sites** (`?affichage=perso`) ne garde que les domaines des espaces dont le compte connecté est propriétaire ; la case **Y compris mes abonnements** (`&abonnements=1`, retenue par le navigateur) y ajoute les domaines auxquels il est abonné, directement ou par un groupe suivi. Un ancien lien en `?affichage=mes` marche encore. **Groupes** fait passer la liste en mode groupes : une entrée par groupe dans tous les affichages (liste, grille, ruche, favicons, carte), chaque sous-groupe sous son parent, avec son état, ses décomptes, sa disponibilité sur la période et son historique. En ET, un groupe peut rester en ligne alors qu'un domaine est en panne : les décomptes le montrent toujours. L'entrée **Sans groupe** réunit les domaines qui ne sont dans aucun groupe (`?groupe=aucun`). Un clic ouvre la liste des domaines du groupe.

### Alertes

Chaque URL a deux cases dans **URL surveillées** : **Panne** (l'URL ne répond plus) et **Lenteur** (elle répond, mais trop lentement). Les cases en haut de la liste les règlent d'un coup pour toutes les URL du site affichées, recherche et filtre compris. Les URL des espaces n'en font pas partie : elles se règlent une par une. Les mêmes réglages sont dans le formulaire de l'URL, et leurs valeurs par défaut dans **Paramètres > Surveillance > Valeurs par défaut**.

- **Panne** : un incident s'ouvre après N échecs de suite (3 par défaut) et se ferme à la première réussite.
- **Lenteur** : au-delà des seuils réglés sur l'URL, phase par phase. Sans seuil Total, l'URL est comparée à son temps habituel : médiane et écart de ses requêtes réussies des 7 derniers jours, recalculés chaque heure, sans alerte avant 24 h de mesures. Dans **Paramètres > Notifications > Alertes**, la *sensibilité* (3 écarts habituels par défaut) et l'*écart minimal* (300 ms) règlent le déclenchement. Les seuils s'appliquent aux durées du **périmètre de la mesure** de l'URL. Après un changement de périmètre, le temps habituel se recalcule avec les nouvelles mesures. Un incident de lenteur qui se ferme à ce moment porte l'état « Suivi interrompu » : aucun retour à la normale n'a été constaté.
- **Certificat** : une alerte quand il passe sous le seuil orange, une sous le seuil rouge (30 et 7 jours par défaut), une seule fois par certificat et par domaine, avec les hôtes qui le présentent. Chaque contrôle relève le certificat de toutes les destinations https de son parcours, redirections comprises, sans requête de plus. Celui d'un proxy n'est pas suivi. Les mêmes seuils colorent la date dans l'interface, qui montre l'échéance la plus proche et son hôte. Un certificat renouvelé repart de zéro. Le service de collecte (conteneur `checker`) inspecte aussi l'hôte de chaque URL https une fois par jour (et dès que la mesure voit un autre certificat) : la chaîne, la version et la suite négociées, ce que le serveur accepte encore (TLS 1.0, RC4, 3DES, CBC, échange RSA) et les défauts du certificat. Un cadenas vert, jaune ou rouge à côté du nom de chaque domaine le résume, et un clic ouvre le détail. Il est rouge aussi quand un contrôle a refusé le certificat d'une destination. Les hôtes où mènent les redirections ne sont pas inspectés : pour leur chaîne et leur configuration TLS, ajoutez une URL sur cet hôte. Un certificat qui **change d'autorité** (Let's Encrypt → une autre) envoie une alerte de certificat ; un renouvellement par la même autorité est seulement noté.
- **Nom de domaine** : une alerte quand le nom de domaine approche de sa fin (30 et 7 jours par défaut). La date est lue une fois par jour dans l'annuaire public du registre (RDAP). Seul le nom du domaine lui est envoyé. Certaines extensions ne publient pas cette date. Elle s'affiche sur la page du domaine.
- **Maintenance** : dans « Réponse attendue » du formulaire d'une URL, un mot qui apparaît dans la page de maintenance. Si la réponse le contient, quel que soit le code, il n'y a ni incident ni alerte, et la page reçue est gardée. Ses durées ne comptent dans aucune moyenne ni aucun p95 (elle répond vite et ne dit rien de la vitesse du site) ; elle reste comptée dans la disponibilité. Le graphique de latence dessine tout de même ses phases, pour ne pas laisser de trou : quand une tranche n'a pas d'autre mesure, et toujours en données brutes.

Les alertes de certificat et de nom de domaine se coupent dans **Paramètres > Notifications > Alertes**.

### Mails et abonnés

Les alertes partent d'une boîte mail ordinaire. Le serveur se règle dans **Paramètres > Notifications > Envoi des e-mails** : serveur, port, identifiant, mot de passe, expéditeur. Un bouton essaie les valeurs du formulaire avant de les enregistrer. Le mot de passe est chiffré dans la base avec `SECRETS_KEY` et ne s'affiche plus. Il ne sert que pour le serveur, le port et l'identifiant avec lesquels il a été saisi : si l'un d'eux change, il est à saisir de nouveau, pour un essai comme pour un enregistrement. Chez OVH : `ssl0.ovh.net` port 465 pour une boîte MX Plan ou incluse dans un hébergement, `pro1.mail.ovh.net` port 587 pour une boîte Email Pro (le numéro du serveur est dans l'espace client OVH). L'authentification suit ce que le serveur propose : PLAIN, sinon LOGIN (serveurs Exchange, Email Pro, Microsoft 365). Chaque mail accepté par le serveur d'envoi est noté dans les journaux (niveau Info). Sans réglage enregistré, aucun mail ne part. « Effacer les réglages » les retire. Les anciennes variables `SMTP_*` d'un `.env` existant sont copiées ici une seule fois à la mise à jour, puis ignorées.

L'administration peut aussi abonner une adresse à un **groupe** (**Paramètres > Notifications > Abonnés**) : elle reçoit alors les incidents du groupe entier. Un abonné à tous les domaines reçoit aussi ceux des groupes.

**Droits des adresses abonnées.** Les droits d'une adresse sont relus juste avant chaque envoi. En modes Interne et Public, les domaines du site et les groupes se suivent avec ou sans compte. En mode Privé, une adresse ne suit que ce que voit le compte actif qui la porte, et « tous les domaines » se limite à ceux-là. Un abonnement qui n'est plus permis est **suspendu** : rien ne part, rien n'est effacé, et il reprend si le droit revient. Les alertes retenues entre-temps ne sont pas envoyées ensuite. Un administrateur peut autoriser une adresse sans compte (une astreinte, par exemple) : l'abonner depuis **Abonnés** ou avec la clé d'API vaut autorisation, et **Autoriser…** régularise un abonnement suspendu. **Retirer l'autorisation…** le suspend de nouveau. Par l'API : `PATCH /api/subscribers/{id}` avec `{"authorized": true}` ou `false`. Un domaine d'espace ne rejoint pas les groupes du site, et le domaine privé d'un espace qui s'y trouve déjà ne compte plus dans l'état du groupe ni dans ses alertes.

Chacun s'abonne depuis la page d'un domaine du site. L'adresse ne reçoit rien tant qu'elle n'a pas cliqué sur le lien de confirmation, et chaque mail contient un lien pour arrêter les alertes. **Paramètres > Notifications > Abonnés** liste les abonnés et peut abonner une adresse à tous les domaines. Chaque ligne indique si un compte porte l'adresse, et le nombre de domaines, de groupes et d'URL que couvrent ses abonnements actifs, chaque domaine compté une fois. « Détail » sépare les domaines choisis un par un de ceux ajoutés par les groupes, pour lesquels l'adresse reçoit les alertes du groupe et non celles de chaque URL.

Un domaine d'espace ne se suit pas par abonnement, les alertes du site ne le couvrant pas : sa page ne le propose pas, et `POST /api/subscriptions` comme `PUT /api/auth/subscriptions` répondent 409. Les membres règlent ces alertes dans « Mon compte ». Les abonnements créés avant cette règle restent enregistrés, n'envoient rien et peuvent être retirés.

Les URL d'un même domaine tombées ensemble font un seul mail. Quand une grande partie des domaines tombe d'un coup, le mail l'annonce comme une panne générale probable, qui vient en général du réseau de la surveillance.

Un mail refusé pour une raison passagère (serveur saturé, injoignable) est retenté, de 30 secondes à 15 minutes, pendant 24 heures : seuls les abonnés qui ne l'ont pas reçu le reçoivent, jamais deux fois. Une adresse refusée définitivement n'est pas retentée.

Pour que les mails n'arrivent pas en indésirables, le domaine de l'expéditeur doit publier un enregistrement SPF et signer ses mails avec DKIM.

### Connecteurs

Les mêmes alertes partent aussi vers un service de messagerie, sans serveur de mail : **webhook** (un POST en JSON, avec signature HMAC facultative), **Slack**, **Discord**, **Microsoft Teams** (flux « Workflows »), **Telegram** et **ntfy**.

Dans **Paramètres > Notifications > Connecteurs**, on ajoute un connecteur, on choisit tous les domaines ou seulement certains, et **Tester** envoie un vrai message avant d'enregistrer. L'adresse du webhook et les jetons sont chiffrés avec `SECRETS_KEY` (sans elle, un connecteur ne peut pas être enregistré) et ne s'affichent plus. Un jeton, un mot de passe ou une clé de signature ne sert que pour la destination et le compte avec lesquels il a été saisi : si l'adresse, l'utilisateur, la conversation, le projet ou la table change, il est à saisir de nouveau, pour un essai comme pour un enregistrement. Un envoi qui échoue est retenté (de 30 secondes à 15 minutes) pendant 24 heures, sans jamais arriver deux fois.

Un webhook reçoit :

```json
{"source": "ntwrkperf", "status": "down", "title": "Panne : exemple.fr", "text": "…", "link": "https://…/monitors/…",
 "mass": false, "sent_at": "2026-12-07T20:05:36Z",
 "alerts": [{"event": "down", "domain": "exemple.fr", "monitor_id": "JQnOb8zykC", "name": "Accueil",
             "url": "https://exemple.fr/", "cause": "timeout", "started_at": "…"}]}
```

`status` vaut `down`, `slow`, `resolved`, `closed`, `certificate`, `domain`, `checker_down`, `network_down` ou `test`. Une alerte `down` porte aussi `failed_phase` et `failed_step` quand la requête s'est arrêtée avant la fin. Une alerte `certificate` porte `host`, les hôtes du domaine qui présentent ce certificat : une entrée par certificat et par domaine, même si plusieurs URL le rencontrent. `slow_closed` (statut `closed`) annonce que le suivi d'une lenteur s'est arrêté après un changement du périmètre de la mesure : un outil qui ferme ses alertes sur `slow_resolved` doit aussi le traiter. Avec une clé de signature, l'en-tête `X-Ntwrkperf-Signature: sha256=…` porte le HMAC-SHA256 du corps.

**Tickets Jira et ServiceNow.** Deux connecteurs ouvrent un ticket à chaque incident au lieu d'envoyer un message : un par incident d'URL et un par incident de groupe, ouverts quand l'incident s'ouvre et mis à jour quand il se résout.

- **Jira** (Cloud et Data Center, API REST v2) : adresse, clé du projet, type de ticket (Bug par défaut), priorité facultative, jeton. Cloud : l'e-mail du compte et un jeton d'API Atlassian. Data Center : un jeton personnel, sans e-mail. À la résolution, le ticket reçoit un commentaire, puis il est fermé si vous donnez le numéro de la **transition** de fermeture (il dépend du workflow de votre projet).
- **ServiceNow** (API Table) : adresse de l'instance, un compte de service, la table (`incident` par défaut), l'urgence et l'impact (1 à 3), un groupe d'affectation facultatif. À la résolution, l'état passe à « résolu » (6 par défaut, réglable) avec un code et une note de clôture.
- Une lenteur dont le suivi est interrompu par un changement de périmètre ajoute un commentaire ou une note de travail, et le ticket reste ouvert.
- La référence du ticket est notée avant la livraison : une reprise après un échec ne crée jamais un second ticket. Si la fermeture est refusée par votre instance (workflow différent, champ obligatoire), le commentaire ou la note de travail est ajouté et l'erreur s'affiche sur le connecteur : le ticket est à fermer à la main.
- **Tester** vérifie l'accès (lecture seule) sans créer de ticket. Les alertes de certificat et de nom de domaine ne créent pas de ticket. Pour un autre outil (ITSM, GLPI…), le webhook JSON signé reste la porte d'entrée. Je n'ai pu essayer ces deux connecteurs que contre de faux serveurs, pas contre un vrai Jira ou ServiceNow.

### Proxy

**Paramètres > Surveillance > Proxy** fait passer les mesures, le test d'une URL, la recherche d'icônes, l'annuaire des noms de domaine et les connecteurs par un proxy HTTP. On donne son adresse (`http://hôte:port`), éventuellement un utilisateur et un mot de passe (chiffré avec `SECRETS_KEY`, jamais réaffiché, à saisir de nouveau si l'adresse ou l'utilisateur change), et les hôtes **exclus** (un hôte, un domaine et ses sous-domaines, une adresse, un réseau `10.0.0.0/8`, ou `*`). Les adresses locales n'y passent jamais. Sans réglage ici, les variables `HTTP_PROXY`, `HTTPS_PROXY` et `NO_PROXY` du `.env` s'appliquent comme avant. **Tester le proxy** se connecte, demande un tunnel et lit la réponse (200, 407 pour des identifiants refusés, 403 pour une destination interdite).

Derrière un proxy, le DNS mesuré est celui du nom du proxy et l'adresse notée est la sienne. La connexion est la connexion TCP au proxy. En HTTPS, la réponse du proxy à sa demande `CONNECT` est une phase de plus, **Proxy**, entre la connexion et le TLS. Trois **affichages**, sans rien perdre (les deux temps sont toujours enregistrés, on peut changer après coup) :

| Affichage | Ce que montrent le graphique et les tableaux |
|---|---|
| Détaillé | la connexion au proxy (TCP) et sa réponse (Proxy) comme deux phases |
| Proxy (défaut) | une seule phase Proxy : sa connexion et sa réponse ensemble |
| Aucun | tout est dans une seule phase, nommée Connexion |

Le garde-fou « panne de mon réseau » teste le proxy lui-même au lieu d'adresses publiques : un proxy injoignable est annoncé comme une interruption du réseau du service de collecte, et les mesures en échec sont alors ignorées. Le seuil TCP d'une URL compte la connexion et la réponse du proxy.

### Fiabilité de la surveillance

- **Garde-fou « panne de mon réseau »** : quand une mesure échoue, le service de collecte vérifie qu'il atteint encore Internet (connexion TCP vers 1.1.1.1, 8.8.8.8 et 9.9.9.9, ou vos adresses). S'il n'y arrive plus, c'est sa connexion qui est tombée, pas vos sites : la mesure est ignorée, sans incident ni alerte. Il ne s'active que si ces adresses ont déjà répondu une fois, donc une installation sans accès à Internet garde toutes ses alertes. Pour des sites internes, mettez l'adresse de votre passerelle.
- **Battement du service de collecte** : le service de collecte écrit un battement toutes les 15 secondes. Sans nouvelle depuis 3 minutes, l'API prévient, puis une seconde fois quand il reprend.
- **Réseau du service de collecte** : si son réseau reste interrompu plus de 2 minutes, l'API prévient aussi, puis au retour avec la durée de la coupure.

Ces messages partent vers les adresses « Alertes du système » (**Paramètres > Notifications > Alertes**, 5 au plus) et vers les connecteurs qui suivent tous les domaines. Un bandeau en haut du site le signale aussi, et **Paramètres > Exploitation > Version et état** montre l'état du service de collecte. Le détail (collecte, base, tâches, envois) est dans **Santé de la plateforme**, ci-dessous.

### Utilisation de la plateforme

**Paramètres > Exploitation > Utilisation de la plateforme** indique ce que consomment le site et chaque espace personnel : domaines, URL actives et en pause, contrôles sur les 24 dernières heures, fréquences, quota et abonnements aux alertes. La synthèse additionne le site et les espaces. La liste des comptes se trie et se filtre (quota à 80 % ou plus, sans connexion depuis 90 jours, invitations en attente), et comprend les comptes sans espace.

La page donne des nombres. Elle ne reçoit ni nom de domaine, ni adresse, ni réponse d'un espace privé. Une URL compte une seule fois, dans l'espace de son propriétaire, même si plusieurs membres la voient. Les 24 heures finissent à l'ouverture de la page, et les bornes exactes sont affichées sous la synthèse. La page ne s'actualise pas seule.

API : `GET /api/admin/usage` (administration).

### Santé de la plateforme

**Paramètres > Exploitation > Santé de la plateforme** indique si ntwrkperf fonctionne : le service de collecte est-il en cours d'exécution, produit-il à temps les mesures attendues, et où apparaît un retard ou une perte ? En haut, l'état de chaque composant puis, sur trois lignes distinctes et seulement quand elles existent, la raison de l'état, l'âge des données sur lesquelles il repose et une recommandation de vérification. En dessous : le parcours des créneaux, le réseau du service de collecte, la base, les tâches de fond, les envois, l'API et le serveur web, les ressources de chaque processus, les tendances et la chronologie. Les données affichées sont actualisées toutes les 15 secondes.

**Repérer une anomalie de la plateforme.**

- *Objectif* : savoir si ntwrkperf lui-même fonctionne, indépendamment de l'état des sites surveillés.
- *Droits* : l'administration (mot de passe `ADMIN_PASSWORD`).
- *Étapes* : ouvrez **Paramètres**, carte **Exploitation**, puis **Santé de la plateforme**. Lisez **État des composants** en haut de la page. Pour un composant qui n'est pas *normal*, lisez la raison, l'âge des données et la recommandation affichées sous son nom, puis la section correspondante plus bas (collecte, base, tâches, envois). Si la recommandation renvoie aux journaux, ouvrez **Journaux** dans la même carte.
- *Résultat attendu* : chaque composant à l'état *normal*, et une couverture de la collecte proche de 100 %. Une couverture de 100 % avec des échecs HTTP signifie que la collecte fonctionne et que ce sont les sites qui échouent.

![Santé de la plateforme : état des composants, puis la collecte des mesures](docs/captures/sante.png)

**États.** *Normal*, *dégradé*, *arrêté*, *inconnu* (rien ne permet de conclure : par exemple la base est injoignable, donc le battement est illisible, et le service de collecte n'est pas pour autant déclaré arrêté) et *données périmées* (le dernier état publié est trop vieux pour décrire le présent, sans l'être assez pour conclure à un arrêt). Sans URL active, la collecte affiche « aucune mesure attendue ».

**Comment c'est mesuré.** Chaque processus (service de collecte, API, serveur web) tient ses compteurs en mémoire : des opérations atomiques sur le chemin d'une mesure (170 à 260 ns, aucune allocation), jamais d'écriture ni d'appel réseau par mesure. Le service de collecte publie son état avec chaque battement (toutes les 15 s, dans le même réglage qu'avant), et chaque processus en garde un échantillon toutes les 5 minutes (table `platform_samples`). Les changements d'état (démarrage, écritures en échec puis rétablies, tâche en échec, réseau interrompu…) vont dans la chronologie (table `platform_events`). Les compteurs repartent de zéro à chaque démarrage : chaque état porte la génération de son processus, et deux états de générations différentes ne se soustraient jamais (ni taux négatif, ni double comptage). Les durées viennent de l'horloge monotone, les dates sont en UTC. Aucune URL, adresse, nom de canal ni message d'erreur n'est publié : des catégories fermées et des nombres.

**Le parcours d'un créneau.** Une URL active a un créneau par intervalle, à partir de sa première mesure, comme le minuteur du planificateur (le planning n'est pas changé). Les comptes se rapprochent toujours : *attendus = manqués + démarrés*, et *démarrés = en cours + enregistrés + écartés + écritures perdues + abandonnés*. La page le vérifie. Exemple, sur 100 créneaux : 3 manqués, 97 démarrés dont 2 écartés (réseau du service de collecte), 1 écriture perdue et 94 résultats enregistrés, parmi lesquels 5 échecs HTTP : la couverture de la collecte est de 94 %. Les 5 échecs sont l'état des sites, pas de la collecte, et ne la baissent pas.

#### Dictionnaire des métriques

| Signal | Définition | Unité, type | Producteur | Au redémarrage, inconnu |
|---|---|---|---|---|
| Créneaux attendus | Créneaux échus d'une URL active (hors pause) | nombre, compteur | service de collecte, au démarrage de chaque mesure | repart de 0 |
| Créneaux manqués | Jamais démarrés : la mesure précédente débordait sur eux (le minuteur perd alors des tops) | nombre, compteur | service de collecte | repart de 0 |
| Démarrés, en cours | Mesures démarrées ; démarrées et pas encore finies | nombre, compteur ; jauge | service de collecte | repart de 0 |
| Enregistrés | Résultat écrit en base (un 503 est un contrôle réalisé) | nombre, compteur | service de collecte, après l'écriture | repart de 0 |
| Écartés | Échec ignoré : le réseau du service de collecte était interrompu | nombre, compteur | service de collecte | repart de 0 |
| Écritures perdues | Résultat perdu : l'écriture a échoué (aucun incident n'est ouvert) | nombre, compteur | service de collecte | repart de 0 |
| Abandonnés | Mesure interrompue par une modification ou une pause de l'URL, ou par l'arrêt du service de collecte | nombre, compteur | service de collecte | repart de 0 |
| Catégories de résultat | ok, maintenance, http (réponse non attendue), timeout, dns, connect, tls, proxy, other | nombre, compteurs | service de collecte, à l'écriture | repart de 0 |
| Retard au démarrage | Écart entre l'échéance d'un créneau et le démarrage de sa mesure | ms, histogramme | service de collecte (horloge monotone) | vide sans mesure |
| Durée d'une mesure | De la requête à son résultat | ms, histogramme | service de collecte | vide sans mesure |
| Écriture d'un résultat | Durée de l'enregistrement en base | ms, histogramme | service de collecte | vide sans écriture |
| Dernier résultat, dernière relecture | Dernière écriture réussie ; dernière relecture des URL | date UTC | service de collecte | vide jusqu'au premier |
| Tâches de fond | Par tâche (cumuls, purge, partitions, temps habituel, mails, connecteurs, icônes, échéances, TLS) : passages, échecs, dernière réussite, durée, rythme prévu | nombre, date, ms | service de collecte | « non suivie » si la tâche ne dit pas ses erreurs |
| Envois | Par type de canal (mail, slack, webhook…) : passages réussis, en échec, canaux en attente d'un essai et premier échec du plus ancien | nombre, jauge, date | service de collecte | repart de 0 |
| Réseau du service de collecte | Garde-fou (actif, interrompu, depuis quand), bascules, dernier retour, résolutions par un DNS de secours | état, nombre, date | service de collecte | repart de 0 |
| Connexions à la base | Ouvertes, utilisées, attentes et temps d'attente d'une connexion libre | nombre, ms (cumul) | service de collecte, API | repart de 0 |
| Aller-retour PostgreSQL | Ping de l'API vers la base, à chaque lecture de la page | ms, jauge | API | « injoignable » |
| Partitions | Nombre de partitions de mesures et dernier jour couvert | nombre, date | API | — |
| Requêtes de l'API | Par groupe de routes (premier segment du chemin, liste fermée) : nombre, 4xx, 5xx, délais dépassés, durée | nombre, ms | API | repart de 0 |
| Mesures à la demande | « Interroger maintenant » et « Tester », hors des créneaux | nombre, compteur | API | repart de 0 |
| Relais du serveur web | Appels transmis à l'API, sans réponse, délais dépassés, réponses 5xx, par minute sur 15 minutes | nombre, ms | serveur web | repart de 0 |
| Ressources | Mémoire résidente, mémoire des objets, goroutines, ramasse-miettes, temps processeur, limites du conteneur | octets, nombre, s | chaque processus | « non mesuré » hors Linux, ou sans limite connue |

Une valeur absente n'est jamais un zéro : un quantile sans observation est vide, une limite inconnue est « non mesurée ». Les quantiles sont estimés à partir de tranches fixes (1, 2, 5, 10, 20, 50, 100, 200, 500 ms, 1, 2, 5, 10, 30, 60 s) : une approximation, à la largeur de la tranche près. La dérive d'horloge n'est pas mesurée : rien ne sert de référence fiable.

#### Seuils

| Composant | Dégradé ou arrêté quand… | Pourquoi ce seuil |
|---|---|---|
| Service de collecte | battement de plus de 45 s : données périmées ; plus de 3 min : arrêté | trois battements manqués ; 3 min est le seuil historique du watchdog |
| Collecte | battement présent mais aucune mesure démarrée depuis deux intervalles et une minute ; une écriture perdue ; couverture sous 90 % (10 créneaux au moins) ; retard p95 au-delà de 10 s ou de la moitié de l'intervalle le plus court ; aucun résultat depuis deux intervalles et une minute | une mesure peut tomber juste après la fenêtre ; une écriture perdue est une donnée perdue ; 90 % laisse passer un incident réseau bref |
| Base | aller-retour au-delà de 500 ms ; partition du jour absente ; écriture p95 au-delà d'une seconde ; plus d'une seconde d'attente d'une connexion | une écriture normale prend quelques millisecondes |
| Tâches de fond | dernier passage en échec ; aucune réussite depuis deux rythmes et 15 min ; en cours depuis aussi longtemps | une tâche horaire peut glisser d'un passage sans alerte |
| Envois | un canal en échec depuis plus de 15 min | les nouveaux essais montent jusqu'à 15 min d'écart |
| API, serveur web | plus de 5 % d'erreurs (20 requêtes au moins) ; un délai dépassé | — |

#### Alertes internes

Réglage en bas de la page : **ne rien faire**, **noter dans la chronologie seulement** (par défaut) ou **prévenir les alertes du système**. Un épisode regroupe tous les symptômes : il s'ouvre après 5 minutes de dégradation (durée minimale) et se ferme après deux évaluations normales de suite, soit une minute (hystérésis). En mode « prévenir », un message au plus à l'ouverture et un au retour, aux adresses et connecteurs des alertes du système, jamais en boucle : si un canal est lui-même en panne, l'envoi n'est pas retenté. Le service de collecte arrêté et son réseau interrompu gardent leurs propres messages et ne sont pas comptés une seconde fois ; un état inconnu ne déclenche rien. Une panne de la collecte n'ouvre aucun incident sur les sites : un résultat non écrit n'est jamais compté comme un échec.

#### Guide de diagnostic

- **Service de collecte arrêté** : `docker compose ps`, puis `docker compose logs --tail=100 checker` (erreur fatale, redémarrages en boucle). Relancez avec `docker compose up -d checker`.
- **Données périmées** : le service de collecte bat en retard ; voyez ses ressources (processeur, mémoire, limites du conteneur) et la base (aller-retour).
- **Inconnu** : la base est injoignable. `docker compose ps db`, `docker compose logs db`, espace disque (`df -h`). Le service de collecte continue peut-être de mesurer, mais n'écrit plus : ses écritures perdues apparaîtront au retour de la base.
- **Collecte, aucune mesure démarrée** : le planificateur est bloqué alors que le battement continue. Journaux du service de collecte, puis redémarrage.
- **Collecte, créneaux manqués** : des mesures durent plus que leur intervalle (délai maximum trop long, site lent). Allongez l'intervalle ou raccourcissez le délai de ces URL.
- **Collecte, écritures perdues** : la base refuse ou tarde (voir Base). Les mesures de cette période sont absentes des graphiques.
- **Collecte, retard** : le service de collecte est surchargé (beaucoup d'URL rapides, processeur limité).
- **Base lente, attentes de connexion** : requêtes lourdes en cours (cumuls, purge à l'heure pile), disque, ou trop de requêtes simultanées.
- **Partition du jour absente** : la tâche « Partitions » échoue ; journaux du service de collecte (droits de création de table).
- **Tâche en échec ou en retard** : journaux du service de collecte, filtrés sur la tâche ; « Cumuls » et « Purge » doivent réussir chaque heure.
- **Canal en échec** : **Paramètres > Notifications > Connecteurs**, bouton Tester (adresse, jeton, sortie réseau).
- **API, erreurs 5xx ou délais** : `docker compose logs api`, en cherchant « requête en erreur ».

**Ce qu'il faut surveiller de l'extérieur.** Si toute l'installation est arrêtée (machine, Docker, base), plus rien ne peut le signaler de l'intérieur. Faites interroger `GET /health` de l'API (qui vérifie aussi PostgreSQL) par un outil extérieur, depuis une autre machine.

**Volume et coût.** Un échantillon par processus toutes les 5 minutes, environ 5 Ko de JSON (2 Ko une fois compressé par PostgreSQL) : 288 par jour et par processus, environ 1,5 Mo par jour pour le service de collecte et l'API, gardés 14 jours (environ 20 Mo au plus), plus quelques événements par jour gardés 30 jours. La résolution de 5 minutes suffit aux tendances de 1 heure à 14 jours ; l'état présent vient du battement (15 s) et de l'API (en direct). Mesuré sur une même charge locale (200 URL toutes les 5 s, 180 s, base de test), avant et après : même débit (7 360 contrôles), temps processeur 9,1 s puis 8,9 s (écart dans le bruit de mesure), mémoire résidente maximale 30,1 Mo puis 30,7 Mo, autant d'écritures du battement (12). Par mesure : 170 à 260 ns, sans allocation ; par publication : environ 30 µs. Limites de l'essai : une seule machine, des cibles locales rapides (20 ms) sans latence réseau réelle, une exécution par version.

**Retour arrière.** Les deux tables `platform_samples` et `platform_events` sont nouvelles et rien d'autre n'en dépend : revenir à la version précédente les laisse en place sans gêne (`DROP TABLE platform_samples, platform_events` pour les retirer). Le battement garde ses champs d'avant ; l'état détaillé s'y ajoute (champ `telemetry`), qu'une version antérieure ignore.

API : `GET /api/admin/platform?window=1h|24h|7d|14d` (administration) rend l'état des composants, le détail du service de collecte et de l'API, les tendances et la chronologie ; `GET/PUT /api/settings/platform` {alert_mode: off | observe | notify}. `GET /health`, `/api/admin/stats`, `/system` et `/tables` gardent leur forme.

### Journaux

**Paramètres > Exploitation > Journaux** règle ce que les services écrivent, sans redémarrage (les services relisent le réglage toutes les 10 secondes).

- **Niveau**, chacun contenant les précédents : *Aucun*, *Erreurs* (erreurs internes des services ; une cible qui répond 503 n'en est pas une), *Avertissements* (anomalies : DNS de secours, purge suspendue, incident ouvert, connexion refusée à l'administration, espace disque bas), *Informations* (par défaut : démarrages, réglages modifiés, incidents, alertes), *Débogage* (une synthèse par contrôle et par appel applicatif, avec durées et état de l'enregistrement) et *Trace* (chaque étape : DNS, connexion, TLS, réponse, écriture en base, décision d'incident, envois). *Trace* vaut pour toute la plateforme, sans filtre, et reste actif après un redémarrage : comptez environ 15 lignes et 3,4 Ko par contrôle.
- **Suivre un contrôle** : toutes ses lignes portent le même `run_id` et `seq` donne leur rang ; une URL se retrouve par son `monitor_id` (celui de l'adresse de sa page), un incident et ses envois par `incident_id`. Voir [docs/journalisation.md](docs/journalisation.md) : événements, champs, exemples, volumes et limites.
- **Ce qui n'est jamais écrit**, quel que soit le niveau : URL, adresses IP, noms de domaine, noms saisis, adresses e-mail, en-têtes, secrets, contenu de page, texte libre des erreurs. Seuls des champs prévus sortent.
- **Services** : `api`, `worker` (le service de collecte), `web` (le serveur web de l'interface) et `bdd` (les événements de la base de données vus par ces services : cumuls, purges, partitions). Les journaux internes de PostgreSQL ne se règlent pas d'ici (`docker compose logs db`).
- **Fichiers** : un seul fichier (`ntwrkperf.log`) ou un fichier par service (`api.log`, `worker.log`, `web.log`, `bdd.log`), dans le dossier `LOG_DIR` (volume Docker `logs`). Chaque ligne reste aussi sur la sortie des conteneurs (`docker compose logs`).
- **Rotation** : taille d'un fichier (10 Mio par défaut) et nombre de fichiers gardés (5, le fichier courant compris). Un fichier plein devient `.log.1`, le précédent `.log.2`… et le plus ancien disparaît. Plusieurs services peuvent écrire dans le même fichier : la rotation est protégée par un verrou.
- **Espace libre minimum** (10 % par défaut, ou en Go) : en dessous, les plus vieux fichiers tournés sont supprimés. S'il en manque encore, les fichiers ne reçoivent plus rien jusqu'au retour de l'espace (les conteneurs continuent d'écrire sur leur sortie).
- **Archive pour le support** : un zip de tous les fichiers, à joindre à une demande d'aide. La case **Anonymiser** (cochée par défaut) remplace les domaines, URL, adresses IP, serveurs DNS et adresses mail par des repères stables (`domaine-001`, `ip-002`, `dns-001`, `url-003`, `email-001`) : la même valeur porte le même repère dans tous les fichiers. Depuis la 2.6.9 ces valeurs ne sont plus écrites : la case protège les lignes plus anciennes. L'anonymisation est faite au mieux : **Aperçu** montre les dernières lignes telles que l'archive les contiendra.

**Préparer une archive pour le support.**

- *Objectif* : joindre à une demande d'aide les journaux utiles, sans révéler vos domaines ni vos adresses.
- *Droits* : l'administration.
- *Étapes* : ouvrez **Paramètres**, carte **Exploitation**, puis **Journaux**. Si le problème doit être reproduit, choisissez le niveau *Débogage* ou *Trace* et enregistrez, puis reproduisez-le. Dans **Archive pour le support**, laissez **Anonymiser** cochée, vérifiez les lignes avec **Aperçu**, puis cliquez sur **Télécharger les journaux**. Remettez ensuite le niveau habituel.
- *Résultat attendu* : un fichier zip qui contient tous les fichiers de journaux, avec des repères (`domaine-001`, `ip-002`…) à la place des valeurs sensibles.

![Journaux : niveau, fichiers, rotation et archive pour le support](docs/captures/journaux.png)

Le dossier des journaux demande la variable `LOG_DIR` et un volume, déjà dans `docker-compose.yml`. Les requêtes lentes de la base ne sont pas journalisées : seuls les événements ci-dessus le sont.

### Version et état

**Paramètres > Exploitation > Version et état** donne la version installée (avec le lien vers les notes de version) et l'état du service de collecte : *Actif*, réseau interrompu, ou sans nouvelle, avec son dernier signal de présence, sa date de démarrage, la dernière mesure et la fréquence la plus rapide des URL actives.

- *Objectif* : vérifier après une mise à jour que la bonne version tourne et que le service de collecte mesure.
- *Droits* : l'administration.
- *Étapes* : ouvrez **Paramètres**, carte **Exploitation**, puis **Version et état**. Comparez la version au numéro attendu, puis lisez l'état du **Service de collecte**.
- *Résultat attendu* : l'état *Actif*, un dernier signal de présence récent (le service en envoie un toutes les 15 secondes) et une dernière mesure récente. Sans signal depuis 3 minutes, le service est considéré arrêté : `docker compose logs checker`.

![Version et état : la version installée et le service de collecte](docs/captures/version.png)

### Conservation des données

Réglable dans **Paramètres > Données > Base de données**, qui affiche aussi la taille de chaque table.

| Niveau | Durée par défaut | Contenu |
|---|---|---|
| Mesures brutes | 40 jours | Une ligne par requête. 40 jours permettent de relever tout le mois précédent (`range=last_month`). |
| Résumés par heure | 6 mois | Par URL et par heure : requêtes, réussies, moyennes par phase, p95, minimum, maximum. |
| Résumés par jour | Sans limite | Les mêmes chiffres, par jour. |

Les mesures brutes sont rangées dans une table par jour (partitions PostgreSQL) : une lecture sur 24 h ne lit que deux jours, et les jours trop vieux sont supprimés d'un coup. Les résumés sont calculés avant toute suppression. Au-delà des mesures brutes, les graphiques et les statistiques se lisent dans les résumés : la disponibilité, le minimum et le maximum restent exacts, mais il n'y a plus de médiane, de p99 ni de filtre par code HTTP.

Depuis la 2.5.0, une heure terminée et déjà résumée se lit aussi dans son résumé quand il donne exactement le même résultat que ses mesures brutes : les historiques des listes et des groupes (des comptes, qui s'additionnent) et l'export par heure d'une URL. C'est ce qui rend ces lectures sur 7 et 30 jours bien plus rapides. Le p95 d'une tranche de plusieurs heures (fiche d'une URL, page d'un domaine) se calcule toujours sur les mesures brutes : il ne se déduit pas des p95 de chaque heure. Chaque résumé garde les seuils de lenteur avec lesquels il a été calculé : après un changement de seuil, les historiques se relisent dans les mesures brutes jusqu'au calcul de l'heure suivante, qui refait les résumés concernés. Une mesure enregistrée plus de 5 minutes après la fin de son heure (normalement impossible) marque son heure et son jour : les historiques de cette heure se lisent alors dans les mesures brutes jusqu'au passage horaire suivant, qui refait les résumés concernés (table `rollup_dirty`, 2.5.1). Une modification faite à la main dans la base (tables `checks`, `checks_hourly`, `checks_daily`) n'est pas suivie : les historiques des heures touchées peuvent alors différer des mesures brutes.

**Mise à jour vers la 2.5.0 et retour arrière.** Les résumés gagnent une colonne (`limits`) et passent en version 5 : ceux dont les mesures brutes existent encore sont recalculés une fois, au premier passage horaire du service de collecte (mesuré à 4 secondes pour 460 000 mesures ; compter environ 10 secondes par million). Tant que ce calcul n'est pas fait, tout se lit dans les mesures brutes, comme avant. Une version antérieure démarre sur la base mise à jour : elle ignore la colonne `limits` et la table `rollup_dirty` (2.5.1), refait ses propres résumés en version 4, et la 2.5.x les refera en version 5 si on y revient.

**Périmètre de la mesure.** Chaque mesure enregistre le périmètre appliqué, le nombre de redirections, leur durée et l'état des phases, soit quatre colonnes de plus dans `checks`. Le détail des étapes n'est pas enregistré : il se lit avec « Tester sans enregistrer ». Quand le périmètre d'une URL change, les durées d'une période ne portent que sur les mesures comparables au dernier, et la disponibilité compte toujours toutes les mesures. Un résumé qui contient deux périmètres garde les durées de chacun, ce qui reste vrai après la suppression des mesures brutes. Une mesure enregistrée avant cet ajout a un périmètre inconnu, que ntwrkperf ne devine pas : elle reste comptée tant que l'URL garde son périmètre d'origine.

**Pages gardées** : une requête en échec garde la page reçue. Avec la case « Garder la page de chaque requête » d'une URL, les requêtes réussies gardent aussi la leur, 48 heures par défaut (de 1 heure à 30 jours, dans **Paramètres > Données > Pages gardées**). Le bouton « Page » du journal des requêtes les affiche, pour tous les visiteurs.

### Public ou interne

Le réglage **Mode du site** choisit ce que voient les visiteurs :

- **Interne** (par défaut) : `/` est la liste des domaines. Le site demande aux moteurs de recherche de ne pas l'indexer.
- **Privé** : connexion obligatoire. Un visiteur anonyme ne voit que la page de connexion et les liens des mails d'abonnement, rien ne se référence, et chaque compte ne voit que les domaines des groupes ouverts à ses groupes d'utilisateurs. Les alertes par mail suivent les mêmes droits (voir [Mails et abonnés](#mails-et-abonnés)) : après le passage en mode Privé, ouvrez **Abonnés** pour voir les abonnements suspendus. Demande les comptes (`PASSWORD_PEPPER`). Une installation existante ne change pas de mode.
- **Public** : `/` est une page de présentation, avec ses balises de référencement, un `sitemap.xml` (les pages du site et celle de chaque domaine, pas celles des URL) et un `llms.txt`, guide du site pour les assistants IA (en anglais, avec des liens absolus : il demande `PUBLIC_URL`). La liste des domaines passe à `/domaines`. Le pied de page complet mène aux pages légales. Leur contenu (éditeur, contact, hébergeur) est dans `web/app/utils/legal.ts` : remplacez-le par le vôtre et faites relire les textes pour votre situation. Les textes existent en français et en anglais (l'allemand, l'espagnol et le portugais affichent l'anglais).

### Affichages

**Paramètres > Site public > Affichages** choisit les affichages de la liste que le site propose (liste, grille, ruche, favicons, carte : au moins un) et celui d'un visiteur qui n'a rien choisi. Chaque compte masque ensuite ceux qu'il ne veut pas voir dans **Mon compte > Affichages** ; **Réinitialiser les choix des comptes** leur rend à tous les affichages proposés. La **carte** dessine la liste en arbre : le site, ses groupes et sous-groupes (ou ses domaines) et leurs URL, chaque point de la couleur de son état, avec le cadenas du certificat après le nom de chaque domaine ; « Domaines sans groupe » ajoute ceux qui ne sont dans aucun groupe (masqués par défaut). Le bouton « i » de la racine et de chaque groupe explique leur état d'après la réponse de `GET /api/groups/overview` (champ `why` : membres, membres comptés, membres en panne et lents selon la règle de domaine), limitée au périmètre du lecteur. La racine prend l'état le plus grave des domaines du lecteur, sans appliquer les règles des groupes.

### Langues

L'interface existe en français, anglais, allemand, espagnol et portugais. La langue est dans l'adresse de chaque page publique (`/fr/`, `/en/`, `/de/`, `/es/`, `/pt/`) et un sélecteur dans l'en-tête la change. Une adresse sans langue (`/` et les anciens liens) mène à la langue du navigateur, mémorisée dans un cookie `lang`, sinon à la langue par défaut du site, réglée dans **Paramètres > Site public > Langue du site**. Cette langue est aussi celle des alertes du système, des connecteurs et des tickets. Les abonnés reçoivent leurs mails dans la langue de la page où ils se sont abonnés, modifiable sur la page « Mon abonnement ». L'administration garde son adresse secrète sans préfixe : sa langue suit le sélecteur, sinon la langue du site. `ADMIN_PATH` ne peut pas être un code de langue. Restent en français les messages d'erreur de l'API et les résultats des essais (proxy, SMTP). Les traductions allemande, espagnole et portugaise n'ont pas été relues par une personne dont c'est la langue : les corrections sont les bienvenues.

### Comptes

**Paramètres > Accès et sécurité > Comptes** crée un compte par adresse mail (l'inscription libre est dans « Inscription et connexion », ci-dessous), et **Groupes d'utilisateurs** les range. Un compte appartient à des groupes d'utilisateurs, et chaque groupe d'utilisateurs reçoit des **groupes de domaines** (onglet Groupes) avec un niveau : **Lecture** (voir) ou **Gestion** (modifier, mettre en pause, interroger et supprimer les URL de ces domaines). Un domaine qui n'est dans aucun groupe n'est visible que des administrateurs.

- **Activation** : définir `PASSWORD_PEPPER` dans le `.env` (16 caractères au moins, `openssl rand -base64 32`), puis relancer l'API. Sans elle, les comptes sont désactivés et le reste fonctionne comme avant. À sauvegarder avec le `.env` : la changer rend tous les mots de passe inutilisables.
- **Invitation** : la personne reçoit un lien, valable 7 jours et utilisable une fois, pour choisir son mot de passe (12 caractères au moins). Si l'envoi de mails n'est pas réglé, le lien s'affiche dans l'administration pour que vous le transmettiez vous-même.
- **Mot de passe** : jamais gardé. Seule son empreinte l'est (argon2id, avec le poivre `PASSWORD_PEPPER`). Il ne peut pas être relu.
- **Connexion** : la page `/connexion`, protégée par une limite d'essais par adresse IP, par compte et pour tout le site. Le message d'erreur ne dit jamais si l'adresse existe. La session dure 12 heures et se ferme avec « Se déconnecter ».
- **Administrateurs** : le groupe « Administrateurs » existe toujours, il est unique, il ne se supprime pas et ne se renomme pas. Un compte de ce groupe gère toutes les URL du site depuis les pages du site. Il n'ouvre pas l'espace d'administration, qui demande `ADMIN_PASSWORD`. Le contenu privé d'un espace ne lui est ouvert que s'il en est membre (voir Espaces personnels). Le dernier administrateur actif ne peut être ni supprimé ni retiré du groupe.
- **Ce qu'un compte ordinaire fait** : il lit (tout en modes Public et Interne, son périmètre seul en mode Privé) et gère les domaines ouverts en Gestion. La requête d'une URL qui envoie un identifiant, des en-têtes ou un corps (adresse complète, méthode, IP imposée, TLS, identifiant, en-têtes, corps) ne se modifie que par un administrateur : la Gestion garde le nom, la fréquence, les seuils, la pause et les maintenances. Réglages, comptes, abonnés, connecteurs et journaux restent à l'espace d'administration. L'adresse directe d'une URL d'une autre équipe répond « introuvable ».
- **Espaces** : un compte ajoute ses propres URL dans son espace (voir Espaces personnels).

### Espaces personnels

Avec les comptes, chaque personne a **son espace** (page **Mes URL**, une liste de **Mes domaines** dont chaque ligne se déplie, avec une flèche, sur ses URL : chaque URL ou chaque domaine peut être supprimé). Une fois connecté, l'en-tête montre un rond avec la première lettre du pseudo (ou de l'adresse) : son menu mène à **Mes URL**, **Mon compte** et **Se déconnecter**, et la cloche des notifications est à sa gauche. Elle y ajoute ses propres URL, privées par défaut, et invite d'autres personnes.

- **Rôles** : le propriétaire est admin. Il invite par adresse mail comme **Utilisateur** (lit les URL de l'espace) ou **Admin** (gère les URL et invite à son tour). Un compte qui existe est ajouté tel quel, sinon un compte est créé et l'invitation part (le lien est rendu si le mail n'est pas parti). 20 invitations par espace et par jour.
- **Public ou privé** : la visibilité se règle par domaine. Un domaine privé n'est vu que des membres de l'espace, en tous modes. Un domaine public est vu de tous les visiteurs (hors mode Privé). Un domaine est propre à son espace : deux espaces peuvent surveiller le même site sans rien partager.
- **Ajouter et modifier** (admins de l'espace) : « Ajouter une URL » propose un formulaire **Basique** (adresse, nom, fréquence, texte présent dans la réponse, visibilité, icône, alertes) et un formulaire **Avancé**, celui de l'administration sans les réglages refusés ci-dessous (vérifications de la réponse, délai, IPv4 ou IPv6, redirections, seuils d'alerte par phase, essai sans enregistrer, limité à un toutes les 5 secondes). Chaque URL a des boutons **Modifier** et **Maintenance** (mêmes plages planifiées que dans l'administration).
- **Restrictions** des URL d'espace : 10 URL au plus, une mesure par minute au plus, GET ou HEAD, ni identifiant, ni en-tête, ni IP imposée, ni certificat non vérifié, pas d'icône saisie : l'ajout propose une case **Chercher l'icône du site (favicon)**, cochée par défaut, dont la recherche ne contacte que des adresses publiques et ne passe pas par le proxy. **Aucune adresse interne** : le serveur refuse localhost, les réseaux privés, les adresses de métadonnées du cloud, y compris après une redirection ou un changement de DNS. Ces URL ne passent pas par le proxy de sortie.
- **Alertes** : les URL d'espace ne déclenchent aucune alerte du site (abonnés, connecteurs, tickets, certificats, noms de domaine). Les incidents sont enregistrés et visibles. Chaque compte active ses **alertes par mail** dans « Mon compte » : il reçoit, en un mail par passage et regroupé par domaine, les pannes et lenteurs puis les retours à la normale des URL de ses espaces et des domaines des groupes ouverts à ses groupes d'utilisateurs, selon les cases Panne et Lenteur de chaque URL (« Mes URL »). Seuls comptent les incidents nés après l'activation, et ceux de moins de 24 h. Un compte reçoit aussi, s'il le choisit, les certificats et noms de domaine qui expirent et les alertes des groupes de domaines ouverts à ses groupes ; il choisit chaque type et la **langue de ses mails** dans « Mon compte », puis clique sur **Enregistrer les alertes** (une notification confirme). La case **Aussi tout ce qui est public** ajoute à son périmètre les domaines du site, ceux que d'autres comptes ont rendus publics et les groupes, ce qui peut faire beaucoup de mails : éteinte par défaut, sans effet en mode privé, et seuls les incidents qui commencent après son activation sont annoncés. L'envoi de mails doit être réglé.
- **L'administration ne lit pas le contenu privé d'un espace** dont elle n'est pas membre : ni domaine, ni URL, ni mesure, ni erreur, ni réglage, ni membres. Cela vaut pour l'espace d'administration, pour le compte administrateur, pour sa clé personnelle et pour la clé de l'installation. Elle en voit les compteurs, et lit sans les modifier les domaines rendus publics (hors mode Privé). Un administrateur invité dans un espace y a les droits de son rôle, avec son compte. Dans les journaux remis par l'administration, les hôtes de ces domaines sont remplacés par « [espace privé] », que l'archive soit anonymisée ou non (les fichiers du serveur ne changent pas). Supprimer un compte supprime son espace.
- **Suspension** : depuis **Paramètres > Exploitation > Utilisation de la plateforme**, ouvrez le détail d'un compte, puis **Suspendre l'espace**. Les URL de l'espace ne sont plus mesurées et ses alertes ne partent plus, pour tous ses membres. Rien n'est effacé : les réglages, la pause de chaque URL et les mesures déjà faites sont gardés, pendant la durée de conservation habituelle. Les incidents ouverts se ferment avec la mention « Suivi interrompu », sans être annoncés comme un retour à la normale. Les membres sont prévenus par mail quand l'envoi est réglé, et un bandeau le dit dans **Mes URL**. **Réactiver l'espace** relance les mesures. Les seuils d'alerte se comptent alors sur des mesures nouvelles. API : `PUT /api/admin/spaces/{id}/suspension` (administration).
- **Scripts écrits avant ce changement** : avec la clé de l'installation, les listes ne contiennent plus les URL privées des espaces, les appels qui les désignent répondent « introuvable » (404), et ajouter une URL dans un espace (`space_id`), lire ou changer ses membres est refusé. Remplacer les domaines d'un groupe (`domain_ids`) conserve ceux que l'appelant ne voit pas. Un script qui exporte les URL d'un espace utilise la clé personnelle d'un de ses membres.

### Inscription libre, Google et Microsoft

**Paramètres > Accès et sécurité > Inscription et connexion** règle qui peut créer un compte sans invitation. Tout est éteint par défaut : une installation existante ne change pas.

- **Inscription libre** : n'importe qui peut créer un compte. **Par adresse mail** : la personne entre son adresse sur la page **S'inscrire** (`/inscription`, bouton **S'inscrire** de la page de connexion) et reçoit un lien (7 jours) qui confirme l'adresse et sert à choisir le mot de passe. Il faut l'envoi de mails réglé et une adresse de l'interface connue : sans eux, la page S'inscrire répond que l'inscription n'est pas ouverte, même si la case est cochée ici, et le formulaire affiche un avertissement. La réponse ne dit jamais si l'adresse avait déjà un compte, et l'inscription est limitée (5 demandes par heure et par adresse IP, 60 par heure pour tout le site).
- **Google et Microsoft** : les pages de connexion et d'inscription proposent « Continuer avec Google » et « Continuer avec Microsoft » (« S'inscrire avec … » sur la seconde). Il faut déclarer une application chez le fournisseur : console Google Cloud (ID client OAuth, « Application Web »), portail Microsoft Entra (inscription d'application, comptes personnels Microsoft, « Web »). Le formulaire affiche l'**adresse de retour** à y inscrire (`<adresse du site>/api/auth/oidc/google/callback`, ou `…/microsoft/callback`), puis on saisit l'identifiant et le secret du client. Le secret est chiffré avec `SECRETS_KEY` et n'est jamais réaffiché.
- **Sécurité de la connexion** : flux « code d'autorisation » avec PKCE, état lié au navigateur par un cookie, `nonce`, et jeton d'identité vérifié (signature, émetteur, destinataire, expiration). On ne garde que l'adresse et l'identifiant du fournisseur. Un compte n'est créé ou lié que si le fournisseur **garantit l'adresse** (Google : adresse vérifiée ; Microsoft : compte personnel, hotmail, outlook, live). Un compte professionnel ou scolaire Microsoft est refusé. Sans inscription libre, un compte déjà lié se connecte, mais personne de nouveau n'est créé.
- **Limites des espaces** : URL par espace (10), fréquence minimale (60 s), invitations par espace et par jour (20). Plus la fréquence minimale est basse, plus les URL des comptes chargent le serveur.
- **Mes abonnements** (`/mes-abonnements`, dans le menu du compte) : deux rectangles et des flèches, comme la composition d'un groupe, pour choisir les **domaines** et les **groupes** dont le compte reçoit les alertes par mail, à l'adresse du compte. Cette adresse est déjà vérifiée : l'abonnement est confirmé d'emblée, sans mail de confirmation. La recherche garde la sélection (on peut chercher, sélectionner, chercher autre chose, puis une seule flèche), « Tout sélectionner » ne touche que ce qui correspond à la recherche, et « Enregistrer mes abonnements » confirme par une notification. Le compte ne voit et ne choisit que ce qui est dans son périmètre. Ce sont les abonnements du formulaire d'un domaine : ils se défont aussi par le lien des mails (`GET`/`PUT /api/auth/subscriptions`).
- **Notifications du site** : connecté (hors mode privé), la case **Aussi tout ce qui est public** de la page Notifications et de la cloche, cochée par défaut, ne garde décochée que les incidents des domaines de ses espaces (sans les groupes). Le choix reste dans le navigateur.
- **Mon compte** (`/compte`) : choisir son **pseudo** (facultatif, 2 à 30 caractères, demandé aussi à la création du compte, il n'est montré qu'à la personne), changer ou choisir son mot de passe (les autres sessions se ferment), voir comment le compte se connecte, et le **supprimer** : l'espace, ses URL, leurs mesures et les abonnements aux alertes de l'adresse disparaissent. Le dernier administrateur ne peut pas supprimer le sien.

### Clé d'API et scripts

Les scripts utilisent la clé d'API (`API_KEY`) dans l'en-tête `X-API-Key`, à la même adresse que l'interface :

```sh
curl -X POST http://localhost:3000/api/monitors \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://exemple.fr/", "name": "Accueil"}'
```

**Clés personnelles** : avec les comptes, chaque personne crée jusqu'à 5 clés dans « Mon compte » (commençant par `ntw_`), à passer dans le même en-tête `X-API-Key` ou dans `apiKey` du `config.ini` des scripts de rapport. Une clé lit les domaines, les URL, les mesures, les groupes et les incidents que son compte voit, domaines privés compris, et rien d'autre : toute autre demande est refusée (403), y compris avec la clé d'un administrateur. Elle n'est montrée qu'à sa création (la base n'en garde que l'empreinte), ne vaut que tant qu'elle n'est pas révoquée, survit à un changement de mot de passe et disparaît avec le compte. En mode Public, un compte voit aussi les domaines publics : `domainIds` limite un rapport aux siens.

La lecture des données publiques ne demande aucune clé. Les adresses des abonnés, la configuration du mail, les réglages et les réglages de requête des URL (en-têtes, corps, IP imposée, identifiant, vérifications de la réponse) ne sont renvoyés qu'avec la clé. Les identifiants (`id`, `domain_id`, `monitor_id`…) sont des textes de 10 caractères (`JQnOb8zykC`), qu'on ne peut ni deviner ni énumérer.

La liste complète des appels est dans la page **Documentation** du site, section API. La page **Rapport** donne deux scripts (Python et PowerShell) qui relèvent la disponibilité et les mesures de tous les domaines, en CSV pour Power BI. Les fichiers sont rangés par domaine (`layout=flat` dans `config.ini` pour les anciens fichiers communs).

---

## English

This guide describes the ntwrkperf administration area: what it contains, each settings theme, alerts and data retention. Installation and the `.env` file are covered in [INSTALL.md](INSTALL.md#english). The site's **Documentation** page explains the measurements, the charts and the API.

> The interface is available in French, English, German, Spanish and Portuguese. Page and button names are given as the English interface shows them.

![Administration settings: six cards, Monitoring, Notifications, Public site, Data, Access and security, Operations](docs/captures/en/parametres.png)

### Access and security

The administration area is at `/<ADMIN_PATH>`. That address is linked from no page and is not in `robots.txt`. Any other address gets a 404: a first protection, on top of the password.

- **Sign-in**: `ADMIN_PASSWORD` alone. After 5 wrong attempts, it is blocked for a quarter of an hour.
- **Session**: 8 hours, with an `HttpOnly`, `SameSite=Strict` cookie limited to the administration area. Changing `ADMIN_PASSWORD` or `API_KEY` closes every session, and so does restarting the web service (a closed session never becomes valid again).
- **Writes**: only accepted from the site's own pages (an `Origin` check on top of the cookie). Public pages have no write button at all.
- **On the Internet**: put an HTTPS server in front of the site so the password never travels in clear text (see [INSTALL.md](INSTALL.md#english), step 5).

### What the administration area contains

- **Dashboard**: the state of collection, the incidents to handle, the detected maintenance and the affected groups (see below).
- **Monitored URLs**: add, edit, pause, delete. Each URL has its **Outage** and **Slowness** checkboxes, with a "check all" box at the top of each column. Pause and delete are in the row’s “⋯” menu and on the URL’s edit page. Every deletion or reset asks for confirmation in place.
- **Groups**: bring domains together under a name (see below).
- **Settings**: the summary above, six cards in two rows, then one page per setting with its help on the right. Settings that come from `.env` are shown read-only. The others apply within seconds, without a restart.

| Theme | Pages | What you set there |
|---|---|---|
| Monitoring | Credentials, Default values, DNS resolution, Proxy | What concerns the monitored targets. Credentials for protected URLs (Basic, Bearer or header), encrypted in the database with AES-256-GCM and `SECRETS_KEY`, never shown again. Changing a value updates every URL that uses it. After a redirect, the credential, headers and body of a URL are only sent to the same protocol, host and port. The default values of a new URL (frequency, timeout, redirects, measurement scope, alerts), the same in the administration, in **My URLs** and in the API. Originally, redirects are followed and the full path is measured. On the same page, the maximum number of redirects applies to every URL, existing ones included: 9 by default, which makes 10 requests per check, adjustable from 1 to 10. The primary DNS server and up to two fallbacks, which override `DNS_SERVER`. The outgoing proxy (see Proxy). |
| Notifications | Alerts, Alerts by group, Email sending, Connectors, Subscribers | The shared alert settings (see below), each group's rules, the SMTP server with a test email, the messaging connectors and the subscriber list. |
| Public site | Site mode, Site language, Displays, Address and search engine optimisation | Public or Internal mode (see below), the default language, the list displays and the map's dependency layer, the public address, `robots.txt` and `sitemap.xml`. |
| Data | Database, Saved pages | The size of each table, how long measurements are kept and how long saved pages are kept (see below). |
| Access and security | Administration access, Sign-up and sign-in, Accounts, User groups, Keys and encryption | Who gets in and with which rights: the session and password attempts, free sign-up and sign-in with Google or Microsoft, accounts and their groups (see Accounts), whether keys are set (never their value). |
| Operations | Platform usage, Platform health, Logs, Version and status | What the site and each personal space consume (see Platform usage). How ntwrkperf itself runs: spot an anomaly (collection service, database, background tasks, sending, API, resources), read the logs and prepare the archive for support, then check the installed version and the collection service's last signal. |

### Scheduled maintenance

In **Monitored URLs**, each row has, in this order, **Edit · Maintenance · Alert · Delete · Pause**. **Maintenance** opens `/<space>/urls/<id>/maintenance`: window in progress, next occurrences, series, paginated history and **Create a maintenance**.

- *Rights*: the administration and the accounts that manage the URL, reading included. The name and the comment are never published or logged.
- *One-off or recurring*: immediate or dated start, duration or end date. A series is daily, weekly (several days) or monthly (day of the month or weekday rank), endless, until a date or after N occurrences. The preview gives the next five occurrences, computed by the server as at execution.
- *Times*: the rule keeps its IANA time zone and local start time, the elapsed duration is fixed. A time that does not exist (spring forward) is refused for a one-off window, with a suggestion, and skipped for a series. A repeated time runs on its first pass only. A month without the requested day is skipped. The proposed time zone is the browser's (spaces have none).
- *Two modes*: **keep checking without sending alerts** (measurements remain) or **suspend checks** (no request, no invented check, no catch-up). If several windows are active, suspension wins.
- *Alerts and incidents*: no incident, outage or slowness alert, or recovery for the URL during the window, and nothing is replayed afterwards. An open incident stays open until a new conclusive measurement. Certificate, domain name and platform alerts are not muted. Measurements made during a window do not open a group incident, but the failure of another URL of the group alerts as usual.
- *Display*: purple in every view and in the history bars. After the window, the URL is "waiting for the next check" until a measurement arrives. Manual pause takes precedence.
- *Indicators*: a check made during a window counts as maintenance, whatever its result (a 503 is not counted as a failure). Its code and error stay recorded. Latencies of successful responses are computed as usual. Suspended checks are not expected by collection coverage.
- *Precision*: bounds count to the minute, and the collector judges them at the start of each check. A new window is picked up within 10 seconds. A request already sent runs to its end and keeps the context of its start.

### Dashboard

![Dashboard: collection running, four counters, incidents to handle, maintenance, groups to look at, 24-hour activity and operations](docs/captures/en/tableau-de-bord.png)

The dashboard answers three questions within seconds: is collection working, which services need attention, which URLs are in maintenance. Present anomalies come before history.

- *Rights*: the administration. A single server-side read (`GET /api/admin/dashboard`, administration only) carries every figure; no secret (sending credentials, maintenance word, response content) comes out of it.
- *Steps*: open the administration area (the dashboard is its home page). Read the status line under the title, then the red or orange banner if there is one, then the four counters, then the **Incidents to handle** list. Clicking "Open the page" or "See the group" leads to the object concerned.
- *Expected result*: in a normal situation, "Collection running" and "No open incident", followed by the latest recoveries.

**The collection state** tells three moments apart: the last measurement received, the collection service's last signal and the last refresh of the screen (every 30 seconds). A new API response does not prove that a new measurement arrived: the state comes from the platform health (service signal: late after 45 seconds, stopped after 3 minutes) and from the age of the last measurement (three times the fastest URL's frequency, 2 minutes at least, plus one minute). When collection is interrupted, late or starting, a banner gives the time of the last reliable result and links to **Platform health**. The blocks keep their last values with the "Outdated data" label: the dashboard never writes "No open incident" from outdated values.

**The four counters** each say what they count:

| Block | What is counted | A click leads to |
|---|---|---|
| Monitored URLs | URLs, each in a single state (online, slow, failing, no data, paused), and distinct domains. "Including N in maintenance" is an attribute of online URLs, not one more state: it does not add up. | The URL list, filtered by state (failing, slow, paused, in maintenance). |
| Affected groups | The evaluated groups, without "No group": how many are failing or slow under their AND / OR rules, root groups and subgroups told apart. A URL filed in three groups remains a single URL in the URL summary. | The list of groups to look at, further down. |
| Open incidents | The current stock: URL incidents and group incidents, separately. "N incidents opened in the last 24 h" is another number (opened during the period, resolved or not). | The list of incidents to handle (same total), and the public page of open incidents. |
| Maintenance | URLs in scheduled maintenance or whose last measurement detected maintenance, each counted once (see below). | The list of URLs in maintenance. |

**Incidents to handle** are sorted by severity (outage before slowness), then by age, in a stable order. Each row gives the object, the state, the latest finding (HTTP code and error of the last measurement, phases beyond their threshold, or the affected members of a group) and the duration **since the incident was opened** (the first observed failure may be earlier). An incident open for more than 24 h is included. **Signals to watch** are kept apart and are not counted among open incidents: a failing URL whose incident is not open yet (for example "2 consecutive failures out of 3 required"), or whose alerts are turned off.

**Detected maintenance** is what the engine recognised at the last measurement, even with an HTTP 200 code (the URL's maintenance word is in the response). The dashboard shows the target, the time of the last detection and, when the run fits within the last 24 hours, its observed start. Neither the configured word nor the response content is shown. A paused URL, or one whose last measurement is too old, is never counted as in maintenance. As soon as the response is normal again, the URL leaves the list. Maintenance neutralises the URL's alerts, not the recording of the measurement. The **Maintenance** panel also lists URLs in scheduled maintenance, with the end time and the mode (see [Scheduled maintenance](#scheduled-maintenance)).

**Dependency affected**: under the list of groups to look at, the groups that are fine by their own measurements but whose declared dependency (see "Dependencies between groups") is failing, slow or without recent data. The dashboard gives the dependency path and the label of the declared link. These groups are not counted among the affected groups: a declared link guides the investigation, it does not prove the cause. Nothing is shown when the dependency layer is turned off.

**The 24-hour activity** counts the URL and group incidents opened during each hour, resolved or not. An hour with no measurement at all is **unknown** (hatched): it is not zero. The last hour is partial. An equivalent table is read by screen readers.

**Operations**: measurements of the last 24 hours and collection coverage, the state of email and connector sending (a configured channel does not prove the last sending succeeded: connectors whose last sending failed are counted), confirmed and pending subscribers, database size, and links to **Platform health**, **Logs** and **Database**.

If a part cannot be read, it says so in its place with a "Try again" button that re-reads only that part, and the others stay displayed with their last state. Nothing is calculated in the browser: states, groups and incidents come from the server, with the rules used everywhere else.

### Groups

A group brings domains together under a name, for example "Production" or "Clients". The **Groups** tab of the administration area has two parts:

- **All groups**: the list, with each group's number of domains. Click a group (or “Domains”) to choose it, rename one with "Rename", remove one with "Delete", and create one by typing its name (60 characters at most, unique regardless of case, 200 groups at most).
- **Two rectangles**: on the left "Domains", on the right the group. Each rectangle has a search box and a "Select all" button (the domains that match the search). A selected domain stays displayed when the search changes: search, select, search for something else, select, then click the arrow once. Click domains to select them, then the right arrow to add them or the left arrow to remove them. The arrows only prepare the group: "Save the domains" saves it, and a notification confirms it. Groups changed but not yet saved are marked "unsaved", and leaving the page asks for confirmation.

When **adding a URL**, the form offers the groups to tick: the URL's domain joins them (without leaving its other groups). A domain can be in several groups. Deleting a domain removes it from its groups. Groups work as a filter: when any exist, the domain list has a "Groupe" selector next to the search box, which applies to all four views (`?groupe=<identifier>` in the address). Groups are only managed in the administration area, in internal mode as in public mode, so the secret address is never revealed.

#### Subgroups

A group can contain others, up to **three levels** ("World › Europe › France"). Each group's **In** choice puts it inside another (or at the top level), and the creation form offers the parent. A loop (a group inside one of its subgroups) and a fourth level are refused. A group's domains include those of its subgroups: the list filter, the counts, the history and account access count them. For its alert rules, each subgroup counts as **one member**, hit according to its own rules (even when its alerts are off): an AND group is down only if all its domains and all its subgroups are. A subscriber, a connector or a user group that follows a group also receives the incidents of its subgroups. Deleting a group moves its subgroups to the top level.

#### Dependencies between groups

Below the two rectangles, **Dependencies between groups** declares that a group depends on another ("A → B": A depends on B), with an optional label and a **required** or optional nature. On the map (by group), the "Show dependencies" box draws these relations as purple arrows and marks the **potential impact** of an affected group (down, slow or without data) on those depending on it, directly or not: "risk linked to Authentication", "indirect dependency to check". It is a display layer: it changes neither a group's state, nor availability, incidents or alerts, and sends no notification. A declared link guides the investigation; it does not prove the cause.

Refused: a group depending on itself, a duplicate, a loop (the message gives the path, for example "Authentication → Shop → API → Authentication") and an unknown group. Deleting a group removes its dependencies. Only the administration writes them; an ordinary account only sees those whose two groups are in its scope, and the impact is computed on those groups only. **Settings > Public site > Displays** turns the layer off without deleting the dependencies.

Dependencies live in the `group_dependencies` table, created at startup (version 2.5.6). Rollback: an earlier version ignores it; to delete it, `DROP TABLE group_dependencies;` then `DELETE FROM app_settings WHERE key = 'map_dependencies';`.

API: `GET /api/groups/dependencies` (`enabled`, `edges`, `impacts`: for each group, the affected groups it reaches, with the shortest path and `required`), `POST /api/groups/dependencies` (`group_id`, `depends_on`, `label`, `required`), `PATCH` and `DELETE /api/groups/dependencies/{id}`. Each successful write is an info line in the API log ("dépendance ajoutée", "modifiée", "supprimée").

#### Group alerts

The **Alerts** button of each group (next to Renommer and Supprimer) opens a window that decides when the whole group is down or slow. Two rules per alert type, **AND** or **OR**:

- **A domain is hit** when one (OR) or all (AND) of its URLs are.
- **The group is hit** when one (OR) or all (AND) of its domains are.

Example: "a domain is down when one of its URLs is" and "the group is down when all its domains are" alerts only when every domain of the group has at least one URL down. Slowness rules work the same way, and a URL that is down also counts as slow. When both outage and slowness hold, the outage wins.

A URL's state for the group is read from its measurements, like the opening of a URL incident: down when its last N measurements failed, slow when its last N went over a threshold (N is the URL's failure count, 3 by default). It does not depend on the URL's own Panne and Lenteur boxes: untick them to receive only the group's alert. Measurements in maintenance and paused URLs do not count, nor do URLs without enough measurements yet.

A group incident appears on the Incidents page and in the bell. It is announced by email to the group's subscribers and to those of all domains, and to the connectors that follow the group (Connecteurs page: groups, besides domains). The rules also set the group's state shown in the list, even when its alerts are off.

The **Settings > Notifications > Alerts by group** page shows, read-only, how each group alerts: its rules in plain words, the alerts its URLs send on their own (with a **double alert** warning when the group and its URLs both alert), the connectors that follow the group, its subscribers, and the recipients of every alert (connectors and subscribers on "all domains"). Domains without a group are listed too. "Modifier" opens the group's settings window.

#### Display by group

Next to the period selector, **Domains / Groups / My sites** (shown when groups exist or an account is signed in) changes the display. **My sites** (`?affichage=perso`) keeps only the domains of the spaces the signed-in account owns; the **Including my subscriptions** box (`&abonnements=1`, remembered by the browser) adds the domains it is subscribed to, directly or through a followed group. An old `?affichage=mes` link still works. **Groups** switches the list to groups: one entry per group in every view (list, grid, honeycomb, favicons, map), each subgroup under its parent, with its state, counts, availability over the period and history. With AND, a group can stay online while a domain is down: the counts always show it. The **No group** entry gathers domains that are in no group (`?groupe=aucun`). A click opens the group's domains.

### Alerts

Each URL has two checkboxes in **Monitored URLs**: **Outage** and **Slowness**. The checkboxes at the top of the list set them for every displayed URL at once, search and filter included. The same settings are in the URL's form, and their defaults in **Settings > Monitoring > Default values**.

- **Outage**: an incident opens after N failures in a row (3 by default) and closes on the first success.
- **Slowness**: beyond the thresholds set on the URL, phase by phase. With no Total threshold, the URL is compared to its usual time: median and spread of its successful requests over the last 7 days, recomputed every hour, with no alert before 24 hours of measurements. In **Settings > Notifications > Alerts**, the *sensitivity* (3 usual spreads by default) and the *minimum gap* (300 ms) tune the trigger. Thresholds apply to the durations of the URL's **measurement scope**. After a change of scope, the usual time is recomputed from the new measurements. A slowness incident that closes at that moment has the state "Tracking interrupted": no return to normal was observed.
- **Certificate**: one alert when it goes under the orange threshold, one under the red threshold (30 and 7 days by default), only once per certificate and per domain, with the hosts that present it. Each check reads the certificate of every https destination on its path, redirects included, with no extra request. A proxy's certificate is not tracked. The same thresholds colour the date in the interface, which shows the nearest expiry and its host. A renewed certificate starts over. The collection service (`checker` container) also inspects the host of each https URL once a day (and as soon as the check sees another certificate): the chain, the negotiated version and suite, what the server still accepts (TLS 1.0, RC4, 3DES, CBC, RSA exchange) and the certificate's defects. A green, yellow or red padlock next to each domain name sums it up, and a click opens the details. It is also red when a check refused the certificate of a destination. The hosts that redirects lead to are not inspected: for their chain and TLS configuration, add a URL on that host. A certificate that **changes authority** (Let's Encrypt → another) sends a certificate alert; a renewal by the same authority is only recorded.
- **Domain name**: one alert when the domain name approaches its end (30 and 7 days by default). The date is read once a day from the registry's public directory (RDAP). Only the domain name is sent to it. Some extensions do not publish this date. It shows on the domain page.
- **Maintenance**: in the URL form's "Expected response", a word that appears on the maintenance page. If the response contains it, whatever the status code, there is no incident and no alert, and the received page is kept. Its timings count in no average or p95 (it answers fast and says nothing about the speed of the site); it still counts in availability. The latency chart still draws its phases, so as not to leave a gap: when a slice has no other measurement, and always in raw data.

Certificate and domain name alerts can be turned off in **Settings > Notifications > Alerts**.

### Emails and subscribers

Alerts are sent from an ordinary mailbox. The server is set in **Settings > Notifications > Email sending**: server, port, login, password, sender. A button tries the form's values before saving them. The password is encrypted in the database with `SECRETS_KEY` and never shown again. It is only used for the server, port and login it was entered with: if one of them changes, enter it again, to test as well as to save. At OVH: `ssl0.ovh.net` port 465 for an MX Plan mailbox or one included with web hosting, `pro1.mail.ovh.net` port 587 for an Email Pro mailbox (the server number is in the OVH customer area). Authentication follows what the server offers: PLAIN, otherwise LOGIN (Exchange, Email Pro, Microsoft 365 servers). Every email accepted by the sending server is written to the logs (Info level). Without saved settings, no email is sent. "Clear settings" removes them. The old `SMTP_*` variables of an existing `.env` are copied there once when updating, then ignored.

The administration area can also subscribe an address to a **group** (**Settings > Notifications > Subscribers**): it then receives the whole group's incidents. A subscriber to all domains also receives group incidents.

**Rights of subscribed addresses.** The rights of an address are read again just before each email. In Internal and Public modes, the site's domains and the groups can be followed with or without an account. In Private mode, an address follows only what the active account that holds it can see, and "all domains" is limited to those. A subscription that is no longer allowed is **suspended**: nothing is sent, nothing is deleted, and it resumes if the right returns. Alerts withheld in the meantime are not sent later. An administrator can authorize an address without an account (an on-call team, for example): subscribing it from **Subscribers** or with the API key counts as an authorization, and **Authorize…** settles a suspended subscription. **Withdraw authorization…** suspends it again. Through the API: `PATCH /api/subscribers/{id}` with `{"authorized": true}` or `false`. A space domain does not join the site's groups, and a private space domain that is already in one no longer counts in the group's state or in its alerts.

Anyone can subscribe from a site domain's page. The address receives nothing until it clicks the confirmation link, and every email contains a link to stop the alerts. **Settings > Notifications > Subscribers** lists subscribers and can subscribe an address to every domain. Each line says whether an account holds the address, and how many domains, groups and URLs its active subscriptions cover, each domain counted once. “Detail” separates the domains chosen one by one from those added by groups, for which the address receives the group alerts and not those of each URL.

A space domain cannot be followed by subscription, since site alerts do not cover it: its page does not offer it, and `POST /api/subscriptions` as well as `PUT /api/auth/subscriptions` answer 409. Members set these alerts in “My account”. Subscriptions created before this rule remain recorded, send nothing and can be removed.

URLs of one domain that go down together make a single email. When a large share of domains goes down at once, the email flags it as a likely general outage, which usually comes from the monitoring side's network.

An email refused for a temporary reason (busy or unreachable server) is retried, from 30 seconds up to 15 minutes, for 24 hours: only the subscribers who did not get it receive it, never twice. An address refused for good is not retried.

To keep emails out of spam folders, the sender's domain must publish an SPF record and sign its mail with DKIM.

### Connectors

The same alerts can also go to a messaging service, with no mail server: **webhook** (a JSON POST, with an optional HMAC signature), **Slack**, **Discord**, **Microsoft Teams** ("Workflows" flow), **Telegram** and **ntfy**.

In **Settings > Notifications > Connectors**, add a connector, choose all domains or only some, and **Test** sends a real message before you save. The webhook address and tokens are encrypted with `SECRETS_KEY` (without it, a connector cannot be saved) and never shown again. A token, a password or a signing key is only used for the destination and the account it was entered with: if the address, the user, the conversation, the project or the table changes, enter it again, to test as well as to save. A failed delivery is retried (from 30 seconds up to 15 minutes) for 24 hours, and never arrives twice.

A webhook receives:

```json
{"source": "ntwrkperf", "status": "down", "title": "Panne : exemple.fr", "text": "…", "link": "https://…/monitors/…",
 "mass": false, "sent_at": "2026-12-07T20:05:36Z",
 "alerts": [{"event": "down", "domain": "exemple.fr", "monitor_id": "JQnOb8zykC", "name": "Accueil",
             "url": "https://exemple.fr/", "cause": "timeout", "started_at": "…"}]}
```

`status` is `down`, `slow`, `resolved`, `closed`, `certificate`, `domain`, `checker_down`, `network_down` or `test`. A `down` alert also carries `failed_phase` and `failed_step` when the request stopped before the end. A `certificate` alert carries `host`, the hosts of the domain that present this certificate: one entry per certificate and per domain, even if several URLs meet it. `slow_closed` (status `closed`) says that the tracking of a slowness stopped after a change of the measurement scope: a tool that closes its alerts on `slow_resolved` must handle it too. With a signing key, the `X-Ntwrkperf-Signature: sha256=…` header carries the HMAC-SHA256 of the body.

**Jira and ServiceNow tickets.** Two connectors open a ticket for each incident instead of sending a message: one per URL incident and one per group incident, opened when the incident opens and updated when it resolves.

- **Jira** (Cloud and Data Center, REST API v2): address, project key, issue type (Bug by default), optional priority, token. Cloud: the account's email and an Atlassian API token. Data Center: a personal access token, no email. On resolution the ticket gets a comment, then it is closed if you give the number of the closing **transition** (it depends on your project's workflow).
- **ServiceNow** (Table API): instance address, a service account, the table (`incident` by default), urgency and impact (1 to 3), an optional assignment group. On resolution the state becomes "resolved" (6 by default, adjustable) with a close code and note.
- A slowness whose tracking is interrupted by a change of scope adds a comment or a work note, and the ticket stays open.
- The ticket reference is saved before delivery is recorded: a retry after a failure never creates a second ticket. If your instance refuses the closing (different workflow, mandatory field), the comment or work note is still added and the error shows on the connector: the ticket must be closed by hand.
- **Test** checks access (read-only) without creating a ticket. Certificate and domain name alerts do not create tickets. For any other tool (ITSM, GLPI…), the signed JSON webhook remains the entry point. These two connectors were only tried against fake servers, not a real Jira or ServiceNow.

### Proxy

**Settings > Monitoring > Proxy** sends measurements, the URL test, icon lookup, the domain name directory and the connectors through an HTTP proxy. Give its address (`http://host:port`), optionally a user and a password (encrypted with `SECRETS_KEY`, never shown again, to be entered again if the address or the user changes), and the **excluded** hosts (a host, a domain and its subdomains, an address, a `10.0.0.0/8` network, or `*`). Local addresses never go through it. With nothing set here, the `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` variables of the `.env` apply as before. **Test the proxy** connects, asks for a tunnel and reads the answer (200, 407 for refused credentials, 403 for a forbidden destination).

Behind a proxy, the measured DNS is that of the proxy's name and the recorded address is its own. The connection is the TCP connection to the proxy. In HTTPS, the proxy's answer to its `CONNECT` request is one more phase, **Proxy**, between the connection and TLS. Three **displays**, losing nothing (both times are always recorded, you can switch afterwards):

| Display | What the chart and tables show |
|---|---|
| Detailed | the connection to the proxy (TCP) and its answer (Proxy) as two phases |
| Proxy (default) | a single Proxy phase: its connection and answer together |
| None | everything in a single phase, named Connection |

The "my network is down" safeguard tests the proxy itself instead of public addresses: an unreachable proxy is announced as an interruption of the collection service's network, and failed measurements are then ignored. A URL's TCP threshold counts the connection and the proxy's answer.

### Monitoring reliability

- **"My network is down" guard**: when a measurement fails, the collection service checks that it can still reach the Internet (a TCP connection to 1.1.1.1, 8.8.8.8 and 9.9.9.9, or your own addresses). If it cannot, its own connection is down, not your sites: the measurement is ignored, with no incident or alert. It only applies once those addresses have answered at least once, so an installation without Internet access keeps all its alerts. For internal sites, enter your gateway's address.
- **Collection service heartbeat**: the collection service writes a heartbeat every 15 seconds. With no news for 3 minutes, the API warns, then once more when it resumes.
- **Collection service network**: if its network stays down for more than 2 minutes, the API warns too, then again when it is back, with the outage duration.

These messages go to the "System alerts" addresses (**Settings > Notifications > Alerts**, 5 at most) and to the connectors that follow every domain. A banner at the top of the site shows it as well, and **Settings > Operations > Version and status** shows the collection service's state. The details (collection, database, tasks, sending) are in **Platform health**, below.

### Platform usage

**Settings > Operations > Platform usage** shows what the site and each personal space consume: domains, active and paused URLs, checks over the last 24 hours, frequencies, quota and alert subscriptions. The summary adds up the site and the spaces. The list of accounts can be sorted and filtered (quota at 80 % or more, no sign-in for 90 days, pending invitations), and includes accounts without a space.

The page gives numbers. It receives no domain name, address or response from a private space. A URL counts once, in its owner's space, even if several members see it. The 24 hours end when the page is opened, and the exact bounds are shown under the summary. The page does not refresh by itself.

API: `GET /api/admin/usage` (administration).

### Platform health

**Settings > Operations > Platform health** tells whether ntwrkperf is working: is the collection service running, does it produce the expected measurements on time, and where is a delay or a loss? At the top, the state of each component then, on three separate lines and only when they exist, the reason for the state, the age of the data it rests on and a recommended check. Below: the path of the slots, the collection service's network, the database, background tasks, sending, the API and the web server, each process's resources, trends and the timeline. The page refreshes every 15 seconds.

**Spotting a platform anomaly.**

- *Goal*: know whether ntwrkperf itself is working, regardless of the state of the monitored sites.
- *Rights*: the administration (`ADMIN_PASSWORD` password).
- *Steps*: open **Settings**, the **Operations** card, then **Platform health**. Read **Component states** at the top of the page. For a component that is not *normal*, read the reason, the age of the data and the recommendation shown under its name, then the matching section further down (collection, database, tasks, sending). If the recommendation points to the logs, open **Logs** in the same card.
- *Expected result*: every component *normal*, and a collection coverage close to 100%. A 100% coverage with HTTP failures means collection works and the sites are the ones failing.

![Platform health: component states, then measurement collection](docs/captures/en/sante.png)

**States.** *Normal*, *degraded*, *stopped*, *unknown* (nothing allows a conclusion: for example the database is unreachable, so the heartbeat cannot be read, and the collection service is not declared stopped for all that) and *stale data* (the last published state is too old to describe the present, without being old enough to conclude it has stopped). With no active URL, collection shows "no measurement expected".

**How it is measured.** Each process (collection service, API, web server) keeps its counters in memory: atomic operations on the path of a measurement (170 to 260 ns, no allocation), never a write or a network call per measurement. The collection service publishes its state with each heartbeat (every 15 s, in the same setting as before), and each process keeps a sample every 5 minutes (table `platform_samples`). State changes (start, failing then restored writes, failing task, interrupted network…) go into the timeline (table `platform_events`). Counters start again from zero at each start: each state carries its process's generation, and two states of different generations are never subtracted (no negative rate, no double counting). Durations come from the monotonic clock, dates are in UTC. No URL, address, channel name or error message is published: closed categories and numbers.

**The path of a slot.** An active URL has one slot per interval, from its first measurement, like the scheduler's timer (the schedule is not changed). The counts always reconcile: *expected = missed + started*, and *started = in progress + saved + set aside + lost writes + abandoned*. The page checks it. Example, over 100 slots: 3 missed, 97 started of which 2 set aside (collection service network), 1 lost write and 94 saved results, among them 5 HTTP failures: the collection coverage is 94%. The 5 failures are the state of the sites, not of the collection, and do not lower it.

#### Metrics dictionary

| Signal | Definition | Unit, type | Producer | On restart, unknown |
|---|---|---|---|---|
| Expected slots | Due slots of an active URL (not paused) | number, counter | collection service, at the start of each measurement | back to 0 |
| Missed slots | Never started: the previous measurement overran them (the timer then drops ticks) | number, counter | collection service | back to 0 |
| Started, in progress | Started measurements; started and not yet finished | number, counter; gauge | collection service | back to 0 |
| Saved | Result written to the database (a 503 is a check carried out) | number, counter | collection service, after the write | back to 0 |
| Set aside | Failure ignored: the collection service's network was interrupted | number, counter | collection service | back to 0 |
| Lost writes | Result lost: the write failed (no incident is opened) | number, counter | collection service | back to 0 |
| Abandoned | Measurement interrupted by a change or pause of the URL, or by the collection service stopping | number, counter | collection service | back to 0 |
| Result categories | ok, maintenance, http (unexpected response), timeout, dns, connect, tls, proxy, other | number, counters | collection service, at the write | back to 0 |
| Start delay | Gap between a slot's due time and the start of its measurement | ms, histogram | collection service (monotonic clock) | empty without measurement |
| Measurement duration | From the request to its result | ms, histogram | collection service | empty without measurement |
| Writing a result | Time to save it in the database | ms, histogram | collection service | empty without write |
| Last result, last reload | Last successful write; last reload of the URLs | UTC date | collection service | empty until the first |
| Background tasks | Per task (summaries, purge, partitions, usual time, emails, connectors, icons, expiry, TLS): runs, failures, last success, duration, planned rhythm | number, date, ms | collection service | "not tracked" if the task does not report its errors |
| Sending | Per channel type (mail, slack, webhook…): successful and failed runs, channels waiting for a retry and first failure of the oldest one | number, gauge, date | collection service | back to 0 |
| Collection service network | Guard (active, interrupted, since when), switches, last recovery, resolutions by a fallback DNS | state, number, date | collection service | back to 0 |
| Database connections | Open, in use, waits and waiting time for a free connection | number, ms (cumulative) | collection service, API | back to 0 |
| PostgreSQL round trip | Ping from the API to the database, at each read of the page | ms, gauge | API | "unreachable" |
| Partitions | Number of measurement partitions and last day covered | number, date | API | — |
| API requests | Per route group (first segment of the path, closed list): count, 4xx, 5xx, timeouts, duration | number, ms | API | back to 0 |
| On-demand measurements | "Poll now" and "Test", outside the slots | number, counter | API | back to 0 |
| Web server relay | Calls passed to the API, without an answer, timeouts, 5xx responses, per minute over 15 minutes | number, ms | web server | back to 0 |
| Resources | Resident memory, object memory, goroutines, garbage collector, CPU time, container limits | bytes, number, s | each process | "not measured" outside Linux, or without a known limit |

A missing value is never a zero: a quantile without observation is empty, an unknown limit is "not measured". Quantiles are estimated from fixed buckets (1, 2, 5, 10, 20, 50, 100, 200, 500 ms, 1, 2, 5, 10, 30, 60 s): an approximation, to within the bucket width. Clock drift is not measured: nothing serves as a reliable reference.

#### Thresholds

| Component | Degraded or stopped when… | Why this threshold |
|---|---|---|
| Collection service | heartbeat older than 45 s: stale data; older than 3 min: stopped | three missed heartbeats; 3 min is the watchdog's historical threshold |
| Collection | heartbeat present but no measurement started for two intervals and a minute; a lost write; coverage under 90% (10 slots at least); p95 delay beyond 10 s or half the shortest interval; no result for two intervals and a minute | a measurement can fall just after the window; a lost write is lost data; 90% lets a brief network incident through |
| Database | round trip beyond 500 ms; today's partition missing; p95 write beyond one second; more than one second waiting for a connection | a normal write takes a few milliseconds |
| Background tasks | last run failed; no success for two rhythms and 15 min; running for as long | an hourly task may slip by one run without an alert |
| Sending | a channel failing for more than 15 min | retries go up to 15 min apart |
| API, web server | more than 5% errors (20 requests at least); a timeout | — |

#### Internal alerts

Setting at the bottom of the page: **do nothing**, **record in the timeline only** (default) or **notify the system alerts**. An episode groups all symptoms: it opens after 5 minutes of degradation (minimum duration) and closes after two normal evaluations in a row, one minute (hysteresis). In "notify" mode, at most one message when it opens and one when it ends, to the system alert addresses and connectors, never in a loop: if a channel is itself down, the send is not retried. A stopped collection service and its interrupted network keep their own messages and are not counted twice; an unknown state triggers nothing. A collection failure opens no incident on the sites: an unwritten result is never counted as a failure.

#### Diagnostic guide

- **Collection service stopped**: `docker compose ps`, then `docker compose logs --tail=100 checker` (fatal error, restart loop). Start it again with `docker compose up -d checker`.
- **Stale data**: the collection service beats late; look at its resources (CPU, memory, container limits) and the database (round trip).
- **Unknown**: the database is unreachable. `docker compose ps db`, `docker compose logs db`, disk space (`df -h`). The collection service may still be measuring but no longer writes: its lost writes will show when the database is back.
- **Collection, no measurement started**: the scheduler is blocked while the heartbeat goes on. Collection service logs, then restart.
- **Collection, missed slots**: some measurements last longer than their interval (timeout too long, slow site). Lengthen the interval or shorten the timeout of those URLs.
- **Collection, lost writes**: the database refuses or is slow (see Database). Measurements from that period are missing from the charts.
- **Collection, delay**: the collection service is overloaded (many fast URLs, limited CPU).
- **Slow database, connection waits**: heavy queries in progress (summaries, purge on the hour), disk, or too many simultaneous queries.
- **Today's partition missing**: the "Partitions" task fails; collection service logs (table creation rights).
- **Task failing or late**: collection service logs, filtered on the task; "Summaries" and "Purge" must succeed every hour.
- **Channel failing**: **Settings > Notifications > Connectors**, Test button (address, token, outbound network).
- **API, 5xx errors or timeouts**: `docker compose logs api`, looking for "requête en erreur".

**What needs external monitoring.** If the whole installation is down (machine, Docker, database), nothing can report it from inside. Have an external tool query the API's `GET /health` (which also checks PostgreSQL) from another machine.

**Volume and cost.** One sample per process every 5 minutes, about 5 KB of JSON (2 KB once compressed by PostgreSQL): 288 a day per process, about 1.5 MB a day for the collection service and the API, kept 14 days (about 20 MB at most), plus a few events a day kept 30 days. A 5-minute resolution is enough for trends from 1 hour to 14 days; the present state comes from the heartbeat (15 s) and the API (live). Measured on the same local load (200 URLs every 5 s, 180 s, test database), before and after: same throughput (7,360 checks), CPU time 9.1 s then 8.9 s (difference within measurement noise), peak resident memory 30.1 MB then 30.7 MB, as many heartbeat writes (12). Per measurement: 170 to 260 ns, no allocation; per publication: about 30 µs. Limits of the test: a single machine, fast local targets (20 ms) without real network latency, one run per version.

**Rollback.** The two tables `platform_samples` and `platform_events` are new and nothing else depends on them: going back to the previous version leaves them in place harmlessly (`DROP TABLE platform_samples, platform_events` to remove them). The heartbeat keeps its previous fields; the detailed state is added to it (field `telemetry`), which an earlier version ignores.

API: `GET /api/admin/platform?window=1h|24h|7d|14d` (administration) returns the component states, collection service and API details, trends and timeline; `GET/PUT /api/settings/platform` {alert_mode: off | observe | notify}. `GET /health`, `/api/admin/stats`, `/system` and `/tables` keep their shape.

### Logs

**Settings > Operations > Logs** sets what the services write, without a restart (services re-read the setting every 10 seconds).

- **Level**, each containing the previous ones: *Aucun* (off), *Erreurs* (internal service errors; a target answering 503 is not one), *Avertissements* (anomalies: fallback DNS, suspended purge, opened incident, refused administration login, low disk space), *Informations* (default: starts, settings changed, incidents, alerts), *Débogage* (one summary per check and per application call, with durations and whether it was saved) and *Trace* (every step: DNS, connection, TLS, response, database write, incident decision, sending). *Trace* applies to the whole platform, without a filter, and stays on after a restart: expect about 15 lines and 3.4 KB per check.
- **Following a check**: all its lines carry the same `run_id` and `seq` gives their order; a URL is found by its `monitor_id` (the one in the address of its page), an incident and its alerts by `incident_id`. See [docs/journalisation.md](docs/journalisation.md) (in French): events, fields, examples, volumes and limits.
- **Never written**, whatever the level: URLs, IP addresses, domain names, typed names, email addresses, headers, secrets, page content, the free text of errors. Only expected fields come out.
- **Services**: `api`, `worker` (the collection service), `web` (the interface's web server) and `bdd` (database events seen by these services: rollups, purges, partitions). PostgreSQL's own logs are not set from here (`docker compose logs db`).
- **Files**: a single file (`ntwrkperf.log`) or one file per service (`api.log`, `worker.log`, `web.log`, `bdd.log`), in the `LOG_DIR` folder (Docker volume `logs`). Every line also stays on the containers' output (`docker compose logs`).
- **Rotation**: file size (10 MiB by default) and number of files kept (5, the current one included). A full file becomes `.log.1`, the previous one `.log.2`… and the oldest disappears. Several services can write to the same file: rotation is protected by a lock.
- **Minimum free space** (10% by default, or in GB): below it, the oldest rotated files are deleted. If it is still short, the files receive nothing until space returns (containers keep writing to their output).
- **Support archive**: a zip of all the files, to attach to a help request. The **Anonymise** box (ticked by default) replaces domains, URLs, IP addresses, DNS servers and email addresses with stable markers (`domaine-001`, `ip-002`, `dns-001`, `url-003`, `email-001`): the same value has the same marker in every file. Since 2.6.9 these values are no longer written: the box protects older lines. Anonymization is best effort: **Preview** shows the last lines as the archive will contain them.

**Preparing an archive for support.**

- *Goal*: attach the useful logs to a help request without revealing your domains or addresses.
- *Rights*: the administration.
- *Steps*: open **Settings**, the **Operations** card, then **Logs**. If the problem must be reproduced, choose the *Debug* or *Trace* level and save, then reproduce it. In **Archive for support**, leave **Anonymise** checked, check the lines with **Preview**, then click **Download the logs**. Then set the usual level back.
- *Expected result*: a zip file containing every log file, with markers (`domaine-001`, `ip-002`…) instead of sensitive values.

![Logs: level, files, rotation and archive for support](docs/captures/en/journaux.png)

The log folder needs the `LOG_DIR` variable and a volume, both already in `docker-compose.yml`. Slow database queries are not logged: only the events above are.

### Version and status

**Settings > Operations > Version and status** gives the installed version (with the link to the release notes) and the state of the collection service: *Active*, network interrupted, or no news, with its last heartbeat, start time, last measurement and the fastest frequency among active URLs.

- *Goal*: check after an update that the right version runs and that the collection service measures.
- *Rights*: the administration.
- *Steps*: open **Settings**, the **Operations** card, then **Version and status**. Compare the version with the expected number, then read the state of the **Collection service**.
- *Expected result*: the *Active* state, a recent last heartbeat (the service sends one every 15 seconds) and a recent last measurement. With no heartbeat for 3 minutes, the service is considered stopped: `docker compose logs checker`.

![Version and status: the installed version and the collection service](docs/captures/en/version.png)

### Data retention

Adjustable in **Settings > Data > Database**, which also shows the size of each table.

| Level | Default | Content |
|---|---|---|
| Raw measurements | 40 days | One row per request. 40 days let you export the whole previous month (`range=last_month`). |
| Hourly summaries | 6 months | Per URL and per hour: requests, successes, per-phase averages, p95, minimum, maximum. |
| Daily summaries | No limit | The same figures, per day. |

Raw measurements are stored in one table per day (PostgreSQL partitions): a 24-hour read only reads two days, and days that are too old are dropped at once. Summaries are computed before anything is deleted. Beyond the raw measurements, charts and statistics read the summaries: availability, minimum and maximum stay exact, but there is no median, p99 or HTTP status filter any more.

Since 2.5.0, a finished hour that is already summarised is also read from its summary when it gives exactly the same result as its raw measurements: the history bars of the lists and groups (counts, which add up) and a URL's hourly export. This is what makes these 7- and 30-day reads much faster. The p95 of a slice spanning several hours (a URL's page, a domain's page) is still computed from the raw measurements: it cannot be derived from each hour's p95. Each summary keeps the slowness thresholds it was computed with: after a threshold changes, the history bars are read from the raw measurements until the next hourly run, which recomputes the summaries involved. A measurement stored more than 5 minutes after the end of its hour (normally impossible) marks its hour and its day: the history bars of that hour are then read from the raw measurements until the next hourly run, which recomputes the summaries involved (`rollup_dirty` table, 2.5.1). A manual change in the database (`checks`, `checks_hourly`, `checks_daily` tables) is not tracked: the history bars of the hours involved may then differ from the raw measurements.

**Upgrading to 2.5.0 and rolling back.** Summaries gain a column (`limits`) and move to version 5: those whose raw measurements still exist are recomputed once, on the collection service's first hourly run (measured at 4 seconds for 460,000 measurements; allow about 10 seconds per million). Until then, everything is read from the raw measurements, as before. An earlier version starts on the upgraded database: it ignores the `limits` column and the `rollup_dirty` table (2.5.1), recomputes its own summaries as version 4, and 2.5.x recomputes them as version 5 if you come back.

**Measurement scope.** Each measurement records the scope applied, the number of redirects, their duration and the state of the phases, four more columns in `checks`. The details of the steps are not recorded: "Test without saving" shows them. When the scope of a URL changes, the durations of a period only cover the measurements comparable with the latest one, and availability always counts every measurement. A summary that contains two scopes keeps the durations of each, which still holds after the raw measurements are deleted. A measurement recorded before this addition has an unknown scope, which ntwrkperf does not guess: it is still counted as long as the URL keeps its original scope.

**Kept pages**: a failed request keeps the page it received. With a URL's "Keep the page of every request" box, successful requests keep theirs too, for 48 hours by default (1 hour to 30 days, in **Settings > Data > Saved pages**). The "Page" button of the request log shows them, to every visitor.

### Public or internal

The **Site mode** setting chooses what visitors see:

- **Internal** (default): `/` is the domain list. The site asks search engines not to index it.
- **Private**: sign-in required. An anonymous visitor sees only the sign-in page and the subscription email links, nothing is indexed, and each account sees only the domains of the groups opened to its user groups. Email alerts follow the same rights (see [Emails and subscribers](#emails-and-subscribers)): after switching to Private mode, open **Subscribers** to see the suspended subscriptions. Requires accounts (`PASSWORD_PEPPER`). An existing installation does not change mode.
- **Public**: `/` is a presentation page, with its search-engine tags, a `sitemap.xml` (the site's pages and each domain's page, not the URL pages) and an `llms.txt`, a guide to the site for AI assistants (in English, with absolute links: it needs `PUBLIC_URL`). The domain list moves to `/domaines`. The full footer links to the legal pages, written in French and English (German, Spanish and Portuguese show the English). Their content (publisher, contact, host) is in `web/app/utils/legal.ts`: replace it with your own and have the texts reviewed for your situation.

### Displays

**Settings > Public site > Displays** chooses the list displays the site offers (list, grid, honeycomb, favicons, map: at least one) and the one a visitor sees before choosing anything. Each account then hides the ones it does not want in **My account > Displays**; **Reset the accounts' choices** gives every account back all the displays offered. The **map** draws the list as a tree: the site, its groups and subgroups (or its domains) and their URLs, each dot in the colour of its state, with the certificate padlock after each domain name; “Domains in no group” adds those that are in no group (hidden by default). The “i” button of the root and of each group explains their state from the `GET /api/groups/overview` response (`why` field: members, counted members, members failing and slow under the domain rule), limited to the reader's scope. The root takes the most severe state among the reader's domains, without applying the group rules.

### Languages

The interface exists in French, English, German, Spanish and Portuguese. The language is in the address of each public page (`/fr/`, `/en/`, `/de/`, `/es/`, `/pt/`) and a selector in the header changes it. An address without a language (`/` and old links) leads to the browser language, remembered in a `lang` cookie, otherwise to the site's default language, set in **Settings > Public site > Site language**. That language is also the one of the system alerts, the connectors and the tickets. Subscribers receive their emails in the language of the page where they subscribed, which they can change on the “My subscription” page. The administration keeps its secret address with no prefix: its language follows the selector, otherwise the site language. `ADMIN_PATH` cannot be a language code. The API error messages and the results of the tests (proxy, SMTP) stay in French. The German, Spanish and Portuguese translations have not been reviewed by a native speaker: corrections are welcome.

### Accounts

**Settings > Access and security > Accounts** creates an account per email address, and **User groups** arranges them. An account belongs to user groups, and each user group is given **domain groups** (Groups tab) with a level: **Read** (see) or **Manage** (change, pause, poll and delete the URLs of those domains). A domain that is in no group is visible to administrators only.

- **Enabling**: set `PASSWORD_PEPPER` in the `.env` (at least 16 characters, `openssl rand -base64 32`), then restart the API. Without it, accounts are disabled and everything else works as before. Back it up with the `.env`: changing it makes all passwords unusable.
- **Invitation**: the person receives a link, valid for 7 days and usable once, to choose their password (at least 12 characters). If email sending is not set up, the link is shown in the administration for you to pass on yourself.
- **Password**: never kept. Only its fingerprint is (argon2id, with the `PASSWORD_PEPPER` pepper). It cannot be read back.
- **Sign-in**: the `/connexion` page, protected by a limit on attempts per IP address, per account and for the whole site. The error message never says whether the address exists. The session lasts 12 hours and ends with “Sign out”.
- **Administrators**: the “Administrateurs” group always exists, it is unique, and it cannot be deleted or renamed. An account in this group manages every URL of the site from the pages of the site. It does not open the administration area, which requires `ADMIN_PASSWORD`. The private content of a space is only open to it if it is a member (see Personal spaces). The last active administrator can neither be deleted nor removed from the group.
- **What an ordinary account does**: it reads (everything in Public and Internal modes, only its perimeter in Private mode) and manages the domains opened as Manage. Settings, accounts, subscribers, connectors and logs stay in the administration area. The direct address of another team's URL answers “not found”.
- **Spaces**: an account adds its own URLs to its space (see Personal spaces).

### Personal spaces

With accounts, each person has **their own space** (**My URLs** page, a list of **My domains** where each row unfolds, with an arrow, onto its URLs: each URL or domain can be deleted). Once signed in, the header shows a circle with the first letter of the nickname (or of the address): its menu leads to **My URLs**, **My account** and **Sign out**, and the notification bell sits to its left. They add their own URLs there, private by default, and invite other people.

- **Roles**: the owner is admin. They invite by email address as **User** (reads the URLs of the space) or **Admin** (manages the URLs and invites in turn). An existing account is added as it is, otherwise an account is created and the invitation goes out (the link is returned if the email did not go out). 20 invitations per space and per day.
- **Public or private**: visibility is set per domain. A private domain is seen only by the members of the space, in every mode. A public domain is seen by all visitors (outside Private mode). A domain belongs to its space: two spaces can monitor the same site without sharing anything.
- **Add and edit** (space admins): “Add a URL” offers a **Basic** form (address, name, frequency, text expected in the response, visibility, icon, alerts) and an **Advanced** form, the administration one without the settings refused below (response checks, timeout, IPv4 or IPv6, redirects, alert thresholds per phase, test without saving, limited to one every 5 seconds). Each URL has **Edit** and **Maintenance** buttons (the same planned windows as in the administration).
- **Restrictions** on space URLs: 10 URLs at most, one measurement per minute at most, GET or HEAD, no credential, header, forced IP or unverified certificate, no typed icon: adding a URL offers a **Look up the site icon (favicon)** box, ticked by default, whose lookup only contacts public addresses and does not go through the proxy. **No internal address**: the server refuses localhost, private networks, cloud metadata addresses, including after a redirect or a DNS change. These URLs do not go through the outgoing proxy.
- **Alerts**: space URLs trigger no site alert (subscribers, connectors, tickets, certificates, domain names). Incidents are recorded and visible. Each account turns on its **email alerts** in “My account”: it receives, as one email per pass grouped by domain, the outages and slowness then the recoveries of the URLs of its spaces and of the domains of the groups opened to its user groups, following the Outage and Slowness boxes of each URL (“My URLs”). Only incidents that started after the activation count, and those under 24 h old. An account also receives, if it chooses, the certificates and domain names about to expire and the alerts of the domain groups opened to its groups; it chooses each type and the **language of its emails** in “My account”, then clicks **Save the alerts** (a notification confirms). The **Also everything that is public** box adds the site's domains, those other accounts made public and the groups to its scope, which can mean a lot of emails: off by default, no effect in private mode, and only incidents that start after it is turned on are announced. Mail sending must be set up.
- **The administration does not read the private content of a space** it is not a member of: no domain, URL, measurement, error, setting or member. This applies to the administration area, to the administrator account, to its personal key and to the installation key. It sees their counters, and reads without changing them the domains made public (outside Private mode). An administrator invited to a space has the rights of their role there, with their account. In the logs handed out by the administration, the hosts of these domains are replaced by “[espace privé]”, whether the archive is anonymised or not (the files on the server do not change). Deleting an account deletes its space.
- **Suspension**: from **Settings > Operations > Platform usage**, open the detail of an account, then **Suspend the space**. The URLs of the space are no longer measured and its alerts are no longer sent, for all its members. Nothing is deleted: the settings, the pause of each URL and the past measurements are kept, for the usual retention period. Open incidents are closed with the “Tracking interrupted” mention, without being announced as a return to normal. Members are told by email when sending is set up, and a banner says so in **My URLs**. **Reactivate the space** restarts the measurements. Alert thresholds are then counted on new measurements. API: `PUT /api/admin/spaces/{id}/suspension` (administration).
- **Scripts written before this change**: with the installation key, lists no longer contain the private URLs of spaces, calls naming them answer “not found” (404), and adding a URL to a space (`space_id`), reading or changing its members is refused. Replacing the domains of a group (`domain_ids`) keeps those the caller does not see. A script that exports the URLs of a space uses the personal key of one of its members.

### Open sign-up, Google and Microsoft

**Settings > Access and security > Sign-up and sign-in** sets who can create an account without an invitation. Everything is off by default: an existing installation does not change.

- **Open sign-up**: anyone can create an account. **By email address**: the person enters their address on the **Sign up** page (`/inscription`, **Sign up** button of the log in page) and receives a link (7 days) that confirms the address and is used to choose the password. Mail sending must be set up and the interface address known: without them, the Sign up page answers that sign-up is not open, even if the box is ticked here, and the form shows a warning. The response never says whether the address already had an account, and sign-up is limited (5 requests per hour per IP address, 60 per hour for the whole site).
- **Google and Microsoft**: the sign-in and sign-up pages offer “Continue with Google” and “Continue with Microsoft” (“Sign up with …” on the second). An application must be registered with the provider: Google Cloud console (OAuth client ID, “Web application”), Microsoft Entra portal (app registration, personal Microsoft accounts, “Web”). The form shows the **redirect address** to enter there (`<site address>/api/auth/oidc/google/callback`, or `…/microsoft/callback`), then you enter the client ID and secret. The secret is encrypted with `SECRETS_KEY` and never shown again.
- **Sign-in security**: “authorization code” flow with PKCE, a state tied to the browser by a cookie, a `nonce`, and an identity token that is verified (signature, issuer, audience, expiry). Only the address and the provider's identifier are kept. An account is created or linked only if the provider **vouches for the address** (Google: verified address; Microsoft: personal account, hotmail, outlook, live). A Microsoft work or school account is refused. Without open sign-up, an already linked account can sign in, but nobody new is created.
- **Space limits**: URLs per space (10), minimum frequency (60 s), invitations per space and per day (20). The lower the minimum frequency, the more the accounts' URLs load the server.
- **My subscriptions** (`/mes-abonnements`, in the account menu): two rectangles and arrows, as when composing a group, to choose the **domains** and **groups** whose email alerts the account receives, at the account address. That address is already verified: the subscription is confirmed at once, without a confirmation email. Search keeps the selection (search, select, search for something else, then a single arrow), “Select all” only touches what matches the search, and “Save my subscriptions” confirms with a notification. The account only sees and chooses what is in its scope. These are the same subscriptions as a domain's form: they can also be removed from the link in the emails (`GET`/`PUT /api/auth/subscriptions`).
- **Site notifications**: signed in (outside private mode), the **Also everything that is public** box of the Notifications page and of the bell, ticked by default, keeps only the incidents of the domains of the account's spaces when unticked (no groups). The choice stays in the browser.
- **My account** (`/compte`): choose a **nickname** (optional, 2 to 30 characters, also asked when the account is created, shown only to the person), change or choose a password (other sessions are closed), see how the account signs in, and **delete** it: the space, its URLs, their measurements and the address's alert subscriptions disappear. The last administrator cannot delete theirs.

### API key and scripts

Scripts use the API key (`API_KEY`) in the `X-API-Key` header, at the same address as the interface:

```sh
curl -X POST http://localhost:3000/api/monitors \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/", "name": "Home"}'
```

**Personal keys**: with accounts, each person creates up to 5 keys in "My account" (starting with `ntw_`), to send in the same `X-API-Key` header or in `apiKey` of the report scripts' `config.ini`. A key reads the domains, URLs, measurements, groups and incidents its account sees, private domains included, and nothing else: any other request is refused (403), even with an administrator's key. It is shown only when created (the database keeps only its fingerprint), works until it is revoked, survives a password change and disappears with the account. In Public mode an account also sees the public domains: `domainIds` limits a report to its own.

Reading public data needs no key. Subscriber addresses, the mail configuration, the settings and the request settings of URLs (headers, body, forced IP, credential, response checks) are only returned with the key. Identifiers (`id`, `domain_id`, `monitor_id`…) are 10-character strings (`JQnOb8zykC`) that cannot be guessed or enumerated.

The full list of calls is on the site's **Documentation** page, API section. The **Report** page gives two scripts (Python and PowerShell) that export the availability and measurements of every domain as CSV files for Power BI.
