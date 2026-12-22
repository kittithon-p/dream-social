# Requirements status

Audit of `docs/FUNCTIONAL_REQUIREMENTS.md` (every FR number) and `docs/requirements/MASTER_PROMPT.md` sections 5 to 16 against the code, first audited 2026-12-22 and updated 2026-12-23 to `main` plus the branches about to be merged into it (`work/adapters` with the bulk and delete actions, `work/ops`, `work/mcp`).

States: **done** · **done with stubs** (works, but the outside service was only ever a stub or a mock: no real platform, AI provider, Stripe or Google call) · **partly** · **missing** · **left out** (on purpose).

**How to read the evidence.** A row names the test or file that carries the behaviour. Rows were judged from route lists, test names and targeted searches of the code; not every acceptance criterion was re-read line by line, and no test was written for this audit. Web behaviour was judged from the source, not clicked through.

## Totals

| State | Count |
|---|---|
| done | 319 |
| done with stubs | 71 |
| partly | 30 |
| missing | 21 |
| left out | 1 |
| all | 442 |

**Done with stubs is not done for real.** No real social platform, AI provider, Stripe or Google service has been called; real publishing is off by default. Translations other than English and Thai are machine written and not reviewed by native speakers. The browser smoke scripts are not run in CI.

## Partly done or missing

Size: **S** one package or screen, **M** API and screen, **L** several of them or a new subsystem. The release is under feature freeze: everything below waits until after it.

| Priority | Requirements | Work | Size |
|---|---|---|---|
| High | FR-CAL-009, CAL-010, SCH-014, SCH-025, SOC-031 | Web controls for what the API already does: bulk schedule and cancel, the choice for overdue posts on resume, cancel the posts of an article, delete a published post | M |
| High | FR-SOC-031 | Mark a destination as removed by hand (Meta platforms may not answer "not found") | S |
| Medium | FR-CMP-021 | Version diff and restore in the web app | M |
| Medium | FR-CMP-033, CMP-034, SCH-009 | Recurring posts and several dates per post | L |
| Medium | FR-SOC-036, SET-003 | Platform app credentials per workspace, stored encrypted | L |
| Medium | FR-NOTI-001, NOTI-006, NOTI-007 | Notification page, preferences, daily digest | L |
| Medium | FR-ANL-023, ANL-020 | Date presets; performance by content type | S |
| Medium | FR-CAL-015 | Colour calendar by brand or status | S |
| Medium | FR-APR-006 | Per-platform approval requirement | M |
| Low | FR-SCH-003, SCH-008, SCH-010, SCH-012 | Auto-scheduling with reasons, priority, campaign pacing, queue shuffle | L |
| Low | FR-SOC-012 | Bluesky atproto OAuth | L |
| Low | FR-SOC-032, SOC-033, SOC-035 | Edit published posts; quota counters; app review status | L |
| Low | FR-AI-010, AI-014..017, AI-001, AI-018 | Poster generation, analysis, time suggestion, similarity, closing-date detection, image interface, few-shot examples | L |
| Low | FR-CMS-003, CMS-006, CMS-021, AUTO-033 | Custom CMS field mapping; write status back to Sheets and CMS | L |
| Low | FR-TCAS-002, AUTO-022, AUTO-026 | TCAS sync from Sheets; verification-status condition; generate-media action | M |
| Low | FR-MED-011, MED-012, MED-015, MED-023, CMP-011 | Size-aware compression, custom crop, similar-image detection, resumable upload | L |
| Low | FR-MCP-026 | Import media from a URL over MCP | S |
| Low | FR-CMP-007, WS-009 | Mention warnings and Bluesky mentions; brand kit | M |
| Low | FR-AUTH-015, SET-004, SET-005 | Instance admin page, per-workspace flags, instance settings | M |

Known limits of what is done: two simultaneous resumes that both send overdue posts back to draft can deadlock (one gets an error, nothing is lost); a picture too large to turn in memory keeps an orientation tag only; turning a still WebP stores it as JPEG or PNG.

| Id | State | What is not there |
|---|---|---|
| FR-AUTH-015 | partly | The operator has a server setup page and can manage plans; there is no page with instance health and workspace count (the requirement marks it future work) |
| FR-WS-009 | partly | No brand kit: logos, colours, fonts, watermark |
| FR-SOC-012 | partly | App-password sign-in only; no atproto OAuth (DPoP, PAR, PKCE) |
| FR-SOC-031 | partly | API only: no button in the web app. On Facebook, Instagram and Threads a post already deleted by hand may answer delete_failed, and there is no way to mark it removed |
| FR-SOC-032 | missing | Editing a published post is not offered anywhere |
| FR-SOC-033 | partly | Reacts to 429 and two platform quotas; no per-app/per-account quota counters (e.g. 30 Reels/24h, Threads 250/24h) |
| FR-SOC-035 | missing | No record of app review / audit status per provider and workspace |
| FR-SOC-036 | missing | No per-workspace platform app credentials |
| FR-CMP-007 | partly | No Bluesky mention facets and no warning where a mention will not link |
| FR-CMP-011 | partly | No resumable or multipart upload |
| FR-CMP-021 | partly | No diff or restore in the web app |
| FR-CMP-033 | missing | No recurring posts |
| FR-CMP-034 | missing | One publishing time per post |
| FR-CAL-009 | partly | API only: no multi-select in the web app |
| FR-CAL-010 | partly | API only: no multi-select in the web app |
| FR-CAL-015 | partly | No switch between colour-by-brand and colour-by-status |
| FR-SCH-003 | partly | Does not use best-time data or priority, and gives no reason for the choice |
| FR-SCH-008 | partly | No API field or control sets a priority |
| FR-SCH-009 | missing | No recurring queue schedule |
| FR-SCH-010 | missing | Campaign dates do not limit or pace scheduling |
| FR-SCH-012 | missing | No queue shuffle |
| FR-SCH-014 | partly | API only: the resume dialog shows a note but offers no choice |
| FR-SCH-025 | partly | No button in the web app |
| FR-MED-011 | partly | No compression to fit a destination's size limit |
| FR-MED-012 | partly | No custom resize or crop with a focal point |
| FR-MED-015 | partly | No perceptual (similar-image) detection |
| FR-MED-023 | missing | No custom resolution |
| FR-APR-006 | partly | Brand policy has no "always approve for platform X" rule |
| FR-ANL-020 | missing | No performance by content type or tag |
| FR-ANL-023 | partly | No presets (Today, Yesterday, 7/28/30/90 days); default range only |
| FR-AI-001 | partly | Text only: no image generation interface |
| FR-AI-010 | missing | No poster generation |
| FR-AI-014 | missing | No AI analysis of performance |
| FR-AI-015 | missing | No AI posting-time suggestion (analytics best-times exists) |
| FR-AI-016 | missing | No similar-content detection |
| FR-AI-017 | missing | No AI detection of closing dates |
| FR-AI-018 | partly | No example posts (few-shot) per brand |
| FR-CMS-003 | partly | No pull from a custom API with configurable field mapping |
| FR-CMS-006 | partly | Read only; no status written back |
| FR-CMS-021 | missing | Nothing is written back to the CMS |
| FR-TCAS-002 | partly | Import by JSON/CSV only; no sync from Google Sheets or Ghost fields |
| FR-MCP-026 | partly | No import from a public URL |
| FR-MCP-047 | left out | Marked "proposed" in the requirement |
| FR-AUTO-022 | partly | No "verification status" condition |
| FR-AUTO-026 | missing | No "generate media" action |
| FR-AUTO-033 | missing | No "update Google Sheets" action (marked Later) |
| FR-NOTI-001 | partly | No notification page; e-mail only for critical notices |
| FR-NOTI-006 | missing | No notification preferences |
| FR-NOTI-007 | missing | No daily digest |
| FR-SET-003 | partly | No platform app credential settings (see SOC-036) |
| FR-SET-004 | partly | workspaces.feature_flags and plan_code are unused; no per-provider flag |
| FR-SET-005 | missing | No instance settings API or screen (the setup page only reads the configuration) |

## All functional requirements

### Authentication and roles

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-AUTH-001 | Email & Password sign-in | done | server TestLoginSessionLogout; security TestPasswordHashRoundTrip |
| FR-AUTH-002 | Google sign-in (OIDC) | done with stubs | auth/google.go; server TestGoogleDoesNotLinkAnUnconfirmedAccount |
| FR-AUTH-003 | TOTP two-factor authentication | done | server TestTwoFactorFlow; security TestTOTPRFC6238Vectors |
| FR-AUTH-004 | Session management & CSRF | done | server TestCSRFAndOriginProtection, TestSessionIdleAndAbsoluteExpiry |
| FR-AUTH-005 | Password reset | done | server TestPasswordResetFlow |
| FR-AUTH-006 | Device / session list and revoke | done | server TestSessionsDeviceManagement |
| FR-AUTH-007 | Role-based access control | done | rbac TestBrandIsolation; server TestRBACAndBrandScopedMembers |
| FR-AUTH-008 | Custom roles & permissions | done | server TestPrivilegeEscalationBlocked; team/roles-panel.tsx |
| FR-AUTH-009 | API keys | done | server TestAPIKeysAndAIAgentLimits |
| FR-AUTH-010 | Audit logs | done | internal/audit; web activity-view.tsx, audit-actions.test.ts |
| FR-AUTH-011 | OAuth 2.1 authorization server for MCP clients | done | oauthserver TestCodeExchange, TestRefreshRotationAndReuse, TestConsentScopesAndGrants |
| FR-AUTH-012 | Security notification e-mails | done | server TestSecurityNotificationEmails |
| FR-AUTH-013 | Authentication rate limiting | done | server TestLoginRateLimit; auth TestAPIKeyLimitTellsTheCallerWhereItStands |
| FR-AUTH-014 | Bootstrap and invitation-only onboarding | done | cmd/api TestBootstrapCreatesOwnerAndNamedBrandsOnce; server TestInvitationsAreLimited |
| FR-AUTH-015 | Super Admin (instance operator) | partly | users.is_super_admin; plans operator API; server TestOperatorCanResetTwoFactor |
| FR-AUTH-016 | System role: Owner | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-017 | System role: Admin | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-018 | System role: Manager | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-019 | System role: Editor | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-020 | System role: Content Creator | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-021 | System role: Reviewer | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-022 | System role: Analyst | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-023 | System role: Viewer | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |
| FR-AUTH-024 | System role: AI Agent | done | rbac TestCatalogMatchesDatabase, TestSystemRolesUseKnownPermissions, TestAIAgentCannotApproveOrPublish |

### Workspaces and brands

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-WS-001 | Multiple workspaces | done | server TestTenantIsolation; web workspace-switcher.tsx |
| FR-WS-002 | Multiple brands per workspace | done | server TestBrandCRUDAndValidation |
| FR-WS-003 | Multiple websites per brand | done | workspace websites routes; brands/websites-section.tsx |
| FR-WS-004 | Multiple social accounts per brand | done | socialaccounts TestSocialAccountsCRUDAndLiveConfirmation |
| FR-WS-005 | Team management | done | server TestRBACAndBrandScopedMembers, TestInvitationsAreLimited |
| FR-WS-006 | Brand-specific settings | done | workspace/brands.go; brand-form.tsx |
| FR-WS-007 | Brand-specific AI instructions | done | brands ai_settings; ai TestProvidersAndCost |
| FR-WS-008 | Brand guidelines | done | brands.guidelines; ai/prompt.go; composer writing-help |
| FR-WS-009 | Brand assets (brand kit) | partly | media tags only (media TestMediaFolders) |
| FR-WS-010 | Brand-specific publishing rules | done | server TestBrandPublishingRulesAreEnforced |
| FR-WS-011 | Brand-specific approval workflow | done | posts TestAutomaticAndRiskBasedApproval; server TestOnlyAPersonChangesTheApprovalPolicy |
| FR-WS-012 | Tenant and brand data isolation | done | server TestTenantIsolation; media TestMediaTenantAndBrandIsolation |
| FR-WS-013 | No cross-brand publishing | done | publishing TestScenario10CrossBrand |
| FR-WS-014 | Brand ownership check before queueing and before publishing | done | publishing TestScenario10CrossBrand, worker pre-send checks |
| FR-WS-015 | Add brands, websites and accounts without code changes | done | brands/websites/accounts API and UI; cmd/api TestBootstrapDefaultsAreNeutral |

### Social platforms

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-SOC-001 | Facebook Pages provider adapter | done with stubs | social/facebook tests (TextPost, Reel, Story, ErrorMapping) |
| FR-SOC-002 | Instagram Business/Creator provider adapter | done with stubs | social/instagram tests |
| FR-SOC-003 | Threads provider adapter | done with stubs | social/threads tests |
| FR-SOC-004 | X (Twitter) provider adapter | done with stubs | social/x tests |
| FR-SOC-005 | TikTok provider adapter | done with stubs | social/tiktok tests |
| FR-SOC-006 | YouTube provider adapter | done with stubs | social/youtube tests |
| FR-SOC-007 | YouTube Shorts provider adapter | done with stubs | social/youtube (same upload path) |
| FR-SOC-008 | LinkedIn provider adapter | done with stubs | social/linkedin tests |
| FR-SOC-009 | Pinterest provider adapter | done with stubs | social/pinterest tests |
| FR-SOC-010 | LINE Official Account provider adapter | done with stubs | social/lineoa tests |
| FR-SOC-011 | Google Business Profile provider adapter | done with stubs | social/googlebusiness tests |
| FR-SOC-012 | Bluesky provider adapter | partly | social/bluesky tests |
| FR-SOC-013 | Mastodon provider adapter | done with stubs | social/mastodon tests |
| FR-SOC-014 | OAuth connection flow for social accounts | done with stubs | socialaccounts TestOAuthConnectFlow |
| FR-SOC-015 | Token refresh | done with stubs | publishing TestBackgroundRefreshAndSingleRefresher, TestScenario03TokenExpiredRefresh |
| FR-SOC-016 | Token expiration tracking | done | publishing TestExpiryWarningsOncePerDateAndLeadTime |
| FR-SOC-017 | Account validation & health check | done with stubs | daily health check; publishing TestAccountHealthCheck (stub platforms only) |
| FR-SOC-018 | Capability matrix | done | social/capabilities.yaml; TestEmbeddedMatrixIsValid |
| FR-SOC-019 | Disable unsupported features with reason | done | web composer-capabilities.test.ts |
| FR-SOC-020 | No assumed capabilities | done | social TestKnownPlatformLimits, TestFormatCapability |
| FR-SOC-021 | Official APIs only, no browser automation | done | internal/social adapters use HTTP APIs only |
| FR-SOC-022 | Provider adapter interface & mock provider separation | done | social TestRegistryRejectsMockWhenNotAllowed; TestEveryProviderIsRegistered |
| FR-SOC-023 | Text publishing capability | done with stubs | posts/compose TestCheckCapabilities; adapter tests |
| FR-SOC-024 | Image publishing capability | done with stubs | adapter image tests |
| FR-SOC-025 | Video publishing capability | done with stubs | adapter video tests |
| FR-SOC-026 | Carousel publishing capability | done with stubs | adapter carousel tests |
| FR-SOC-027 | Reels publishing capability | done with stubs | facebook ReelStartUploadPollFinish; instagram ReelAndStory |
| FR-SOC-028 | Stories publishing capability | done with stubs | facebook PhotoStory; instagram ReelAndStory |
| FR-SOC-029 | First comment capability | done with stubs | publishing TestFirstCommentFailureKeepsPostPublished |
| FR-SOC-030 | Analytics capability per provider | done | capabilities.yaml; analytics sources |
| FR-SOC-031 | Post deletion capability | partly | POST .../targets/{id}/delete-published (publishing/remove.go; posts TestDeletePublishedPost; mastodon TestEngineDeletesAPublishedStatus) |
| FR-SOC-032 | Post editing capability | missing | capability matrix only |
| FR-SOC-033 | Rate limit awareness | partly | publishing TestScenario05RateLimitRetryAfter; instagram PublishingLimit; lineoa Quota |
| FR-SOC-034 | API pricing awareness | done | social/pricing TestCostAndOverrides; publishing TestXCallsAreRecordedWithTheirPrice |
| FR-SOC-035 | App review status tracking | missing | — |
| FR-SOC-036 | Bring-your-own platform app credentials per workspace | missing | providers.FromEnv reads environment only |

### Composer

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-CMP-001 | Select multiple social accounts | done | composer/account-picker.tsx; posts TestPostDraftVersionsAndIsolation |
| FR-CMP-002 | Central caption | done | composer/caption-editor.tsx |
| FR-CMP-003 | Per-platform caption override | done | posts/compose TestRenderTargetOverridesHashtagsAndLink |
| FR-CMP-004 | Character counter per platform | done | compose TestCharacterCounting; web composer-counting.test.ts |
| FR-CMP-005 | Emoji picker | done | composer/emoji-picker.tsx |
| FR-CMP-006 | Hashtag manager | done | saved hashtag sets per brand (/brands/{id}/hashtag-sets), composer, AI writing, MCP get_brand |
| FR-CMP-007 | Mentions when supported | partly | typed as text; X and Mastodon link @handles themselves |
| FR-CMP-008 | URL preview | done | safehttp TestPreviewParsesOpenGraph; /link-preview |
| FR-CMP-009 | UTM builder | done | compose TestBuildLinkUTM; composer/link-section.tsx |
| FR-CMP-010 | Image upload | done | media TestDetectMIME, TestMediaUploadProcessDuplicateAndQuarantine |
| FR-CMP-011 | Video upload | partly | media/use-media-upload.ts (single signed PUT with progress) |
| FR-CMP-012 | Multiple images | done | composer/media-section.tsx |
| FR-CMP-013 | Carousel composer | done with stubs | compose TestCheckCapabilities; adapter carousel tests |
| FR-CMP-014 | Reels composer | done | composer content kind reel; scheduling Reels lead rule |
| FR-CMP-015 | Stories composer | done | composer content kind story |
| FR-CMP-016 | First comment field | done | compose first comment; publishing TestFirstCommentFailureKeepsPostPublished |
| FR-CMP-017 | Alt text | done | media alt_text; composer media-section |
| FR-CMP-018 | Auto save | done | web composer-session.test.ts |
| FR-CMP-019 | Drafts | done | (app)/drafts |
| FR-CMP-020 | Duplicate post | done | POST /posts/{id}/duplicate |
| FR-CMP-021 | Post version history | partly | post_versions, GET /posts/{id}/versions/{id} |
| FR-CMP-022 | Content templates | done | templates screen and use/save in the composer (components/templates) |
| FR-CMP-023 | Live preview | done | composer/preview-panel.tsx |
| FR-CMP-024 | Mobile preview | done | composer/preview-panel.tsx |
| FR-CMP-025 | Desktop preview | done | composer/preview-panel.tsx |
| FR-CMP-026 | AI caption generator in composer | done with stubs | composer/writing-help.tsx; web ai.test.ts |
| FR-CMP-027 | Publish now | done | posts publish-now; publishing TestScenario09PartialSuccess |
| FR-CMP-028 | Schedule post | done | posts schedule; web composer-schedule.test.ts |
| FR-CMP-029 | Add to queue | done | publishing ModeQueue; schedule-dialog.tsx |
| FR-CMP-030 | Add to next available slot | done | publishing ModeNextSlot; scheduling TestNextAvailableSlot* |
| FR-CMP-031 | Save draft action | done | composer save draft |
| FR-CMP-032 | Submit for approval | done | approval submit; posts TestApprovalReapprovalAfterEdit |
| FR-CMP-033 | Recurring post | missing | schema columns only (post_schedules.recurrence_rule) |
| FR-CMP-034 | Schedule multiple dates | missing | — |
| FR-CMP-035 | Pre-schedule validation against platform limits | done | posts TestCapabilityValidationBlocksSubmit |

### Calendar

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-CAL-001 | Monthly view | done | calendar-view.tsx dayGridMonth |
| FR-CAL-002 | Weekly view | done | calendar-view.tsx timeGridWeek |
| FR-CAL-003 | Daily view | done | calendar-view.tsx timeGridDay |
| FR-CAL-004 | List view | done | calendar listWeek; post-list-view.tsx |
| FR-CAL-005 | Queue view | done | queue-view.tsx; GET /queue |
| FR-CAL-006 | Drag and drop | done | calendar eventDrop; schedule-dialog.tsx as the non-drag way |
| FR-CAL-007 | Reschedule with rule check | done | publishing RescheduleTargets; mcpserver TestScheduleConfirmationNearPublish |
| FR-CAL-008 | Duplicate from calendar | done | post-detail-sheet.tsx duplicate |
| FR-CAL-009 | Bulk schedule | partly | POST /posts/bulk/schedule (posts TestBulkScheduleAndCancelArticle), queue or next slot, up to 100 posts |
| FR-CAL-010 | Bulk cancel | partly | POST /posts/bulk/cancel (posts TestBulkScheduleAndCancelArticle) |
| FR-CAL-011 | Filter by brand | done | app brand-filter.tsx |
| FR-CAL-012 | Filter by platform | done | calendar-view.tsx platform filter |
| FR-CAL-013 | Filter by status | done | calendar-view.tsx status filter |
| FR-CAL-014 | Filter by campaign | done | calendar-view.tsx campaign filter |
| FR-CAL-015 | Color coding | partly | brand colour and status badge (event-content.tsx) |
| FR-CAL-016 | Calendar search | done | calendar-view.tsx search |
| FR-CAL-017 | Local time display with IANA timezones | done | web datetime.test.ts; scheduling TestResolveLocal |
| FR-CAL-018 | Store timestamps in UTC | done | db/migrations use timestamptz; API RFC 3339 |

### Scheduling

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-SCH-001 | Custom posting schedule (posting slots) | done | posting-slots API and publishing schedule on the brand page; httpapi TestSlotsDriveTheNextFreeTime |
| FR-SCH-002 | Best time to post | done | analytics TestBestTimes; GET /analytics/best-times |
| FR-SCH-003 | Auto scheduling | partly | next free slot with rules (scheduling TestNextAvailableSlotWithExistingTargets) |
| FR-SCH-004 | Minimum post interval | done | scheduling TestEvaluateRules |
| FR-SCH-005 | Daily post limit | done | scheduling TestEvaluateRules |
| FR-SCH-006 | Blackout periods | done | blackout periods on the brand page; scheduling/httpapi, TestBlackoutJSON |
| FR-SCH-007 | Holiday settings | done | holidays on the brand page; scheduling/httpapi |
| FR-SCH-008 | Priority queue | partly | publishing_jobs.priority |
| FR-SCH-009 | Recurring schedule | missing | schema columns only |
| FR-SCH-010 | Campaign schedule | missing | campaigns have dates only |
| FR-SCH-011 | Deadline-based schedule | done | tcas TestPlanOffsets; automation TestReminderBeforeDeadline |
| FR-SCH-012 | Queue shuffle | missing | — |
| FR-SCH-013 | Pause queue | done | publishing TestQueuePauseAndResume |
| FR-SCH-014 | Resume queue | partly | queue/resume takes overdue = spread, publish_now or draft (posts TestResumeChoices); more than 24 h late waits for a person (publishing TestAPostMoreThanADayLateWaitsForAPerson) |
| FR-SCH-015 | Emergency stop | done | queue_pauses.is_emergency; queue-dialogs.tsx |
| FR-SCH-016 | Per-brand and per-account rule settings | done | brand rules and per-account limits, API and web |
| FR-SCH-017 | Default: 2 hours between posts per account | done | workspace DefaultPublishingRules (120 minutes) |
| FR-SCH-018 | Default: Reels scheduled 45 minutes ahead | done | DefaultPublishingRules (45 minutes) |
| FR-SCH-019 | Duplicate post check | done | scheduling TestValidateDuplicateAndPause |
| FR-SCH-020 | Content expiry check | done | publishing TestScenario11ContentExpiredWhileQueued |
| FR-SCH-021 | Never publish expired admission news | done | publishing TestStrictExpiryHoldsWhateverTheBrandRuleSays |
| FR-SCH-022 | Pause a specific social account/platform | done | scheduling TestMatchPause; queue pause by account |
| FR-SCH-023 | Pause Reels only | done | queue pause by content kind (reel) |
| FR-SCH-024 | Pause posters only | done | queue pause by content kind (poster) |
| FR-SCH-025 | Cancel all posts of one article | partly | GET articles/{id}/scheduled-posts, POST cancel-posts, MCP cancel_article_posts |
| FR-SCH-026 | Re-validate pending posts when the source announcement changes | done | integrations TestArticleChangeSendsPostsBackToReview; tcas TestDeadlineChangeAndCancellation |

### Publishing

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-PUB-001 | Persistent queue with PostgreSQL as source of truth | done | publishing TestScenario02RedisLossRecovery |
| FR-PUB-002 | Distributed locks | done | scheduler TestAdvisoryLockGivesMutualExclusion; publishing TestScenario13ConcurrentDispatchers |
| FR-PUB-003 | Idempotency keys (API and provider level) | done | server TestIdempotencyKey, TestIdempotencyConcurrent; publishing provider keys |
| FR-PUB-004 | Transactional outbox | done | outbox TestRelaySurvivesRedisOutage |
| FR-PUB-005 | Retry with exponential backoff and jitter | done | publishing TestBackoffFullJitter; outbox TestBackoffGrowsAndIsBounded |
| FR-PUB-006 | Dead letter queue | done | publishing TestDeadLetterAfterMaxAttempts; outbox TestFailedEventGoesDeadAfterMaxRetries |
| FR-PUB-007 | Provider rate limit handling | done | publishing TestScenario05RateLimitRetryAfter |
| FR-PUB-008 | Token refresh before publish | done | publishing TestScenario03TokenExpiredRefresh |
| FR-PUB-009 | Timeout handling and UNKNOWN status | done | publishing TestScenario04ProviderTimeoutUnknownReconcile |
| FR-PUB-010 | Per-target status and partial success | done | publishing TestAggregateStatus, TestScenario09PartialSuccess |
| FR-PUB-011 | Retry only failed targets | done | posts retry-failed; publishing TestScenario09PartialSuccess |
| FR-PUB-012 | Job recovery after Redis/worker restart and downtime | done | publishing TestScenario01WorkerCrashMidPublish, TestScenario15DowntimeCatchUp |
| FR-PUB-013 | Worker and scheduler health checks | done | cmd/worker and cmd/scheduler /healthz /readyz /metrics |
| FR-PUB-014 | Publishing history | done | publishing_attempts; post-detail-sheet.tsx |
| FR-PUB-015 | Manual retry | done | publishing TestHumanRetryRepeatsALostRequestExactlyOnce |
| FR-PUB-016 | Reconciliation with provider | done | publishing TestALateListMissIsNotProofOfAbsence |
| FR-PUB-017 | No exactly-once guarantee | done | docs and UI make no exactly-once claim; resend rules in publishing/api.go |
| FR-PUB-018 | Post status DRAFT | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-019 | Post status PENDING_REVIEW | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-020 | Post status APPROVED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-021 | Post status REJECTED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-022 | Post status SCHEDULED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-023 | Post status QUEUED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-024 | Post status PROCESSING | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-025 | Post status PUBLISHED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-026 | Post status PARTIALLY_PUBLISHED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-027 | Post status FAILED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-028 | Post status UNKNOWN | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-029 | Post status CANCELLED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-030 | Post status EXPIRED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |
| FR-PUB-031 | Post status PAUSED | done | publishing TestAggregateStatus and scenario tests; web status-badge.tsx |

### Media

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-MED-001 | AWS S3 storage | done with stubs | storage TestS3DriverAgainstSigV4Fake (TestLiveS3 is opt-in) |
| FR-MED-002 | S3-compatible storage | done with stubs | storage S3 driver with endpoint/path style |
| FR-MED-003 | Cloudflare R2 | done with stubs | storage driver "r2" (same S3 client) |
| FR-MED-004 | Local storage for development | done | storage TestLocalSignedURLs; config TestLoadRejectsInsecureProduction |
| FR-MED-005 | Folder management | done | media TestMediaFolders |
| FR-MED-006 | Media tags | done | media tags filter |
| FR-MED-007 | Media search | done | GET /media q, tag, kind, folder; media-library.tsx |
| FR-MED-008 | Image preview | done | media variants; media-detail-dialog.tsx |
| FR-MED-009 | Video preview | done | media-detail-dialog.tsx video player |
| FR-MED-010 | Thumbnail generation | done | media TestCoverAndThumbnailSizes, TestFFmpegConversions |
| FR-MED-011 | Image compression | partly | JPEG variants at quality 85 |
| FR-MED-012 | Image resize & crop | partly | media/process.go preset cover crops |
| FR-MED-013 | Video transcoding | done | media TestFFmpegConversions, TestConversionReplacesTheFileOnce |
| FR-MED-014 | FFmpeg-based processing | done | media TestPlanFor, TestFFmpegProcessorWhenInstalled |
| FR-MED-015 | Media duplicate detection | partly | SHA-256 duplicate_of (media TestMediaUploadProcessDuplicateAndQuarantine) |
| FR-MED-016 | Media metadata | done | media/clean.go: EXIF, GPS, XMP and comments removed at upload; video location boxes and data tracks blanked; TestCleanJPEG, TestCleanMP4DropsDataTracks, TestUploadedPhotoLosesItsLocation |
| FR-MED-017 | Media usage history | done | GET /media/{id}/usage |
| FR-MED-018 | Brand-specific media library | done | media TestMediaTenantAndBrandIsolation |
| FR-MED-019 | Preset size 1080×1350 | done | media.Presets 1080x1350 |
| FR-MED-020 | Preset size 1080×1080 | done | media.Presets 1080x1080 |
| FR-MED-021 | Preset size 1080×1920 | done | media.Presets 1080x1920 |
| FR-MED-022 | Preset size 1600×900 | done | media.Presets 1600x900 |
| FR-MED-023 | Custom resolution | missing | — |
| FR-MED-024 | Existing bucket layout | done | storage TestKeyLayout |
| FR-MED-025 | Signed URLs | done | storage signed URLs; media TestMediaSignedURLExpiry |
| FR-MED-026 | Signed URL lifetime sufficient for provider fetch | done | MEDIA_URL_TTL; publishing MediaURLTTL |
| FR-MED-027 | Media upload security (type & size limits) | done | media TestDetectMIME, size limits |

### Approval

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-APR-001 | Manual approval | done | posts TestApprovalReapprovalAfterEdit |
| FR-APR-002 | Automatic approval | done | posts TestAutomaticAndRiskBasedApproval |
| FR-APR-003 | Multi-level approval | done | posts TestMultiLevelApprovalDifferentPeople |
| FR-APR-004 | Risk-based approval | done | posts TestAutomaticAndRiskBasedApproval |
| FR-APR-005 | Approval policy by brand | done | brand approval_policy; approvers are members with posts.approve on the brand |
| FR-APR-006 | Approval rules by platform | partly | risk rules in approval/approval.go |
| FR-APR-007 | Approval via ChatGPT (MCP) | done with stubs | mcpserver approve_post; TestAIApprovalRule |
| FR-APR-008 | Approval history | done | approval_history; review-sheet.tsx |
| FR-APR-009 | Approval comments | done | POST /posts/{id}/comments; review-sheet.tsx |
| FR-APR-010 | Request changes | done | POST request-changes |
| FR-APR-011 | Reject | done | POST reject |
| FR-APR-012 | Revoke approval | done | POST revoke; publishing TestWithdrawnApprovalStopsTheRetryOfAnAutomaticBrand |
| FR-APR-013 | Approval bound to content version | done | publishing TestApprovalRequired (version and content hash) |
| FR-APR-014 | Re-approval after material change | done | posts TestApprovalReapprovalAfterEdit |
| FR-APR-015 | AI agent cannot approve its own work by default | done | posts TestAIAgentCannotApprove |

### Analytics

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-ANL-001 | Metric: Total Posts | done | analytics TestPeriodNumbersAndNA |
| FR-ANL-002 | Metric: Reach | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-003 | Metric: Impressions | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-004 | Metric: Engagement | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-005 | Metric: Engagement Rate | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-006 | Metric: Likes | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-007 | Metric: Comments | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-008 | Metric: Shares | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-009 | Metric: Saves | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-010 | Metric: Link Clicks | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-011 | Metric: Video Views | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-012 | Metric: Watch Time | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-013 | Metric: Followers | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-014 | Metric: Follower Growth | done with stubs | analytics TestPostMetricsFromDocumentedShapes, TestAccountMetrics |
| FR-ANL-015 | Report: Best Performing Posts | done | GET /analytics/top-posts; panels.tsx |
| FR-ANL-016 | Report: Best Posting Time | done | analytics TestBestTimes |
| FR-ANL-017 | Report: Platform Comparison | done | GET /analytics/compare?by=platform |
| FR-ANL-018 | Report: Brand Comparison | done | GET /analytics/compare?by=brand; TestRoutesRespectBrands |
| FR-ANL-019 | Report: Campaign Performance | done | GET /analytics/compare?by=campaign |
| FR-ANL-020 | Report: Content Performance | missing | compare supports platform, brand, campaign, account |
| FR-ANL-021 | Report: API Usage | done | api_usage; GET /analytics/usage |
| FR-ANL-022 | Report: API Cost | done | analytics usage costs; social/pricing |
| FR-ANL-023 | Date range presets | partly | analytics-view.tsx from/to dates |
| FR-ANL-024 | Export CSV, Excel, PDF | done | analytics TestExports, TestExportLanguages, TestPDFSample |
| FR-ANL-025 | No simulated numbers in production; N/A for unavailable data | done | analytics TestPeriodNumbersAndNA |

### AI

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-AI-001 | Pluggable AI provider interface | partly | ai/provider.go: openai, anthropic, gemini, openai_compatible (ai TestProvidersAndCost, stub) |
| FR-AI-002 | AI: Generate Caption | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-003 | AI: Rewrite Caption | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-004 | AI: Shorten Caption | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-005 | AI: Expand Caption | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-006 | AI: Generate Hashtags | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-007 | AI: Generate CTA | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-008 | AI: Generate First Comment | done with stubs | ai tasks in ai/prompt.go; service_test.go |
| FR-AI-009 | AI: Generate Image Prompt | done with stubs | ai task image_prompt |
| FR-AI-010 | AI: Generate Poster | missing | — |
| FR-AI-011 | AI: Generate Reel Script | done with stubs | ai task reel_script |
| FR-AI-012 | AI: Generate Content Calendar | done with stubs | ai task content_calendar |
| FR-AI-013 | AI: Repurpose Article | done with stubs | ai task repurpose |
| FR-AI-014 | AI: Analyze Content Performance | missing | — |
| FR-AI-015 | AI: Suggest Posting Time | missing | — |
| FR-AI-016 | AI: Detect Duplicate Content | missing | — |
| FR-AI-017 | AI: Detect Expired Content | missing | — |
| FR-AI-018 | AI: Brand Voice Customization | partly | brand prompt, tone, audience, guidelines in ai/prompt.go |
| FR-AI-019 | AI: AI Cost Tracking | done | ai TestBudgetAndUnknownPrice; ai_usage |
| FR-AI-020 | Brand AI setting: System Prompt | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-021 | Brand AI setting: Tone of Voice | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-022 | Brand AI setting: Target Audience | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-023 | Brand AI setting: Forbidden Words | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-024 | Brand AI setting: Hashtag Rules | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-025 | Brand AI setting: CTA Rules | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-026 | Brand AI setting: Logo Rules | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-027 | Brand AI setting: Content Guidelines | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-028 | Brand AI setting: AI Model | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-029 | Brand AI setting: Monthly AI Budget | done | workspace/brands.go ai_settings; ai/factcheck.go CheckForbidden; ai/service.go budget |
| FR-AI-030 | No fabricated facts (grounding & verification) | done | ai TestCheckFacts, TestSourceTextCannotLeaveItsBlock; automation TestAITextCountsAsAIAndUnsupportedFactsAreNotSubmitted |

### CMS integration

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-CMS-001 | CMS source: Ghost Admin API | done with stubs | integrations TestGhostWebhookFetchesFromCMS, TestVerifyGhost |
| FR-CMS-002 | CMS source: WordPress REST API | done with stubs | integrations/cms.go wp-json fetch |
| FR-CMS-003 | CMS source: Custom CMS API | partly | signed generic webhook (TestVerifyGeneric) |
| FR-CMS-004 | CMS source: RSS Feed | done | integrations TestRSSPollAndURLImport |
| FR-CMS-005 | CMS source: Webhook | done | integrations TestWebhookIntakeAndReplay |
| FR-CMS-006 | CMS source: Google Sheets | partly | integrations TestSheetPreviewThenOnlyNewRows (stub) |
| FR-CMS-007 | CMS source: Manual URL Import | done | integrations TestRSSPollAndURLImport, TestImportByAIClientHoldsTheAnnouncement |
| FR-CMS-008 | CMS flow 1: receive the event | done | integrations TestWebhookIntakeAndReplay |
| FR-CMS-009 | CMS flow 2: resolve the brand | done | integration belongs to a brand; TestBrandAndPermissionIsolation |
| FR-CMS-010 | CMS flow 3: fetch article details | done with stubs | TestGhostWebhookFetchesFromCMS |
| FR-CMS-011 | CMS flow 4: detect duplicates | done | TestWebhookIntakeAndReplay, article keys |
| FR-CMS-012 | CMS flow 5: check expiry | done | article expires_at; publishing TestScenario11ContentExpiredWhileQueued |
| FR-CMS-013 | CMS flow 6: captions per platform | done | automation create_draft template / generate_caption (TestArticleToDraftOnceAndScheduleAfterApproval) |
| FR-CMS-014 | CMS flow 7: create or choose media | done | a create_draft action with attach_picture (off by default) imports the article picture and attaches it; automation TestArticlePictureIsAttachedToTheDraft |
| FR-CMS-015 | CMS flow 8: create a draft | done | TestArticleToDraftOnceAndScheduleAfterApproval |
| FR-CMS-016 | CMS flow 9: submit for approval | done | TestArticleToDraftOnceAndScheduleAfterApproval |
| FR-CMS-017 | CMS flow 10: choose a time | done | automation schedule_post next slot |
| FR-CMS-018 | CMS flow 11: create the scheduled post | done | TestArticleToDraftOnceAndScheduleAfterApproval |
| FR-CMS-019 | CMS flow 12: publish on time | done | publishing engine |
| FR-CMS-020 | CMS flow 13: record post id and URL | done | post_targets external id/url |
| FR-CMS-021 | CMS flow 14: write status back to the CMS | missing | — |
| FR-CMS-022 | CMS flow 15: collect analytics | done | analytics collector (TestCollectCadenceAndFailures) |
| FR-CMS-023 | Handle article update | done | integrations TestArticleChangeSendsPostsBackToReview |
| FR-CMS-024 | Handle article unpublish | done | integrations removeArticle; TestArticleChangeSendsPostsBackToReview |

### TCAS

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-TCAS-001 | TCAS admission record data model | done | db/migrations/00005 tcas_programs, tcas_deadlines |
| FR-TCAS-002 | TCAS data sync (import) with change detection | partly | tcas TestImportValidationCSVAndPermissions, TestVerifyPlanResyncAndReview |
| FR-TCAS-003 | Verification gate before planning | done | tcas TestVerifyPlanResyncAndReview |
| FR-TCAS-004 | Reminder on article publication | done | tcas TestPlanOffsets |
| FR-TCAS-005 | Reminder 3 days before applications open | done | tcas TestPlanOffsets |
| FR-TCAS-006 | Reminder on the opening day | done | tcas TestPlanOffsets |
| FR-TCAS-007 | Reminder 7 days before closing | done | tcas TestPlanOffsets |
| FR-TCAS-008 | Reminder 3 days before closing | done | tcas TestPlanOffsets |
| FR-TCAS-009 | Reminder 1 day before closing | done | tcas TestPlanOffsets |
| FR-TCAS-010 | Reminder on the last day | done | tcas TestPlanOffsets |
| FR-TCAS-011 | Create only future reminders | done | tcas TestPossibleOnlyFutureAndBeforeDeadline |
| FR-TCAS-012 | No duplicate reminders on re-sync | done | tcas TestVerifyPlanResyncAndReview |
| FR-TCAS-013 | Unknown closing time goes to review | done | tcas TestPlanUnknownAndEarlyClosingTime |
| FR-TCAS-014 | Deadline change: pause related queue and recalculate | done | tcas TestDeadlineChangeAndCancellation |
| FR-TCAS-015 | Cancelled announcement: cancel related posts immediately | done | tcas TestDeadlineChangeAndCancellation |
| FR-TCAS-016 | Reminder content grounded in verified TCAS data | done | tcas templates from verified fields; TestVerifyPlanResyncAndReview |

### MCP server

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-MCP-001 | Streamable HTTP transport (dual-era) | done | mcpserver TestHTTPGate |
| FR-MCP-002 | Support ChatGPT, Claude and other MCP agents | done with stubs | oauthserver CIMD/DCR tests; no real ChatGPT or Claude session |
| FR-MCP-003 | MCP tool list_workspaces | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-004 | MCP tool list_brands | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-005 | MCP tool get_brand | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-006 | MCP tool list_social_accounts | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-007 | MCP tool get_account_status | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-008 | MCP tool list_posts | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-009 | MCP tool get_post | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-010 | MCP tool create_draft | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-011 | MCP tool update_draft | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-012 | MCP tool duplicate_post | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-013 | MCP tool preview_post | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-014 | MCP tool schedule_post | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-015 | MCP tool reschedule_post | done | mcpserver tools_*.go; TestToolsList, TestReadAndDraftFlow |
| FR-MCP-016 | MCP tool cancel_post | done | mcpserver cancel_post and cancel_article_posts (preview with dry_run) |
| FR-MCP-017 | MCP tool publish_post | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-018 | MCP tool retry_failed_post | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-019 | MCP tool get_calendar | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-020 | MCP tool get_queue | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-021 | MCP tool get_available_slots | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-022 | MCP tool get_next_available_slot | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-023 | MCP tool pause_queue | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-024 | MCP tool resume_queue | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-025 | MCP tool list_media | done | mcpserver TestConfirmationAndPublish, TestSlotsAndMediaValidation |
| FR-MCP-026 | MCP tool upload_media | partly | mcpserver upload_media (signed upload URL) |
| FR-MCP-027 | MCP tool get_media | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-028 | MCP tool validate_media | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-029 | MCP tool list_pending_approvals | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-030 | MCP tool submit_for_approval | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-031 | MCP tool approve_post | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-032 | MCP tool reject_post | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-033 | MCP tool request_changes | done | mcpserver tools_posts/other; TestSlotsAndMediaValidation, TestAIApprovalRule |
| FR-MCP-034 | MCP tool get_post_analytics | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-035 | MCP tool get_account_analytics | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-036 | MCP tool get_brand_analytics | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-037 | MCP tool get_top_posts | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-038 | MCP tool get_best_posting_times | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-039 | MCP tool get_performance_report | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-040 | MCP tool get_api_costs | done with stubs | mcpserver TestAnalyticsTools |
| FR-MCP-041 | MCP tool create_automation | done | mcpserver TestAutomationTools, TestImportArticle, TestGenerateSocialPosts |
| FR-MCP-042 | MCP tool list_automations | done | mcpserver TestAutomationTools, TestImportArticle, TestGenerateSocialPosts |
| FR-MCP-043 | MCP tool update_automation | done | mcpserver TestAutomationTools, TestImportArticle, TestGenerateSocialPosts |
| FR-MCP-044 | MCP tool pause_automation | done | mcpserver TestAutomationTools, TestImportArticle, TestGenerateSocialPosts |
| FR-MCP-045 | MCP tool import_article | done | mcpserver TestAutomationTools, TestImportArticle, TestGenerateSocialPosts |
| FR-MCP-046 | MCP tool generate_social_posts | done | mcpserver TestAutomationTools, TestImportArticle, TestGenerateSocialPosts |
| FR-MCP-047 | MCP delete tools (delete_post, delete_media) — proposed | left out | no delete tools registered |
| FR-MCP-048 | Tool input schemas | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-049 | Tool output schemas (structured content) | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-050 | Server-side validation of tool arguments | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-051 | MCP authentication (OAuth 2.1 resource server) | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-052 | MCP authorization = scope ∩ RBAC ∩ brand | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-053 | MCP brand isolation | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-054 | MCP error handling and step-up | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-055 | MCP audit logging | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-056 | MCP idempotency for mutating tools | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-057 | MCP dry run for important commands | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-058 | Six non-overlapping MCP scopes | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-059 | Tool annotations (readOnlyHint / destructiveHint / openWorldHint) | done | mcpserver TestIsolationAndIDs, TestChangeLimitsAndAudit, TestToolsList; docs/MCP_SPECIFICATION.md |
| FR-MCP-060 | Thai command: show today's scheduled posts | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |
| FR-MCP-061 | Thai command: create posts from an article for Facebook and Instagram | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |
| FR-MCP-062 | Thai command: schedule for tomorrow 09:00 | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |
| FR-MCP-063 | Thai command: find free times for 5 more posts | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |
| FR-MCP-064 | Thai command: pause all posts of a brand | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |
| FR-MCP-065 | Thai command: summarise 7 days of engagement | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |
| FR-MCP-066 | Thai command: create a reminder 3 days before closing | done with stubs | tools exist and are tested; the Thai commands were never run with a real model |

### Automation

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-AUTO-001 | Automation builder (trigger / condition / action) | done | automation/rule-form.tsx; web automation.test.ts |
| FR-AUTO-002 | Trigger: Article Published | done | automation TestArticleToDraftOnceAndScheduleAfterApproval |
| FR-AUTO-003 | Trigger: Article Updated | done | automation TestAIRuleTextEditorAndChangedArticle |
| FR-AUTO-004 | Trigger: Article Unpublished | done | automation TestCancelAndSignedWebhook |
| FR-AUTO-005 | Trigger: Webhook Received | done | automation TestInboundWebhookTrigger |
| FR-AUTO-006 | Trigger: Scheduled Time | done | automation TestDue |
| FR-AUTO-007 | Trigger: Deadline Approaching | done | automation TestReminderBeforeDeadline |
| FR-AUTO-008 | Trigger: Post Published | done | automation triggers post_published |
| FR-AUTO-009 | Trigger: Post Failed | done | automation triggers post_failed |
| FR-AUTO-010 | Trigger: Token Expiring | done | automation trigger token_expiring |
| FR-AUTO-011 | Trigger: Engagement Threshold | done | automation TestEngagementThreshold |
| FR-AUTO-012 | Condition: Brand | done | automation TestConditions; automation/rules.go |
| FR-AUTO-013 | Condition: Platform | done | automation TestConditions; automation/rules.go |
| FR-AUTO-014 | Condition: Category | done | automation TestConditions; automation/rules.go |
| FR-AUTO-015 | Condition: Tag | done | automation TestConditions; automation/rules.go |
| FR-AUTO-016 | Condition: Keyword | done | automation TestConditions; automation/rules.go |
| FR-AUTO-017 | Condition: Date | done | automation TestConditions; automation/rules.go |
| FR-AUTO-018 | Condition: Time | done | automation TestConditions; automation/rules.go |
| FR-AUTO-019 | Condition: Approval Status | done | automation TestConditions; automation/rules.go |
| FR-AUTO-020 | Condition: Content Status | done | automation TestConditions; automation/rules.go |
| FR-AUTO-021 | Condition: Media Availability | done | automation TestConditions; automation/rules.go |
| FR-AUTO-022 | Condition: Verification Status | partly | automation/rules.go (no verification_status field) |
| FR-AUTO-023 | Condition: Budget Remaining | done | automation rules budget_remaining |
| FR-AUTO-024 | Action: Create Draft | done | automation create_draft / AI caption; TestAITextCountsAsAIAndUnsupportedFactsAreNotSubmitted |
| FR-AUTO-025 | Action: Generate Caption | done | automation create_draft / AI caption; TestAITextCountsAsAIAndUnsupportedFactsAreNotSubmitted |
| FR-AUTO-026 | Action: Generate Media | missing | — |
| FR-AUTO-027 | Action: Schedule Post | done | automation actions: TestUpdatePostNeedsNewApproval, TestCancelAndSignedWebhook, TestReminderBeforeDeadline |
| FR-AUTO-028 | Action: Request Approval | done | automation actions: TestUpdatePostNeedsNewApproval, TestCancelAndSignedWebhook, TestReminderBeforeDeadline |
| FR-AUTO-029 | Action: Send Notification | done | automation actions: TestUpdatePostNeedsNewApproval, TestCancelAndSignedWebhook, TestReminderBeforeDeadline |
| FR-AUTO-030 | Action: Cancel Post | done | automation actions: TestUpdatePostNeedsNewApproval, TestCancelAndSignedWebhook, TestReminderBeforeDeadline |
| FR-AUTO-031 | Action: Update Post | done | automation actions: TestUpdatePostNeedsNewApproval, TestCancelAndSignedWebhook, TestReminderBeforeDeadline |
| FR-AUTO-032 | Action: Create Reminder | done | automation actions: TestUpdatePostNeedsNewApproval, TestCancelAndSignedWebhook, TestReminderBeforeDeadline |
| FR-AUTO-033 | Action: Update Google Sheets | missing | — |
| FR-AUTO-034 | Action: Call Webhook | done | automation TestCancelAndSignedWebhook; events tests |
| FR-AUTO-035 | Automation execution history | done | automation_runs; run-dialogs.tsx |
| FR-AUTO-036 | Infinite loop prevention | done | automation TestPauseRateLimitLoopAndDryRun |
| FR-AUTO-037 | Duplicate execution prevention | done | automation TestArticleToDraftOnceAndScheduleAfterApproval |

### Notifications

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-NOTI-001 | Notification center and channels | partly | notification-bell.tsx; notify |
| FR-NOTI-002 | Pending approval notifications | done | notify approval notifications |
| FR-NOTI-003 | Failed / UNKNOWN publishing alerts | done | publishing TestPartialPublishNotificationKeepsItsCode |
| FR-NOTI-004 | Token expiring and account health alerts | done | publishing TestExpiryWarningsOncePerDateAndLeadTime, TestRejectedBackgroundRefreshFlagsTheAccount |
| FR-NOTI-005 | Operational alerts (emergency stop, queue paused, source changed, budget) | done | source changed, AI budget at 80% and 100%, automation failures, emergency stop, long pause (disk nearly full is a Prometheus rule of the optional monitoring stack); posts TestQueueAlerts, ai TestBudgetWarningAt80Percent |
| FR-NOTI-006 | Notification preferences | missing | — |
| FR-NOTI-007 | Daily digest | missing | — |

### Interface

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-UI-001 | Responsive, accessible, themed Thai-first UI | done | web i18n tests; theme in app shell |
| FR-UI-002 | Dashboard widgets | done | dashboard publishing-widgets.tsx, insight-widgets.tsx |
| FR-UI-003 | Loading, empty, error and success states | done | components/common/states.tsx |
| FR-UI-004 | Main navigation (20 items) | done | web/lib/navigation.ts (20 entries) |
| FR-UI-005 | Brand colors as design tokens | done | design tokens in app CSS |

### Settings

| Id | Requirement | State | Evidence |
|---|---|---|---|
| FR-SET-001 | User profile settings | done | server TestProfileAndWorkspaceSettings |
| FR-SET-002 | Workspace settings | done | server TestProfileAndWorkspaceSettings |
| FR-SET-003 | Integration and platform app settings | partly | integrations screens |
| FR-SET-004 | Feature flags and plan (SaaS-ready) | partly | plans feature switches (server TestPlanLimits) |
| FR-SET-005 | Instance system settings | missing | system_settings table and queries unused |

## Master prompt, sections 5 to 16

Sections 6 to 11 repeat the functional requirements, so they are listed per subsection with the ids that are not done; every other bullet of them is covered by a done row above.

| Section | Point | State | Evidence or gap |
|---|---|---|---|
| 5 | Modular monolith; API, worker, scheduler separate; MCP server | done | cmd/api, cmd/worker, cmd/scheduler, cmd/mcp-server |
| 5 | Repository layout with /apps, /internal, /infrastructure, /docs | done | repository tree |
| 5 | /packages (ui, sdk, types, config) | left out | one web app and one Go module; no shared packages needed |
| 5 | Room to split into services later | done | module boundaries in internal/, outbox between them |
| 6.1 | Authentication, roles, custom roles | partly | FR-AUTH: all done except the instance page of AUTH-015 |
| 6.2 | Workspaces, brands, settings, isolation | partly | FR-WS: brand kit (WS-009) is tags only |
| 6.3 | Platform adapters and capability matrix | partly | FR-SOC-012, 031, 032, 033, 035, 036 |
| 6.4 | Post composer | partly | FR-CMP-007, 011, 021, 033, 034 |
| 6.5 | Content calendar | partly | FR-CAL-009, 010, 015 |
| 6.6 | Smart scheduling | partly | FR-SCH-003, 008-010, 012, 014, 025 |
| 6.7 | Publishing engine | done | FR-PUB-001 to 031 |
| 6.8 | Media library | partly | FR-MED-011, 012, 015, 023 |
| 6.9 | Approval workflow | partly | FR-APR-006 |
| 6.10 | Analytics | partly | FR-ANL-020, 023; platform numbers only tested with stubs |
| 7 | AI content management | partly | FR-AI-001, 010, 014-018 |
| 8 | CMS integration | partly | FR-CMS-003, 006, 021 |
| 9 | TCAS automation | partly | FR-TCAS-002 |
| 10 | MCP server, tools, Thai commands | partly | FR-MCP-026; commands never run with a real model |
| 11 | Automation rule engine | partly | FR-AUTO-022, 026, 033 |
| 12 | Modern responsive accessible UI, light and dark | done | apps/web; web-e2e.js smoke script. Accessibility was not audited here |
| 12 | Thai support, brand colours | done | web/i18n; design tokens |
| 12 | 20 navigation entries | done | web/lib/navigation.ts |
| 12 | Dashboard widgets | done | components/dashboard |
| 12 | Loading, empty, error and success states | done | components/common/states.tsx |
| 13 | All listed tables | done | db/migrations; system_settings exists but is unused |
| 13 | UUIDs, keys, constraints, tenant isolation, timestamps, soft delete | done | db/migrations; platform/db TestMigrationsRoundTrip |
| 13 | Data retention policy | done | scheduler retention jobs, media purge, analytics cleanup |
| 13 | ER diagram in Mermaid with explanation | done | docs/DATABASE_SCHEMA.md |
| 14 | Tokens encrypted, no hard-coded credentials, no tokens in logs | done | platform/security, platform/rotate; logging TestRedactsSensitiveAttributes |
| 14 | HTTPS, secure cookies, CSRF, XSS, SQL injection | done | Caddyfile; TestCSRFAndOriginProtection; web csp.test.ts; sqlc |
| 14 | SSRF protection, rate limiting, webhook signatures | done | platform/safehttp, platform/ratelimit, webhook tests |
| 14 | File type and size limits, tenant isolation, least privilege, audit trail | done | media TestDetectMIME; server TestTenantIsolation; rbac; audit |
| 14 | Token rotation, backup and recovery | done | oauthserver rotation; scripts/ops/backup.sh, restore-drill.sh |
| 14 | Dependency scanning | done | .github/dependabot.yml; govulncheck in ci.yml |
| 14 | No production credentials and no real posting in tests | done | testdb loopback only; ALLOW_REAL_PUBLISHING off; stubs |
| 15 | Subscription plans, usage limits, quota, feature flags | done | internal/plans (off by default). No Free/Pro/Business/Agency names in code by design: the operator defines plans |
| 15 | Billing with Stripe | done with stubs | internal/billing |
| 15 | Customer API keys, public API | done | API keys; docs/API_POLICY.md, apidocs tests |
| 15 | Custom branding, white label, custom domain | missing | the section asks for readiness, not MVP features |
| 15 | Organization management above workspaces | missing | workspaces are the top level |
| 16 | Unit, integration, API contract, provider mock tests | done | go test ./...; TestOpenAPICoversEveryRoute |
| 16 | Queue recovery, concurrency, security, timezone, permission, tenant tests | done | publishing scenario tests, TestScenario13, server tests |
| 16 | End-to-end tests | partly | scripts/smoke/web-e2e.js, mcp.mjs, recovery.sh exist and are not run in CI |
| 16 | The 15 listed scenarios | done | publishing TestScenario01-15; 7: posts TestApprovalReapprovalAfterEdit; 12: integrations TestWebhookIntakeAndReplay; 14: posts TestAIAgentCannotApprove |
