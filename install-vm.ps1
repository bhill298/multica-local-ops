#Requires -Version 7.3
[CmdletBinding()]
param([string]$Name='Multica-Ubuntu',[string]$SourceIso,
    [string]$Directory="$env:LOCALAPPDATA/MulticaVM/media",
    [int]$Processors,[int]$MaximumGiB,[ValidateRange(40,2048)][int]$DiskGiB=128,[ValidateRange(1,65535)][int]$WebPort,
    [ValidateRange(1,52)][int]$Keep=4,[switch]$SkipProjectDrive,
    [switch]$Https,[switch]$SetManagementPassword,[string]$CertificateFile,[string]$KeyFile,[string[]]$ExtraDnsName,
    [ValidateSet('On','Off')][string]$NestedVirtualization,[switch]$PromptForLoginCode,[switch]$SkipProviderLogin,[switch]$RequireManagementKey,[ipaddress]$LanAddress,
    [ValidateSet('codex','claude','agy')][string]$AdminProvider,[string]$AdminModel)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
if ($SetManagementPassword -and !$Https -and !$CertificateFile) { throw 'Use -Https with -SetManagementPassword.' }
if (!$IsWindows -or $Name -notmatch '^[A-Za-z0-9-]{1,50}$') { throw 'Run on Windows with a valid VM name.' }
if ($LanAddress) { $null=& "$PSScriptRoot/hyperv/Get-PortalLanBinding.ps1" -Address $LanAddress }
foreach ($command in 'docker','ssh','scp','ssh-keygen','tar','Get-VM') {
    if (!(Get-Command $command -ErrorAction SilentlyContinue)) { throw "Install $command before provisioning. Hyper-V requires a supported Windows edition and virtualization enabled in firmware." }
}
if ((Get-Service vmms -ErrorAction SilentlyContinue).Status -ne 'Running') { throw 'Enable Hyper-V with management tools, enable firmware virtualization and restart Windows.' }
if ([GC]::GetGCMemoryInfo().TotalAvailableMemoryBytes -lt 15GB) { throw 'This deployment needs a host with at least 16 GiB RAM.' }
$null=& "$PSScriptRoot/hyperv/Get-InstallPorts.ps1" -Name $Name -Directory $Directory
$profileDir=Split-Path ([IO.Path]::GetFullPath($Directory))
$null=New-Item -ItemType Directory -Force -Path $profileDir
Set-Content -LiteralPath (Join-Path $profileDir 'vm-name.txt') -Value $Name
& "$PSScriptRoot/hyperv/Prepare-Media.ps1" -Directory $Directory -SourceIso $SourceIso
$media=(Resolve-Path "$Directory/installer.iso").Path
$hostScript=(Resolve-Path "$PSScriptRoot/hyperv/Install-Host.ps1").Path
$arguments='-NoProfile -File "{0}" -Media "{1}" -Name {2} -Processors {3} -MaximumGiB {4} -DiskGiB {5} -Keep {6}' -f $hostScript,$media,$Name,$Processors,$MaximumGiB,$DiskGiB,$Keep
if ($NestedVirtualization) { $arguments+=" -NestedVirtualization $NestedVirtualization" }
$proc=Start-Process (Get-Process -Id $PID).Path -WindowStyle Hidden -Verb RunAs -ArgumentList $arguments -PassThru -Wait
if ($proc.ExitCode) { throw "Hyper-V setup failed. See $env:ProgramFiles/MulticaVM/$Name/provision.log." }
$adminOptions=@{}
if ($AdminProvider) { $adminOptions.AdminProvider=$AdminProvider }
if ($AdminModel) { $adminOptions.Model=$AdminModel }
& "$PSScriptRoot/hyperv/Connect-Guest.ps1" -Name $Name -Directory $Directory -Action Provision -PromptForLoginCode:$PromptForLoginCode @adminOptions
$webOptions=@{}
foreach ($option in 'Https','CertificateFile','KeyFile','ExtraDnsName') {
    if ($PSBoundParameters.ContainsKey($option)) {$webOptions[$option]=$PSBoundParameters[$option]}
}
if ($WebPort){$webOptions.WebPort=$WebPort}
if ($LanAddress){$webOptions.LanAddress=$LanAddress}
if ($PSBoundParameters.ContainsKey('RequireManagementKey')) {$webOptions.RequireManagementKey=$RequireManagementKey}
& "$PSScriptRoot/hyperv/Install-Portal.ps1" -Name $Name -Directory $Directory -SkipProjectDrive:$SkipProjectDrive @webOptions
if ($SetManagementPassword) { & "$PSScriptRoot/hyperv/Set-ManagementPassword.ps1" -Directory $Directory }
if (!$SkipProjectDrive) { & "$PSScriptRoot/hyperv/Connect-Guest.ps1" -Name $Name -Directory $Directory -Action MapProjects }
& "$PSScriptRoot/hyperv/Connect-Guest.ps1" -Name $Name -Directory $Directory -Action QuickStart
if (!$SkipProviderLogin -and [Environment]::UserInteractive -and ![Console]::IsInputRedirected) {
    & "$PSScriptRoot/hyperv/Connect-Providers.ps1" -Name $Name -Directory $Directory
}
