#!/usr/bin/env bash
# Refait les captures de la documentation et du site sur une instance de démonstration isolée (voir docs/captures.md).
#
#   DATABASE_URL=postgres://…/monitoring_test scripts/captures/captures.sh [nom…]
#
# Prérequis : une base PostgreSQL de TEST vide (jamais celle de production : le nom doit contenir « test »), Go, Node, Python 3
# avec Pillow, openssl, le site construit (cd web && npx nuxi build), Chrome (variable CHROME, sinon celui de Puppeteer dans
# ~/.cache/puppeteer), et le droit d'écouter le port 443 (sysctl net.ipv4.ip_unprivileged_port_start ≤ 443, ou root).
# PSQL : la commande qui lit du SQL sur l'entrée standard (par défaut : psql "$DATABASE_URL").
#
# Le script lance des sites de démonstration (DNS et HTTPS locaux, noms .example), l'API, le checker et le site sur des ports
# libres, charge les données de démonstration, attend les mesures, l'inspection TLS et les icônes, prend les captures, puis
# arrête tout ce qu'il a lancé. Aucun mail n'est configuré : aucune alerte ne part.
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${DATABASE_URL:?DATABASE_URL : la base de TEST}"
[[ $DATABASE_URL == *test* ]] || { echo "DATABASE_URL doit désigner une base de test (son nom contient « test »)"; exit 1; }
if [[ -n ${PSQL:-} ]]; then read -ra psql_cmd <<<"$PSQL"; else psql_cmd=(psql "$DATABASE_URL"); fi
chrome=${CHROME:-$(ls -d "$HOME"/.cache/puppeteer/chrome/*/chrome-linux64/chrome 2>/dev/null | tail -1)}
[[ -x $chrome ]] || { echo "Chrome introuvable : CHROME=/chemin/vers/chrome"; exit 1; }
[[ -f web/.output/server/index.mjs ]] || { echo "site non construit : cd web && npx nuxi build"; exit 1; }
free_port() { python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }
rand() { python3 -I -c "import secrets; print(secrets.token_hex($1))"; }

work=$(mktemp -d)
pids=()
# À la fin : arrêter ce qui a été lancé, puis effacer le dossier de travail (binaires, journaux, clés de l'autorité de
# démonstration), sauf avec CAPTURES_KEEP=1 pour lire les journaux de l'instance.
stop() {
  kill "${pids[@]}" 2>/dev/null || true
  wait 2>/dev/null || true
  if [[ ${CAPTURES_KEEP:-} == 1 ]]; then echo "journaux de l'instance : $work"; else rm -rf "$work"; fi
}
trap stop EXIT
dns_port=$(free_port) api_port=$(free_port) web_port=$(free_port)
export API_KEY=$(rand 16) PASSWORD_PEPPER=$(rand 16) SECRETS_KEY=$(rand 32) LOG_DIR=$work/logs
export DNS_SERVER=127.0.0.1:$dns_port SSL_CERT_FILE=$work/ca.pem API_ADDR=127.0.0.1:$api_port
admin=captures-$(rand 4) password=$(rand 16)
mkdir -p "$LOG_DIR"

# Refuser une base qui a déjà des domaines : les captures montreraient autre chose, et rien ne doit être écrasé.
n=$(echo "SELECT count(*) FROM domains;" | "${psql_cmd[@]}" -Atq 2>/dev/null || echo 0)
[[ ${n:-0} == 0 ]] || { echo "la base contient déjà $n domaines : videz-la d'abord (base de test seulement)"; exit 1; }

echo "binaires…"
go build -o "$work/api" ./cmd/api
go build -o "$work/checker" ./cmd/checker
python3 -I scripts/captures/demo-site.py "$work" "$dns_port" 443 >"$work/site.log" 2>&1 &
pids+=($!)
for _ in $(seq 50); do [[ -f $work/ca.pem ]] && grep -q HTTPS "$work/site.log" && break; sleep 0.2; done
"$work/api" >"$work/api.log" 2>&1 &
pids+=($!)
for _ in $(seq 50); do curl -s -o /dev/null "http://$API_ADDR/api/overview" -H "X-API-Key: $API_KEY" && break; sleep 0.2; done

echo "données de démonstration…"
python3 -I scripts/captures/demo-data.py "http://$API_ADDR" "$work/historique.sql"
"${psql_cmd[@]}" -q -v ON_ERROR_STOP=1 <"$work/historique.sql"

echo "checker (mesures, inspection TLS après 2 minutes, icônes)…"
"$work/checker" >"$work/checker.log" 2>&1 &
pids+=($!)
NUXT_API_BASE=http://$API_ADDR NUXT_API_KEY=$API_KEY NUXT_ADMIN_PATH=$admin NUXT_ADMIN_PASSWORD=$password \
  NUXT_PUBLIC_SITE_URL=http://127.0.0.1:$web_port NUXT_PUBLIC_I18N_BASE_URL=http://127.0.0.1:$web_port \
  PORT=$web_port HOST=127.0.0.1 node web/.output/server/index.mjs >"$work/web.log" 2>&1 &
pids+=($!)
sleep "${CAPTURES_WAIT:-170}"

echo "captures…"
node scripts/captures/captures.mjs "http://127.0.0.1:$web_port" "$admin" "$password" "http://$API_ADDR" "$API_KEY" "$chrome" "$@"
# Les PNG de la documentation passent en couleurs indexées (256, sans tramage) : même netteté du texte, deux à trois fois plus légers.
python3 -I scripts/captures/optimise.py docs/captures
