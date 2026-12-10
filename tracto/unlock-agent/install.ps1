<#
.SYNOPSIS
  Installs the Tracto unlock service on this PC, and optionally the sign-in extension.

.DESCRIPTION
  Run from an administrator PowerShell, from the folder that holds:
    service\                     the published unlock service (dotnet publish output)
    signin-extension\out\TractoSignIn.dll   (only with -RegisterSignInExtension)

  The service alone reports whether the screen is locked to the Orchestrator. Add the sign-in
  extension to let it unlock the screen. Try the extension on a virtual machine or a spare PC
  first: a faulty sign-in extension can block sign-in on the PC it is installed on.

.EXAMPLE
  .\install.ps1 -OrchestratorUrl http://orchestrator:5080 -WorkerId desktop-runtime-001
  .\install.ps1 -OrchestratorUrl https://orchestrator -WorkerId pc-12 -Token <token> -RegisterSignInExtension
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $OrchestratorUrl,
    [Parameter(Mandatory)] [string] $WorkerId,
    [string] $Token = "",
    [string] $ServiceSource = (Join-Path $PSScriptRoot "service"),
    [string] $ExtensionSource = (Join-Path $PSScriptRoot "signin-extension\out\TractoSignIn.dll"),
    [switch] $RegisterSignInExtension
)

$ErrorActionPreference = "Stop"
$serviceName = "TractoUnlockAgent"
$installDir  = Join-Path $env:ProgramFiles "Tracto\UnlockAgent"
$clsid       = "{C0A9B6F2-5D34-4E71-8A21-7F3D9E4B1C58}"

$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw "Run this from an administrator PowerShell."
}
if (-not (Test-Path (Join-Path $ServiceSource "Tracto.UnlockAgent.exe"))) {
    throw "The published service was not found in $ServiceSource (Tracto.UnlockAgent.exe)."
}
if ($OrchestratorUrl -notmatch '^https://' -and $OrchestratorUrl -notmatch '^http://(localhost|127\.0\.0\.1|\[::1\])') {
    Write-Warning "The Orchestrator address is not https. The unlock password travels encrypted for each request, but use TLS on any network that is not a private test network."
}

# 1. Files. Only SYSTEM and administrators may read or change them (the settings may hold a token).
if (Get-Service $serviceName -ErrorAction SilentlyContinue) {
    Stop-Service $serviceName -Force
}
New-Item -ItemType Directory -Force $installDir | Out-Null
Copy-Item -Path (Join-Path $ServiceSource "*") -Destination $installDir -Recurse -Force

$settings = @{
    UnlockAgent = @{
        OrchestratorUrl = $OrchestratorUrl.TrimEnd('/')
        WorkerId        = $WorkerId
        OrchestratorToken = $Token
        PollSeconds     = 4
    }
} | ConvertTo-Json -Depth 4
Set-Content -Path (Join-Path $installDir "appsettings.json") -Value $settings -Encoding utf8

& icacls $installDir /inheritance:r /grant:r "SYSTEM:(OI)(CI)F" "Administrators:(OI)(CI)F" | Out-Null

# 2. The service: runs as SYSTEM, starts with Windows, restarts itself if it stops.
$exe = Join-Path $installDir "Tracto.UnlockAgent.exe"
if (-not (Get-Service $serviceName -ErrorAction SilentlyContinue)) {
    & sc.exe create $serviceName binPath= "`"$exe`"" start= auto obj= LocalSystem DisplayName= "Tracto Unlock Service" | Out-Null
    & sc.exe description $serviceName "Reports whether this PC's screen is locked to the Tracto Orchestrator and unlocks it for desktop jobs." | Out-Null
}
& sc.exe failure $serviceName reset= 86400 actions= restart/5000/restart/5000/restart/30000 | Out-Null
Start-Service $serviceName
Write-Host "Unlock service installed and started ($serviceName)."

# 3. The sign-in extension, only when asked for.
if ($RegisterSignInExtension) {
    if (-not (Test-Path $ExtensionSource)) { throw "The sign-in extension was not found: $ExtensionSource" }
    $dll = Join-Path $installDir "TractoSignIn.dll"
    Copy-Item $ExtensionSource $dll -Force

    $clsKey = "HKLM:\SOFTWARE\Classes\CLSID\$clsid"
    New-Item -Path "$clsKey\InprocServer32" -Force | Out-Null
    Set-ItemProperty -Path $clsKey -Name "(default)" -Value "Tracto sign-in extension"
    Set-ItemProperty -Path "$clsKey\InprocServer32" -Name "(default)" -Value $dll
    Set-ItemProperty -Path "$clsKey\InprocServer32" -Name "ThreadingModel" -Value "Apartment"

    $cpKey = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Authentication\Credential Providers\$clsid"
    New-Item -Path $cpKey -Force | Out-Null
    Set-ItemProperty -Path $cpKey -Name "(default)" -Value "Tracto sign-in extension"
    Write-Host "Sign-in extension registered. It is loaded the next time the lock screen starts."
    Write-Warning "If sign-in ever fails because of it, start Windows in safe mode and run uninstall.ps1 (or delete the registry key $cpKey)."
}
else {
    Write-Host "The sign-in extension was not registered. The service reports the lock state only. Add -RegisterSignInExtension to let it unlock the screen."
}
