---
description: Limitez les exports à certains domaines ou à certaines URL, puis vérifiez ce qui a réellement été retenu.
tache: Produire un rapport pour un seul client
synonymes: [domainIds, urlIds, filtrer, sélection de domaines, certains domaines, un seul client, selected domains, introuvables, filtre du rapport]
verifie: 2.6.11
---

Sans filtre, le rapport contient toutes les URL visibles avec votre accès. Deux clés de `config.ini` le limitent aux domaines et aux URL de votre choix.

## Trouver les identifiants

L’identifiant figure dans l’adresse de la page, par exemple `/domains/FAz5q3b9Sx` pour un domaine et `/monitors/1a9lrXRwQs` pour une URL. Il se trouve aussi dans le fichier `urls.csv` d’un premier rapport.

Un identifiant compte 10 caractères. Les majuscules et les minuscules sont distinctes.

## Examiner les filtres disponibles

```ini titre="config.ini"
[filter]
domainIds=FAz5q3b9Sx, 4qDY5rI8ZO
urlIds=1a9lrXRwQs
```

| Clé | Effet |
|---|---|
| `domainIds` | Toutes les URL des domaines indiqués |
| `urlIds` | Les URL indiquées, quel que soit leur domaine |
| Les deux | Les deux listes s’ajoutent |

Séparez les identifiants par des virgules ou des espaces.

## Tester une sélection

Lancez le script vers un nouveau dossier, pour ne pas modifier vos fichiers habituels.

```bash titre="Python" onglet="Python"
python3 rapport_ntwrkperf.py essai-filtre > resume.json
```

```powershell titre="PowerShell" onglet="PowerShell"
.\rapport_ntwrkperf.ps1 essai-filtre > resume.json
```

## Vérifier les domaines exportés

La partie `filtre` du résumé reprend votre demande. `introuvables` contient les identifiants qui ne correspondent à rien.

```json titre="Extrait du résumé"
{
  "filtre": {
    "domaines": ["AbCdEfGhIj"],
    "urls": ["1a9lrXRwQs"],
    "introuvables": ["AbCdEfGhIj"]
  }
}
```

Un identifiant introuvable ne provoque pas d’échec et le code de sortie reste 0. Vérifiez cette liste après chaque changement de filtre. La cause est une faute de frappe, une URL supprimée ou un domaine que votre clé ne peut pas lire.

Si aucune URL ne correspond, le script affiche « Aucune URL à lire » et se termine avec le code 1.

## Conserver les rapports déjà produits

`urls.csv` ne contient que les URL de la dernière exécution. Utilisez un dossier par périmètre si vous produisez plusieurs rapports, par exemple un par client.

Dans un même dossier, un filtre plus étroit ne remplace jamais une archive plus complète. Voir [Archiver les exports et reprendre après un échec](../rapport-reprise/fr.md).
