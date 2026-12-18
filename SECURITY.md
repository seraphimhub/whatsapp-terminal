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

This project stores a linked WhatsApp device session locally. Treat `wa.db`,
`cache.key`, `cache.json`, `media.json`, and `media/` as private data.

- Local cache files (`cache.json`, `media.json`) are encrypted with
  AES-256-GCM. The key is stored separately in `cache.key` with owner-only
  permissions.
- The WhatsApp session database `wa.db` is not encrypted by this app. It is
  protected by owner-only file permissions (`0600`).
- Logs in `wa.log` mask long phone numbers, pairing codes, and key/token
  values. Message text is never logged.
- Run `./wa --logout` to remove the session and local cache safely.

## Out of scope

- Attacks that require access to your already-unlocked OS user account.
- WhatsApp server-side behavior, account bans, or terms-of-service matters.
- Third-party client risks inherent to unofficial WhatsApp clients.
- Social engineering.

## Update integrity

`./wa --update` downloads release assets only from GitHub Releases and verifies
the binary's SHA-256 against the release `checksums.txt` before replacing the
running binary. If the checksum does not match, the update is cancelled.

## Supported versions

Only the latest published release receives security fixes.
