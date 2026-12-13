#!/bin/sh
# Installation de ntwrkperf : crée le fichier .env (secrets tirés au hasard), démarre les conteneurs et règle le mode
# du site. Relançable sans risque : un .env existant n'est jamais écrasé, seuls les secrets vides peuvent être complétés.
#
#   ./install.sh               questions, création du .env, démarrage
#   ./install.sh --no-start    crée ou complète le .env sans rien démarrer (alias : --sans-demarrage)
#
# Les secrets ne passent jamais en argument d'une commande (ils seraient visibles avec ps) et le .env n'est lisible
# que par son propriétaire (droits 600).
set -eu

cd "$(dirname "$0")"

START=1
for arg in "$@"; do
  case "$arg" in
    --no-start | --sans-demarrage) START=0 ;;
    -h | --help)
      sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "option inconnue / unknown option: $arg" >&2
      exit 2
      ;;
  esac
done

case "${LC_ALL:-${LC_MESSAGES:-${LANG:-}}}" in
  fr*) L=fr ;;
  *) L=en ;;
esac

# say "texte français" "English text"
say() {
  if [ "$L" = fr ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi
}

# ask "question" "question" [défaut] : la réponse est dans REPLY.
ask() {
  if [ "$L" = fr ]; then printf '%s ' "$1"; else printf '%s ' "$2"; fi
  IFS= read -r REPLY || input_ended
  if [ -z "$REPLY" ]; then REPLY=${3:-}; fi
}

# Fin de l'entrée sans réponse (script lancé sans terminal) : arrêt, plutôt qu'une question reposée sans fin.
input_ended() {
  if [ -z "${REPLY:-}" ]; then
    printf '\n'
    say "Entrée interrompue : installation arrêtée." "Input ended: installation stopped."
    exit 1
  fi
}

# ask_secret "question" "question" : saisie sans écho, la réponse est dans REPLY.
ask_secret() {
  if [ "$L" = fr ]; then printf '%s ' "$1"; else printf '%s ' "$2"; fi
  if [ -t 0 ]; then
    trap 'stty echo; exit 130' INT TERM
    stty -echo
  fi
  IFS= read -r REPLY || { [ ! -t 0 ] || stty echo; input_ended; }
  if [ -t 0 ]; then
    stty echo
    trap - INT TERM
    printf '\n'
  fi
}

yes_answer() {
  case "$1" in [oOyY]*) return 0 ;; *) return 1 ;; esac
}

# rand <longueur> [caractères] : tirage dans /dev/urandom.
rand() {
  LC_ALL=C tr -dc "${2:-A-Za-z0-9}" </dev/urandom | head -c "$1"
}

# value_of CLÉ : valeur dans le .env (sans les guillemets), vide si absente.
value_of() {
  v=$(sed -n "s/^$1=//p" .env | tail -n 1)
  v=${v#\'}
  v=${v%\'}
  v=${v#\"}
  v=${v%\"}
  printf '%s' "$v"
}

# set_key CLÉ : écrit la valeur de la variable d'environnement NP_VALUE dans le .env (remplace la ligne ou l'ajoute).
set_key() {
  umask 077
  NP_KEY=$1 awk '
    BEGIN { k = ENVIRON["NP_KEY"]; done = 0 }
    index($0, k "=") == 1 { print k "=\047" ENVIRON["NP_VALUE"] "\047"; done = 1; next }
    { print }
    END { if (!done) print k "=\047" ENVIRON["NP_VALUE"] "\047" }
  ' .env >.env.tmp
  mv .env.tmp .env
}

# Adresses déjà prises par une page du site (voir web/server/utils/adminCore.ts).
RESERVED=" api domains domaines monitors incidents documentation abonnement parametres fonts captures robots sitemap favicon nuxt a-propos rapport cgu confidentialite mentions-legales compte connexion inscription invitation mes-urls mes-abonnements notifications "

valid_admin_path() {
  printf '%s' "$1" | grep -Eq '^[a-z0-9][a-z0-9_-]{5,39}$' || return 1
  case "$RESERVED" in *" $1 "*) return 1 ;; esac
  return 0
}

DOCKER=1
if ! command -v docker >/dev/null 2>&1 || ! docker compose version >/dev/null 2>&1; then
  DOCKER=0
  if [ "$START" = 1 ]; then
    say "Docker ou Docker Compose est introuvable : le fichier .env sera créé, mais rien ne sera démarré." \
      "Docker or Docker Compose was not found: the .env file will be created, but nothing will be started."
    START=0
  fi
fi

say "" ""
say "Installation de ntwrkperf" "ntwrkperf installation"
say "" ""

NEW=0
MODE=''
GENERATED_ADMIN_PASSWORD=''

if [ -f .env ]; then
  say "Un fichier .env existe déjà : ses valeurs sont gardées telles quelles." \
    "A .env file already exists: its values are kept as they are."
  missing=''
  for k in SECRETS_KEY PASSWORD_PEPPER; do
    if [ -z "$(value_of "$k")" ]; then missing="$missing $k"; fi
  done
  if [ -n "$missing" ]; then
    say "Secrets vides :$missing. SECRETS_KEY chiffre les identifiants et les mots de passe enregistrés dans l'administration, PASSWORD_PEPPER active les comptes." \
      "Empty secrets:$missing. SECRETS_KEY encrypts the credentials and passwords saved in the administration, PASSWORD_PEPPER enables accounts."
    ask "Les générer et les ajouter au .env ? Les autres valeurs ne changent pas. [o/N]" \
      "Generate them and add them to .env? The other values do not change. [y/N]" n
    if yes_answer "$REPLY"; then
      for k in $missing; do
        NP_VALUE=$(rand 32)
        export NP_VALUE
        set_key "$k"
      done
      unset NP_VALUE
      say "Ajoutés :$missing. Gardez une copie du .env en lieu sûr." "Added:$missing. Keep a copy of .env in a safe place."
    fi
  fi
else
  NEW=1
  if [ ! -f .env.example ]; then
    say "Fichier .env.example introuvable : lancez ce script depuis le dossier de ntwrkperf." \
      "File .env.example not found: run this script from the ntwrkperf folder."
    exit 1
  fi

  say "Mode du site :" "Site mode:"
  say "  1) Interne : lecture libre sans compte, pour un réseau d'entreprise (défaut)" \
    "  1) Internal: open reading without an account, for a company network (default)"
  say "  2) Public : page de présentation, site ouvert à tous sur Internet" \
    "  2) Public: presentation page, site open to everyone on the Internet"
  say "  3) Privé : connexion obligatoire, chacun ne voit que son périmètre" \
    "  3) Private: login required, everyone sees only their own scope"
  while :; do
    ask "Choix [1] :" "Choice [1]:" 1
    case "$REPLY" in
      1) MODE=internal; break ;;
      2) MODE=public; break ;;
      3) MODE=private; break ;;
    esac
  done

  PUBLIC_URL=''
  while :; do
    if [ "$MODE" = public ]; then
      ask "Adresse publique du site (ex. https://monitoring.exemple.com) :" \
        "Public address of the site (e.g. https://monitoring.example.com):"
    else
      ask "Adresse publique du site, pour les liens des mails (Entrée : http://localhost:3000) :" \
        "Public address of the site, for links in emails (Enter: http://localhost:3000):"
    fi
    PUBLIC_URL=${REPLY%/}
    case "$PUBLIC_URL" in
      '') [ "$MODE" = public ] || break ;;
      http://* | https://*)
        case "$PUBLIC_URL" in *" "* | *"'"*) ;; *) break ;; esac
        ;;
    esac
    say "Adresse attendue : http://… ou https://…, sans espace." "Expected address: http://… or https://…, without spaces."
  done

  ADMIN_PATH=''
  ADMIN_PASSWORD=''
  POSTGRES_PASSWORD=''

  # Une base déjà créée garde son mot de passe : un nouveau .env doit reprendre l'ancien.
  project=$(basename "$PWD" | tr 'A-Z' 'a-z' | tr -cd 'a-z0-9_-')
  if [ "$DOCKER" = 1 ] && docker volume inspect "${project}_pgdata" >/dev/null 2>&1; then
    say "Une base de données existe déjà (volume ${project}_pgdata). Son mot de passe ne change pas avec le .env." \
      "A database already exists (volume ${project}_pgdata). Its password does not change with the .env file."
    ask_secret "Ancien POSTGRES_PASSWORD (Entrée : monitoring, l'ancien défaut) :" \
      "Previous POSTGRES_PASSWORD (Enter: monitoring, the former default):"
    POSTGRES_PASSWORD=${REPLY:-monitoring}
  fi

  ask "Saisir vous-même l'adresse secrète et les mots de passe de l'administration et de la base ? Sinon, ils sont tirés au hasard. [o/N]" \
    "Type the secret address and the passwords of the administration and the database yourself? Otherwise they are drawn at random. [y/N]" n
  if yes_answer "$REPLY"; then
    while :; do
      ask "Adresse secrète de l'administration, 6 à 40 caractères : minuscules, chiffres, - et _ (Entrée : au hasard) :" \
        "Secret address of the administration, 6 to 40 characters: lowercase letters, digits, - and _ (Enter: random):"
      if [ -z "$REPLY" ] || valid_admin_path "$REPLY"; then
        ADMIN_PATH=$REPLY
        break
      fi
      say "Adresse refusée : format incorrect, ou déjà prise par une page du site." \
        "Address refused: wrong format, or already used by a page of the site."
    done
    while :; do
      ask_secret "Mot de passe de l'administration, 12 caractères au moins, sans apostrophe (Entrée : au hasard) :" \
        "Administration password, at least 12 characters, no apostrophe (Enter: random):"
      first=$REPLY
      [ -n "$first" ] || break
      case "$first" in *"'"*)
        say "L'apostrophe n'est pas acceptée." "The apostrophe is not accepted."
        continue
        ;;
      esac
      if [ "${#first}" -lt 12 ]; then
        say "Trop court : 12 caractères au moins." "Too short: at least 12 characters."
        continue
      fi
      ask_secret "Confirmation :" "Confirm:"
      if [ "$REPLY" = "$first" ]; then
        ADMIN_PASSWORD=$first
        break
      fi
      say "Les deux saisies diffèrent." "The two entries differ."
    done
    if [ -z "$POSTGRES_PASSWORD" ]; then
      while :; do
        ask_secret "Mot de passe de la base, 12 caractères au moins : lettres, chiffres, . _ ~ - (Entrée : au hasard) :" \
          "Database password, at least 12 characters: letters, digits, . _ ~ - (Enter: random):"
        first=$REPLY
        [ -n "$first" ] || break
        if ! printf '%s' "$first" | grep -Eq '^[A-Za-z0-9._~-]{12,}$'; then
          say "Refusé : 12 caractères au moins, parmi lettres, chiffres, . _ ~ -" \
            "Refused: at least 12 characters, among letters, digits, . _ ~ -"
          continue
        fi
        ask_secret "Confirmation :" "Confirm:"
        if [ "$REPLY" = "$first" ]; then
          POSTGRES_PASSWORD=$first
          break
        fi
        say "Les deux saisies diffèrent." "The two entries differ."
      done
    fi
  fi
  unset first REPLY

  [ -n "$ADMIN_PATH" ] || ADMIN_PATH="admin-$(rand 10 'a-z0-9')"
  if [ -z "$ADMIN_PASSWORD" ]; then
    ADMIN_PASSWORD=$(rand 24)
    GENERATED_ADMIN_PASSWORD=$ADMIN_PASSWORD
  fi
  [ -n "$POSTGRES_PASSWORD" ] || POSTGRES_PASSWORD=$(rand 32)

  NP_API_KEY=$(rand 32)
  NP_SECRETS_KEY=$(rand 32)
  NP_PASSWORD_PEPPER=$(rand 32)
  NP_ADMIN_PATH=$ADMIN_PATH
  NP_ADMIN_PASSWORD=$ADMIN_PASSWORD
  NP_POSTGRES_PASSWORD=$POSTGRES_PASSWORD
  NP_PUBLIC_URL=$PUBLIC_URL
  NP_DATE=$(date '+%Y-%m-%d %H:%M')
  export NP_API_KEY NP_SECRETS_KEY NP_PASSWORD_PEPPER NP_ADMIN_PATH NP_ADMIN_PASSWORD NP_POSTGRES_PASSWORD NP_PUBLIC_URL NP_DATE

  umask 077
  awk '
    function put(k) { print k "=\047" ENVIRON["NP_" k] "\047" }
    NR == 1 { print "# Créé par install.sh le " ENVIRON["NP_DATE"] ". Gardez une copie de ce fichier en lieu sûr." }
    /^API_KEY=$/ { put("API_KEY"); next }
    /^ADMIN_PATH=$/ { put("ADMIN_PATH"); next }
    /^ADMIN_PASSWORD=$/ { put("ADMIN_PASSWORD"); next }
    /^POSTGRES_PASSWORD=$/ { put("POSTGRES_PASSWORD"); next }
    /^SECRETS_KEY=$/ { put("SECRETS_KEY"); next }
    /^PASSWORD_PEPPER=$/ { put("PASSWORD_PEPPER"); next }
    /^# PUBLIC_URL=/ { if (ENVIRON["NP_PUBLIC_URL"] != "") { put("PUBLIC_URL"); next } }
    { print }
  ' .env.example >.env.tmp
  for k in API_KEY ADMIN_PATH ADMIN_PASSWORD POSTGRES_PASSWORD SECRETS_KEY PASSWORD_PEPPER; do
    if ! grep -q "^$k='..*'$" .env.tmp; then
      rm -f .env.tmp
      say "Erreur : $k n'a pas pu être écrit dans le .env (.env.example modifié ?)." \
        "Error: $k could not be written to .env (.env.example modified?)."
      exit 1
    fi
  done
  mv .env.tmp .env
  chmod 600 .env
  unset NP_SECRETS_KEY NP_PASSWORD_PEPPER NP_ADMIN_PASSWORD NP_POSTGRES_PASSWORD
  say "Fichier .env créé (lisible par vous seul)." "File .env created (readable by you only)."
fi

if [ "$START" = 1 ]; then
  ask "Démarrer maintenant (docker compose up -d --build, quelques minutes la première fois) ? [O/n]" \
    "Start now (docker compose up -d --build, a few minutes the first time)? [Y/n]" o
  if ! yes_answer "$REPLY"; then START=0; fi
fi

if [ "$START" = 1 ]; then
  docker compose up -d --build
  if [ "$NEW" = 1 ]; then
    if ! command -v curl >/dev/null 2>&1; then
      say "curl est introuvable : choisissez le mode dans l'administration (Paramètres > Site public > Mode)." \
        "curl was not found: choose the mode in the administration (Paramètres > Site public > Mode)."
    else
      api="http://127.0.0.1:$(value_of API_PORT)"
      [ "$api" != "http://127.0.0.1:" ] || api="http://127.0.0.1:8080"
      ready=0
      i=0
      while [ "$i" -lt 90 ]; do
        if curl -fsS -o /dev/null "$api/health" 2>/dev/null; then
          ready=1
          break
        fi
        i=$((i + 1))
        sleep 2
      done
      case "$MODE" in
        public) body='{"presentation":true,"private":false}' ;;
        private) body='{"private":true}' ;;
        *) body='{"presentation":false,"private":false}' ;;
      esac
      # La clé passe par l'entrée standard de curl (-K -), pas par ses arguments.
      if [ "$ready" = 1 ] && printf 'header = "X-API-Key: %s"\n' "$NP_API_KEY" |
        curl -fsS -o /dev/null -K - -X PUT -H 'Content-Type: application/json' --data "$body" "$api/api/settings/site"; then
        say "Mode du site réglé." "Site mode set."
      else
        say "Le mode n'a pas pu être réglé (API pas encore prête ?) : choisissez-le dans l'administration (Paramètres > Site public > Mode)." \
          "The mode could not be set (API not ready yet?): choose it in the administration (Paramètres > Site public > Mode)."
      fi
    fi
  fi
fi
unset NP_API_KEY

site=${PUBLIC_URL:-$(value_of PUBLIC_URL)}
[ -n "$site" ] || site="http://localhost:$(value_of WEB_PORT)"
[ "$site" != "http://localhost:" ] || site="http://localhost:3000"

say "" ""
if [ "$NEW" = 1 ]; then
  say "Site : $site" "Site: $site"
  say "Administration : $site/$ADMIN_PATH" "Administration: $site/$ADMIN_PATH"
  if [ -n "$GENERATED_ADMIN_PASSWORD" ]; then
    say "Mot de passe de l'administration : $GENERATED_ADMIN_PASSWORD (affiché une seule fois, il est aussi dans le .env)" \
      "Administration password: $GENERATED_ADMIN_PASSWORD (shown only once, it is also in .env)"
  fi
  if [ "$MODE" = private ]; then
    say "Mode privé : créez les comptes dans l'administration (Paramètres > Système > Comptes)." \
      "Private mode: create the accounts in the administration (Paramètres > Système > Comptes)."
  fi
  say "Gardez une copie du fichier .env en lieu sûr : sans SECRETS_KEY et PASSWORD_PEPPER, les identifiants enregistrés et les mots de passe des comptes sont perdus." \
    "Keep a copy of the .env file in a safe place: without SECRETS_KEY and PASSWORD_PEPPER, the saved credentials and the account passwords are lost."
fi
say "Les alertes par mail se règlent dans l'administration : Paramètres > Notifications > Envoi des mails." \
  "Email alerts are set in the administration: Paramètres > Notifications > Envoi des mails."
if [ "$START" = 0 ]; then
  say "Pour démarrer : docker compose up -d --build" "To start: docker compose up -d --build"
fi
