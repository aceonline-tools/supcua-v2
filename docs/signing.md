# Authenticode signing (optional)

Signing is optional and gated on secrets. Without them the release is unchanged and the sign step is a no-op.

## Release flow

`.github/workflows/release-please.yml`:

1. `build` (`contents: read`, **no signing secrets**): builds `supcua-v2.exe` and `supcua-v2.exe.sha256` with `.github/actions/release-build`, uploads them as the 1-day artifact `release-unsigned`.
2. `sign-and-attach` (`environment: release`, the only job that can read signing secrets): checks out the **workflow revision** (`github.sha`, not the tag being rebuilt), downloads the artifact, runs `.github/actions/release-build/sign` → optional signing → verification (only when signed) → SHA-256 of the **final** exe → `gh release upload`. Checkout and download-artifact are pinned to commit SHAs. The helper runs as `pwsh -NoProfile -File`, and `signtool.exe` is resolved from the Windows SDK install path, never from `PATH`.
3. `winget` runs after `sign-and-attach`.

With no secrets configured the attached exe and `.sha256` are byte-identical to what `build` produced (the action fails if they are not).

## Before adding the secrets (your GitHub settings; nothing here is automatic)

1. Create a **new** environment named `release` (the existing `Preview` and `Production` environments are unrelated and have no rules). Note: the workflow references `environment: release`, so GitHub creates it **with no protection** on the first run if it does not exist yet. Create and configure it before that.
2. In `release`: add **required reviewers**, and a **deployment branch rule** limited to `main` (add the release-please tags only if recovery runs from a tag need it).
3. Add a **tag ruleset** protecting `v*` (restrict creation, update and deletion).
4. Add the secrets below as **Environment secrets on `release`**, never as repository secrets.

Why: anyone with write access can push a branch or dispatch a workflow. Repository-level secrets would be readable by any such run. Environment secrets are released only to jobs that pass the reviewer and branch rules.

These protections depend on the repository staying **public on the free plan**. If it ever becomes private on the free plan, environment reviewers, deployment-branch rules and tag rulesets are unavailable: do **not** add signing secrets to Actions then; signing would need another route.

With required reviewers set, **every** release, signed or unsigned, waits for approval. On this single-maintainer repo do **not** enable "Prevent self-review" on `release`, or releases will block.

## Recovery

- The `release-unsigned` artifact is kept 30 days (the longest a deployment can wait for approval). If it expires, or `sign-and-attach` fails, re-run the **whole workflow** through `workflow_dispatch` with the tag: re-running only the failed job cannot restore an expired artifact.
- A `workflow_dispatch` recovery does not trigger winget. Afterwards run `gh workflow run winget.yml -f tag=<tag>`.

## Secrets

| Name | Kind (on `release`) | Required | Value |
|---|---|---|---|
| `WINDOWS_SIGN_PFX_BASE64` | secret | yes | `base64` of the `.pfx` (`[Convert]::ToBase64String([IO.File]::ReadAllBytes('cert.pfx'))`) |
| `WINDOWS_SIGN_PFX_PASSWORD` | secret | yes | PFX password |
| `WINDOWS_SIGN_TIMESTAMP_URL` | variable | no | RFC3161 TSA, default `http://timestamp.digicert.com` |
| `WINDOWS_SIGN_REQUIRED` | variable | no | Set to `true` on the `release` environment **once signing is live**: an empty/missing PFX or password then fails the release instead of silently publishing unsigned |

The certificate must carry the Code Signing EKU (OID 1.3.6.1.5.5.7.3.3), as commercial code-signing certificates do; a leaf without an EKU extension is rejected.

Once the PFX secret is set, any failure fails the release job rather than publishing an unsigned exe: bad password, corrupt PFX, a PFX without exactly one code-signing certificate with a private key, timestamp server down after 3 tries, signature not `Valid`, or a failure to remove the imported key material. A password without a PFX also fails.

CA/B Forum rules require OV/IV keys on HSM or token, so a plain PFX only fits certificates whose CA allows an exportable key. For cloud-HSM/KSP signing, add a method in `Invoke-Signer` (`WINDOWS_SIGN_METHOD`) in `.github/actions/release-build/sign/sign-windows.ps1`; it signs the file and returns the signer thumbprint, and the shared verification and hashing apply unchanged.

## Tests (CI)

- `sign-windows` runs `scripts/sign-windows.test.ps1` against the production helper (`pwsh -NoProfile -File`): (a) no secrets → no-op; (b) invalid credentials → fail; (c) throwaway self-signed cert → signed, `Valid`, timestamped, SHA-256 recomputed; (d) bad timestamp URL after import → fails and the key store is unchanged; (e) PFX bundling a throwaway root and the leaf → signs the leaf and removes every imported cert. The throwaway certs are trusted only in that job's stores and removed afterwards; nothing is uploaded.
- `release-flow-build` → `release-flow-finalize` run the same two-job shape (artifact, then the sign action) with no secrets and assert `signed=false` and an unchanged hash. They omit `environment: release` and the upload.
