# Install Dream Social, step by step

[ภาษาไทย](INSTALL.th.md) · [Technical details](DEPLOYMENT.md) · [Connect each platform](CONNECT_PLATFORMS.md)

This guide takes you from an empty server to a working site. Follow the steps in order; the commands can be copied as they are. It uses `social.example.com` in place of your domain.

**Only want to try it?** You need no server or domain: see "Try it on your computer" in the [README](../README.md). Mock accounts let you go through every step without posting anywhere.

> **How far this is tested:** installed on one real server (Ubuntu 24.04 behind Traefik, a real HTTPS certificate, AWS S3 and Amazon SES). Not yet tried: a server without another web server, a real nginx in front, Debian, and Cloudflare R2. If a step does not match, please [open an issue](https://github.com/kittithon-p/dream-social/issues).

## 1. Get everything ready

| You need | Details |
|---|---|
| A server (VPS) | Ubuntu 24.04 or Debian 12 with at least 2 CPUs, 4 GB of memory and a 40 GB disk (better: 4 CPUs, 8 GB), and SSH access |
| A domain | for example `social.example.com`, with access to its DNS |
| S3 file storage | for pictures and videos, for example AWS S3 or Cloudflare R2 |
| A mail server (SMTP) | host, port, user name, password and a sender address your provider allows. Invitations and password resets are sent through it |
| A password manager | for the encryption key in step 8 |

The server, the storage and the mail service may cost money, depending on the providers you choose.

## 2. Point the domain at the server

Add one record at your domain provider:

| Type | Name | Value |
|---|---|---|
| `A` | `social` | the IP address of the server |

With Cloudflare, set it to **DNS only** (grey cloud) for now. The installation gets its HTTPS certificate by itself.

## 3. Prepare the server

Sign in to the server with SSH and see whether Docker is there:

```bash
sudo docker compose version
```

If it prints a version, skip the next block. If not, install Docker on Ubuntu like this (from [Docker's guide](https://docs.docker.com/engine/install/ubuntu/); for Debian use [this page](https://docs.docker.com/engine/install/debian/)):

```bash
sudo apt update
sudo apt install ca-certificates curl git
sudo install -m 0755 -d /etc/apt/keyrings
sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
sudo chmod a+r /etc/apt/keyrings/docker.asc
sudo tee /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/ubuntu
Suites: $(. /etc/os-release && echo "${UBUNTU_CODENAME:-$VERSION_CODENAME}")
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
sudo apt update
sudo apt install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
```

Then put the code into `/opt/dream-social`:

```bash
sudo git clone https://github.com/kittithon-p/dream-social.git /opt/dream-social
cd /opt/dream-social
```

Run every later command in this folder. Also open ports **80** and **443** in the firewall of the server and of your provider; the script does not change firewalls.

## 4. Set up the file storage

Create a new, private bucket that only Dream Social uses. Then let the script write its settings (put in your own bucket name and domain):

```bash
sudo scripts/ops/s3-json.sh your-bucket https://social.example.com
sudo cat var/install/s3-policy.json var/install/s3-cors.json
```

**AWS S3**

1. Keep *Block all public access* on when you create the bucket, and note its Region.
2. Bucket → **Permissions** → **Cross-origin resource sharing (CORS)** → Edit: paste only the part from `[` to `]` of `s3-cors.json`.
3. Bucket → **Management** → **Create lifecycle rule**: prefix `incoming/`, expire after 1 day (removes unfinished uploads).
4. In IAM, create a policy from `s3-policy.json`, create a new user with only this policy, and create an access key for it.

**Cloudflare R2**

1. R2 page → **API Tokens**: create a token with **Object Read & Write**, limited to this bucket. You get an Access Key ID and a Secret Access Key.
2. Bucket settings → **CORS Policy**: paste the part from `[` to `]` of `s3-cors.json`.
3. Bucket settings → **Object Lifecycle Rules**: delete files under `incoming/` after 1 day.
4. Note the endpoint, which looks like `https://<account>.r2.cloudflarestorage.com`. The Region is `auto`.

Keep both keys in your password manager; step 6 asks for them.

## 5. Check the server first

This command only looks and changes nothing:

```bash
sudo scripts/ops/install.sh --check
```

| Line starts with | Meaning |
|---|---|
| `ok` | fine |
| `note` | worth reading, does not stop the installation |
| `STOP` | has to be fixed first, see [Problems](#problems) |

## 6. Install

The first installation takes about 10 to 40 minutes. Run it in `tmux`, so that a lost SSH connection does not stop it:

```bash
sudo apt install tmux
tmux new -s install
sudo scripts/ops/install.sh
```

If the connection drops, sign in again and type `tmux attach -t install`.

The script asks these questions in this order. The value in `[ ]` is used when you just press Enter:

| Question | Answer |
|---|---|
| Domain of this installation | `social.example.com`, without `https://` |
| Your e-mail address | used for certificate notices and the test message |
| SMTP host, port, Encryption | from your mail provider, usually port `587` with `starttls` |
| SMTP user name, password | from your mail provider |
| Sender | a sender your provider allows, for example `Dream Social <no-reply@example.com>` |
| Bucket name, Region | from step 4 (R2: Region `auto`) |
| Endpoint address | AWS: just press Enter. R2: the endpoint |
| Access key id, Secret access key | from step 4 |
| Path-style addresses? | press Enter (`false`); `true` only for MinIO and similar |
| E-mail of the owner, Password | the account you will sign in with; at least 12 characters |
| Time zone, Language | for example `Europe/London` and `en` |
| Where to copy backups | press Enter if you have no place yet, see [Backups](#backup) |

Passwords and keys are not shown while you type. The internal passwords of the system are generated for you. Before anything starts, the script checks DNS, writes and deletes a test file in the bucket, and sends you a test message.

**It can be run again.** If it stops, fix the problem and run the same command: your answers are kept and only what is missing is asked. To correct an answer, edit it with `sudo nano .env` and run the script again.

## 7. If the server already runs another website

Skip this if Dream Social is the only site on the server.

**Traefik that reads Docker labels** (the usual hosting template, also with host networking): the script sees it, adds labels to its own container, and there is nothing for you to do. It reads only Traefik's start arguments, and never changes or restarts it. Traefik gets the certificate at the first visit. It stops with a message if another container already serves your domain. If your Traefik sits behind Cloudflare without `forwardedHeaders.trustedIPs`, every visitor shows Cloudflare's address: set that option in Traefik.

**Other web servers:** if nginx, Caddy, or a Traefik without the Docker provider uses ports 80 and 443, the script leaves it alone and writes what you have to add into `var/install/`:

| Web server | File |
|---|---|
| nginx | `var/install/nginx.conf` |
| Caddy | `var/install/Caddyfile.site` |
| Traefik | `var/install/traefik.yml` |

Add it to the configuration of that web server and reload it. With nginx you also get the certificate yourself, for example `sudo certbot --nginx -d social.example.com`.

## 8. Check the installation

1. **Save the encryption key now.** Run `sudo grep ENCRYPTION_KEYS .env` and copy the value into your password manager. Without it, connected social accounts can never be read again, even from a backup.
2. Open `https://social.example.com` and sign in.
3. **Settings → Security:** turn on two-factor authentication (2FA).
4. **Settings → Server setup:** see what is still missing. If it warns about where media comes from, set `CSP_MEDIA_ORIGINS` in `.env` and run `sudo docker compose up -d`. For AWS the value is `https://your-bucket.s3.your-region.amazonaws.com`.
5. **Media Library:** upload one picture and one short video.
6. **Team:** invite another address of yours and see that the mail arrives (look in the spam folder too).

With Cloudflare, you can now switch to Proxied (orange cloud), with SSL/TLS set to **Full (strict)**.

## 9. Start posting for real

After the installation, **posting to real platforms is off**. It has to be allowed twice:

1. Connect your accounts under **Social Accounts**. Bluesky, Mastodon and LINE OA connect right away; the others need an app of your own first, see [how for each platform](CONNECT_PLATFORMS.md).
2. Allow it on the server: `sudo nano .env`, set `ALLOW_REAL_PUBLISHING` to `true`, save, then run `sudo docker compose up -d`.
3. Allow it for each account: **Social Accounts** → **Turn on live publishing**.

To stop everything at once, press Emergency stop on the **Queue** page.

## Afterwards

<a id="backup"></a>
### Backups

The script sets up a database backup every day at 02:15 server time, in `var/backups/`, and keeps the newest 14. **These files are on the same server and are lost with it.** Set up a copy elsewhere as described below.

```bash
sudo scripts/ops/backup.sh                              # back up now
systemctl list-timers dream-social-backup.timer         # see the next run
```

**Copy them to S3 every day:**

1. Create a second, private bucket only for backups, in another region if you can. Turn on *Versioning* and add a lifecycle rule that expires files after 30 days.
2. Create a new IAM user that may only do `s3:PutObject` in this bucket. If the server is ever broken into, this key can neither read nor delete the older backups.
3. Install the `aws` program on the server, see [the AWS guide](https://docs.aws.amazon.com/cli/latest/userguide/getting-started-install.html).
4. Write the settings with `sudo nano /etc/dream-social/backup.env`:
   ```bash
   BACKUP_S3_URI=s3://your-backup-bucket/dream-social
   AWS_ACCESS_KEY_ID=...
   AWS_SECRET_ACCESS_KEY=...
   AWS_DEFAULT_REGION=eu-west-1
   ```
5. Have a missing copy reported, and try it now:
   ```bash
   sudo sed -i "s/REQUIRE_OFFSITE=0/REQUIRE_OFFSITE=1/" /etc/systemd/system/dream-social-backup.service
   sudo systemctl daemon-reload
   sudo systemctl start dream-social-backup.service
   sudo journalctl -u dream-social-backup.service -n 8        # has to say "off-site: t"
   ```

Do not keep `ENCRYPTION_KEYS` in the same place as the backups. How to restore: [DEPLOYMENT.md](DEPLOYMENT.md#restore).

### Update

```bash
cd /opt/dream-social
sudo scripts/ops/backup.sh
sudo git pull
sudo docker compose build
sudo docker compose up -d
sudo docker compose restart caddy
```

Read the [changelog](../CHANGELOG.md) before every update.

### Everyday commands

| To | Command |
|---|---|
| see whether everything runs | `sudo docker compose ps -a` (`migrate` shows `Exited (0)`, which is right) |
| read the logs | `sudo docker compose logs --tail 100 api worker scheduler` |
| pause | `sudo docker compose stop` |
| start again | `sudo docker compose up -d` |
| help a user who lost their 2FA (check who is asking first) | `sudo docker compose run --rm api users reset-2fa <e-mail>` |

<a id="problems"></a>
## Problems

| Message | What to do |
|---|---|
| `Docker is not installed` | do step 3 |
| `Docker does not answer` | run `sudo systemctl start docker`, and start the script with `sudo` |
| `… is not installed (apt install …)` | run the `sudo apt install` command that the message names |
| STOP at `processors`, `memory` or `free disk` | the server is too small, or has less than 20 GB free |
| `does not resolve` | DNS is not there yet: wait a while and run again; if it stays, check the `A` record of step 2 |
| `points at …, not at this server` | the `A` record names another server. If the Cloudflare proxy is on and you want that, run `sudo DS_SKIP_DNS_CHECK=1 scripts/ops/install.sh` |
| `cannot list incoming/` or `cannot write` | check bucket name, Region, endpoint, keys and the policy of step 4 |
| `CORS does not let … upload` | the CORS setting of step 4 is missing or names another domain. It must be `https://social.example.com`, without a `/` at the end |
| `cannot send mail` | check host, port, encryption, password and sender address. Some VPS providers also block mail ports |
| `.env is missing` although it was installed before | put the old `.env` back. Do not make a new one: new keys cannot read the existing data |
| `did not become ready` | see why with `sudo docker compose logs migrate api` |
| the browser warns about the certificate | check that ports 80 and 443 can be reached from outside, then `sudo docker compose logs --tail 50 caddy` |
| uploading a picture fails | usually CORS: run `sudo scripts/ops/install.sh --check` again |

Still stuck? [Open an issue](https://github.com/kittithon-p/dream-social/issues) with the message you see. **Never attach `.env` or keys.** Report security problems as described in [SECURITY.md](../SECURITY.md).

## Remove it

```bash
sudo systemctl disable --now dream-social-backup.timer
sudo docker compose down          # stops and removes the containers; the data stays
```

To delete the data as well, use `sudo docker compose down -v`. **This deletes the database for good**; copy your backups away first. Files in the bucket have to be deleted at the storage provider.
