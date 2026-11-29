# Features and Enhancements

## Campaign Management & Flexibility

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **Campaign Sets** | Enables the creation and configuration of **multiple campaigns simultaneously**. Users can save them as drafts, modify, and launch them all at once. | Ideal for large-scale, multi-vector, or multi-stage assessments. |
| **Per-Campaign URL Parameters** | Allows **unique URL parameters** to be used for each campaign instead of being limited to a global `rid`. | Better isolation and tracking across different campaigns. |
| **Campaign Summary Before Launching** | Provides a **summarized overview** of all configured parameters (targets, template, landing page, etc.) **before launching**. | Essential for avoiding misconfiguration and ensuring everything is set up correctly. |
| **Dashboard Filtering** | Allows **filtering the campaign list** on the dashboard to show only **Email**, **SMS**, or **Generic** campaigns. | Improved management and viewing of campaigns on the main dashboard. |
| **Generic Campaigns** | Run flexible campaigns not tied to email/SMS. Creates trackable links that can be distributed via any channel (QR codes, social media, flyers, etc.). | Ideal for scenarios where the phishing link is delivered outside of email/SMS, such as QR code posters, USB drops, or manual distribution. |
| **QR Code Generator** | Built-in tool to **generate QR codes**. | Useful for Generic Campaigns and other phishing scenarios requiring QR code delivery. |
| **Resend Failed Messages** | Re-queue **all failed/errored emails or SMS messages** in a campaign with one click, or resend to a **single recipient** directly from the results page. | Recovers from SMTP/SMS errors or transient delivery failures without restarting the campaign. |
| **Randomize Send Order** | Optionally **shuffles the order recipients are scheduled in**, instead of following the order targets appear in their groups. Disabled by default, and available for both standalone campaigns and campaign sets. | Avoids a predictable send pattern, and stops the same people being hit first in every recurring assessment. |
| **Direct Mail Injection (DMI) (beta)** | Delivers campaign emails **straight into Microsoft 365 and Google Workspace mailboxes** through their APIs, as an alternative to SMTP. Limited to the domains you allow, with delivery to the Inbox, Junk or a chosen folder. | No whitelisting needed, since emails never pass through the mail gateway and are not filtered or quarantined. |

---

## New Campaign Vectors

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **SMS Campaigns** | Adds support for **SMS-based campaigns** alongside traditional email. Includes dedicated SMS profiles (Twilio and Vonage) and SMS template creation. | Expanding phishing simulations beyond email. |
| **MFA Simulation** | Enables **Multi-Factor Authentication simulation** on landing pages. After credential submission, sends a verification code via SMS to the target's phone number. Tracks MFA events: Code Sent, Verified, Failed. | Simulates real-world MFA bypass scenarios and tests user behavior when presented with fake MFA prompts. Configurable code length, type (numeric/alpha/alphanumeric), custom SMS message, and sender ID. |
| **HTTP Basic Auth Landing Pages** | Enables **basic authentication landing page campaigns** based on [edermi/gophish_mods](https://github.com/edermi/gophish_mods/tree/master). | Allows simulation of attacks requiring Basic Auth credentials. |
| **QR Code Embedding in Campaigns** | Integrates **QR code campaigns**, based on [Evil-Gophish](https://github.com/fin3ss3g0d/evilgophish.git). | Allows phishing links to be delivered via scannable QR codes. |
| **Email Replied** | Tracks when users **reply to phishing emails** (with an additional chart). | Recognizes replies as a form of sensitive data disclosure, not just clicks or form submissions. |

---

## Reporting & Tracking

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **Reports Page** | New reporting feature to **export campaign results and metrics as Word or Excel files**, with **Privacy Options** to anonymize results. | Easier sharing and better presentation of results. |
| **Reported Phishing Monitoring Enhancement** | Improved handling of reported phishing emails, now recognizing **all variations of URL parameters** across active campaigns. | More accurate tracking of reported phishing attempts, even if parameters are slightly modified. |
| **Monitor** | Dedicated view (formerly **IMAP Monitor**) with three tabs: **Non-Campaign Reports** (inbox emails unrelated to any campaign, in a sandboxed viewer), **Replies**, and **Tracked Requests** (unmatched X-Tracked callbacks). | One view for monitored inbox activity and tracking callbacks. |
| **X-Tracked Header Handling** | Requests carrying **`X-Tracked: true`** that can't be matched to a recipient are stored in the database and shown on the Monitor's **Tracked Requests** tab. | Tracks macro-enabled `.doc`/`.xls` files or custom POST callbacks, without writing a file to disk. |
| **Multiple IMAP Configurations** | Supports adding and managing **multiple IMAP server profiles** (Email Replied and Email Reported types). | Supports more than one inbox, for different tracking needs. |

---

## People

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **People Page** | Lists every person targeted across your campaigns, matched by **lowercased email** (or **phone** for SMS targets), with per-person counts for campaigns sent, opened, clicked, attachment opened, macro executed, submitted data, replied and reported. Only campaigns actually sent to the person count. | Shows how individuals behave across repeated assessments, not just per campaign. |
| **Phish-Prone %** | Campaigns where the person **clicked, submitted data, opened an attachment, ran a macro, or replied**, divided by campaigns sent to them. **Opening an email alone is not a failure.** | Measures risky behaviour per person, without counting harmless opens. |
| **Report Rate %** | Campaigns where the person **reported** the phishing email, divided by campaigns sent to them. | Tracks how often people flag simulated phishing. |
| **People Overview & Risk** | Summary cards show **total people**, **overall phish-prone %** (failed campaigns ÷ campaigns sent, across everyone shown), **high-risk people** and **reports made**. Each person shows their current **groups** and a **risk level**: **High** at 40%+ phish-prone, **Medium** above 0%, **Low** at 0%. | Spot the people who need follow-up training at a glance. |
| **People Filters** | Filter by **launch date range** (from/to, inclusive), **campaign set**, and **group** (people currently in that group), and search by name, email, position or group. | Narrow the view to a period, a campaign set or a team. |
| **Per-Person Timeline** | Clicking a row shows that person's **per-campaign timeline** of events. | Reviews an individual's history in detail. |
| **People CSV Export** | Exports all rows for the current filters to **CSV**, including each person's counts, rates, groups and last failure. | Hand clients a per-person breakdown they can open in any spreadsheet. |
| **People API** | `GET /api/people/` and `GET /api/people/timeline?key=` accept the same filters (`from`, `to` as `YYYY-MM-DD`, `campaign_set_id`, `group_id`). | Integrate per-person stats into other tooling. |

---

## Templates, Variables, & Group Management

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **New Template Variables** | Introduces **`{{.Custom}}`**, **`{{.Phone}}`**, **`{{.CurrentDateTime}}`**, **`{{.CurrentDate}}`**, **`{{.CurrentTime}}`**, and **`{{.CurrentTime24}}`** for use in emails, landing pages, and attachments. | Enables deeper personalization with custom data fields, phone numbers for SMS, and dynamic time-sensitive scenarios. |
| **URL Templates** | Provides **ready-to-use URL examples** of popular services to modify, and allows for the creation/reuse of URL templates. | Speeds up campaign creation by offering common, complex URL structures. |
| **Preview Templates / Landing Pages** | Added the ability to **preview Email, SMS, and Landing Page Templates directly**—no need to open the editor. | Faster workflow and template QA. |
| **Global Variables** | Define **system-wide variables** (e.g. company name, helpdesk URL) once and reuse them across email/SMS templates and landing pages. | Eliminates repetition and keeps campaigns consistent without editing each template individually. |
| **Group Locking** | **Lock groups** to prevent accidental edits or deletions while they are in active use. | Protects target lists during live campaigns from being modified unintentionally. |
| **Embed Images Inline (CID)** | Optional per-template setting that **embeds a template's images inline** (Content-ID) instead of remote links or `data:` URIs. Images may still be hidden when the recipient's client doesn't trust the sender, but no broken or placeholder image boxes are shown: the email looks as if the images were never there. Covers both **remote images** (fetched at send time) and **base64 `data:` images** already in the HTML. Only the tracking pixel stays remote, so open tracking is unaffected; same-domain and static-endpoint images are inlined too. | Avoids the blocked-image placeholders that clients like Outlook show for external or base64 images, so emails look clean whether or not the images are displayed. |
| **Attachment Open Tracking** | Optional per-template **"Track attachment opens"** that injects an invisible beacon into **HTML** and **Word/Excel/PowerPoint** attachments, recording a distinct **"Attachment Opened"** event (timeline, results donut, dashboard). | Separates attachment opens from email opens. |
| **Macro Execution Tracking** | A distinct **"Macro Executed"** event when an attachment's macro calls back with the recipient id. Implies the attachment/email were opened. Extra fields (username, hostname) are stored similarly to Data Submissions. | Separates macro/code execution from Data Submissions. |
| **Group Export** | Supports **exporting user groups to `.csv`** for easy backup and editing. | Simplifies group management and allows for external modifications. |

---

## UI & User Experience

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **Themes** | Multiple color themes for the entire UI, selectable in **Settings → Theme**. | Reduces eye strain and lets users pick a look that suits them — from clean light modes to sleek dark interfaces. |
| **In-App API Documentation** | Built-in **API Documentation page** accessible from the UI, documenting all Anglerphish API endpoints including new ones for SMS, Campaign Sets, QR codes, and more. | Enables developers and integrators to quickly reference available APIs without leaving the application. |

---

## Teams

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **Teams** | Every template, landing page, profile, group, campaign, report and other item belongs to a **team**. Members share their team's items and teams are **isolated from each other**. On upgrade everything moves into a team named **Default**. | Run separate clients or departments in one install without mixing their data. |
| **Team Switcher** | Users who can see more than one team switch with the selector next to the logo (labelled **workspace**). API calls use the **`X-Team-Id`** header, otherwise the browser session's team, otherwise the user's first team. | Move between teams without logging out, and target a team from scripts. |
| **Roles** | **Admins** see everything in every team. In each team a user is an **Operator** (builds and launches) or a **Builder** (builds and saves drafts, but cannot send). | Let junior staff prepare campaigns that an Operator reviews and launches. |
| **Builder Limits** | Builders cannot launch, resend, complete or delete campaigns and campaign sets, send test emails or SMS, unlock groups, or manage sending and SMS profiles. They can view profiles and pick them in drafts. The UI hides what they cannot do. | Keeps sending under the control of Operators. |
| **Team Management** | **User Management > Teams** creates, renames and deletes teams and manages members and roles. The default team cannot be deleted and a team with items cannot be deleted. | Central control of who can reach what. |
| **Unique Names per Team** | Templates, SMS templates, landing pages, sending profiles, SMS profiles, groups and URL templates need a name that is unique within the team. Pickers show **(created by name)** when two items share a name. | Avoids picking the wrong item. |
| **Created by / Launched by** | Campaigns record who created and who launched them, shown on the results page. Deleting a user or removing a member keeps their items. | Accountability without losing work when people leave. |
| **Running Campaign Warning** | Editing a landing page, template or profile used by a running campaign shows **"Used by N running campaign(s)"** and warns that changes apply immediately. | Prevents accidental edits to live campaigns. |
| **Per-Team Global Variables and Stats** | Global variables and non-campaign stats are kept per team. | Each team keeps its own company details and inbox stats. |

---

## Security

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **MFA SMS Limits** | On MFA landing pages a typed phone number is only used when the recipient has no stored phone and the page has a phone field. The **first number is locked** to the recipient, each recipient gets at most **3 codes**, and every code shows on the timeline with its number. The SMS message must contain `{{.Code}}` and fit in 160 characters. On generic campaigns a shared link locks to the first visitor. | Stops a recipient link from being used to send SMS to any number. |
| **Database Encryption** | Optional **AES-256-GCM encryption** for sensitive database fields (SMTP passwords, SMS provider credentials, IMAP passwords, Captured Data and the SSO client secret). Enabled via `ANGLERPHISH_ENCRYPTION_KEY` environment variable. | Protects sensitive credentials at rest. Managed from an admin-only **Settings > DB Encryption** tab: key generation, status, previews, migration to encrypted state, reverse migration back to plaintext, unlock and recovery. Backward compatible—works with or without encryption enabled. |
| **Admin SSO (OIDC)** | Optional **OIDC login** for the admin UI only, compatible with any standard provider (Keycloak, Microsoft Entra ID, and others). Users in a configured IdP group are mapped to pre-provisioned local accounts. Password login is restricted to the `admin` break-glass account when SSO is enabled. | Restrict admin access via your identity provider without changing campaign or API authentication. Configured from an admin-only **Settings > SSO** tab and applied live, with no restart. Provider presets for Microsoft Entra ID, Keycloak and Okta, plus a Test connection button. The client secret is stored in the database and covered by DB encryption. |

---

## Stealth Tweaks

| Feature | Description | Relevant Context / Use Case |
| :--- | :--- | :--- |
| **Transparency & Header Removal** | Completely removed GoPhish's **transparency request handler** (`+` suffix endpoint), **`X-Server`** response header, and **`X-Mailer`/`X-Contact`** email headers — known GoPhish detection fingerprints. | Removes basic detectability hints for Anglerphish. |
| **Default Landing Page** | A **default Error 404 landing** when visiting the domain, based on [edermi/gophish_mods](https://github.com/edermi/gophish_mods/tree/master). The page content is **fully editable from Settings**. | Provides a clean 404 page for direct domain visits instead of a blank page, customizable without touching code. |

---

## Potential Expansion Ideas - (Not Guaranteed)

| Feature | Short Explanation |
| ------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------- |
| **MS Teams Campaign Integration** | Send phishing simulations directly via Microsoft Teams messages. |
| **Evilginx Integration** | Integrate with Evilginx for advanced red-team simulations. |
| **Randomized Email Template Sending to Targets** | Automatically rotate between multiple templates so each target receives a different phishing message. |
| **Other Integrations** | Integrations such as internal support for Turnstile. |

---

