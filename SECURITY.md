# Security Policy

## Reporting a vulnerability

Please do not open a public issue for security problems.

Report them privately through GitHub Security Advisories on the repository
(`Security → Advisories → Report a vulnerability`) or by contacting the
maintainer listed on the repository profile.

Include:

- A short description of the problem and its impact.
- Steps to reproduce, or a proof of concept.
- The version (`./wa --version`) and operating system.
- Any suggested fix.

Do **not** include real WhatsApp credentials, `wa.db`, `cache.key`, chat
content, or phone numbers in the report. Use test data or anonymized values.

## Scope

This project targets Linux terminals only. It stores linked WhatsApp device
sessions locally. Each account lives in its own directory under `accounts/<id>/`. Treat `accounts.json`,
`accounts/<id>/wa.db`, `cache.key`, `cache.json`, `media.json`, `media/`, and
`exports/` as private data.

- Local cache files (`cache.json`, `media.json`) are encrypted with
  AES-256-GCM. The key is stored separately in `cache.key` with owner-only
  permissions.
- Account directories are created with owner-only permissions (`0700`).
- The WhatsApp session database `wa.db` is not encrypted by this app. It is
  protected by owner-only file permissions (`0600`). The pure-Go SQLite driver
  used by this project does not support SQLCipher.
- Legacy single-account files in the working directory are moved into
  `accounts/default` on first start. They are not copied to other accounts.
- Logs in `wa.log` mask long phone numbers, pairing codes, and key/token
  values. Message text is never logged.
- Run `./wa --logout` (or `./wa --logout --account <id>`) to remove the session
  and local cache for one account safely. `./wa --remove-account <id>` deletes a
  non-active account directory.

## Out of scope

- Attacks that require access to your already-unlocked OS user account.
- WhatsApp server-side behavior, account bans, or terms-of-service matters.
- Third-party client risks inherent to unofficial WhatsApp clients.
- Social engineering.

## Update integrity

`./wa --update` shows the release changelog and asks for confirmation before
downloading. It accepts release assets and `checksums.txt` only from official
GitHub release hosts (`github.com`, `api.github.com`,
`objects.githubusercontent.com`, `release-assets.githubusercontent.com`, and
`github-releases.githubusercontent.com`) over HTTPS. Before replacing the running binary it checks
the downloaded Linux binary's SHA-256 against the release `checksums.txt` and
runs the new binary with `--version` to confirm it matches the release tag. If the host,
checksum, or version check fails, the update is cancelled and the temporary
file is removed. The previous binary is kept as `wa.bak` for rollback.

## Supported versions

Only the latest published release receives security fixes.
