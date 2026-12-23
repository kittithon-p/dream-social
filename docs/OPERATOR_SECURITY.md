# Keys, backups, restore and reporting

For whoever runs an installation. The threat model and the controls behind it are in [SECURITY.md](SECURITY.md) (Thai); commands for daily work are in [DEPLOYMENT.md](DEPLOYMENT.md).

## The secrets you keep

| Secret | Where | If it leaks |
|---|---|---|
| `ENCRYPTION_KEYS` | `.env` (mode 600) **and** a copy in a password manager, apart from the database backups | change it (below), then renew what it protected at the source |
| `POSTGRES_PASSWORD`, `REDIS_PASSWORD` and the two addresses holding them | `.env` | change in the database or Redis and in `.env`, restart |
| SMTP, S3, Google sign-in, `METRICS_TOKEN`, platform app secrets | `.env` | make new ones at the provider, update `.env`, restart |
| Social account tokens, AI keys, webhook secrets, two-factor secrets | database, encrypted with `ENCRYPTION_KEYS` | reconnect or renew them in the app |

Never send these by chat or e-mail, and never commit `.env`.

**Losing `ENCRYPTION_KEYS` cannot be repaired:** connected accounts, AI keys, webhook secrets and two-factor secrets stay unreadable even with a good database backup.

## Changing the encryption key

1. Make a key: `openssl rand -base64 32`.
2. **Add** it, keep the old one: `ENCRYPTION_KEYS=v1:<old>,v2:<new>` and `ENCRYPTION_ACTIVE_KEY=v2`. Store the new value in the password manager before going on.
3. `docker compose up -d`, so that every service has both.
4. `docker compose run --rm api keys rotate` encrypts what is stored with the new key. It can be run again; every line must report `left 0`. The unsubscribe links in daily summaries already sent are sealed with the key of that moment: after the old key is removed they stop working (the next summary carries a new link, and the settings page always works).
5. Remove `v1` only when no backup you might restore was made with it (30 days with the suggested retention).

After a leak do steps 1 to 4 at once **and** renew the secrets themselves (reconnect social accounts, new AI keys and webhook secrets, members set up two-factor sign-in again): whoever has the old key and an old backup can read the old values.

## Backups

[Schedule them](DEPLOYMENT.md#backup--restore): none happen by themselves. A backup file holds everything in the database, readable except for the encrypted columns. The script does not encrypt the file (the S3 upload asks for server-side encryption), so keep it where few can read it, or encrypt it with `age` or `gpg` before it leaves the server.

## Restore

Use [the restore steps](DEPLOYMENT.md#restore). They pause all publishing and end sessions, connected apps, invitations and reset links, because a backup is older than what really happened since. Check API keys and members before resuming.

## When something is wrong

1. **Stop posting:** Emergency stop on the Queue page, or `docker compose stop worker scheduler`.
2. A suspected account: suspend the member, revoke their API keys and connected apps.
3. A suspected secret: change it as in the table above, and remove the app's access on the platform itself.
4. Keep evidence: export the activity log, `docker compose logs --since 48h > logs.txt`, take a backup before repairing data. Delete no logs meanwhile.
5. If personal data was exposed, check what your law requires you to report, and by when.

## Accepted risks worth knowing

- Rate limits need Redis: while Redis is down, requests are let through. Alert on it and use two-factor sign-in.
- Signed media links work for anyone who has them until they expire (`MEDIA_URL_TTL`, 6 hours).
- A confirmation from an AI client shows that a preview happened, not that a person agreed. Give publishing rights only to clients you trust.
- Text from outside (articles, feeds, sheets) can mislead AI writing. Keep approval by a person for it.
- Without video conversion, location data inside a video stream itself can remain.

The full list is in section 22 of [SECURITY.md](SECURITY.md).

## Reporting a vulnerability

To the authors of Dream Social: see [SECURITY.md in the repository root](../SECURITY.md). Do not describe the problem in a public issue. Include the version (shown at `/readyz`), the steps and the impact, and test only on your own installation.

If you host Dream Social for others, give them your own contact for reports.
