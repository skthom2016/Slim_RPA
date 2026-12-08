# Publishes the finance proof of concept's scripts to the Orchestrator, points "latest" at them,
# and creates the schedules (all disabled: the demo uses Run). Safe to run again: a version that
# is already published is left as it is, and a schedule that already exists is not added twice.
#
#   powershell -ExecutionPolicy Bypass -File tracto\finance-poc\scripts\publish.ps1
#   ... -Orchestrator http://127.0.0.1:5080 -TimeZone Asia/Kolkata
#
# Process B's portal scripts read their sign-in details from a group in the Orchestrator; run
# setup-b.ps1 first, which creates that group and then calls this script.
param(
    [string]$Orchestrator = 'http://127.0.0.1:5080',
    [string]$TimeZone = 'Asia/Kolkata'
)
$ErrorActionPreference = 'Stop'
$base = $Orchestrator.TrimEnd('/')

$scripts = @(
    'finance-a1-claims-to-bills_1.0.0.json',
    'finance-a2-payment-file_1.0.0.json',
    'finance-b-portal-brightgive_1.0.0.json',
    'finance-b-portal-openheart_1.0.0.json',
    'finance-b-portal-kindly_1.0.0.json',
    'finance-b1-collect-donations_1.0.0.json',
    'finance-b2-month-end-dates_1.0.0.json',
    'finance-b3-reconcile_1.0.0.json'
)

foreach ($file in $scripts) {
    $path = Join-Path $PSScriptRoot $file
    $script = Get-Content $path -Raw -Encoding UTF8 | ConvertFrom-Json
    $envelope = @{ schemaVersion = '1'; script = $script } | ConvertTo-Json -Depth 20 -Compress
    $payload = [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($envelope))
    $body = @{ schemaVersion = '1'; payload = $payload } | ConvertTo-Json
    $uri = "$base/artifacts/$($script.id)/versions/$($script.version)"
    try {
        Invoke-RestMethod -Uri $uri -Method PUT -Body $body -ContentType 'application/json' | Out-Null
        Write-Host "Published $($script.id) $($script.version)"
    } catch {
        $code = $_.Exception.Response.StatusCode.value__
        if ($code -eq 409) { Write-Host "$($script.id) $($script.version) is already published" }
        else { throw }
    }
    Invoke-RestMethod -Method PUT -ContentType 'application/json' -Uri "$base/artifacts/$($script.id)/aliases/latest" `
        -Body (@{ version = $script.version; updatedBy = 'finance-poc publish' } | ConvertTo-Json) | Out-Null
    Write-Host "  latest -> $($script.version)"
}

# A1 at 08:00 and 15:00 every day; B1 every morning; B2 and B3 on the 10th, once the payouts of the
# month before have been settled.
$schedules = @(
    @{ artifact = 'finance-a1-claims-to-bills'; cron = '0 8 * * *' },
    @{ artifact = 'finance-a1-claims-to-bills'; cron = '0 15 * * *' },
    @{ artifact = 'finance-b1-collect-donations'; cron = '0 7 * * *' },
    @{ artifact = 'finance-b2-month-end-dates'; cron = '0 6 10 * *' },
    @{ artifact = 'finance-b3-reconcile'; cron = '0 8 10 * *' }
)
$existing = @(Invoke-RestMethod "$base/admin/schedules")
foreach ($sch in $schedules) {
    $same = $existing | Where-Object { $_.artifactId -eq $sch.artifact -and $_.cronExpression -eq $sch.cron }
    if ($same) { Write-Host "Schedule '$($sch.cron)' for $($sch.artifact) already exists"; continue }
    $s = @{
        cronExpression = $sch.cron; timeZone = $TimeZone
        artifactId = $sch.artifact; version = 'latest'
        enabled = $false; overlapPolicy = 'skip'
    } | ConvertTo-Json
    Invoke-RestMethod -Method POST -ContentType 'application/json' -Uri "$base/admin/schedules" -Body $s | Out-Null
    Write-Host "Created schedule '$($sch.cron)' ($TimeZone) for $($sch.artifact), disabled"
}
