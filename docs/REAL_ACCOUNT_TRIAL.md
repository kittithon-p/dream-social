# First trial with a real account

Status: **Bluesky done on 2026-12-23**, Mastodon not yet.

**Result for Bluesky** (new account, posts deleted afterwards): steps 1 to 11, 13 and 14 as expected; every post was public exactly once.

| Checked | Result |
|---|---|
| Thai, emoji, link, hashtag | unchanged, link and tag can be clicked; about 4 seconds from "publish now" to public |
| One and four pictures | right order, every alternative text there, no camera data or location in the public files |
| Video | portrait video was first shown cropped to a square, because its size was not sent; fixed (sizes are read from the file) and repeated successfully |
| Scheduled | public 5 seconds after the planned time |
| First comment, delete | comment under the post; deleting in the app removed both |
| Lost answer | found by itself after about 2.5 minutes, no second copy |
| Metrics | first values one hour after publishing |
| Not tried | step 12, reconnecting after the app password was revoked |

## 1. What the owner does

1. Make a **new, throwaway account** used for nothing else. No real name, no real photos.
   - Bluesky: sign up at bsky.app. Confirm the e-mail address (video upload needs it). Then Settings → Privacy and security → App passwords → make one. Copy it once.
   - Mastodon: pick a server whose rules allow test posts from an app, sign up, wait for approval if the server asks for it. There is **no app password**: you approve Dream Social on your own server's page when connecting. Keep the default post visibility on *Public* or *Quiet public*; followers-only posts cannot be checked from outside.
2. Connect it yourself in the web app: **Social accounts** → choose the trial brand in the filter → **Connect Bluesky** (handle and app password) or **Connect Mastodon** (server name, then approve).
3. **Never send a password or app password in a chat, an e-mail or an issue.** Type it only into the web app. We only need the handle (`name.bsky.social`, or `user@server`).
4. Say in writing: "you may post to this account for the trial".
5. At the end: revoke the app password (Bluesky) or the app (Mastodon: Preferences → Account → Authorized apps). Deleting the account is up to you.

## 2. What the public will see

- The handle and profile of the throwaway account, about ten posts with the words we write (Thai, emoji, a link to `https://example.com`), a few harmless test pictures and one short test video, one reply to our own post, and the times. On Mastodon the post may show the name of the app.
- Every post is **public**. We delete them at the end, but deletion is a request: other servers, search engines, archives and anyone who saw them may keep copies. Use only material that may stay public for ever.
- Location and other personal data are removed from pictures before upload; choose pictures with nothing private in them anyway.

## 3. Settings: before and after

| Setting | For the trial | Afterwards |
|---|---|---|
| `ALLOW_REAL_PUBLISHING` (`.env`, read by api, worker, scheduler) | `true` | `false` |
| Publish mode of **the one trial account** (Social accounts → Turn on live publishing) | live | Back to validate only, then disconnect |
| `ANALYTICS_COLLECT_ENABLED` | `true` (only for the metrics step; free reads) | `false` |
| `ANALYTICS_COLLECT_X`, `ANALYTICS_COLLECT_PINTEREST` | stay `false` | `false` |
| Every other account | stays in validate-only (or is a mock account) | unchanged |
| Automations, content sources and recurring posts of the trial brand | none | none |
| Posting rules of the trial account (brand page → account rules) | 0 minutes between posts, no duplicate check | Follow the brand again |

Restart api, worker and scheduler after every change of `.env`. Use a brand made for the trial and a server that holds nothing else of value. Settings for the scripts (not secrets): `TRIAL_PROVIDER=bluesky` (or `mastodon`), `TRIAL_ACCOUNT=name.bsky.social` (or `user@server`), optional `TRIAL_MARK` (default `#dstrial`; end every trial text with it).

## 4. What we do

Run from the repository root with the server's own environment:

```bash
set -a; source ./.env; set +a
export TRIAL_PROVIDER=bluesky TRIAL_ACCOUNT=name.bsky.social
go run ./scripts/trial preflight   # the right account, and no other account in live mode
go run ./scripts/trial check       # public posts against our database; exit status 1 on any difference
go run ./scripts/trial targets     # destination ids
go run ./scripts/trial cleanup     # lists what would be deleted; add --yes to delete
```

The scripts work only on the account named in `TRIAL_ACCOUNT` and refuse anything else. `check` reads without signing in: on Bluesky [`com.atproto.repo.listRecords`](https://github.com/bluesky-social/atproto/blob/main/lexicons/com/atproto/repo/listRecords.json) on the account's server and `app.bsky.feed.getPosts` on [`public.api.bsky.app`](https://bsky.network/docs/api-directory); on Mastodon [`/api/v1/accounts/:id/statuses`](https://docs.joinmastodon.org/methods/accounts/). A server that does not show public posts without signing in makes `check` fail with its status code; compare by hand on the profile page then.

By hand, anyone can look at `https://bsky.app/profile/<handle>` or `https://<server>/@<user>` in a private window.

## 5. Trial list

Do them in order, and stop at the first surprise. After each publishing step run `check`: **"exactly once" means `check` reports 0 problems.** Write down the result and the time. Approve the post first if the brand asks for approval.

| # | Step | Expected, and how to see it |
|---|---|---|
| 1 | Connect the account. Run `preflight`. | Account listed as healthy, *validate only*. `preflight` names it and no other live account. |
| 2 | **Check connection**. Then, still validate only, *Publish now* a text. | Connection works. The post is refused with "real publishing is disabled"; `check` shows nothing public. |
| 3 | Set the settings of section 3, restart, turn on live publishing for this account. Run `preflight`. | `ALLOW_REAL_PUBLISHING: true`, this account live, no other. |
| 4 | Text with Thai, emoji and a link: `ทดสอบ ภาษาไทย 🌸👨‍👩‍👧 https://example.com #dstrial`. | Public once. Thai and emoji unchanged; link and hashtag can be clicked. Bluesky shows no preview card (we send the link as text); Mastodon makes its own. |
| 5 | One picture with alternative text. | Public once with 1 image, 0 without alternative text. Bluesky: use a file under 2 MB. |
| 6 | Four pictures, each with its own alternative text. | 4 images in the chosen order, 0 without alternative text. |
| 7 | A short MP4 video (some seconds, a few MB). | Stays *publishing* while the platform processes it, then public once, marked video. Bluesky needs a confirmed e-mail; Mastodon limits differ by server. |
| 8 | Schedule a text 10 minutes ahead. Run `check` before and after. | Nothing public before the time; public once within about a minute after it. |
| 9 | A text with a first comment (the comment also ends in `#dstrial`). | Post once, one reply of our own under it. |
| 10 | **Lost answer** (below). | The post is public once while we do not know it; later *Published*; still once. Never a second copy. |
| 11 | Delete one post: open it → **Delete from Bluesky / Mastodon**. Delete the one of step 9. | The dialog says the first comment goes too. Post and comment are gone from the public page within a minute; marked deleted here; `check` stays at 0 problems. |
| 12 | **Reconnect**: revoke the app password (or the app) on the platform, then **Check connection**; schedule a text 30 minutes ahead; make a new app password and connect the same handle again. | The account turns *needs reconnect* and the post waits (Bluesky may accept the old sign-in for some minutes: check again later). After reconnecting it is healthy, the post goes out once. |
| 13 | **Metrics**: `ANALYTICS_COLLECT_ENABLED=true`, restart, wait (the scheduler looks every 15 minutes). Optionally like one post from another account. | Likes, reposts and replies appear in Analytics; values the platform does not give show as not available. |
| 14 | `cleanup`, then `cleanup --yes`, then `check`. | Every trial post and reply deleted; `check` has 0 public posts and no problems. |
| 15 | **Disconnect** the account. Set the settings back (section 3) and restart. | The account is gone from the list; the app password no longer stored. `preflight` now refuses (no such account). |

### Step 10: the lost answer

We break **our** side only: the platform gets and accepts the post, and writing that down here fails. This is the same recovery as a worker that dies in the middle of publishing.

```bash
# 1. schedule a text 10 minutes ahead in the web app, then find its destination id
go run ./scripts/trial targets
# 2. before the time comes
DC="docker compose -f docker-compose.yml -f docker-compose.dev.yml exec -T postgres psql -U dream_social -d dream_social"
$DC -v target=<destination id> < scripts/trial/lose-answer.sql
# 3. when the post shows on the public page (do not press anything in the app):
$DC < scripts/trial/restore-answer.sql
# 4. wait. The job's two-minute lease runs out, recovery asks the platform whether the post exists and finds it.
go run ./scripts/trial check
```

Expected: the destination stays *Publishing* (or *Unknown*) for a few minutes, then turns *Published* with the link to the same post. If it says *Unknown* and stays so, **do not press retry**: note it and look at the public page. A retry by a person is the only thing that can send it a second time.

## 6. If something goes wrong

- **Emergency stop** on the Queue page stops everything that has not gone out.
- Set the account back to validate only, or `ALLOW_REAL_PUBLISHING=false` and restart: nothing more reaches the platform.
- Revoke the app password or the app on the platform: we can then do nothing with the account.
- A post can always be deleted by hand on the platform.

## 7. What this trial does not show

It says nothing about other platforms, about rate limits under load, about token renewal over weeks, or about platforms that need app review.
