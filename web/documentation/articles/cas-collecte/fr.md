---
description: Rétablissez les contrôles quand un bandeau signale l’arrêt du service de collecte ou la coupure de son réseau.
tache: Relancer la collecte des mesures
synonymes: [bandeau, mesures interrompues, collecte arrêtée, plus de mesures, checker arrêté, service arrêté, redémarrer, docker compose logs checker, collection stopped, no new checks, sqlstate 28P01]
verifie: 2.6.11
---

Suivez ces étapes quand un bandeau en haut du site annonce une interruption des mesures. Tant que la collecte est arrêtée, ntwrkperf ne détecte aucune panne de vos sites.

## Lire le bandeau

| Bandeau | Situation | Étape à suivre |
|---|---|---|
| Rouge, « Les mesures sont interrompues » | Le service de collecte ne donne plus de signal depuis 3 minutes. | [Relancez le service de collecte](#relancer-le-service-de-collecte). |
| Jaune, « Le réseau du service de collecte est interrompu » | Le service fonctionne, mais son accès au réseau est coupé. | [Vérifiez le réseau de mesure](#verifier-le-reseau-de-mesure). |
| Aucun, mais les pages affichent une erreur | L’API ou la base ne répond pas. | Suivez [Diagnostiquer la plateforme](../diagnostic-plateforme/fr.md). |

## Relancer le service de collecte

Lancez les commandes sur le serveur, dans le dossier de ntwrkperf.

1. Affichez l’état des services, y compris ceux qui sont arrêtés.

   ```bash
   docker compose ps --all
   ```

2. Si `checker` est arrêté, démarrez-le.

   ```bash
   docker compose up -d checker
   ```

3. S’il s’arrête de nouveau ou redémarre en boucle, lisez ses derniers messages.

   ```bash
   docker compose logs --tail=100 checker
   ```

| Message | Cause | Action |
|---|---|---|
| `connexion à la base impossible`, avec `err_code=connection_refused` | PostgreSQL est arrêté. | Vérifiez le service `db`, avec `docker compose logs --tail=100 db`. |
| `connexion à la base impossible`, avec `sqlstate=28P01` | Le mot de passe de la base ne correspond plus. | Rétablissez l’ancienne valeur de `POSTGRES_PASSWORD` dans `.env`. |
| `configuration : SECRETS_KEY invalide` | La clé contient moins de 16 caractères. | Remettez la clé d’origine dans `.env`. |
| `configuration : DNS_SERVER invalide` | La valeur n’est pas reconnue. | Saisissez `cloudflare`, `google`, `systeme` ou une adresse IP. |

Après une modification de `.env`, relancez `docker compose up -d`. La commande `docker compose restart` garde les anciennes valeurs.

## Vérifier le réseau de mesure

Quand un contrôle échoue, le service de collecte essaie de joindre des adresses de test. Si aucune ne répond, il écarte les échecs au lieu de les attribuer à vos sites. Reproduisez cet essai depuis un conteneur.

```bash titre="Tester le réseau et le DNS depuis un conteneur"
docker run --rm alpine nc -zv -w 3 1.1.1.1 443
docker run --rm alpine nslookup www.example.org
```

| Résultat | Action |
|---|---|
| Les deux commandes échouent, sur le serveur aussi | Rétablissez l’accès réseau du serveur. |
| Elles échouent seulement dans le conteneur | Vérifiez le pare-feu du serveur et le réseau de Docker. |
| La première échoue, mais vos sites répondent | Votre pare-feu bloque les adresses de test. Remplacez-les. Voir [Adapter les adresses de test](../alertes-systeme/fr.md#adapter-les-adresses-de-test). |
| Un proxy de sortie est configuré | L’essai porte sur le proxy. Vérifiez qu’il est joignable. |

## Confirmer la reprise

1. Ouvrez « Paramètres > Exploitation > Version et état ». « État » doit indiquer « Actif », avec un signal de moins de 45 secondes.
2. Vérifiez que « Dernière mesure » avance.
3. Ouvrez une URL. Un nouveau contrôle apparaît dans « Requêtes » et le bandeau disparaît.

Les contrôles manqués ne sont pas rattrapés et les graphiques gardent une interruption. Voir [Interpréter une période sans données](../absence-donnees/fr.md).

Les services redémarrent seuls après un arrêt du serveur, sauf si vous les aviez arrêtés vous-même. Pour être prévenu d’un arrêt complet, [surveillez ntwrkperf de l’extérieur](../sante/fr.md#surveiller-ntwrkperf-de-l-exterieur).
