-- Schéma PostgreSQL. Idempotent : exécuté à chaque démarrage (checker et API).

-- Un domaine = un nom d'hôte sans « www. » au début (example.com, api.example.com…).
CREATE TABLE IF NOT EXISTS domains (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT        NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Un monitor = une URL surveillée, rattachée à un domaine.
CREATE TABLE IF NOT EXISTS monitors (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    domain_id        BIGINT  NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    name             TEXT    NOT NULL,
    url              TEXT    NOT NULL,
    method           TEXT    NOT NULL DEFAULT 'GET',
    headers          JSONB   NOT NULL DEFAULT '{}',
    body             TEXT    NOT NULL DEFAULT '',
    interval_seconds INTEGER NOT NULL DEFAULT 300 CHECK (interval_seconds >= 5),
    timeout_seconds  INTEGER NOT NULL DEFAULT 10 CHECK (timeout_seconds > 0),
    expected_status  TEXT    NOT NULL DEFAULT '',     -- codes acceptés : 200,204 / 2xx / 200-299 ('' = tout 2xx/3xx)
    expected_body    TEXT    NOT NULL DEFAULT '',     -- texte à retrouver dans la réponse ('' = pas de test)
    max_body_bytes   BIGINT  NOT NULL DEFAULT 10485760,
    follow_redirects BOOLEAN NOT NULL DEFAULT true,
    enabled          BOOLEAN NOT NULL DEFAULT true,
    -- Alertes : seuils en ms par phase (NULL = phase non surveillée)
    alert_enabled     BOOLEAN NOT NULL DEFAULT true,
    failure_threshold INTEGER NOT NULL DEFAULT 3 CHECK (failure_threshold >= 1),
    max_dns_ms        DOUBLE PRECISION,
    max_connect_ms    DOUBLE PRECISION,   -- connexion TCP (SYN / SYN-ACK)
    max_tls_ms        DOUBLE PRECISION,   -- handshake SSL/TLS
    max_ttfb_ms       DOUBLE PRECISION,
    max_download_ms   DOUBLE PRECISION,
    max_total_ms      DOUBLE PRECISION,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_monitors_domain ON monitors(domain_id);

-- Les mesures brutes : une table partitionnée par jour (UTC). PostgreSQL range chaque mesure dans la partition de son jour
-- (checks_AAAAMMJJ), ne lit que celles de la période demandée, et la purge supprime un jour entier d'un coup au lieu de
-- millions de lignes. Les partitions sont créées à la demande et par avance (voir partition.go). Une table « checks »
-- ordinaire, celle des versions précédentes, est convertie au démarrage (migrateChecks).
CREATE SEQUENCE IF NOT EXISTS checks_seq;
CREATE TABLE IF NOT EXISTS checks (
    id          BIGINT      NOT NULL DEFAULT nextval('checks_seq'),
    monitor_id  BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    checked_at  TIMESTAMPTZ NOT NULL,
    success     BOOLEAN     NOT NULL,
    status_code INTEGER     NOT NULL DEFAULT 0,
    error       TEXT        NOT NULL DEFAULT '',
    dns_ms      DOUBLE PRECISION NOT NULL DEFAULT 0,
    connect_ms  DOUBLE PRECISION NOT NULL DEFAULT 0,
    tls_ms      DOUBLE PRECISION NOT NULL DEFAULT 0,
    ttfb_ms     DOUBLE PRECISION NOT NULL DEFAULT 0,
    download_ms DOUBLE PRECISION NOT NULL DEFAULT 0,
    total_ms    DOUBLE PRECISION NOT NULL DEFAULT 0,
    size_bytes  BIGINT      NOT NULL DEFAULT 0,
    tls_expiry  TIMESTAMPTZ,
    ip          TEXT        NOT NULL DEFAULT '',
    dns_server  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (id, checked_at)
) PARTITION BY RANGE (checked_at);
-- Index « couvrant » : les calculs sur 24 h (dispo, p95) et les derniers checks se lisent dans l'index
-- seul, sans toucher à la table (success et total_ms y sont inclus). Créé dans chaque partition.
CREATE INDEX IF NOT EXISTS idx_checks_monitor_time ON checks(monitor_id, checked_at DESC) INCLUDE (success, total_ms);

CREATE TABLE IF NOT EXISTS incidents (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id  BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    started_at  TIMESTAMPTZ NOT NULL,
    resolved_at TIMESTAMPTZ,
    last_error  TEXT        NOT NULL DEFAULT '',
    kind        TEXT        NOT NULL DEFAULT 'down'   -- down (échecs) ou slow (seuil de temps dépassé)
);
CREATE INDEX IF NOT EXISTS idx_incidents_monitor ON incidents(monitor_id, started_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_incidents_one_open ON incidents(monitor_id) WHERE resolved_at IS NULL;

-- Anciens canaux de notification (webhook…), jamais utilisés : remplacés par les abonnements par mail.
DROP TABLE IF EXISTS monitor_channels;
DROP TABLE IF EXISTS notification_channels;

-- Abonnés aux alertes par mail, une ligne par adresse. Une adresse ne reçoit aucune alerte tant qu'elle n'a pas
-- confirmé (lien envoyé par mail) : personne ne peut inscrire l'adresse d'un autre. Le jeton sert aux liens de
-- confirmation et de désabonnement des mails ; l'API ne le renvoie jamais.
CREATE TABLE IF NOT EXISTS subscribers (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email        TEXT        NOT NULL UNIQUE,              -- en minuscules
    token        TEXT        NOT NULL UNIQUE,
    all_domains  BOOLEAN     NOT NULL DEFAULT false,       -- alertes de tous les domaines, présents et futurs
    confirmed_at TIMESTAMPTZ,
    invited_at   TIMESTAMPTZ NOT NULL DEFAULT now(),       -- dernier mail de confirmation (limite les renvois)
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Langue des mails de l'abonné (celle de la page où il s'est abonné, qu'il change sur la page de ses alertes). Vide :
-- la langue par défaut du site.
ALTER TABLE subscribers ADD COLUMN IF NOT EXISTS language TEXT NOT NULL DEFAULT '';

-- Domaines suivis par un abonné. Un domaine supprimé (avec sa dernière URL) emporte ses abonnements.
CREATE TABLE IF NOT EXISTS subscriptions (
    subscriber_id BIGINT      NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE,
    domain_id     BIGINT      NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (subscriber_id, domain_id)
);
CREATE INDEX IF NOT EXISTS idx_subscriptions_domain ON subscriptions(domain_id); -- suppression d'un domaine

-- Groupes de domaines : un nom, et les domaines qu'il réunit. Un domaine peut être dans plusieurs groupes. Les groupes
-- servent à filtrer la liste des domaines. Supprimer un groupe ou un domaine ne supprime jamais l'autre.
CREATE TABLE IF NOT EXISTS domain_groups (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS domain_groups_name_key ON domain_groups (lower(name));
CREATE TABLE IF NOT EXISTS domain_group_members (
    group_id  BIGINT NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    domain_id BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, domain_id)
);
CREATE INDEX IF NOT EXISTS idx_domain_group_members_domain ON domain_group_members(domain_id); -- suppression d'un domaine

-- Alertes d'un groupe : une règle pour dire quand un domaine est touché (une de ses URL, ou toutes : any / all) et une
-- pour dire quand le groupe l'est (un de ses domaines, ou tous), pour les pannes et pour les lenteurs.
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS alert_down       BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS alert_slow       BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS down_domain_rule TEXT    NOT NULL DEFAULT 'any';
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS down_group_rule  TEXT    NOT NULL DEFAULT 'any';
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS slow_domain_rule TEXT    NOT NULL DEFAULT 'any';
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS slow_group_rule  TEXT    NOT NULL DEFAULT 'any';

-- Sous-groupes : un groupe peut en contenir d'autres, sur trois niveaux au plus (vérifié à l'écriture, SetGroupParent).
-- Supprimer un groupe remonte ses sous-groupes au premier niveau. Les domaines d'un groupe comprennent ceux de ses
-- sous-groupes (domain_group_all_members) : filtre de la liste, périmètre des comptes, décomptes. Pour ses règles ET / OU,
-- chaque sous-groupe compte comme un membre, avec son propre état. domain_group_tree : chaque groupe avec lui-même et
-- ses descendants (ancestor_id contient group_id).
ALTER TABLE domain_groups ADD COLUMN IF NOT EXISTS parent_id BIGINT REFERENCES domain_groups(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_domain_groups_parent ON domain_groups(parent_id);
CREATE OR REPLACE VIEW domain_group_tree AS
    WITH RECURSIVE t(ancestor_id, group_id, depth) AS (
        SELECT id, id, 0 FROM domain_groups
        UNION ALL
        SELECT t.ancestor_id, g.id, t.depth + 1 FROM t JOIN domain_groups g ON g.parent_id = t.group_id WHERE t.depth < 5
    )
    SELECT ancestor_id, group_id FROM t;
CREATE OR REPLACE VIEW domain_group_all_members AS
    SELECT DISTINCT t.ancestor_id AS group_id, m.domain_id
    FROM domain_group_tree t JOIN domain_group_members m ON m.group_id = t.group_id;

-- Incidents de groupe : un seul ouvert à la fois par groupe (panne ou lenteur). À part de incidents, dont chaque ligne
-- appartient à une URL. Un domaine ou un groupe supprimé emporte ses incidents.
CREATE TABLE IF NOT EXISTS group_incidents (
    id                   BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id             BIGINT      NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    kind                 TEXT        NOT NULL,           -- down ou slow
    started_at           TIMESTAMPTZ NOT NULL,
    resolved_at          TIMESTAMPTZ,
    detail               TEXT        NOT NULL DEFAULT '', -- les domaines touchés, mis à jour tant que l'incident dure
    opened_notified_at   TIMESTAMPTZ,
    resolved_notified_at TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_group_incidents_one_open ON group_incidents(group_id) WHERE resolved_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_group_incidents_started ON group_incidents(started_at DESC);

-- Dépendances fonctionnelles entre groupes (2.5.6) : group_id dépend de depends_on (« A → B »). Une couche d'affichage de la
-- carte : elle ne change ni l'état d'un groupe, ni ses alertes, ni ses incidents. Retour arrière : une version antérieure
-- l'ignore (DROP TABLE group_dependencies pour l'effacer). Un groupe supprimé emporte ses dépendances.
CREATE TABLE IF NOT EXISTS group_dependencies (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id   BIGINT      NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    depends_on BIGINT      NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    label      TEXT        NOT NULL DEFAULT '',
    required   BOOLEAN     NOT NULL DEFAULT true,  -- indispensable, ou facultative
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT group_dependencies_not_self CHECK (group_id <> depends_on),
    CONSTRAINT group_dependencies_once UNIQUE (group_id, depends_on)
);
CREATE INDEX IF NOT EXISTS idx_group_dependencies_on ON group_dependencies(depends_on); -- suppression d'un groupe

-- Abonnés par mail à un groupe : ils reçoivent les incidents du groupe (pas ceux de chaque URL de ses domaines).
CREATE TABLE IF NOT EXISTS subscriber_groups (
    subscriber_id BIGINT      NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE,
    group_id      BIGINT      NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (subscriber_id, group_id)
);
CREATE INDEX IF NOT EXISTS idx_subscriber_groups_group ON subscriber_groups(group_id);

-- Ce qu'un administrateur a autorisé pour une adresse, par abonnement. Un abonnement n'est pas une permission : à chaque envoi,
-- les droits du moment décident (voir db/subscriber_rights.go). Ces colonnes ne servent que là où l'adresse n'a pas de droit à
-- elle : une adresse sans compte en mode privé, par exemple. Les abonnements d'avant ces colonnes n'ont aucune autorisation.
ALTER TABLE subscribers       ADD COLUMN IF NOT EXISTS all_granted BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE subscriptions     ADD COLUMN IF NOT EXISTS granted     BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE subscriber_groups ADD COLUMN IF NOT EXISTS granted     BOOLEAN NOT NULL DEFAULT false;

-- Icône (favicon) d'un domaine, pour la vue « Favicons ». À part de domains : la liste des domaines, lue toutes les
-- 30 s, ne touche jamais aux images. Une ligne sans image (data NULL) signifie « recherchée, rien trouvé ».
CREATE TABLE IF NOT EXISTS domain_icons (
    domain_id    BIGINT      PRIMARY KEY REFERENCES domains(id) ON DELETE CASCADE,
    url          TEXT        NOT NULL DEFAULT '',     -- adresse de l'image, trouvée sur le site ou saisie
    manual       BOOLEAN     NOT NULL DEFAULT false,  -- saisie à la main : jamais remplacée par la recherche automatique
    content_type TEXT        NOT NULL DEFAULT '',
    data         BYTEA,
    checked_at   TIMESTAMPTZ NOT NULL DEFAULT now(),  -- dernière recherche
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()   -- dernier changement de l'image
);

-- Réglages de l'application (clé / valeur), modifiés depuis l'espace d'administration.
-- presentation = 'true' : la page d'accueil du site est la page de présentation (mode public) ;
-- absent ou 'false' : l'accueil est la liste des domaines (mode interne).
CREATE TABLE IF NOT EXISTS app_settings (
    key        TEXT        PRIMARY KEY,
    value      TEXT        NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Identifiants (Basic, Bearer, en-tête) réutilisables par plusieurs URL. La valeur secrète est chiffrée par l'application
-- (AES-256-GCM, clé SECRETS_KEY) : la base seule ne la livre pas.
CREATE TABLE IF NOT EXISTS credentials (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        TEXT        NOT NULL UNIQUE,
    kind        TEXT        NOT NULL CHECK (kind IN ('basic', 'bearer', 'header')),
    header_name TEXT        NOT NULL DEFAULT '',   -- kind = header
    username    TEXT        NOT NULL DEFAULT '',   -- kind = basic
    secret      BYTEA       NOT NULL,              -- mot de passe, jeton ou valeur de l'en-tête, chiffré
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Page d'accueil d'un domaine : la page dont la disponibilité représente celle du site. Une seule par domaine.
-- À la création de la colonne (une fois), les pages déjà nommées « Accueil » sont reprises ; à défaut, la page à la
-- racine du site. Le verrou évite que l'API et le checker, démarrés ensemble, fassent ce travail deux fois.
DO $$
BEGIN
    PERFORM pg_advisory_xact_lock(7305001);
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'monitors' AND column_name = 'is_home') THEN
        ALTER TABLE monitors ADD COLUMN is_home BOOLEAN NOT NULL DEFAULT false;
        UPDATE monitors m SET is_home = true FROM (
            SELECT DISTINCT ON (domain_id) id FROM monitors
            WHERE name ~* '^accueil' OR url ~ '^https?://[^/?#]+/?([?#].*)?$'
            ORDER BY domain_id, (name ~* '^accueil') DESC, (url ~ '^https?://[^/?#]+/?([?#].*)?$') DESC, id
        ) pick WHERE m.id = pick.id;
    END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS idx_monitors_one_home ON monitors(domain_id) WHERE is_home;

-- Réglages de la requête et vérifications de la réponse (version 1.6).
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS body_type         TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS browser_headers   BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS target_ip         TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS ip_version        TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS insecure_tls      BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS credential_id     BIGINT  REFERENCES credentials(id) ON DELETE RESTRICT;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS body_not_contains TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS body_regex        TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS json_checks       TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS expected_headers  TEXT    NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_monitors_credential ON monitors(credential_id) WHERE credential_id IS NOT NULL;

-- Le code attendu devient une liste (200,204 ou 2xx) : l'ancien nombre est repris tel quel, 0 devient vide.
DO $$
BEGIN
    PERFORM pg_advisory_xact_lock(7305002);
    IF EXISTS (SELECT 1 FROM information_schema.columns
               WHERE table_name = 'monitors' AND column_name = 'expected_status' AND data_type = 'integer') THEN
        ALTER TABLE monitors ALTER COLUMN expected_status DROP DEFAULT;
        ALTER TABLE monitors ALTER COLUMN expected_status TYPE TEXT USING CASE WHEN expected_status = 0 THEN '' ELSE expected_status::text END;
        ALTER TABLE monitors ALTER COLUMN expected_status SET DEFAULT '';
    END IF;
END $$;

-- Mise à niveau d'une base créée avec une version précédente du schéma.
ALTER TABLE monitors ALTER COLUMN interval_seconds SET DEFAULT 300;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS expected_body     TEXT    NOT NULL DEFAULT '';
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS alert_enabled     BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS failure_threshold INTEGER NOT NULL DEFAULT 3;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS max_dns_ms        DOUBLE PRECISION;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS max_connect_ms    DOUBLE PRECISION;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS max_tls_ms        DOUBLE PRECISION;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS max_ttfb_ms       DOUBLE PRECISION;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS max_download_ms   DOUBLE PRECISION;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS max_total_ms      DOUBLE PRECISION;
ALTER TABLE checks   ADD COLUMN IF NOT EXISTS ip                TEXT    NOT NULL DEFAULT '';
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS kind              TEXT    NOT NULL DEFAULT 'down';
ALTER TABLE checks   ADD COLUMN IF NOT EXISTS dns_server        TEXT    NOT NULL DEFAULT '';

-- Un index créé avec l'ancienne définition (sans INCLUDE) est remplacé par le nouveau.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_index i JOIN pg_class c ON c.oid = i.indexrelid
               WHERE c.relname = 'idx_checks_monitor_time' AND i.indnkeyatts = i.indnatts) THEN
        DROP INDEX idx_checks_monitor_time;
        CREATE INDEX idx_checks_monitor_time ON checks(monitor_id, checked_at DESC) INCLUDE (success, total_ms);
    END IF;
END $$;

-- Le « www. » n'est plus pris en compte dans le nom d'un domaine : on renomme ou on fusionne les anciens domaines.
DO $$
DECLARE d RECORD; t BIGINT;
BEGIN
    FOR d IN SELECT id, substr(name, 5) AS short FROM domains WHERE name LIKE 'www.%' AND position('.' IN substr(name, 5)) > 0 LOOP
        SELECT id INTO t FROM domains WHERE name = d.short;
        IF t IS NULL THEN
            UPDATE domains SET name = d.short WHERE id = d.id;
        ELSE
            UPDATE monitors SET domain_id = t WHERE domain_id = d.id;
            DELETE FROM domains WHERE id = d.id;
        END IF;
    END LOOP;
END $$;

-- Mails d'alerte : moment où l'ouverture et la fermeture d'un incident ont été traitées (NULL = à traiter). Les
-- incidents antérieurs aux mails sont marqués traités : la valeur par défaut ne sert qu'à l'ajout de la colonne.
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS opened_notified_at TIMESTAMPTZ DEFAULT now();
ALTER TABLE incidents ALTER COLUMN opened_notified_at DROP DEFAULT;
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS resolved_notified_at TIMESTAMPTZ DEFAULT now();
ALTER TABLE incidents ALTER COLUMN resolved_notified_at DROP DEFAULT;
CREATE INDEX IF NOT EXISTS idx_incidents_to_notify ON incidents(id)
    WHERE opened_notified_at IS NULL OR (resolved_at IS NOT NULL AND resolved_notified_at IS NULL);

-- Pages gardées (version 1.8) : ce que le serveur a répondu (en-têtes et corps, compressés en gzip), pour voir après coup
-- une page d'erreur ou de maintenance. Une requête en échec garde sa page autant que la mesure. Les requêtes réussies ne
-- gardent la leur que pour une URL qui le demande (trace_all) et plus brièvement (voir les réglages).
CREATE TABLE IF NOT EXISTS check_traces (
    check_id   BIGINT      PRIMARY KEY,           -- la mesure (checks.id) : pas de clé étrangère, la table checks est partitionnée
    checked_at TIMESTAMPTZ NOT NULL,
    success    BOOLEAN     NOT NULL,
    size_bytes INTEGER     NOT NULL,           -- taille de la page avant compression, en octets
    truncated  BOOLEAN     NOT NULL DEFAULT false,
    data       BYTEA       NOT NULL
);
-- Déjà compressé en gzip : PostgreSQL n'a pas à le compresser une seconde fois.
ALTER TABLE check_traces ALTER COLUMN data SET STORAGE EXTERNAL;
CREATE INDEX IF NOT EXISTS idx_check_traces_time ON check_traces USING brin(checked_at);
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS trace_all BOOLEAN NOT NULL DEFAULT false;

-- Canaux d'alerte (version 1.8) : webhook, Slack, Discord, Teams, Telegram, ntfy. L'adresse et les jetons sont chiffrés
-- dans config (SECRETS_KEY) ; hint ne garde que le nom du serveur, pour reconnaître la destination dans la liste.
CREATE TABLE IF NOT EXISTS channels (
    id              BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name            TEXT        NOT NULL,
    kind            TEXT        NOT NULL,
    config          BYTEA       NOT NULL,
    hint            TEXT        NOT NULL DEFAULT '',
    enabled         BOOLEAN     NOT NULL DEFAULT true,
    all_domains     BOOLEAN     NOT NULL DEFAULT true,
    last_attempt_at TIMESTAMPTZ,
    last_sent_at    TIMESTAMPTZ,
    last_error      TEXT        NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS channels_name_key ON channels (lower(name));
-- Domaines suivis par un canal qui n'a pas « tous les domaines ».
CREATE TABLE IF NOT EXISTS channel_domains (
    channel_id BIGINT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    domain_id  BIGINT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    PRIMARY KEY (channel_id, domain_id)
);
-- Ce que chaque canal a déjà reçu (event : open ou resolve) : un envoi qui échoue est retenté sans jamais doubler un message.
CREATE TABLE IF NOT EXISTS channel_deliveries (
    channel_id  BIGINT      NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    incident_id BIGINT      NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    event       TEXT        NOT NULL,
    sent_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_id, incident_id, event)
);

-- Alertes de lenteur et de certificat, maintenance, référence automatique (version 1.8).
-- alert_slow : alerter aussi les lenteurs de cette URL (les pannes ont alert_enabled).
-- maintenance_word : un mot dont la présence dans la réponse met l'URL « en maintenance » : ni incident ni alerte.
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS alert_slow       BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS maintenance_word TEXT    NOT NULL DEFAULT '';
ALTER TABLE checks   ADD COLUMN IF NOT EXISTS maintenance      BOOLEAN NOT NULL DEFAULT false;
-- Proxy de sortie : proxy_ms est le temps de réponse du proxy à la demande CONNECT (HTTPS), après la connexion TCP qui, elle, reste
-- dans connect_ms. via_proxy : la mesure est passée par un proxy (le DNS et l'adresse notés sont alors ceux du proxy).
ALTER TABLE checks   ADD COLUMN IF NOT EXISTS proxy_ms          DOUBLE PRECISION NOT NULL DEFAULT 0;
ALTER TABLE checks   ADD COLUMN IF NOT EXISTS via_proxy         BOOLEAN NOT NULL DEFAULT false;

-- Temps habituel d'une URL (médiane et p95 des requêtes réussies des 7 derniers jours), recalculé chaque heure pour les
-- URL qui alertent sur les lenteurs. first_at : la plus ancienne mesure retenue (24 h d'apprentissage).
CREATE TABLE IF NOT EXISTS monitor_baselines (
    monitor_id  BIGINT           PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
    computed_at TIMESTAMPTZ      NOT NULL DEFAULT now(),
    first_at    TIMESTAMPTZ      NOT NULL,
    samples     INTEGER          NOT NULL,
    p50_ms      DOUBLE PRECISION NOT NULL,
    p95_ms      DOUBLE PRECISION NOT NULL
);

-- Alertes d'expiration de certificat : une par domaine, par certificat (sa date de fin) et par niveau (warn : orange,
-- crit : rouge), portée par une des URL qui le rencontrent. Un certificat renouvelé a une autre date de fin : il redéclenche
-- ses alertes.
CREATE TABLE IF NOT EXISTS cert_alerts (
    id          BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id  BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    not_after   TIMESTAMPTZ NOT NULL,
    level       TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    notified_at TIMESTAMPTZ,
    UNIQUE (monitor_id, not_after, level)
);
CREATE INDEX IF NOT EXISTS idx_cert_alerts_pending ON cert_alerts(id) WHERE notified_at IS NULL;
CREATE TABLE IF NOT EXISTS channel_cert_deliveries (
    channel_id    BIGINT      NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    cert_alert_id BIGINT      NOT NULL REFERENCES cert_alerts(id) ON DELETE CASCADE,
    sent_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_id, cert_alert_id)
);

-- Cumuls des mesures : une ligne par URL et par heure (checks_hourly), ou par jour (checks_daily), calculés depuis les
-- mesures brutes une fois la tranche terminée. Ils prennent le relais des mesures brutes quand celles-ci sont purgées.
-- measured : requêtes mesurées (réussies, ou en échec avec une durée relevée) ; les moyennes ne portent que sur elles.
CREATE TABLE IF NOT EXISTS checks_hourly (
    monitor_id      BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    t               TIMESTAMPTZ NOT NULL,
    checks          INTEGER     NOT NULL,
    successes       INTEGER     NOT NULL,
    measured        INTEGER     NOT NULL,
    violations      INTEGER     NOT NULL,
    avg_dns_ms      DOUBLE PRECISION,
    avg_connect_ms  DOUBLE PRECISION,
    avg_tls_ms      DOUBLE PRECISION,
    avg_ttfb_ms     DOUBLE PRECISION,
    avg_download_ms DOUBLE PRECISION,
    avg_total_ms    DOUBLE PRECISION,
    p95_total_ms    DOUBLE PRECISION,
    trim_mean_ms    DOUBLE PRECISION,
    min_total_ms    DOUBLE PRECISION,
    max_total_ms    DOUBLE PRECISION,
    avg_size_bytes  DOUBLE PRECISION,
    PRIMARY KEY (monitor_id, t)
);
CREATE INDEX IF NOT EXISTS idx_checks_hourly_t ON checks_hourly(t);
CREATE TABLE IF NOT EXISTS checks_daily (
    monitor_id      BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    t               TIMESTAMPTZ NOT NULL,
    checks          INTEGER     NOT NULL,
    successes       INTEGER     NOT NULL,
    measured        INTEGER     NOT NULL,
    violations      INTEGER     NOT NULL,
    avg_dns_ms      DOUBLE PRECISION,
    avg_connect_ms  DOUBLE PRECISION,
    avg_tls_ms      DOUBLE PRECISION,
    avg_ttfb_ms     DOUBLE PRECISION,
    avg_download_ms DOUBLE PRECISION,
    avg_total_ms    DOUBLE PRECISION,
    p95_total_ms    DOUBLE PRECISION,
    trim_mean_ms    DOUBLE PRECISION,
    min_total_ms    DOUBLE PRECISION,
    max_total_ms    DOUBLE PRECISION,
    avg_size_bytes  DOUBLE PRECISION,
    PRIMARY KEY (monitor_id, t)
);
CREATE INDEX IF NOT EXISTS idx_checks_daily_t ON checks_daily(t);
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS avg_proxy_ms DOUBLE PRECISION;
ALTER TABLE checks_daily  ADD COLUMN IF NOT EXISTS avg_proxy_ms DOUBLE PRECISION;
-- Les mêmes mesures, requêtes réussies seulement (ok_*) : les statistiques d'une URL portent sur elles, les colonnes avg_* sur
-- toutes les requêtes mesurées (comme les graphiques). v = 2 : le cumul a ces colonnes. Un cumul plus ancien (v = 1) dont les
-- mesures brutes sont purgées ne les aura jamais : ses moyennes de requêtes mesurées servent alors d'approximation.
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS v SMALLINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS ok_avg_dns_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_connect_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_proxy_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_tls_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_ttfb_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_download_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_p95_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_trim_mean_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_min_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_max_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_size_bytes DOUBLE PRECISION;
ALTER TABLE checks_daily ADD COLUMN IF NOT EXISTS v SMALLINT NOT NULL DEFAULT 1,
    ADD COLUMN IF NOT EXISTS ok_avg_dns_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_connect_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_proxy_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_tls_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_ttfb_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_download_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_p95_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_trim_mean_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_min_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_max_total_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_avg_size_bytes DOUBLE PRECISION;
-- v = 3 : maintenance (le nombre de requêtes en maintenance ; NULL dans un cumul plus ancien : inconnu) et px_connect_ms
-- (contribution de la connexion TCP des requêtes passées par un proxy à la moyenne de la connexion : somme de leurs
-- connect_ms divisée par toutes les requêtes ; ok_ : réussies seulement). La mise en forme « une seule phase Proxy » n'y
-- déplace que la connexion des requêtes proxifiées.
-- v = 4 : les requêtes en maintenance (page de maintenance, souvent 200 et rapide) ne comptent plus dans les durées (avg_*, p95,
-- ok_*) : elles restent dans checks et successes (la disponibilité).
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS maintenance INT,
    ADD COLUMN IF NOT EXISTS px_connect_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_px_connect_ms DOUBLE PRECISION;
ALTER TABLE checks_daily ADD COLUMN IF NOT EXISTS maintenance INT,
    ADD COLUMN IF NOT EXISTS px_connect_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS ok_px_connect_ms DOUBLE PRECISION;
-- v = 5 : limits, les seuils de lenteur de l'URL au moment du calcul (dns, connexion, TLS, premier octet, téléchargement, total) :
-- un cumul d'une heure ne remplace ses mesures brutes dans une série que s'il a été calculé avec les seuils actuels.
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS limits DOUBLE PRECISION[];
ALTER TABLE checks_daily ADD COLUMN IF NOT EXISTS limits DOUBLE PRECISION[];
-- Tranches à refaire : une mesure écrite après la fin de son heure ou de son jour marque cette tranche, dans la même requête
-- que la mesure (même si son cumul est en train d'être publié, et donc encore invisible). Tant qu'une heure est marquée, les
-- séries la lisent dans les mesures brutes ; le calcul de chaque heure refait la tranche puis retire la marque, sauf si une
-- autre mesure l'a renouvelée entre-temps (gen).
CREATE TABLE IF NOT EXISTS rollup_dirty (
    monitor_id BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    daily      BOOLEAN     NOT NULL,
    t          TIMESTAMPTZ NOT NULL,
    gen        BIGINT      NOT NULL DEFAULT 1,
    PRIMARY KEY (monitor_id, daily, t)
);

-- Expiration des noms de domaine : la date de fin lue dans l'annuaire du registre (RDAP) une fois par jour. expiry_status :
-- vide (date connue), nodate (le registre ne la publie pas), unsupported (pas d'annuaire pour ce nom) ou error (à réessayer).
ALTER TABLE domains ADD COLUMN IF NOT EXISTS expires_at         TIMESTAMPTZ;
ALTER TABLE domains ADD COLUMN IF NOT EXISTS expiry_checked_at  TIMESTAMPTZ;
ALTER TABLE domains ADD COLUMN IF NOT EXISTS expiry_status      TEXT NOT NULL DEFAULT '';
-- Les alertes de domaine partagent la table des alertes de certificat (même circuit : mails, canaux, 24 h de fenêtre) :
-- une alerte de domaine n'a pas d'URL, mais un domaine.
ALTER TABLE cert_alerts ALTER COLUMN monitor_id DROP NOT NULL;
ALTER TABLE cert_alerts ADD COLUMN IF NOT EXISTS kind      TEXT NOT NULL DEFAULT 'certificate';
ALTER TABLE cert_alerts ADD COLUMN IF NOT EXISTS domain_id BIGINT REFERENCES domains(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX IF NOT EXISTS idx_cert_alerts_domain ON cert_alerts(domain_id, not_after, level) WHERE domain_id IS NOT NULL;
-- detail : pour un certificat qui change d'autorité (level = changed), l'ancienne et la nouvelle (« Let's Encrypt → Sectigo »).
ALTER TABLE cert_alerts ADD COLUMN IF NOT EXISTS detail TEXT NOT NULL DEFAULT '';

-- Inspection TLS d'un hôte (voir model.TLSReport) : une ligne par hôte, port et IP imposée, que partagent les URL qui les ont
-- en commun. report : la dernière inspection réussie ; last_error : l'échec de la dernière, vide si elle a réussi (le dernier
-- rapport réussi reste affiché). Les changements de certificat (autre empreinte) vont dans tls_changes.
CREATE TABLE IF NOT EXISTS tls_reports (
    host        TEXT        NOT NULL,
    port        TEXT        NOT NULL,
    target_ip   TEXT        NOT NULL DEFAULT '',
    checked_at  TIMESTAMPTZ NOT NULL,
    report      JSONB,
    leaf_sha256 TEXT        NOT NULL DEFAULT '',
    last_error  TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (host, port, target_ip)
);
CREATE TABLE IF NOT EXISTS tls_changes (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    host          TEXT        NOT NULL,
    port          TEXT        NOT NULL,
    target_ip     TEXT        NOT NULL DEFAULT '',
    changed_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    old_sha256    TEXT        NOT NULL,
    new_sha256    TEXT        NOT NULL,
    old_issuer    TEXT        NOT NULL DEFAULT '',
    new_issuer    TEXT        NOT NULL DEFAULT '',
    old_not_after TIMESTAMPTZ,
    new_not_after TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_tls_changes_key ON tls_changes(host, port, target_ip, changed_at DESC);

-- Certificats des destinations https que rencontrent les mesures d'une URL : son adresse (step 1) et celles où mènent ses
-- redirections, jamais un proxy (voir model.DestCert). Une ligne par destination, écrite quand elle change et sinon une fois par heure
-- (seen_at) ; une destination qui n'est plus rencontrée depuis 24 h est retirée. Une version antérieure ignore cette table.
CREATE TABLE IF NOT EXISTS monitor_certs (
    monitor_id BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    host       TEXT        NOT NULL,
    port       TEXT        NOT NULL,
    step       SMALLINT    NOT NULL,
    issuer     TEXT        NOT NULL,
    not_after  TIMESTAMPTZ NOT NULL,
    sha256     TEXT        NOT NULL,
    refused    BOOLEAN     NOT NULL, -- la vérification l'a refusé
    seen_at    TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (monitor_id, host, port)
);
-- host : les hôtes du domaine qui présentent ce certificat (« exemple.fr, www.exemple.fr »). Vide pour une alerte plus ancienne.
ALTER TABLE cert_alerts ADD COLUMN IF NOT EXISTS host TEXT NOT NULL DEFAULT '';

-- Groupes suivis par un canal (en plus de ses domaines), et ce que chaque canal a déjà reçu des incidents de groupe.
CREATE TABLE IF NOT EXISTS channel_groups (
    channel_id BIGINT NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    group_id   BIGINT NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (channel_id, group_id)
);
CREATE INDEX IF NOT EXISTS idx_channel_groups_group ON channel_groups(group_id);
CREATE TABLE IF NOT EXISTS channel_group_deliveries (
    channel_id        BIGINT      NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    group_incident_id BIGINT      NOT NULL REFERENCES group_incidents(id) ON DELETE CASCADE,
    event             TEXT        NOT NULL,
    sent_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_id, group_incident_id, event)
);

-- Tickets ouverts par les connecteurs Jira et ServiceNow : un par incident (scope « url » : table incidents ; « group » : table
-- group_incidents). ref retrouve le ticket pour le mettre à jour à la résolution ; la ligne est écrite avant la livraison, donc
-- une reprise ne crée jamais un second ticket pour le même incident.
CREATE TABLE IF NOT EXISTS channel_tickets (
    channel_id  BIGINT      NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    scope       TEXT        NOT NULL,
    incident_id BIGINT      NOT NULL,
    ref         TEXT        NOT NULL,
    url         TEXT        NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (channel_id, scope, incident_id)
);

-- Comptes : une adresse mail et une empreinte de mot de passe (argon2id + poivre du .env, jamais le mot de passe). Sans
-- empreinte, le compte attend son invitation. Un compte peut appartenir à plusieurs groupes d'utilisateurs.
CREATE TABLE IF NOT EXISTS users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email         TEXT        NOT NULL UNIQUE,              -- en minuscules
    password_hash TEXT,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Pseudo choisi par la personne (vide : on montre l'initiale de son adresse). Il n'est montré qu'à elle.
ALTER TABLE users ADD COLUMN IF NOT EXISTS display_name TEXT NOT NULL DEFAULT '';
-- Affichages de la liste qu'un compte a masqués pour lui (Mon compte > Affichages), parmi ceux que le site propose. Après la
-- création de la table : une base neuve exécute ce fichier dans l'ordre (voir TestSchemaOnEmptyDatabase).
ALTER TABLE users ADD COLUMN IF NOT EXISTS hidden_views TEXT[] NOT NULL DEFAULT '{}';

-- Groupes d'utilisateurs. Le groupe administrateur (is_admin) voit et gère tout, il n'y en a qu'un.
CREATE TABLE IF NOT EXISTS user_groups (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    is_admin    BOOLEAN     NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS user_groups_name_key ON user_groups (lower(name));
CREATE UNIQUE INDEX IF NOT EXISTS user_groups_one_admin ON user_groups (is_admin) WHERE is_admin;
INSERT INTO user_groups(name, description, is_admin) VALUES ('Administrateurs', 'Voient et gèrent tout', true) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS user_group_members (
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    user_group_id BIGINT NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, user_group_id)
);
CREATE INDEX IF NOT EXISTS idx_ugm_group ON user_group_members (user_group_id);

-- Sessions et invitations : la base ne garde que l'empreinte (SHA-256) du jeton.
CREATE TABLE IF NOT EXISTS user_sessions (
    token_digest TEXT        PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_user_sessions_user ON user_sessions (user_id);
-- Clés d'API personnelles : un compte lit ses données depuis un script. Lecture seule. Comme pour les sessions, la base ne garde que
-- l'empreinte : la clé n'est montrée qu'à sa création.
CREATE TABLE IF NOT EXISTS user_api_keys (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    key_digest   TEXT        NOT NULL UNIQUE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_user_api_keys_user ON user_api_keys (user_id);
CREATE TABLE IF NOT EXISTS user_invites (
    token_digest TEXT        PRIMARY KEY,
    user_id      BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_user_invites_user ON user_invites (user_id);

-- Quels groupes de domaines un groupe d'utilisateurs peut voir, et à quel niveau : « read » (lecture) ou « manage » (gérer les
-- URL de ces domaines).
CREATE TABLE IF NOT EXISTS user_group_access (
    user_group_id BIGINT NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    group_id      BIGINT NOT NULL REFERENCES domain_groups(id) ON DELETE CASCADE,
    level         TEXT   NOT NULL DEFAULT 'read' CHECK (level IN ('read', 'manage')),
    PRIMARY KEY (user_group_id, group_id)
);
CREATE INDEX IF NOT EXISTS idx_uga_group ON user_group_access (group_id);

-- Espaces personnels : un espace est un groupe d'utilisateurs qui a un propriétaire (owner_id). Ses membres sont « user » (lisent) ou
-- « admin » (gèrent les URL et invitent). Les domaines d'un espace (space_id) lui appartiennent : un domaine est unique par espace, pas
-- sur tout le site. is_public : visible de tous les visiteurs ; sinon, des membres de l'espace seulement.
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS owner_id BIGINT REFERENCES users(id) ON DELETE CASCADE;
CREATE UNIQUE INDEX IF NOT EXISTS user_groups_one_space ON user_groups (owner_id) WHERE owner_id IS NOT NULL;
ALTER TABLE user_group_members ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin'));
ALTER TABLE domains ADD COLUMN IF NOT EXISTS space_id BIGINT REFERENCES user_groups(id) ON DELETE CASCADE;
ALTER TABLE domains ADD COLUMN IF NOT EXISTS is_public BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE domains DROP CONSTRAINT IF EXISTS domains_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS domains_space_name_key ON domains (COALESCE(space_id, 0), name);
CREATE INDEX IF NOT EXISTS idx_domains_space ON domains (space_id) WHERE space_id IS NOT NULL;

-- Suspension d'un espace par l'administration : ses URL ne sont plus mesurées, rien n'est effacé. resumed_at : après une
-- réactivation, les seuils se comptent sur des mesures nouvelles.
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ;
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS suspended_by TEXT NOT NULL DEFAULT '';
ALTER TABLE user_groups ADD COLUMN IF NOT EXISTS resumed_at TIMESTAMPTZ;

-- Connexions par un fournisseur d'identité (Google, Microsoft) : un compte peut en avoir plusieurs. (provider, subject) est
-- l'identifiant stable du fournisseur, l'adresse peut changer.
CREATE TABLE IF NOT EXISTS user_identities (
    provider   TEXT        NOT NULL,
    subject    TEXT        NOT NULL,
    user_id    BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email      TEXT        NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, subject)
);
CREATE INDEX IF NOT EXISTS idx_user_identities_user ON user_identities (user_id);

-- Alertes par mail d'un compte : les pannes et lenteurs des URL de ses espaces et des domaines des groupes ouverts à ses groupes
-- d'utilisateurs (selon les cases Panne et Lenteur de chaque URL). Seuls comptent les incidents nés après l'activation.
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_mail BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_mail_since TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS user_incident_deliveries (
    user_id     BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    incident_id BIGINT      NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
    event       TEXT        NOT NULL,
    sent_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, incident_id, event)
);

-- Préférences d'alertes d'un compte : quels types d'alertes il reçoit par mail (en plus de alert_mail), et la langue de ses mails
-- ("" : celle du site).
ALTER TABLE users ADD COLUMN IF NOT EXISTS language TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_urls BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_certs BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_names BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_groups BOOLEAN NOT NULL DEFAULT true;
-- Alertes de tout ce qui est public (domaines du site, domaines d'espace rendus publics, groupes), en plus du périmètre du
-- compte. Éteint par défaut. alert_public_since : à l'activation, les incidents déjà en cours ne sont pas annoncés.
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_public BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE users ADD COLUMN IF NOT EXISTS alert_public_since TIMESTAMPTZ;
CREATE TABLE IF NOT EXISTS user_cert_deliveries (
    user_id       BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    cert_alert_id BIGINT NOT NULL REFERENCES cert_alerts(id) ON DELETE CASCADE,
    sent_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, cert_alert_id)
);
CREATE TABLE IF NOT EXISTS user_group_deliveries (
    user_id           BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    group_incident_id BIGINT NOT NULL REFERENCES group_incidents(id) ON DELETE CASCADE,
    event             TEXT   NOT NULL,
    sent_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, group_incident_id, event)
);
-- Un incident s'ouvre après 20 requêtes de suite au plus (model.MaxFailureThreshold) : les listes n'en lisent pas
-- davantage pour calculer l'état d'une URL.
UPDATE monitors SET failure_threshold = 20 WHERE failure_threshold > 20;
-- Envois aux abonnés pendant un passage incomplet : un mail d'alerte est parti pour certains abonnés et a échoué pour d'autres
-- (raison passagère). Ceux qui l'ont reçu sont notés ici ; la reprise n'envoie qu'aux autres, sans doublon. Les lignes d'un
-- événement disparaissent quand il est noté comme annoncé. kind : open, resolve (incident d'URL), cert, gopen, gresolve
-- (incident de groupe) ; ref_id : l'incident ou l'alerte de certificat.
CREATE TABLE IF NOT EXISTS subscriber_deliveries (
    subscriber_id BIGINT      NOT NULL REFERENCES subscribers(id) ON DELETE CASCADE,
    kind          TEXT        NOT NULL,
    ref_id        BIGINT      NOT NULL,
    sent_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (subscriber_id, kind, ref_id)
);
-- Autosurveillance (version 2.4.1) : l'état du checker et de l'API, un échantillon toutes les 5 minutes par processus
-- (compteurs cumulés depuis son démarrage, avec sa génération : deux échantillons de générations différentes ne se
-- soustraient jamais), gardé 14 jours. Et la chronologie des changements d'état (démarrage, écritures en échec, tâche en
-- échec…), gardée 30 jours. Aucune URL, adresse ni message libre : des catégories fermées. Retour arrière : supprimer
-- ces deux tables (rien d'autre n'en dépend).
CREATE TABLE IF NOT EXISTS platform_samples (
    component TEXT        NOT NULL,
    at        TIMESTAMPTZ NOT NULL,
    gen       TEXT        NOT NULL,
    data      JSONB       NOT NULL,
    PRIMARY KEY (component, at)
);
CREATE TABLE IF NOT EXISTS platform_events (
    id        BIGSERIAL PRIMARY KEY,
    at        TIMESTAMPTZ NOT NULL,
    component TEXT        NOT NULL,
    gen       TEXT        NOT NULL DEFAULT '',
    kind      TEXT        NOT NULL,
    detail    JSONB
);
CREATE INDEX IF NOT EXISTS platform_events_at ON platform_events (at);

-- Plages de maintenance planifiées (2.6.9). Une série porte la règle (JSON, voir internal/maintenance), ses occurrences sont
-- écrites à l'avance (8 jours) puis gardées : l'historique ne dépend pas de la conservation des mesures et n'est jamais
-- réécrit. original_start identifie une occurrence dans sa règle : l'écriture est idempotente. status : planned (elle a lieu),
-- skipped (ignorée) ou cancelled. ended_at : fin anticipée (ends_at reste l'heure prévue). Intervalles [début, fin[.
-- Retour arrière : une version antérieure ignore ces tables et la colonne checks.planned_id.
CREATE TABLE IF NOT EXISTS maintenance_series (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    monitor_id      BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    note            TEXT        NOT NULL DEFAULT '',   -- interne : jamais sur les pages publiques ni dans les journaux
    mode            TEXT        NOT NULL CHECK (mode IN ('observe', 'suspend')),
    timezone        TEXT        NOT NULL,              -- fuseau IANA de la règle
    rule            JSONB       NOT NULL,
    ends_before     TIMESTAMPTZ,                       -- série coupée ou annulée : plus d'occurrence à partir de cet instant
    suspended_at    TIMESTAMPTZ,
    generated_until TIMESTAMPTZ NOT NULL,              -- les occurrences sont écrites jusqu'ici
    request_key     TEXT,                              -- un formulaire envoyé deux fois ne crée qu'une série
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_maintenance_series_monitor ON maintenance_series(monitor_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_maintenance_series_request ON maintenance_series(monitor_id, request_key) WHERE request_key IS NOT NULL;
CREATE TABLE IF NOT EXISTS maintenance_occurrences (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    series_id      BIGINT      NOT NULL REFERENCES maintenance_series(id) ON DELETE CASCADE,
    monitor_id     BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    original_start TIMESTAMPTZ NOT NULL,
    starts_at      TIMESTAMPTZ NOT NULL,
    ends_at        TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    ended_at       TIMESTAMPTZ,
    mode           TEXT        NOT NULL CHECK (mode IN ('observe', 'suspend')),
    name           TEXT        NOT NULL,
    note           TEXT        NOT NULL DEFAULT '',
    status         TEXT        NOT NULL DEFAULT 'planned' CHECK (status IN ('planned', 'skipped', 'cancelled')),
    start_logged   BOOLEAN     NOT NULL DEFAULT false, -- chaque transition est journalisée une fois, redémarrages compris
    end_logged     BOOLEAN     NOT NULL DEFAULT false,
    UNIQUE (series_id, original_start)
);
CREATE INDEX IF NOT EXISTS idx_maintenance_occurrences_monitor ON maintenance_occurrences(monitor_id, starts_at DESC);
CREATE INDEX IF NOT EXISTS idx_maintenance_occurrences_live ON maintenance_occurrences(ends_at) WHERE status = 'planned';
-- Les débuts et fins pas encore journalisés : lus toutes les 10 s, sans parcourir l'historique.
CREATE INDEX IF NOT EXISTS idx_maintenance_occurrences_unlogged ON maintenance_occurrences(starts_at) WHERE status = 'planned' AND NOT end_logged;

-- L'occurrence en cours au départ de la mesure (NULL : hors plage). Colonne nullable sans défaut : aucune partition n'est
-- réécrite. Les cumuls comptent les mesures faites pendant une plage (planned), celles qui y ont échoué (planned_fail) et
-- celles qui y ont aussi détecté la page de maintenance (planned_maint).
ALTER TABLE checks ADD COLUMN IF NOT EXISTS planned_id BIGINT;
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS planned INT, ADD COLUMN IF NOT EXISTS planned_fail INT,
    ADD COLUMN IF NOT EXISTS planned_maint INT;
ALTER TABLE checks_daily ADD COLUMN IF NOT EXISTS planned INT, ADD COLUMN IF NOT EXISTS planned_fail INT,
    ADD COLUMN IF NOT EXISTS planned_maint INT;

-- v = 7 : les temps des requêtes en maintenance détectée d'une tranche, à part (JSON, voir model.MaintCurve). Ils ne servent
-- qu'à la courbe. NULL : aucune, ou cumul fait avant cette version.
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS maint_curve JSONB;
ALTER TABLE checks_daily ADD COLUMN IF NOT EXISTS maint_curve JSONB;

-- Périmètre des mesures quand une URL demande une redirection. checks : redirects (redirections suivies), scope (périmètre appliqué :
-- 1 parcours complet, 2 dernière requête, 3 première réponse), phases (état des phases, encodé par internal/model/phases.go) et
-- redirect_ms (du départ au début de la dernière requête ; NULL sans redirection). NULL partout : mesure antérieure, dont le périmètre et
-- l'état des phases ne sont pas connus. Colonnes nullables sans défaut : aucune partition n'est réécrite.
-- Retour arrière : une version antérieure ignore ces colonnes et ces tables.
ALTER TABLE checks ADD COLUMN IF NOT EXISTS redirects SMALLINT, ADD COLUMN IF NOT EXISTS scope SMALLINT,
    ADD COLUMN IF NOT EXISTS phases SMALLINT, ADD COLUMN IF NOT EXISTS redirect_ms DOUBLE PRECISION;

-- measure_scope : path (parcours complet) ou final (dernière requête), quand l'URL suit les redirections. scope_origin : le périmètre
-- avant son premier changement (NULL : jamais changé), le seul auquel les mesures antérieures à cette version se comparent.
ALTER TABLE monitors ADD COLUMN IF NOT EXISTS measure_scope TEXT NOT NULL DEFAULT 'path',
    ADD COLUMN IF NOT EXISTS scope_origin SMALLINT;

-- Les changements de périmètre d'une URL. applied_at : sa première mesure avec le nouveau ; NULL tant qu'il n'y en a pas, et le
-- changement ne compte alors pour aucune lecture. Garde les dates au-delà de la conservation des mesures.
CREATE TABLE IF NOT EXISTS monitor_scopes (
    monitor_id BIGINT      NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    saved_at   TIMESTAMPTZ NOT NULL,
    scope      SMALLINT    NOT NULL,
    applied_at TIMESTAMPTZ,
    PRIMARY KEY (monitor_id, saved_at)
);

-- Cumuls. classes : les périmètres présents parmi les requêtes mesurées de la tranche (masque, voir model.ScopeClass ; NULL : cumul
-- antérieur, périmètre inconnu). parts : s'il y en a plusieurs, les durées de chacun à part (JSON, voir scopePart dans scopes.go), pour
-- qu'un changement de périmètre n'efface aucune mesure et n'en mélange aucune. ran : les phases qui ont eu lieu au moins une fois.
-- ok_runs : pour les requêtes réussies, combien de fois chacune, quand ran ne suffit pas à le dire. ok_redirected, ok_redirect_ms,
-- ok_path_ms : combien ont suivi une redirection, leur temps moyen de redirection et leur parcours complet moyen.
ALTER TABLE checks_hourly ADD COLUMN IF NOT EXISTS classes SMALLINT, ADD COLUMN IF NOT EXISTS ran SMALLINT,
    ADD COLUMN IF NOT EXISTS ok_runs INT[], ADD COLUMN IF NOT EXISTS ok_redirected INT,
    ADD COLUMN IF NOT EXISTS ok_redirect_ms DOUBLE PRECISION, ADD COLUMN IF NOT EXISTS ok_path_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS parts JSONB;
ALTER TABLE checks_daily ADD COLUMN IF NOT EXISTS classes SMALLINT, ADD COLUMN IF NOT EXISTS ran SMALLINT,
    ADD COLUMN IF NOT EXISTS ok_runs INT[], ADD COLUMN IF NOT EXISTS ok_redirected INT,
    ADD COLUMN IF NOT EXISTS ok_redirect_ms DOUBLE PRECISION, ADD COLUMN IF NOT EXISTS ok_path_ms DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS parts JSONB;

-- Le périmètre des mesures qui ont donné le temps habituel : il ne juge pas des mesures d'un autre.
ALTER TABLE monitor_baselines ADD COLUMN IF NOT EXISTS scope SMALLINT;

-- closed_reason : vide si un retour à la normale a été constaté ; scope_changed si le suivi d'une lenteur s'est arrêté parce que le
-- périmètre de la mesure a changé.
ALTER TABLE incidents ADD COLUMN IF NOT EXISTS closed_reason TEXT NOT NULL DEFAULT '';
-- slow_urls : pour une lenteur, les URL lentes à la dernière évaluation, avec la classe de la mesure qui le montre (model.ScopeClass) :
-- de quoi savoir, quand l'incident se ferme, si l'URL est redevenue rapide ou si elle ne se mesure plus de la même façon.
ALTER TABLE group_incidents ADD COLUMN IF NOT EXISTS closed_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS slow_urls JSONB;
