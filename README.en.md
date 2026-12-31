# ntwrkperf

[Français](README.md) · **English**

A self-hosted, real-time HTTP/HTTPS monitoring tool.

Every request is broken down phase by phase (**DNS, TCP connection, TLS, server wait, download**): when a site slows down, you can see right away whether the cause is DNS, the network, encryption or the server itself.

> The interface is available in French, English, German, Spanish and Portuguese. The screenshots below show the English interface.

![Domain list: state, 24 h history, p95 and availability of each domain](docs/captures/en/liste.png)

## Why this tool

- **Simple.** One URL, one interval, and you're done. No dozens of options to tune.
- **Detailed.** Each request measures separately:
  - DNS resolution time,
  - TCP connection time,
  - encryption time (TLS handshake),
  - server response time (TTFB, up to the first byte),
  - data download time.

  It also records the HTTP status code, response size, IP address reached, DNS server used and certificate expiry date. The total time is measured on its own. It slightly exceeds the sum of the phases, because sending the request and the gaps between two phases belong to none of them.
- **Clear about redirects.** You choose what the measurement covers: the full path, redirects included, or the final request only. The time spent on redirects is recorded separately in both cases, and a test details the duration of each step.
- **Alerting.** By email, anyone subscribes to the domains they care about. Alerts also go to Slack, Teams, Discord, Telegram, ntfy or any tool that receives a webhook.
- **Readable.** URLs are grouped by domain or by group, with five views: list, grid, honeycomb, favicons and map.
- **Protected.** Anyone can look. Adding, changing or deleting a URL goes through an administration area (secret address and password).
- **Internal or public.** One setting chooses the home page: the domain list (a company tool) or a presentation page for the web.
- **Lightweight.** A Go collection service and API, PostgreSQL, a Nuxt interface. Everything starts with Docker Compose.

## Features

**Measuring**

- HTTP and HTTPS checks (`GET`, `HEAD`, `POST`, `PUT`, `PATCH`): editable headers, JSON, form or text body, forced IP (like `curl --resolve`, with the right `Host` and certificate name), forced IPv4 or IPv6, ignorable certificate errors for an internal server, authentication through encrypted credentials (Basic, Bearer, header).
- Success checked on: maximum delay, expected HTTP codes (any 2xx/3xx by default, or a list, a class or a range: `200,204`, `2xx`, `200-299`), expected or forbidden text, regular expression, JSON conditions (`$.status == "ok"`) and expected response headers. Expected text lets you monitor a database, for example, through a page that connects to it and replies "OK".
- Requests look like a browser (Chrome, HTTP/2) to avoid 403 or 429 rejections from some sites.
- Choice of DNS server (Cloudflare, Google, the host's own resolver for internal names, or an IP address), with up to two fallback servers.
- "Test without saving" button to try a URL and read the details of its redirects, and "Interroger maintenant" (poll now) to measure it right away. Free interval, in seconds (5 at least).

**Reading**
- Five languages (French, English, German, Spanish, Portuguese): the language is in the address (`/fr/`, `/en/`…), with a selector in the header and a default language set in the administration. Emails go out in the subscriber's language.

- Availability per site (home page) and per URL, median, trimmed mean, p95 and p99.
- Per-phase latency charts over 1 h, 6 h, 24 h, 7 days or 30 days, averaged or as raw data (one request, one point). On hover, a dot marks the measurement and the tooltip gives the date and every value. A "?" button explains the chart.
- Map: the site, its groups, domains and URLs as a tree. A button explains the state of the root and of each group (rule applied, members involved, hidden items), and an optional layer shows the dependencies declared between groups and their potential impact.
- "Favicons" view: the icon of every site, looked up automatically when a URL is added (the sharpest one is kept) or entered by hand.
- Configurable logs (level, one file or one per service, rotation, minimum free space) and an anonymized archive to attach to a support request.
- Outbound proxy (address, encrypted credentials, excluded hosts) with three displays of its timings, and a Jira or ServiceNow ticket per incident, in the administration area.
- Domain groups ("Production", "Clients"…): move a group's domains with two rectangles and arrows, in the administration area. The domain list can then be filtered by group, or shown by group, and a group can alert when it is entirely down or slow (AND / OR rules).
- Duplicate detection (`www.` included).

**Alerts**

- Outage and slowness incidents, opened and closed automatically. Slowness is set with per-phase thresholds, or compared to the URL's usual time (median and spread over the last 7 days), with no threshold to set.
- Expiry of certificates, including those met through redirects, and of domain names: an alert at the orange then the red threshold (30 and 7 days by default).
- By email (confirmed subscription, one email per domain when several URLs go down together, the phase where the request stopped, a warning when a large share of domains goes down at once) and to connectors (signed webhook, Slack, Discord, Teams, Telegram, ntfy).
- Maintenance: a word to enter in "Expected response". If the response contains it, no incident and no alert.
- Reliability: a guard ignores failures when the collection service's own network is down, and the API warns if the collection service stops or loses its network.

**Data**

- Three-level retention, adjustable: raw measurements for 40 days (enough to export the previous month with `range=last_month`), hourly summaries for 6 months, daily summaries without limit. Raw measurements are partitioned by day.
- CSV or JSON export of every request, or of hourly and daily summaries for older periods.
- JSON API for your own scripts: reading is open, writing needs the API key.
- **Report** page: two scripts (Python and PowerShell) that fetch the availability and measurements of every domain through the API, for yesterday and last month, as CSV files for Power BI.

**Administration**
- Accounts (optional): invitations, user groups with rights per domain group, Private mode, personal spaces where everyone monitors their own sites (private or public), open sign-up, Google and Microsoft sign-in, per-account email alerts. See [ADMIN.md](ADMIN.md).

- Administration area: dashboard, URL management, settings grouped by theme. 8-hour session, rate-limited password attempts.
- Public mode: a presentation page with its search-engine tags (title, description, Open Graph, structured data, `sitemap.xml`).

| Honeycomb | Favicons |
|---|---|
| ![Honeycomb view: one hexagon per domain, coloured by its state](docs/captures/en/ruche.png) | ![Favicons view: each site's icon, on a background that follows its state](docs/captures/en/favicons.png) |

| Map | Settings |
|---|---|
| ![Map by group: the site, its groups, domains and URLs as a tree](docs/captures/en/carte.png) | ![Administration settings: six cards](docs/captures/en/parametres.png) |

| Domain page | URL page |
|---|---|
| ![Domain page: its URLs, the detail of their phases and their history](docs/captures/en/domaine.png) | ![URL detail, raw data](docs/captures/en/url.png) |

## Quick start

You need Docker and Docker Compose.

```sh
git clone https://github.com/Tybbow/ntwrkperf.git
cd ntwrkperf
./install.sh             # Windows: powershell -ExecutionPolicy Bypass -File .\install.ps1
```

The script asks for the site mode (Internal, Public or Private), creates the `.env` file with random secrets, starts the containers and shows the administration address. The site answers on <http://localhost:3000>. To set everything by hand, copy `.env.example` to `.env`. The [INSTALL.md](INSTALL.md#english) guide walks through every step, up to going online with HTTPS.

## Documentation

| Document | Content |
|---|---|
| [INSTALL.md](INSTALL.md#english) | Step-by-step installation, going online with HTTPS, updating, backing up, every `.env` setting and PostgreSQL memory. |
| [ADMIN.md](ADMIN.md#english) | The administration area: settings by theme, alerts, emails and subscribers, connectors, monitoring reliability, data retention, public and internal modes, API key. |
| The site's **Documentation** page | Measurements, states, indicators, charts and the full API reference (French and English). |
| The site's **Report** page | The Python and PowerShell scripts, and the steps to build a Power BI report (French and English). |
| [CHANGELOG.md](CHANGELOG.md) | What's new in each version (in French). |

## Architecture

```
browser ──► web (Nuxt, :3000) ──► api (Go, :8080) ──► PostgreSQL 17
                                                         ▲
                                   checker (Go) ─────────┘
                                   polls the URLs, stores the measurements
                                   and sends alerts (emails, connectors)
```

- `cmd/checker`: schedules and runs the requests, opens incidents, sends alerts, summarizes and purges measurements.
- `cmd/api`: JSON API read by the interface and by scripts.
- `internal/probe`: the phase-by-phase measurement (`net/http` + `httptrace`).
- `internal/db`: the database (measurements partitioned by day, hourly and daily summaries, settings).
- `internal/mail` and `internal/channel`: sending emails (SMTP, TLS or STARTTLS) and connector messages.
- `internal/rdap`: domain name end dates.
- `web/`: the Nuxt 4 interface.

Tests: a PostgreSQL database kept for testing (never the one with real measurements: the tests empty it), in UTF-8 with a
locale such as `en_US.utf8`. The packages share this database: run them one after the other (`-p 1`).

```sh
scripts/check.sh   # everything, on a throwaway database (Docker) when TEST_DATABASE_URL is not set
TEST_DATABASE_URL="postgres://monitoring:…@127.0.0.1:5432/monitoring_test?sslmode=disable" go test -p 1 ./...
cd web && npm test && npx nuxi typecheck
```

To take over the code (path of a measurement, sensitive rules and their tests, verified backup and restore, diagnosis):
[docs/reprise.md](docs/reprise.md) (in French).

## Limitations of this version

- **A single administration password.** The administration area opens with `ADMIN_PASSWORD`. Accounts, which are optional, give rights per domain group and per space (see [ADMIN.md](ADMIN.md#english)). Outside Private mode, anyone who can reach the site can look at it. On the Internet, put it behind HTTPS (see [INSTALL.md](INSTALL.md#english)).
- **HTTP and HTTPS checks only**: no ping, raw TCP or direct database checks.
- **A single measuring point**: every request leaves from the machine that runs the collection service.
- **Very dense raw data**: at one request every 10 seconds, 30 days of raw data make 259,000 points. They take about twenty seconds to load and the chart responds several seconds late. Averaged mode stays smooth over every period.

## License

Copyright (C) 2026 Tybbow. Released under the [GNU AGPL 3.0](LICENSE).

You may use ntwrkperf, install it at home or in a company, modify it and redistribute it. If you distribute a modified version, or offer it to other people as an online service, you must publish its complete source code under the same license and state what you changed. Versions published up to and including 1.6.3 remain under the MIT license.

The name "ntwrkperf" and its logo are not covered by the license: a modified version must use another name.
