# Resets the invoice package demo for a fresh run:
#   - empties Runs, Invoice_Packages, Exceptions and Archive in the work folder, which is this folder
#     (keeps invoice-config.xlsx, the scripts and everything else here);
#   - deletes the invoice service's runs (schema invoicing) in the tracto-postgres container.
# It shows what it removes and asks first; -Yes skips the question.
#
#   powershell -ExecutionPolicy Bypass -File tracto\demo\invoice-package\reset-demo.ps1 [-Yes]
param(
    [string]$WorkFolder = $PSScriptRoot,
    [switch]$Yes,
    [switch]$KeepDatabase
)

$ErrorActionPreference = 'Stop'
$folders = 'Runs', 'Invoice_Packages', 'Exceptions', 'Archive' | ForEach-Object { Join-Path $WorkFolder $_ }

Write-Host "Invoice demo reset" -ForegroundColor Cyan
foreach ($f in $folders) {
    if (Test-Path $f) {
        $n = (Get-ChildItem $f -Recurse -File -ErrorAction SilentlyContinue | Measure-Object).Count
        Write-Host ("  {0}  ({1} file(s))" -f $f, $n)
    } else {
        Write-Host ("  {0}  (not there)" -f $f) -ForegroundColor DarkGray
    }
}
if (-not $KeepDatabase) {
    Write-Host "  database: every run in schema invoicing (runs, reports, invoices, exceptions)"
}
Write-Host "  kept: $(Join-Path $WorkFolder 'invoice-config.xlsx')" -ForegroundColor DarkGray

if (-not $Yes) {
    $answer = Read-Host "Remove all of the above? Type YES to continue"
    if ($answer -ne 'YES') { Write-Host 'Cancelled. Nothing was removed.'; exit 0 }
}

foreach ($f in $folders) {
    if (Test-Path $f) { Remove-Item $f -Recurse -Force }
}
Write-Host 'Folders emptied.' -ForegroundColor Green

if (-not $KeepDatabase) {
    docker exec tracto-postgres psql -U tracto -d tracto -v ON_ERROR_STOP=1 -c "TRUNCATE invoicing.exceptions, invoicing.invoices, invoicing.run_reports, invoicing.runs" | Out-Null
    if ($LASTEXITCODE -ne 0) {
        Write-Host 'The runs in the database were NOT deleted (is the tracto-postgres container running?).' -ForegroundColor Red
        exit 1
    }
    Write-Host 'Invoice runs deleted from the database.' -ForegroundColor Green
}
Write-Host 'Restart the invoice service if it was running, so it does not hold a run it no longer has.' -ForegroundColor DarkGray
