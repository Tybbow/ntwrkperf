#!/usr/bin/env python3
"""
Rapport ntwrkperf : la disponibilité et les mesures de vos URL pour « hier » (yesterday) et pour
« le mois précédent » (last_month), en CSV prêts pour Power BI, un dossier par domaine.

La progression s'affiche sur la sortie d'erreur, le résumé en JSON sur la sortie standard.
Rien à installer : Python 3.8 ou plus suffit.

Les réglages (adresse du site, clé d'API, fuseau horaire, filtre, dossier, proxy) sont dans config.ini,
à côté du script. Priorité : paramètre en ligne de commande > config.ini > valeur par défaut.

Usage : python rapport_ntwrkperf.py [dossier] [--quiet]
        dossier   dossier des CSV (défaut : celui de config.ini)
        --quiet   n'affiche pas la progression (cron). Les erreurs et le JSON restent.
"""
import argparse
import configparser
import csv
import datetime
import hashlib
import http.client
import io
import json
import os
import re
import sys
import time
import unicodedata
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

# Les accents passent aussi quand la sortie est redirigée vers un fichier sous Windows.
for flux in (sys.stdout, sys.stderr):
    if hasattr(flux, "reconfigure"):
        flux.reconfigure(encoding="utf-8", errors="replace")

# config.ini, à côté du script. Un réglage absent prend sa valeur par défaut.
ICI = Path(__file__).resolve().parent
ini = configparser.ConfigParser(interpolation=None, comment_prefixes=(";", "#"))
try:
    ini.read(ICI / "config.ini", encoding="utf-8-sig")
except configparser.Error as e:
    sys.exit(f"ERROR -2 : config.ini invalide ({ICI / 'config.ini'}) : {e}")


def reglage(section, cle, defaut=""):
    return ini.get(section, cle, fallback=defaut).strip() or defaut


def liste(cle):
    """Les identifiants d'une clé de [filter], séparés par des virgules ou des espaces, sans doublon."""
    return list(dict.fromkeys(x for x in re.split(r"[,\s]+", reglage("filter", cle)) if x))


def arguments():
    a = argparse.ArgumentParser(description="Rapport ntwrkperf : disponibilité et mesures en CSV.")
    a.add_argument("dossier", nargs="?", help="dossier des CSV (défaut : celui de config.ini)")
    a.add_argument("--quiet", action="store_true", help="n'affiche pas la progression")
    return a.parse_args()


ARGS = arguments()
BASE = reglage("server", "url", "http://localhost:3000").rstrip("/")
CLE = reglage("server", "apiKey")
FUSEAU = reglage("server", "timezone", "Europe/Paris")
PROXY = reglage("network", "proxy")
PROXY_UTILISATEUR = reglage("network", "proxyUser")
PROXY_MOT_DE_PASSE = reglage("network", "proxyPassword")
try:
    DELAI = int(reglage("network", "timeout", "600"))
except ValueError:
    sys.exit("ERROR -2 : config.ini invalide : timeout doit être un nombre de secondes")
DOMAINES_CHOISIS = liste("domainIds")
URLS_CHOISIES = liste("urlIds")
FILTRE = bool(DOMAINES_CHOISIS or URLS_CHOISIES)
DISPOSITION = reglage("output", "layout", "domain").lower()
if DISPOSITION not in ("domain", "flat"):
    sys.exit("ERROR -2 : config.ini invalide : layout doit valoir domain ou flat")
PROGRESSION = reglage("output", "progress", "true").lower()
if PROGRESSION not in ("true", "false", "1", "0", "yes", "no", "oui", "non", "on", "off"):
    sys.exit("ERROR -2 : config.ini invalide : progress doit valoir true ou false")
PROGRESSION = not ARGS.quiet and PROGRESSION in ("true", "1", "yes", "oui", "on")
# Le paramètre de la ligne de commande l'emporte. Un chemin de config.ini part du dossier du script.
DOSSIER = Path(ARGS.dossier) if ARGS.dossier else ICI / reglage("output", "folder", "rapport")

# Les périodes de l'API : hier (yesterday) et le mois précédent (last_month).
PERIODES = ["yesterday", "last_month"]
MOIS = ["janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"]
NOTE_MOIS = "mois déjà écrit, fichiers non refaits"
TEMPORAIRE = ".tmp-ntwrkperf-"   # fichier de travail, sur le même volume que sa destination
PRECEDENT = ".precedent-"        # version remplacée, le temps de publier la nouvelle


# ---------------------------------------------------------------------------------------------------------- messages

def propre(texte):
    """Un texte affichable : sans retour à la ligne, sans identifiant ni paramètre dans les adresses."""
    texte = re.sub(r"[\x00-\x1f\x7f]+", " ", str(texte))
    texte = re.sub(r"([A-Za-z][A-Za-z0-9+.-]*://)[^/\s@]*@", r"\1", texte)
    return re.sub(r"(https?://[^\s?#\"']+)[?#][^\s\"']*", r"\1", texte)


def ecrire_message(texte):
    print(texte, file=sys.stderr, flush=True)


def dire(texte="", suite=False):
    """La progression, horodatée à l'heure de la machine. suite : ligne rattachée à la précédente."""
    if not PROGRESSION:
        return
    marge = " " * 11 if suite else f"[{datetime.datetime.now():%H:%M:%S}] "
    ecrire_message(marge + propre(texte) if texte else "")


def alerter(texte, niveau="ERREUR"):
    """Une erreur ou un avertissement : affiché même en mode silencieux."""
    ecrire_message(f"[{datetime.datetime.now():%H:%M:%S}] {niveau} : {propre(texte)}")


def nombre(n):
    return f"{n:,}".replace(",", " ")


def pourcent(v):
    return f"{v:.2f}".replace(".", ",") + " %"


def duree(secondes):
    if secondes < 10:
        return f"{secondes:.1f}".replace(".", ",") + " s"
    if secondes < 60:
        return f"{int(secondes)} s"
    return f"{int(secondes) // 60} min {int(secondes) % 60:02d} s"


def pluriel(n, mot, mots=None):
    return f"{nombre(n)} {mot if n < 2 else (mots or mot + 's')}"


def nom_periode(periode, jour=None):
    if periode == "yesterday":
        return f"Hier · {jour[8:10]}/{jour[5:7]}/{jour[:4]}" if jour else "hier"
    return f"{MOIS[int(jour[5:7]) - 1].capitalize()} {jour[:4]}" if jour else "mois précédent"


# ---------------------------------------------------------------------------------------------------------- API

class Echec(Exception):
    """Une opération n'a pas abouti. fatal : inutile de continuer."""

    def __init__(self, message, fatal=False):
        super().__init__(message)
        self.fatal = fatal


class Reseau:
    pannes = 0   # requêtes de suite sans réponse du serveur


def ouvrir():
    """Le client HTTP. Sans proxy dans config.ini : connexion directe. Avec : toutes les requêtes passent par lui."""
    if not PROXY:
        return urllib.request.build_opener(urllib.request.ProxyHandler({}))
    adresse = urllib.parse.urlsplit(PROXY)
    if PROXY_UTILISATEUR:   # authentification Basic : identifiant et mot de passe dans l'adresse du proxy
        identifiants = urllib.parse.quote(PROXY_UTILISATEUR, safe="") + ":" + urllib.parse.quote(PROXY_MOT_DE_PASSE, safe="")
        adresse = adresse._replace(netloc=f"{identifiants}@{adresse.netloc}")
    return urllib.request.build_opener(urllib.request.ProxyHandler({"http": adresse.geturl(), "https": adresse.geturl()}))


CLIENT = ouvrir()


def appel(chemin, **params):
    """Appelle l'API. La clé d'API, si elle existe, part dans l'en-tête X-API-Key."""
    url = f"{BASE}{chemin}?{urllib.parse.urlencode(params)}" if params else BASE + chemin
    entetes = {"X-API-Key": CLE} if CLE else {}
    try:
        reponse = CLIENT.open(urllib.request.Request(url, headers=entetes), timeout=DELAI)
    except urllib.error.HTTPError as e:
        Reseau.pannes = 0
        cause = f"le serveur a répondu {e.code}"
        try:
            # L'interface répond {"error": true, "message": "…"}, l'API seule {"error": "…"}.
            corps = json.loads(e.read(4000).decode("utf-8"))
            detail = corps.get("message") or corps.get("error")
            if isinstance(detail, str):
                cause += f" ({str(detail)[:200]})"
        except (ValueError, AttributeError, OSError, http.client.HTTPException):
            pass
        raise Echec(cause, fatal=e.code in (401, 403))
    except (OSError, http.client.HTTPException, ValueError) as e:   # ValueError : adresse mal écrite
        Reseau.pannes += 1
        cause = f"connexion impossible : {getattr(e, 'reason', e)}"
        raise Echec(cause, fatal=Reseau.pannes >= 3)
    Reseau.pannes = 0
    return reponse


def lire_json(chemin, **params):
    try:
        with appel(chemin, **params) as reponse:
            return json.loads(reponse.read().decode("utf-8"))
    except (OSError, http.client.HTTPException, ValueError) as e:
        raise Echec(f"réponse illisible : {e}")


# ---------------------------------------------------------------------------------------------------------- fichiers

def ecrivain(f):
    return csv.writer(f)   # UTF-8 avec BOM à l'ouverture : Excel et Power BI lisent bien les accents


def ouvrir_csv(chemin):
    return open(chemin, "w", newline="", encoding="utf-8-sig")


def temporaire(dossier, nom):
    return dossier / f"{TEMPORAIRE}{os.getpid()}-{nom}"


def nettoyer_temporaires(dossier):
    """Les fichiers de travail laissés par une exécution arrêtée de force, après un jour."""
    for f in dossier.glob(TEMPORAIRE + "*"):
        try:
            if time.time() - f.stat().st_mtime > 86400:
                f.unlink()
        except OSError:
            pass


def ecrire_lignes(chemin, lignes):
    """Un CSV complet, écrit à côté puis mis en place : jamais de fichier à moitié écrit."""
    tmp = temporaire(chemin.parent, chemin.name)
    try:
        with ouvrir_csv(tmp) as f:
            w = csv.DictWriter(f, fieldnames=list(lignes[0]))
            w.writeheader()
            w.writerows(lignes)
        os.replace(tmp, chemin)
    finally:
        if tmp.exists():
            tmp.unlink()


def ecrire_json(chemin, contenu):
    tmp = temporaire(chemin.parent, chemin.name)
    with open(tmp, "w", encoding="utf-8", newline="\n") as f:
        json.dump(contenu, f, ensure_ascii=False, indent=2)
    os.replace(tmp, chemin)


def lire_fichier_json(chemin):
    try:
        with open(chemin, encoding="utf-8-sig") as f:
            contenu = json.load(f)
        return contenu if isinstance(contenu, dict) else None
    except (OSError, ValueError):
        return None


def empreinte(chemin):
    h = hashlib.sha256()
    with open(chemin, "rb") as f:
        for bloc in iter(lambda: f.read(1 << 20), b""):
            h.update(bloc)
    return h.hexdigest()


def noms_paire(jour):
    return f"disponibilite_{jour}.csv", f"mesures_{jour}.csv", f"manifeste_{jour}.json"


def paire_valide(dossier, jour, domaine_id):
    """Le manifeste d'une paire complète et intacte, ou None."""
    dispo, mesures, manifeste = noms_paire(jour)
    m = lire_fichier_json(dossier / manifeste)
    if not m or m.get("domaine_id") != domaine_id or m.get("jour") != jour:
        return None
    try:
        for nom in (dispo, mesures):
            attendu = m["fichiers"][nom]
            if (dossier / nom).stat().st_size != attendu["octets"] or empreinte(dossier / nom) != attendu["sha256"]:
                return None
    except (OSError, KeyError, TypeError):
        return None
    return m


def reprendre(dossier, jour, domaine_id):
    """Après un arrêt au milieu d'une publication : remet en place la version précédente si la nouvelle est incomplète."""
    anciens = [dossier / (PRECEDENT + nom) for nom in noms_paire(jour)[:2]]
    if not any(a.exists() for a in anciens):
        return
    intacte = paire_valide(dossier, jour, domaine_id) is not None
    for a in anciens:
        if a.exists():
            if intacte:
                a.unlink()
            else:
                os.replace(a, dossier / a.name[len(PRECEDENT):])


def publier_paire(dossier, jour, travail, manifeste):
    """Met en place les deux CSV, puis le manifeste, écrit en dernier : lui seul dit que la paire est complète."""
    dispo, mesures, nom_manifeste = noms_paire(jour)
    manifeste["fichiers"] = {nom: {"octets": tmp.stat().st_size, "sha256": empreinte(tmp)}
                             for nom, tmp in ((dispo, travail[0]), (mesures, travail[1]))}
    for nom in (dispo, mesures):
        if (dossier / nom).exists():
            os.replace(dossier / nom, dossier / (PRECEDENT + nom))
    os.replace(travail[0], dossier / dispo)
    os.replace(travail[1], dossier / mesures)
    ecrire_json(dossier / nom_manifeste, manifeste)
    for nom in (dispo, mesures):
        if (dossier / (PRECEDENT + nom)).exists():
            (dossier / (PRECEDENT + nom)).unlink()


def nom_dossier(nom):
    """Le même nom de dossier sous Windows et sous Linux, quel que soit le nom du domaine."""
    n = unicodedata.normalize("NFC", nom).strip()
    n = "".join(c if unicodedata.category(c)[0] in "LN" or c in "._-" else "_" for c in n)[:100].strip(".")
    if not n.strip("_"):
        return "domaine"
    if re.match(r"(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)", n) or n.lower() == "_secours":
        n = "_" + n
    return n


def dossier_domaine(domaine, noms):
    """Le dossier d'un domaine. Deux domaines de même nom (deux espaces) sont séparés par leur identifiant."""
    base = nom_dossier(domaine["name"])
    suffixe = f"{base}~{domaine['id']}"

    def proprietaire(nom):
        return (lire_fichier_json(DOSSIER / nom / "dossier.json") or {}).get("domaine_id")

    if proprietaire(suffixe) == domaine["id"]:
        return suffixe
    if proprietaire(base) == domaine["id"]:
        return base
    if noms.get(base.lower(), 0) > 1 or proprietaire(base) not in (None, domaine["id"]):
        return suffixe
    return base


def dossier_secours(nom, urls):
    """Le même filtre et le même fuseau retrouvent le même dossier : pas de nouvelle copie à chaque exécution."""
    cle = "\n".join([FUSEAU] + sorted(u["url_id"] for u in urls))
    return DOSSIER / "_secours" / nom / hashlib.sha256(cle.encode("utf-8")).hexdigest()[:8]


# ---------------------------------------------------------------------------------------------------------- données

def get_domains():
    """Tous les domaines visibles, en un seul appel."""
    return lire_json("/api/domains")


def get_urls(domaine):
    """Les URL retenues d'un domaine. Avec un filtre : celles des domaines choisis, et les URL choisies."""
    return [{"domaine_id": domaine["id"], "domaine": domaine["name"], "url_id": u["id"],
             "nom": u["name"], "url": u["url"], "page_accueil": u["is_home"]}
            for u in lire_json(f"/api/domains/{domaine['id']}")["urls"]
            if not FILTRE or domaine["id"] in DOMAINES_CHOISIS or u["id"] in URLS_CHOISIES]


class Periodes:
    bornes = {}   # pour chaque période, les bornes données par l'API au premier appel

    @staticmethod
    def jour(periode):
        debut = Periodes.bornes[periode][0]
        return debut[:7] if periode == "last_month" else debut[:10]

    @staticmethod
    def verifier(periode, st):
        """Les bornes sont des jours entiers du fuseau, les mêmes pour toutes les URL."""
        debut, fin = st["since"], st["until"]
        if debut[11:19] != "00:00:00" or fin[11:19] != "00:00:00" or (periode == "last_month" and debut[8:10] != "01"):
            raise Echec(f"bornes inattendues pour la période : {debut} → {fin}")
        if Periodes.bornes.setdefault(periode, (debut, fin)) != (debut, fin):
            raise Echec("la période a changé pendant l'exécution (passage de minuit) : relancez le script", fatal=True)


def get_stats(u, periode):
    try:
        st = lire_json(f"/api/monitors/{u['url_id']}/stats", range=periode, tz=FUSEAU)
        Periodes.verifier(periode, st)
    except Echec as e:
        e.etape, e.url_id = "disponibilité", u["url_id"]
        raise
    # Le dernier changement de périmètre de la période : les durées ne portent ensuite que sur les mesures qui lui sont comparables.
    changements = st.get("scope_changes") or [{}]
    st["perimetre_depuis"] = changements[-1].get("at")
    return st


def ligne_disponibilite(u, st):
    return {"debut": st["since"], "fin": st["until"], **u,
            "requetes": st["checks"], "reussies": st["successes"],
            "disponibilite_pct": st["uptime_pct"], "dns_ms": st["avg_dns_ms"],
            "connexion_ms": st["avg_connect_ms"], "tls_ms": st["avg_tls_ms"],
            "ttfb_ms": st["avg_ttfb_ms"], "download_ms": st["avg_download_ms"],
            "total_moyen_ms": st["avg_total_ms"], "total_p95_ms": st["p95_total_ms"],
            "total_max_ms": st["max_total_ms"], "exclues": st.get("excluded_checks"),
            "perimetre": st.get("measure_scope"), "perimetre_depuis": st["perimetre_depuis"]}


def lire_disponibilite(chemin):
    """Les statistiques d'une archive, par URL : elles suffisent au résumé, sans nouvel appel."""
    def valeur(t):
        if t == "":
            return None
        v = float(t)
        return int(v) if v.is_integer() else v

    with open(chemin, newline="", encoding="utf-8-sig") as f:
        return {l["url_id"]: {"debut": l["debut"], "requetes": int(l["requetes"]), "reussies": int(l["reussies"]),
                              "disponibilite_pct": valeur(l["disponibilite_pct"])} for l in csv.DictReader(f)}


class Entete:
    colonnes = None   # les colonnes des mesures, les mêmes pour tous les exports


def exporter(u, periode, sortie, avec_entete):
    """Les mesures d'une URL, écrites au fil de la réception. Retourne leur nombre."""
    n, dernier = 0, time.monotonic()
    try:
        with appel(f"/api/monitors/{u['url_id']}/export", range=periode, tz=FUSEAU, format="csv") as r:
            lecteur = csv.reader(io.TextIOWrapper(r, encoding="utf-8", newline=""))
            colonnes = next(lecteur, None)
            if not colonnes or "heure_utc" not in colonnes:
                raise Echec("export sans en-tête")
            if Entete.colonnes is None:
                Entete.colonnes = colonnes
            elif colonnes != Entete.colonnes:
                raise Echec("les colonnes de l'export ont changé d'une URL à l'autre")
            if avec_entete:
                sortie.writerow(["domaine_id", "url_id"] + colonnes)
            prefixe = [u["domaine_id"], u["url_id"]]
            for ligne in lecteur:
                if len(ligne) != len(colonnes):
                    raise Echec("export interrompu : ligne incomplète")
                sortie.writerow(prefixe + ligne)
                n += 1
                if time.monotonic() - dernier >= 10:
                    dernier = time.monotonic()
                    dire(f"… {nombre(n)} mesures reçues", suite=True)
    except (OSError, http.client.HTTPException, ValueError, csv.Error) as e:
        raise Echec(f"export interrompu : {e!r}")
    return n


def libelle(u):
    return u["nom"] or u["url_id"]


PERIMETRES = {"path": "le parcours complet", "final": "la requête finale", "first_response": "la première réponse"}


def signaler_perimetre(u, st):
    """Les durées d'une période où le périmètre de la mesure a changé ne portent pas sur toutes ses mesures : il faut le savoir."""
    if st["perimetre_depuis"]:
        exclues = st["excluded_checks"]
        alerter(f"{u['domaine']} · {libelle(u)} : le périmètre de la mesure a changé pendant la période, les durées portent sur "
                f"{PERIMETRES.get(st.get('measure_scope'), 'le dernier périmètre')} ("
                + (f"{pluriel(exclues, 'contrôle écarté', 'contrôles écartés')})" if exclues else "aucun contrôle écarté)"), "ATTENTION")


def get_monitors(urls, periode, connues, sortie, avec_entete):
    """La disponibilité puis les mesures de chaque URL d'un domaine. Retourne (lignes, mesures écrites, complet)."""
    lignes, total, complet = [], 0, True
    for i, u in enumerate(urls, 1):
        debut_ligne = f"      [{i}/{len(urls)}] {libelle(u)} — "
        st = connues.get(u["url_id"])
        if st is None:
            dire(debut_ligne + "Récupération de la disponibilité…")
            st = get_stats(u, periode)
        dire(debut_ligne + (f"{pourcent(st['uptime_pct'])} sur {pluriel(st['checks'], 'contrôle')}."
                            if st["checks"] else "aucun contrôle sur la période."))
        signaler_perimetre(u, st)
        try:
            dire(debut_ligne + "Téléchargement des mesures…")
            depart = time.monotonic()
            n = exporter(u, periode, sortie, avec_entete and i == 1)
            dire(debut_ligne + f"{pluriel(n, 'mesure enregistrée', 'mesures enregistrées')} en {duree(time.monotonic() - depart)}.")
            if n < st["checks"]:
                # Des résumés dans la période lue : les mesures détaillées les plus anciennes sont purgées.
                if (st.get("coverage") or {}).get("resolutions", ["raw"]) == ["raw"]:
                    raise Echec(f"export interrompu : {nombre(n)} mesures reçues pour {nombre(st['checks'])} contrôles")
                complet = False
                alerter(f"{u['domaine']} · {libelle(u)} : {nombre(st['checks'] - n)} mesures détaillées ne sont plus "
                        "conservées par le serveur, elles manquent dans ce fichier", "ATTENTION")
        except Echec as e:
            e.etape, e.url_id = "mesures", u["url_id"]
            raise
        lignes.append(ligne_disponibilite(u, st))
        total += n
    return lignes, total, complet


# ---------------------------------------------------------------------------------------------------------- bilan

class Bilan:
    def __init__(self):
        self.examines = self.retenus = 0
        self.exportes, self.en_echec = set(), set()
        self.urls = []
        self.crees = self.isoles = self.conserves = 0
        self.mesures = {p: 0 for p in PERIODES}
        self.echecs = []
        self.resume = {p: {"debut": None, "domaines": {}} for p in PERIODES}
        self.mois_gardes = self.mois_traites = 0

    def echec(self, domaine, periode, etape, identifiant, cause):
        cause = propre(cause)
        self.echecs.append({"domaine": domaine, "periode": periode, "etape": etape, "identifiant": identifiant, "cause": cause})
        self.en_echec.add(domaine)
        ou = " · ".join(x for x in (domaine, nom_periode(periode, Periodes.bornes.get(periode) and Periodes.jour(periode))
                                    if periode else None, etape, identifiant) if x)
        alerter(f"{ou} : {cause}")

    def ajouter(self, cle, periode, urls, valeurs):
        """Le résumé d'un domaine : les mêmes chiffres qu'ils viennent de l'API ou d'une archive."""
        d = self.resume[periode]["domaines"].setdefault(cle, {"requetes": 0, "reussies": 0, "urls": []})
        for u in urls:
            v = valeurs[u["url_id"]]
            d["requetes"] += v["requetes"]
            d["reussies"] += v["reussies"]
            d["urls"].append({"url": u["url"], "requetes": v["requetes"], "reussies": v["reussies"],
                              "disponibilite_pct": v["disponibilite_pct"]})
        d["disponibilite_pct"] = round(100 * d["reussies"] / d["requetes"], 3) if d["requetes"] else None


def valeurs_lignes(lignes):
    return {l["url_id"]: l for l in lignes}


# ---------------------------------------------------------------------------------------------------------- un dossier par domaine

def traiter_domaine(bilan, nom, cle, urls, periode):
    """Une période d'un domaine : garde l'archive qui couvre déjà la demande, sinon collecte et publie la paire."""
    domaine_id = urls[0]["domaine_id"]
    primaire, secours = DOSSIER / nom, dossier_secours(nom, urls)
    voulues = {u["url_id"] for u in urls}
    connues = {}
    if periode not in Periodes.bornes:   # la première URL donne le jour ou le mois demandé
        jour_demande = "hier" if periode == "yesterday" else "mois précédent"
        dire(f"      [1/{len(urls)}] {libelle(urls[0])} — Récupération de la disponibilité ({jour_demande})…")
        connues[urls[0]["url_id"]] = get_stats(urls[0], periode)
    jour = Periodes.jour(periode)
    bilan.resume[periode]["debut"] = Periodes.bornes[periode][0]
    dire(f"      {nom_periode(periode, jour)}")
    if periode == "last_month":
        bilan.mois_traites += 1

    for dossier in (primaire, secours):
        if not dossier.is_dir():
            continue
        reprendre(dossier, jour, domaine_id)
        m = paire_valide(dossier, jour, domaine_id)
        if not m or m.get("fuseau") != FUSEAU:
            continue
        archivees = set(m["urls"])
        # Hier est recalculé à chaque fois, sauf si l'archive couvre plus d'URL que la demande (filtre resserré).
        if periode == "yesterday" and not (voulues < archivees and m.get("complet")):
            continue
        manquantes = [u for u in urls if u["url_id"] not in archivees]
        if manquantes and periode == "last_month":
            # Une URL ajoutée après le mois n'y a aucune mesure : l'archive reste alors complète pour la demande.
            for u in manquantes:
                if u["url_id"] not in connues:
                    dire(f"      {libelle(u)} — URL absente de l'archive : vérification de ses contrôles sur le mois…")
                    connues[u["url_id"]] = get_stats(u, periode)
        if any(connues.get(u["url_id"], {}).get("checks", 1) for u in manquantes):
            continue
        valeurs = lire_disponibilite(dossier / noms_paire(jour)[0])
        for u in manquantes:
            valeurs[u["url_id"]] = valeurs_lignes([ligne_disponibilite(u, connues[u["url_id"]])])[u["url_id"]]
        bilan.ajouter(cle, periode, urls, valeurs)
        bilan.conserves += 1
        if periode == "last_month":
            bilan.mois_gardes += 1
        etat = "complète" if m.get("complet") else "incomplète (mesures anciennes purgées avant son écriture)"
        dire(f"      {nom_periode(periode, jour)} — Archive {etat} déjà présente, conservée.")
        return

    primaire.mkdir(parents=True, exist_ok=True)
    if not (primaire / "dossier.json").exists():
        ecrire_json(primaire / "dossier.json", {"domaine_id": domaine_id, "domaine": urls[0]["domaine"]})
    nettoyer_temporaires(primaire)
    dispo, mesures, _ = noms_paire(jour)
    travail = [temporaire(primaire, dispo), temporaire(primaire, mesures)]
    try:
        with ouvrir_csv(travail[1]) as f:
            lignes, total, complet = get_monitors(urls, periode, connues, ecrivain(f), True)
        ecrire_lignes(travail[0], lignes)
        manifeste = {"version": 1, "type": periode, "jour": jour, "debut": Periodes.bornes[periode][0],
                     "fin": Periodes.bornes[periode][1], "fuseau": FUSEAU, "domaine_id": domaine_id,
                     "domaine": urls[0]["domaine"], "urls": [u["url_id"] for u in urls],
                     "lignes_disponibilite": len(lignes), "lignes_mesures": total, "complet": complet,
                     "ecrit_le": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")}
        destination = primaire
        existant = [n for n in (dispo, mesures) if (primaire / n).exists()]
        if existant:
            m = paire_valide(primaire, jour, domaine_id)
            if m:
                # Remplacer seulement si rien de ce que contient l'archive ne peut disparaître.
                if not (m.get("fuseau") == FUSEAU and voulues >= set(m["urls"]) and (complet or not m.get("complet"))
                        and total >= m.get("lignes_mesures", 0)):
                    destination = secours
            elif complet:
                ancien = DOSSIER / "_secours" / nom / f"{jour}_ancien_{datetime.datetime.now():%Y%m%d-%H%M%S}"
                ancien.mkdir(parents=True, exist_ok=True)
                for n in existant + [noms_paire(jour)[2]]:
                    if (primaire / n).exists():
                        os.replace(primaire / n, ancien / n)
                alerter(f"{urls[0]['domaine']} : fichiers de {jour} incomplets ou modifiés, mis de côté dans {ancien}", "ATTENTION")
            else:
                destination = secours
        if destination == secours:
            secours.mkdir(parents=True, exist_ok=True)
            garde = paire_valide(secours, jour, domaine_id)
            if garde and (total < garde.get("lignes_mesures", 0) or (garde.get("complet") and not complet)):
                bilan.ajouter(cle, periode, urls, valeurs_lignes(lignes))
                bilan.conserves += 1
                alerter(f"{urls[0]['domaine']} · {nom_periode(periode, jour)} : la copie déjà présente dans {secours} est "
                        "plus complète, elle est conservée", "ATTENTION")
                return
            alerter(f"{urls[0]['domaine']} · {nom_periode(periode, jour)} : l'archive en place est plus complète ou d'un "
                    f"autre périmètre, elle est conservée. Nouveaux fichiers dans {secours}", "ATTENTION")
        publier_paire(destination, jour, travail, manifeste)
    finally:
        for tmp in travail:
            if tmp.exists():
                tmp.unlink()

    bilan.ajouter(cle, periode, urls, valeurs_lignes(lignes))
    bilan.mesures[periode] += total
    bilan.exportes.add(domaine_id)
    if destination == primaire:
        bilan.crees += 1
    else:
        bilan.isoles += 1
    dire(f"      Export terminé · {len(urls)} URL · {pluriel(total, 'mesure')}")
    for n in (dispo, mesures):
        dire(f"      {(destination / n).relative_to(DOSSIER).as_posix()}", suite=True)


# ---------------------------------------------------------------------------------------------------------- disposition « flat »

class Ensemble:
    """L'ancienne disposition : un fichier par période pour toutes les URL, publié à la fin."""

    def __init__(self, periode):
        self.periode = periode
        self.jour = None
        self.archive = None   # statistiques du mois déjà écrit
        self.f = self.sortie = None
        self.lignes = []
        self.total = 0
        self.complet = True
        self.echec = False

    def preparer(self):
        self.jour = Periodes.jour(self.periode)
        dispo, mesures, _ = noms_paire(self.jour)
        reprendre(DOSSIER, self.jour, "*")
        # Un mois n'est écrit qu'une fois : ses premières mesures détaillées finissent par être purgées.
        if self.periode == "last_month" and (DOSSIER / mesures).exists():
            try:
                self.archive = lire_disponibilite(DOSSIER / dispo)
            except (OSError, KeyError, ValueError):
                self.archive = {}
            dire(f"      {nom_periode(self.periode, self.jour)} — Mois déjà écrit, fichiers conservés.")
            return
        self.travail = [temporaire(DOSSIER, dispo), temporaire(DOSSIER, mesures)]
        self.f = ouvrir_csv(self.travail[1])
        self.sortie = ecrivain(self.f)

    def domaine(self, bilan, cle, urls):
        connues = {}
        if self.periode not in Periodes.bornes:
            connues[urls[0]["url_id"]] = get_stats(urls[0], self.periode)
        if self.jour is None:
            self.preparer()
        bilan.resume[self.periode]["debut"] = Periodes.bornes[self.periode][0]
        if self.archive is not None:
            bilan.mois_traites += 1
            bilan.mois_gardes += 1
            valeurs = dict(self.archive)
            for u in urls:
                if u["url_id"] not in valeurs:
                    dire(f"      {libelle(u)} — URL absente du fichier du mois : récupération de sa disponibilité…")
                    st = connues.get(u["url_id"]) or get_stats(u, self.periode)
                    valeurs[u["url_id"]] = ligne_disponibilite(u, st)
                    if st["checks"]:
                        alerter(f"{u['domaine']} · {libelle(u)} : ses mesures ne sont pas dans le fichier de {self.jour}", "ATTENTION")
            bilan.ajouter(cle, self.periode, urls, valeurs)
            return
        dire(f"      {nom_periode(self.periode, self.jour)}")
        # Les mesures du domaine passent par un fichier à part : un échec n'en laisse rien dans le fichier commun.
        partie = temporaire(DOSSIER, f"partie_{self.jour}.csv")
        try:
            with ouvrir_csv(partie) as f:
                lignes, total, complet = get_monitors(urls, self.periode, connues, ecrivain(f), True)
            with open(partie, newline="", encoding="utf-8-sig") as f:
                lecteur = csv.reader(f)
                entete = next(lecteur)
                if not self.lignes:
                    self.sortie.writerow(entete)
                self.sortie.writerows(lecteur)
        finally:
            if partie.exists():
                partie.unlink()
        self.lignes += lignes
        self.total += total
        self.complet = self.complet and complet
        bilan.ajouter(cle, self.periode, urls, valeurs_lignes(lignes))
        bilan.exportes.add(urls[0]["domaine_id"])

    def publier(self, bilan):
        if self.jour is None:
            return
        if self.archive is not None:
            bilan.conserves += 1
            return
        self.f.close()
        dispo, mesures, _ = noms_paire(self.jour)
        if self.echec or not self.lignes:
            alerter(f"{nom_periode(self.periode, self.jour)} : fichiers communs non publiés, une URL au moins a échoué. "
                    "Les fichiers existants sont conservés", "ATTENTION")
            return
        ecrire_lignes(self.travail[0], self.lignes)
        publier_paire(DOSSIER, self.jour, self.travail, {
            "version": 1, "type": self.periode, "jour": self.jour, "debut": Periodes.bornes[self.periode][0],
            "fin": Periodes.bornes[self.periode][1], "fuseau": FUSEAU, "domaine_id": "*",
            "urls": [l["url_id"] for l in self.lignes], "lignes_disponibilite": len(self.lignes),
            "lignes_mesures": self.total, "complet": self.complet,
            "ecrit_le": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")})
        bilan.mesures[self.periode] += self.total
        bilan.crees += 1
        dire(f"      {nom_periode(self.periode, self.jour)} — Export terminé · {pluriel(self.total, 'mesure')}")
        dire(f"      {dispo}", suite=True)
        dire(f"      {mesures}", suite=True)

    def fermer(self):
        if self.f:
            self.f.close()
            for tmp in self.travail:
                if tmp.exists():
                    tmp.unlink()


# ---------------------------------------------------------------------------------------------------------- déroulement

def ecrire_referentiel(bilan, inconnus):
    """urls.csv, commun à tous les domaines. Les domaines dont la liste n'a pas pu être lue gardent leurs lignes."""
    lignes = list(bilan.urls)
    chemin = DOSSIER / "urls.csv"
    if inconnus and chemin.exists():
        with open(chemin, newline="", encoding="utf-8-sig") as f:
            lignes += [l for l in csv.DictReader(f) if l.get("domaine_id") in inconnus]
    if lignes:
        ecrire_lignes(chemin, lignes)


def main():
    depart = time.monotonic()
    dire("ntwrkperf — Export des rapports")
    dire(f"Périodes : hier et mois précédent · Fuseau : {FUSEAU}", suite=True)
    dire(f"Destination : {DOSSIER.resolve()}", suite=True)
    try:
        DOSSIER.mkdir(parents=True, exist_ok=True)
        nettoyer_temporaires(DOSSIER)
    except OSError as e:
        alerter(f"dossier de destination inaccessible : {e}")
        return 1

    dire("Récupération de la liste des domaines…")
    try:
        domaines = get_domains()
    except Echec as e:
        alerter(f"liste des domaines : {e}")
        return 1
    # Les noms de dossiers en double se comptent sur tous les domaines : ils ne changent pas avec le filtre.
    noms = {}
    for d in domaines:
        noms[nom_dossier(d["name"]).lower()] = noms.get(nom_dossier(d["name"]).lower(), 0) + 1
    if DOMAINES_CHOISIS and not URLS_CHOISIES:
        domaines = [d for d in domaines if d["id"] in DOMAINES_CHOISIS]
    dire(f"{pluriel(len(domaines), 'domaine')} à examiner.")

    bilan = Bilan()
    ensembles = {p: Ensemble(p) for p in PERIODES} if DISPOSITION == "flat" else {}
    inconnus = set()   # domaines dont les URL n'ont pas pu être lues
    try:
        for i, d in enumerate(domaines, 1):
            dire()
            dire(f"[{i}/{len(domaines)}] {d['name']} — Récupération des URL…")
            try:
                urls = get_urls(d)
            except Echec as e:
                inconnus.add(d["id"])
                bilan.echec(d["name"], None, "liste des URL", d["id"], e)
                for ens in ensembles.values():
                    ens.echec = True
                if e.fatal:
                    break
                continue
            bilan.examines += 1
            if not urls:
                dire("      Aucune URL retenue.")
                continue
            dire(f"      {pluriel(len(urls), 'URL retenue', 'URL retenues')}.")
            bilan.retenus += 1
            bilan.urls += urls
            nom = dossier_domaine(d, noms)
            cle = f"{d['name']} ({d['id']})" if noms.get(nom_dossier(d["name"]).lower(), 0) > 1 else d["name"]
            fatal = False
            for periode in PERIODES:
                try:
                    if ensembles:
                        ensembles[periode].domaine(bilan, cle, urls)
                    else:
                        traiter_domaine(bilan, nom, cle, urls, periode)
                except (Echec, OSError) as e:
                    bilan.echec(d["name"], periode, getattr(e, "etape", "fichiers"), getattr(e, "url_id", d["id"]), e)
                    if ensembles:
                        ensembles[periode].echec = True
                    fatal = getattr(e, "fatal", False)
                    if fatal:
                        break
            if fatal:
                for ens in ensembles.values():
                    ens.echec = True
                alerter("arrêt de l'export : les domaines suivants ne sont pas traités")
                break

        for periode, ens in ensembles.items():
            try:
                ens.publier(bilan)
            except OSError as e:
                bilan.echec("fichiers communs", periode, "fichiers", None, e)
    finally:
        for ens in ensembles.values():
            ens.fermer()

    if not bilan.urls:
        if not bilan.echecs:
            alerter("Aucune URL à lire." + (" Vérifiez les identifiants de [filter] dans config.ini." if FILTRE else ""))
        return 1
    try:
        ecrire_referentiel(bilan, inconnus)
    except OSError as e:
        bilan.echec("fichiers communs", None, "urls.csv", None, e)

    resume = {"acces": "cle_api" if CLE else "visiteur", "fuseau": FUSEAU}
    if FILTRE:
        # Les identifiants du filtre qui ne correspondent à aucun domaine ni à aucune URL.
        trouves = {u["domaine_id"] for u in bilan.urls} | {u["url_id"] for u in bilan.urls}
        resume["filtre"] = {"domaines": DOMAINES_CHOISIS, "urls": URLS_CHOISIES,
                            "introuvables": [x for x in DOMAINES_CHOISIS + URLS_CHOISIES if x not in trouves]}
    if bilan.mois_gardes:
        bilan.resume["last_month"]["note"] = (NOTE_MOIS if bilan.mois_gardes == bilan.mois_traites
                                              else f"mois déjà écrit pour {bilan.mois_gardes} domaine(s), fichiers non refaits")
    resume["periodes"] = bilan.resume
    resume["dossier"] = str(DOSSIER.resolve())
    if bilan.echecs:
        resume["echecs"] = bilan.echecs

    dire()
    dire(f"Terminé en {duree(time.monotonic() - depart)} · {pluriel(bilan.examines, 'domaine examiné', 'domaines examinés')} · "
         f"{pluriel(bilan.retenus, 'retenu')} · {pluriel(len(bilan.urls), 'URL retenue', 'URL retenues')}")
    dire(f"{pluriel(bilan.crees, 'export créé', 'exports créés')} · "
         f"{pluriel(bilan.conserves, 'archive conservée', 'archives conservées')} · "
         f"{pluriel(len(bilan.echecs), 'échec')}"
         + (f" · {pluriel(bilan.isoles, 'export isolé', 'exports isolés')} dans _secours" if bilan.isoles else ""), suite=True)
    dire(f"Domaines exportés : {len(bilan.exportes)} · en échec : {len(bilan.en_echec)}", suite=True)
    mesures = " · ".join(f"{nom_periode(p, Periodes.bornes.get(p) and Periodes.jour(p))} : {nombre(bilan.mesures[p])}"
                         for p in PERIODES)
    dire(f"Mesures écrites — {mesures}", suite=True)
    dire(f"Dossier : {DOSSIER.resolve()}", suite=True)

    # Le résumé en JSON : seule sortie standard du script. Les CSV sont dans le dossier.
    print(json.dumps(resume, ensure_ascii=False, indent=2), flush=True)
    return 1 if bilan.echecs else 0


try:
    sys.exit(main())
except KeyboardInterrupt:
    alerter("interrompu : les fichiers déjà publiés sont conservés")
    sys.exit(130)
