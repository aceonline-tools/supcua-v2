#requires -Version 5.1
<#
Optional Authenticode signing for a release exe. No-op unless configured.

Environment:
  WINDOWS_SIGN_PFX_BASE64     base64 of a .pfx (unset/empty => no-op, exit 0)
  WINDOWS_SIGN_PFX_PASSWORD   password for the PFX (required when the PFX is set)
  WINDOWS_SIGN_TIMESTAMP_URL  RFC3161 TSA (default http://timestamp.digicert.com)
  WINDOWS_SIGN_METHOD         "pfx" (default). Seam for cloud-HSM/KSP signing: add a
                              branch in Invoke-Signer that signs $File and returns the
                              expected signer thumbprint; verification below is shared.

Any configured-but-broken setup throws (non-zero exit): a release is never published
unsigned by accident once signing is configured. Secrets are never printed.
#>
[CmdletBinding()]
param([Parameter(Mandatory)][string]$File)
$ErrorActionPreference = 'Stop'

function Set-Output([string]$Value) {
  if ($env:GITHUB_OUTPUT) { "signed=$Value" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
}

function Find-SignTool {
  $cmd = Get-Command signtool.exe -ErrorAction SilentlyContinue
  if ($cmd) { return $cmd.Source }
  $root = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
  $hit = Get-ChildItem -Path $root -Recurse -Filter signtool.exe -ErrorAction SilentlyContinue |
    Where-Object { $_.FullName -match '\\x64\\' } | Sort-Object FullName -Descending | Select-Object -First 1
  if (-not $hit) { throw 'signtool.exe not found (Windows SDK required)' }
  $hit.FullName
}

function Invoke-Signer([string]$Path, [string]$Tsa) {
  $method = if ($env:WINDOWS_SIGN_METHOD) { $env:WINDOWS_SIGN_METHOD } else { 'pfx' }
  if ($method -ne 'pfx') { throw "unsupported WINDOWS_SIGN_METHOD '$method'" }
  if ([string]::IsNullOrEmpty($env:WINDOWS_SIGN_PFX_PASSWORD)) { throw 'WINDOWS_SIGN_PFX_PASSWORD is required when WINDOWS_SIGN_PFX_BASE64 is set' }
  $tmp = Join-Path ([IO.Path]::GetTempPath()) ("sign-" + [guid]::NewGuid().ToString('N') + '.pfx')
  $cert = $null
  try {
    try { [IO.File]::WriteAllBytes($tmp, [Convert]::FromBase64String($env:WINDOWS_SIGN_PFX_BASE64.Trim())) }
    catch { throw 'WINDOWS_SIGN_PFX_BASE64 is not valid base64' }
    $pw = ConvertTo-SecureString $env:WINDOWS_SIGN_PFX_PASSWORD -AsPlainText -Force
    try { $cert = Import-PfxCertificate -FilePath $tmp -CertStoreLocation Cert:\CurrentUser\My -Password $pw }
    catch { throw 'cannot import PFX (corrupt file or wrong password)' }
    $cert = @($cert)[0]
    if (-not $cert.HasPrivateKey) { throw 'PFX has no private key' }
    $signtool = Find-SignTool
    $ok = $false
    foreach ($i in 1..3) {
      & $signtool sign /sha1 $cert.Thumbprint /fd SHA256 /tr $Tsa /td SHA256 $Path | Out-Host
      if ($LASTEXITCODE -eq 0) { $ok = $true; break }
      Start-Sleep -Seconds (5 * $i)
    }
    if (-not $ok) { throw "signtool sign failed (timestamp server $Tsa)" }
    return $cert.Thumbprint
  }
  finally {
    Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue
    if ($cert) { Remove-Item -LiteralPath "Cert:\CurrentUser\My\$($cert.Thumbprint)" -DeleteKey -Force -ErrorAction SilentlyContinue }
  }
}

if ([string]::IsNullOrWhiteSpace($env:WINDOWS_SIGN_PFX_BASE64)) {
  if (-not [string]::IsNullOrEmpty($env:WINDOWS_SIGN_PFX_PASSWORD)) { throw 'WINDOWS_SIGN_PFX_PASSWORD is set but WINDOWS_SIGN_PFX_BASE64 is empty' }
  Write-Host 'Authenticode signing not configured; skipping.'
  Set-Output 'false'
  return
}

$File = (Resolve-Path -LiteralPath $File).Path
$tsa = if ($env:WINDOWS_SIGN_TIMESTAMP_URL) { $env:WINDOWS_SIGN_TIMESTAMP_URL } else { 'http://timestamp.digicert.com' }
$thumb = Invoke-Signer $File $tsa

$sig = Get-AuthenticodeSignature -LiteralPath $File
if ($sig.Status -ne 'Valid') { throw "signature verification failed: $($sig.Status) $($sig.StatusMessage)" }
if ($sig.SignerCertificate.Thumbprint -ne $thumb) { throw 'signer certificate differs from the one used to sign' }
if (-not $sig.TimeStamperCertificate) { throw 'signature has no RFC3161 timestamp' }
& (Find-SignTool) verify /pa /q $File | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'signtool verify /pa failed' }
Write-Host "Signed and verified: $($sig.SignerCertificate.Subject)"
Set-Output 'true'
