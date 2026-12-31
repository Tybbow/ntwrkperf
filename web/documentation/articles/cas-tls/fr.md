---
description: Reliez le message d’erreur à sa cause, vérifiez le nom et la chaîne de certificats, puis trouvez le serveur concerné.
tache: Corriger une erreur TLS ou de certificat
synonymes: [erreur de certificat, certificat invalide, certificat expiré, certificat refusé, erreur SSL, erreur TLS, problème SSL, autorité inconnue, certificate error, SSL error, handshake failed, x509, certificate has expired, certificate signed by unknown authority, handshake failure, connection reset by peer, EOF, chaîne incomplète]
verifie: 2.6.11
---

Suivez ces étapes quand un contrôle HTTPS échoue avant d’obtenir une réponse. Elles distinguent un certificat refusé, un désaccord sur la version de TLS et une connexion coupée.

## Localiser la phase en échec

Ouvrez la page de l’URL. La cause du dernier échec est affichée sous l’état et se termine par le nom de la phase, par exemple « (phase TLS) ». Si la phase est DNS ou TCP, la négociation n’a pas commencé et le certificat n’est pas en cause. Si le message indique aussi une étape, comme « (phase TLS, étape 2) », l’échec concerne le serveur vers lequel l’URL redirige. Cliquez sur le cadenas pour l’identifier. Dans « Destinations HTTPS », son certificat a l’état « Refusé » ou « Expiré ».

Pour les autres phases, cherchez la fin du message dans ce tableau.

| Message | Cause | Action |
|---|---|---|
| `certificate has expired or is not yet valid` | Les dates du certificat ne couvrent pas le moment du contrôle. | Renouvelez le certificat. S’il est valable, vérifiez l’horloge du serveur ntwrkperf. |
| `certificate is valid for …, not …` | Le certificat présenté appartient à un autre nom. | [Vérifiez le nom demandé](#verifier-le-nom-demande). |
| `certificate signed by unknown authority` | Le certificat est autosigné, son autorité n’est pas publique, ou il manque un certificat intermédiaire. | [Examinez la chaîne](#examiner-la-chaine-de-certificats). |
| `protocol version not supported` | Le serveur n’accepte que TLS 1.0 ou 1.1. | Activez TLS 1.2 ou 1.3 sur le serveur. |
| `handshake failure` | Aucune suite de chiffrement commune, le plus souvent. | Activez des suites récentes, avec ECDHE. |
| `certificate required` | Le serveur exige un certificat client, que ntwrkperf ne présente pas. Avec TLS 1.3, ce refus arrive pendant la phase TTFB. | Surveillez une adresse qui ne l’exige pas. |
| `EOF`, `connection reset by peer` | La connexion a été coupée pendant la négociation. | Consultez les journaux du serveur et de l’équipement placé devant lui. |
| `server gave HTTP response to HTTPS client` | Ce port répond en HTTP. | Corrigez l’adresse ou le port de l’URL. |
| « délai maximum dépassé (phase TLS) » | Le serveur a accepté la connexion, puis n’a plus répondu. | Vérifiez sa charge et le pare-feu. |

## Vérifier le nom demandé

ntwrkperf annonce au serveur le nom contenu dans l’URL (SNI). Un serveur qui ne connaît pas ce nom présente souvent le certificat d’un autre site. Lisez le certificat reçu pour ce nom depuis la machine qui héberge ntwrkperf.

```bash titre="Lire le certificat présenté pour un nom"
openssl s_client -connect www.boutique.example:443 -servername www.boutique.example </dev/null 2>/dev/null \
  | openssl x509 -noout -subject -issuer -dates -ext subjectAltName
```

```text titre="Exemple d’un certificat établi pour un autre nom"
subject=CN=autre-site.example
issuer=O=Autorité d’exemple, CN=Intermédiaire d’exemple
notBefore=Dec 30 01:40:12 2026 GMT
notAfter=Mar 30 01:40:12 2027 GMT
X509v3 Subject Alternative Name:
    DNS:autre-site.example
```

Le nom de l’URL doit figurer sous « Subject Alternative Name ». S’il manque, ajoutez ce nom à la configuration du serveur ou faites émettre un certificat qui le contient. Si l’URL impose une adresse IP, vérifiez aussi que c’est celle du bon serveur.

## Examiner la chaîne de certificats

Cliquez sur le cadenas, à la ligne « Certificat » de la page de l’URL. « Résumé de la chaîne » liste les certificats reçus et les constats indiquent le défaut relevé. Si aucune inspection n’a encore eu lieu, ou si une redirection mène à cet hôte, affichez la chaîne avec `openssl`.

```bash titre="Afficher les certificats envoyés"
openssl s_client -connect www.boutique.example:443 -servername www.boutique.example -showcerts </dev/null 2>/dev/null \
  | grep -E '^ *[0-9]+ s:|^ +i:'
```

Chaque certificat occupe deux lignes, son titulaire (`s:`) et son émetteur (`i:`).

| Chaîne envoyée | Correction |
|---|---|
| Un seul certificat, avec un émetteur différent du titulaire | Ajoutez le certificat intermédiaire à la configuration du serveur. |
| Un seul certificat, avec un émetteur identique au titulaire | Remplacez ce certificat autosigné par celui d’une autorité reconnue. |
| Une chaîne complète, dont l’autorité appartient à votre entreprise | ntwrkperf ne reconnaît que les autorités publiques. Pour un serveur interne, voir « Ignorer les erreurs de certificat » dans [Imposer une adresse IP de destination](../ip-imposee/fr.md#certificat-non-verifie). |

> [!NOTE]
> Un navigateur peut retrouver seul un certificat intermédiaire manquant et ouvrir le site sans avertissement. Les applications et les clients d’API échouent souvent, comme ntwrkperf.

## Expliquer un échec intermittent

Un certificat renouvelé sur une partie seulement des serveurs produit des échecs qui vont et viennent.

1. Dans la liste « Requêtes », comparez l’adresse IP des contrôles en échec et celle des contrôles réussis.
2. Si les échecs partagent une adresse, lisez le certificat de ce serveur. Remplacez `www.boutique.example:443` par son adresse et son port après `-connect`, et gardez le nom après `-servername`.
3. Si le nom mène toujours à la même adresse, un répartiteur choisit le serveur. Ajoutez une URL par serveur, comme dans [Identifier un serveur lent derrière un répartiteur](../cas-repartiteur/fr.md).

## Conserver les éléments utiles

Avant de corriger, relevez l’heure du premier échec, le message complet, l’adresse IP contactée et l’empreinte SHA-256 du certificat, visible dans la fenêtre du cadenas. Après la correction, attendez le contrôle suivant ou lancez-en un avec « Interroger maintenant », sur la page de modification de l’URL. « Changements de certificat » garde la trace du remplacement.

[Certificat et configuration TLS](../certificat-tls/fr.md) décrit tous les constats de l’inspection.
