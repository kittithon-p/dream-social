# Connecting your social platforms

[ภาษาไทย](CONNECT_PLATFORMS.th.md) · Checked against the official pages on **2026-12-23**. Platforms change their screens and rules often.

Facebook, Instagram, Threads, X, TikTok, YouTube, LinkedIn, Pinterest and Google Business only let a program post through an **app** that you register with them. You register once per installation; after that you connect as many accounts as you like. Bluesky, Mastodon, LINE and [Instagram through Buffer](#instagram-through-buffer) need no app of this kind.

**Read this first: what you can realistically do on your own**

| Platform | Your own accounts, without a review | What a review or approval is for | Cost stated by the platform |
|---|---|---|---|
| Facebook, Instagram | Yes, for people who have a role on your app | Accounts of people with no role | none stated (unverified) |
| Threads | Yes, for accounts you add as testers | Everyone else | none stated (unverified) |
| X | Yes | Nothing | **Paid**: you buy credits; a post costs US$0.015, a post with a link US$0.20 |
| YouTube | Yes, with a Google warning screen | Removing the warning, more than 100 users, more quota | free daily quota |
| TikTok | **Only privately**: posts are visible to yourself only | Public posts need an audit that **rejects tools for your own or your team's accounts** | none stated (unverified) |
| LinkedIn (company Pages) | **No**: access is requested and reviewed | Only for registered companies | none stated (unverified) |
| Pinterest | **Only privately**: pins made with trial access are visible only to you | Public pins need "Standard access" (video demo) | none stated (unverified) |
| Google Business | **No**: access to the API is requested | Needs a Business Profile verified for 60 days and a website | none stated (unverified) |
| [Instagram through Buffer](#instagram-through-buffer) | Yes, with your own Buffer account and API key: no Meta app, no review | Nothing | Your Buffer plan. The Free plan has 3 channels and a small request quota |

## Before you start

- **A public https address** for Dream Social, for example `https://social.example.com`. It is `APP_URL` in your settings. With `http://localhost` several platforms refuse the address, and Instagram and Threads cannot fetch your pictures (they download them from your server).
- **The callback address** (also called redirect URI) is your address followed by `/social-accounts/callback/<platform>`. Dream Social shows it in the setup dialog: copy it exactly, every character counts.
- A **website with a privacy policy** and a **business e-mail address**: several platforms ask for them.
- Keys are secrets. Paste them only into Dream Social, never into a chat or an e-mail.
- Real publishing stays off until you switch it on (see [DEPLOYMENT.md](DEPLOYMENT.md)).

## Connecting a second account of the same platform

The platform usually remembers who is signed in in your browser.

| Platform | How to get the other account |
|---|---|
| Facebook, Instagram | One sign-in can grant **many Pages at once**: tick them all. For another person, that person signs in; sign out of facebook.com first or use a private window |
| Google (YouTube, Business) | Google asks which account to use |
| Instagram through Buffer | One key shows every Instagram channel of that Buffer account. For another Buffer account, create a key there and connect with it |
| TikTok | Dream Social asks TikTok to show its page again. Sign out of tiktok.com if it offers no other account (not stated in the documentation) |
| Threads, X, LinkedIn, Pinterest | No documented way to ask. **Sign out on the platform first, or use a private window** |

---

## Facebook and Instagram (one Meta app)

**Register:** <https://developers.facebook.com/apps>. First [register as a developer](https://developers.facebook.com/docs/development/register) with your Facebook account (accept the terms, confirm phone and e-mail).

1. **Create App**. Choose the use cases **Manage everything on your Page** and, for Instagram, **Manage messaging and content on Instagram**. A use case cannot be removed later.
2. Open **Dashboard**, select each use case (**Customize**) and add the permissions:
   - Facebook: `pages_show_list`, `pages_read_engagement`, `pages_manage_posts`, `pages_manage_engagement`, `pages_manage_metadata`, `read_insights`, `business_management`
   - `business_management` is needed for Pages that belong to a business portfolio: [without it Meta does not return them](https://developers.facebook.com/docs/graph-api/changelog/non-versioned-changes/nvc-2023). Add it **before** you connect or reconnect: Meta may refuse the sign-in when an app asks for a permission it does not have. The permission reaches the whole business portfolio, not only Pages. Dream Social uses it only to find your Pages; in Meta's window, share only the businesses and Pages you need. An app that connects other people's accounts may need Meta's review for it.
   - Instagram: `instagram_basic`, `instagram_content_publish`, `instagram_manage_comments`, `instagram_manage_insights`, `pages_show_list`, `pages_read_engagement`, `business_management`
3. In the left menu open **Facebook Login for Business → Settings**. Add **both** callback addresses (`.../callback/facebook` and `.../callback/instagram`), press **Check URI**, then **Save changes**. Meta requires an exact match and, for new apps, https.
4. Open **App settings → Basic**. **App ID** and **App Secret** are there. Paste both into Dream Social.
5. In Dream Social connect Facebook and tick your Pages.

**Instagram** needs a **Business or Creator** account that is linked to a Facebook Page; private personal accounts cannot be used. Instagram accepts at most 100 posts by programs in 24 hours. A Page may have to pass "Page Publishing Authorization" first.

**Your own accounts:** no App Review is needed if only people with a role on the app use it. Meta also counts people with a role in a business that has claimed the app.

**A second person** (partner, staff) before review: in **App roles → Roles** add them. A **Tester** is enough (an ordinary Facebook user; you may only add your employees or people with an agreement with you); an Administrator or Developer must have registered as a developer. They **accept the invitation**, and they need the right to create content on the Page. If the app is connected to a business portfolio, roles are managed in Business Manager.

**Review:** for anyone without a role: App Review per permission and Business Verification.

**Check after your first post (unverified):** Meta says content made while an app is in *development mode* is seen only by people with a role. Whether your new app has this mode depends on how it was created. Look at the post from an account with no role; if it is not visible, publish the app in the dashboard.

**Unverified:** whether `http://localhost` is accepted; whether Dream Social's sign-in works with every combination of Facebook Login for Business settings (Meta recommends a "configuration" instead of a permission list).

Sources: [create an app](https://developers.facebook.com/docs/development/create-an-app), [app roles](https://developers.facebook.com/docs/development/build-and-test/app-roles), [app modes](https://developers.facebook.com/docs/development/build-and-test/app-modes), [access levels](https://developers.facebook.com/docs/graph-api/overview/access-levels), [Pages use case](https://developers.facebook.com/docs/development/create-an-app/pages-use-case), [redirect checking](https://developers.facebook.com/docs/facebook-login/security), [Instagram publishing](https://developers.facebook.com/docs/instagram-platform/content-publishing).

## Threads

**Register:** <https://developers.facebook.com/apps>.

1. **Create App** with the use case **Access the Threads API**.
2. Add the permissions `threads_basic`, `threads_content_publish`, `threads_manage_replies`, `threads_read_replies`, `threads_manage_insights`, `threads_delete`.
3. In the use case settings, add the callback address `.../callback/threads` to the redirect URLs (the exact screen name is unverified).
4. In **App settings → Basic** copy the **Threads App ID** and **Threads App secret**. They are **not** the same as the Meta App ID.
5. Under **App roles → Roles → Add People** choose **Threads Tester** for every Threads profile you want to connect. The profile accepts under **Account settings → Website permissions** on Threads.

**Your own accounts:** work at once as testers. **Others:** App Review and a published app.
Permission lasts 90 days and is renewed automatically for public profiles; a **private** profile has to connect again after that.
Pictures and videos must be reachable on the public internet. **Unverified:** `localhost`.

Sources: [get started](https://developers.facebook.com/docs/threads/get-started), [authorization](https://developers.facebook.com/docs/threads/get-started/get-access-tokens-and-permissions).

## X

**Register:** <https://console.x.com>, sign in with your X account, accept the Developer Agreement.

1. **New App**: give a name, description and use case.
2. In the app's authentication settings turn on **OAuth 2.0**, type **Web App**, and add the callback address `.../callback/x`. On your own computer use `http://127.0.0.1`, **not** `localhost`.
3. Copy the **Client ID** and **Client Secret**. They are shown **once**.
4. **Buy credits** in the Developer Console and set a spending limit.

Permissions asked at sign-in: `tweet.read`, `tweet.write`, `users.read`, `media.write`, `offline.access`.
**Cost** (pay per use, no subscription): create a post US$0.015; a post with a link US$0.20; reading a post US$0.005 each. Prices can change.

Sources: [apps](https://docs.x.com/fundamentals/developer-apps), [getting access](https://docs.x.com/x-api/getting-started/getting-access), [pricing](https://docs.x.com/x-api/getting-started/pricing), [OAuth 2.0](https://docs.x.com/fundamentals/authentication/oauth-2-0/authorization-code).

## TikTok

**Read first:** TikTok's review rules say apps must not be for private or personal use, and name "a utility tool to help upload contents to the account(s) you or your team manages" as **not acceptable**. Without the audit, every post is **visible only to yourself**, at most 5 accounts may post in 24 hours, and those accounts must be set to private.

**Register:** <https://developers.tiktok.com> (developer account with your e-mail).

1. Profile icon → **Manage apps** → **Connect an app**.
2. Fill in name, icon (1024×1024), category, description; platform **Web** with your website.
3. **Add products**: **Login Kit** and **Content Posting API** (turn on **Direct Post**). Scopes: `user.info.basic`, `user.info.profile`, `video.publish`, `video.list`.
4. In Login Kit add the redirect URI `.../callback/tiktok`. It must be **https** (no localhost), without parameters.
5. To try without review, switch the app to **Sandbox**, and add your TikTok account under **Target users** (up to 10).
6. **Client key** and **Client secret** are in the **Credentials** section.

**For public posts:** verify your website addresses (**URL properties**), upload a demo video, **Submit for review**, then pass the Content Posting API audit.

Sources: [register](https://developers.tiktok.com/doc/getting-started-create-an-app), [sandbox](https://developers.tiktok.com/docs/en/add-a-sandbox), [Login Kit for web](https://developers.tiktok.com/doc/login-kit-web), [direct post](https://developers.tiktok.com/doc/content-posting-api-get-started), [review rules](https://developers.tiktok.com/doc/app-review-guidelines), [sharing rules](https://developers.tiktok.com/docs/en/content-sharing-guidelines).

## YouTube

**Register:** <https://console.cloud.google.com> (create a project).

1. **APIs & Services → Library**: enable **YouTube Data API v3**.
2. **Google Auth platform → Branding**: **Get Started**, app name, your e-mail; **Audience**: **External**.
3. **Data Access → Add or Remove Scopes**: `youtube.upload`, `youtube.force-ssl`, `youtube.readonly`.
4. **Audience**: set the publishing status to **In production**. While it is *Testing*, the connection **stops working after 7 days**.
5. **Clients → Create Client → Web application**, add the authorized redirect URI `.../callback/youtube`. https is required; `http://localhost` is allowed.
6. Copy **Client ID** and **Client secret** (the secret is shown only at creation).

**Your own accounts:** work at once. Google shows an "unverified app" warning; continue past it. The limit is 100 users in the life of the project until Google verifies the app. (Google also offers a "Personal mode" for a single own account without the warning.)
**Quota:** 100 video uploads a day per project are included. More needs an audit. Google's documentation says uploads of unverified projects are **not** restricted to private.
An unused OAuth client is deleted after six months (with an e-mail 30 days before).

Sources: [credentials](https://developers.google.com/identity/protocols/oauth2/web-server), [consent screen](https://developers.google.com/workspace/guides/configure-oauth-consent), [7-day expiry](https://developers.google.com/identity/protocols/oauth2), [unverified apps](https://support.google.com/cloud/answer/7454865), [quota and audits](https://developers.google.com/youtube/v3/guides/quota_and_compliance_audits).

## LinkedIn (company Pages only)

**Read first:** the Community Management API is given **only to registered legal organizations for commercial use**. A private person cannot get it. Personal e-mail addresses are refused.

**Register:** <https://www.linkedin.com/developers/apps>.

1. **Create app** and link it to your **LinkedIn company Page**; a **super admin of the Page verifies** the app.
2. **Products**: request **Community Management API** (Development tier). The form asks for the legal name, registered address, website, privacy policy and a verified business e-mail. It is safest to use a new app for this product only (unverified).
3. **Auth** tab: add the redirect URL `.../callback/linkedin` (https).
4. **Auth** tab: copy **Client ID** and **Client Secret**.

Permissions: `w_organization_social`, `r_organization_social`, `rw_organization_admin`, `w_organization_social_feed`. The person connecting needs a role on the company Page.
The Development tier allows limited use and building must finish within 12 months; **Standard tier** needs another form and a screen recording. **Unverified:** `localhost`.

Sources: [apply](https://learn.microsoft.com/en-us/linkedin/marketing/community-management-app-review), [tiers](https://learn.microsoft.com/en-us/linkedin/marketing/increasing-access), [sign-in](https://learn.microsoft.com/en-us/linkedin/shared/authentication/authorization-code-flow).

## Pinterest

**Register:** <https://developers.pinterest.com> with a Pinterest **business account** (e-mail verified).

1. **My apps**: accept the Developer Terms, then **Connect app** and fill in the request (the name may not contain "Pinterest").
2. Wait for the e-mail approving **Trial access**.
3. **My apps → Manage → Configure → Redirect URIs**: add `.../callback/pinterest`, **Add**, save. It must match exactly; Pinterest's documentation mentions `localhost` for testing.
4. Copy the **app ID** and **app secret key**.
5. For pins that others can see, press **Upgrade** (Standard access) and upload a **video** showing the sign-in and an action. This is required even if you are the only user.

Permissions: `boards:read`, `boards:write`, `pins:read`, `pins:write`, `user_accounts:read`.

Sources: [connect app](https://developers.pinterest.com/docs/getting-started/connect-app/), [access tiers](https://developers.pinterest.com/docs/key-concepts/access-tiers/), [sign-in](https://developers.pinterest.com/docs/getting-started/set-up-authentication-and-authorization/).

## Google Business Profile

**Read first:** you must manage a Business Profile that has been **verified and active for 60 days or more** and have a website for the business. Access to the API is requested; until it is approved your quota is 0.

1. Create a project at <https://console.cloud.google.com> and note its **Project Number**.
2. Request access with Google's [API contact form](https://developers.google.com/my-business/content/prereqs): choose **Application for Basic API Access**, using an e-mail that is owner or manager of the profile.
3. After approval enable the Business Profile APIs, among them **My Business Account Management API** and **My Business Business Information API** (the list is in the basic setup page).
4. Set up the consent screen as for YouTube (steps 2 and 4), scope `business.manage`.
5. **Create Client → Web application**, redirect URI `.../callback/google_business`.
6. Copy **Client ID** and **Client secret**.

Sources: [prerequisites](https://developers.google.com/my-business/content/prereqs), [basic setup](https://developers.google.com/my-business/content/basic-setup).

## Instagram through Buffer

A second way to reach Instagram: Dream Social hands the post to [Buffer](https://buffer.com), which publishes it. You need no Meta app and no review. It is a separate channel from the direct Instagram connection above; you may use both for different accounts.

**This has not been tried with a real Buffer account yet.** It is built from Buffer's documentation and tested against a stand-in.

**Before you start**

- A Buffer account with your Instagram account connected **at Buffer** as a business or creator account. A personal profile is listed when you connect but cannot be chosen, because Buffer can only send a reminder to your phone for it: change the profile to a professional account at Instagram, then connect it again at Buffer. If a connected profile becomes a personal one later, its posts fail and nothing is sent.
- Your pictures, videos and captions are sent to Buffer and kept there. No public address for Dream Social is needed.

**Create the key**

1. At Buffer open **Settings → API**: <https://publish.buffer.com/settings/api>.
2. Create a new API key and tick these five permissions: `account:read`, `posts:read`, `posts:write`, `assets:read`, `assets:write`.
3. A key keeps the permissions it was created with. A key made before 3 December 2026 lacks the two `assets` permissions: create a new one. The Free plan allows one key; regenerating it stops every other program that uses the old one.
4. In Dream Social open **Social accounts**, choose Instagram in the **Through Buffer** group, paste the key, then tick the channels and choose a brand. Type the key only there. It is stored encrypted and never shown again.

Buffer names no way to ask what a key is allowed to do. Dream Social refuses a key when Buffer clearly says a permission is missing; a missing permission can still show up at the first post, which then fails with that reason. To use a new key, connect again with it: channels already here are reconnected.

**What does not work through Buffer**

- No first comment: Buffer’s Free plan has none, and Buffer’s API does not tell whether it was posted. The composer says so, and a post that has one cannot be scheduled or published to this channel. To keep it for other platforms, leave the main first-comment field empty and write it in their own tabs.
- No statistics: these posts are left out of the reports.
- No editing or deleting a published post from Dream Social. Do it in Instagram, then mark the post as removed by hand.
- No text-only post, and no cover picture for a video.

**Things that behave differently**

- Captions are counted the way Buffer counts them: up to 2,200, where an emoji counts 2 and a line break counts 2.
- Dream Social keeps the schedule and asks Buffer to publish at that moment. Nothing waits in your Buffer queue. If the queue of the channel is paused at Buffer, or its daily limit is used up, the post fails and nothing is sent.
- If Buffer holds the post for approval, or only sends a reminder, the result is **unknown**: finish or delete it at Buffer, then confirm the result in Dream Social. The same happens when Buffer's answer is lost: Dream Social looks for the post first and never sends it twice on its own.
- Buffer limits requests per plan. Free: 150 per 15 minutes, 600 per day and 1,000 per channel per 30 days (at most 3,000), shared by all your keys. One post uses several requests. When the quota is used up, posts wait or fail until it resets.
- The same Instagram account connected both directly and through Buffer can be chosen twice in one post. Dream Social warns you; the post would appear twice.

Sources: [authentication and permissions](https://developers.buffer.com/guides/authentication.md), [rate limits](https://developers.buffer.com/guides/api-limits.md), [posts and scheduling](https://developers.buffer.com/guides/posts-and-scheduling.md), [uploading media](https://developers.buffer.com/guides/hosting-media.md), [pricing](https://buffer.com/pricing).
