---
description: Retrouvez la définition des termes employés dans l’interface, l’API et la documentation de ntwrkperf.
tache: Comprendre un terme
synonymes: [définition, vocabulaire, terme, lexique, que signifie, glossary, definition, checker, monitor]
verifie: 2.6.11
---

Chaque terme garde le même sens dans l’interface et dans cette documentation. Le lien placé après une définition ouvre la page qui l’explique en détail.

## Éléments surveillés

| Terme | Définition | Nom dans l’API |
|---|---|---|
| URL | Adresse contrôlée, avec sa méthode, sa fréquence, ses vérifications et ses alertes. | `monitor` |
| Domaine | Ensemble des URL qui ont le même nom d’hôte. Il est créé avec sa première URL ([règles](../domaines-notions/fr.md)). | `domain` |
| Page d’accueil | URL qui représente un domaine. Sa disponibilité est celle du site ([choix](../page-accueil/fr.md)). | `is_home` |
| Groupe, sous-groupe | Ensemble de domaines créé par l’administrateur, sur trois niveaux au plus ([organisation](../groupes-creer/fr.md)). | `group` |
| Espace | Ensemble des URL ajoutées par un compte et ses invités ([limites](../espaces/fr.md)). | `space` |

## Mesures et phases

| Terme | Définition |
|---|---|
| Contrôle | Requête envoyée à une URL à intervalle régulier, suivie de la vérification de la réponse. L’API le nomme `check`. |
| Mesure | Durées et résultat enregistrés pour un contrôle. |
| Mesure brute | Enregistrement d’un seul contrôle, avant tout regroupement ([affichage](../donnees-brutes/fr.md)). |
| Fréquence | Intervalle entre deux contrôles d’une URL, en secondes. |
| Créneau | Heure prévue d’un contrôle. Un créneau manqué n’a donné lieu à aucun contrôle. |
| Service de collecte | Programme qui effectue les contrôles. Il se nomme `checker` dans Docker. |
| Étape | Requête d’un contrôle. La première est envoyée à l’adresse de l’URL, puis chaque redirection suivie en ajoute une ([lecture](../redirections-http/fr.md)). |
| Requête finale | Dernière requête envoyée par un contrôle, quel que soit son résultat. |
| Périmètre de la mesure | Requêtes comprises dans les durées d’une URL, soit le parcours complet, soit la requête finale uniquement ([choix](../redirections-http/fr.md)). L’API le nomme `measure_scope`. |
| Phase | Partie d’une requête chronométrée séparément ([vue d’ensemble](../requete-phases/fr.md)). |
| DNS | Phase de traduction du nom en adresse IP ([détail](../phase-dns/fr.md)). |
| TCP | Phase d’ouverture de la connexion avec le serveur ou le proxy ([détail](../phase-tcp/fr.md)). |
| Proxy | Phase d’ouverture d’un tunnel par un proxy de sortie, avec la méthode `CONNECT` ([détail](../proxy-connect/fr.md)). |
| TLS | Phase de négociation du chiffrement ([détail](../phase-tls/fr.md)). |
| TTFB | Phase d’attente entre la fin de l’envoi de la requête et le premier octet reçu ([détail](../phase-ttfb/fr.md)). |
| Téléchargement | Phase de lecture de la réponse, du premier au dernier octet ([détail](../phase-telechargement/fr.md)). |
| Temps total | Durée d’un contrôle, dans le périmètre choisi pour l’URL ([calcul](../duree-totale/fr.md)). |
| Temps non attribué | Différence entre le temps total et la somme des phases ([causes](../duree-totale/fr.md)). |
| Page reçue | Réponse conservée après un échec, une maintenance détectée ou sur demande ([consultation](../cas-page/fr.md)). |

## Indicateurs

| Terme | Définition |
|---|---|
| Disponibilité | Part des contrôles réussis pendant une période ([calcul](../disponibilite/fr.md)). |
| Couverture | Part des contrôles prévus dont le résultat a été enregistré ([calcul](../couverture/fr.md)). |
| Médiane | Durée que la moitié des contrôles réussis ne dépasse pas ([exemple](../moyennes/fr.md)). |
| p95 | Durée que 95 % des contrôles réussis ne dépassent pas ([exemple](../p95/fr.md)). |
| Moyenne tronquée | Moyenne calculée sans les 5 % de contrôles les plus lents ([exemple](../moyennes/fr.md)). |
| Temps habituel | Durée de référence d’une URL, calculée sur 7 jours et utilisée pour détecter une lenteur ([règle](../seuils/fr.md)). |
| Tranche | Intervalle d’un graphique qui réunit plusieurs contrôles ([lecture](../graphique-latence/fr.md)). |
| Agrégat | Regroupement des contrôles d’une heure ou d’un jour, conservé plus longtemps que les mesures brutes ([contenu](../agregats/fr.md)). L’interface le nomme « cumul ». |
| « ≈ » | Signe placé devant une valeur estimée à partir d’agrégats. |

## Incidents et alertes

| Terme | Définition |
|---|---|
| État | Situation actuelle d’une URL, d’un domaine ou d’un groupe, par exemple « En ligne » ou « En échec » ([liste](../etats-url/fr.md)). |
| Échec | Contrôle dont la réponse est absente ou différente de celle attendue. Un échec isolé n’est pas une panne. |
| Seuil | Durée au-delà de laquelle un contrôle réussi est considéré comme lent ([réglage](../seuils/fr.md)). |
| Incident | Suite de contrôles en échec (panne) ou trop lents (lenteur), avec un début et une fin ([cycle](../incident-cycle/fr.md)). |
| Suivi interrompu | Fin d’un incident de lenteur sans retour à la normale constaté, après un changement du périmètre de la mesure ([règle](../incident-cycle/fr.md)). |
| Alerte | Règle qui décide si un incident est annoncé. |
| Notification | Message envoyé ou affiché à la suite d’une alerte ([centre de notifications](../notifications-site/fr.md)). |
| Connecteur | Envoi des alertes vers un service, comme Slack, Teams ou un webhook ([services](../connecteurs/fr.md)). |
| Maintenance planifiée | Plage pendant laquelle aucune alerte n’est envoyée ([planification](../maintenance-planifier/fr.md)). |
| Maintenance détectée | État d’une URL dont la réponse contient le terme de maintenance ([réglage](../maintenance-detectee/fr.md)). |
| Alerte du système | Message qui concerne ntwrkperf lui-même, et non un site surveillé ([réglage](../alertes-systeme/fr.md)). |

## Administration

| Terme | Définition |
|---|---|
| Mode du site | Règle qui décide qui peut consulter le site, Interne, Public ou Privé ([comparaison](../mode-site/fr.md)). |
| Compte | Accès personnel au site. Ses droits dépendent de ses groupes d’utilisateurs ([droits](../comptes-droits/fr.md)). |
| Clé d’API | Clé de l’installation, qui donne tous les droits d’administration à un programme ([utilisation](../api-authentification/fr.md)). |
| Clé personnelle | Clé créée par un compte, limitée à la lecture ([création](../api-cle-personnelle/fr.md)). |
| Identifiant | Nom, mot de passe ou jeton chiffré, envoyé avec les contrôles d’une URL protégée ([création](../url-authentification/fr.md)). |
| Conservation | Durée pendant laquelle les mesures et les pages sont gardées ([réglage](../conservation/fr.md)). |
| Proxy de sortie | Serveur intermédiaire par lequel les contrôles atteignent Internet ([réglage](../proxy-sortie/fr.md)). |
