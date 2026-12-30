---
description: Renseignez l’adresse du site, l’accès, le fuseau et le proxy utilisés par les deux scripts de rapport.
tache: Régler les scripts de rapport
synonymes: [config.ini, configuration du rapport, paramètres du script, adresse du serveur, clé, script settings, apiKey, timezone, layout, timeout, proxy du script]
verifie: 2.6.11
---

Les scripts Python et PowerShell lisent le même fichier `config.ini`. Un réglage absent ou vide prend sa valeur par défaut.

## Emplacement du fichier

Placez `config.ini` à côté du script. Il est trouvé à cet endroit, quel que soit le dossier depuis lequel vous lancez la commande.

Téléchargez le fichier commenté depuis la page [Rapport de disponibilité et Power BI](../rapport/fr.md#scripts).

## Réglages

| Section | Clé | Par défaut | Rôle |
|---|---|---|---|
| `[server]` | `url` | `http://localhost:3000` | Adresse du site ntwrkperf |
| `[server]` | `apiKey` | vide | Clé d’API facultative |
| `[server]` | `timezone` | `Europe/Paris` | Fuseau des périodes, au format IANA |
| `[filter]` | `domainIds` | vide | Domaines à inclure |
| `[filter]` | `urlIds` | vide | URL à inclure |
| `[output]` | `folder` | `rapport` | Dossier des fichiers CSV |
| `[output]` | `layout` | `domain` | `domain` pour un dossier par domaine, `flat` pour des fichiers communs |
| `[output]` | `progress` | `true` | Affiche ou non la progression |
| `[network]` | `proxy` | vide | Adresse complète du proxy |
| `[network]` | `proxyUser`, `proxyPassword` | vide | Authentification du proxy |
| `[network]` | `timeout` | `600` | Durée maximale d’une requête, en secondes |

Un chemin relatif dans `folder` part du dossier du script.

## Adresse et authentification

Sans clé, le script lit ce que voit un visiteur du site. Cela suffit pour des domaines publics.

| Accès | Domaines lus |
|---|---|
| Aucune clé | Ceux que le site affiche sans connexion |
| Clé personnelle | Ceux que votre compte peut voir, domaines privés compris |
| Clé d’API du serveur | Tous |

Préférez une clé personnelle. Elle ne permet que la lecture et se révoque sans toucher au serveur.

> [!WARNING]
> La clé est écrite en clair. Réservez la lecture du fichier au compte qui lance le script, et ne le placez ni dans un dossier partagé ni dans un dépôt de code.

```bash titre="Limiter la lecture sous Linux"
chmod 600 /srv/rapports/config.ini
```

## Fuseau et proxy

Le fuseau décide de l’heure de minuit pour la veille et le mois précédent. Il est indépendant de celui de la machine.

Le script n’utilise que le proxy écrit dans `config.ini`. Sans valeur, la connexion est directe, même si la machine a des variables de proxy.

```ini titre="Extrait pour un proxy d’entreprise"
[network]
proxy=http://proxy.entreprise.example:3128/
proxyUser=rapport
proxyPassword=mot-de-passe
timeout=600
```

Augmentez `timeout` si l’export d’un mois est interrompu sur une connexion lente.

## Priorité des paramètres

La ligne de commande l’emporte sur `config.ini`, qui l’emporte sur la valeur par défaut du script. Deux réglages existent sur la ligne de commande.

| Réglage | Python | PowerShell |
|---|---|---|
| Dossier des fichiers | Premier argument | Premier argument |
| Sans progression | `--quiet` | `-Quiet` |

## Messages d’erreur

| Message | Action |
|---|---|
| « config.ini invalide » | Corrigez la ligne indiquée. `layout` accepte `domain` ou `flat`, `timeout` un nombre de secondes. |
| « le serveur a répondu 401 » | Vérifiez la clé d’API ou créez-en une autre. |
| « connexion impossible » | Vérifiez l’adresse du site, le proxy et le pare-feu. |
