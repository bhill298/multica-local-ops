#Requires -RunAsAdministrator
# Task Scheduler fixes both parameters at install time. No browser input or
# operator-writable scripts, SSH configuration or executables run as SYSTEM.
param([Parameter(Mandatory)][guid]$VMId,
      [Parameter(Mandatory)][ValidateSet('start','stop','restart','boot-on','boot-off')][string]$Action)
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot
$vm=Get-VM -Id $VMId
if ($vm.Name -ne (Split-Path $root -Leaf)) {throw 'Installed VM identity changed.'}
$receipt=Join-Path $PSScriptRoot "power-$Action.json"
$requestId=[guid]::NewGuid().ToString()
function Write-PowerState([string]$State,[string]$Detail) {
    $temp="$receipt.$PID.tmp"
    @{id=$requestId;state=$State;detail=$Detail} | ConvertTo-Json -Compress | Set-Content -LiteralPath $temp -Encoding UTF8
    if (Test-Path -LiteralPath $receipt){[IO.File]::Replace($temp,$receipt,[NullString]::Value)}
    else {Move-Item -LiteralPath $temp -Destination $receipt}
}
try {
    $lock=[IO.File]::Open("$PSScriptRoot/operation.lock",'OpenOrCreate','ReadWrite','None')
    $updateLock=[IO.File]::Open("$root/update.lock",'OpenOrCreate','ReadWrite','None')
    if ($Action -in 'boot-on','boot-off') {
        $boot="$($vm.Name) unattended boot"
        if ($Action -eq 'boot-on') {Enable-ScheduledTask -TaskName $boot | Out-Null}
        else {Disable-ScheduledTask -TaskName $boot | Out-Null}
    } else {
        if ($Action -in 'restart','stop' -and $vm.State -ne 'Off') {
            Write-PowerState running 'Waiting for Ubuntu to shut down.'
            Stop-VM -VM $vm -Confirm:$false
        }
        if ($Action -in 'restart','start') {
            Write-PowerState running 'Starting Ubuntu and waiting for its network address.'
            & "$root/Start-Guest.ps1" -VMId $VMId
        }
    }
    & "$root/Sync-GuestAddress.ps1" -VMId $VMId
    $status=Get-Content "$root/host-status.json" -Raw | ConvertFrom-Json
    Write-PowerState complete "VM: $($status.vm). Startup at boot: $($status.boot)."
} catch {
    Write-PowerState failed $_.Exception.Message
    throw
} finally {
    if ($updateLock){$updateLock.Dispose()}
    if ($lock){$lock.Dispose()}
}
