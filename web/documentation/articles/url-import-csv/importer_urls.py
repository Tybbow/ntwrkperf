#!/usr/bin/env python3
"""Ajoute à ntwrkperf les URL d'un fichier CSV.

Usage : python3 importer_urls.py urls.csv [--verifier | --creer]
        sans option   simulation : compare le fichier aux URL déjà surveillées, sans rien modifier
        --verifier    contrôle seulement le fichier, sans contacter ntwrkperf
        --creer       crée les URL absentes de ntwrkperf

Variables d'environnement : NTWRKPERF_URL, l'adresse du site, et API_KEY, la clé de l'installation.
Colonnes lues : url (obligatoire), nom, frequence (en secondes), redirections (oui ou non).
Une valeur laissée vide prend la valeur par défaut de ntwrkperf.
Le script ne modifie et ne supprime aucune URL existante. Il peut donc être relancé.
"""
import argparse
import csv
import http.client
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request

SITE = os.environ.get("NTWRKPERF_URL", "").strip().rstrip("/")
CLE = os.environ.get("API_KEY", "").strip()
DELAI = 75  # secondes. Le site attend lui-même l'API jusqu'à 70 secondes.
ADRESSE = re.compile(r"(https?)://([^\s/?#@]+)([/?][^\s#]*)?(#\S*)?", re.IGNORECASE)


class Arret(Exception):
    """Inutile de continuer : clé refusée, adresse incorrecte ou site injoignable."""


class SansRedirection(urllib.request.HTTPRedirectHandler):
    """Une redirection changerait la création en simple lecture : elle est signalée au lieu d'être suivie."""

    def redirect_request(self, *details):
        return None


CLIENT = urllib.request.build_opener(SansRedirection)


def comparable(url):
    """La forme sous laquelle ntwrkperf compare deux adresses, ou None si l'adresse est incomplète."""
    parties = ADRESSE.fullmatch(url)
    if not parties:
        return None
    protocole, hote, suite = parties.group(1).lower(), parties.group(2).lower(), parties.group(3) or "/"
    return f"{protocole}://{hote}" + (suite if suite.startswith("/") else "/" + suite)


def affichable(url):
    """L'adresse sans ses paramètres, qui peuvent contenir un jeton."""
    return re.sub(r"\?.*", "?…", url.split("#")[0])


def decouper(ligne, separateur):
    return [v.strip() for v in next(csv.reader([ligne], delimiter=separateur, skipinitialspace=True), [])]


def lire_fichier(chemin):
    """Lit le fichier. Renvoie les URL à créer, le nombre de lignes ignorées et le nombre de lignes à corriger."""
    try:
        with open(chemin, encoding="utf-8-sig", newline="") as fichier:
            lignes = re.split(r"\r\n|\r|\n", fichier.read())
    except UnicodeDecodeError:
        raise Arret("Le fichier n’est pas encodé en UTF-8.") from None
    except OSError as erreur:
        raise Arret(f"Le fichier est illisible ({erreur.strerror}).") from None

    separateur = ";" if ";" in lignes[0] else ","
    colonnes = [c.lower() for c in decouper(lignes[0], separateur)]
    if "url" not in colonnes:
        raise Arret("La première ligne ne contient pas de colonne « url ».")
    inconnues = [c for c in colonnes if c not in ("", "url", "nom", "frequence", "redirections")]
    if inconnues:
        print(f"Colonnes non lues : {', '.join(inconnues)}.")

    demandes, vues, ignorees, erreurs = [], {}, 0, 0
    for numero, ligne in enumerate(lignes[1:], start=2):
        valeurs = decouper(ligne, separateur)
        if not any(valeurs):
            continue
        champs = dict(zip(colonnes, valeurs))
        url, nom, frequence, redirections = (champs.get(c, "") for c in ("url", "nom", "frequence", "redirections"))
        cle = comparable(url)
        if any(valeurs[len(colonnes):]):
            erreur = "trop de valeurs. Mettez entre guillemets un nom qui contient le séparateur."
        elif not cle:
            erreur = "adresse à corriger. Elle commence par http:// ou https://, sans espace ni identifiant."
        elif frequence and not (re.fullmatch("[0-9]{1,5}", frequence) and 5 <= int(frequence) <= 86400):
            erreur = "fréquence à corriger. Indiquez un nombre de 5 à 86400 secondes."
        elif redirections.lower() not in ("", "oui", "non"):
            erreur = "suivi des redirections à corriger. Indiquez oui ou non."
        else:
            erreur = ""
        if erreur:
            erreurs += 1
            print(f"Ligne {numero} : {erreur}")
        elif cle in vues:
            ignorees += 1
            print(f"Ligne {numero} : ignorée, même adresse que la ligne {vues[cle]}.")
        else:
            vues[cle] = numero
            corps = {"url": url}
            if nom:
                corps["name"] = nom
            if frequence:
                corps["interval_seconds"] = int(frequence)
            if redirections:
                corps["follow_redirects"] = redirections.lower() == "oui"
            demandes.append((numero, cle, corps))
    return demandes, ignorees, erreurs


def appeler(methode, corps=None):
    """Appelle /api/monitors. Renvoie le code HTTP et la réponse. Le code 0 signale une réponse absente ou illisible."""
    donnees = json.dumps(corps).encode("utf-8") if corps else None
    en_tetes = {"X-API-Key": CLE, "Content-Type": "application/json"}
    try:
        requete = urllib.request.Request(f"{SITE}/api/monitors", donnees, en_tetes, method=methode)
        with CLIENT.open(requete, timeout=DELAI) as reponse:
            return reponse.status, json.load(reponse)
    except urllib.error.HTTPError as erreur:
        try:
            detail = json.load(erreur)
            return erreur.code, str(detail.get("statusMessage") or detail.get("error"))
        except (OSError, ValueError, AttributeError):
            return erreur.code, "aucun message"
    except (OSError, ValueError, http.client.HTTPException) as erreur:
        return 0, str(getattr(erreur, "reason", erreur))


def cause(code, reponse):
    if code == 0:
        return f"Aucune réponse lisible de {SITE} ({reponse})."
    if 300 <= code < 400:
        return f"Réponse {code}. Le site redirige vers une autre adresse, à indiquer dans NTWRKPERF_URL."
    return f"Réponse {code} : {reponse}"


def lire_existantes():
    """Les adresses déjà surveillées par le site, hors espaces personnels. Une seule lecture, sans écriture."""
    code, reponse = appeler("GET")
    if code != 200 or not isinstance(reponse, list):
        raise Arret(cause(code, "ce n’est pas la liste des URL" if code == 200 else reponse))
    return {
        comparable(m["url"]) for m in reponse
        if m.get("method") == "GET" and not any(m.get(c) for c in ("space_id", "body", "target_ip", "ip_version"))
    }


def creer(demandes, bilan, reprises):
    existantes = lire_existantes()
    for numero, cle, corps in demandes:
        adresse = affichable(corps["url"])
        if cle in existantes:
            code, reponse = 409, ""
        else:
            code, reponse = appeler("POST", corps)
        confirmee = ""
        if code == 0 or code >= 500:
            # La création a pu aboutir sans que la réponse arrive. La liste le dit, un second envoi à l'aveugle non.
            time.sleep(2)
            try:
                existantes = lire_existantes()
            except Arret as arret:
                reprises.append(numero)
                raise Arret(f"Ligne {numero} : résultat inconnu, {adresse}\n{arret}") from None
            if cle in existantes:
                code, confirmee = 201, " (confirmée par la liste)"
        if code in (200, 201):
            bilan["Créées"] += 1
            print(f"Ligne {numero} : créée{confirmee}, {adresse}", flush=True)
        elif code == 409:
            bilan["Déjà surveillées"] += 1
            print(f"Ligne {numero} : déjà surveillée, {adresse}", flush=True)
        elif code in (401, 403, 429) or 300 <= code < 400:
            reprises.append(numero)
            raise Arret(f"Ligne {numero} : non créée, {adresse}\n{cause(code, reponse)}")
        else:
            bilan["En échec"] += 1
            reprises.append(numero)
            print(f"Ligne {numero} : en échec, {adresse}\n    {cause(code, reponse)}", flush=True)


def main():
    options = argparse.ArgumentParser(description="Ajoute à ntwrkperf les URL d'un fichier CSV.")
    options.add_argument("fichier")
    mode = options.add_mutually_exclusive_group()
    mode.add_argument("--verifier", action="store_true", help="contrôle seulement le fichier, sans contacter ntwrkperf")
    mode.add_argument("--creer", action="store_true", help="crée les URL absentes de ntwrkperf")
    choix = options.parse_args()

    demandes, ignorees, erreurs = lire_fichier(choix.fichier)
    if choix.verifier:
        print(f"Vérification terminée. Valides : {len(demandes)}. Ignorées : {ignorees}. À corriger : {erreurs}.")
        return 1 if erreurs else 0
    if erreurs:
        print(f"Aucune URL n’a été créée. Lignes à corriger : {erreurs}.")
        return 1
    if not SITE:
        raise Arret("La variable NTWRKPERF_URL ne contient pas l’adresse du site.")
    if not re.fullmatch(r"[\x21-\x7e]+", CLE):
        raise Arret("La variable API_KEY est vide ou contient un caractère interdit.")

    if not choix.creer:
        existantes = lire_existantes()
        for numero, cle, corps in demandes:
            etat = "déjà surveillée" if cle in existantes else "à créer"
            print(f"Ligne {numero} : {etat}, {affichable(corps['url'])}")
        deja = sum(cle in existantes for _, cle, _ in demandes)
        print("Simulation terminée. Aucune URL n’a été créée.")
        print(f"À créer : {len(demandes) - deja}. Déjà surveillées : {deja}. Ignorées : {ignorees}.")
        return 0

    bilan, reprises, arret = {"Créées": 0, "Déjà surveillées": 0, "Ignorées": ignorees, "En échec": 0}, [], None
    try:
        creer(demandes, bilan, reprises)
        print("Import terminé.")
    except (Arret, KeyboardInterrupt) as erreur:
        arret = erreur
        print(f"{erreur}\nImport arrêté.".strip())
    print(" ".join(f"{nom} : {nombre}." for nom, nombre in bilan.items()))
    traitees = bilan["Créées"] + bilan["Déjà surveillées"] + bilan["En échec"]
    if arret is not None:
        print(f"Lignes non traitées : {len(demandes) - traitees}. Relancez la même commande après correction.")
    elif reprises:
        print(f"Lignes à reprendre : {', '.join(map(str, reprises))}.")
    return 2 if arret is not None else 1 if reprises else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except Arret as arret:
        print(arret)
        sys.exit(2)
