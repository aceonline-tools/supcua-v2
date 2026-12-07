#requires -Version 5.1
# CI proof for .github/actions/release-build/sign-windows.ps1 using a throwaway
# self-signed certificate. Windows only. Nothing here is ever uploaded as a release asset.
$ErrorActionPreference = 'Stop'
$helper = (Resolve-Path "$PSScriptRoot/../.github/actions/release-build/sign/sign-windows.ps1").Path
$work = Join-Path $env:RUNNER_TEMP ("signtest-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$certs = @()
$script:fail = 0

function Assert([bool]$Cond, [string]$Msg) {
  if ($Cond) { Write-Host "PASS: $Msg" } else { Write-Host "FAIL: $Msg"; $script:fail++ }
}
function Run-Helper([string]$Exe, [hashtable]$EnvVars) {
  $names = 'WINDOWS_SIGN_PFX_BASE64', 'WINDOWS_SIGN_PFX_PASSWORD', 'WINDOWS_SIGN_TIMESTAMP_URL', 'WINDOWS_SIGN_METHOD', 'WINDOWS_SIGN_RETRY_SECONDS', 'WINDOWS_SIGN_REQUIRED', 'GITHUB_OUTPUT'
  $saved = @{}; foreach ($n in $names) { $saved[$n] = [Environment]::GetEnvironmentVariable($n); [Environment]::SetEnvironmentVariable($n, $null) }
  foreach ($k in $EnvVars.Keys) { [Environment]::SetEnvironmentVariable($k, $EnvVars[$k]) }
  try { & pwsh -NoProfile -File $helper -Path $Exe 2>&1 | ForEach-Object { Write-Host "  | $_" }; return $LASTEXITCODE }
  finally { foreach ($n in $names) { [Environment]::SetEnvironmentVariable($n, $saved[$n]) } }
}
function New-Fixture([string]$Name) {
  $dir = Join-Path $work $Name; New-Item -ItemType Directory -Path $dir | Out-Null
  Set-Content -Path "$dir/main.go" -Value "package main`nfunc main() { println(`"$Name`") }"
  Push-Location $dir; try { go mod init fixture 2>$null | Out-Null; go build -o fixture.exe . ; if ($LASTEXITCODE) { throw 'fixture build failed' } } finally { Pop-Location }
  return "$dir/fixture.exe"
}
function Store-Thumbs { @(Get-ChildItem Cert:\CurrentUser\My | ForEach-Object Thumbprint) | Sort-Object }
function Sha([string]$P) { (Get-FileHash -Algorithm SHA256 -LiteralPath $P).Hash }

try {
  $pw = [guid]::NewGuid().ToString('N')
  $secure = ConvertTo-SecureString $pw -AsPlainText -Force
  $cert = New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=supcua-ci-selftest' -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddDays(1)
  $certs += $cert.Thumbprint
  $pfx = Join-Path $work 'test.pfx'
  Export-PfxCertificate -Cert $cert -FilePath $pfx -Password $secure | Out-Null
  $cer = Join-Path $work 'test.cer'
  Export-Certificate -Cert $cert -FilePath $cer | Out-Null
  foreach ($store in 'Root', 'TrustedPublisher') { Import-Certificate -FilePath $cer -CertStoreLocation "Cert:\LocalMachine\$store" | Out-Null }
  Remove-Item "Cert:\CurrentUser\My\$($cert.Thumbprint)" -DeleteKey -Force
  $b64 = [Convert]::ToBase64String([IO.File]::ReadAllBytes($pfx))

  Write-Host '== (a) no secrets: no-op, exe unchanged'
  $exe = New-Fixture 'a'; $before = Sha $exe
  $rc = Run-Helper $exe @{}
  Assert ($rc -eq 0) 'helper exits 0 without secrets'
  Assert ((Sha $exe) -eq $before) 'exe hash unchanged'
  Assert ((Get-AuthenticodeSignature $exe).Status -eq 'NotSigned') 'exe is still unsigned'

  Write-Host '== (a2) WINDOWS_SIGN_REQUIRED: fail-closed when signing is expected'
  $before = Sha $exe
  Assert ((Run-Helper $exe @{ WINDOWS_SIGN_REQUIRED = 'true' }) -ne 0) 'required=true with nothing configured fails'
  Assert ((Run-Helper $exe @{ WINDOWS_SIGN_REQUIRED = 'true'; WINDOWS_SIGN_PFX_BASE64 = $b64 }) -ne 0) 'required=true without password fails'
  Assert ((Run-Helper $exe @{ WINDOWS_SIGN_REQUIRED = 'false' }) -eq 0) 'required=false with nothing configured still no-ops'
  Assert ((Sha $exe) -eq $before) 'exe untouched'

  Write-Host '== (b) configured but invalid credentials: must fail'
  $exe = New-Fixture 'b'; $before = Sha $exe
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_BASE64 = $b64; WINDOWS_SIGN_PFX_PASSWORD = 'wrong-password' }
  Assert ($rc -ne 0) 'wrong password fails'
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_BASE64 = ([Convert]::ToBase64String([byte[]](1..64))); WINDOWS_SIGN_PFX_PASSWORD = $pw }
  Assert ($rc -ne 0) 'corrupt PFX fails'
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_BASE64 = $b64 }
  Assert ($rc -ne 0) 'missing password fails'
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_PASSWORD = $pw }
  Assert ($rc -ne 0) 'password without PFX fails'
  Assert ((Sha $exe) -eq $before) 'exe untouched after failed attempts'

  Write-Host '== (c) self-signed: sign through production helper, verify, rehash'
  $exe = New-Fixture 'c'; $before = Sha $exe
  $out = Join-Path $work 'gh-output.txt'
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_BASE64 = $b64; WINDOWS_SIGN_PFX_PASSWORD = $pw; GITHUB_OUTPUT = $out }
  Assert ($rc -eq 0) 'helper exits 0 with valid credentials'
  $sig = Get-AuthenticodeSignature $exe
  Assert ($sig.Status -eq 'Valid') "Authenticode status Valid ($($sig.Status))"
  Assert ($sig.SignerCertificate.Subject -eq 'CN=supcua-ci-selftest') "signer is $($sig.SignerCertificate.Subject)"
  Assert ($null -ne $sig.TimeStamperCertificate) 'RFC3161 timestamp present'
  Assert ((Get-Content $out) -contains 'signed=true') 'output signed=true'
  $after = Sha $exe
  Assert ($after -ne $before) 'exe bytes changed by signing'
  $line = (sha256sum ($exe -replace '\\', '/')) 2>$null
  Assert ($null -ne $line) 'sha256sum available'
  if ($line) { Assert (($line -split ' ')[0].TrimStart('\').ToUpper() -eq $after) 'sha256 recomputed after signing matches final exe' }
  Write-Host "sha256 before=$before after=$after"
  $n = (Get-ChildItem Cert:\CurrentUser\My | Where-Object Thumbprint -eq $cert.Thumbprint | Measure-Object).Count
  Assert ($n -eq 0) 'helper left no key in the user store'

  Write-Host '== (d) failure after import (dead timestamp server) still cleans up'
  $exe = New-Fixture 'd'; $before = Sha $exe; $mine = Store-Thumbs
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_BASE64 = $b64; WINDOWS_SIGN_PFX_PASSWORD = $pw; WINDOWS_SIGN_TIMESTAMP_URL = 'http://127.0.0.1:9/'; WINDOWS_SIGN_RETRY_SECONDS = '0' }
  Assert ($rc -ne 0) 'dead timestamp server fails the step'
  Assert ((Sha $exe) -eq $before) 'exe untouched'
  Assert (((Store-Thumbs) -join ',') -eq ($mine -join ',')) 'user store identical to before (imported cert and key removed)'

  Write-Host '== (e) chain-bundled PFX (root + leaf): sign, leave nothing behind'
  $root = New-SelfSignedCertificate -Type Custom -Subject 'CN=supcua-ci-root' -KeyUsage CertSign, CRLSign -KeyUsageProperty All -TextExtension @('2.5.29.19={critical}{text}ca=1') -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddDays(1)
  $leaf = New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=supcua-ci-leaf' -Signer $root -CertStoreLocation Cert:\CurrentUser\My -NotAfter (Get-Date).AddDays(1)
  $certs += $root.Thumbprint, $leaf.Thumbprint
  $cpfx = Join-Path $work 'chain.pfx'
  Export-PfxCertificate -Cert $leaf -FilePath $cpfx -Password $secure -ChainOption BuildChain | Out-Null
  $rootCer = Join-Path $work 'root.cer'; $leafCer = Join-Path $work 'leaf.cer'
  Export-Certificate -Cert $root -FilePath $rootCer | Out-Null; Export-Certificate -Cert $leaf -FilePath $leafCer | Out-Null
  Import-Certificate -FilePath $rootCer -CertStoreLocation Cert:\LocalMachine\Root | Out-Null
  Import-Certificate -FilePath $leafCer -CertStoreLocation Cert:\LocalMachine\TrustedPublisher | Out-Null
  Remove-Item "Cert:\CurrentUser\My\$($root.Thumbprint)" -DeleteKey -Force; Remove-Item "Cert:\CurrentUser\My\$($leaf.Thumbprint)" -DeleteKey -Force
  $col = New-Object Security.Cryptography.X509Certificates.X509Certificate2Collection
  $col.Import($cpfx, $pw, [Security.Cryptography.X509Certificates.X509KeyStorageFlags]::DefaultKeySet)
  Write-Host ("PFX holds {0} certs; order: {1}" -f $col.Count, (($col | ForEach-Object { $_.Subject }) -join ' | '))
  Assert ($col.Count -ge 2) 'PFX bundles more than the leaf'
  $mine = Store-Thumbs
  $exe = New-Fixture 'e'
  $rc = Run-Helper $exe @{ WINDOWS_SIGN_PFX_BASE64 = [Convert]::ToBase64String([IO.File]::ReadAllBytes($cpfx)); WINDOWS_SIGN_PFX_PASSWORD = $pw }
  Assert ($rc -eq 0) 'chain PFX signs'
  $sig = Get-AuthenticodeSignature $exe
  Assert ($sig.Status -eq 'Valid' -and $sig.SignerCertificate.Subject -eq 'CN=supcua-ci-leaf') "signer is $($sig.SignerCertificate.Subject), status $($sig.Status)"
  Assert (((Store-Thumbs) -join ',') -eq ($mine -join ',')) 'user store identical to before (every imported cert removed)'
}
finally {
  foreach ($t in $certs) { Remove-Item "Cert:\CurrentUser\My\$t" -DeleteKey -Force -ErrorAction SilentlyContinue }
  foreach ($store in 'Root', 'TrustedPublisher') {
    foreach ($t in $certs) { Remove-Item "Cert:\LocalMachine\$store\$t" -Force -ErrorAction SilentlyContinue }
  }
  Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
if ($script:fail) { Write-Host "$($script:fail) assertion(s) failed"; exit 1 }
Write-Host 'all signing assertions passed'
