<#
Ajoute à ntwrkperf les URL d'un fichier CSV. Windows PowerShell 5.1 et PowerShell 7 conviennent.

Usage : .\importer_urls.ps1 urls.csv [-Verifier | -Creer]
        sans option   simulation : compare le fichier aux URL déjà surveillées, sans rien modifier
        -Verifier     contrôle seulement le fichier, sans contacter ntwrkperf
        -Creer        crée les URL absentes de ntwrkperf

Variables d'environnement : NTWRKPERF_URL, l'adresse du site, et API_KEY, la clé de l'installation.
Colonnes lues : url (obligatoire), nom, frequence (en secondes), redirections (oui ou non).
Une valeur laissée vide prend la valeur par défaut de ntwrkperf.
Le script ne modifie et ne supprime aucune URL existante. Il peut donc être relancé.
#>
param([string]$Fichier, [switch]$Verifier, [switch]$Creer)

$ErrorActionPreference = "Stop"
$site = "$env:NTWRKPERF_URL".Trim().TrimEnd("/")
$cle = "$env:API_KEY".Trim()
$delai = 75   # secondes. Le site attend lui-même l'API jusqu'à 70 secondes.
$adresse = '^(https?)://([^\s/?#@]+)([/?][^\s#]*)?(#\S*)?$'
$utf8 = New-Object System.Text.UTF8Encoding($false, $true)
# Sortie redirigée vers un fichier : les accents restent en UTF-8.
try { if ([Console]::IsOutputRedirected) { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } } catch { }

# La forme sous laquelle ntwrkperf compare deux adresses, ou une chaîne vide si l'adresse est incomplète.
function Comparable([string]$url) {
    $parties = [regex]::Match($url, $adresse, "IgnoreCase")
    if (-not $parties.Success) { return "" }
    $suite = $parties.Groups[3].Value
    if (-not $suite.StartsWith("/")) { $suite = "/$suite" }
    $parties.Groups[1].Value.ToLowerInvariant() + "://" + $parties.Groups[2].Value.ToLowerInvariant() + $suite
}

# L'adresse sans ses paramètres, qui peuvent contenir un jeton.
function Affichable([string]$url) { $url.Split("#")[0] -replace '\?.*', "?…" }

# Les valeurs d'une ligne du CSV. Le premier champ, ajouté ici, évite que PowerShell prenne un « # » de tête pour un en-tête.
function Decouper([string]$ligne, [string]$separateur) {
    $champs = 0..60 | ForEach-Object { "c$_" }
    $objet = ConvertFrom-Csv -InputObject "x$separateur$ligne" -Delimiter $separateur -Header $champs
    $valeurs = @($champs | Select-Object -Skip 1 | ForEach-Object { "$($objet.$_)".Trim() })
    $dernier = $valeurs.Count - 1
    while ($dernier -gt 0 -and -not $valeurs[$dernier]) { $dernier-- }
    , @($valeurs[0..$dernier])
}

# Inutile de continuer : clé refusée, adresse incorrecte ou site injoignable.
function Arreter([string]$raison) { throw (New-Object System.OperationCanceledException $raison) }

# Lit le fichier. Renvoie les URL à créer, le nombre de lignes ignorées et le nombre de lignes à corriger.
function Lire-Fichier([string]$chemin) {
    try { $texte = [System.IO.File]::ReadAllText((Resolve-Path -LiteralPath $chemin).ProviderPath, $utf8) }
    catch {
        if ($_.Exception.GetBaseException() -is [System.Text.DecoderFallbackException]) { Arreter "Le fichier n’est pas encodé en UTF-8." }
        Arreter "Le fichier est illisible ($($_.Exception.GetBaseException().Message))."
    }
    $lignes = [regex]::Split($texte, "\r\n|\r|\n")

    $separateur = if ($lignes[0].Contains(";")) { ";" } else { "," }
    $colonnes = @((Decouper $lignes[0] $separateur) | ForEach-Object { $_.ToLowerInvariant() })
    if ($colonnes -notcontains "url") { Arreter "La première ligne ne contient pas de colonne « url »." }
    $inconnues = @($colonnes | Where-Object { "", "url", "nom", "frequence", "redirections" -notcontains $_ })
    if ($inconnues) { Write-Host "Colonnes non lues : $($inconnues -join ', ')." }

    $demandes = @(); $vues = @{}; $ignorees = 0; $erreurs = 0
    for ($i = 1; $i -lt $lignes.Count; $i++) {
        $numero = $i + 1
        $valeurs = Decouper $lignes[$i] $separateur
        if (-not ($valeurs -join "")) { continue }
        $champs = @{ url = ""; nom = ""; frequence = ""; redirections = "" }
        for ($c = 0; $c -lt [math]::Min($colonnes.Count, $valeurs.Count); $c++) { $champs[$colonnes[$c]] = $valeurs[$c] }
        $forme = Comparable $champs.url
        $erreur = ""
        if ($valeurs.Count -gt $colonnes.Count) {
            $erreur = "trop de valeurs. Mettez entre guillemets un nom qui contient le séparateur."
        }
        elseif (-not $forme) {
            $erreur = "adresse à corriger. Elle commence par http:// ou https://, sans espace ni identifiant."
        }
        elseif ($champs.frequence -and -not ($champs.frequence -match '^[0-9]{1,5}$' -and [int]$champs.frequence -ge 5 -and [int]$champs.frequence -le 86400)) {
            $erreur = "fréquence à corriger. Indiquez un nombre de 5 à 86400 secondes."
        }
        elseif ("", "oui", "non" -notcontains $champs.redirections) {
            $erreur = "suivi des redirections à corriger. Indiquez oui ou non."
        }
        if ($erreur) {
            $erreurs++
            Write-Host "Ligne $numero : $erreur"
        }
        elseif ($vues.ContainsKey($forme)) {
            $ignorees++
            Write-Host "Ligne $numero : ignorée, même adresse que la ligne $($vues[$forme])."
        }
        else {
            $vues[$forme] = $numero
            $corps = [ordered]@{ url = $champs.url }
            if ($champs.nom) { $corps.name = $champs.nom }
            if ($champs.frequence) { $corps.interval_seconds = [int]$champs.frequence }
            if ($champs.redirections) { $corps.follow_redirects = $champs.redirections -eq "oui" }
            $demandes += @{ numero = $numero; forme = $forme; corps = $corps }
        }
    }
    @{ demandes = $demandes; ignorees = $ignorees; erreurs = $erreurs }
}

# Appelle /api/monitors. Renvoie le code HTTP et la réponse. Le code 0 signale une réponse absente ou illisible.
function Appeler([string]$methode, $corps) {
    try {
        $requete = New-Object System.Net.Http.HttpRequestMessage((New-Object System.Net.Http.HttpMethod $methode), "$site/api/monitors")
        [void]$requete.Headers.TryAddWithoutValidation("X-API-Key", $cle)
        if ($corps) {
            $json = ConvertTo-Json $corps -Compress
            $requete.Content = New-Object System.Net.Http.StringContent($json, [System.Text.Encoding]::UTF8, "application/json")
        }
        $reponse = $client.SendAsync($requete).GetAwaiter().GetResult()
        $code = [int]$reponse.StatusCode
        $texte = [System.Text.Encoding]::UTF8.GetString($reponse.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult())
    }
    catch { return @{ code = 0; reponse = $_.Exception.GetBaseException().Message } }
    $lue = $null
    try { $lue = ConvertFrom-Json $texte } catch { if ($code -lt 300) { $code = 0; $texte = "réponse illisible" } }
    if ($code -ge 200 -and $code -lt 300) { return @{ code = $code; reponse = $lue; texte = $texte } }
    if ($code -ne 0) {
        $texte = "aucun message"
        if ($lue.statusMessage) { $texte = $lue.statusMessage } elseif ($lue.error -is [string]) { $texte = $lue.error }
    }
    @{ code = $code; reponse = $texte }
}

function Cause($retour) {
    if ($retour.code -eq 0) { return "Aucune réponse lisible de $site ($($retour.reponse))." }
    if ($retour.code -ge 300 -and $retour.code -lt 400) {
        return "Réponse $($retour.code). Le site redirige vers une autre adresse, à indiquer dans NTWRKPERF_URL."
    }
    "Réponse $($retour.code) : $($retour.reponse)"
}

# Les adresses déjà surveillées par le site, hors espaces personnels. Une seule lecture, sans écriture.
function Lire-Existantes {
    $retour = Appeler "GET"
    if ($retour.code -eq 200 -and -not $retour.texte.TrimStart().StartsWith("[")) { $retour.reponse = "ce n’est pas la liste des URL" }
    elseif ($retour.code -eq 200) {
        $formes = @{}
        foreach ($m in $retour.reponse) {
            if ($m.method -eq "GET" -and -not ($m.space_id -or $m.body -or $m.target_ip -or $m.ip_version)) { $formes[(Comparable $m.url)] = $true }
        }
        return $formes
    }
    Arreter (Cause $retour)
}

function Creer-Urls($demandes, $bilan, $reprises) {
    $existantes = Lire-Existantes
    foreach ($d in $demandes) {
        $numero = $d.numero
        $affichee = Affichable $d.corps.url
        $retour = if ($existantes.ContainsKey($d.forme)) { @{ code = 409; reponse = "" } } else { Appeler "POST" $d.corps }
        $confirmee = ""
        if ($retour.code -eq 0 -or $retour.code -ge 500) {
            # La création a pu aboutir sans que la réponse arrive. La liste le dit, un second envoi à l'aveugle non.
            Start-Sleep -Seconds 2
            try { $existantes = Lire-Existantes }
            catch [System.OperationCanceledException] {
                [void]$reprises.Add($numero)
                Arreter "Ligne $numero : résultat inconnu, $affichee`n$($_.Exception.Message)"
            }
            if ($existantes.ContainsKey($d.forme)) { $retour.code = 201; $confirmee = " (confirmée par la liste)" }
        }
        if ($retour.code -eq 200 -or $retour.code -eq 201) {
            $bilan["Créées"]++
            Write-Host "Ligne $numero : créée$confirmee, $affichee"
        }
        elseif ($retour.code -eq 409) {
            $bilan["Déjà surveillées"]++
            Write-Host "Ligne $numero : déjà surveillée, $affichee"
        }
        elseif ((401, 403, 429 -contains $retour.code) -or ($retour.code -ge 300 -and $retour.code -lt 400)) {
            [void]$reprises.Add($numero)
            Arreter "Ligne $numero : non créée, $affichee`n$(Cause $retour)"
        }
        else {
            $bilan["En échec"]++
            [void]$reprises.Add($numero)
            Write-Host "Ligne $numero : en échec, $affichee`n    $(Cause $retour)"
        }
    }
}

function Principal {
    if (-not $Fichier -or ($Verifier -and $Creer)) { Arreter "Usage : .\importer_urls.ps1 urls.csv [-Verifier | -Creer]" }
    $lecture = Lire-Fichier $Fichier
    $demandes = $lecture.demandes
    if ($Verifier) {
        Write-Host "Vérification terminée. Valides : $($demandes.Count). Ignorées : $($lecture.ignorees). À corriger : $($lecture.erreurs)."
        return $(if ($lecture.erreurs) { 1 } else { 0 })
    }
    if ($lecture.erreurs) {
        Write-Host "Aucune URL n’a été créée. Lignes à corriger : $($lecture.erreurs)."
        return 1
    }
    if (-not $site) { Arreter "La variable NTWRKPERF_URL ne contient pas l’adresse du site." }
    if ($cle -notmatch '^[\x21-\x7e]+$') { Arreter "La variable API_KEY est vide ou contient un caractère interdit." }

    if (-not $Creer) {
        $existantes = Lire-Existantes
        $deja = 0
        foreach ($d in $demandes) {
            $etat = "à créer"
            if ($existantes.ContainsKey($d.forme)) { $etat = "déjà surveillée"; $deja++ }
            Write-Host "Ligne $($d.numero) : $etat, $(Affichable $d.corps.url)"
        }
        Write-Host "Simulation terminée. Aucune URL n’a été créée."
        Write-Host "À créer : $($demandes.Count - $deja). Déjà surveillées : $deja. Ignorées : $($lecture.ignorees)."
        return 0
    }

    $bilan = [ordered]@{ "Créées" = 0; "Déjà surveillées" = 0; "Ignorées" = $lecture.ignorees; "En échec" = 0 }
    $reprises = New-Object System.Collections.ArrayList
    $arret = $false
    try {
        Creer-Urls $demandes $bilan $reprises
        Write-Host "Import terminé."
    }
    catch [System.OperationCanceledException] {
        $arret = $true
        Write-Host "$($_.Exception.Message)`nImport arrêté."
    }
    Write-Host (($bilan.Keys | ForEach-Object { "$_ : $($bilan[$_])." }) -join " ")
    $traitees = $bilan["Créées"] + $bilan["Déjà surveillées"] + $bilan["En échec"]
    if ($arret) {
        Write-Host "Lignes non traitées : $($demandes.Count - $traitees). Relancez la même commande après correction."
        return 2
    }
    if ($reprises.Count) {
        Write-Host "Lignes à reprendre : $($reprises -join ', ')."
        return 1
    }
    0
}

# Une redirection changerait la création en simple lecture : elle est signalée au lieu d'être suivie.
Add-Type -AssemblyName System.Net.Http
[System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor [System.Net.SecurityProtocolType]::Tls12
$options = New-Object System.Net.Http.HttpClientHandler
$options.AllowAutoRedirect = $false
$client = New-Object System.Net.Http.HttpClient($options)
$client.Timeout = [TimeSpan]::FromSeconds($delai)

try { exit (Principal) }
catch [System.OperationCanceledException] {
    Write-Host $_.Exception.Message
    exit 2
}
