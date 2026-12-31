<script setup lang="ts">
// English version of the Report page: get the API data (domains, URLs, availability, measurements) and build a Power BI report.
// Static page: no API call. The two scripts are the real files of assets/scripts, shown as they are (the file and column
// names they write are French: they are the format Power BI reads). The French version is RapportFr; keep both in step.
import pythonScript from '~/assets/scripts/rapport_ntwrkperf.py?raw'
import powershellScript from '~/assets/scripts/rapport_ntwrkperf.ps1?raw'
import configIni from '~/assets/scripts/config.ini?raw'

const SECTIONS = [
  { id: 'pourquoi', label: 'Why a report' },
  { id: 'donnees', label: 'Getting the data' },
  { id: 'scripts', label: 'The two scripts' },
  { id: 'fichiers', label: 'The CSV files' },
  { id: 'planifier', label: 'Running it every day' },
  { id: 'powerbi', label: 'In Power BI' },
]

type Choix = 'python' | 'powershell'
const choix = ref<Choix>('python')
const SCRIPTS = {
  python: { label: 'Python', file: 'rapport_ntwrkperf.py', code: pythonScript, prerequis: 'Python 3.8 or later, nothing to install.', lancer: `python rapport_ntwrkperf.py
python rapport_ntwrkperf.py /srv/rapports/donnees      # a folder other than the one in config.ini
python rapport_ntwrkperf.py --quiet                   # no progress (cron)
python rapport_ntwrkperf.py > summary.json             # the JSON in a file, progress on screen` },
  powershell: { label: 'PowerShell', file: 'rapport_ntwrkperf.ps1', code: powershellScript, prerequis: 'Windows PowerShell 5.1 or PowerShell 7, nothing to install.', lancer: `.\\rapport_ntwrkperf.ps1
.\\rapport_ntwrkperf.ps1 D:\\rapports\\donnees      # a folder other than the one in config.ini
.\\rapport_ntwrkperf.ps1 -Quiet                       # no progress (Task Scheduler)
.\\rapport_ntwrkperf.ps1 > summary.json                # the JSON in a file, progress on screen` },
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
├── urls.csv                          the shared list of URLs
├── boutique.example/
│   ├── disponibilite_2026-12-08.csv  yesterday
│   ├── mesures_2026-12-08.csv
│   ├── disponibilite_2026-11.csv     the previous month
│   ├── mesures_2026-11.csv
│   ├── manifeste_2026-11.json        checks that the month’s pair is complete
│   └── dossier.json                  ties the folder to its domain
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

const CRON = `# Every night at 0:15: yesterday, and the previous month the first time
15 0 * * *  python3 /srv/rapports/rapport_ntwrkperf.py --quiet > /srv/rapports/resume.json 2>> /srv/rapports/errors.log`
const TACHE = `schtasks /Create /SC DAILY /ST 00:15 /TN "Rapport ntwrkperf" /TR "powershell -NoProfile -File C:\\rapports\\rapport_ntwrkperf.ps1 -Quiet"`

const DAX = `Availability = DIVIDE(SUM(disponibilite[reussies]), SUM(disponibilite[requetes]))

Failed requests = CALCULATE(COUNTROWS(mesures), mesures[succes] = FALSE())

Total p95 (ms) = CALCULATE(PERCENTILE.INC(mesures[total_ms], 0.95), mesures[succes] = TRUE())`
</script>

<template>
  <div>
    <header class="intro">
      <h1 class="headline">Report</h1>
      <p class="muted lead">
        Fetch the ntwrkperf data through the API and build a Power BI report from it: availability, performance,
        failures. This page gives two scripts, in Python and PowerShell, and the steps to follow.
      </p>
    </header>

    <div class="doc">
      <nav class="toc" aria-label="Contents">
        <ul>
          <li v-for="s in SECTIONS" :key="s.id"><a :href="`#${s.id}`">{{ s.label }}</a></li>
        </ul>
      </nav>

      <article class="prose">
        <!-- ------------------------------------------------------------------ -->
        <section id="pourquoi">
          <h2>Why a report</h2>
          <p>
            The screen answers the question “what is happening now?”. A report answers “how did the period go?”.
          </p>
          <dl class="defs">
            <dt>Prove</dt>
            <dd>The availability of the month in figures, for a service level agreement (SLA) or a discussion with a hosting provider.</dd>
            <dt>Decide</dt>
            <dd>Spot what slows down month after month, before it becomes an outage.</dd>
            <dt>Share</dt>
            <dd>Management and customers open a report, not a technical tool.</dd>
            <dt>Keep</dt>
            <dd>
              Detailed measurements are kept 40 days by default. The files of a month stay as long as you keep them.
            </dd>
            <dt>Combine</dt>
            <dd>The measurements join other figures (tickets, sales, traffic) to see the effect of a slowdown.</dd>
          </dl>

          <h3>Three questions for a good report</h3>
          <ul>
            <li><strong>Did it work?</strong> Availability, by domain and by URL.</li>
            <li>
              <strong>Was it fast?</strong> The total time, the p95, and the phase that takes the time (DNS, TCP, TLS,
              TTFB or download).
            </li>
            <li><strong>What changed?</strong> The comparison with the previous period.</li>
          </ul>

          <h3>Why yesterday and the previous month</h3>
          <p>
            These are two finished periods: midnight to midnight for yesterday, first to last day for the previous month.
            The figures no longer move, so two people reading the report see the same thing. Yesterday serves the
            daily follow-up, the previous month the monthly report.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="donnees">
          <h2>Getting the data</h2>
          <p>
            The scripts use the same API as the interface. They read the list of domains once, then handle one domain at a
            time: its URLs, then, for yesterday and for the previous month, the availability and the measurements of each URL.
            The files of a domain can therefore be opened while the next ones are still being collected.
          </p>
          <ol class="calls">
            <li><code>GET /api/domains</code>: all the domains.</li>
            <li><code>GET /api/domains/{id}</code>: the URLs of a domain.</li>
            <li>
              <code>GET /api/monitors/{id}/stats?range=yesterday&amp;tz=Europe/Paris</code>: the availability of a URL over
              the period.
            </li>
            <li>
              <code>GET /api/monitors/{id}/export?range=yesterday&amp;tz=Europe/Paris&amp;format=csv</code>: its measurements, one
              row per request.
            </li>
          </ol>
          <p>
            <code>range</code> is <code>yesterday</code> or <code>last_month</code> (the previous month).
            <code>tz</code> is the time zone, which decides where midnight falls.
          </p>
          <p>Response of the third call, for a URL that went down for half an hour yesterday:</p>
          <CodeBlock :code="STATS_JSON" lang="json" />

          <h3>Who can read what</h3>
          <dl class="defs">
            <dt>Visitor</dt>
            <dd>
              Domains, URLs, availability and measurements: everything the interface shows. This is what the scripts read, asking
              nothing more.
            </dd>
            <dt>Personal key</dt>
            <dd>
              Created in “My account”, it reads what your account sees, private domains included, without being able to change anything.
            </dd>
            <dt>Server API key</dt>
            <dd>
              The same reading, plus the private configuration of the URLs (headers, request bodies, credentials), the subscribers
              and the settings. The scripts only write fields chosen one by one: this private data never goes out
              in the files, even with the key.
            </dd>
          </dl>
          <p>
            No key is needed for public domains. For your private domains, create a personal key in
            <NuxtLinkLocale to="/compte">My account</NuxtLinkLocale> and give it in <code>config.ini</code>
            (<code>apiKey</code> key), never in the script. Without a filter, the script takes everything your account sees:
            fill in <code>domainIds</code> to limit it to your own domains.
          </p>

          <h3>Limits to know</h3>
          <ul>
            <li>
              Detailed measurements are kept 40 days (adjustable in Settings, Data). The previous month is therefore
              complete until about the 9th of the month. After that, use the summaries: add
              <code>precision=day</code> to the export call, for one row per day and per URL.
            </li>
            <li>
              A URL checked every minute gives 1,440 rows per day and 43,200 per month. For 100 URLs, that is 4.3
              million rows per month: Power BI reads them, but prefer <code>precision=hour</code> or
              <code>precision=day</code> for a large number of URLs.
            </li>
            <li>
              Availability comes from samples. With a check every 5 minutes, a 2-minute outage can
              slip between two measurements.
            </li>
            <li>
              The server accepts two exports at a time at most, and the scripts run them one by one. If the server answers “too
              many requests” (429), run the script again.
            </li>
          </ul>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="scripts">
          <h2>The two scripts</h2>
          <p>
            Both do the same thing and write the same files. So there are two files to put in the same
            folder: the script of your choice and <code>config.ini</code>. The <code>main</code> function calls
            <code>Get-Domains</code> (the domains), then, for each one, <code>Get-URLs</code> (its URLs) and <code>Get-Monitors</code>
            (the availability and measurements of each URL, for yesterday then for the previous month). The scripts and the
            files they write use French names (<code>disponibilite</code>, <code>mesures</code>…): they are the format Power BI reads.
          </p>
          <h3>The configuration file</h3>
          <p>
            The settings are in <code>config.ini</code>, to be placed in the same folder as the script. Both scripts read
            the same file. The priority is: command-line parameter, then <code>config.ini</code>, then the default value
            of the script. A missing setting therefore takes its default value.
          </p>
          <CodeBlock :code="configIni" lang="ini" file="config.ini" />
          <ul>
            <li>
              <code>url</code> is the address of the interface. <code>timezone</code> decides where midnight falls for yesterday and for the
              previous month.
            </li>
            <li><code>apiKey</code> is optional. If you fill it in, it is written in clear: reserve the file for the account that runs the script.</li>
            <li>
              Behind a corporate proxy, fill in <code>proxy</code> (full address), then <code>proxyUser</code> and
              <code>proxyPassword</code> if the proxy asks for a login. Empty proxy: direct connection.
            </li>
            <li>
              <code>domainIds</code> and <code>urlIds</code> limit the report to the domains and URLs you need,
              by their identifiers separated by commas. The identifier is in the address of the page
              (<code>/domains/FAz5q3b9Sx</code>, <code>/monitors/1a9lrXRwQs</code>) and in <code>urls.csv</code>. A domain
              gives all its URLs, and the two lists add up. Empty: everything is fetched.
            </li>
            <li><code>layout</code> chooses how files are laid out: <code>domain</code>, one folder per domain, or <code>flat</code>, the files shared by all domains of earlier versions.</li>
            <li><code>progress</code> turns the progress messages on or off.</li>
            <li><code>folder</code> is the folder of the CSV files. A relative path starts from the script folder.</li>
          </ul>

          <h3>The script</h3>
          <div class="langs" role="group" aria-label="Script language">
            <button v-for="(s, k) in SCRIPTS" :key="k" type="button" :aria-pressed="choix === k" @click="choix = k">{{ s.label }}</button>
          </div>
          <p>{{ script.prerequis }} To run it:</p>
          <CodeBlock :code="script.lancer" :lang="choix === 'python' ? 'bash' : 'powershell'" />
          <CodeBlock :code="script.code" :lang="choix" :file="script.file" />

          <h3>What the script prints</h3>
          <p>
            From the start, the progress says what the script is doing: the current domain and URL, the period, the files
            written. A long call stays visible, with the number of measurements received so far. In Python it goes to the error
            output. In PowerShell it uses the information stream, and the error output when the process is redirected. The
            <code>--quiet</code> or <code>-Quiet</code> option turns it off, errors are still shown. The messages are in French:
          </p>
          <CodeBlock :code="PROGRESSION" lang="text" />
          <p>
            At the end, a JSON summary goes alone to the standard output, so you can redirect it to a file: the domains, their
            URLs, and for each period the availability and the number of requests. Excerpt for yesterday, the previous month
            has the same shape:
          </p>
          <CodeBlock :code="RESUME_JSON" lang="json" />
          <p>
            With a filter, the summary also contains <code>filtre</code>: the identifiers requested, and in
            <code>introuvables</code> those that match no domain or URL (a typo, a deleted URL). Identifiers are
            case-sensitive. Two domains with the same name, in two spaces, are told apart by their identifier.
          </p>
          <p>
            If a URL fails, the script reports the domain, the period, the step, the identifier and the cause, goes on with the
            next domains, and publishes no incomplete files for that domain and period. The summary then lists the failures in
            <code>echecs</code> and the script ends with code 1.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="fichiers">
          <h2>The CSV files</h2>
          <p>
            Each domain has its folder, with a pair of files per period. The date (the day, or the month) is part of the name: by
            letting them pile up, you keep the history. The <code>debut</code> and <code>fin</code> columns of
            <code>disponibilite</code> give the exact period. <code>urls.csv</code>, at the root, serves all domains.
          </p>
          <CodeBlock :code="ARBRE" lang="text" />
          <div class="table-scroll">
            <table class="grid-table">
              <thead><tr><th scope="col">File</th><th scope="col">Content</th></tr></thead>
              <tbody>
                <tr>
                  <th scope="row"><code>urls.csv</code></th>
                  <td>One row per URL: domaine_id, domaine, url_id, nom, url, page_accueil.</td>
                </tr>
                <tr>
                  <th scope="row"><code>disponibilite_2026-12-08.csv</code></th>
                  <td>
                    One row per URL: requetes, reussies, disponibilite_pct, the average times per phase (dns_ms, connexion_ms,
                    tls_ms, ttfb_ms, download_ms), total_moyen_ms, total_p95_ms and total_max_ms. perimetre tells what these
                    durations cover, exclues how many successful checks are left out of them, and perimetre_depuis the time (UTC)
                    of the last change of scope during the period.
                  </td>
                </tr>
                <tr>
                  <th scope="row"><code>disponibilite_2026-11.csv</code></th>
                  <td>The same for the previous month.</td>
                </tr>
                <tr>
                  <th scope="row"><code>mesures_2026-12-08.csv</code></th>
                  <td>
                    One row per request: domaine_id, url_id, heure_utc, succes, code, erreur, dns_ms, connexion_ms,
                    tls_ms, ttfb_ms, download_ms, total_ms, taille_octets, ip, serveur_dns, proxy_ms, via_proxy (the last two
                    are for measurements made through a proxy). Then come the redirects that were followed (redirections, how
                    many, then redirections_ms, parcours_ms and requete_finale_ms), what total_ms covers (perimetre), the phases
                    that were not measured normally (etats_phases) and where the request stopped (phase_echec, etape_echec). An
                    empty cell means “not applicable” or “not recorded”, never zero.
                  </td>
                </tr>
                <tr>
                  <th scope="row"><code>mesures_2026-11.csv</code></th>
                  <td>The same for the previous month.</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p>
            An update of ntwrkperf adds its columns at the end of the files. A month that is already written keeps its own. In
            Power BI, a new column appears once the file used as the example for the query contains it.
          </p>
          <p>Excerpt of <code>mesures_2026-12-08.csv</code>, with a failed request:</p>
          <CodeBlock :code="MESURES_CSV" lang="text" />

          <h3>What the scripts protect</h3>
          <p>
            The detailed measurements of a month are purged little by little after the 9th of the next month: a monthly file
            written in time cannot be rebuilt. A pair of files is written aside then put in place, and its manifest, written
            last, keeps the period, the time zone, the URLs, the number of lines and a fingerprint of each file.
          </p>
          <ul>
            <li>
              A month whose pair is intact and covers the requested URLs is not downloaded again. A URL added after that month,
              with no measurement in it, changes nothing.
            </li>
            <li>
              After a change of filter or time zone, a more complete archive is never replaced: the new files go to
              <code>_secours/</code>.
            </li>
            <li>
              Modified, truncated or orphaned files are moved to <code>_secours/</code> before being rebuilt. If measurements
              are missing on the server, the script says so and the manifest has <code>complet</code> set to false.
            </li>
          </ul>

          <h3>Coming from the shared files</h3>
          <p>
            Earlier versions wrote files shared by all domains at the root of the folder. The new layout does not move, delete
            or overwrite them: they stay at the root and the domain folders are added next to them. The previous month is then
            downloaded again, and if part of it has been purged, the script says so: keep the old file. To keep the shared
            files, set <code>layout=flat</code>. Switching between layouts loses nothing.
          </p>

          <h3>Good to know</h3>
          <ul>
            <li>UTF-8 with BOM, comma as separator, dot for decimals. An empty cell means “no measurement”.</li>
            <li><code>heure_utc</code> is in UTC. Power BI converts it to your time zone.</li>
            <li>
              The identifiers (<code>domaine_id</code>, <code>url_id</code>) link the files together. They are
              10-character texts, not numbers.
            </li>
            <li>
              <code>disponibilite_pct</code> is successful ÷ requests × 100. For a URL, it is the figure the interface shows
              for the same period, except after a maintenance. The report counts it as available, the URL page counts it
              separately. A request is successful when it receives the expected code and passes the checks of the URL. For a
              domain, the JSON summary counts all the requests of all its URLs, while the interface shows the availability of
              its home page when one is set. The two figures can therefore differ.
            </li>
          </ul>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="planifier">
          <h2>Running it every day</h2>
          <p>
            Run the script every night, shortly after midnight. It writes yesterday's files, a new pair each day. The pair of the
            previous month is written only once, on the first night of the month: once it is there, the script does not redo it.
            This is intended, because after the 9th of the month the first detailed measurements are no longer kept. Delete the
            manifest and the two files of the month to redo them.
          </p>
          <p>On Linux, with cron:</p>
          <CodeBlock :code="CRON" lang="bash" />
          <p>On Windows, with the task scheduler:</p>
          <CodeBlock :code="TACHE" lang="powershell" />
          <p>
            The script finds <code>config.ini</code> next to itself, wherever it is launched from: the site address and the API key, if
            you need one, are in that file, not in the command. Write the files to a folder that Power BI can reach: SharePoint or OneDrive so that the service refreshes the
            report by itself, or a local folder with a data gateway.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="powerbi">
          <h2>In Power BI</h2>
          <p>This part is a starting proposal, to adapt to your report.</p>

          <h3>Import the files</h3>
          <ol>
            <li>Get data, then Folder, and choose the report folder: subfolders are read too.</li>
            <li>
              Create three tables. <code>urls</code> comes from the single file <code>urls.csv</code>. For
              <code>disponibilite</code> and <code>mesures</code>, filter the Name column on the prefix
              (<code>disponibilite_</code> or <code>mesures_</code>), the extension on <code>.csv</code>, and leave out paths
              containing <code>_secours</code>.
            </li>
            <li>
              Tell days from months by the length of the name: <code>mesures_2026-12-08.csv</code> is a day,
              <code>mesures_2026-11.csv</code> a month. Do not mix both in one table, the same requests would be counted twice.
            </li>
            <li>
              Old shared files still at the root must not be combined with the domain folders: filter the path too, or move
              them away.
            </li>
            <li>
              In Power Query, set <code>succes</code> to True/False and <code>heure_utc</code> to Date/Time/Timezone. For
              numbers, use the English (United States) locale: decimals are written with a point.
            </li>
          </ol>
          <!-- CAPTURE POWER BI : l'import des fichiers (connecteur Dossier) -->

          <h3>Link the tables</h3>
          <p>
            <code>urls[url_id]</code> is linked to <code>disponibilite[url_id]</code> and to <code>mesures[url_id]</code>, one
            to many. The <code>domaine_id</code> of <code>urls</code> is used to group by domain.
          </p>
          <!-- CAPTURE POWER BI : le modèle de données -->

          <h3>Three measures to start with</h3>
          <CodeBlock :code="DAX" lang="dax" />

          <h3>The pages of a report</h3>
          <dl class="defs">
            <dt>Summary</dt>
            <dd>
              The availability of the period, the p95, the number of failures, and the domains under the target (for example 99.9%).
            </dd>
            <dt>Availability</dt>
            <dd>One bar per domain, one line per day: you can see which days caused problems.</dd>
            <dt>Performance</dt>
            <dd>
              The time per phase (DNS, TCP, TLS, TTFB, download) in stacked bars, by URL. The longest
              phase says where to look.
            </dd>
            <dt>Failures</dt>
            <dd>The most frequent HTTP codes and errors, by domain and by hour.</dd>
            <dt>URL detail</dt>
            <dd>A page reached by right-click from the others: the measurements of the URL and its p95 over the period.</dd>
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
