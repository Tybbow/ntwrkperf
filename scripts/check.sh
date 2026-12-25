#!/usr/bin/env bash
# Contrôles de ntwrkperf, les mêmes en local et dans la CI (.github/workflows/ci.yml) :
#   formatage et vet Go, tests Go avec -race sur une vraie base PostgreSQL, contrat JSON, tests web, typage strict, construction.
#
#   scripts/check.sh              tout ; sans TEST_DATABASE_URL, démarre une base jetable (Docker, postgres:17-alpine)
#   scripts/check.sh --go         seulement Go
#   scripts/check.sh --web        seulement le web
#   TEST_DATABASE_URL=postgres://… scripts/check.sh   une base de test existante (jamais celle de production : les tests y
#                                 écrivent et y suppriment des lignes)
#
# Un test Go qui s'ignore faute de base fait échouer le script : un test SQL ignoré n'est pas un test réussi.
set -euo pipefail
cd "$(dirname "$0")/.."
what=${1:-all}

step() { printf '\n== %s\n' "$*"; }

if [[ $what == all || $what == --go ]]; then
  step "gofmt"
  bad=$(gofmt -l cmd internal)
  if [[ -n $bad ]]; then echo "fichiers mal formatés :"; echo "$bad"; exit 1; fi
  step "go vet"
  go vet ./...

  if [[ -z ${TEST_DATABASE_URL:-} ]]; then
    step "base PostgreSQL jetable (Docker)"
    name=ntwrkperf-check-$$
    docker run --rm -d --name "$name" -e POSTGRES_USER=ci -e POSTGRES_PASSWORD=ci -e POSTGRES_DB=ci -p 127.0.0.1::5432 postgres:17-alpine >/dev/null
    trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
    port=$(docker port "$name" 5432/tcp | head -1 | sed 's/.*://')
    until docker exec "$name" pg_isready -U ci -d ci >/dev/null 2>&1; do sleep 1; done
    export TEST_DATABASE_URL="postgres://ci:ci@127.0.0.1:$port/ci?sslmode=disable"
  fi

  step "go test -race (les paquets partagent la base : -p 1)"
  log=$(mktemp)
  if ! go test -p 1 -race -count=1 -v ./... >"$log" 2>&1; then
    grep -A8 -E '^(--- FAIL|FAIL|panic)|_test.go:[0-9]+' "$log" | head -60
    rm -f "$log"
    exit 1
  fi
  grep -E '^ok|^\?' "$log" | sed 's/^/  /'
  skipped=$(grep -cE '^\s*--- SKIP' "$log" || true)
  rm -f "$log"
  if [[ $skipped -gt 0 ]]; then echo "$skipped test(s) ignoré(s) alors qu'une base est fournie"; exit 1; fi
fi

if [[ $what == all || $what == --web ]]; then
  cd web
  step "npm ci (verrou du dépôt)"
  npm ci --no-audit --no-fund
  step "tests web (dont le contrat JSON et les scripts de rapport)"
  npm test
  step "typage (nuxi typecheck, puis strict : variables et paramètres inutilisés)"
  npm run typecheck
  npx vue-tsc --noEmit --noUnusedLocals --noUnusedParameters -p .nuxt/tsconfig.app.json
  step "construction"
  NODE_OPTIONS=--max-old-space-size=1800 npx nuxi build
fi
step "tout est vert"
