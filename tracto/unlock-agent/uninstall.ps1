<#
.SYNOPSIS
  Removes the Tracto unlock service and the sign-in extension from this PC.
  Run from an administrator PowerShell. Safe to run more than once.
#>
$ErrorActionPreference = "Continue"
$serviceName = "TractoUnlockAgent"
$installDir  = Join-Path $env:ProgramFiles "Tracto\UnlockAgent"
$clsid       = "{C0A9B6F2-5D34-4E71-8A21-7F3D9E4B1C58}"

$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run this from an administrator PowerShell."
}

# The sign-in extension first, so the lock screen stops loading it.
Remove-Item "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\$clsid" -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item "HKLM:\SOFTWARE\Classes\CLSID\$clsid" -Recurse -Force -ErrorAction SilentlyContinue

if (Get-Service $serviceName -ErrorAction SilentlyContinue) {
    Stop-Service $serviceName -Force -ErrorAction SilentlyContinue
    & sc.exe delete $serviceName | Out-Null
}

# The extension DLL stays loaded by the lock screen until the next lock; the folder may need a restart to go.
Remove-Item $installDir -Recurse -Force -ErrorAction SilentlyContinue
if (Test-Path $installDir) {
    Write-Warning "$installDir could not be removed yet (the lock screen still holds the extension). Delete it after the next restart."
}
Write-Host "Unlock service and sign-in extension removed."
