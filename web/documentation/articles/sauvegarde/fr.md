---
description: Sauvegardez la base et le fichier .env, restaurez-les sur une installation vide et vérifiez que les mesures sont revenues.
tache: Sauvegarder ntwrkperf ou changer de serveur
synonymes: [sauvegarde, sauvegarder, restauration, pg_dump, importer une sauvegarde, copie, backup, restore, changer de serveur, migrer, déménager, reprise après sinistre]
verifie: 2.6.11
---

Une sauvegarde complète contient une copie de la base et le fichier `.env`. Elle permet de retrouver ntwrkperf sur le même serveur ou sur un autre.

## Ce qu’il faut conserver

| Élément | Contenu | Sans lui |
|---|---|---|
| La base | URL, mesures, incidents, comptes, abonnés et réglages | Tout est perdu. |
| `SECRETS_KEY` dans `.env` | Clé de chiffrement des secrets enregistrés | Les identifiants, les jetons et le mot de passe SMTP doivent être ressaisis. |
| `PASSWORD_PEPPER` dans `.env` | Protection des mots de passe des comptes | Aucun compte ne peut se connecter avec son mot de passe. |
| `docker-compose.yml`, si vous l’avez modifié | Vos adaptations | Elles sont à refaire. |

Conservez le fichier `.env` et la copie de la base hors du serveur, dans deux endroits protégés. Ensemble, ils donnent accès à tous les secrets enregistrés.

Les journaux ne font pas partie de la sauvegarde.

## Sauvegarder la base

Lancez la commande dans le dossier de ntwrkperf. Les services peuvent rester en marche.

```bash onglet="Linux et macOS"
docker compose exec -T db pg_dump -U monitoring monitoring | gzip > sauvegarde-$(date +%F).sql.gz
gunzip -t sauvegarde-$(date +%F).sql.gz && ls -lh sauvegarde-*.sql.gz
```

```powershell onglet="Windows (PowerShell)"
$fichier = "sauvegarde-$(Get-Date -Format yyyy-MM-dd).dump"
docker compose exec -T db pg_dump -U monitoring -Fc -f /tmp/sauvegarde.dump monitoring
docker compose cp db:/tmp/sauvegarde.dump $fichier
docker compose exec -T db rm /tmp/sauvegarde.dump
Get-Item $fichier
```

Le fichier obtenu ne doit pas être vide. Sa taille augmente avec le nombre de mesures.

> [!NOTE]
> Une sauvegarde faite sous Linux ou macOS et une sauvegarde faite sous Windows n’ont pas le même format. Restaurez chacune avec la commande de l’onglet correspondant.

### Programmer une sauvegarde

Sous Linux, ajoutez une ligne à la table de l’utilisateur qui gère Docker, avec `crontab -e`. Adaptez les deux dossiers.

```text titre="crontab"
0 2 * * * cd /opt/ntwrkperf && docker compose exec -T db pg_dump -U monitoring monitoring | gzip > /var/backups/ntwrkperf-$(date +\%F).sql.gz
```

Prévoyez la suppression des anciennes copies et testez une restauration de temps en temps.

## Restaurer

La restauration se fait dans une base vide.

1. Installez ntwrkperf sur le nouveau serveur, sans démarrer les services. Voir [Installer avec Docker Compose](../installer-docker/fr.md).
2. Remplacez le fichier `.env` par celui de la sauvegarde.
3. Démarrez uniquement la base et attendez qu’elle soit prête.

   ```bash
   docker compose up -d --wait db
   ```

4. Copiez la sauvegarde dans le dossier de ntwrkperf, puis chargez-la.

   ```bash onglet="Linux et macOS"
   gunzip -c sauvegarde-2026-12-18.sql.gz | docker compose exec -T db psql -U monitoring -d monitoring -v ON_ERROR_STOP=1
   ```

   ```powershell onglet="Windows (PowerShell)"
   docker compose cp sauvegarde-2026-12-18.dump db:/tmp/sauvegarde.dump
   docker compose exec -T db pg_restore -U monitoring -d monitoring --exit-on-error /tmp/sauvegarde.dump
   docker compose exec -T db rm /tmp/sauvegarde.dump
   ```

5. Démarrez les autres services.

   ```bash
   docker compose up -d --build
   ```

Si la commande signale qu’une table existe déjà, la base n’était pas vide.

> [!WARNING]
> Pour repartir d’une base vide sur un serveur déjà utilisé, `docker compose down -v` supprime la base et les journaux. Cette suppression est définitive. Vérifiez d’abord que votre sauvegarde est lisible.

## Vérifier la restauration

1. Ouvrez le site et vérifiez que les domaines et l’historique sont présents.
2. Dans « Paramètres > Données > Base de données », comparez le nombre d’URL, de mesures et d’incidents avec l’ancienne installation.
3. Dans « Paramètres > Accès et sécurité > Clés et chiffrement », vérifiez que `SECRETS_KEY` est définie.
4. Dans « Paramètres > Exploitation > Version et état », vérifiez que l’état est « Actif ».
5. Envoyez un e-mail de test. Sa réussite confirme que le mot de passe SMTP a pu être déchiffré.

Si l’ancien serveur fonctionne encore, arrêtez-y le service de collecte avec `docker compose stop checker`. Les deux installations enverraient sinon les mêmes alertes.
