#Requires -Version 7.3
[CmdletBinding()]
param([string]$Directory="$env:LOCALAPPDATA/MulticaVM/media",[switch]$Disable)
$ErrorActionPreference='Stop'
$dir=Join-Path (Split-Path ([IO.Path]::GetFullPath($Directory))) portal
$config=Get-Content -LiteralPath "$dir/portal.json" -Raw | ConvertFrom-Json
$path=Join-Path $dir management-password.json
if ($Disable) {
    if (Test-Path -LiteralPath $path) {Remove-Item -LiteralPath $path}
    Write-Host 'Remote management is locked.'
    return
}
if ($config.scheme -ne 'https') {throw 'Enable HTTPS with ./hyperv/Install-Portal.ps1 -Https first.'}
$password=Read-Host 'Management password (at least 12 characters)' -MaskInput
if ($password.Length -lt 12 -or $password.Length -gt 1024 -or [string]::IsNullOrWhiteSpace($password)) {throw 'Use 12 to 1024 characters.'}
if (!$password.Equals((Read-Host 'Confirm password' -MaskInput),[StringComparison]::Ordinal)) {throw 'Passwords differ.'}
$salt=[Security.Cryptography.RandomNumberGenerator]::GetBytes(32)
$hash=[Security.Cryptography.Rfc2898DeriveBytes]::Pbkdf2([Text.Encoding]::UTF8.GetBytes($password),$salt,600000,'SHA256',32)
$record=@{salt=[Convert]::ToBase64String($salt);hash=[Convert]::ToBase64String($hash)} | ConvertTo-Json
$tmp="$path.$([guid]::NewGuid()).tmp"
try {
    [IO.File]::WriteAllText($tmp,$record)
    [IO.File]::Move($tmp,$path,$true)
} finally {if(Test-Path -LiteralPath $tmp){Remove-Item -LiteralPath $tmp}}
Write-Host 'Password saved. Open Manage installation and unlock the controls.'
