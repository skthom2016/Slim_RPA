# One-time set-up of process B (online donations) on this machine. Safe to run again.
#
#   powershell -ExecutionPolicy Bypass -File tracto\finance-poc\scripts\setup-b.ps1
#   ... -User admin -Password '<password>' -Orchestrator http://127.0.0.1:5080
#
# 1. Writes the .env of mock-systems and finance-service when missing: DATABASE_URL points at the
#    database finance_poc on the Tracto PostgreSQL server, with the user and password of the
#    sheet service's own setting. The database is created by the services on first start.
# 2. Signs in to the Orchestrator and creates the three portal passwords as secrets, and the group
#    "Donation portals" with each portal's address, user name and password (a pointer to its
#    secret). Only the three portal scripts may read the group.
# 3. Writes the group's number into the three portal scripts (GP<number>_...), then runs
#    publish.ps1.
param(
    [string]$Orchestrator = 'http://127.0.0.1:5080',
    [string]$User = 'admin',
    [string]$Password = 'Admin@123#',
    [string]$Group = 'Donation portals'
)
$ErrorActionPreference = 'Stop'
$base = $Orchestrator.TrimEnd('/')
$poc = Split-Path -Parent $PSScriptRoot
$tracto = Split-Path -Parent $poc

# ---------- 1. settings files ----------
$sheetEnv = Join-Path $tracto 'sheet-service\.env'
foreach ($svc in 'mock-systems', 'finance-service') {
    $envFile = Join-Path $poc "$svc\.env"
    if ((Test-Path $envFile) -and (Select-String -Path $envFile -Pattern '^DATABASE_URL=' -Quiet)) {
        Write-Host "$svc\.env already has DATABASE_URL"
        continue
    }
    $line = if (Test-Path $sheetEnv) { Select-String -Path $sheetEnv -Pattern '^DATABASE_URL=(.+)$' | Select-Object -First 1 } else { $null }
    if (-not $line) {
        Write-Host "Cannot write $svc\.env: no DATABASE_URL in $sheetEnv. Copy $svc\.env.example to .env and fill it in." -ForegroundColor Yellow
        continue
    }
    $url = $line.Matches[0].Groups[1].Value -replace '/[A-Za-z0-9_]+(\?|$)', '/finance_poc$1'
    Add-Content -Path $envFile -Value "DATABASE_URL=$url" -Encoding ASCII
    Write-Host "Wrote DATABASE_URL (database finance_poc) to $svc\.env"
}

# ---------- 2. secrets and group ----------
$login = Invoke-RestMethod -Method POST -Uri "$base/auth/login" -ContentType 'application/json' `
    -Body (@{ username = $User; password = $Password } | ConvertTo-Json)
$h = @{ Authorization = "Bearer $($login.token)" }

# Dummy sign-in details of the dummy portals (tracto\finance-poc\mock-systems).
$portals = @(
    @{ key = 'BRIGHTGIVE'; secret = 'brightgive-password'; url = 'http://127.0.0.1:5201/'; user = 'demo-org-finance'; pass = 'Bright#Give2026' },
    @{ key = 'OPENHEART'; secret = 'openheart-password'; url = 'http://127.0.0.1:5202/'; user = 'finance@demo-org.example'; pass = 'Open*Heart77' },
    @{ key = 'KINDLY'; secret = 'kindly-password'; url = 'http://127.0.0.1:5203/'; user = 'demoorg'; pass = 'Kindly!Collect5' }
)
$children = @('finance-b-portal-brightgive', 'finance-b-portal-openheart', 'finance-b-portal-kindly')

$have = @((Invoke-RestMethod -Uri "$base/admin/secrets" -Headers $h).secrets | ForEach-Object { $_.name })
foreach ($p in $portals) {
    if ($have -contains $p.secret) { Write-Host "Secret $($p.secret) already exists"; continue }
    Invoke-RestMethod -Method POST -Uri "$base/admin/secrets" -Headers $h -ContentType 'application/json' `
        -Body (@{ name = $p.secret; kind = 'text'; value = $p.pass; description = "Finance POC: sign-in password of the $($p.key) giving portal" } | ConvertTo-Json) | Out-Null
    Write-Host "Created secret $($p.secret)"
}

$g = (Invoke-RestMethod -Uri "$base/admin/credential-groups" -Headers $h).groups | Where-Object { $_.name -eq $Group }
if (-not $g) {
    $g = Invoke-RestMethod -Method POST -Uri "$base/admin/credential-groups" -Headers $h -ContentType 'application/json' `
        -Body (@{ name = $Group; description = 'Finance POC process B: sign-in details of the giving portals'; scripts = $children } | ConvertTo-Json)
    Write-Host "Created group '$Group', number $($g.number)"
} else {
    Write-Host "Group '$Group' exists, number $($g.number)"
}
$enc = [Uri]::EscapeDataString($Group)
Invoke-RestMethod -Method PUT -Uri "$base/admin/credential-groups/$enc" -Headers $h -ContentType 'application/json' `
    -Body (@{ scripts = $children } | ConvertTo-Json) | Out-Null
$vars = foreach ($p in $portals) {
    @{ name = "$($p.key)_URL"; value = $p.url }
    @{ name = "$($p.key)_USERNAME"; value = $p.user }
    @{ name = "$($p.key)_PASSWORD"; secret = $p.secret }
}
Invoke-RestMethod -Method PUT -Uri "$base/admin/credential-groups/$enc/variables" -Headers $h -ContentType 'application/json' `
    -Body (@{ variables = @($vars) } | ConvertTo-Json -Depth 5) | Out-Null
Write-Host "Group '$Group' (GP$($g.number)_): 9 variables, readable by the three portal scripts"

# ---------- 3. group number into the portal scripts, then publish ----------
foreach ($c in $children) {
    $file = Join-Path $PSScriptRoot "${c}_1.0.0.json"
    $text = [IO.File]::ReadAllText($file)
    $new = [regex]::Replace($text, '\$\{env:GP\d+_', '${env:GP' + $g.number + '_')
    if ($new -ne $text) {
        [IO.File]::WriteAllText($file, $new, (New-Object Text.UTF8Encoding $false))
        Write-Host "$c now reads group GP$($g.number)_"
    }
}
& (Join-Path $PSScriptRoot 'publish.ps1') -Orchestrator $Orchestrator
