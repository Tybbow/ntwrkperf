# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Équipes techniques d'une entreprise (administrateurs système, développeurs, support) qui surveillent les sites et API dont elles ont la charge. Elles regardent l'outil sur un écran de supervision ou en passant, entre deux tâches, et doivent voir en quelques secondes ce qui est en panne ou lent, et pourquoi. Les personnes abonnées aux alertes par mail peuvent ne jamais ouvrir l'interface en dehors d'une panne.

Le même site peut aussi être mis en ligne (réglage « Public ») : l'accueil est alors une page de présentation, pour se faire connaître sur le web (référencement, « uptime / downtime »), et les entreprises et PME y trouvent l'outil à héberger chez elles. Le mode « Interne » (par défaut) garde la liste des domaines à l'accueil. Pas de comptes ni de multi-clients pour l'instant : c'est une idée lointaine.

## Product Purpose

Tableau de bord de supervision HTTP/HTTPS en temps réel, hébergé par l'entreprise elle-même. Il interroge des URL à intervalle régulier, enregistre chaque mesure, ouvre et ferme les incidents (pannes et lenteurs) et prévient par mail les abonnés d'un domaine quand il tombe et quand il revient.

Réussite : quand un site ralentit ou tombe, l'équipe sait tout de suite si la cause est le DNS, le réseau, le chiffrement ou le serveur, sans ouvrir d'autre outil.

## Positioning

La mesure par phase. Chaque requête est découpée en DNS, connexion TCP, TLS, attente du serveur (TTFB) et téléchargement ; quand une requête n'aboutit pas, l'outil montre la phase où elle s'est arrêtée (« interrompue » ou « en erreur ») et, après une redirection, son étape. Le temps total est chronométré à part : l'écart avec la somme des phases est affiché, jamais réparti. Pour une URL qui redirige, on choisit de mesurer le parcours complet ou la requête finale uniquement. Concurrent naturel en interne : Uptime Kuma, qui dit si un site répond, pas où il perd son temps.

Le reste sert cette promesse : simplicité (une URL, une fréquence) et lecture par domaine.

## Operating Context

- Déploiement avec Docker Compose, sur un réseau interne ou derrière un serveur HTTPS sur internet : service de collecte et API en Go, PostgreSQL 17, interface Nuxt 4 (port 3000).
- Pages publiques : accueil (la liste des domaines en mode interne, la page de présentation en mode public, la liste passant alors à /domaines ; vues Liste, Grille, Ruche, Favicons), page d'un domaine, page d'une URL (graphiques de latence par phase, données brutes, configuration en lecture seule), Incidents, Documentation, Abonnement (liens reçus par mail).
- Espace d'administration, à une adresse secrète (`ADMIN_PATH`) et protégé par un mot de passe (`ADMIN_PASSWORD`) : tableau de bord, gestion des URL (ajouter, modifier, mettre en pause, supprimer), alertes par mail (envoi, mail de test, abonnés), paramètres du site (Public / Interne). Les libellés sont réunis dans `web/app/utils/adminLabels.ts`.
- Période choisie dans le bandeau : 1 h, 6 h, 24 h, 7 j, 30 j. Les choix d'affichage sont dans l'adresse pour pouvoir partager un lien.
- Alertes : mail seulement, pannes seulement (pas les lenteurs). Le serveur d'envoi se règle dans `.env`, jamais dans l'interface.
- API JSON : lecture libre pour les scripts des équipes ; écriture et lectures privées avec la clé d'API (en-tête `X-API-Key`) ; l'interface écrit par l'espace d'administration.

## Capabilities and Constraints

- **Un seul administrateur, un seul mot de passe** (dans `.env`) : consulter est libre, modifier passe par l'espace d'administration ou la clé d'API. Pas de comptes ni de rôles. Les adresses des abonnés, la configuration du mail et les en-têtes personnalisés des URL ne sortent pas sans authentification.
- **Interface en français**, libellés courts. README en français et en anglais.
- **La Liste est la vue par défaut** de l'accueil ; Grille, Ruche et Favicons sont des options.
- Contrôles HTTP seulement (GET ou POST) : pas de ping, TCP brut ni base de données en direct.
- Requêtes présentées comme un navigateur (Chrome, HTTP/2) ; les sites qui filtrent les robots ne sont pas contournés.
- Une connexion neuve par requête : DNS, connexion et TLS sont mesurés à chaque fois, comme pour un premier visiteur.

## Evidence on Hand

- Données réelles : une centaine d'URL réparties sur environ 80 domaines publics, mesurées en continu dans la base locale.
- Captures d'écran, refaites par `scripts/captures/captures.sh` (voir `docs/captures.md`) : `docs/captures/` en français et `docs/captures/en/` en anglais (liste, ruche, favicons, carte, domaine, url, paramètres, santé, journaux, version) pour les README et ADMIN.md, `web/public/captures/<langue>/` (liste, ruche, favicons, paramètres, en webp) pour la page de présentation et la documentation du site.
- Documentation intégrée : textes et arborescence dans `web/documentation/`, pages dans `web/app/pages/documentation/` ; suivi : `docs/documentation/` ; historique : `CHANGELOG.md`.
- Aucun client, témoignage ni chiffre d'usage : ne pas en inventer.

## Product Principles

1. **Voir la cause, pas seulement le symptôme.** Toute vue d'une panne ou d'une lenteur mène à la phase responsable.
2. **Lisible d'un coup d'œil.** L'état normal se fait discret ; ce qui demande une action ressort.
3. **Simple à mettre en place.** Une URL et une fréquence suffisent ; les réglages avancés restent à l'écart.
4. **Des chiffres justes.** Une mesure fausse est supprimée plutôt qu'affichée ; chaque indicateur est expliqué dans la Documentation.
5. **Pas d'alerte inutile.** Un mail par panne et par domaine, pas pour les lenteurs ; une panne générale probable est signalée comme telle.
