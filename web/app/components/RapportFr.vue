<script setup lang="ts">
// Rapport : récupérer les données de l'API (domaines, URL, disponibilité, mesures) et en faire un rapport Power BI.
// Page statique : aucun appel à l'API. Les deux scripts sont les vrais fichiers de assets/scripts, affichés tels quels.
import pythonScript from '~/assets/scripts/rapport_ntwrkperf.py?raw'
import powershellScript from '~/assets/scripts/rapport_ntwrkperf.ps1?raw'
import configIni from '~/assets/scripts/config.ini?raw'


const SECTIONS = [
  { id: 'pourquoi', label: 'Pourquoi un rapport' },
  { id: 'donnees', label: 'Récupérer les données' },
  { id: 'scripts', label: 'Les deux scripts' },
  { id: 'fichiers', label: 'Les fichiers CSV' },
  { id: 'planifier', label: 'Le lancer chaque jour' },
  { id: 'powerbi', label: 'Dans Power BI' },
]

type Choix = 'python' | 'powershell'
const choix = ref<Choix>('python')
const SCRIPTS = {
  python: { label: 'Python', file: 'rapport_ntwrkperf.py', code: pythonScript, prerequis: 'Python 3.8 ou plus, rien à installer.', lancer: `python rapport_ntwrkperf.py
python rapport_ntwrkperf.py /srv/rapports/donnees      # un autre dossier que celui de config.ini
python rapport_ntwrkperf.py --quiet                   # sans la progression (cron)
python rapport_ntwrkperf.py > resume.json              # le JSON dans un fichier, la progression à l’écran` },
  powershell: { label: 'PowerShell', file: 'rapport_ntwrkperf.ps1', code: powershellScript, prerequis: 'Windows PowerShell 5.1 ou PowerShell 7, rien à installer.', lancer: `.\\rapport_ntwrkperf.ps1
.\\rapport_ntwrkperf.ps1 D:\\rapports\\donnees      # un autre dossier que celui de config.ini
.\\rapport_ntwrkperf.ps1 -Quiet                       # sans la progression (planificateur)
.\\rapport_ntwrkperf.ps1 > resume.json                 # le JSON dans un fichier, la progression à l’écran` },
} as const
const script = computed(() => SCRIPTS[choix.value])

// Exemples affichés : une vraie réponse de l'API, et un extrait de ce que les scripts affichent et écrivent.
const STATS_JSON = `{
  "since": "2026-12-08T00:00:00+01:00",
  "until": "2026-12-09T00:00:00+01:00",
  "checks": 288,
  "successes": 282,
  "uptime_pct": 97.91666666666667,
  "avg_dns_ms": 8,
  "avg_connect_ms": 15,
  "avg_tls_ms": 25,
  "avg_ttfb_ms": 143.3,
  "avg_download_ms": 10,
  "avg_total_ms": 199.1,
  "p95_total_ms": 252.7,
  "max_total_ms": 257.7
}`
const PROGRESSION = `[09:12:00] ntwrkperf — Export des rapports
           Périodes : hier et mois précédent · Fuseau : Europe/Paris
           Destination : D:\\Rapports\\ntwrkperf
[09:12:00] Récupération de la liste des domaines…
[09:12:01] 2 domaines à examiner.

[09:12:01] [1/2] boutique.example — Récupération des URL…
[09:12:01]       3 URL retenues.
[09:12:01]       [1/3] Accueil — Récupération de la disponibilité (hier)…
[09:12:02]       Hier · 08/12/2026
[09:12:02]       [1/3] Accueil — 99,93 % sur 1 440 contrôles.
[09:12:02]       [1/3] Accueil — Téléchargement des mesures…
[09:12:03]       [1/3] Accueil — 1 440 mesures enregistrées en 1,2 s.
[09:12:03]       [2/3] Panier — Récupération de la disponibilité…
…
[09:12:07]       Export terminé · 3 URL · 4 320 mesures
                 boutique.example/disponibilite_2026-12-08.csv
                 boutique.example/mesures_2026-12-08.csv
[09:12:07]       [1/3] Accueil — Récupération de la disponibilité (mois précédent)…
[09:12:08]       Novembre 2026
[09:12:08]       Novembre 2026 — Archive complète déjà présente, conservée.

[09:12:08] [2/2] paiement.example — Récupération des URL…
…
[09:12:15] Terminé en 15 s · 2 domaines examinés · 2 retenus · 5 URL retenues
           3 exports créés · 1 archive conservée · 0 échec
           Domaines exportés : 2 · en échec : 0
           Mesures écrites — Hier · 08/12/2026 : 7 200 · Novembre 2026 : 86 400
           Dossier : D:\\Rapports\\ntwrkperf`
const ARBRE = `rapport/
├── urls.csv                          le référentiel commun des URL
├── boutique.example/
│   ├── disponibilite_2026-12-08.csv  hier
│   ├── mesures_2026-12-08.csv
│   ├── disponibilite_2026-11.csv     le mois précédent
│   ├── mesures_2026-11.csv
│   ├── manifeste_2026-11.json        vérifie que la paire du mois est complète
│   └── dossier.json                  rattache le dossier à son domaine
└── paiement.example/
    └── …`
const RESUME_JSON = `{
  "acces": "visiteur",
  "fuseau": "Europe/Paris",
  "periodes": {
    "yesterday": {
      "debut": "2026-12-08T00:00:00+01:00",
      "domaines": {
        "boutique.example": {
          "requetes": 864,
          "reussies": 858,
          "urls": [
            {
              "url": "https://boutique.example/panier",
              "requetes": 288,
              "reussies": 282,
              "disponibilite_pct": 97.91666666666667
            }
          ],
          "disponibilite_pct": 99.306
        }
      }
    }
  },
  "dossier": "/srv/rapports/donnees"
}`
const MESURES_CSV = `domaine_id,url_id,heure_utc,succes,code,erreur,dns_ms,connexion_ms,tls_ms,ttfb_ms,download_ms,total_ms,taille_octets,ip,serveur_dns,proxy_ms,via_proxy,redirections,redirections_ms,parcours_ms,requete_finale_ms,perimetre,etats_phases,phase_echec,etape_echec
FAz5q3b9Sx,1a9lrXRwQs,2026-12-08T10:03:29Z,false,503,"statut 503, erreur ""serveur""",8,15,25,143.3,10,153.4,40000,203.0.113.7,1.1.1.1,0,false,0,,153.4,153.4,first_response,,,
FAz5q3b9Sx,1a9lrXRwQs,2026-12-08T10:38:29Z,true,200,,8,15,25,121.6,10,179.6,40000,203.0.113.7,1.1.1.1,0,false,0,,179.6,179.6,first_response,,,`

const CRON = `# Chaque nuit à 0 h 15 : hier, et le mois précédent la première fois. Le résumé et les erreurs sont gardés.
15 0 * * *  python3 /srv/rapports/rapport_ntwrkperf.py --quiet > /srv/rapports/resume.json 2>> /srv/rapports/erreurs.log`
const TACHE = `schtasks /Create /SC DAILY /ST 00:15 /TN "Rapport ntwrkperf" /TR "powershell -NoProfile -File C:\\rapports\\rapport_ntwrkperf.ps1 -Quiet"`

const DAX = `Disponibilité = DIVIDE(SUM(disponibilite[reussies]), SUM(disponibilite[requetes]))

Requêtes en échec = CALCULATE(COUNTROWS(mesures), mesures[succes] = FALSE())

p95 total (ms) = CALCULATE(PERCENTILE.INC(mesures[total_ms], 0.95), mesures[succes] = TRUE())`
</script>

<template>
  <div>
    <header class="intro">
      <h1 class="headline">Rapport</h1>
      <p class="muted lead">
        Récupérez les données de ntwrkperf par l’API et construisez-en un rapport Power BI : disponibilité, performances,
        échecs. Cette page donne deux scripts, en Python et en PowerShell, et la marche à suivre.
      </p>
    </header>

    <div class="doc">
      <nav class="toc" aria-label="Sommaire">
        <ul>
          <li v-for="s in SECTIONS" :key="s.id"><a :href="`#${s.id}`">{{ s.label }}</a></li>
        </ul>
      </nav>

      <article class="prose">
        <!-- ------------------------------------------------------------------ -->
        <section id="pourquoi">
          <h2>Pourquoi un rapport</h2>
          <p>
            L’écran répond à la question « que se passe-t-il maintenant ? ». Un rapport répond à « comment s’est passée la
            période ? ».
          </p>
          <dl class="defs">
            <dt>Prouver</dt>
            <dd>La disponibilité du mois en chiffres, pour un contrat de service (SLA) ou une discussion avec un hébergeur.</dd>
            <dt>Décider</dt>
            <dd>Repérer ce qui ralentit mois après mois, avant que cela devienne une panne.</dd>
            <dt>Partager</dt>
            <dd>La direction et les clients ouvrent un rapport, pas un outil technique.</dd>
            <dt>Garder</dt>
            <dd>
              Les mesures détaillées sont conservées 40 jours par défaut. Le fichier d’un mois reste aussi longtemps que vous
              le gardez.
            </dd>
            <dt>Croiser</dt>
            <dd>Les mesures rejoignent d’autres chiffres (tickets, ventes, trafic) pour voir l’effet d’une lenteur.</dd>
          </dl>

          <h3>Trois questions pour un bon rapport</h3>
          <ul>
            <li><strong>Le service a-t-il fonctionné ?</strong> La disponibilité, par domaine et par URL.</li>
            <li>
              <strong>Était-ce rapide ?</strong> Le temps total, le p95, et la phase qui prend le temps (DNS, TCP, TLS,
              TTFB ou téléchargement).
            </li>
            <li><strong>Qu’est-ce qui a changé ?</strong> La comparaison avec la période d’avant.</li>
          </ul>

          <h3>Pourquoi hier et le mois précédent</h3>
          <p>
            Ce sont deux périodes terminées : de minuit à minuit pour hier, du premier au dernier jour pour le mois précédent.
            Les chiffres ne bougent plus, donc deux personnes qui lisent le rapport voient les mêmes. Hier sert au suivi de
            tous les jours, le mois précédent au rapport mensuel.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="donnees">
          <h2>Récupérer les données</h2>
          <p>
            Les scripts utilisent la même API que l’interface. Ils lisent la liste des domaines une fois, puis traitent un
            domaine à la fois : ses URL, puis, pour hier et pour le mois précédent, la disponibilité et les mesures de chaque URL.
            Les fichiers d’un domaine sont donc lisibles pendant que les suivants sont encore collectés.
          </p>
          <ol class="calls">
            <li><code>GET /api/domains</code> : tous les domaines.</li>
            <li><code>GET /api/domains/{id}</code> : les URL d’un domaine.</li>
            <li>
              <code>GET /api/monitors/{id}/stats?range=yesterday&amp;tz=Europe/Paris</code> : la disponibilité d’une URL sur
              la période.
            </li>
            <li>
              <code>GET /api/monitors/{id}/export?range=yesterday&amp;tz=Europe/Paris&amp;format=csv</code> : ses mesures, une
              ligne par requête.
            </li>
          </ol>
          <p>
            <code>range</code> vaut <code>yesterday</code> (hier) ou <code>last_month</code> (le mois précédent).
            <code>tz</code> est le fuseau horaire, qui décide où tombe minuit.
          </p>
          <p>Réponse du troisième appel, pour une URL qui est tombée une demi-heure hier :</p>
          <CodeBlock :code="STATS_JSON" lang="json" />

          <h3>Qui peut lire quoi</h3>
          <dl class="defs">
            <dt>Visiteur</dt>
            <dd>
              Domaines, URL, disponibilité et mesures : tout ce que montre l’interface. C’est ce que lisent les scripts, sans
              rien demander de plus.
            </dd>
            <dt>Clé personnelle</dt>
            <dd>
              Créée dans « Mon compte », elle lit ce que voit votre compte, domaines privés compris, sans rien pouvoir modifier.
            </dd>
            <dt>Clé d’API du serveur</dt>
            <dd>
              La même lecture, plus la configuration privée des URL (en-têtes, corps des requêtes, identifiants), les abonnés
              et les réglages. Les scripts n’écrivent que des champs choisis un à un : ces données privées ne sortent jamais
              dans les fichiers, même avec la clé.
            </dd>
          </dl>
          <p>
            Aucune clé n’est nécessaire pour des domaines publics. Pour vos domaines privés, créez une clé personnelle dans
            <NuxtLinkLocale to="/compte">Mon compte</NuxtLinkLocale> et donnez-la dans <code>config.ini</code> (clé
            <code>apiKey</code>), jamais dans le script. Sans filtre, le script prend tout ce que voit votre compte :
            renseignez <code>domainIds</code> pour vous limiter à vos domaines.
          </p>

          <h3>Limites à connaître</h3>
          <ul>
            <li>
              Les mesures détaillées sont conservées 40 jours (réglable dans Paramètres, Données). Le mois précédent est donc
              complet jusqu’au 9 du mois environ. Passé ce délai, utilisez les résumés : ajoutez
              <code>precision=day</code> à l’appel d’export, pour une ligne par jour et par URL.
            </li>
            <li>
              Une URL vérifiée chaque minute donne 1 440 lignes par jour et 43 200 par mois. Pour 100 URL, cela fait 4,3
              millions de lignes par mois : Power BI les lit, mais préférez <code>precision=hour</code> ou
              <code>precision=day</code> pour un grand nombre d’URL.
            </li>
            <li>
              La disponibilité vient d’échantillons. Avec une vérification toutes les 5 minutes, une panne de 2 minutes peut
              passer entre deux mesures.
            </li>
            <li>
              Le serveur accepte deux exports à la fois au plus, et les scripts les font un par un. Si le serveur répond « trop
              de demandes » (429), relancez le script.
            </li>
          </ul>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="scripts">
          <h2>Les deux scripts</h2>
          <p>
            Les deux font la même chose et écrivent les mêmes fichiers. Il y a donc deux fichiers à mettre dans un même
            dossier : le script de votre choix et <code>config.ini</code>. La fonction <code>main</code> appelle <code>Get-Domains</code> (les domaines), puis, pour chacun, <code>Get-URLs</code> (ses
            URL) et <code>Get-Monitors</code> (la disponibilité et les mesures de chaque URL, pour hier puis pour le mois précédent).
          </p>
          <h3>Le fichier de configuration</h3>
          <p>
            Les réglages sont dans <code>config.ini</code>, à placer dans le même dossier que le script. Les deux scripts lisent
            le même fichier. La priorité est : paramètre de la ligne de commande, puis <code>config.ini</code>, puis la valeur
            par défaut du script. Un réglage absent prend donc sa valeur par défaut.
          </p>
          <CodeBlock :code="configIni" lang="ini" file="config.ini" />
          <ul>
            <li>
              <code>url</code> est l’adresse de l’interface. <code>timezone</code> décide où tombe minuit pour hier et pour le
              mois précédent.
            </li>
            <li><code>apiKey</code> est facultative. Si vous la renseignez, elle est écrite en clair : réservez le fichier au compte qui lance le script.</li>
            <li>
              Derrière un proxy d’entreprise, renseignez <code>proxy</code> (adresse complète), puis <code>proxyUser</code> et
              <code>proxyPassword</code> si le proxy demande un identifiant. Proxy vide : connexion directe.
            </li>
            <li>
              <code>domainIds</code> et <code>urlIds</code> limitent le rapport aux domaines et aux URL dont vous avez besoin,
              par leurs identifiants séparés par des virgules. L’identifiant est dans l’adresse de la page
              (<code>/domains/FAz5q3b9Sx</code>, <code>/monitors/1a9lrXRwQs</code>) et dans <code>urls.csv</code>. Un domaine
              donne toutes ses URL, et les deux listes s’ajoutent. Vides : tout est relevé.
            </li>
            <li><code>folder</code> est le dossier des CSV. Un chemin relatif part du dossier du script.</li>
            <li>
              <code>layout</code> choisit la disposition des fichiers : <code>domain</code>, un dossier par domaine, ou
              <code>flat</code>, les fichiers communs à tous les domaines des versions précédentes.
            </li>
            <li><code>progress</code> affiche ou non la progression.</li>
          </ul>

          <h3>Le script</h3>
          <div class="langs" role="group" aria-label="Langage du script">
            <button v-for="(s, k) in SCRIPTS" :key="k" type="button" :aria-pressed="choix === k" @click="choix = k">{{ s.label }}</button>
          </div>
          <p>{{ script.prerequis }} Pour le lancer :</p>
          <CodeBlock :code="script.lancer" :lang="choix === 'python' ? 'bash' : 'powershell'" />
          <CodeBlock :code="script.code" :lang="choix" :file="script.file" />

          <h3>Ce que le script affiche</h3>
          <p>
            Dès le lancement, la progression dit ce que fait le script : le domaine et l’URL en cours, la période, les fichiers
            écrits. Un appel long reste visible, avec le nombre de mesures déjà reçues. Elle part sur la sortie d’erreur en
            Python. En PowerShell, elle passe par le flux d’information, et sur la sortie d’erreur quand le processus est
            redirigé. L’option <code>--quiet</code> ou <code>-Quiet</code> l’éteint, les erreurs restent affichées. Exemple :
          </p>
          <CodeBlock :code="PROGRESSION" lang="text" />
          <p>
            À la fin, un résumé en JSON part seul sur la sortie standard, vous pouvez donc le rediriger vers un fichier : les
            domaines, leurs URL, et pour chaque période la disponibilité et le nombre de requêtes. Extrait pour hier, le mois
            précédent a la même forme :
          </p>
          <CodeBlock :code="RESUME_JSON" lang="json" />
          <p>
            Avec un filtre, le résumé contient aussi <code>filtre</code> : les identifiants demandés, et dans
            <code>introuvables</code> ceux qui ne correspondent à aucun domaine ni à aucune URL (une faute de frappe, une URL
            supprimée). Les identifiants distinguent majuscules et minuscules. Deux domaines de même nom, dans deux espaces,
            sont séparés par leur identifiant.
          </p>
          <p>
            Si une URL échoue, le script indique le domaine, la période, l’étape, l’identifiant et la cause, continue avec les
            domaines suivants, et ne publie pas de fichiers incomplets pour ce domaine et cette période. Le résumé liste alors
            les échecs dans <code>echecs</code> et le script se termine avec le code 1.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="fichiers">
          <h2>Les fichiers CSV</h2>
          <p>
            Chaque domaine a son dossier, avec une paire de fichiers par période. La date (le jour, ou le mois) fait partie du
            nom : en les laissant s’accumuler, vous gardez l’historique. Les colonnes <code>debut</code> et <code>fin</code> de
            <code>disponibilite</code> donnent la période exacte. <code>urls.csv</code>, à la racine, sert à tous les domaines.
          </p>
          <CodeBlock :code="ARBRE" lang="text" />
          <div class="table-scroll">
            <table class="grid-table">
              <thead><tr><th scope="col">Fichier</th><th scope="col">Contenu</th></tr></thead>
              <tbody>
                <tr>
                  <th scope="row"><code>urls.csv</code></th>
                  <td>Une ligne par URL : domaine_id, domaine, url_id, nom, url, page_accueil.</td>
                </tr>
                <tr>
                  <th scope="row"><code>disponibilite_2026-12-08.csv</code></th>
                  <td>
                    Une ligne par URL : requetes, reussies, disponibilite_pct, les temps moyens par phase (dns_ms, connexion_ms,
                    tls_ms, ttfb_ms, download_ms), total_moyen_ms, total_p95_ms et total_max_ms. perimetre indique ce que
                    couvrent ces durées, exclues combien de contrôles réussis n’y entrent pas, et perimetre_depuis l’heure (UTC)
                    du dernier changement de périmètre pendant la période.
                  </td>
                </tr>
                <tr>
                  <th scope="row"><code>disponibilite_2026-11.csv</code></th>
                  <td>La même chose pour le mois précédent.</td>
                </tr>
                <tr>
                  <th scope="row"><code>mesures_2026-12-08.csv</code></th>
                  <td>
                    Une ligne par requête : domaine_id, url_id, heure_utc, succes, code, erreur, dns_ms, connexion_ms,
                    tls_ms, ttfb_ms, download_ms, total_ms, taille_octets, ip, serveur_dns, proxy_ms, via_proxy (les deux derniers
                    servent aux mesures faites par un proxy). Viennent ensuite les redirections suivies (redirections, leur
                    nombre, puis redirections_ms, parcours_ms et requete_finale_ms), ce que couvre total_ms (perimetre), les
                    phases qui n’ont pas été mesurées normalement (etats_phases) et l’endroit où la requête s’est arrêtée
                    (phase_echec, etape_echec). Une case vide veut dire « sans objet » ou « non enregistré », jamais zéro.
                  </td>
                </tr>
                <tr>
                  <th scope="row"><code>mesures_2026-11.csv</code></th>
                  <td>La même chose pour le mois précédent.</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p>
            Une mise à jour de ntwrkperf ajoute ses colonnes à la fin des fichiers. Un mois déjà écrit garde les siennes. Dans
            Power BI, une nouvelle colonne apparaît quand le fichier qui sert d’exemple à la requête la contient.
          </p>
          <p>Extrait de <code>mesures_2026-12-08.csv</code>, avec une requête en échec :</p>
          <CodeBlock :code="MESURES_CSV" lang="text" />

          <h3>Ce que les scripts protègent</h3>
          <p>
            Les mesures détaillées d’un mois sont purgées peu à peu après le 9 du mois suivant : un fichier du mois écrit à
            temps ne se reconstruit plus. Une paire de fichiers est écrite à côté puis mise en place, et son manifeste, écrit en
            dernier, garde la période, le fuseau, les URL, le nombre de lignes et une empreinte de chaque fichier.
          </p>
          <ul>
            <li>
              Un mois dont la paire est intacte et couvre les URL demandées n’est pas téléchargé de nouveau. Une URL ajoutée
              après ce mois, qui n’y a aucune mesure, ne change rien.
            </li>
            <li>
              Après un changement de filtre ou de fuseau, une archive plus complète n’est jamais remplacée : les nouveaux
              fichiers vont dans <code>_secours/</code>.
            </li>
            <li>
              Des fichiers modifiés, tronqués ou orphelins sont mis de côté dans <code>_secours/</code> avant d’être refaits.
              Si des mesures manquent au serveur, le script le signale et le manifeste indique <code>complet</code> à faux.
            </li>
          </ul>

          <h3>Venir des anciens fichiers communs</h3>
          <p>
            Les versions précédentes écrivaient des fichiers communs à tous les domaines à la racine du dossier. La nouvelle
            disposition ne les déplace pas, ne les supprime pas et ne les écrase pas : ils restent à la racine et les dossiers
            par domaine s’ajoutent à côté. Le mois précédent est alors téléchargé de nouveau, et s’il est en partie purgé, le
            script le signale : gardez l’ancien fichier. Pour continuer avec les fichiers communs, mettez
            <code>layout=flat</code>. Revenir d’une disposition à l’autre ne fait rien perdre.
          </p>

          <h3>À savoir</h3>
          <ul>
            <li>UTF-8 avec BOM, virgule comme séparateur, point pour les décimales. Une cellule vide veut dire « pas de mesure ».</li>
            <li><code>heure_utc</code> est en UTC. Power BI la convertit dans votre fuseau.</li>
            <li>
              Les identifiants (<code>domaine_id</code>, <code>url_id</code>) relient les fichiers entre eux. Ce sont des
              textes de 10 caractères, pas des nombres.
            </li>
            <li>
              <code>disponibilite_pct</code> vaut réussies ÷ requêtes × 100. Pour une URL, c’est le chiffre que montre
              l’interface pour la même période, sauf après une maintenance. Le rapport la compte comme disponible, la page de
              l’URL la compte à part. Une requête est réussie quand elle reçoit le code attendu et passe les vérifications de
              l’URL. Pour un domaine, le résumé JSON compte toutes les requêtes de toutes ses URL, alors que l’interface
              affiche la disponibilité de sa page d’accueil quand elle est définie. Les deux chiffres peuvent donc différer.
            </li>
          </ul>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="planifier">
          <h2>Le lancer chaque jour</h2>
          <p>
            Lancez le script chaque nuit, un peu après minuit. Il écrit les fichiers d’hier, une nouvelle paire par jour. La paire
            du mois précédent n’est écrite qu’une fois, la première nuit du mois : une fois là, le script ne la refait pas. C’est
            voulu, car après le 9 du mois les premières mesures détaillées ne sont plus conservées. Supprimez le manifeste et les
            deux fichiers du mois pour les refaire.
          </p>
          <p>Sous Linux, avec cron :</p>
          <CodeBlock :code="CRON" lang="bash" />
          <p>Sous Windows, avec le planificateur de tâches :</p>
          <CodeBlock :code="TACHE" lang="powershell" />
          <p>
            Le script trouve <code>config.ini</code> à côté de lui, d’où qu’on le lance : l’adresse du site et la clé d’API, si
            vous en avez besoin, sont dans ce fichier, pas dans la commande. Écrivez les fichiers dans un dossier que Power BI atteint : SharePoint ou OneDrive pour que le service actualise le
            rapport tout seul, ou un dossier local avec une passerelle de données.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="powerbi">
          <h2>Dans Power BI</h2>
          <p>Cette partie est une proposition de départ, à adapter à votre rapport.</p>

          <h3>Importer les fichiers</h3>
          <ol>
            <li>Obtenir les données, puis Dossier, et choisissez le dossier des rapports : les sous-dossiers sont lus aussi.</li>
            <li>
              Créez trois tables. <code>urls</code> vient du seul fichier <code>urls.csv</code>. Pour <code>disponibilite</code> et
              <code>mesures</code>, filtrez la colonne Nom sur le préfixe (<code>disponibilite_</code> ou <code>mesures_</code>),
              l’extension sur <code>.csv</code>, et écartez les chemins qui contiennent <code>_secours</code>.
            </li>
            <li>
              Séparez les jours des mois par la longueur du nom : <code>mesures_2026-12-08.csv</code> est un jour,
              <code>mesures_2026-11.csv</code> un mois. Ne mélangez pas les deux dans une même table, les mêmes requêtes seraient
              comptées deux fois.
            </li>
            <li>
              Les anciens fichiers communs, s’ils sont encore à la racine, ne se combinent pas avec les dossiers par domaine :
              filtrez aussi le chemin, ou déplacez-les ailleurs.
            </li>
            <li>
              Dans Power Query, mettez <code>succes</code> en Vrai/Faux et <code>heure_utc</code> en Date/Heure/Fuseau horaire.
              Pour les nombres, utilisez les paramètres régionaux Anglais (États-Unis) : les décimales sont écrites avec un point.
            </li>
          </ol>
          <!-- CAPTURE POWER BI : l'import des fichiers (connecteur Dossier) -->

          <h3>Relier les tables</h3>
          <p>
            <code>urls[url_id]</code> est relié à <code>disponibilite[url_id]</code> et à <code>mesures[url_id]</code>, un
            vers plusieurs. Le <code>domaine_id</code> de <code>urls</code> sert à regrouper par domaine.
          </p>
          <!-- CAPTURE POWER BI : le modèle de données -->

          <h3>Trois mesures pour commencer</h3>
          <CodeBlock :code="DAX" lang="dax" />

          <h3>Les pages d’un rapport</h3>
          <dl class="defs">
            <dt>Synthèse</dt>
            <dd>
              La disponibilité de la période, le p95, le nombre d’échecs, et les domaines sous l’objectif (par exemple 99,9 %).
            </dd>
            <dt>Disponibilité</dt>
            <dd>Une barre par domaine, une ligne par jour : on voit quels jours ont posé problème.</dd>
            <dt>Performances</dt>
            <dd>
              Le temps par phase (DNS, TCP, TLS, TTFB, téléchargement) en barres empilées, par URL. La phase la plus
              longue dit où chercher.
            </dd>
            <dt>Échecs</dt>
            <dd>Les codes HTTP et les erreurs les plus fréquents, par domaine et par heure.</dd>
            <dt>Détail d’une URL</dt>
            <dd>Une page où l’on arrive par clic droit depuis les autres : les mesures de l’URL et son p95 sur la période.</dd>
          </dl>
          <!-- CAPTURE POWER BI : la page Synthèse -->
          <!-- CAPTURE POWER BI : la page Disponibilité -->
          <!-- CAPTURE POWER BI : la page Performances -->
        </section>
      </article>
    </div>
  </div>
</template>

<style scoped>
.intro { margin: 16px 0 48px; }
.lead { margin: 12px 0 0; max-width: 72ch; font-size: var(--step-1); text-wrap: pretty; }

.doc { display: grid; grid-template-columns: 220px minmax(0, 1fr); gap: 56px; align-items: start; }
.toc { position: sticky; top: 92px; }
.toc ul { list-style: none; margin: 0; padding: 0 0 0 14px; border-left: 1px solid var(--line); display: grid; gap: 8px; }
.toc a { color: var(--ink-2); text-decoration: none; font-size: var(--step--1); }
.toc a:hover { color: var(--ink); }

.prose { max-width: none; }
.prose p, .prose li, .prose dd { text-wrap: pretty; }
.prose section { scroll-margin-top: 84px; padding-bottom: 40px; margin-bottom: 40px; border-bottom: 1px solid var(--line-soft); }
.prose section:last-child { border-bottom: 0; }
.prose h2 { font-size: var(--step-3); font-weight: 700; font-stretch: 80%; letter-spacing: -0.005em; margin-bottom: 16px; }
.prose h3 { font-size: var(--step-1); margin: 32px 0 8px; }
.prose p { margin: 0 0 14px; line-height: 1.6; }
.prose ul, .prose ol { margin: 0 0 14px; padding-left: 22px; line-height: 1.6; }
.prose li { padding-left: 4px; }
.prose li::marker { color: var(--ink-3); }
.prose .calls { display: grid; gap: 8px; }
.prose p code { white-space: nowrap; }   /* Get-URLs ne se coupe pas au tiret */
.prose code {
  font-family: ui-monospace, 'SFMono-Regular', Menlo, monospace; font-size: 0.86em;
  background: var(--surface); border: 1px solid var(--line-soft); border-radius: 4px; padding: 1px 5px;
}

.defs { display: grid; grid-template-columns: 11rem minmax(0, 1fr); gap: 10px 24px; margin: 0 0 14px; line-height: 1.6; }
.defs dt { font-weight: 650; }
.defs dd { margin: 0; }

.langs { display: inline-flex; gap: 2px; border: 1px solid var(--line); border-radius: 8px; padding: 2px; background: var(--surface); margin: 4px 0 18px; }
.langs button {
  font: inherit; font-size: var(--step--1); cursor: pointer; border: 0; background: none; color: var(--ink-2);
  padding: 5px 14px; border-radius: 6px;
}
.langs button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.langs button:hover:not([aria-pressed='true']) { color: var(--ink); }

.table-scroll { overflow-x: auto; margin: 4px 0 14px; }
.grid-table td, .grid-table th[scope='row'] { vertical-align: top; font-size: var(--step--1); line-height: 1.55; }
.grid-table th[scope='row'] { font-weight: 500; text-align: left; white-space: nowrap; }

@media (max-width: 960px) {
  .doc { grid-template-columns: minmax(0, 1fr); gap: 24px; }
  .toc { position: static; }
  .toc ul { grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); border-left: 0; padding-left: 0; }
}
@media (max-width: 700px) {
  .prose p code, .prose code { white-space: normal; overflow-wrap: anywhere; }
  .defs { grid-template-columns: 1fr; gap: 2px; }
  .defs dd { margin-bottom: 10px; }
}
</style>
