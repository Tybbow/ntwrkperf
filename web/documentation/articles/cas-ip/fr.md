---
description: Mesurez un même site en IPv4 et en IPv6, avec deux URL, pour savoir si l’un des deux chemins est plus lent ou moins fiable.
tache: Comparer IPv4 et IPv6
synonymes: [IPv6 lent, IPv4 plus rapide, comparer IPv4 et IPv6, double pile, IPv6 slower, happy eyeballs, network is unreachable]
verifie: 2.6.11
---

Un visiteur qui dispose d’IPv4 et d’IPv6 passe de l’un à l’autre sans le remarquer, et une seule URL en « Automatique » fait de même. Une panne de l’IPv6 peut donc rester invisible.

## Fixer le nom et les adresses

Vérifiez d’abord que le nom possède les deux types d’adresses.

```bash titre="Lister les adresses IPv4 et IPv6"
dig +short A www.boutique.example
dig +short AAAA www.boutique.example
```

1. Ajoutez l’URL et nommez-la, par exemple « Boutique, IPv4 ».
2. Dans la partie « Connexion », réglez « Version IP » sur « IPv4 ».
3. Choisissez « Tester sans enregistrer », vérifiez l’adresse obtenue, puis enregistrez.
4. Recommencez avec la même adresse, le nom « Boutique, IPv6 » et « Version IP » sur « IPv6 ».
5. Gardez la même méthode, la même fréquence et le même délai pour les deux.

« Version IP » est aussi proposé dans « Mes URL ». Les deux URL comptent alors chacune dans votre limite.

| Résultat du test en IPv6 | Signification |
|---|---|
| `no such host` | Le nom n’a pas d’adresse IPv6. |
| `network is unreachable` | Le serveur ntwrkperf, ou le réseau de ses conteneurs Docker, n’a pas d’accès IPv6. |

Si le nom a plusieurs adresses dans une même famille, l’administrateur peut en fixer une avec « IP à contacter ». Vous comparez ainsi toujours les deux mêmes serveurs.

## Alterner les mesures

Avec la même fréquence, les deux URL reçoivent autant de contrôles, mais pas au même instant. Vous ne pouvez pas régler leur ordre. Comparez donc des périodes de plusieurs heures, qui contiennent des moments calmes et des moments chargés, et non deux contrôles isolés.

## Comparer les phases

Ouvrez les deux URL sur la même période. La page du domaine permet aussi de superposer leur p95 dans « Latence p95 par URL ».

| Phase | Ce qu’indique un écart durable |
|---|---|
| DNS | Les deux types d’adresses ne sont pas gardés en cache au même moment. L’écart ne dit rien du trajet. |
| Connexion | Un des deux trajets réseau est plus long. C’est la phase la plus utile pour cette comparaison. |
| TLS | Elle suit la phase Connexion, car elle demande un ou deux allers-retours. |
| TTFB | Au-delà de l’écart de Connexion, les deux adresses mènent sans doute à des serveurs différents. |
| Téléchargement | Le débit diffère entre les deux trajets. |

Comparez ensuite la disponibilité. Des échecs présents seulement en IPv6, avec « bloqué à l’étape Connexion », indiquent un problème de routage ou de pare-feu propre à cette famille.

## Conclure

- Si l’IPv6 est plus lent ou échoue, transmettez les heures, l’adresse contactée et les durées de connexion à l’hébergeur du site.
- Si les deux séries se ressemblent, supprimez une des deux URL ou mettez-la en pause.

[Résolution IPv4 et IPv6](../famille-ip/fr.md) explique le comportement du réglage « Automatique ».
