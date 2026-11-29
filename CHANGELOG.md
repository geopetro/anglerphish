# Changelog

All notable changes to Anglerphish are documented here.

---

## [Unreleased]

### Added
- **Teams** - Every template, SMS template, landing page, sending profile, SMS profile, group, URL template, QR code, IMAP configuration, campaign, campaign set, draft, report, global variable and non-campaign stat belongs to a team. Members of a team share these items, and teams cannot see each other's.
  - **Switching teams** - Users who can see more than one team get a switcher next to the logo, labelled workspace. API calls pick the team with the `X-Team-Id` header, otherwise the team of the browser session, otherwise the user's first team. A team the user cannot access returns 403. A user who is in no team sees a page saying so.
  - **Roles** - Admins see everything in every team and need no membership. In each team a user is an Operator or a Builder.
  - **User Management** - A new **Teams** tab creates, renames and deletes teams and manages members with their roles. The user window assigns teams and roles, and new users start in the default team as an Operator. The default team can be renamed but not deleted, and a team that still has items cannot be deleted.
  - **Unique names** - New and renamed templates, SMS templates, landing pages, sending profiles, SMS profiles, groups and URL templates must have a name that is unique within the team. Duplicates return 409.
  - **Who created it** - Campaigns record **Created by** and **Launched by** (launching a draft records who launched it), shown on the campaign results page. When two items in a picker share a name, each shows who created it.
  - **Deleting people** - Deleting a user keeps everything they created, and removing a member from a team keeps their items in the team.
  - **Per-team settings** - Global variables and non-campaign stats are now kept per team.
  - **API** - New `/api/teams/` endpoints, team lists on `/api/users/`, `created_by` and `launched_by` on campaigns and `created_by` on items. See the API documentation.
- **Builder role** - A Builder prepares campaigns and saves drafts but cannot send anything. Creating, deleting, completing or resending campaigns, creating, deleting or completing campaign sets, launching drafts, test emails, test SMS, Direct Injection test sends and unlocking a locked group are refused with 403. Locking a group is allowed. Builders can view sending and SMS profiles and pick them in drafts, and the interface hides what a Builder cannot do.
- **MFA on generic campaigns** - On generic campaigns whose landing page has MFA enabled, every visitor can enter their own number and gets up to 3 codes per number. All codes sent through one link count against **Max MFA codes per link**, set in the New Campaign window (default 50, up to 10000), and the generic links table shows **MFA codes sent**.
- **Running campaign warning** - Editing a landing page, email template, SMS template, sending profile or SMS profile that a running campaign in the same team uses now shows "Used by N running campaign(s)" and warns that changes apply to them immediately.

### Changed
- **Items picked by id** - Campaigns, campaign sets, draft launches, test emails and test SMS now pick templates, pages, sending profiles and groups by id, so two items with the same name can no longer be mixed up. API scripts can still send a name: it is used when exactly one of the team's items has it, and refused when several do, instead of silently taking the first match.
- **Sending profiles are operator only** - Only Operators and admins can create, edit or delete sending profiles and SMS profiles, or regenerate Direct Injection certificates. Builders get a read-only View button.

### Fixed
- **Stored secrets stay on the server** - The API no longer returns SMTP, IMAP and SMS passwords or tokens. Their fields show empty in the forms, and leaving them empty keeps the stored value.
- **Launching with the mailer disabled** - Launching a campaign or campaign set on a server started with `--disable-mailer` no longer fails. The campaign is queued for the mailer instance, and test sends explain that sending is disabled on this server.
- **SSO usernames ignore case** - An SSO login for `Jane.Doe@example.com` now finds the user `jane.doe`. An exact match still wins, and when several users differ only by case the login is refused. The **Username mapping** tooltip now explains that the part before the @ drops the domain.
- **Clean shutdown** - Stopping the server with CTRL+C no longer logs `http: Server closed` as a fatal error and exits with status 1 before the other services have stopped.
- **Copying a campaign keeps its groups** - Copy now fills in the groups the campaign was created with. Campaigns created before this release have no stored groups, so their copies still start without groups.
- **Draft references** - A draft campaign set saved through the API with a template, page, profile or group given only by name now stores that item when the name is unique, and is refused when it is not or when the item belongs to another user. Before, such references were silently dropped at launch.
- **Draft ownership** - Editing or deleting a draft campaign set now checks that it belongs to you. Before, another user could overwrite or delete its campaigns by id.
- **Editing drafts** - Saving or deleting a draft campaign set now also removes its old group links, which could otherwise collide with a later save or show groups that were removed.
- **Landing page MFA codes** - A recipient link can no longer be used to send SMS to any number. A phone typed into the form is only used when the recipient has no stored phone and the page has a phone field, the first number used for a recipient stays locked to them, and each recipient gets at most 3 codes. After that, or when a send fails, the verification page still accepts the last code delivered. Every code sent shows on the timeline with its number. Saving a page with MFA now requires the SMS message to contain `{{.Code}}` and fit in 160 characters.
- **Tracked requests** - Only admins can view, export or clear tracked requests.
- **Shared landing page in campaign sets** - A campaign set created through the API with a shared landing page or sending profile given once for the whole set now applies it to every campaign. Before, it was ignored and the set failed with "No landing page specified". A shared page or profile given only by a name that several items share is now refused instead of ignored.

### Security
- **Go 1.26** - Builds and the Docker image now use Go 1.26.11, which fixes vulnerabilities in the Go standard library (HTTP/1 and HTTP/2 servers, TLS, HTML templates and URL parsing).
- **Dependency updates** - `golang.org/x/net` (HTML parsing used by Import Site, and HTTP/2), `gorilla/csrf`, `logrus`, `twilio-go`, `golang.org/x/crypto` and `golang.org/x/oauth2` are updated to fixed versions. `golang-jwt/jwt` v3, which has no fix, is no longer used.
- **Stricter CSRF origin check** - Admin form submissions must now come from the same scheme and host as the admin server, or from a host listed in `trusted_origins`. Plain HTTP and HTTPS behind a reverse proxy that sends `X-Forwarded-Proto` both keep working.

### Notes
- **Back up before upgrading** - On upgrade, everything moves into a team named **Default** and every non-admin user becomes an Operator in it. The default team can be renamed, and it stays the default whatever its name. Once teams are in use the upgrade cannot be undone, so back up the database first.
- **Existing data** - Names that were duplicated across different users are kept. Items that no existing user owned stay hidden. Global variables and non-campaign stats are merged into the Default team. When both users had the same variable, the value of the admin with the lowest id wins, then the lowest user id, and each dropped value is written to the log.
- **Reverse proxy and Go version** - If the admin panel is behind a reverse proxy, it must pass the original `Host` (or `X-Forwarded-Host`) and send `X-Forwarded-Proto: https` when it terminates TLS, otherwise admin logins fail with "origin invalid". Add any other hostname used to open the admin panel to `trusted_origins`. Building from source needs Go 1.21 or newer, which downloads Go 1.26.11 automatically. Docker images and release binaries need no Go install.
- **MFA on generic campaigns** - A generic MFA code sent before the upgrade cannot be verified after it, and each existing generic link starts with a fresh budget of 50.

---

## [1.6.0] - 2026-11-26

### Added
- **Direct Mail Injection (beta)** - New Sending Profile types, **Microsoft 365 (Direct Injection)** and **Google Workspace (Direct Injection)**, deliver campaign emails straight into mailboxes through the Microsoft Graph and Gmail APIs instead of SMTP.
  - **Sign-in options** - Microsoft uses a client secret or a certificate generated by Anglerphish. Google uses a service account key, or an operator service account set in **Sending Profiles > Service accounts**.
  - **Allowed domains, destination folder and Test connection** - Direct Injection profiles only deliver to their allowed domains, can target the Inbox, Junk / Spam or a custom folder, and can check the setup without sending anything.
- **Campaign set preview** - Viewing a campaign set shows each campaign the way a target sees it: the email or SMS, the landing page with its redirect, and any attachments, laid out as the path a target follows with the counts at each step.

### Changed
- **Creating a campaign set** - Three steps: Setup, Campaigns and Review & launch. Shared settings sit in cards and stay in place when switched to per campaign, each campaign's form is split into sections, and the review lists anything missing with a Fix button that jumps to it.
- **Campaign set overview** - Result cards for every outcome, plus each campaign in the set with the dashboard's stage dots.
- **Campaign set campaigns** - A clearer campaign list with search, and each campaign split into Overview and Preview tabs.
- **New Campaign form** - Section icons replace the numbers, and a Launch readiness bar replaces the checklist.
- **Email and SMS templates** - The email editor sits beside the details, with a live preview, an Insert variable menu and email import in the same window. The SMS editor previews the message as you type and counts messages the way carriers do.
- **Landing page form** - Redesigned to match the other forms. The editor sits in a card with HTML and Preview tabs and Import Site in its header, followed by a Submitted data card and an MFA simulation card with its settings in a grid.
- **Sending profile form** - Redesigned with interface type cards and grouped sections.
- **Groups** - A redesigned form for adding people, with a CSV drop zone, an import summary and a member count.
- **URL templates** - A regrouped list of presets for common lures, from Microsoft 365 and Google Workspace to e-signature, payroll and parcel delivery. Each preset uses a `[DOMAIN]` placeholder that a campaign cannot launch with, and picking one keeps the domain you already typed. Your own templates are kept.
- **Dashboard engagement overview** - One bar per stage, filled to its rate and showing the count out of everyone who could reach that stage. Stages are grouped as Delivery, Engagement, Interaction, High risk and Reporting, with a legend in both views. The donut cards are narrower, so more fit on a row.
- **Lagocephalus, Matrix and Crimson themes** - Box headers have their own tint and fields are a clearer shade, so forms are easier to scan.
- **Preview and URL template buttons** - Use the theme's primary colour.

### Removed
- **Dashboard summary tiles** - They repeated the engagement overview using a different total, so the same stage could show two different rates.

### Fixed
- **SMS campaign results** - The Sent, Clicked and Submitted charts are on one row again.
- **SMS template errors** - Save errors now show in the SMS template window. Before, they went to a hidden window.
- **Template variables** - Email, Phone, QR and the date and time variables now appear in the editors' autocomplete.
- **URL template picker** - Picking a URL template now updates the sample tracking link and the length indicator.
- **Campaign set window** - No longer closes when clicking outside it, so settings are not lost by accident.
- **Campaign set tooltips** - The help icons on each campaign's form show the tool's usual tooltip.
- **Light themes** - People risk badges and the campaign set result icons are easier to read.
- **Dashboard donuts** - No longer drawn inside a square box.
- **Reports tabs** - The active tab no longer runs into the panel below it, and the Report History title and refresh button line up.
- **Pages showing unstyled while loading** - Page stylesheets now load before the page is drawn, so layouts no longer jump into place.

### Notes
- Built-in URL template presets are replaced with the new list on upgrade. Custom templates are not changed.

---

## [1.5.1] - 2026-11-19

### Added
- **Docker images** - Every push to `master` publishes `ghcr.io/geopetro/anglerphish:latest`, and every release tag publishes a matching version, for example `:v1.5.1`.

### Fixed
- **Report generation works in Docker** - The image now includes Python and the report packages, and can create its reports folder. Before, reports were unavailable in Docker.
- **Docker image no longer includes the source code** - The image now holds only what Anglerphish needs to run, without the source code and git history.

### Notes
- The Docker image keeps its database inside the container. Mount a volume or set `DB_FILE_PATH` to keep your data when the container is replaced.

---

## [1.5.0] - 2026-11-15

### Added
- **Encryption settings** - Manage database encryption from **Settings > DB Encryption** instead of the command line: generate a key, turn encryption on or off, encrypt existing data, and unlock with a key. The key itself is never stored, so keep providing it through `ANGLERPHISH_ENCRYPTION_KEY`.
- **Locked mode** - If the encryption key is missing or wrong, Anglerphish now starts in a locked mode instead of refusing to start. Admins see a banner and can unlock from Settings. Until then, nothing that needs an encrypted password (sending, mailbox checks) will run.
- **SSO settings** - Set up admin single sign-on from **Settings > SSO**, with presets for Microsoft Entra ID, Keycloak and Okta and a button to test the connection. Changes apply without a restart.
- **Report Generation settings** - A new admin-only **Settings > Report Generation** tab sets the GeoLite2 database path, the online lookup, a time limit per report (default 30 minutes) and how long reports are kept (default 30 days). Changes apply without a restart. Reports older than the retention period are now deleted automatically, files included.
- **People page** - See everyone you've targeted across all your campaigns in one place. Each person gets a phish-prone % (how often they clicked, submitted data, opened an attachment, ran a macro or replied), a report rate and a High/Medium/Low risk level, with their full campaign history one click away. Filter by date, campaign set or group, and export to CSV.

### Changed
- **SSO is no longer read from `config.json`** - The `oidc` block and `GOPHISH_OIDC_CLIENT_SECRET` are ignored. If you use SSO, re-enter your settings in **Settings > SSO** after upgrading.
- **Encryption command-line flags removed** - `--generate-encryption-key`, `--migrate-encryption`, `--migrate-decryption`, `--encryption-status` and `--dry-run` are gone. Use **Settings > DB Encryption** instead.
- **Report IP lookups stay on your server by default** - Reports no longer send target IP addresses to an online geolocation service. Locations come from a local GeoLite2 database if you have one. Admins can turn the online lookup back on in **Settings > Report Generation**.
- **Reports count every action, the same way as the rest of the app** - Opening the attachment and running a macro now count as failures in reports, as they already did on the People page. Reports also show attachment opens, macro runs (with the data the macro sent back), captured MFA codes and delivery errors. The phish-prone %, report rate and high-risk count are calculated as on the People page, so the numbers match, and recipients who were never sent anything are no longer counted.
- **`POST /api/reports/campaign_set` now queues the report** - Like `POST /api/reports/queue`, it returns a job ID instead of the file. The undocumented `POST /api/reports/` is gone.
- **Report anonymisation covers more** - "Anonymize emails" now also hides names, positions, submitted form values and data sent back by macros. "Anonymize IPs" also masks IPv6 addresses, hides coordinates and shows locations at country level only.
- **Report timestamps are in UTC** - Times in Word and Excel reports now say "UTC", so times from different places line up.
- **Readable report file names** - Downloads are named after the campaign or campaign set and the date, for example `Anglerphish_Q3_Finance_2026-11-15.xlsx`.
- **Report generation needs Python 3.9 or newer** - The Python packages reports use are now pinned to tested versions, and unused ones were dropped. If Reports shows "Dependencies: Not Installed" after upgrading, click it and install them again.
- **"Reporting Settings" is now called "IMAP"** - The Settings tab for the mailboxes checked for reported phishing has a clearer name, so it isn't confused with the new Report Generation tab.

### Improved
- **Choosing campaigns for a report** - The campaign list on the Reports page is now searchable, with checkboxes, the selected campaigns shown as removable chips, **Select all** / **Clear**, and a **Completed only** filter.
- **Report history** - Shows how many reports failed, and the status boxes are now the same width.
- **Settings tabs** - Each tab now has an icon.

### Fixed
- A malformed `ANGLERPHISH_ENCRYPTION_KEY` no longer stops Anglerphish from starting.
- Fresh installs on MySQL no longer stop partway through setting up the database, which left Anglerphish unable to start. If an earlier MySQL install got stuck this way, upgrading lets the setup finish. No manual steps are needed.
- Sending a test SMS no longer fails on MySQL with an "Unknown column 'phone'" error.
- Campaign sets no longer count an SMS recipient who also has an email address as two people.
- Creating a sending profile with invalid details through the API now returns a 400 error instead of a 500.
- Reports now work for every user. Before, they failed for everyone except the first admin account.
- Reports with "Anonymize IPs" no longer show full IP addresses in the IP statistics section.
- Excel reports can no longer contain formulas taken from captured form data.
- Changing `storage_path` for reports no longer breaks downloads.
- Reports interrupted by a restart are generated again instead of staying "processing" forever, and a stuck report now fails after a timeout instead of blocking the queue.
- Report numbers are now consistent. Word and Excel give the same totals, people are no longer counted twice when their email differs only in case, SMS recipients count towards the phish-prone %, "% never reported" can no longer go negative, and time-to-click uses the first click.
- Someone who ran a macro or opened the attachment is no longer shown as "no action" in reports.
- Excel reports no longer list an "Email Sent" event dated 0001-01-01 for recipients who were never sent anything.
- Failed reports now show why they failed in the report history.

---

## [1.4.0] - 2026-10-17

### Added
- **Tracked Requests in the Monitor** - X-Tracked requests that cannot be matched to a campaign recipient are now stored in the database and listed on a new **Tracked Requests** tab in the Monitor (with source IP, method, path, query, and user agent), including **Export CSV** and per-row/clear-all delete. The "IMAP Monitor" page is renamed to **Monitor**; its URL and all API endpoints are unchanged.
- **Macro execution tracking** - A distinct "Macro Executed" event for attachments, populated when the macro requests `/track?m=1&rid=…`. Implies the attachment and email were opened, and is surfaced with a dedicated red donut on campaign results, the dashboard, and the campaign-set signals tile. Extra fields the macro sends (such as username or hostname) are stored with the event.
- **Attachment open tracking** - Optional per-template "Track attachment opens" setting that injects an invisible open-tracking beacon into supported attachments (HTML, and Word/Excel/PowerPoint via an external linked image), whose URL carries an `a=1` marker (`/track?a=1&rid=…`). An open is recorded as a distinct "Attachment Opened" event. Opening an attachment implies the email was opened. Note: like any remote-content beacon, Office Protected View and mail clients that block remote images will under-count opens.
- **Templated attachment filenames** - Attachment filenames now support the same template variables as the rest of a template (e.g. `invoice_{{.FirstName}}.docx` renders to `invoice_Jane.docx`), personalized per recipient. Rendered names are sanitized of characters that are invalid in filenames, and an invalid filename template is reported when the template is saved. This also unlocks per-recipient attribution for **macro-enabled binary Office files** (`.doc`/`.xls`): their macro code is compiled binary and can't have the recipient id templated into it the way a `.docm`'s XML parts can, but by putting `{{.RId}}` in the filename the macro can read its own filename and send the id back — which is what the new Macro Executed tracking relies on.
- **Randomize send order** - Optional per-campaign setting that shuffles the order recipients are scheduled in, instead of following the order targets appear in their groups. Disabled by default, so existing campaigns are unaffected. Applies to standalone campaigns and to campaigns created inside a campaign set. *(contributed by [@jona-schm-wd](https://github.com/jona-schm-wd))*
- **Embed images inline (CID)** - Optional per-template setting that embeds a template's images inline using Content-ID (`cid:`) references instead of remote links or `data:` URIs, which mail clients such as Outlook block or strip. Images may still be hidden when the recipient's client doesn't trust the sender, but no broken or "click to download" image placeholders are shown: the email simply looks as if the images were never there. Covers both remote `<img>` images (fetched at send time) and base64 `data:` images already in the HTML. Only the open-tracking pixel is deliberately left remote so open tracking keeps working; everything else is inlined, including same-domain images and assets served from Gophish's static endpoint.
- **Campaign set send order** - For sets with a shared send window ("Send Emails By"), a new **Send Order** setting chooses how the campaigns share it: *Sequential* (all of A, then B, then C) or *Interleaved* (A, B, C, A, B, C… in parallel, keeping an overlapping recipient's emails spaced apart). Defaults to Sequential.

### Improved
- **Dashboard redesign** - A summary KPI strip at the top, a switchable **Funnel ⇄ Donuts** view, and redesigned donut stat cards with an icon, accent colour, and ring.
- **Recent Campaigns list** - Per-stage results are now shown as a compact colour-coded **dot matrix** (filled when a stage has activity, hollow when not, with exact counts on hover) instead of a wall of numeric columns.
- **Sidebar** - Navigation items now have icons and are separated into logical sections with dividers.
- **New Campaign modal redesign** - A wider modal with the form in numbered sections (Message → Targets → Landing Page & Link → Schedule), with the rarely used link options (URL parameter, QR size, Basic Auth) folded into **Advanced link options**. Eye buttons next to the template and landing page dropdowns open the same previews as the Templates and Landing Pages pages. A live side panel shows a **Ready to launch?** checklist, a summary (targets, launch time, delivery), a sample tracking link, and a message preview with **Send Test Email**. Clicking Launch with required fields missing highlights them.

### Fixed
- Deleting a group now also removes its targets that no other group uses. Previously they stayed in the database, so re-importing an updated CSV after deleting a group silently reused the old target rows with stale names and details. *(contributed by [@jona-schm-wd](https://github.com/jona-schm-wd))*
- Campaign status tooltips now render on every page of the Campaigns and dashboard tables. They were only initialised for the first page, so on later pages the hover showed raw `<br>` markup via the browser's native tooltip.
- Campaign sets with a shared send window no longer send in bursts. Each campaign was spreading its recipients across the whole window on its own, so the campaigns synchronized and fired several emails on the same minutes. The set is now staggered as a single even stream (~`total ÷ window` per minute).

---

## [1.3.0] - 2026-07-27

### Added
- **Admin SSO (OIDC)** - Optional OIDC login for the admin UI, compatible with any standard provider (Keycloak, Microsoft Entra ID, and others). Users in a configured IdP group are mapped to pre-provisioned local accounts. The `admin` account retains password login as a break-glass fallback. *(contributed by [@audrey0042](https://github.com/audrey0042))*
- **Campaign Set Overview** - New Overview tab on launched campaign sets showing set-wide statistics rolled up two ways — cross-campaign totals and unique contacts — alongside a per-campaign breakdown that links to full results. Backed by a new `GET /api/campaign_sets/:id/summary` API endpoint.
- **Bulk complete campaigns** - The Campaigns page gains a "Complete Selected" button alongside the existing "Delete Selected", so multiple in-progress campaigns can be marked complete at once from the checkbox selection. The button appears only on the Active Campaigns tab (already-completed campaigns live on the Archived tab), and completes each selected campaign independently, reporting how many succeeded.
- **Message viewer in the IMAP Monitor** - Reported emails can be read in-app. Message bodies are not stored, they are fetched from the mailbox on demand by UID (with a Message-ID fallback) and rendered in a sandboxed iframe with an independent CSP, remote images off by default and links neutralized. Reports created before this release show a disabled View button.
- **Replies tab in the IMAP Monitor** - Replies to simulated phishing emails are listed with their captured content, filterable by campaign. Capture is controlled per IMAP configuration by the new "Store Reply Content" setting (on by default, reply tracking only). Body is capped at 256KB and headers at a separate 16KB, both encrypted at rest alongside the rest of the event details. Headers are captured at read time because reply events carry no IMAP identifier to re-fetch with, and the message may be deleted from the mailbox afterwards. Replies captured before this release have no headers stored.
- **New themes** 
  - A fun visual update introducing four new themes — **two light** and **two dark**. All are available under **Settings → Theme**.
    - **Goldphish theme** - A bright, warm light theme inspired by goldfish.
    - **Lagocephalus theme** - A cool, marine-inspired dark theme with a metallic feel.
    - **Sand theme (Light)** - A warm, earthy light theme built around soft natural tones.
    - **Matrix theme (Dark)** - A green take on Dark Crimson, inspired by digital rain.

### Improved
- **Campaign set performance:** viewing a launched campaign set now loads statistics in a single request instead of one per campaign, and indexes `results` and `events` by campaign for faster stats on larger datasets.
- **Campaign set editor UI:** the Campaigns split view now has a fixed height with the campaign list and details panels scrolling independently, so adding campaigns no longer stretches the modal past the viewport.

### Fixed
- Report anonymization no longer leaks submitted credentials. With "Anonymize emails" enabled, the captured payload (the email/password a target typed into the landing page) was still written into the Details column of the event tables in Excel and Word reports, defeating the masking applied to the Contact and IP columns. The captured values are now redacted (`field: "[REDACTED]"`) while the field names and IP/location context are preserved.
- Selecting a campaign with a long name in a campaign set no longer causes a slight panel resize.
- IMAP `RestrictDomain` never matched senders whose From header included a display name (`Jane Doe <jane@corp.com>`), silently discarding those reports and marking them read. Deployments using `RestrictDomain` will see report volume rise as a result. Mail discarded before this fix is unrecoverable, as it was already marked as seen.

---

## [1.2.0] - 2026-06-19

### Added
- **Global Variables** - Define system-wide variables reusable across email/SMS templates and landing pages.
- **Group Locking** - Lock groups to prevent accidental inclusion to live campaigns.
- **Resend Failed Messages** - Re-queue all failed/errored emails or SMS messages in a campaign with one click, or resend to a single recipient from the results page.

### Improved
- Campaign set performance improvements.

### Fixed
- Removed automatic SMS retry backoff since manual resend was introduced.

---

## [1.1.0] - 2026-04-17

### Added
- **Default 404 Page Editor** - Fully editable default 404 landing page from the Settings UI.
- **Database Encryption** - AES-256-GCM encryption for sensitive database fields (SMTP passwords, SMS credentials, IMAP passwords, captured data).

### Improved
- MFA injection cleanup, editor tips, and code length label improvements.

### Removed
- Removed GoPhish transparency handler, `X-Server`, `X-Mailer`, and `X-Contact` headers *(contributed by [@mrnfrancesco](https://github.com/mrnfrancesco))*

### Fixed
- Linting and code quality improvements.
- More verbose error messages on template errors. *(contributed by [@mrnfrancesco](https://github.com/mrnfrancesco))*

---

## [1.0.0] - 2026-03-01

### Added
Initial Anglerphish release - a feature-rich fork of [Gophish v0.12.1](https://github.com/gophish/gophish).

**Campaign Management**
- Campaign Sets for multi-campaign creation and launch
- Per-campaign URL parameters
- Campaign summary before launching
- Dashboard filtering by campaign type (Email / SMS / Generic)
- Generic Campaigns for non-email/SMS delivery (QR codes, social media, etc.)
- QR Code Generator

**New Campaign Vectors**
- SMS Campaigns (Twilio and Vonage)
- MFA Simulation on landing pages
- HTTP Basic Auth landing pages
- QR Code embedding in campaigns
- Email Replied tracking

**Reporting & Tracking**
- Reports page - export results as Word or Excel with privacy/anonymization options
- Improved reported phishing monitoring across all URL parameter variations
- IMAP Monitor for non-campaign inbox emails
- X-Tracked header handling for macro/POST-based tracking
- Multiple IMAP configurations

**Templates & Groups**
- New template variables: `{{.Custom}}`, `{{.Phone}}`, `{{.CurrentDateTime}}`, `{{.CurrentDate}}`, `{{.CurrentTime}}`, `{{.CurrentTime24}}`
- URL Templates
- Template and landing page previews
- Group Export to CSV

**UI & UX**
- Dark Theme
- In-App API Documentation page

**Stealth**
- Default 404 landing page

---

*Anglerphish is a fork of [Gophish](https://github.com/gophish/gophish) by Jordan Wright, originally at v0.12.1.*
