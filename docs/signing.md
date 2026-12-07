# Authenticode signing (optional)

The release build signs `supcua-v2.exe` only when signing secrets exist. Without them the pipeline is unchanged and the step is a no-op.

Order inside `.github/actions/release-build`: build → sign (optional) → verify (only when signed) → SHA-256 of the final exe → upload. `supcua-v2.exe.sha256`, which the updater checks, is therefore always the hash of the exact uploaded file.

## Enable signing with a certificate

Add these in GitHub → Settings → Secrets and variables → Actions:

| Name | Kind | Required | Value |
|---|---|---|---|
| `WINDOWS_SIGN_PFX_BASE64` | secret | yes | `base64` of the `.pfx` (`[Convert]::ToBase64String([IO.File]::ReadAllBytes('cert.pfx'))`) |
| `WINDOWS_SIGN_PFX_PASSWORD` | secret | yes | PFX password |
| `WINDOWS_SIGN_TIMESTAMP_URL` | variable | no | RFC3161 TSA, default `http://timestamp.digicert.com` |

Once the PFX secret is set, any failure (bad password, corrupt PFX, timestamp server down after 3 tries, signature not `Valid`) fails the release job instead of publishing an unsigned exe. Setting only the password also fails.

Note: CA/B Forum rules require OV/IV keys on HSM or token, so a plain PFX is mainly for certificates whose CA allows an exportable key. For cloud-HSM/KSP signing, add a method in `Invoke-Signer` in `.github/actions/release-build/sign-windows.ps1` (selected by `WINDOWS_SIGN_METHOD`); it must sign the file and return the expected signer thumbprint, and the shared verification and hashing then apply unchanged.

## Tests

CI job `sign-windows` runs `scripts/sign-windows.test.ps1` against the production helper: (a) no secrets → exe hash unchanged; (b) wrong password / corrupt PFX / half-configured → non-zero exit; (c) throwaway self-signed cert (trusted only in that job's user store, removed afterwards) → signed, `Valid`, expected signer, timestamped, SHA-256 recomputed after signing. The self-signed artifacts are never uploaded.
