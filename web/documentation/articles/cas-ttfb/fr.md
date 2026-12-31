---
description: Déterminez si l’attente du premier octet vient de l’application, d’un intermédiaire ou du réseau.
tache: Trouver pourquoi le serveur met longtemps à répondre
synonymes: [TTFB élevé, serveur lent, serveur long à répondre, temps de réponse élevé, application lente, traitement long, slow server, slow backend, timeout exceeded while awaiting headers, request_time, starttransfer]
verifie: 2.6.11
---

Suivez ces étapes quand le TTFB est élevé alors que les phases précédentes restent courtes.

## Situer le début de la mesure

ntwrkperf déclenche cette mesure quand la requête est entièrement envoyée et l’arrête au premier octet reçu. Elle contient donc toujours un aller-retour réseau, proche de la durée de la phase TCP.

Retirez cette durée du TTFB pour estimer l’attente côté serveur. Avec 12 ms de connexion et 480 ms de TTFB, il reste environ 468 ms entre l’arrivée de la requête et le départ de la réponse.

Certains outils nomment TTFB le temps écoulé depuis le début de la requête, qui comprend aussi le DNS, la connexion et le TLS. Avec `curl`, soustrayez les deux valeurs affichées pour retrouver la mesure de ntwrkperf.

```bash titre="Mesurer la même attente avec curl"
curl -s -o /dev/null https://www.boutique.example/ \
  -w 'requête prête à %{time_pretransfer} s, premier octet à %{time_starttransfer} s\n'
```

## Comparer les chemins

Ajoutez une URL de comparaison, avec la même fréquence que la première, et observez les deux pendant plusieurs heures.

| Adresse à comparer | Ce que montre l’écart |
|---|---|
| Un fichier fixe du même site, comme `/robots.txt` | Le temps propre au traitement de la page. Si ce fichier est lent aussi, examinez le serveur entier. |
| Le serveur d’origine, avec « IP à contacter » | Le temps ajouté par le CDN ou le répartiteur |
| Chaque serveur derrière un répartiteur | Le serveur le plus lent. Voir [Identifier un serveur lent derrière un répartiteur](../cas-repartiteur/fr.md). |
| Le même site sans le proxy de sortie | Le temps ajouté par le proxy. Voir [Comparer un accès direct et un accès par proxy](../cas-proxy/fr.md). |

« IP à contacter » est réservé à l’administration.

## Corréler avec les journaux du serveur

1. Dans la liste « Requêtes », notez l’heure, l’adresse IP et le TTFB de plusieurs contrôles lents. L’heure est celle du début du contrôle, dans le fuseau de votre navigateur. L’export CSV la donne en UTC.
2. Cherchez les mêmes requêtes dans le journal du serveur. Pour les reconnaître, l’administrateur peut définir un en-tête `User-Agent` propre à ntwrkperf dans « En-têtes envoyés ».
3. Comparez la durée de traitement notée par le serveur avec le TTFB.

Cette durée ne figure pas toujours dans le journal. Avec nginx, ajoutez `$request_time` et `$upstream_response_time` au format de journal. Avec Apache, ajoutez `%D`.

| Durée dans le journal | Où chercher |
|---|---|
| Proche du TTFB | Dans l’application, sa base de données ou un service qu’elle appelle |
| Nettement plus courte | Avant l’application, dans une file d’attente, un répartiteur, un CDN ou sur le réseau |
| Aucune ligne à cette heure | Dans un intermédiaire qui a répondu lui-même, ou sur un autre serveur |

## Traiter une absence de réponse

« délai maximum dépassé (phase TTFB) » signifie que la connexion et le chiffrement ont abouti, mais que rien n’est arrivé avant le délai maximum. Augmenter ce délai ne corrige pas le serveur. Cela permet seulement de savoir s’il finit par répondre.

Si l’URL suit des redirections, l’attente de chaque étape est comprise dans le TTFB du parcours complet. [Identifier une lenteur due aux redirections](../cas-redirections/fr.md) permet de les séparer.

[Attente du premier octet](../phase-ttfb/fr.md) décrit la mesure en détail. Pour être averti d’une nouvelle hausse, [réglez un seuil](../seuils/fr.md) sur le TTFB.
