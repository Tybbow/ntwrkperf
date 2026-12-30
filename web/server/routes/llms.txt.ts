// llms.txt : un guide du site pour les assistants IA (format llmstxt.org). Comme le sitemap, il n'existe qu'en mode public
// (pas de page de présentation, pas de llms.txt) et demande l'adresse du site (PUBLIC_URL) pour écrire des liens absolus.
// Il est en anglais, la langue la plus lue par ces outils, et renvoie vers les pages en anglais.
export default defineEventHandler(async (event) => {
  const base = siteUrl(event)
  const site = await readSite(event)
  if (!base || !site?.presentation) throw createError({ statusCode: 404, statusMessage: 'Introuvable' })
  setResponseHeader(event, 'Content-Type', 'text/plain; charset=utf-8')
  const repo = 'https://github.com/Tybbow/ntwrkperf'
  return `# ntwrkperf

> ntwrkperf is a self-hosted HTTP monitoring tool. It measures every request phase by phase (DNS, connection, TLS, TTFB, download), keeps the raw measurements, shows availability and slowness per URL and per domain, and alerts by email or through connectors (Slack, Teams, Discord, Telegram, ntfy, signed webhook, Jira, ServiceNow). Open source (AGPL 3.0), written in Go with a Nuxt interface and PostgreSQL, started with Docker Compose.

## Features

- HTTP and HTTPS checks (GET, HEAD, POST, PUT, PATCH) with custom headers and body. Success conditions on status code, response time, text, regular expression, JSON values and response headers.
- Latency charts per phase over 1 h to 30 days, availability, median, trimmed mean, p95 and p99. CSV and JSON exports.
- Outage and slowness incidents opened and closed automatically, certificate and domain name expiry warnings, maintenance detection by a word in the response.
- Domain groups on three levels with AND / OR alert rules, and five views of the list: list, grid, hive, favicons and map. The map explains the state of each group and can show declared dependencies between groups.
- Optional user accounts with rights per domain group, private mode, personal spaces, Google and Microsoft sign-in.
- Platform health page, configurable logs, outbound proxy, adjustable data retention.

It only checks HTTP and HTTPS (no ping or raw TCP), from a single measuring point: the server running the collection service.

This site is a live demonstration. The interface is available in French, English, German, Spanish and Portuguese (the language is the first part of the address: /fr/, /en/, /de/, /es/, /pt/). Documentation and the Report page are written in French and English.

## Documentation

- [Documentation](${base}/en/documentation): how a request is measured, states, indicators, charts, thresholds and incidents, managing URLs, the administration area, and the API.
- [Full guide in French](${base}/fr/documentation): one page per subject, from installation to troubleshooting, with a reference of every API operation, its rights and its responses.
- [Report](${base}/en/rapport): Python and PowerShell scripts that read the API and write CSV files, with a Power BI model proposal.
- [About](${base}/en/a-propos): what the tool is and who it is for.

## Using it

- [Domains](${base}/en/domaines): every monitored domain with its current state.
- [Incidents](${base}/en/incidents): outages and slowness, open and resolved.
- [API reference](${base}/en/documentation#api): read-only API (\`/api/domains\`, \`/api/monitors\`, \`/api/incidents\`, series and exports). Writes need an API key.

## Source and installation

- [Source code](${repo}): README, license and issues.
- [Installation guide](${repo}/blob/main/INSTALL.md): \`./install.sh\` (Linux, macOS) or \`install.ps1\` (Windows), Docker Compose, going online with HTTPS.
- [Administration guide](${repo}/blob/main/ADMIN.md): settings, alerts, accounts, groups, proxy, logs, data retention.
- [Changelog](${repo}/blob/main/CHANGELOG.md): what changed in each version.

## Optional

- [Sitemap](${base}/sitemap.xml)
- [Legal notice](${base}/en/mentions-legales), [privacy](${base}/en/confidentialite), [terms](${base}/en/cgu)
`
})
