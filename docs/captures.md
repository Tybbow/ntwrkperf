# Captures d'écran : les refaire

Les images de la documentation et du site sont des captures de l'interface réelle, prises par un script sur une instance de
démonstration isolée. Rien n'est redessiné ni retouché. À refaire à chaque version qui change un écran illustré.

## Commande

```sh
cd web && npx nuxi build && cd ..          # le site tel qu'il sera livré
DATABASE_URL='postgres://monitoring:…@127.0.0.1:5432/monitoring_test?sslmode=disable' \
PSQL='docker exec -i monitoring-db-1 psql -U monitoring -d monitoring_test' \
scripts/captures/captures.sh               # toutes les images (environ 7 minutes)
scripts/captures/captures.sh parametres    # seulement celles qui portent ce nom, dans toutes leurs langues
```

`PSQL` est facultatif : sans lui, le script utilise `psql "$DATABASE_URL"`. Ici, la base de test est dans le conteneur
`monitoring-db-1`, d'où la commande `docker exec`.

## Prérequis

- **Une base PostgreSQL de test, vide.** Le script refuse une adresse dont le nom ne contient pas « test » et une base qui
  contient déjà des domaines. Il ne vide rien lui-même. Pour vider une base de test : `DELETE FROM domain_groups;
  DELETE FROM domains;`. Jamais sur la base de production.
- Go, Node, Python 3 avec Pillow, `openssl`.
- Le site construit (`web/.output`).
- Chrome : variable `CHROME`, sinon celui de Puppeteer dans `~/.cache/puppeteer`.
- Le droit d'écouter le port 443 en local : `sysctl net.ipv4.ip_unprivileged_port_start` doit valoir 443 au plus, sinon il
  faut lancer le script en root. Les URL de démonstration sont en `https://…/`, sans numéro de port.

## Ce que fait le script

1. Il lance des **sites de démonstration** (`scripts/captures/demo-site.py`) :
   - un DNS local qui répond 127.0.0.1 pour tout nom en `.example` (des noms réservés aux exemples, RFC 2606) ;
   - un serveur HTTPS local qui écoute seulement 127.0.0.1, avec sa propre autorité de certification. vitrine.example a un
     certificat qui expire dans 12 jours, wiki.example répond lentement, messagerie.example répond 503 et partenaire-b.example
     affiche une page de maintenance.
2. Il lance l'**API**, puis charge les **données de démonstration** (`scripts/captures/demo-data.py`) :
   - 5 groupes, dont un sous-groupe, et une dépendance entre groupes ;
   - 14 URL sur 11 domaines ;
   - 24 h d'historique, une mesure toutes les 5 minutes, toujours la même d'une génération à l'autre.

   Le checker prend ensuite le relais, une mesure par minute.
3. Il lance le **checker** et le **site**, puis attend 170 secondes : les mesures en direct, l'inspection TLS (qui commence 2
   minutes après le démarrage) et les icônes des sites. Les clés et les mots de passe sont tirés au hasard à chaque
   lancement. Le checker et l'API reçoivent `DNS_SERVER` (le DNS local) et `SSL_CERT_FILE` (l'autorité de démonstration).
   Aucun serveur de mail n'est configuré : aucune alerte ne part.
4. Il prend les **captures** (`scripts/captures/captures.mjs`) :
   - fenêtre de 1440 × 900, échelle 1, thème sombre (le seul du site), période 24 h ;
   - animations, transitions et curseur coupés, polices chargées ;
   - la langue de l'administration passe par celle du site, remise en français à la fin.
5. Il allège les PNG (`scripts/captures/optimise.py` : 256 couleurs, sans tramage), puis arrête tout ce qu'il a lancé. Les données de démonstration restent dans la base de test : videz-la ensuite. Le dossier de travail (binaires, journaux, clés de l'autorité de démonstration) est effacé, sauf avec `CAPTURES_KEEP=1`.

Le relais web, la session d'administration et le site sont ceux de la livraison : les pages sont rendues exactement comme en
production. Une seule différence : les données sont fictives.

## Les images

| Fichier | Écran | Utilisé par |
|---|---|---|
| `docs/captures/{liste,ruche,favicons,carte}.png` | liste des domaines, ruche, favicons, carte par groupe | README.md |
| `docs/captures/{domaine,url}.png` | page de boutique.example, fiche de son URL d'accueil en données brutes | README.md |
| `docs/captures/tableau-de-bord.png` | tableau de bord de l'administration, avec une panne, une lenteur, un groupe affecté, une dépendance affectée et une maintenance détectée | ADMIN.md |
| `docs/captures/parametres.png` | sommaire des paramètres (six cartes) | README.md, ADMIN.md |
| `docs/captures/{sante,journaux,version}.png` | Santé de la plateforme, Journaux, Version et état | ADMIN.md |
| `docs/captures/en/*.png` | les mêmes écrans, interface en anglais | README.en.md, partie anglaise d'ADMIN.md |
| `web/public/captures/<langue>/{liste,ruche,favicons}.webp` | les vues de la liste, dans chacune des cinq langues | page de présentation (onglets des vues) |
| `web/public/captures/<langue>/parametres.webp` | le sommaire des paramètres, dans chacune des cinq langues | page de présentation, documentation du site |

Les images de `docs/captures/revision-editoriale/`, `docs/captures/cartographie/`, `docs/captures/administration/` et `docs/captures/tableau-de-bord/` sont des preuves datées (avant/après d'un
travail). Le script n'y touche pas.

## La capture des favicons en français

`docs/captures/favicons.png` vient du site en production (`https://www.ntwrkperf.com/fr/domaines?vue=favicons`, en
simple visiteur) : des favicons réels, pas ceux du faux site. Le script ne la remplace pas. La version anglaise et les images de la page de présentation restent produites sur le jeu de démonstration.

## Image de partage

`web/public/og.png` (1200 × 630) est un visuel composé, pas une capture. Sa source est `scripts/captures/og.html` : son
titre reprend celui de la page de présentation (`pres.h1`), à mettre à jour quand celui-ci change. Rendu depuis la racine
du dépôt (la première commande installe le navigateur de Playwright) :

```sh
npx -y playwright install chromium
npx -y playwright screenshot --viewport-size=1200,630 --wait-for-timeout=500 "file://$PWD/scripts/captures/og.html" web/public/og.png
```

Les réseaux sociaux gardent l'ancienne image en cache pendant un temps après la mise à jour du site.

## Rejouer un scénario

Le faux site relit `<dossier de travail>/overrides.json` à chaque requête (voir `overrides()` dans `scripts/captures/demo-site.py`) : par
exemple `{"messagerie.example": {"status": 200}}` rétablit le webmail, `{"partenaire-b.example": {"maintenance": false}}` termine sa
maintenance, `{"wiki.example": {"ttfb": [50, 110]}}` supprime la lenteur. Avec `CAPTURES_KEEP=1`, le dossier de travail (et ce fichier)
est conservé ; il sert aux captures « avant / après » d'un état (situation nominale, retour à la normale) en arrêtant ou non le
service de collecte entre deux prises.
