#requires -Version 5.1
<#
Optional Authenticode signing for a release exe. No-op unless configured.
Run as: pwsh -NoProfile -File sign-windows.ps1 -Path <exe>

Environment:
  WINDOWS_SIGN_PFX_BASE64     base64 of a .pfx (unset/empty => no-op, exit 0)
  WINDOWS_SIGN_PFX_PASSWORD   password for the PFX (required when the PFX is set)
  WINDOWS_SIGN_TIMESTAMP_URL  RFC3161 TSA (default http://timestamp.digicert.com)
  WINDOWS_SIGN_REQUIRED       "true" => empty PFX or password fails instead of skipping (set once signing is live)
  WINDOWS_SIGN_RETRY_SECONDS  base back-off between signtool attempts (default 5)
  WINDOWS_SIGN_METHOD         "pfx" (default). Seam for cloud-HSM/KSP signing: add a
                              branch in Invoke-Signer that signs $Path and returns the
                              expected signer thumbprint; verification below is shared.

Any configured-but-broken setup throws (non-zero exit): a release is never published
unsigned by accident once signing is configured. Secrets are never printed. Every
certificate/key imported into the user store is removed afterwards; a cleanup failure
fails the run.
#>
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Path)
$ErrorActionPreference = 'Stop'
$CodeSigningEku = '1.3.6.1.5.5.7.3.3'

function Set-Output([string]$Value) {
  if ($env:GITHUB_OUTPUT) { "signed=$Value" | Out-File -FilePath $env:GITHUB_OUTPUT -Append -Encoding utf8 }
}

function Find-SignTool {
  $root = Join-Path ${env:ProgramFiles(x86)} 'Windows Kits\10\bin'
  $hit = Get-ChildItem -Path $root -Recurse -Filter signtool.exe -ErrorAction SilentlyContinue |
    Where-Object { $_.FullName -match '\\x64\\signtool\.exe$' } |
    Sort-Object { try { [version]($_.FullName -replace '^.*\\bin\\(\d+(\.\d+)+)\\.*$', '$1') } catch { [version]'0.0' } } -Descending |
    Select-Object -First 1
  if (-not $hit) { throw "signtool.exe not found under $root (Windows SDK required)" }
  $hit.FullName
}

function Invoke-Signer([string]$File, [string]$Tsa) {
  $method = if ($env:WINDOWS_SIGN_METHOD) { $env:WINDOWS_SIGN_METHOD } else { 'pfx' }
  if ($method -ne 'pfx') { throw "unsupported WINDOWS_SIGN_METHOD '$method'" }
  if ([string]::IsNullOrEmpty($env:WINDOWS_SIGN_PFX_PASSWORD)) { throw 'WINDOWS_SIGN_PFX_PASSWORD is required when WINDOWS_SIGN_PFX_BASE64 is set' }
  $base = if ($env:RUNNER_TEMP) { $env:RUNNER_TEMP } else { [IO.Path]::GetTempPath() }
  $tmp = Join-Path $base ("sign-" + [guid]::NewGuid().ToString('N') + '.pfx')
  $imported = @()
  $cleanupErrors = @()
  try {
    try { [IO.File]::WriteAllBytes($tmp, [Convert]::FromBase64String($env:WINDOWS_SIGN_PFX_BASE64.Trim())) }
    catch { throw 'WINDOWS_SIGN_PFX_BASE64 is not valid base64' }
    $pw = ConvertTo-SecureString $env:WINDOWS_SIGN_PFX_PASSWORD -AsPlainText -Force
    try { $imported = @(Import-PfxCertificate -FilePath $tmp -CertStoreLocation Cert:\CurrentUser\My -Password $pw) }
    catch { throw 'cannot import PFX (corrupt file or wrong password)' }
    Remove-Item -LiteralPath $tmp -Force
    $candidates = @($imported | Where-Object {
        $_.HasPrivateKey -and ($_.EnhancedKeyUsageList | Where-Object { $_.ObjectId -eq $CodeSigningEku })
      })
    if ($candidates.Count -ne 1) { throw "PFX must contain exactly one code-signing certificate with a private key (found $($candidates.Count))" }
    $cert = $candidates[0]
    $signtool = Find-SignTool
    $base = if ($env:WINDOWS_SIGN_RETRY_SECONDS) { [int]$env:WINDOWS_SIGN_RETRY_SECONDS } else { 5 }
    $ok = $false
    foreach ($i in 1..3) {
      & $signtool sign /sha1 $cert.Thumbprint /fd SHA256 /tr $Tsa /td SHA256 $File | Out-Host
      if ($LASTEXITCODE -eq 0) { $ok = $true; break }
      if ($base -gt 0) { Start-Sleep -Seconds ($base * $i) }
    }
    if (-not $ok) { throw "signtool sign failed (timestamp server $Tsa)" }
    return $cert.Thumbprint
  }
  finally {
    if (Test-Path -LiteralPath $tmp) {
      try { Remove-Item -LiteralPath $tmp -Force } catch { $cleanupErrors += "temp PFX not removed: $($_.Exception.Message)" }
    }
    foreach ($c in $imported) {
      $p = "Cert:\CurrentUser\My\$($c.Thumbprint)"
      try { if (Test-Path -LiteralPath $p) { Remove-Item -LiteralPath $p -DeleteKey -Force } }
      catch { $cleanupErrors += "imported cert $($c.Thumbprint) not removed: $($_.Exception.Message)" }
    }
    foreach ($e in $cleanupErrors) { Write-Warning $e }
    if ($cleanupErrors.Count) { throw 'cleanup of signing key material failed' }
  }
}

if ($env:WINDOWS_SIGN_REQUIRED -eq 'true' -and ([string]::IsNullOrWhiteSpace($env:WINDOWS_SIGN_PFX_BASE64) -or [string]::IsNullOrEmpty($env:WINDOWS_SIGN_PFX_PASSWORD))) {
  throw 'WINDOWS_SIGN_REQUIRED is true but the signing PFX or password is not configured'
}

if ([string]::IsNullOrWhiteSpace($env:WINDOWS_SIGN_PFX_BASE64)) {
  if (-not [string]::IsNullOrEmpty($env:WINDOWS_SIGN_PFX_PASSWORD)) { throw 'WINDOWS_SIGN_PFX_PASSWORD is set but WINDOWS_SIGN_PFX_BASE64 is empty' }
  Write-Host 'Authenticode signing not configured; skipping.'
  Set-Output 'false'
  return
}

$Path = (Resolve-Path -LiteralPath $Path).Path
$tsa = if ($env:WINDOWS_SIGN_TIMESTAMP_URL) { $env:WINDOWS_SIGN_TIMESTAMP_URL } else { 'http://timestamp.digicert.com' }
$thumb = Invoke-Signer $Path $tsa

$sig = Get-AuthenticodeSignature -LiteralPath $Path
if ($sig.Status -ne 'Valid') { throw "signature verification failed: $($sig.Status) $($sig.StatusMessage)" }
if ($sig.SignerCertificate.Thumbprint -ne $thumb) { throw 'signer certificate differs from the one used to sign' }
if (-not $sig.TimeStamperCertificate) { throw 'signature has no RFC3161 timestamp' }
& (Find-SignTool) verify /pa /q $Path | Out-Host
if ($LASTEXITCODE -ne 0) { throw 'signtool verify /pa failed' }
Write-Host "Signed and verified: $($sig.SignerCertificate.Subject)"
Set-Output 'true'
