# Creates, in the Orchestrator, what the SIS mock demo needs and publishes its main jobs:
#   - the secrets (placeholders for the mailbox passwords and keys; an existing secret is never overwritten)
#   - one group, "SIS Mock Demo", with the environment variables the main jobs read
#   - the main jobs maildispatch-main, padvice-main, bankcheck-main, carun-main and sis-demo-chain,
#     written to tracto\sis-mock\jobs\, validated, published and tagged "latest"
#
# Run it with the Orchestrator up (start-demo.sh). Sign-in: the environment variables
# TRACTO_ADMIN_USER and TRACTO_ADMIN_PASSWORD, or the first-start default user.
# Run it again after changing a placeholder: it keeps secrets that already exist.
#
# Replace the placeholders in the Orchestrator UI (Secrets and Groups tabs), never in a script.
param(
    [string]$Orchestrator = 'http://127.0.0.1:5080',
    [string]$GroupName = 'SIS Mock Demo',
    [string]$SisServiceUrl = 'http://127.0.0.1:5120',
    [string]$Version = '1.0.0'
)

$ErrorActionPreference = 'Stop'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$repo = Split-Path -Parent (Split-Path -Parent $here)
$jobsDir = Join-Path $here 'jobs'
New-Item -ItemType Directory -Force $jobsDir | Out-Null

function Read-DotEnv([string]$Path) {
    $map = @{}
    if (Test-Path $Path) {
        foreach ($line in Get-Content $Path) {
            if ($line -match '^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$') { $map[$Matches[1]] = $Matches[2].Trim().Trim('"') }
        }
    }
    return $map
}

# ---- sign in -------------------------------------------------------------------------------------
$user = if ($env:TRACTO_ADMIN_USER) { $env:TRACTO_ADMIN_USER } else { 'admin' }
$pass = if ($env:TRACTO_ADMIN_PASSWORD) { $env:TRACTO_ADMIN_PASSWORD } else { 'Admin@123#' }   # the documented first-start default
try {
    $login = Invoke-RestMethod -Method Post -Uri "$Orchestrator/auth/login" -ContentType 'application/json' `
        -Body (@{ username = $user; password = $pass } | ConvertTo-Json)
} catch {
    Write-Host "Could not sign in to $Orchestrator as '$user'. Set TRACTO_ADMIN_USER and TRACTO_ADMIN_PASSWORD, and check the Orchestrator is up." -ForegroundColor Red
    exit 1
}
$auth = @{ Authorization = "Bearer $($login.token)" }

function Api([string]$Method, [string]$Path, $Body = $null, [switch]$AllowStatus) {
    $args = @{ Method = $Method; Uri = "$Orchestrator$Path"; Headers = $auth; ContentType = 'application/json' }
    if ($null -ne $Body) { $args.Body = ($Body | ConvertTo-Json -Depth 20 -Compress) }
    try { return Invoke-RestMethod @args }
    catch {
        if ($AllowStatus) { return $null }
        $detail = ''
        try { $detail = (New-Object IO.StreamReader($_.Exception.Response.GetResponseStream())).ReadToEnd() } catch { }
        throw "$Method $Path failed: $($_.Exception.Message) $detail"
    }
}

# ---- secrets (placeholders; never overwritten) ------------------------------------------------------
$mock = Read-DotEnv (Join-Path $here '.env')
$fusionUser = if ($mock['FUSION_USER']) { $mock['FUSION_USER'] } else { 'demo' }
$fusionPassword = if ($mock['FUSION_PASSWORD']) { $mock['FUSION_PASSWORD'] } else { 'REPLACE-ME' }

$secrets = [ordered]@{
    'sis-gmail-app-password'    = @{ value = 'REPLACE-ME'; description = 'Gmail app password for the SIS mock demo mailbox' }
    'sis-outlook-client-secret' = @{ value = 'REPLACE-ME'; description = 'Client secret of the Entra app registration for the Outlook demo mailbox' }
    'sis-fusion-password'       = @{ value = $fusionPassword; description = 'Sign-in password of mock Oracle Fusion' }
    'sis-extraction-api-key'    = @{ value = 'REPLACE-ME'; description = 'Key of the extraction service, if it needs one' }
}
$existing = @((Api GET '/admin/secrets') | ForEach-Object { if ($_.name) { $_.name } else { $_ } })
if ($existing.Count -eq 0 -and $null -ne (Api GET '/admin/secrets').secrets) { $existing = @((Api GET '/admin/secrets').secrets | ForEach-Object { $_.name }) }
foreach ($name in $secrets.Keys) {
    if ($existing -contains $name) { Write-Host "secret $name exists, kept"; continue }
    Api POST '/admin/secrets' @{ name = $name; kind = 'text'; value = $secrets[$name].value; description = $secrets[$name].description } | Out-Null
    Write-Host "secret $name created"
}

# ---- the group and its variables --------------------------------------------------------------------
$jobIds = @('maildispatch-main', 'padvice-main', 'bankcheck-main', 'carun-main', 'sis-demo-chain')
$group = Api GET "/admin/credential-groups/$([uri]::EscapeDataString($GroupName))" -AllowStatus
if ($null -eq $group) {
    $group = Api POST '/admin/credential-groups' @{ name = $GroupName; description = 'Credentials and addresses for the SIS mock demo main jobs'; scripts = $jobIds }
    Write-Host "group '$GroupName' created"
} else {
    Api PUT "/admin/credential-groups/$([uri]::EscapeDataString($GroupName))" @{ scripts = $jobIds } | Out-Null
    Write-Host "group '$GroupName' exists; its script list is refreshed"
}
$no = $group.number
$prefix = "GP${no}_"

# A plain variable keeps the value somebody already set; a missing one gets the placeholder.
$current = @{}
$full = Api GET "/admin/credential-groups/$([uri]::EscapeDataString($GroupName))"
foreach ($v in @($full.variables)) { if ($null -ne $v.value) { $current[$v.name] = $v.value } }
function Plain([string]$Name, [string]$Default) { if ($current.ContainsKey($Name) -and $current[$Name]) { return $current[$Name] } return $Default }

$vars = @(
    @{ name = 'SIS_SERVICE_URL';        value = (Plain 'SIS_SERVICE_URL' $SisServiceUrl) },
    @{ name = 'GMAIL_USER';             value = (Plain 'GMAIL_USER' 'REPLACE-ME@gmail.com') },
    @{ name = 'GMAIL_APP_PASSWORD';     secret = 'sis-gmail-app-password' },
    @{ name = 'OUTLOOK_TENANT_ID';      value = (Plain 'OUTLOOK_TENANT_ID' 'REPLACE-ME') },
    @{ name = 'OUTLOOK_CLIENT_ID';      value = (Plain 'OUTLOOK_CLIENT_ID' 'REPLACE-ME') },
    @{ name = 'OUTLOOK_CLIENT_SECRET';  secret = 'sis-outlook-client-secret' },
    @{ name = 'OUTLOOK_MAILBOX';        value = (Plain 'OUTLOOK_MAILBOX' 'REPLACE-ME@example.com') },
    @{ name = 'FUSION_USER';            value = (Plain 'FUSION_USER' $fusionUser) },
    @{ name = 'FUSION_PASSWORD';        secret = 'sis-fusion-password' },
    @{ name = 'EXTRACTION_API_KEY';     secret = 'sis-extraction-api-key' }
)
Api PUT "/admin/credential-groups/$([uri]::EscapeDataString($GroupName))/variables" @{ variables = $vars } | Out-Null
Write-Host "variables set in group $no (prefix $prefix)"

# ---- the main jobs ------------------------------------------------------------------------------------
function Env([string]$Name) { return '${env:' + $prefix + $Name + '}' }
$gmail   = [ordered]@{ user = (Env 'GMAIL_USER'); appPassword = (Env 'GMAIL_APP_PASSWORD') }
$outlook = [ordered]@{ tenantId = (Env 'OUTLOOK_TENANT_ID'); clientId = (Env 'OUTLOOK_CLIENT_ID'); clientSecret = (Env 'OUTLOOK_CLIENT_SECRET'); mailbox = (Env 'OUTLOOK_MAILBOX') }
$fusion  = [ordered]@{ user = (Env 'FUSION_USER'); password = (Env 'FUSION_PASSWORD') }
$extract = [ordered]@{ apiKey = (Env 'EXTRACTION_API_KEY') }

$jobs = @(
    @{ id = 'maildispatch-main'; name = 'SIS mail dispatch'; path = '/maildispatch/start'; cred = [ordered]@{ gmail = $gmail; outlook = $outlook } },
    @{ id = 'padvice-main';      name = 'SIS PDF advice extraction'; path = '/padvice/start'; cred = [ordered]@{ gmail = $gmail; outlook = $outlook; extraction = $extract } },
    @{ id = 'bankcheck-main';    name = 'SIS bank statement check'; path = '/bankcheck/start'; cred = [ordered]@{ gmail = $gmail; outlook = $outlook; fusion = $fusion } },
    @{ id = 'carun-main';        name = 'SIS collection accounting run'; path = '/carun/start'; cred = [ordered]@{ gmail = $gmail; outlook = $outlook; fusion = $fusion } },
    @{ id = 'sis-demo-chain';    name = 'SIS demo: all flows in order'; path = '/demochain/start'; cred = [ordered]@{ gmail = $gmail; outlook = $outlook; fusion = $fusion; extraction = $extract } }
)

$validator = Join-Path $repo '.claude\skills\tracto-desktop-rpa\scripts\validate.js'
foreach ($j in $jobs) {
    $body = [ordered]@{ date = '${param.date}'; entities = @('${param.entity}'); credentials = $j.cred } | ConvertTo-Json -Depth 10 -Compress
    $script = [ordered]@{
        id = $j.id; name = $j.name; version = $Version
        params = [ordered]@{ date = ''; entity = '' }
        segments = @(@{
            name = $j.name; runtime = 'desktop'
            steps = @(@{
                stepNumber = 1; action = 'http.post'; description = "Start the flow: one call to the SIS service"
                parameters = [ordered]@{ url = (Env 'SIS_SERVICE_URL') + $j.path; contentType = 'application/json'; body = $body; timeoutMs = '30000'; storeAs = 'flow' }
            })
        })
    }
    $file = Join-Path $jobsDir "$($j.id)_$Version.json"
    ($script | ConvertTo-Json -Depth 20) | Set-Content -Path $file -Encoding UTF8
    if (Test-Path $validator) {
        $out = & node $validator $file 2>&1
        if ($LASTEXITCODE -ne 0) { Write-Host "validator refused $($j.id):`n$out" -ForegroundColor Red; exit 1 }
    }
    $envelope = @{ schemaVersion = '1'; script = $script } | ConvertTo-Json -Depth 30 -Compress
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($envelope))
    $reply = Api PUT "/artifacts/$($j.id)/versions/$Version" @{ schemaVersion = '1'; payload = $payload }
    Api PUT "/artifacts/$($j.id)/aliases/latest" @{ version = $Version; updatedBy = 'setup-orchestrator' } | Out-Null
    Write-Host "job $($j.id) $Version published and tagged latest"
}

Write-Host ''
Write-Host "Done. Group number $no. Replace every REPLACE-ME in the Orchestrator UI: Secrets (3 passwords and keys) and Groups > $GroupName (Gmail address, Outlook tenant, client and mailbox)." -ForegroundColor Green
