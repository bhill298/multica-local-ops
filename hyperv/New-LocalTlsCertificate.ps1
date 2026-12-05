#Requires -Version 7.3
param([Parameter(Mandatory)][string]$Directory,
    [Parameter(Mandatory)][string[]]$DnsName,[ipaddress[]]$IPAddress)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$Directory=[IO.Path]::GetFullPath($Directory)
$null=New-Item -ItemType Directory -Force -Path $Directory
$certPath=Join-Path $Directory 'cert.pem'
$keyPath=Join-Path $Directory 'key.pem'
if ((Test-Path $certPath) -or (Test-Path $keyPath)) {throw "Certificate or key already exists in $Directory."}
$who=[Security.Principal.WindowsIdentity]::GetCurrent()
icacls $Directory /inheritance:r /grant:r ("*"+$who.User.Value+':(OI)(CI)F') '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' | Out-Null
$ec=[Security.Cryptography.ECDsa]::Create([Security.Cryptography.ECCurve+NamedCurves]::nistP384)
try {
    $req=[Security.Cryptography.X509Certificates.CertificateRequest]::new("CN=$($DnsName[0])",$ec,[Security.Cryptography.HashAlgorithmName]::SHA384)
    $san=[Security.Cryptography.X509Certificates.SubjectAlternativeNameBuilder]::new()
    foreach ($name in ($DnsName | Select-Object -Unique)) {$san.AddDnsName($name)}
    foreach ($address in $IPAddress) {$san.AddIpAddress($address)}
    $req.CertificateExtensions.Add($san.Build())
    $req.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509BasicConstraintsExtension]::new($false,$false,0,$true))
    $req.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509KeyUsageExtension]::new('DigitalSignature',$true))
    $eku=[Security.Cryptography.OidCollection]::new()
    $null=$eku.Add([Security.Cryptography.Oid]::new('1.3.6.1.5.5.7.3.1'))
    $req.CertificateExtensions.Add([Security.Cryptography.X509Certificates.X509EnhancedKeyUsageExtension]::new($eku,$false))
    $start=[datetimeoffset]::UtcNow
    $cert=$req.CreateSelfSigned($start,$start.AddDays(9999))
    try {
        [IO.File]::WriteAllText($keyPath,$ec.ExportPkcs8PrivateKeyPem())
        [IO.File]::WriteAllText($certPath,$cert.ExportCertificatePem())
    } finally {$cert.Dispose()}
} finally {$ec.Dispose()}
