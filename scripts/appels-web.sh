#!/usr/bin/env bash
# Compte, dans un vrai navigateur, les appels à l'API de chaque écran et action, rendu serveur compris (voir docs/vitesse.md).
# Échoue si un appel sans consommateur ou un appel en double revient.
#
#   API_KEY=… scripts/appels-web.sh <adresse de l'API> [--rapide] [scénario…]
#
# Prérequis : une API démarrée sur une base de TEST (jamais celle de production), avec au moins une URL mesurée et un groupe ;
# le site construit (cd web && npx nuxi build) ; Chrome ou Chromium (variable CHROME, sinon le Chrome sans écran de Puppeteer
# s'il est dans ~/.cache/puppeteer). Le script lance un relais compteur (scripts/compteur-api.py) devant l'API et le site devant
# le relais, sur des ports libres, puis les arrête : rien d'autre n'est touché.
set -euo pipefail
cd "$(dirname "$0")/.."
api=${1:?adresse de l API, par exemple http://127.0.0.1:8080}
shift
: "${API_KEY:?API_KEY : la clé de l API}"
chrome=${CHROME:-$(ls -d "$HOME"/.cache/puppeteer/chrome-headless-shell/*/chrome-headless-shell-*/chrome-headless-shell 2>/dev/null | tail -1)}
[[ -x $chrome ]] || { echo "Chrome introuvable : CHROME=/chemin/vers/chrome"; exit 1; }
[[ -f web/.output/server/index.mjs ]] || { echo "site non construit : cd web && npx nuxi build"; exit 1; }
free_port() { python3 -I -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }
relay_port=$(free_port) web_port=$(free_port)
work=$(mktemp -d)
journal=$work/appels.jsonl delais=$work/delais.json
echo '{}' >"$delais"
pids=()
stop() { kill "${pids[@]}" 2>/dev/null || true; }
trap stop EXIT
python3 -I scripts/compteur-api.py "$relay_port" "$api" "$journal" "$delais" &
pids+=($!)
NUXT_API_BASE=http://127.0.0.1:$relay_port NUXT_API_KEY=$API_KEY NUXT_ADMIN_PATH=appels-web-$RANDOM$RANDOM \
  NUXT_ADMIN_PASSWORD=$(python3 -I -c 'import secrets; print(secrets.token_hex(16))') \
  NUXT_PUBLIC_SITE_URL=http://127.0.0.1:$web_port NUXT_PUBLIC_I18N_BASE_URL=http://127.0.0.1:$web_port \
  PORT=$web_port HOST=127.0.0.1 node web/.output/server/index.mjs >"$work/site.log" 2>&1 &
pids+=($!)
for _ in $(seq 50); do curl -s -o /dev/null "http://127.0.0.1:$web_port/" && break; sleep 0.2; done
echo "journal des appels : $journal"
node scripts/appels-web.mjs "http://127.0.0.1:$web_port" "$journal" "$delais" "$chrome" "$@"
