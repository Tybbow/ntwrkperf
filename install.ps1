<#
Installation de ntwrkperf : crée le fichier .env (secrets tirés au hasard), démarre les conteneurs et règle le mode
du site. Relançable sans risque : un .env existant n'est jamais écrasé, seuls les secrets vides peuvent être complétés.

  powershell -ExecutionPolicy Bypass -File .\install.ps1            questions, création du .env, démarrage
  powershell -ExecutionPolicy Bypass -File .\install.ps1 -NoStart   crée ou complète le .env sans rien démarrer

Compatible Windows PowerShell 5.1 et PowerShell 7 (Windows, Linux, macOS). La clé d'API ne passe jamais en argument
d'une commande externe, et le .env n'est lisible que par son propriétaire.
#>
param([switch]$NoStart)

$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot

$Fr = (Get-Culture).TwoLetterISOLanguageName -eq 'fr'
$Start = -not $NoStart
$Utf8 = New-Object System.Text.UTF8Encoding $false
$EnvPath = Join-Path $PSScriptRoot '.env'
$OnWindows = ($PSVersionTable.PSEdition -ne 'Core') -or $IsWindows

function Say([string]$French, [string]$English) {
  if ($Fr) { Write-Host $French } else { Write-Host $English }
}

# Lecture d'une ligne ; la fin de l'entrée sans réponse arrête le script plutôt que de reposer la question sans fin.
function Read-Line([string]$French, [string]$English, [string]$Default = '', [switch]$Secret) {
  if ($Fr) { Write-Host -NoNewline "$French " } else { Write-Host -NoNewline "$English " }
  if ($Secret -and -not [Console]::IsInputRedirected) {
    $secure = Read-Host -AsSecureString
    $ptr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
    try { $line = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($ptr) }
    finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($ptr) }
  } elseif (-not [Console]::IsInputRedirected) {
    $line = Read-Host
  } else {
    $line = [Console]::ReadLine()
    if ($null -eq $line) {
      Write-Host ''
      Say 'Entrée interrompue : installation arrêtée.' 'Input ended: installation stopped.'
      exit 1
    }
  }
  if ($line -eq '') { return $Default }
  return $line
}

function Test-Yes([string]$Answer) { return $Answer -match '^[oOyY]' }

function New-RandomString([int]$Length, [string]$Chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789') {
  $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
  $byte = New-Object byte[] 1
  $limit = 256 - (256 % $Chars.Length) # sans biais : les octets au-delà sont retirés
  $sb = New-Object System.Text.StringBuilder
  while ($sb.Length -lt $Length) {
    $rng.GetBytes($byte)
    if ($byte[0] -lt $limit) { [void]$sb.Append($Chars[$byte[0] % $Chars.Length]) }
  }
  $rng.Dispose()
  return $sb.ToString()
}

function Read-EnvLines { return , [System.IO.File]::ReadAllLines($EnvPath, $Utf8) }

function Get-EnvValue([string[]]$Lines, [string]$Key) {
  $value = ''
  foreach ($l in $Lines) { if ($l.StartsWith("$Key=")) { $value = $l.Substring($Key.Length + 1) } }
  return $value.Trim("'", '"')
}

# Écrit le .env : fin de ligne LF, UTF-8 sans BOM, lisible par le propriétaire seul.
function Write-EnvFile([string[]]$Lines) {
  [System.IO.File]::WriteAllText($EnvPath, (($Lines -join "`n") + "`n"), $Utf8)
  if ($OnWindows) {
    $me = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
    & icacls $EnvPath /inheritance:r /grant:r "${me}:F" | Out-Null
  } else {
    & chmod 600 $EnvPath
  }
}

# Adresses déjà prises par une page du site (voir web/server/utils/adminCore.ts).
$Reserved = @('api', 'domains', 'domaines', 'monitors', 'incidents', 'documentation', 'abonnement', 'parametres', 'fonts',
  'captures', 'robots', 'sitemap', 'favicon', 'nuxt', 'a-propos', 'rapport', 'cgu', 'confidentialite', 'mentions-legales',
  'compte', 'connexion', 'inscription', 'invitation', 'mes-urls', 'mes-abonnements', 'notifications')

function Test-AdminPath([string]$Path) {
  return ($Path -cmatch '^[a-z0-9][a-z0-9_-]{5,39}$') -and ($Reserved -notcontains $Path)
}

$Docker = $false
if (Get-Command docker -ErrorAction SilentlyContinue) {
  & docker compose version 2>&1 | Out-Null
  $Docker = ($LASTEXITCODE -eq 0)
}
if (-not $Docker -and $Start) {
  Say 'Docker ou Docker Compose est introuvable : le fichier .env sera créé, mais rien ne sera démarré.' `
    'Docker or Docker Compose was not found: the .env file will be created, but nothing will be started.'
  $Start = $false
}

Write-Host ''
Say 'Installation de ntwrkperf' 'ntwrkperf installation'
Write-Host ''

$New = $false
$Mode = ''
$PublicUrl = ''
$AdminPath = ''
$GeneratedAdminPassword = ''
$ApiKey = ''

if (Test-Path -LiteralPath $EnvPath) {
  Say 'Un fichier .env existe déjà : ses valeurs sont gardées telles quelles.' 'A .env file already exists: its values are kept as they are.'
  $lines = Read-EnvLines
  $missing = @('SECRETS_KEY', 'PASSWORD_PEPPER') | Where-Object { (Get-EnvValue $lines $_) -eq '' }
  if ($missing) {
    $list = $missing -join ' '
    Say "Secrets vides : $list. SECRETS_KEY chiffre les identifiants et les mots de passe enregistrés dans l'administration, PASSWORD_PEPPER active les comptes." `
      "Empty secrets: $list. SECRETS_KEY encrypts the credentials and passwords saved in the administration, PASSWORD_PEPPER enables accounts."
    $answer = Read-Line 'Les générer et les ajouter au .env ? Les autres valeurs ne changent pas. [o/N]' `
      'Generate them and add them to .env? The other values do not change. [y/N]' 'n'
    if (Test-Yes $answer) {
      $out = New-Object System.Collections.Generic.List[string]
      $done = @{}
      foreach ($l in $lines) {
        $key = ($missing | Where-Object { $l.StartsWith("$_=") } | Select-Object -First 1)
        if ($key) { $out.Add("$key='$(New-RandomString 32)'"); $done[$key] = $true } else { $out.Add($l) }
      }
      foreach ($key in $missing) { if (-not $done[$key]) { $out.Add("$key='$(New-RandomString 32)'") } }
      Write-EnvFile $out.ToArray()
      Say "Ajoutés : $list. Gardez une copie du .env en lieu sûr." "Added: $list. Keep a copy of .env in a safe place."
    }
  }
} else {
  $New = $true
  $example = Join-Path $PSScriptRoot '.env.example'
  if (-not (Test-Path -LiteralPath $example)) {
    Say 'Fichier .env.example introuvable : lancez ce script depuis le dossier de ntwrkperf.' 'File .env.example not found: run this script from the ntwrkperf folder.'
    exit 1
  }

  Say 'Mode du site :' 'Site mode:'
  Say "  1) Interne : lecture libre sans compte, pour un réseau d'entreprise (défaut)" '  1) Internal: open reading without an account, for a company network (default)'
  Say '  2) Public : page de présentation, site ouvert à tous sur Internet' '  2) Public: presentation page, site open to everyone on the Internet'
  Say '  3) Privé : connexion obligatoire, chacun ne voit que son périmètre' '  3) Private: login required, everyone sees only their own scope'
  while ($true) {
    $choice = Read-Line 'Choix [1] :' 'Choice [1]:' '1'
    if ($choice -eq '1') { $Mode = 'internal'; break }
    if ($choice -eq '2') { $Mode = 'public'; break }
    if ($choice -eq '3') { $Mode = 'private'; break }
  }

  while ($true) {
    if ($Mode -eq 'public') {
      $PublicUrl = Read-Line 'Adresse publique du site (ex. https://monitoring.exemple.com) :' 'Public address of the site (e.g. https://monitoring.example.com):'
    } else {
      $PublicUrl = Read-Line 'Adresse publique du site, pour les liens des mails (Entrée : http://localhost:3000) :' `
        'Public address of the site, for links in emails (Enter: http://localhost:3000):'
    }
    $PublicUrl = $PublicUrl.TrimEnd('/')
    if ($PublicUrl -eq '' -and $Mode -ne 'public') { break }
    if ($PublicUrl -match '^https?://[^\s'']+$') { break }
    Say 'Adresse attendue : http://… ou https://…, sans espace.' 'Expected address: http://… or https://…, without spaces.'
  }

  $AdminPassword = ''
  $PostgresPassword = ''

  # Une base déjà créée garde son mot de passe : un nouveau .env doit reprendre l'ancien.
  $project = ((Split-Path -Leaf $PSScriptRoot).ToLowerInvariant() -replace '[^a-z0-9_-]', '')
  if ($Docker) {
    & docker volume inspect "${project}_pgdata" 2>&1 | Out-Null
    if ($LASTEXITCODE -eq 0) {
      Say "Une base de données existe déjà (volume ${project}_pgdata). Son mot de passe ne change pas avec le .env." `
        "A database already exists (volume ${project}_pgdata). Its password does not change with the .env file."
      $PostgresPassword = Read-Line "Ancien POSTGRES_PASSWORD (Entrée : monitoring, l'ancien défaut) :" 'Previous POSTGRES_PASSWORD (Enter: monitoring, the former default):' 'monitoring' -Secret
    }
  }

  $answer = Read-Line "Saisir vous-même l'adresse secrète et les mots de passe de l'administration et de la base ? Sinon, ils sont tirés au hasard. [o/N]" `
    'Type the secret address and the passwords of the administration and the database yourself? Otherwise they are drawn at random. [y/N]' 'n'
  if (Test-Yes $answer) {
    while ($true) {
      $p = Read-Line "Adresse secrète de l'administration, 6 à 40 caractères : minuscules, chiffres, - et _ (Entrée : au hasard) :" `
        'Secret address of the administration, 6 to 40 characters: lowercase letters, digits, - and _ (Enter: random):'
      if ($p -eq '' -or (Test-AdminPath $p)) { $AdminPath = $p; break }
      Say 'Adresse refusée : format incorrect, ou déjà prise par une page du site.' 'Address refused: wrong format, or already used by a page of the site.'
    }
    while ($true) {
      $first = Read-Line "Mot de passe de l'administration, 12 caractères au moins, sans apostrophe (Entrée : au hasard) :" `
        'Administration password, at least 12 characters, no apostrophe (Enter: random):' -Secret
      if ($first -eq '') { break }
      if ($first.Contains("'")) { Say "L'apostrophe n'est pas acceptée." 'The apostrophe is not accepted.'; continue }
      if ($first.Length -lt 12) { Say 'Trop court : 12 caractères au moins.' 'Too short: at least 12 characters.'; continue }
      $again = Read-Line 'Confirmation :' 'Confirm:' -Secret
      if ($again -ceq $first) { $AdminPassword = $first; break }
      Say 'Les deux saisies diffèrent.' 'The two entries differ.'
    }
    if ($PostgresPassword -eq '') {
      while ($true) {
        $first = Read-Line 'Mot de passe de la base, 12 caractères au moins : lettres, chiffres, . _ ~ - (Entrée : au hasard) :' `
          'Database password, at least 12 characters: letters, digits, . _ ~ - (Enter: random):' -Secret
        if ($first -eq '') { break }
        if ($first -cnotmatch '^[A-Za-z0-9._~-]{12,}$') {
          Say 'Refusé : 12 caractères au moins, parmi lettres, chiffres, . _ ~ -' 'Refused: at least 12 characters, among letters, digits, . _ ~ -'
          continue
        }
        $again = Read-Line 'Confirmation :' 'Confirm:' -Secret
        if ($again -ceq $first) { $PostgresPassword = $first; break }
        Say 'Les deux saisies diffèrent.' 'The two entries differ.'
      }
    }
  }

  if ($AdminPath -eq '') { $AdminPath = 'admin-' + (New-RandomString 10 'abcdefghijklmnopqrstuvwxyz0123456789') }
  if ($AdminPassword -eq '') { $AdminPassword = New-RandomString 24; $GeneratedAdminPassword = $AdminPassword }
  if ($PostgresPassword -eq '') { $PostgresPassword = New-RandomString 32 }
  $ApiKey = New-RandomString 32
  $values = @{
    API_KEY           = $ApiKey
    ADMIN_PATH        = $AdminPath
    ADMIN_PASSWORD    = $AdminPassword
    POSTGRES_PASSWORD = $PostgresPassword
    SECRETS_KEY       = New-RandomString 32
    PASSWORD_PEPPER   = New-RandomString 32
  }

  $out = New-Object System.Collections.Generic.List[string]
  $out.Add("# Créé par install.ps1 le $(Get-Date -Format 'yyyy-MM-dd HH:mm'). Gardez une copie de ce fichier en lieu sûr.")
  foreach ($l in [System.IO.File]::ReadAllLines($example, $Utf8)) {
    $key = ($values.Keys | Where-Object { $l -eq "$_=" } | Select-Object -First 1)
    if ($key) { $out.Add("$key='$($values[$key])'") }
    elseif ($l.StartsWith('# PUBLIC_URL=') -and $PublicUrl -ne '') { $out.Add("PUBLIC_URL='$PublicUrl'") }
    else { $out.Add($l) }
  }
  foreach ($key in $values.Keys) {
    if (-not ($out | Where-Object { $_ -eq "$key='$($values[$key])'" })) {
      Say "Erreur : $key n'a pas pu être écrit dans le .env (.env.example modifié ?)." "Error: $key could not be written to .env (.env.example modified?)."
      exit 1
    }
  }
  Write-EnvFile $out.ToArray()
  $values = $null
  Say 'Fichier .env créé (lisible par vous seul).' 'File .env created (readable by you only).'
}

if ($Start) {
  $answer = Read-Line 'Démarrer maintenant (docker compose up -d --build, quelques minutes la première fois) ? [O/n]' `
    'Start now (docker compose up -d --build, a few minutes the first time)? [Y/n]' 'o'
  if (-not (Test-Yes $answer)) { $Start = $false }
}

if ($Start) {
  & docker compose up -d --build
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
  if ($New) {
    $port = Get-EnvValue (Read-EnvLines) 'API_PORT'
    if ($port -eq '') { $port = '8080' }
    $api = "http://127.0.0.1:$port"
    $ready = $false
    for ($i = 0; $i -lt 90; $i++) {
      try { Invoke-WebRequest -UseBasicParsing -Uri "$api/health" -TimeoutSec 5 | Out-Null; $ready = $true; break }
      catch { Start-Sleep -Seconds 2 }
    }
    switch ($Mode) {
      'public' { $body = '{"presentation":true,"private":false}' }
      'private' { $body = '{"private":true}' }
      default { $body = '{"presentation":false,"private":false}' }
    }
    $set = $false
    if ($ready) {
      try {
        Invoke-RestMethod -Method Put -Uri "$api/api/settings/site" -Headers @{ 'X-API-Key' = $ApiKey } `
          -ContentType 'application/json' -Body $body | Out-Null
        $set = $true
      } catch { }
    }
    if ($set) { Say 'Mode du site réglé.' 'Site mode set.' }
    else {
      Say "Le mode n'a pas pu être réglé (API pas encore prête ?) : choisissez-le dans l'administration (Paramètres > Site public > Mode)." `
        'The mode could not be set (API not ready yet?): choose it in the administration (Paramètres > Site public > Mode).'
    }
  }
}
$ApiKey = $null

$lines = Read-EnvLines
$site = $PublicUrl
if ($site -eq '') { $site = Get-EnvValue $lines 'PUBLIC_URL' }
if ($site -eq '') {
  $webPort = Get-EnvValue $lines 'WEB_PORT'
  if ($webPort -eq '') { $webPort = '3000' }
  $site = "http://localhost:$webPort"
}

Write-Host ''
if ($New) {
  Say "Site : $site" "Site: $site"
  Say "Administration : $site/$AdminPath" "Administration: $site/$AdminPath"
  if ($GeneratedAdminPassword -ne '') {
    Say "Mot de passe de l'administration : $GeneratedAdminPassword (affiché une seule fois, il est aussi dans le .env)" `
      "Administration password: $GeneratedAdminPassword (shown only once, it is also in .env)"
  }
  if ($Mode -eq 'private') {
    Say "Mode privé : créez les comptes dans l'administration (Paramètres > Système > Comptes)." 'Private mode: create the accounts in the administration (Paramètres > Système > Comptes).'
  }
  Say 'Gardez une copie du fichier .env en lieu sûr : sans SECRETS_KEY et PASSWORD_PEPPER, les identifiants enregistrés et les mots de passe des comptes sont perdus.' `
    'Keep a copy of the .env file in a safe place: without SECRETS_KEY and PASSWORD_PEPPER, the saved credentials and the account passwords are lost.'
}
Say "Les alertes par mail se règlent dans l'administration : Paramètres > Notifications > Envoi des mails." `
  'Email alerts are set in the administration: Paramètres > Notifications > Envoi des mails.'
if (-not $Start) { Say 'Pour démarrer : docker compose up -d --build' 'To start: docker compose up -d --build' }
