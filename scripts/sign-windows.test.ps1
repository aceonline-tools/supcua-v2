#requires -Version 5.1
# CI proof for .github/actions/release-build/sign-windows.ps1 using a throwaway
# self-signed certificate. Windows only. Nothing here is ever uploaded as a release asset.
$ErrorActionPreference = 'Stop'
$helper = (Resolve-Path "$PSScriptRoot/../.github/actions/release-build/sign-windows.ps1").Path
$work = Join-Path $env:RUNNER_TEMP ("signtest-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$certs = @()
$script:fail = 0

function Assert([bool]$Cond, [string]$Msg) {
  if ($Cond) { Write-Host "PASS: $Msg" } else { Write-Host "FAIL: $Msg"; $script:fail++ }
}
function Run-Helper([string]$Exe, [hashtable]$EnvVars) {
  $names = 'WINDOWS_SIGN_PFX_BASE64', 'WINDOWS_SIGN_PFX_PASSWORD', 'WINDOWS_SIGN_TIMESTAMP_URL', 'WINDOWS_SIGN_METHOD', 'GITHUB_OUTPUT'
  $saved = @{}; foreach ($n in $names) { $saved[$n] = [Environment]::GetEnvironmentVariable($n); [Environment]::SetEnvironmentVariable($n, $null) }
  foreach ($k in $EnvVars.Keys) { [Environment]::SetEnvironmentVariable($k, $EnvVars[$k]) }
  try { & pwsh -NoProfile -File $helper -File $Exe 2>&1 | ForEach-Object { Write-Host "  | $_" }; return $LASTEXITCODE }
  finally { foreach ($n in $names) { [Environment]::SetEnvironmentVariable($n, $saved[$n]) } }
}
function New-Fixture([string]$Name) {
  $dir = Join-Path $work $Name; New-Item -ItemType Directory -Path $dir | Out-Null
  Set-Content -Path "$dir/main.go" -Value "package main`nfunc main() { println(`"$Name`") }"
  Push-Location $dir; try { go mod init fixture 2>$null | Out-Null; go build -o fixture.exe . ; if ($LASTEXITCODE) { throw 'fixture build failed' } } finally { Pop-Location }
  return "$dir/fixture.exe"
}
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
