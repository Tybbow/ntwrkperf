# Glossaire de ntwrkperf

Le vocabulaire de l'interface, de la documentation et des messages. Un mot désigne toujours la même chose ; s'il en faut un
autre, c'est qu'il s'agit d'une autre chose. Équivalents : anglais (en), allemand (de), espagnol (es), portugais (pt).

## Objets

| Terme | Ce que c'est dans ntwrkperf | en |
|---|---|---|
| URL | Une adresse surveillée, avec ses réglages (méthode, délai, réponse attendue, seuils, alertes). C'est l'objet que l'administration ajoute, modifie, met en pause. | URL |
| Domaine | Le nom d'hôte qui regroupe des URL (`www.exemple.fr`). Créé avec sa première URL, supprimé avec la dernière. Sa *page d'accueil* est l'URL marquée comme telle. | domain |
| Groupe, sous-groupe | Un ensemble de domaines nommé par l'administration (trois niveaux au plus). Son état suit ses règles ET / OU. « Sans groupe » réunit les domaines qui ne sont dans aucun. | group, subgroup |
| Espace | Les URL d'un compte (mode privé, comptes activés). | space |
| Service de collecte | Le processus qui fait les contrôles. `checker` est le nom de son conteneur Docker et de son programme. | collection service |

## Mesure

| Terme | Ce que c'est | en |
|---|---|---|
| Contrôle | Une requête HTTP planifiée et la vérification de sa réponse (code, texte, en-têtes, délai). « Interroger maintenant » en fait un à la demande, hors des créneaux. Remplace le mot anglais *check* dans les textes français. | check |
| Créneau | Le moment prévu d'un contrôle : un par intervalle. Un créneau *manqué* n'a jamais démarré (le contrôle précédent débordait). | slot |
| Mesure | Les durées relevées par un contrôle, phase par phase. | measurement |
| Requête | La requête HTTP elle-même (« 95 % des requêtes »), quand on parle du trafic plutôt que de la vérification. | request |
| Étape | Une requête du parcours d'un contrôle. La première, puis une par redirection suivie. La dernière est la *requête finale*, quel que soit son résultat. | step, final request |
| Périmètre de la mesure | Ce que couvrent les durées d'une URL qui suit les redirections : le parcours complet (défaut) ou la requête finale uniquement. Sans suivi, la première réponse. Dans l'API : `measure_scope`. | measurement scope |
| Temps non attribué | Le temps total moins la somme des phases : préparation et envoi de la requête, intervalles entre deux phases. Affiché, jamais réparti. | unattributed time |
| Phases | DNS, TCP, TLS, attente du serveur (TTFB, jusqu'au premier octet), téléchargement ; *Proxy* quand un proxy est utilisé (sa réponse au CONNECT, et la négociation TLS avec lui pour un proxy https). | phases |
| Disponibilité (observée) | Part des contrôles disponibles sur la période. Elle repose sur les contrôles effectués : une interruption entre deux contrôles peut passer inaperçue. Disponibilité, indisponibilité et maintenance font 100 %. | availability |
| p95 | Le temps sous lequel 95 % des contrôles ont répondu. Population : les contrôles réussis hors maintenance (indicateurs, listes) ; les contrôles chronométrés, échecs compris et maintenance exclue (graphiques). « ≈ » : estimé depuis des résumés. | p95 |
| Période demandée, période analysée | Ce que l'on a choisi, et ce qui a réellement été lu : un résumé d'une heure ou d'un jour se lit en entier. Bouton « Période de calcul ». Différent de « ≈ ». | requested / analysed period |
| Maintenance | La réponse contient le mot de maintenance de l'URL, quel que soit le code (souvent 200) : ni disponible, ni indisponible, ni incident. | maintenance |

## États d'une URL, d'un domaine, d'un groupe

| État | Quand | en, de, es, pt |
|---|---|---|
| En ligne | Le dernier contrôle a réussi, sans lenteur répétée. | Online |
| En échec | **Le dernier contrôle a échoué.** Un seul échec suffit : ce n'est pas encore une panne confirmée (voir Incident). | Failing, Fehlgeschlagen, Con fallo, Em falha |
| Lent | Les N derniers contrôles ont réussi au-delà d'un seuil de temps. | Slow |
| Sans données | Aucun contrôle récent. Ce n'est ni une panne ni une disponibilité. | No data |
| En pause | La surveillance de l'URL est suspendue : plus aucun contrôle, donc ni mesure ni alerte. À ne pas confondre avec l'actualisation de la page (« Actualisation en pause ») ni avec une alerte désactivée. | Paused |

Un domaine prend l'état de sa plus mauvaise URL ; un groupe suit ses règles ET / OU.

## Incidents et alertes

| Terme | Ce que c'est | en |
|---|---|---|
| Incident (panne, lenteur) | Ouvert après N contrôles de suite en échec (panne) ou au-delà d'un seuil (lenteur). Son *début* est le premier échec observé de la série ; il se ferme au premier contrôle réussi après lui. L'état entre deux contrôles reste inconnu. | incident (outage, slowness) |
| Alerte | La règle qui décide qu'un incident est annoncé (cases Panne, Lenteur ; alertes de groupe). « Alerte désactivée » : la règle n'annonce plus rien ; l'état continue d'être calculé. | alert |
| Notification | Ce qui est envoyé ou affiché : un mail, un message de connecteur, une entrée de la cloche. Une notification peut échouer alors que l'alerte a bien eu lieu. | notification |
| Rétabli, résolu | L'incident est fermé : un contrôle a réussi. | resolved |

## Certificat et TLS

| Terme | Ce que c'est | en |
|---|---|---|
| Certificat TLS | Le certificat présenté par le serveur, et sa chaîne. On écrit « certificat TLS », pas « SSL ». | TLS certificate |
| Destination HTTPS | Un hôte et un port que les contrôles d'une URL joignent en https : son adresse, ou celle où mène une redirection. Un proxy n'en est pas une. | HTTPS destination |
| Validation | La chaîne, le nom et les dates vérifiés par l'inspection. Un cadenas vert ne dit rien d'autre. | validation |
| Certificat refusé | Un certificat qu'un contrôle a rejeté pour une autre raison que sa date (nom absent, autorité inconnue…). | refused certificate |
| Configuration TLS | La version et la suite *négociées* par le service de collecte, et les versions et familles de suites que le serveur *accepte* (constats). Un constat sur une suite acceptée ne veut pas dire que le service de collecte l'a utilisée. | TLS configuration |

## Carte

| Libellé | Effet |
|---|---|
| Anomalies uniquement | Ne garde que les branches où une URL est en échec ou lente. |
| Tout développer | Développe tous les domaines de l'arborescence affichée. |
| Réduire les branches sans anomalie | Replie les domaines qui vont bien, sans les masquer. |
| Domaines sans groupe | Ajoute ou retire les domaines qui ne sont dans aucun groupe. |
| Point d'un domaine | Développer ou réduire ses URL. |
| Nom | Ouvrir la page de l'élément. |
| Cadenas | Consulter le certificat et la configuration TLS. |

## Conventions de rédaction

- Boutons à l'infinitif, avec un objet quand l'action peut être ambiguë ; une case à cocher décrit le filtre ; une infobulle dit la conséquence.
- Mots courts et concrets ; pas de formule administrative à la place d'un mot simple.
- Un message d'erreur dit le périmètre touché et, s'il y en a une, l'action possible ; jamais une cause inventée. Une lecture en échec n'est pas une liste vide.
- Vouvoiement dans les aides en français, pas de point-virgule dans les textes du site.
- Ne pas traduire les données saisies (noms d'URL, de groupes, de canaux).
