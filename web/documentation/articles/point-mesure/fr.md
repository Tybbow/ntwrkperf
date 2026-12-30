---
description: Déterminez d’où partent les contrôles, quel trajet réseau ils représentent et comment mesurer depuis un second endroit.
tache: Savoir d’où partent les contrôles
synonymes: [emplacement, d’où partent les contrôles, sonde, serveur de mesure, autre pays, agence distante, trajet réseau, plusieurs sites, vantage point, region, probe location]
verifie: 2.6.11
---

Une installation de ntwrkperf mesure depuis un seul endroit, la machine où tourne le service de collecte. Les durées représentent le trajet entre cette machine et le site, pas celui de vos utilisateurs.

## Localiser le service de collecte

Avec Docker Compose, le service de collecte s’appelle `checker` et tourne sur la même machine que le reste de l’installation. Votre navigateur n’effectue aucun contrôle. L’endroit d’où vous consultez ntwrkperf ne change donc rien aux mesures.

## Ce que l’emplacement change

| Emplacement | Ce que vous mesurez |
|---|---|
| Dans le même réseau que le site | Surtout le travail du serveur. Les phases réseau sont presque nulles et une panne de l’accès Internet du site passe inaperçue. |
| Chez un autre hébergeur | Le trajet par Internet, proche de celui d’un visiteur extérieur |
| Dans le réseau de l’entreprise | Ce que voient les utilisateurs internes, proxy et pare-feu compris |

Pour surveiller un site public, installez ntwrkperf en dehors de son hébergement. Pour une application interne, installez-le dans le réseau qui l’utilise.

## Identifier le chemin réseau

Trois réglages modifient le trajet des contrôles sans déplacer la machine.

| Réglage | Effet |
|---|---|
| Proxy | Les contrôles passent par le proxy, sauf pour les hôtes exclus. Voir [Configurer un proxy de sortie](../proxy-sortie/fr.md). |
| Serveur DNS | Il peut donner une adresse différente selon son emplacement, par exemple avec un CDN. Voir [Choisir le serveur DNS](../dns-serveur/fr.md). |
| Adresse IP imposée | L’URL est contrôlée sur le serveur choisi, sans DNS ni proxy. Voir [Imposer une adresse IP de destination](../ip-imposee/fr.md). |

La page de l’URL affiche l’adresse IP réellement jointe et le serveur DNS interrogé. Elle permet de vérifier que le trajet est celui que vous attendez.

## Comparer deux points de mesure

ntwrkperf ne répartit pas ses contrôles entre plusieurs machines. Pour mesurer depuis deux endroits, installez deux instances.

1. Installez ntwrkperf dans le second emplacement.
2. Ajoutez la même URL avec la même méthode, la même fréquence, le même délai et les mêmes règles de validation.
3. Comparez les mêmes périodes sur les deux installations, phase par phase.

Si seules les phases DNS, Connexion et TLS diffèrent, l’écart vient du réseau. Si le TTFB diffère aussi, vérifiez que les deux points joignent le même serveur. [Exporter les mesures en CSV](../export-csv/fr.md) permet de réunir les deux séries dans un tableur.

> [!NOTE]
> La panne d’un point de mesure ne concerne que son installation. Chacune garde ses propres données, ses incidents et ses alertes.
