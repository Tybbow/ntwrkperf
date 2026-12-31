<#
Rapport ntwrkperf : la disponibilité et les mesures de vos URL pour « hier » (yesterday) et pour
« le mois précédent » (last_month), en CSV prêts pour Power BI, un dossier par domaine.

La progression s'affiche à part, le résumé en JSON sur la sortie standard.
Rien à installer : Windows PowerShell 5.1 et PowerShell 7 conviennent.

Les réglages (adresse du site, clé d'API, fuseau horaire, filtre, dossier, proxy) sont dans config.ini,
à côté du script. Priorité : paramètre en ligne de commande > config.ini > valeur par défaut.

Usage : .\rapport_ntwrkperf.ps1 [dossier] [-Quiet]
        dossier   dossier des CSV (défaut : celui de config.ini)
        -Quiet    n'affiche pas la progression (planificateur). Les erreurs et le JSON restent.
#>
param([string]$Dossier, [switch]$Quiet)

$ErrorActionPreference = "Stop"
# Les nombres s'écrivent avec un point dans les CSV, quelle que soit la langue de Windows (143.68 et non 143,68).
[System.Threading.Thread]::CurrentThread.CurrentCulture = [System.Globalization.CultureInfo]::InvariantCulture

# Sortie redirigée (cron, planificateur, « > fichier.json » depuis un autre programme) : les messages vont sur la sortie
# d'erreur, car PowerShell enverrait sinon le flux d'information avec le JSON.
$redirige = $false
try { $redirige = [Console]::IsOutputRedirected -or [Console]::IsErrorRedirected } catch { }
if ($redirige) { try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch { } }

# ---------------------------------------------------------------------------------------------------------- messages

# Un texte affichable : sans retour à la ligne, sans identifiant ni paramètre dans les adresses.
function Propre($texte) {
    $t = [regex]::Replace([string]$texte, '[\x00-\x1f\x7f]+', ' ')
    $t = [regex]::Replace($t, '([A-Za-z][A-Za-z0-9+.-]*://)[^/\s@]*@', '$1')
    [regex]::Replace($t, '(https?://[^\s?#"'']+)[?#][^\s"'']*', '$1')
}

function Ecrire-Message([string]$texte, [switch]$Alerte) {
    if ($redirige) { [Console]::Error.WriteLine($texte) }
    elseif ($Alerte) { Write-Warning $texte }
    else { Write-Information $texte -InformationAction Continue }
}

# La progression, horodatée à l'heure de la machine. -Suite : ligne rattachée à la précédente.
function Dire([string]$texte = "", [switch]$Suite) {
    if (-not $progression) { return }
    $marge = if ($Suite) { " " * 11 } else { "[$((Get-Date).ToString('HH:mm:ss'))] " }
    if ($texte) { Ecrire-Message ($marge + (Propre $texte)) } else { Ecrire-Message "" }
}

# Une erreur ou un avertissement : affiché même en mode silencieux.
function Alerter([string]$texte, [string]$niveau = "ERREUR") {
    Ecrire-Message "[$((Get-Date).ToString('HH:mm:ss'))] $niveau : $(Propre $texte)" -Alerte
}

function Nombre($n) { ([double]$n).ToString("N0", [System.Globalization.CultureInfo]::InvariantCulture).Replace(",", " ") }
function Pourcent($v) { ([double]$v).ToString("0.00").Replace(".", ",") + " %" }
function Duree([double]$secondes) {
    if ($secondes -lt 10) { return $secondes.ToString("0.0").Replace(".", ",") + " s" }
    if ($secondes -lt 60) { return "$([math]::Floor($secondes)) s" }
    "{0} min {1:00} s" -f [math]::Floor($secondes / 60), [math]::Floor($secondes % 60)
}
function Pluriel($n, [string]$mot, [string]$mots) {
    if (-not $mots) { $mots = "${mot}s" }
    "$(Nombre $n) $(if ($n -lt 2) { $mot } else { $mots })"
}
$mois = @("janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre")
function Nom-Periode($periode, $jour) {
    if ($periode -eq "yesterday") {
        if ($jour) { return "Hier · $($jour.Substring(8, 2))/$($jour.Substring(5, 2))/$($jour.Substring(0, 4))" }
        return "hier"
    }
    if (-not $jour) { return "mois précédent" }
    $nom = $mois[[int]$jour.Substring(5, 2) - 1]
    "$($nom.Substring(0, 1).ToUpper())$($nom.Substring(1)) $($jour.Substring(0, 4))"
}

# ---------------------------------------------------------------------------------------------------------- réglages

# Lecture d'un fichier .ini : @{ section = @{ clé = valeur } }. Les lignes commençant par ; ou # sont ignorées.
function Parse-IniFile($fichier) {
    $ini = @{}
    $section = "global"
    $ini[$section] = @{}
    switch -regex -file $fichier {
        "^\s*[;#]" { continue }
        "^\[(.+)\]\s*$" { $section = $matches[1].Trim(); $ini[$section] = @{} }
        "^\s*([^=]+?)\s*=\s*(.*?)\s*$" { $ini[$section][$matches[1]] = $matches[2] }
    }
    return $ini
}

# Valeur d'une clé du .ini, ou la valeur par défaut si la section, la clé ou la valeur manque.
function Reglage($section, $cle, $defaut = "") {
    if ($ini.ContainsKey($section) -and $ini[$section][$cle]) { return $ini[$section][$cle] }
    return $defaut
}

function Arret-Config([string]$message) {
    Ecrire-Message "ERROR -2 : config.ini invalide ($configPath) : $message" -Alerte
    exit 0xDEAD
}

# config.ini, à côté du script.
$ini = @{}
$configPath = Join-Path $PSScriptRoot "config.ini"
if (Test-Path -LiteralPath $configPath) {
    try { $ini = Parse-IniFile $configPath }
    catch { Arret-Config $_.Exception.Message }
}
$base = (Reglage "server" "url" "http://localhost:3000").TrimEnd("/")
$cle = Reglage "server" "apiKey"
$fuseau = Reglage "server" "timezone" "Europe/Paris"
$proxy = Reglage "network" "proxy"
$proxyUser = Reglage "network" "proxyUser"
$proxyPassword = Reglage "network" "proxyPassword"
$delai = 0
if (-not [int]::TryParse((Reglage "network" "timeout" "600"), [ref]$delai)) { Arret-Config "timeout doit être un nombre de secondes" }
# Les identifiants d'une clé de [filter], séparés par des virgules ou des espaces, sans doublon.
# Les identifiants distinguent majuscules et minuscules : d'où -ccontains et -cnotcontains plus bas.
function Liste($cle) { (Reglage "filter" $cle) -split "[,\s]+" | Where-Object { $_ } | Select-Object -Unique }
$domainesChoisis = @(Liste "domainIds")
$urlsChoisies = @(Liste "urlIds")
$filtre = ($domainesChoisis.Count + $urlsChoisies.Count) -gt 0
$disposition = (Reglage "output" "layout" "domain").ToLowerInvariant()
if (@("domain", "flat") -cnotcontains $disposition) { Arret-Config "layout doit valoir domain ou flat" }
$valeurProgression = (Reglage "output" "progress" "true").ToLowerInvariant()
if (@("true", "false", "1", "0", "yes", "no", "oui", "non", "on", "off") -cnotcontains $valeurProgression) {
    Arret-Config "progress doit valoir true ou false"
}
$progression = -not $Quiet -and (@("true", "1", "yes", "oui", "on") -ccontains $valeurProgression)
# Le paramètre de la ligne de commande l'emporte. Un chemin de config.ini part du dossier du script.
if (-not $PSBoundParameters.ContainsKey("Dossier")) {
    $Dossier = Reglage "output" "folder" "rapport"
    if (-not [System.IO.Path]::IsPathRooted($Dossier)) { $Dossier = Join-Path $PSScriptRoot $Dossier }
}
$Dossier = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Dossier)

# Le proxy de config.ini, avec son authentification Basic. Vide : connexion directe.
$proxyWeb = $null
if ($proxy) {
    $proxyWeb = New-Object System.Net.WebProxy($proxy)
    if ($proxyUser) { $proxyWeb.Credentials = New-Object System.Net.NetworkCredential($proxyUser, $proxyPassword) }
}

# Les périodes de l'API : hier (yesterday) et le mois précédent (last_month).
$periodes = @("yesterday", "last_month")
$noteMois = "mois déjà écrit, fichiers non refaits"
$temporaire = ".tmp-ntwrkperf-"   # fichier de travail, sur le même volume que sa destination
$precedent = ".precedent-"        # version remplacée, le temps de publier la nouvelle
$bornes = @{}                     # pour chaque période, les bornes données par l'API au premier appel
$pannes = 0                       # requêtes de suite sans réponse du serveur
$colonnesExport = $null           # les colonnes des mesures, les mêmes pour tous les exports
# CSV en UTF-8 avec BOM : Excel et Power BI lisent bien les accents.
$encodage = if ($PSVersionTable.PSVersion.Major -ge 6) { "utf8BOM" } else { "UTF8" }
$utf8 = New-Object System.Text.UTF8Encoding($false)

# ---------------------------------------------------------------------------------------------------------- API

# Une opération n'a pas abouti. fatal : inutile de continuer.
function Echec([string]$message, [bool]$fatal = $false) {
    $e = New-Object System.Exception($message)
    $e.Data["fatal"] = $fatal
    $e
}

# Appelle l'API et retourne la réponse ouverte. La clé d'API, si elle existe, part dans l'en-tête X-API-Key.
function Appel($chemin, $params = @{}) {
    $requete = (@($params.Keys) | ForEach-Object { "$_=$([uri]::EscapeDataString($params[$_]))" }) -join "&"
    $url = "$base$chemin" + $(if ($requete) { "?$requete" })
    try {
        $demande = [System.Net.HttpWebRequest]::Create($url)
        $demande.Proxy = $proxyWeb
        $demande.Timeout = $delai * 1000
        $demande.ReadWriteTimeout = $delai * 1000
        if ($cle) { $demande.Headers.Add("X-API-Key", $cle) }
        # Attente par tranches : GetResponse() ne laisserait Ctrl+C agir qu'à l'arrivée de la réponse.
        $attente = $demande.GetResponseAsync()
        $chrono = [System.Diagnostics.Stopwatch]::StartNew()
        try {
            while (-not $attente.Wait(200)) {   # le délai maximal ne s'applique pas seul à une requête asynchrone
                if ($chrono.Elapsed.TotalSeconds -ge $delai) { throw (New-Object System.TimeoutException "délai de $delai s dépassé") }
            }
        }
        finally { if (-not $attente.IsCompleted) { $demande.Abort() } }
        $reponse = $attente.Result
    }
    catch {
        $ex = $_.Exception
        while ($ex -and -not ($ex -is [System.Net.WebException])) { $ex = $ex.InnerException }
        if ($ex -and $ex.Response) {
            $script:pannes = 0
            $code = [int]$ex.Response.StatusCode
            $cause = "le serveur a répondu $code"
            try {
                $lecteur = New-Object System.IO.StreamReader($ex.Response.GetResponseStream(), [System.Text.Encoding]::UTF8)
                # L'interface répond {"error": true, "message": "…"}, l'API seule {"error": "…"}.
                $corps = $lecteur.ReadToEnd() | ConvertFrom-Json
                $detail = [string]$corps.message
                if (-not $detail -and $corps.error -is [string]) { $detail = $corps.error }
                if ($detail) { $cause += " ($($detail.Substring(0, [math]::Min(200, $detail.Length))))" }
            }
            catch { }
            finally { $ex.Response.Close() }
            throw (Echec $cause ($code -eq 401 -or $code -eq 403))
        }
        $script:pannes++
        throw (Echec "connexion impossible : $($_.Exception.GetBaseException().Message)" ($script:pannes -ge 3))
    }
    $script:pannes = 0
    $reponse
}

# Le texte est décodé en UTF-8 ici : PowerShell 5.1 se tromperait sur les accents, et PowerShell 7 transformerait les
# dates en heure de la machine, en perdant le décalage du fuseau.
function Lire-Texte($chemin, $params = @{}) {
    $reponse = Appel $chemin $params
    try { (New-Object System.IO.StreamReader($reponse.GetResponseStream(), [System.Text.Encoding]::UTF8)).ReadToEnd() }
    catch { throw (Echec "réponse illisible : $($_.Exception.GetBaseException().Message)") }
    finally { $reponse.Close() }
}

# ---------------------------------------------------------------------------------------------------------- fichiers

function Chemin($dossierCible, $nom) { [System.IO.Path]::Combine($dossierCible, $nom) }
function Temporaire($dossierCible, $nom) { Chemin $dossierCible "$temporaire$PID-$nom" }

# Les fichiers de travail laissés par une exécution arrêtée de force, après un jour.
function Nettoyer-Temporaires($dossierCible) {
    Get-ChildItem -LiteralPath $dossierCible -File -Force -Filter "$temporaire*" |
        Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-1) } |
        ForEach-Object { Remove-Item -LiteralPath $_.FullName -Force -ErrorAction SilentlyContinue }
}

function Remplacer($source, $cible) {
    if ([System.IO.File]::Exists($cible)) { [System.IO.File]::Replace($source, $cible, [NullString]::Value) }
    else { [System.IO.File]::Move($source, $cible) }
}

function Ouvrir-Csv($chemin) {
    $flux = New-Object System.IO.StreamWriter($chemin, $false, (New-Object System.Text.UTF8Encoding($true)))
    $flux.NewLine = "`r`n"
    $flux
}

# Un enregistrement CSV, qui peut tenir sur plusieurs lignes : on lit tant qu'un guillemet reste ouvert.
function Lire-Enregistrement($lecteur) {
    $ligne = $lecteur.ReadLine()
    if ($null -eq $ligne) { return $null }
    $guillemets = $ligne.Length - $ligne.Replace('"', '').Length
    while ($guillemets % 2) {
        $suite = $lecteur.ReadLine()
        if ($null -eq $suite) { throw (Echec "export interrompu : ligne incomplète") }
        $guillemets += $suite.Length - $suite.Replace('"', '').Length
        $ligne += "`n" + $suite
    }
    $ligne
}
$entreGuillemets = New-Object System.Text.RegularExpressions.Regex('"[^"]*"')
function Champs($enregistrement) { $entreGuillemets.Replace($enregistrement, "").Split(",").Length }

# Un CSV complet, écrit à côté puis mis en place : jamais de fichier à moitié écrit.
function Ecrire-Lignes($chemin, $lignes) {
    $tmp = Temporaire ([System.IO.Path]::GetDirectoryName($chemin)) ([System.IO.Path]::GetFileName($chemin))
    try {
        $lignes | Export-Csv -LiteralPath $tmp -NoTypeInformation -Encoding $encodage
        Remplacer $tmp $chemin
    }
    finally { if ([System.IO.File]::Exists($tmp)) { Remove-Item -LiteralPath $tmp -Force } }
}

function Ecrire-Json($chemin, $contenu) {
    $tmp = Temporaire ([System.IO.Path]::GetDirectoryName($chemin)) ([System.IO.Path]::GetFileName($chemin))
    [System.IO.File]::WriteAllText($tmp, (ConvertTo-Json -InputObject $contenu -Depth 6), $utf8)
    Remplacer $tmp $chemin
}

function Lire-FichierJson($chemin) {
    if (-not [System.IO.File]::Exists($chemin)) { return $null }
    try { [System.IO.File]::ReadAllText($chemin, [System.Text.Encoding]::UTF8) | ConvertFrom-Json }
    catch { $null }
}

function Empreinte($chemin) { (Get-FileHash -LiteralPath $chemin -Algorithm SHA256).Hash.ToLowerInvariant() }

function Noms-Paire($jour) { "disponibilite_$jour.csv"; "mesures_$jour.csv"; "manifeste_$jour.json" }

# Le manifeste d'une paire complète et intacte, ou rien.
function Paire-Valide($dossierCible, $jour, $domaineId) {
    $noms = @(Noms-Paire $jour)
    $m = Lire-FichierJson (Chemin $dossierCible $noms[2])
    if (-not $m -or $m.domaine_id -cne $domaineId -or $m.jour -ne $jour) { return $null }
    foreach ($nom in $noms[0], $noms[1]) {
        $attendu = $m.fichiers.$nom
        $fichier = Chemin $dossierCible $nom
        if (-not $attendu -or -not [System.IO.File]::Exists($fichier)) { return $null }
        if ((New-Object System.IO.FileInfo($fichier)).Length -ne $attendu.octets -or (Empreinte $fichier) -ne $attendu.sha256) { return $null }
    }
    $m
}

# Après un arrêt au milieu d'une publication : remet en place la version précédente si la nouvelle est incomplète.
function Reprendre($dossierCible, $jour, $domaineId) {
    $noms = @(Noms-Paire $jour)
    $anciens = @($noms[0], $noms[1] | Where-Object { [System.IO.File]::Exists((Chemin $dossierCible "$precedent$_")) })
    if (-not $anciens.Count) { return }
    $intacte = $null -ne (Paire-Valide $dossierCible $jour $domaineId)
    foreach ($nom in $anciens) {
        $ancien = Chemin $dossierCible "$precedent$nom"
        if ($intacte) { Remove-Item -LiteralPath $ancien -Force } else { Remplacer $ancien (Chemin $dossierCible $nom) }
    }
}

# Met en place les deux CSV, puis le manifeste, écrit en dernier : lui seul dit que la paire est complète.
function Publier-Paire($dossierCible, $jour, $travail, $manifeste) {
    $noms = @(Noms-Paire $jour)
    $fichiers = [ordered]@{}
    foreach ($i in 0, 1) {
        $fichiers[$noms[$i]] = [ordered]@{ octets = (New-Object System.IO.FileInfo($travail[$i])).Length; sha256 = Empreinte $travail[$i] }
    }
    $manifeste["fichiers"] = $fichiers
    foreach ($nom in $noms[0], $noms[1]) {
        $cible = Chemin $dossierCible $nom
        if ([System.IO.File]::Exists($cible)) { Remplacer $cible (Chemin $dossierCible "$precedent$nom") }
    }
    Remplacer $travail[0] (Chemin $dossierCible $noms[0])
    Remplacer $travail[1] (Chemin $dossierCible $noms[1])
    Ecrire-Json (Chemin $dossierCible $noms[2]) $manifeste
    foreach ($nom in $noms[0], $noms[1]) {
        $ancien = Chemin $dossierCible "$precedent$nom"
        if ([System.IO.File]::Exists($ancien)) { Remove-Item -LiteralPath $ancien -Force }
    }
}

# Le même nom de dossier sous Windows et sous Linux, quel que soit le nom du domaine.
function Nom-Dossier([string]$nom) {
    $n = $nom.Normalize([System.Text.NormalizationForm]::FormC).Trim() -replace '[^\p{L}\p{N}._-]', '_'
    if ($n.Length -gt 100) { $n = $n.Substring(0, 100) }
    $n = $n.Trim('.')
    if (-not $n.Trim('_')) { return "domaine" }
    if ($n -match '^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)' -or $n -eq "_secours") { $n = "_$n" }
    $n
}

# Le dossier d'un domaine. Deux domaines de même nom (deux espaces) sont séparés par leur identifiant.
function Dossier-Domaine($domaine, $noms) {
    $baseNom = Nom-Dossier $domaine.name
    $suffixe = "$baseNom~$($domaine.id)"
    $proprietaire = { param($nom) (Lire-FichierJson ([System.IO.Path]::Combine($Dossier, $nom, "dossier.json"))).domaine_id }
    if ((& $proprietaire $suffixe) -ceq $domaine.id) { return $suffixe }
    $actuel = & $proprietaire $baseNom
    if ($actuel -ceq $domaine.id) { return $baseNom }
    if ($noms[$baseNom] -gt 1 -or $actuel) { return $suffixe }
    $baseNom
}

# Le même filtre et le même fuseau retrouvent le même dossier : pas de nouvelle copie à chaque exécution.
function Dossier-Secours($nom, $urls) {
    $ids = [string[]]@($urls | ForEach-Object { $_.url_id })
    [System.Array]::Sort($ids, [System.StringComparer]::Ordinal)
    $octets = [System.Text.Encoding]::UTF8.GetBytes((@($fuseau) + $ids) -join "`n")
    $hachage = [System.Security.Cryptography.SHA256]::Create()
    $condense = -join ($hachage.ComputeHash($octets)[0..3] | ForEach-Object { $_.ToString("x2") })
    [System.IO.Path]::Combine($Dossier, "_secours", $nom, $condense)
}

function Chemin-Relatif($chemin) { $chemin.Substring($Dossier.TrimEnd('\', '/').Length + 1).Replace('\', '/') }

# ---------------------------------------------------------------------------------------------------------- données

# Tous les domaines visibles, en un seul appel. Les parenthèses déroulent la liste : sans elles, Windows PowerShell 5.1
# la rend en un seul objet.
function Get-Domains { (Lire-Texte "/api/domains" | ConvertFrom-Json) }

# Les URL retenues d'un domaine. Avec un filtre : celles des domaines choisis, et les URL choisies.
function Get-URLs($d) {
    foreach ($u in (Lire-Texte "/api/domains/$($d.id)" | ConvertFrom-Json).urls) {
        if ($filtre -and $domainesChoisis -cnotcontains $d.id -and $urlsChoisies -cnotcontains $u.id) { continue }
        [pscustomobject][ordered]@{ domaine_id = $d.id; domaine = $d.name; url_id = $u.id
                                    nom = $u.name; url = $u.url; page_accueil = $u.is_home }
    }
}

function Jour($periode) {
    $debut = $bornes[$periode][0]
    if ($periode -eq "last_month") { $debut.Substring(0, 7) } else { $debut.Substring(0, 10) }
}

# Les statistiques d'une URL. Leurs bornes sont des jours entiers du fuseau, les mêmes pour toutes les URL.
function Get-Stats($u, $periode) {
    try {
        $texte = Lire-Texte "/api/monitors/$($u.url_id)/stats" @{ range = $periode; tz = $fuseau }
        $st = $texte | ConvertFrom-Json
        $since = [regex]::Match($texte, '"since":"([^"]+)"').Groups[1].Value
        $until = [regex]::Match($texte, '"until":"([^"]+)"').Groups[1].Value
        if ($since.Length -lt 19 -or $until.Length -lt 19 -or $since.Substring(11, 8) -ne "00:00:00" -or $until.Substring(11, 8) -ne "00:00:00" -or
            ($periode -eq "last_month" -and $since.Substring(8, 2) -ne "01")) {
            throw (Echec "bornes inattendues pour la période : $since → $until")
        }
        if (-not $bornes.ContainsKey($periode)) { $bornes[$periode] = @($since, $until) }
        if ($bornes[$periode][0] -ne $since -or $bornes[$periode][1] -ne $until) {
            throw (Echec "la période a changé pendant l'exécution (passage de minuit) : relancez le script" $true)
        }
    }
    catch {
        $_.Exception.Data["etape"] = "disponibilité"; $_.Exception.Data["url_id"] = $u.url_id
        throw
    }
    $st | Add-Member -NotePropertyName since_texte -NotePropertyValue $since
    $st | Add-Member -NotePropertyName until_texte -NotePropertyValue $until
    # Le dernier changement de périmètre de la période : les durées ne portent ensuite que sur les mesures qui lui sont comparables.
    $changements = [regex]::Matches([regex]::Match($texte, '"scope_changes":\[[^\]]*\]').Value, '"at":"([^"]+)"')
    $depuis = if ($changements.Count) { $changements[$changements.Count - 1].Groups[1].Value } else { $null }
    $st | Add-Member -NotePropertyName perimetre_depuis -NotePropertyValue $depuis
    $st
}

function Ligne-Disponibilite($u, $st) {
    [pscustomobject][ordered]@{
        debut = $st.since_texte; fin = $st.until_texte
        domaine_id = $u.domaine_id; domaine = $u.domaine; url_id = $u.url_id; nom = $u.nom; url = $u.url
        page_accueil = $u.page_accueil; requetes = $st.checks; reussies = $st.successes
        disponibilite_pct = $st.uptime_pct; dns_ms = $st.avg_dns_ms; connexion_ms = $st.avg_connect_ms
        tls_ms = $st.avg_tls_ms; ttfb_ms = $st.avg_ttfb_ms; download_ms = $st.avg_download_ms
        total_moyen_ms = $st.avg_total_ms; total_p95_ms = $st.p95_total_ms; total_max_ms = $st.max_total_ms
        exclues = $st.excluded_checks; perimetre = $st.measure_scope; perimetre_depuis = $st.perimetre_depuis
    }
}

# Les statistiques d'une archive, par URL : elles suffisent au résumé, sans nouvel appel.
function Lire-Disponibilite($chemin) {
    $valeurs = New-Object System.Collections.Hashtable   # les identifiants distinguent majuscules et minuscules
    $valeur = {
        param($t)
        if ($t -eq "") { return $null }
        $v = [double]::Parse($t, [System.Globalization.CultureInfo]::InvariantCulture)
        if ($v -eq [math]::Floor($v)) { [long]$v } else { $v }
    }
    foreach ($l in Import-Csv -LiteralPath $chemin -Encoding UTF8) {
        $valeurs[$l.url_id] = [pscustomobject]@{ requetes = [long]$l.requetes; reussies = [long]$l.reussies
                                                 disponibilite_pct = & $valeur $l.disponibilite_pct }
    }
    $valeurs
}

function Valeurs-Lignes($lignes) {
    $valeurs = New-Object System.Collections.Hashtable
    foreach ($l in $lignes) { $valeurs[$l.url_id] = $l }
    $valeurs
}

# Les mesures d'une URL, écrites au fil de la réception. Retourne leur nombre.
function Exporter($u, $periode, $sortie, $avecEntete) {
    $n = 0
    $attente = [System.Diagnostics.Stopwatch]::StartNew()
    $reponse = Appel "/api/monitors/$($u.url_id)/export" @{ range = $periode; tz = $fuseau; format = "csv" }
    try {
        $lecteur = New-Object System.IO.StreamReader($reponse.GetResponseStream(), [System.Text.Encoding]::UTF8)
        $entete = Lire-Enregistrement $lecteur
        if (-not $entete -or $entete -notmatch "heure_utc") { throw (Echec "export sans en-tête") }
        if ($null -eq $script:colonnesExport) { $script:colonnesExport = $entete }
        elseif ($entete -cne $script:colonnesExport) { throw (Echec "les colonnes de l'export ont changé d'une URL à l'autre") }
        if ($avecEntete) { $sortie.WriteLine("domaine_id,url_id," + $entete) }
        $champs = Champs $entete
        $prefixe = "$($u.domaine_id),$($u.url_id),"
        while ($null -ne ($ligne = Lire-Enregistrement $lecteur)) {
            if ((Champs $ligne) -ne $champs) { throw (Echec "export interrompu : ligne incomplète") }
            $sortie.WriteLine($prefixe + $ligne)
            $n++
            if ($attente.Elapsed.TotalSeconds -ge 10) {
                $attente.Restart()
                Dire "… $(Nombre $n) mesures reçues" -Suite
            }
        }
    }
    catch {
        if ($_.Exception.Data.Contains("fatal")) { throw }
        throw (Echec "export interrompu : $($_.Exception.GetBaseException().Message)")
    }
    finally { $reponse.Close() }
    $n
}

function Libelle($u) { if ($u.nom) { $u.nom } else { $u.url_id } }

$perimetres = @{ path = "le parcours complet"; final = "la requête finale"; first_response = "la première réponse" }

# Les durées d'une période où le périmètre de la mesure a changé ne portent pas sur toutes ses mesures : il faut le savoir.
function Signaler-Perimetre($u, $st) {
    if (-not $st.perimetre_depuis) { return }
    $porte = $perimetres[[string]$st.measure_scope]
    if (-not $porte) { $porte = "le dernier périmètre" }
    $ecartes = if ($st.excluded_checks) { Pluriel $st.excluded_checks "contrôle écarté" "contrôles écartés" } else { "aucun contrôle écarté" }
    Alerter "$($u.domaine) · $(Libelle $u) : le périmètre de la mesure a changé pendant la période, les durées portent sur $porte ($ecartes)" "ATTENTION"
}

# La disponibilité puis les mesures de chaque URL d'un domaine.
function Get-Monitors($urls, $periode, $connues, $sortie) {
    $lignes = New-Object 'System.Collections.Generic.List[object]'
    $total = 0; $complet = $true; $i = 0
    foreach ($u in $urls) {
        $i++
        $debutLigne = "      [$i/$($urls.Count)] $(Libelle $u) — "
        $st = $connues[$u.url_id]
        if (-not $st) {
            Dire ($debutLigne + "Récupération de la disponibilité…")
            $st = Get-Stats $u $periode
        }
        if ($st.checks) { Dire ($debutLigne + "$(Pourcent $st.uptime_pct) sur $(Pluriel $st.checks 'contrôle').") }
        else { Dire ($debutLigne + "aucun contrôle sur la période.") }
        Signaler-Perimetre $u $st
        try {
            Dire ($debutLigne + "Téléchargement des mesures…")
            $depart = [System.Diagnostics.Stopwatch]::StartNew()
            $n = Exporter $u $periode $sortie ($i -eq 1)
            Dire ($debutLigne + "$(Pluriel $n 'mesure enregistrée' 'mesures enregistrées') en $(Duree $depart.Elapsed.TotalSeconds).")
            if ($n -lt $st.checks) {
                # Des résumés dans la période lue : les mesures détaillées les plus anciennes sont purgées.
                $resolutions = if ($st.coverage) { @($st.coverage.resolutions) -join "," } else { "raw" }
                if ($resolutions -eq "raw") { throw (Echec "export interrompu : $(Nombre $n) mesures reçues pour $(Nombre $st.checks) contrôles") }
                $complet = $false
                Alerter "$($u.domaine) · $(Libelle $u) : $(Nombre ($st.checks - $n)) mesures détaillées ne sont plus conservées par le serveur, elles manquent dans ce fichier" "ATTENTION"
            }
        }
        catch {
            $_.Exception.Data["etape"] = "mesures"; $_.Exception.Data["url_id"] = $u.url_id
            throw
        }
        $lignes.Add((Ligne-Disponibilite $u $st))
        $total += $n
    }
    [pscustomobject]@{ lignes = $lignes.ToArray(); total = $total; complet = $complet }
}

# ---------------------------------------------------------------------------------------------------------- bilan

$bilan = [pscustomobject]@{
    examines = 0; retenus = 0; crees = 0; isoles = 0; conserves = 0; moisGardes = 0; moisTraites = 0
    exportes = New-Object 'System.Collections.Generic.HashSet[string]'
    enEchec = New-Object 'System.Collections.Generic.HashSet[string]'
    urls = New-Object 'System.Collections.Generic.List[object]'
    echecs = New-Object 'System.Collections.Generic.List[object]'
    mesures = @{ yesterday = 0; last_month = 0 }
    resume = [ordered]@{ yesterday = [ordered]@{ debut = $null; domaines = [ordered]@{} }
                         last_month = [ordered]@{ debut = $null; domaines = [ordered]@{} } }
}

function Noter-Echec($domaine, $periode, $etape, $identifiant, $cause) {
    $cause = Propre $cause
    $bilan.echecs.Add([ordered]@{ domaine = $domaine; periode = $periode; etape = $etape; identifiant = $identifiant; cause = $cause })
    [void]$bilan.enEchec.Add($domaine)
    $nomPeriode = if ($periode) { Nom-Periode $periode $(if ($bornes.ContainsKey($periode)) { Jour $periode }) }
    $ou = @($domaine, $nomPeriode, $etape, $identifiant | Where-Object { $_ }) -join " · "
    Alerter "$ou : $cause"
}

# Le résumé d'un domaine : les mêmes chiffres qu'ils viennent de l'API ou d'une archive.
function Ajouter-Resume($cleDomaine, $periode, $urls, $valeurs) {
    $domaines = $bilan.resume[$periode].domaines
    if (-not $domaines.Contains($cleDomaine)) { $domaines[$cleDomaine] = [ordered]@{ requetes = 0; reussies = 0; urls = @() } }
    $d = $domaines[$cleDomaine]
    foreach ($u in $urls) {
        $v = $valeurs[$u.url_id]
        $d.requetes += $v.requetes
        $d.reussies += $v.reussies
        $d.urls += [ordered]@{ url = $u.url; requetes = $v.requetes; reussies = $v.reussies; disponibilite_pct = $v.disponibilite_pct }
    }
    $d.disponibilite_pct = if ($d.requetes) { [math]::Round(100 * $d.reussies / $d.requetes, 3) } else { $null }
}

function Manifeste($type, $jour, $domaineId, $urls, $lignes, $total, $complet) {
    [ordered]@{ version = 1; type = $type; jour = $jour; debut = $bornes[$type][0]; fin = $bornes[$type][1]; fuseau = $fuseau
                domaine_id = $domaineId; urls = @($urls); lignes_disponibilite = $lignes; lignes_mesures = $total; complet = $complet
                ecrit_le = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ") }
}

# ---------------------------------------------------------------------------------------------------------- un dossier par domaine

# Une période d'un domaine : garde l'archive qui couvre déjà la demande, sinon collecte et publie la paire.
function Traiter-Domaine($nom, $cleDomaine, $urls, $periode) {
    $domaineId = $urls[0].domaine_id
    $primaire = Chemin $Dossier $nom
    $secours = Dossier-Secours $nom $urls
    $voulues = New-Object 'System.Collections.Generic.HashSet[string]'
    foreach ($u in $urls) { [void]$voulues.Add($u.url_id) }
    $connues = New-Object System.Collections.Hashtable
    if (-not $bornes.ContainsKey($periode)) {   # la première URL donne le jour ou le mois demandé
        $demande = if ($periode -eq "yesterday") { "hier" } else { "mois précédent" }
        Dire "      [1/$($urls.Count)] $(Libelle $urls[0]) — Récupération de la disponibilité ($demande)…"
        $connues[$urls[0].url_id] = Get-Stats $urls[0] $periode
    }
    $jour = Jour $periode
    $bilan.resume[$periode].debut = $bornes[$periode][0]
    Dire "      $(Nom-Periode $periode $jour)"
    if ($periode -eq "last_month") { $bilan.moisTraites++ }

    foreach ($dossierCible in $primaire, $secours) {
        if (-not [System.IO.Directory]::Exists($dossierCible)) { continue }
        Reprendre $dossierCible $jour $domaineId
        $m = Paire-Valide $dossierCible $jour $domaineId
        if (-not $m -or $m.fuseau -cne $fuseau) { continue }
        $archivees = New-Object 'System.Collections.Generic.HashSet[string]'
        foreach ($id in @($m.urls)) { [void]$archivees.Add($id) }
        # Hier est recalculé à chaque fois, sauf si l'archive couvre plus d'URL que la demande (filtre resserré).
        if ($periode -eq "yesterday" -and -not ($archivees.IsProperSupersetOf([string[]]@($voulues)) -and $m.complet)) { continue }
        $manquantes = @($urls | Where-Object { -not $archivees.Contains($_.url_id) })
        if ($manquantes.Count -and $periode -eq "last_month") {
            # Une URL ajoutée après le mois n'y a aucune mesure : l'archive reste alors complète pour la demande.
            foreach ($u in $manquantes) {
                if (-not $connues[$u.url_id]) {
                    Dire "      $(Libelle $u) — URL absente de l'archive : vérification de ses contrôles sur le mois…"
                    $connues[$u.url_id] = Get-Stats $u $periode
                }
            }
        }
        if (@($manquantes | Where-Object { -not $connues[$_.url_id] -or $connues[$_.url_id].checks }).Count) { continue }
        $valeurs = Lire-Disponibilite (Chemin $dossierCible (@(Noms-Paire $jour))[0])
        foreach ($u in $manquantes) { $valeurs[$u.url_id] = Ligne-Disponibilite $u $connues[$u.url_id] }
        Ajouter-Resume $cleDomaine $periode $urls $valeurs
        $bilan.conserves++
        if ($periode -eq "last_month") { $bilan.moisGardes++ }
        $etat = if ($m.complet) { "complète" } else { "incomplète (mesures anciennes purgées avant son écriture)" }
        Dire "      $(Nom-Periode $periode $jour) — Archive $etat déjà présente, conservée."
        return
    }

    [void][System.IO.Directory]::CreateDirectory($primaire)
    $marque = Chemin $primaire "dossier.json"
    if (-not [System.IO.File]::Exists($marque)) { Ecrire-Json $marque ([ordered]@{ domaine_id = $domaineId; domaine = $urls[0].domaine }) }
    Nettoyer-Temporaires $primaire
    $noms = @(Noms-Paire $jour)
    $travail = @((Temporaire $primaire $noms[0]), (Temporaire $primaire $noms[1]))
    try {
        $sortie = Ouvrir-Csv $travail[1]
        try { $recolte = Get-Monitors $urls $periode $connues $sortie }
        finally { $sortie.Dispose() }
        Ecrire-Lignes $travail[0] $recolte.lignes
        $manifeste = Manifeste $periode $jour $domaineId @($urls | ForEach-Object { $_.url_id }) $recolte.lignes.Count $recolte.total $recolte.complet
        $manifeste["domaine"] = $urls[0].domaine
        $destination = $primaire
        $existant = @($noms[0], $noms[1] | Where-Object { [System.IO.File]::Exists((Chemin $primaire $_)) })
        if ($existant.Count) {
            $m = Paire-Valide $primaire $jour $domaineId
            if ($m) {
                # Remplacer seulement si rien de ce que contient l'archive ne peut disparaître.
                $contient = $m.fuseau -ceq $fuseau -and $voulues.IsSupersetOf([string[]]@($m.urls))
                if (-not ($contient -and ($recolte.complet -or -not $m.complet) -and $recolte.total -ge $m.lignes_mesures)) { $destination = $secours }
            }
            elseif ($recolte.complet) {
                $ancien = [System.IO.Path]::Combine($Dossier, "_secours", $nom, "$($jour)_ancien_$((Get-Date).ToString('yyyyMMdd-HHmmss'))")
                [void][System.IO.Directory]::CreateDirectory($ancien)
                foreach ($f in $existant + $noms[2]) {
                    if ([System.IO.File]::Exists((Chemin $primaire $f))) { [System.IO.File]::Move((Chemin $primaire $f), (Chemin $ancien $f)) }
                }
                Alerter "$($urls[0].domaine) : fichiers de $jour incomplets ou modifiés, mis de côté dans $ancien" "ATTENTION"
            }
            else { $destination = $secours }
        }
        if ($destination -eq $secours) {
            [void][System.IO.Directory]::CreateDirectory($secours)
            $garde = Paire-Valide $secours $jour $domaineId
            if ($garde -and ($recolte.total -lt $garde.lignes_mesures -or ($garde.complet -and -not $recolte.complet))) {
                Ajouter-Resume $cleDomaine $periode $urls (Valeurs-Lignes $recolte.lignes)
                $bilan.conserves++
                Alerter "$($urls[0].domaine) · $(Nom-Periode $periode $jour) : la copie déjà présente dans $secours est plus complète, elle est conservée" "ATTENTION"
                return
            }
            Alerter "$($urls[0].domaine) · $(Nom-Periode $periode $jour) : l'archive en place est plus complète ou d'un autre périmètre, elle est conservée. Nouveaux fichiers dans $secours" "ATTENTION"
        }
        Publier-Paire $destination $jour $travail $manifeste
    }
    finally {
        foreach ($tmp in $travail) { if ([System.IO.File]::Exists($tmp)) { Remove-Item -LiteralPath $tmp -Force } }
    }

    Ajouter-Resume $cleDomaine $periode $urls (Valeurs-Lignes $recolte.lignes)
    $bilan.mesures[$periode] += $recolte.total
    [void]$bilan.exportes.Add($domaineId)
    if ($destination -eq $primaire) { $bilan.crees++ } else { $bilan.isoles++ }
    Dire "      Export terminé · $($urls.Count) URL · $(Pluriel $recolte.total 'mesure')"
    foreach ($f in $noms[0], $noms[1]) { Dire "      $(Chemin-Relatif (Chemin $destination $f))" -Suite }
}

# ---------------------------------------------------------------------------------------------------------- disposition « flat »

# L'ancienne disposition : un fichier par période pour toutes les URL, publié à la fin.
function Nouvel-Ensemble($periode) {
    [pscustomobject]@{ periode = $periode; jour = $null; archive = $null; sortie = $null; travail = @()
                       lignes = New-Object 'System.Collections.Generic.List[object]'; total = 0; complet = $true; echec = $false }
}

function Preparer-Ensemble($ens) {
    $ens.jour = Jour $ens.periode
    $noms = @(Noms-Paire $ens.jour)
    Reprendre $Dossier $ens.jour "*"
    # Un mois n'est écrit qu'une fois : ses premières mesures détaillées finissent par être purgées.
    if ($ens.periode -eq "last_month" -and [System.IO.File]::Exists((Chemin $Dossier $noms[1]))) {
        try { $ens.archive = Lire-Disponibilite (Chemin $Dossier $noms[0]) }
        catch { $ens.archive = New-Object System.Collections.Hashtable }
        Dire "      $(Nom-Periode $ens.periode $ens.jour) — Mois déjà écrit, fichiers conservés."
        return
    }
    $ens.travail = @((Temporaire $Dossier $noms[0]), (Temporaire $Dossier $noms[1]))
    $ens.sortie = Ouvrir-Csv $ens.travail[1]
}

function Ensemble-Domaine($ens, $cleDomaine, $urls) {
    $connues = New-Object System.Collections.Hashtable
    if (-not $bornes.ContainsKey($ens.periode)) { $connues[$urls[0].url_id] = Get-Stats $urls[0] $ens.periode }
    if (-not $ens.jour) { Preparer-Ensemble $ens }
    $bilan.resume[$ens.periode].debut = $bornes[$ens.periode][0]
    if ($null -ne $ens.archive) {
        $bilan.moisTraites++
        $bilan.moisGardes++
        $valeurs = New-Object System.Collections.Hashtable
        foreach ($id in @($ens.archive.Keys)) { $valeurs[$id] = $ens.archive[$id] }
        foreach ($u in $urls) {
            if (-not $valeurs[$u.url_id]) {
                Dire "      $(Libelle $u) — URL absente du fichier du mois : récupération de sa disponibilité…"
                $st = $connues[$u.url_id]
                if (-not $st) { $st = Get-Stats $u $ens.periode }
                $valeurs[$u.url_id] = Ligne-Disponibilite $u $st
                if ($st.checks) { Alerter "$($u.domaine) · $(Libelle $u) : ses mesures ne sont pas dans le fichier de $($ens.jour)" "ATTENTION" }
            }
        }
        Ajouter-Resume $cleDomaine $ens.periode $urls $valeurs
        return
    }
    Dire "      $(Nom-Periode $ens.periode $ens.jour)"
    # Les mesures du domaine passent par un fichier à part : un échec n'en laisse rien dans le fichier commun.
    $partie = Temporaire $Dossier "partie_$($ens.jour).csv"
    try {
        $sortie = Ouvrir-Csv $partie
        try { $recolte = Get-Monitors $urls $ens.periode $connues $sortie }
        finally { $sortie.Dispose() }
        $lecteur = New-Object System.IO.StreamReader($partie, [System.Text.Encoding]::UTF8)
        try {
            $entete = Lire-Enregistrement $lecteur
            if (-not $ens.lignes.Count) { $ens.sortie.WriteLine($entete) }
            while ($null -ne ($ligne = Lire-Enregistrement $lecteur)) { $ens.sortie.WriteLine($ligne) }
        }
        finally { $lecteur.Dispose() }
    }
    finally { if ([System.IO.File]::Exists($partie)) { Remove-Item -LiteralPath $partie -Force } }
    foreach ($l in $recolte.lignes) { $ens.lignes.Add($l) }
    $ens.total += $recolte.total
    $ens.complet = $ens.complet -and $recolte.complet
    Ajouter-Resume $cleDomaine $ens.periode $urls (Valeurs-Lignes $recolte.lignes)
    [void]$bilan.exportes.Add($urls[0].domaine_id)
}

function Publier-Ensemble($ens) {
    if (-not $ens.jour) { return }
    if ($null -ne $ens.archive) { $bilan.conserves++; return }
    $ens.sortie.Dispose()
    $noms = @(Noms-Paire $ens.jour)
    if ($ens.echec -or -not $ens.lignes.Count) {
        Alerter "$(Nom-Periode $ens.periode $ens.jour) : fichiers communs non publiés, une URL au moins a échoué. Les fichiers existants sont conservés" "ATTENTION"
        return
    }
    Ecrire-Lignes $ens.travail[0] $ens.lignes.ToArray()
    $ids = @($ens.lignes | ForEach-Object { $_.url_id })
    Publier-Paire $Dossier $ens.jour $ens.travail (Manifeste $ens.periode $ens.jour "*" $ids $ens.lignes.Count $ens.total $ens.complet)
    $bilan.mesures[$ens.periode] += $ens.total
    $bilan.crees++
    Dire "      $(Nom-Periode $ens.periode $ens.jour) — Export terminé · $(Pluriel $ens.total 'mesure')"
    foreach ($f in $noms[0], $noms[1]) { Dire "      $f" -Suite }
}

function Fermer-Ensemble($ens) {
    if ($ens.sortie) { $ens.sortie.Dispose() }
    foreach ($tmp in $ens.travail) { if ([System.IO.File]::Exists($tmp)) { Remove-Item -LiteralPath $tmp -Force } }
}

# ---------------------------------------------------------------------------------------------------------- déroulement

# urls.csv, commun à tous les domaines. Les domaines dont la liste n'a pas pu être lue gardent leurs lignes.
function Ecrire-Referentiel($inconnus) {
    $lignes = @($bilan.urls.ToArray())
    $chemin = Chemin $Dossier "urls.csv"
    if ($inconnus.Count -and [System.IO.File]::Exists($chemin)) {
        $lignes += @(Import-Csv -LiteralPath $chemin -Encoding UTF8 | Where-Object { $inconnus.Contains($_.domaine_id) })
    }
    if ($lignes.Count) { Ecrire-Lignes $chemin $lignes }
}

function Main {
    $depart = [System.Diagnostics.Stopwatch]::StartNew()
    Dire "ntwrkperf — Export des rapports"
    Dire "Périodes : hier et mois précédent · Fuseau : $fuseau" -Suite
    Dire "Destination : $Dossier" -Suite
    try {
        New-Item -ItemType Directory -Path $Dossier -Force | Out-Null
        Nettoyer-Temporaires $Dossier
    }
    catch { Alerter "dossier de destination inaccessible : $($_.Exception.Message)"; $script:code = 1; return }

    Dire "Récupération de la liste des domaines…"
    try { $domaines = @(Get-Domains) }
    catch { Alerter "liste des domaines : $($_.Exception.Message)"; $script:code = 1; return }
    # Les noms de dossiers en double se comptent sur tous les domaines : ils ne changent pas avec le filtre.
    $noms = @{}
    foreach ($d in $domaines) { $noms[(Nom-Dossier $d.name)] += 1 }
    if ($domainesChoisis.Count -and -not $urlsChoisies.Count) {
        $domaines = @($domaines | Where-Object { $domainesChoisis -ccontains $_.id })
    }
    Dire "$(Pluriel $domaines.Count 'domaine') à examiner."

    $ensembles = @()
    if ($disposition -eq "flat") { $ensembles = @($periodes | ForEach-Object { Nouvel-Ensemble $_ }) }
    $inconnus = New-Object 'System.Collections.Generic.HashSet[string]'   # domaines dont les URL n'ont pas pu être lues
    try {
        $i = 0
        foreach ($d in $domaines) {
            $i++
            Dire
            Dire "[$i/$($domaines.Count)] $($d.name) — Récupération des URL…"
            try { $urls = @(Get-URLs $d) }
            catch {
                [void]$inconnus.Add($d.id)
                Noter-Echec $d.name $null "liste des URL" $d.id $_.Exception.Message
                foreach ($ens in $ensembles) { $ens.echec = $true }
                if ($_.Exception.Data["fatal"]) { break }
                continue
            }
            $bilan.examines++
            if (-not $urls.Count) { Dire "      Aucune URL retenue."; continue }
            Dire "      $(Pluriel $urls.Count 'URL retenue' 'URL retenues')."
            $bilan.retenus++
            foreach ($u in $urls) { $bilan.urls.Add($u) }
            $nom = Dossier-Domaine $d $noms
            $cleDomaine = if ($noms[(Nom-Dossier $d.name)] -gt 1) { "$($d.name) ($($d.id))" } else { $d.name }
            $fatal = $false
            foreach ($periode in $periodes) {
                try {
                    if ($ensembles.Count) { Ensemble-Domaine ($ensembles | Where-Object { $_.periode -eq $periode }) $cleDomaine $urls }
                    else { Traiter-Domaine $nom $cleDomaine $urls $periode }
                }
                catch {
                    $infos = $_.Exception.Data
                    $etape = if ($infos["etape"]) { $infos["etape"] } else { "fichiers" }
                    $identifiant = if ($infos["url_id"]) { $infos["url_id"] } else { $d.id }
                    Noter-Echec $d.name $periode $etape $identifiant $_.Exception.Message
                    foreach ($ens in $ensembles) { if ($ens.periode -eq $periode) { $ens.echec = $true } }
                    $fatal = [bool]$infos["fatal"]
                    if ($fatal) { break }
                }
            }
            if ($fatal) {
                foreach ($ens in $ensembles) { $ens.echec = $true }
                Alerter "arrêt de l'export : les domaines suivants ne sont pas traités"
                break
            }
        }
        foreach ($ens in $ensembles) {
            try { Publier-Ensemble $ens }
            catch { Noter-Echec "fichiers communs" $ens.periode "fichiers" $null $_.Exception.Message }
        }
    }
    finally { foreach ($ens in $ensembles) { Fermer-Ensemble $ens } }

    if (-not $bilan.urls.Count) {
        if (-not $bilan.echecs.Count) {
            Alerter ("Aucune URL à lire." + $(if ($filtre) { " Vérifiez les identifiants de [filter] dans config.ini." }))
        }
        $script:code = 1
        return
    }
    try { Ecrire-Referentiel $inconnus }
    catch { Noter-Echec "fichiers communs" $null "urls.csv" $null $_.Exception.Message }

    $resume = [ordered]@{ acces = $(if ($cle) { "cle_api" } else { "visiteur" }); fuseau = $fuseau }
    if ($filtre) {
        # Les identifiants du filtre qui ne correspondent à aucun domaine ni à aucune URL.
        $trouves = @($bilan.urls | ForEach-Object { $_.domaine_id; $_.url_id })
        $resume.filtre = [ordered]@{ domaines = $domainesChoisis; urls = $urlsChoisies
                                     introuvables = @($domainesChoisis + $urlsChoisies | Where-Object { $trouves -cnotcontains $_ }) }
    }
    if ($bilan.moisGardes) {
        $bilan.resume.last_month.note = if ($bilan.moisGardes -eq $bilan.moisTraites) { $noteMois }
                                        else { "mois déjà écrit pour $($bilan.moisGardes) domaine(s), fichiers non refaits" }
    }
    $resume.periodes = $bilan.resume
    $resume.dossier = $Dossier
    if ($bilan.echecs.Count) { $resume.echecs = $bilan.echecs.ToArray() }

    Dire
    Dire "Terminé en $(Duree $depart.Elapsed.TotalSeconds) · $(Pluriel $bilan.examines 'domaine examiné' 'domaines examinés') · $(Pluriel $bilan.retenus 'retenu') · $(Pluriel $bilan.urls.Count 'URL retenue' 'URL retenues')"
    $isoles = if ($bilan.isoles) { " · $(Pluriel $bilan.isoles 'export isolé' 'exports isolés') dans _secours" }
    Dire "$(Pluriel $bilan.crees 'export créé' 'exports créés') · $(Pluriel $bilan.conserves 'archive conservée' 'archives conservées') · $(Pluriel $bilan.echecs.Count 'échec')$isoles" -Suite
    Dire "Domaines exportés : $($bilan.exportes.Count) · en échec : $($bilan.enEchec.Count)" -Suite
    $mesuresEcrites = ($periodes | ForEach-Object { "$(Nom-Periode $_ $(if ($bornes.ContainsKey($_)) { Jour $_ })) : $(Nombre $bilan.mesures[$_])" }) -join " · "
    Dire "Mesures écrites — $mesuresEcrites" -Suite
    Dire "Dossier : $Dossier" -Suite

    # Le résumé en JSON : seule sortie standard du script. Les CSV sont dans le dossier.
    if ($bilan.echecs.Count) { $script:code = 1 }
    $resume | ConvertTo-Json -Depth 10
}

$code = 0
$termine = $false
try {
    Main
    $termine = $true
}
finally { if (-not $termine) { $host.SetShouldExit(130) } }   # Ctrl+C : sans cela, le code rendu serait 0
exit $code
