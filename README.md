# PlatformXe Go SDK

Official Go SDK for the [PlatformXe](https://platformxe.com) API — messaging, storage, OCR, PDF, product AI, vision, identity, fraud detection, webhooks, workflows, custom events, and authorization (RBAC + ABAC + ReBAC + Federation).

[![Go Reference](https://pkg.go.dev/badge/github.com/calderaxe/platformxe-go.svg)](https://pkg.go.dev/github.com/calderaxe/platformxe-go)
[![Go version](https://img.shields.io/badge/go-1.22%2B-blue)](https://go.dev/)

## Install

```bash
go get github.com/calderaxe/platformxe-go@v1.7.1
```

The SDK targets Go 1.22+ and has no third-party dependencies — only the standard library.

## Quick start

```go
package main

import (
    "fmt"

    px "github.com/calderaxe/platformxe-go"
)

func main() {
    client := px.NewClient(px.ClientConfig{
        APIKey: "pxk_live_…",
    })

    // Send a transactional email
    _, err := client.Messaging.SendEmail(map[string]interface{}{
        "from":    "Your App <hello@yourapp.com>",
        "to":      []string{"user@example.com"},
        "subject": "Welcome",
        "html":    "<h1>Hello</h1>",
    })
    if err != nil {
        panic(err)
    }

    // Resolve a Nigerian identity
    // The key must name identity:resolve; purpose is required.
    profile, err := client.Identity.ResolveRequest(platformxe.IdentityResolveRequest{
        Type:    "BVN",
        Value:   "22012345678",
        Purpose: "tenant onboarding",
        Consent: platformxe.IdentityResolveConsent{Granted: true, Reference: "consent_abc"},
    })
    if err != nil {
        panic(err)
    }
    fmt.Println(profile)
}
```

## Configuration

```go
client := px.NewClient(px.ClientConfig{
    APIKey:         "pxk_live_…",             // required
    BaseURL:        "https://platformxe.com", // optional — defaults to production
    Timeout:        10,                       // optional — seconds
    Retries:        2,                        // optional — 0 means the default (2); negative = none
    DisableRetries: false,                    // optional — true = exactly one attempt
    FailOpen:       false,                    // optional — a transport failure returns a _failed result
})
```

`BaseURL` accepts the regional production endpoint or a self-hosted PlatformXe instance.

Retries back off from 200 ms, doubling each time. Transport failures, `429`, `502`, `503` and `504` are retried for every method; `500` only for `GET`, `HEAD`, `PUT`, `DELETE` and `OPTIONS`, because PlatformXe answers a handler failure with `500` after side effects may already have landed. A `POST`/`PATCH` `500` and every other non-2xx return an error after one attempt.

## Surface

| Namespace | Domain |
|-----------|--------|
| `client.Messaging` | Transactional email, SMS, WhatsApp click-to-chat |
| `client.Storage` / `client.Documents` | Media + fixed-storage upload, signed URLs; `ListCategories` / `CreateCategory` / `UpdateCategory` / `DeactivateCategory`, `GetSettings` / `UpdateSettings` (v1.12.0) |
| `client.Media` / `client.Streaming` | Check a video at a URL (`Probe`), ingest it (`Ingest`, `GetIngest`), send it for streaming and read it (`Submit`, `GetAsset`) (v1.27.0) |
| `client.Ocr` / `client.Pdf` / `client.Qr` | OCR, PDF generation (`Pdf.Generate`: HTML or a stored template to a stored PDF with a signed URL, or base64, v1.14.0), QR encoding (`Qr.GenerateBatchItems`: stored QR images and an optional zip, v1.14.0) |
| `client.Ai` | AI & Vision gateway — `Complete` (with `Toolsets`, v1.16.0), `Messages` (native Claude messages, v1.16.0; `Actor`, v1.17.0; `Actors`, v1.18.0), `Extract`, `Profile`, `Usage` (v1.7.0) |
| `client.AiTools` | The platform tools a key may use in the server-side tool loop: `List()` (scope `tools:platform.read`, v1.16.0) |
| `client.Vision` | Image analysis — `AnalyzeRoom` (v1.7.0) |
| `client.Identity` | Identity resolution + Nigerian KYC (BVN, NIN, liveness, face match) |
| `client.Audit` | Decision + mutation audit log query/export |
| `client.Webhooks` | Outbound webhook endpoints |
| `client.Templates` | Content templates |
| `client.Workflows` | Event-driven automations, and their runs (v1.29.0), for each of your customers (v1.31.0); `VerifyAppAction` checks a request to your app (v1.33.0); `EventOutcomes`, what became of the events you sent (v1.34.0) |
| `client.Domains` | Sending domain management |
| `client.Events` | Built-in event ingestion + log + subscriptions |
| `client.Events.Custom` | Tenant-defined custom events (Phase 9A) |
| `client.Events.Custom.Marketplace` | Cross-tenant marketplace (Phase 9C, PRO+) |
| `client.Events.Custom.Federation` | Cross-org event fan-out (Phase 9D + Pattern 3, ENTERPRISE) |
| `client.Threads` | Caldera Threads contextual messaging |
| `client.Exports` | Async data export jobs |
| `client.Usage` | Usage + billing reads |
| `client.Billing` | The key's organisation's invoices: `ListInvoices` / `GetInvoice` (scope `billing:read`, money as kobo strings, v1.14.0) |
| `client.License` | The key's organisation's Enterprise License: `Get()` (scope `license:read`; effective plan and its source, exemption, and the covering license's state, validity, edition and the plugins granted to this organisation; never money, v1.15.0) |
| `client.Search` | Federated search query |
| `client.Issues` | Tenant-reported issues / support cases |
| `client.Whoami` | API-key resolution + telemetry helpers |
| `px.Register` | Package-level standalone bootstrap helper |

Fraud Detection (`client.Fraud`) and Authorization (`client.Permissions`) are documented in the gated sections of [docs.platformxe.com](https://docs.platformxe.com/services/fraud-detection/overview), available on request (sales@platformxe.com).

## Product AI and vision (v1.7.0)

Every call runs under the AI profile for *(your API key's caller service, `FeatureKey`)*, which sets the allowed providers / models, size limits, policy and daily caps. Scopes: `ai:complete` (600 requests/hr/key) for `client.Ai`, `vision:analyze` (2,000/hr/key) for `client.Vision`.

```go
reply, err := client.Ai.Complete(px.AiCompleteInput{
    FeatureKey: "guest-concierge",
    Provider:   "gemini",
    Messages:   []px.AiMessage{{Role: "user", Content: "What time is check-out?"}},
})

invoice, err := client.Ai.Extract(px.AiExtractInput{
    FeatureKey:       "document.freeform",
    SystemPrompt:     "Extract the invoice fields.",
    UserPrompt:       text,
    OutputJSONSchema: map[string]interface{}{"type": "object"},
    ModelTier:        "FAST",
})

profile, err := client.Ai.Profile("guest-concierge")                        // limits + today's usage
usage, err := client.Ai.Usage(px.AiUsageQuery{FeatureKey: "guest-concierge"}) // default: last 30 days

room, err := client.Vision.AnalyzeRoom(
    px.AnalyzeRoomInput{ImageURL: imageURL, RoomCategories: []string{"KITCHEN", "BEDROOM"}, WantAltText: true},
    &px.AnalyzeRoomOptions{IdempotencyKey: "photo-" + photoID}, // sent as x-idempotency-key
)
if err == nil && room.AiStatus == "FALLBACK" {
    // provider timeout: a deterministic answer, never cached under the key
}
```

Errors are `*APIError` with the closed code set (`px.ErrCodeAi*`, `px.ErrCodeVisionNotConfigured`, `px.ErrCodeBadRequest`, `px.ErrCodeConflict`, `px.ErrCodeServerError`). `px.ErrCodeConflict` (`CONFLICT`, 409) comes from `Knowledge.UpsertDocument` when the collection + sourceRef is held by another organisation's document under the same caller service (until the organisation-keyed contract migration); it is never retried, and a different `SourceRef` is the fix. `apiErr.Details["path"]` names the failing value on `AI_OUTPUT_INVALID`; `apiErr.RetryAfter` is the Retry-After seconds (to the next UTC midnight) on `AI_QUOTA_EXCEEDED`, which is never retried. `px.ErrCodeAiModelUnavailable` (`AI_MODEL_UNAVAILABLE`, 503) means the AI gateway account cannot use the requested model — paid gateway credits are required; `apiErr.Message` is the fixed text "The AI service account cannot use this model right now." and `apiErr.Details["model"]` names the model. It is not `AI_NOT_CONFIGURED` (key missing or rejected) and retrying does not fix it.

### Native messages and server-side tools (v1.16.0)

`client.Ai.Messages(px.AiMessagesInput{...})` (`POST /api/v1/ai/messages`, scope `ai:complete`) takes the Anthropic Messages request shape on the Claude 5.5 models, governed by the same AI profile as `Complete`: `System`, `Messages` (content a string or content blocks), `Effort` (capped by the profile's `maxEffort`), `OutputSchema` (when the profile allows structured output), caller `Tools` with `ToolChoice` "auto" or "none" ("auto" or empty with `Toolsets`), `MaxTokens`. No streaming; sent once. After a server-side fallback the reply's `Content` starts at the last `fallback` block (that block included). `OutputSchema` needs an object root, every object node `additionalProperties: false`; `pattern`, `minItems` 0 or 1 and the supported `format`s pass, numeric and length bounds are refused (400). `Toolsets: []string{"platform.read"}` (on `Messages`, or on `Complete` with a Claude 5.5 model named by its gateway slug, e.g. `"anthropic/claude-sonnet-5.5"`; `Messages` takes the Anthropic id, e.g. `"claude-sonnet-5-5"`) runs PlatformXe's read-only tools in a loop over the key's own organisation; the key needs `tools:platform.read` and each toolset must be on the profile. The answer's `ToolRuns` lists each tool call. `client.AiTools.List()` (`GET /api/v1/ai/tools`) answers the tools the key may use.

```go
tools, err := client.AiTools.List() // Items: Name, Version, Description, InputSchema, DataClasses, Toolset
reply, err := client.Ai.Messages(px.AiMessagesInput{
    FeatureKey: "ops-assistant",
    Model:      "claude-sonnet-5-5",
    Messages:   []px.AiNativeMessage{{Role: "user", Content: "How many webhook deliveries failed today?"}},
    Toolsets:   []string{"platform.read"},
})
```

New closed codes: `ErrCodeAiBudgetExceeded` (429, a spend budget; `RetryAfter` runs to the period's end; also on vision; final; `Details["reason"]` is `AiBudgetReasonUnavailable` when a hard budget could not be checked, and a tool-loop refusal has no `Details["period"]`), `ErrCodeAiRefused` (422, the model declined; no content, the call is billed; `Details["category"]`), `ErrCodeAiToolsetDenied` (403), `ErrCodeAiToolFailed` (502, the tool round trip itself broke; final) and `ErrCodeAiLoopLimit` (422, `Details["reason"]` TURNS, CALLS or DEADLINE).

### Acting for a person (v1.17.0)

`AiMessagesInput.Actor` (`&px.AiToolActor{Ref, Permissions, Grant}`) names the person a first-party Caldera app's own tools act for (types 3.19.0 `actor`). `Ref` is the person's id in your app (1 to 64 of A-Z a-z 0-9 _ -); `Permissions` holds at most 32 canonical prefixed keys (e.g. `"CN:REQUESTS:VIEW"`; nil is sent as `[]`, never null); `Grant` is opaque (at most 4,096 base64url characters; `""` omits it), forwarded only to the tool's own app and never stored, logged or returned. A first-party app's tool is offered only when `Permissions` holds its `RequiredPermission`; `AiToolListItem` carries `SourceApp` and `RequiredPermission`. Only the app's own organisation can use its tools (scope `tools:{app}.read`, named on the key). When none of the requested toolsets has a usable tool, the call answers 403 `ErrCodeAiToolsetDenied` before any model call, and `Details["reason"]` says why: `"SOURCE_UNAVAILABLE"` (the app's tools are switched off or cannot be read: fall back to a path without tools), `"DATA_CLASS"` (refused by the profile's data classes) or `"NOT_ALLOWED"` (not on the profile, or the key or actor may use none of them). Fall back only on `"SOURCE_UNAVAILABLE"`. With several toolsets requested, the call runs (and is billed) when any one still has a usable tool. `ErrCodeAiToolFailed` (502) comes after model spend.

### Caldera's operator console (v1.18.0)

`AiMessagesInput.Actors` (`map[string]px.AiToolActorsEntry{"lettings": {Ref, Permissions, Grant}, ...}`) is for Caldera's own operator console, which calls with a platform key (types 3.20.0 `actors`). One entry per Caldera app (`"xadmin"`, `"lettings"`, `"concierge"`, `"chats"`): that app's id for the person, at most 64 permission keys with that app's prefix (`XA:`, `LT:`, `CN:`, `CH:`; nil is sent as `[]`) and that app's own `Grant` (required). Each entry is forwarded only to its own app's tools. `Actor` with `Actors` returns `ErrAiActorAndActors` before any request; an organisation key sending `actors`, or a platform key sending `actor`, is 400.

## Fraud event intake (v1.20.0)

Send your own accounts, customers and transactions to Fraud Detection. Account numbers, phones, emails, BVNs and other identifiers never leave your side: you turn each into a token with a key only you hold, and send the token.

```go
client := px.NewClient(px.ClientConfig{
	APIKey:        "pxk_live_...",
	FraudLicensee: "YOUR_ORGANISATION_ID", // the organisation this deployment was licensed for
})
// A *px.FraudLicenseError when this deployment may not send.
if _, err := client.Fraud.Connect(px.FraudConnectOptions{Packs: []string{"banking"}}); err != nil {
	log.Fatal(err)
}

key, err := hex.DecodeString(os.Getenv("FRAUD_TOKEN_KEY")) // raw bytes, not the hex text
if err != nil {
	log.Fatal("FRAUD_TOKEN_KEY is not hex")
}
keyID, err := px.TokenKeyID(key) // also checks the key, before any value
if err != nil {
	log.Fatal(err)
}
debtor, err := px.Tokenise(px.TokenAccount, "000013:0123456789", key)
if err != nil {
	log.Fatal(err)
}
creditor, err := px.Tokenise(px.TokenAccount, "999992:8031234567", key)
if err != nil {
	log.Fatal(err)
}

amount := int64(4500000) // kobo
result, err := client.Fraud.IngestEvents(px.FraudEventsRequest{
	SourceID:   "YOUR_SOURCE_ID",
	TokenKeyID: keyID,
	Events: []px.FraudIntakeEvent{{
		EventType:     "bank.transfer",
		SourceEventID: "TRX-1001",
		OccurredAt:    "2026-12-18T09:14:03Z",
		AmountMinor:   &amount,
		Currency:      "NGN",
		EntityRefs: []px.FraudIntakeEntityRef{
			{Role: "debtor", EntityType: "bank.account", ExternalRef: debtor},
			{Role: "creditor", EntityType: "core.bank_account_external", ExternalRef: creditor},
		},
	}},
})
if err != nil {
	log.Fatal(err)
}
for _, issue := range result.Issues {
	log.Println(issue.List, issue.Index, issue.Code, issue.Field)
}
```

**Connect first, then send.** Fraud packs are activated by your Enterprise License. `Connect` checks that the key belongs to `FraudLicensee`, that the organisation's license lets it send events, and that each pack you name is covered and active. It returns the license position, which `client.Fraud.License()` also gives, without refusing. Without `Packs`, one active pack is enough; `RefuseTrial: true` refuses a trial license. `IngestEvents` and `EventCatalog` make the same check by themselves, with the options of the last `Connect` you made (of two that overlap too, and whether it passed or was refused), and go by one answer for 10 minutes. A call that is waiting for its check when you `Connect` does not go by the answer it was waiting for: it goes by the one `Connect` gets, or, when `Connect` has already been refused, asks once more and goes by that.

**Keep one `Client` for the life of the process.** The check is one of the key's 1,200 calls an hour. A new client for each batch checks each time, which doubles the calls.

A refusal is a `*FraudLicenseError` (use `errors.As`), and nothing was sent. When the license is refused while a call waits to be sent again, the call is not sent again, and you get the same error (v1.27.0): an earlier attempt may have been stored. Its `Code` is one of:

| Code | Meaning |
|---|---|
| `LICENSEE_NOT_SET` | The client has no `FraudLicensee` |
| `LICENSEE_MISMATCH` | The key belongs to another organisation |
| `LICENSE_REQUIRED`, `LICENSE_EXPIRED`, `LICENSE_REVOKED` | No live license covers a pack that is switched on |
| `LICENSE_REGISTRATION_CHANGED` | The organisation's verified registration is no longer the one its license was issued for |
| `LICENSE_TYPE_REFUSED` | The license is a trial, and `RefuseTrial` is set |
| `PACK_NOT_COVERED` | The license does not cover a pack you named |
| `PACK_NOT_ACTIVE` | A pack you named is not switched on, or no pack is |
| `TERMS_NOT_ACCEPTED` | The current Fraud Detection terms are not accepted |
| `NOT_READY` | Any other reason; the message holds the server's code |

When the check itself fails (no answer, a 5xx), you get the usual error of a request, even with `FailOpen`, and nothing was sent. The server is the enforcement: the organisation comes from the key, and the packs from its live grants. This check can be edited out by whoever holds the code. It gives an early, clear refusal, and stops one customer's deployment being run with another customer's key.

`Tokenise` makes no request and reads no license, so it runs in a network with no way out. Tokens are of use only to the licensed organisation whose key made them.

**Token types:** `account`, `phone`, `email`, `bvn`, `nin`, `device`, `card`, `address`, `ip`, `person`, `document` and `reference`. Equal values give equal tokens however they are written (`0803 123 4567` and `+234 803 123 4567`), and the TypeScript, Python and Go SDKs give the same token. Write an account as `<six-digit bank code>:<ten digits>`, an IBAN on its own, or `<BIC>:<account>`.

**The key** is at least 32 random bytes. Make it once (`openssl rand -hex 32`), keep it in your secret store, and never send it to PlatformXe. Pass the raw bytes: a key that is text (hex, base64 or anything else typed) is refused, because the same key decoded in another system would give other tokens. With another key every token is different, so nothing new matches what you have already sent.

**Values that are refused.** A value that is not one of its type, that says there is none (`N/A`, `unknown`, `0000`), or that holds a character newer than Unicode 13.0 (2020), is `ErrTokenValue` (use `errors.Is`); `ErrTokenKey` and `ErrTokenType` are the other two. The message never holds the value. Leave that field out, or skip the record: never send the plain value in its place.

**Read `result.Issues` on every call.** A refused item does not stop the others, so a call that succeeds can still have refused items. Each issue names the list, the item's place in it, a code and, where there is one, the field. A refusal of the whole call (for example 409 `TOKEN_KEY_MISMATCH`, 400 `BAD_REQUEST` for over 500 items, or 413 `PAYLOAD_TOO_LARGE` for over 4 MiB) is an error, and nothing was stored. `DryRun: true` checks everything and stores nothing; a developer sandbox key must use it. `client.Fraud.EventCatalog()` lists the types and fields you can send.

**Sending again is safe.** Keep the same `sourceEventId` for the same event. If a call got no answer, send the same batch again: events already stored are counted as duplicates, not stored twice. The client re-sends by its usual rule for a `POST`: no answer, 429, 502, 503 or 504, never 500. A lost call is an error even with `FailOpen`. A call waits up to 65 seconds.

Limits: 500 events and 500 entities a call, 4 MiB, 1,200 calls an hour for each API key. Scope: `fraud:ingest`.

## Staff access records (v1.33.0)

Tell Controls Assurance who was given or lost which access, so that it can say whether a member of staff was allowed to do what they did. Staff are sent as tokens: make them with `Tokenise("person", ...)` from the same staff id and key as the staff on your events, or they match nobody. Everything else is a code of your own, never a name or free text.

```go
key, err := hex.DecodeString(os.Getenv("FRAUD_TOKEN_KEY"))
if err != nil {
	log.Fatal(err)
}
keyID, err := platformxe.TokenKeyID(key) // also checks the key
if err != nil {
	log.Fatal(err)
}
staff := func(id string) string {
	token, err := platformxe.Tokenise("person", id, key)
	if err != nil {
		log.Fatal(err)
	}
	return token
}
client := platformxe.NewClient(platformxe.ClientConfig{APIKey: "pxk_live_...", FraudLicensee: "YOUR_ORGANISATION_ID"})
ctx := context.Background()

// Each change, as it happens
sent, err := client.Fraud.SendAccess(ctx, platformxe.FraudAccessRequest{
	SourceID:   "YOUR_SOURCE_ID",
	TokenKeyID: keyID,
	Changes: []platformxe.FraudAccessChange{{
		SourceChangeID: "IAM-20931",
		Change:         "granted", // or "revoked"
		Staff:          staff("EMP-0417"),
		System:         "core-banking",
		Permission:     "TRANSFER_APPROVE",
		OccurredAt:     "2026-12-18T09:14:03Z",
		Actor:          staff("EMP-0101"),
		Approvers:      []string{staff("EMP-0022")},
		ExpiresAt:      "2027-01-01T00:00:00Z", // leave out when no end is set
		ReasonCode:     "LEAVE_COVER",
	}},
})
if err != nil {
	log.Fatal(err)
}
for _, issue := range sent.Issues {
	log.Println(issue.Index, issue.Code, issue.Field)
}

// A full list of who holds what in one system: when you start, then every month
page, err := client.Fraud.SendAccess(ctx, platformxe.FraudAccessRequest{
	SourceID:   "YOUR_SOURCE_ID",
	TokenKeyID: keyID,
	List: &platformxe.FraudAccessListPage{
		System:     "core-banking",
		ListID:     "core-banking-2026-12",
		AsOf:       "2026-12-01T00:00:00Z",
		TotalLines: 2, // of the whole list, over all its pages
		Lines: []platformxe.FraudAccessLine{
			{Staff: staff("EMP-0022"), Permission: "TRANSFER_APPROVE"}, // no end is set
			{Staff: staff("EMP-0388"), Permission: "LIMIT_CHANGE", ExpiresAt: "2026-12-15T00:00:00Z"},
		},
	},
})
var apiErr *platformxe.APIError
if errors.As(err, &apiErr) {
	log.Fatal(apiErr.Code, apiErr.Details["issues"]) // a page refused for its lines names them
}
if err != nil {
	log.Fatal(err)
}
log.Println(page.List.State) // "receiving", "complete" or "not_compared"
```

- **Read `result.Issues` on every call of changes.** A refused change does not stop the others. `TOO_OLD` means that `occurredAt` is before the period you keep data for, or before what has already been deleted; a full list tells of older access that is still held.
- **Read `result.List.State` on every page.** The list counts only when it is `complete`: when its different lines number `totalLines`. `not_compared` means that another list with the same or a later `asOf` is already complete: send no more of this one. A page with one bad line is refused whole: a 400 `BAD_REQUEST`, with the lines in `apiErr.Details["issues"]`.
- **Send times, not dates,** with `Z` or an offset, and put `expiresAt` on the lines of a list too: a line without one says that no end is set. Send a change of role as one change for each permission it gives or takes, and never one removal under two `sourceChangeId`s.
- **Codes are matched exactly,** capitals included. `system`, `permission` and `listId` may hold spaces, but not at either end; `sourceChangeId` and `reasonCode` may not hold any. A code that is only a number of 13 to 19 digits, with or without separators (`20261218-000123`), is `INVALID_VALUE`, because it could be a card number: put a letter at both ends, tight against the digits (`C20261218-000123C`). One in front alone is still refused at times.
- **Sending again is safe,** and there is no idempotency key. Keep the same `sourceChangeId`, or the same `listId` and lines: what is stored already is counted as duplicates. The client re-sends by its usual rule for a `POST`: no answer, 429, 502, 503 or 504, never 500. When `Retry-After` is more than 5 seconds it does not wait: you get the error at once, with `apiErr.RetryAfter`, as you do at the hourly limit. A 409 `BUSY` is returned at once: send the call again after `apiErr.RetryAfter` seconds (30).
- **`LIST_CHANGED` and `LIST_CLOSED`** (409) refuse a page. After `LIST_CHANGED`, send the whole list again with a new `listId`. `LIST_CLOSED` means that the list is finished and the page has a line that is not in it, or that five others were begun after it and it was dropped: the message says which, and what to send.
- **`CAPACITY_REACHED`** (409): sending again does not help until there is room. A call that only ends access may still fit, so send each removal in a call of its own.

Each attempt waits up to 155 seconds, whatever the client's `Timeout`: the page that completes a large list takes longest. With the default 2 retries, a call that gets no answer can take almost 8 minutes. The call ends when its `ctx` does, with the error of `ctx`; an attempt that was under way may still be stored. The license check keeps the client's own `Timeout`. If `ctx` ends while it runs, nothing is sent, and when the check itself fails you get its error, not that of `ctx`. `DryRun: true` checks everything and stores nothing; a developer sandbox key must use it. A lost call is an error, even with `FailOpen`. Controls Assurance must be switched on (409 `CONTROLS_NOT_ACTIVE`).

Limits: 500 changes or 500 lines a call, 4 MiB, 20 systems in one call of changes, 200,000 lines a list, 10 approvers a change, 128 characters a code. Scope: `fraud:ingest`; its 1,200 calls an hour for each API key are shared with event intake.

## Pattern 3 — external webhook peers (1.5.0)

Custom Event Federation supports peers addressed by URL + HMAC secret instead of a tenant org id — useful when the receiving system isn't on PlatformXe.

```go
result, err := client.Events.Custom.Federation.AddExternalPeer(
    groupID,
    px.AddEventFederationExternalPeerInput{
        Label:      "Booking.com",
        WebhookURL: "https://booking.example.com/inbound/platformxe",
        Headers:    map[string]string{"Authorization": "Bearer xyz"},
    },
)
if err != nil {
    panic(err)
}
fmt.Println(result.Secret)               // "whsec_…" — store immediately, shown ONCE
fmt.Println(result.Peer.PeerType)        // px.EventFederationPeerTypeExternalWebhook

// Remove later:
_, _ = client.Events.Custom.Federation.RemoveExternalPeer(result.Peer.ID)
```

The receiving endpoint verifies inbound POSTs with `X-Caldera-Signature-V2: sha256=<hex>` = HMAC-SHA256(secret, `{X-Caldera-Timestamp}.{raw body}`), a 5-minute timestamp window and `X-Caldera-Delivery-Id` as the replay key. The legacy body-only `X-Caldera-Signature` (HMAC of the raw body alone) is replayable and is sent for compatibility only until **2027-04-30**, when `X-Caldera-Signature` switches to the V2 value. See the [federation reference](https://docs.platformxe.com/sdk/federation) for the full wire format.

## Error handling

Every method returns an `error` on failure. Every non-2xx response — a JSON envelope, other JSON, or a non-JSON body such as a gateway's HTML error page — is an `*APIError` carrying `StatusCode`, plus `Code` and `Message` from the body when it has them (otherwise `HTTP_<status>` and the status text). Setting `FailOpen: true` makes a request whose last attempt failed at the transport level return a `{"_failed": true, "error": …}` result with a `nil` error — useful for non-blocking permission checks. It never covers an HTTP error response.

```go
decision, err := client.Permissions.Check(adminID, path, action)
if err != nil {
    var apiErr *px.APIError
    if errors.As(err, &apiErr) {
        // apiErr.Code, apiErr.Message, apiErr.StatusCode — plus apiErr.Details
        // (the envelope's error.details) and apiErr.RetryAfter (seconds, on a 429)
    }
    return err
}
```

## Versioning

| Package | Version |
|---------|---------|
| `github.com/calderaxe/platformxe-go` (this) | **v1.35.0** (`EMIT_CUSTOM_EVENT` reasons), v1.34.0 (`EventOutcomes`), v1.33.0 (`VerifyAppAction`, staff access records), v1.32.0 (`not_needed`), v1.31.0 (customers kept apart), v1.30.0 (tenured and ephemeral custom events), v1.29.0 (workflow runs), v1.28.0 (no daily limit on custom event registrations), v1.27.0 (storage fixes, `Media`, `Streaming`, `DemoResolve`), v1.26.0 (a stored file as an email attachment: docs and test), v1.25.0 (what a screen checked), v1.24.0 (the roles a federation member accepts), v1.23.0 (`CheckWithAttributes`, change logs), v1.22.0 (licence `Pilots`, `ErrCodePilotRulesLocked`), v1.21.0 (`noQueue` on the email and template send: docs and test), v1.20.0 (fraud event intake) and v1.19.0 (domain registration codes) *(pending, not tagged)*; v1.18.0 tagged (`sdk-go/v1.18.0`) |
| `@caldera/platformxe-sdk` (TypeScript) | 1.29.0 *(pending, staff access records)*, 1.27.0 *(pending, media, streaming, demo resolve)*, 1.26.0 *(pending, permission policies, accepted roles, what a screen checked)*, 1.25.0 *(pending, licence `pilots`)*, 1.24.0 *(pending, `noQueue`)*; 1.23.1 tagged (2026-12-21; 1.23.0, fraud event intake, is tagged too; 1.22.1, docs only, has no tag of its own) |
| `@caldera/platformxe-types` (TypeScript shapes) | 3.34.0 *(pending, staff access records)*, 3.29.0 *(pending, accepted roles)*, 3.28.0 *(pending, permission policies)*, 3.27.0 *(pending, licence `pilots`)* and 3.26.0 *(pending, OCR failure reasons)*; 3.25.0 published; 3.24.0 tagged (2026-12-20, fraud event intake) |
| `platformxe` (Python) | 1.34.0 *(pending, `EMIT_CUSTOM_EVENT` reasons)*, 1.33.0 *(pending, `event_outcomes`)*, 1.32.0 *(pending, `verify_app_action`, staff access records)*, 1.31.0 *(pending, `not_needed`)*, 1.30.0 *(pending, customers kept apart)*, 1.29.0 *(pending, tenured and ephemeral custom events)*, 1.28.0 *(pending, workflow runs)*, 1.27.0 *(pending, storage fixes, media, streaming, async fraud)*, 1.26.0 and 1.25.0 *(pending)*, 1.24.0 *(pending, accepted roles)*, 1.23.0 *(pending, permission policies)*, 1.22.0 *(pending, licence `pilots`)*, 1.21.0 *(pending, `no_queue`)*, 1.20.0 *(pending, fraud event intake)* and 1.19.0 *(pending, domain registration)*; 1.18.0 tagged |
| `calderaxe/platformxe` (Terraform) | 1.5.6, 1.5.5, 1.5.4 and 1.5.3 *(pending, not tagged)*; 1.5.2 released |

The PlatformXe ecosystem ships **5 published artefacts** that move in lockstep against every API change (the NO-DRIFT policy). The full coverage matrix lives at [docs.platformxe.com/sdk/alignment](https://docs.platformxe.com/sdk/alignment).

**v1.35.0 changes** *(pending, not tagged; 2026-12-31, platformxe#37, types 3.44.0)*: a trigger can send another of your own events, with an `EMIT_CUSTOM_EVENT` action. `WorkflowActionEventRefused` and `WorkflowActionChainTooLong` say why one was not sent. Additive.

**v1.34.0 changes** *(pending, not tagged; 2026-12-30, platformxe#37, types 3.41.0)*: `Workflows.EventOutcomes(opts)` answers what became of the events you sent, by name: acted on, or why not. `Days` is 1 to 30 (7 when 0); `CustomerRef` counts one customer's. `Status` is `WorkflowEventOK`, `WorkflowEventDrift` or `WorkflowEventNoSubscriber`. Additive.

**v1.33.0 changes** *(pending, not tagged; 2026-12-30, platformxe#37)*: `VerifyAppAction(rawBody, headers, secret)` checks the request that an `APP_ACTION` sends to your app and returns it. An error is an `*AppActionError`, whose `Code` says why the request was refused (`ErrCodeSignatureMissing`, `ErrCodeSignatureBadTimestamp`, `ErrCodeSignatureStale`, `ErrCodeSignatureMismatch`, `ErrCodeNotAppAction`). Pass more than one secret while you rotate it.

**v1.33.0 also has** *(pending, not tagged; 2026-12-28, staff access records, NO-DRIFT with types 3.34.0)*: `Fraud.SendAccess(ctx, req)` (`POST /api/v1/fraud/access`, scope `fraud:ingest`): staff access changes, and full lists of who holds what, for Controls Assurance. It is the first call that takes a `context.Context`. New types: `FraudAccessRequest`, `FraudAccessChange`, `FraudAccessListPage`, `FraudAccessLine`, `FraudAccessResult`, `FraudAccessIssue`, `FraudAccessListProgress`. Additive.

**v1.32.0 changes** *(pending, not tagged; 2026-12-30, platformxe#37, types 3.40.0)*: your app can answer an `APP_ACTION` with `AppActionNotNeeded` when there was nothing to do; the run then has the reason `WorkflowActionNotNeeded`. `AppActionEvent.IdempotencyKey` is the key you sent with the emit, `nil` when you sent none.

**v1.31.0 changes** *(pending, not tagged; 2026-12-30, platformxe#37, types 3.39.0)*: your customers are kept apart. A `customerRef` is your own id of one of them: 1 to 128 printable ASCII characters, never a name or an email address. `RegisterCustomEventInput.CustomerRequired` makes every emit of an event name a customer (else 400 `ErrCodeCustomerRequired`); the registration's answers carry it. `EmitCustomEventInput.CustomerRef` names the customer, on `Emit` and `DryRunEmit`. `Workflows.Create` takes `customerRef` or `allCustomers`, `Update` takes `allCustomers`, and `WorkflowTrigger` answers `CustomerRef` and `AllCustomers`. `Get`, `Update`, `Delete`, `DryRun`, `DryRunEntityData`, `GetExecution` and `RetryExecution` take an optional last `customerRef`, and the options of `List`, `ListHistory` and `ListExecutions` have `CustomerRef`: another customer's trigger or run is a 404, as a missing one is. An empty one is `ErrCustomerRefEmpty` before any request; left out, it is every customer. `PutBundle(revision, rules, "cus_1")` is the bundle of one customer, with a revision of its own, and `RuleDefinition.AllCustomers` is a rule for all of them. `WorkflowExecution` and `AppActionRequest` gain `CustomerRef`, and `WorkflowListOptions` gains `Code`. Every existing call compiles as before; an interface or a function type of your own that names one of these methods needs its new signature. Do not send it to an API older than the release that has it: most routes ignore it, and your customers would be mixed.

**v1.30.0 changes** *(pending, not tagged; 2026-12-29, tenured and ephemeral custom event registrations, platformxe#37)*: `RegisterCustomEventInput.ExpiresAt` (sent as `expiresAt`; `CustomEventExpiresAt(t)` formats a `time.Time` as RFC 3339 with its offset) registers an ephemeral event: strictly in the future and at most 365 days ahead, else 400 `VALIDATION_ERROR` naming `expiresAt`. From that instant it reads `Status` "archived" (emits refused, never the latest version), its federation pushes stop (as when a registration is archived), and it is deleted 30 days later, unless a marketplace listing, a fork or a workflow run still names it (then it is kept archived); without `ExpiresAt` the registration is tenured (kept until it is archived). Re-registering a version with another lifetime is 409 `version_already_exists`. On Basic, an ephemeral version published (by `Register` or `Update` / `Publish`) while a tenured version of the event is live is 409 `ephemeral_publish_would_supersede_tenured`, nothing written. `ListCustomEventsParams.Lifetime` (`CustomEventLifetimeTenured` / `CustomEventLifetimeEphemeral`) filters the list; `RegisterCustomEventResult`, `CustomEventDetail` and `CustomEventSummary` gain `Lifetime` and `ExpiresAt`; `MarketplaceListingSummary`, `ForkMarketplaceResult` and `EventFederationPushSummary` gain `SourceExpiresAt` (the end of the publisher's event, or nil). `DryRun` sends `ExpiresAt` too (it takes `RegisterCustomEventInput`); its window is checked only for a version the organisation does not hold yet. A lifetime cannot be changed after registration (not in this release). Publishing a version that running workflow triggers do not fit is 409 `rules_would_stop` (`APIError.Details["rules"]` names them); `StopRules` on `RegisterCustomEventInput` and `UpdateCustomEventInput` publishes it all the same, and `RulesStopped` on the answers lists them. `WorkflowTrigger.Warnings` is what to check in a trigger you saved; `DryRunResult` gains `Sample` and `SampleErrors`.

**v1.29.0 changes** *(pending, not tagged; 2026-12-28, platformxe#37)*: additive. `Workflows.ListExecutions` and `Workflows.GetExecution` answer your workflow runs: why one did not complete (`WorkflowRunReasonCode`) and what became of each action (`WorkflowActionReasonCode`). `Workflows.RetryExecution` retries one that did not complete; the `ErrCodeRun…` constants say why nothing ran. `Workflows.ListHistory` answers what changed on a trigger, and who changed it. `Workflows.PutBundle` registers all of your app's rules from its code (`RuleDefinition`). An action in the answer of `Evaluate` has `ReasonCode` beside `Error`. An `APP_ACTION` has your own app do a step of a workflow: `AppActionRequest` is what your endpoint receives, `AppActionResponse` what it answers, and `EmitCustomEventInput.CausedBy` names the action that made your app emit. `EmitCustomEventInput.Subject` says what an event is about, and `WorkflowTrigger` has `CustomEventName` and `CustomEventMajor`, for a trigger on an event of your own (`event` in `Workflows.Create`). An API older than the release that carries the runs answers 404.

**v1.28.0 changes** *(pending, not tagged; 2026-12-27, plan limits set on the admin page)*: **Breaking at compile time for code that reads it:** `Registrations.DailyLimit` in the answer of the custom events health call is `*int` (it was `int`). The API answers null when the plan has no daily limit, which an `int` read as 0. `Limit` and `MonthlyLimit` beside it already were pointers: nil is no limit.

**v1.27.0 changes** *(pending, not tagged; 2026-12-27)*: your code still compiles.

- **Storage** (platformxe#86). `Storage.SignUpload` sends the type under the name the API reads (every call was a 400). New `Storage.SignUploadRequest`, which also takes the module and the entity, and `Storage.RegisterFile`. `RegisterURL` sends too little for the API to accept, and is deprecated. `UploadResult`, `BatchUploadResult`, `SignUploadResult` and `StorageFile` gain the fields the API sends; the ones it never sent are deprecated and stay empty. `UploadFile` is sent as `mimeType` and `content`.
- **Video** (platformxe#13). `client.Media` (`Probe`, `Ingest`, `GetIngest`) and `client.Streaming` (`Submit`, `GetAsset`). `Ingest` returns the job for a source that was refused too, with a nil error: read `Status`.
- **`Identity.DemoResolve`** (platformxe#14): the public demo lookup.
- **`AddParticipantInput.Rejoin`** (platformxe#31): brings back a participant who was removed from a thread.
- **Not sent twice.** A license refusal stops a fraud send that waits to be sent again (platformxe#135). An email with a stored file waits at least 65 seconds, and is sent again only after a 429 (platformxe#58). So is an upload, unless you call `Storage.UploadWithIdempotencyKey`; a batch waits 305 seconds. For these calls, and `RegisterFile`, no answer is an error, even with `FailOpen`.

**v1.26.0 changes** *(pending, not tagged; 2026-12-26, platformxe#58)*: additive, no code change. An entry of `"attachments"` in `Messaging.SendEmail` may be a stored file of your organisation's, `{"fileId": id, "filename": name}` (`filename` optional), for files too large to send in the request. The key needs `storage:read` too.

**v1.25.0 changes** *(pending, not tagged; 2026-12-25, what a screen checked, NO-DRIFT with types 3.30.0)*: additive. The `Fraud.Screen` answer has `complete` and `coverage`: no hits means clear only when `complete` is true. `ScreenRequest.RequireComplete` refuses a screen that could not be complete (503 `SCREENING_INCOMPLETE`, `ErrCodeScreeningIncomplete`, not sent again), and a lost call is then an error with `FailOpen` too. Also in v1.25.0 (2026-12-27, placeholder BVNs and NINs): `Tokenise` refuses a `TokenBVN` or `TokenNIN` whose 11 digits are all the same (`11111111111`) or run up or down, with 0 after 9 or 9 after 0 (`12345678901`, `98765432109`), with `ErrTokenValue`; `00000000001` is still taken. No token changes; the shared `testdata/token-vectors.json` gains the cases. `FraudCatalogField.PlainCode` (`plainCode`) decodes the event catalogue's own-code text fields, and `Format` may be `geohash6` (types 3.31.0).

**v1.24.0 changes** *(pending, not tagged; 2026-12-25, roles from a linked app, NO-DRIFT with types 3.29.0)*: additive. A member of a permission federation group chooses which roles the group may give in it, by name: `Permissions.AcceptFederationMembershipWithRoles`, `GetFederationAcceptedRoles`, `SetFederationAcceptedRoles` and `AcceptAnyFederationRole`. A nil list you send is none, never any: `AcceptAnyFederationRole` is the one call that opens the choice. `AcceptedRoles` on `FederationMember` and `FederationMemberResult` is nil for any role and empty for none. `PushFederationPermissions` waits at least 65 s, and now replaces and takes back what the group gave before; a line can say `ROLE_NOT_ACCEPTED`, `ROLE_NOT_FROM_GROUP` (the person keeps a role this group did not give) and `TakenBack`, and `RoleCreated` when the member had no role of that name. Accepting a membership, and reading or changing the accepted roles, is an error when the call was lost, with `FailOpen` too. `Permissions.ListAssignments`, `GetAssignment`, `SetAssignment` and `DeleteAssignment` list, give and take roles in your own organization. `RolesSyncedAt` on a group. `Fraud.Federation.Preview` and `Push` escape the group id, wait at least 65 s and are an error when no answer came, with `FailOpen` too. `Fraud.Federation.PushWithIdempotencyKey` sends a key; without one only a 429 is sent again.

**v1.23.0 changes** *(pending, not tagged; 2026-12-25, permission policies, NO-DRIFT with types 3.28.0)*: `Permissions.CheckWithAttributes(adminID, path, action, CheckAttributes{Resource, Actor, Context})` sends the attributes policy conditions read; `Check` sends none, as before. `Permissions.ListChangeLogs` decodes the answer: `ChangeLogListResponse{Logs, Pagination}` (it held `Items`, `Total`, `Page` and `Limit`, which the API never sent, so it was always empty). For the same reason `GetAuditLogs` answers `Logs` and `Pagination{Page, Limit, HasMore}`, `ExportAudit` has `Pagination` (not `PeriodStart`, `PeriodEnd`, `ExportedAt`), and `ShadowCheckResult` is `RemoteAllowed`, `LocalAllowed`, `Discrepancy`, `Source`. `PermissionChangeLog` has `ChangeType`, `BeforeState`, `AfterState`, `Reason` and `CreatedAt` in place of `Changes` and `Timestamp`, never sent either. **Permission federation** decodes what the API answers too: `ListFederationGroups` and `PushFederationPermissions` failed on every call; `FederationPullResult` and `FederationPushResult` hold `Results`, one entry for each member (and person): `TargetOrgID`, `ModulesCount` or `AdminID` and `AssignmentsCount`, `DurationMs`, `Error`; `FederationSync` has `OrganizationID`, `Direction`, `ModulesCount`, `AdminsCount`, `DurationMs`, `Error` and `CreatedAt`; `FederationRemoveResult` is `Removed`. **Roles and modules** too: `ListRoles`, `GetRoleCapabilities` and `GetRoleModulePermissions` failed on every call (the API answers a bare list); `SetRoleCapabilities` and `SetRoleModulePermissions` return the list that was sent (the API answers success alone; both held an empty result); `RegisterModule` decodes the module; `PermissionModule` has `Paths`, and `Actions` now holds actions. `ResolvedPermission.Conditions` is `[]ModuleCondition`: apply them when you evaluate locally, and note that `Resolve` holds no resource policies or relationships, so only `Check` gives the full answer. `RelationshipTuple` has `ObjectNamespace`, `SubjectNamespace` and `SubjectRelation`; `RelationshipListResponse.Pagination` and `RelationshipUpdateResult.Message` are new. Every id in a permissions path is escaped once, and an id of `.` or `..` is refused before any request (`ErrDotSegmentPath`). The relationship, audit and change-log lists and the export refuse an empty filter before any request (it read as no filter), and `PushFederationPermissions` is not sent again after a timeout or a 5xx. An answer cut off part-way is no longer sent again for a call that must be sent once (the model calls too).

**v1.22.0 changes** *(pending, not tagged; 2026-12-22, fraud pilot path, NO-DRIFT with types 3.27.0)*: additive. `LicenseView.Pilots` (`License.Get`) and `FraudLicensePosition.Pilots` (`Fraud.License`, `Fraud.Connect`): the organisation's own live pilot grants as `[]LicensePilotGrant{Plugin, EndsOn}` (`EndsOn` the last Lagos day, `YYYY-MM-DD`), packs before add-ons, empty when none; a pilot is never in `License.Plugins`. `ErrCodePilotRulesLocked` (409 from `Fraud.Rules.Transition` publishing a rule named after a pilot pack's or add-on's template: it runs in shadow only until the pack is validated).

**v1.20.0 changes** *(pending, not tagged; 2026-12-19, fraud event intake, NO-DRIFT with types 3.24.0)*: additive. `Fraud.IngestEvents` (`POST /api/v1/fraud/events`) and `Fraud.EventCatalog` (`GET /api/v1/fraud/event-catalog`), scope `fraud:ingest`, with their `FraudIntake*`, `FraudEvents*` and `FraudCatalog*` types; the license check in front of them, `Fraud.Connect` and `Fraud.License` (`GET /api/v1/fraud/license`), with `ClientConfig.FraudLicensee`, `FraudLicenseError` and its codes; `Tokenise`, `TokenKeyID`, `TokenType` and its constants, `ErrTokenKey`, `ErrTokenType` and `ErrTokenValue`. The module still has no dependencies.

**v1.19.0 changes** *(pending, not tagged; 2026-12-12, platformxe#44)*: **Breaking, deliberate:** `Domains.Add` takes `AddDomainInput{Domain, Provider, FromName}` (it took the domain alone and sent only `{"domain"}`, which the API has refused with 400 "provider is required" since before the method existed, so no call could succeed). `Provider` is `RESEND`, `SENDGRID` or `MAILGUN`; `FromName` is omitted when empty. The domain id is path-escaped in `Get` / `Delete` / `Verify`. The Terraform resource `platformxe_domains_sending` gains the required `email_provider`.

**v1.19.0 changes** *(pending, not tagged; 2026-11-24, sending-domain registration codes)*: `Domains.Add` (`POST /api/v1/domains`) now answers `ErrCodeDomainAlreadyRegistered` (409 `DOMAIN_ALREADY_REGISTERED`: the domain is already registered, by your organisation or another one; the message never says who holds it) and `ErrCodeDomainLimitReached` (503 `DOMAIN_LIMIT_REACHED`: no domain can be added at the moment; contact support). They replace 409 `CONFLICT` and a generic 502. *Behaviour change:* `DOMAIN_LIMIT_REACHED` joins the final codes (returned after one attempt; it was retried as any 503).

**v1.18.0 changes** *(released, tag `sdk-go/v1.18.0`; 2026-11-23, AI gateway P6, NO-DRIFT with types 3.20.0)*: `AiMessagesInput.Actors` (`map[string]AiToolActorsEntry`: `Ref`, `Permissions`, `Grant`; a nil `Permissions` is sent as `[]`), `ErrAiActorAndActors`.

**v1.17.0 changes** *(pending, not tagged; 2026-11-23, AI gateway P5, NO-DRIFT with types 3.19.0)*: `AiMessagesInput.Actor` (`AiToolActor`: `Ref`, `Permissions`, `Grant`; a nil `Permissions` is sent as `[]`, never null), `AiToolListItem.SourceApp` and `RequiredPermission`.

**v1.16.0 changes** *(pending, not tagged; 2026-11-22, AI gateway, NO-DRIFT with types 3.18.0)*: `Ai.Messages(AiMessagesInput)` (`POST /api/v1/ai/messages`), `AiTools.List()` (`GET /api/v1/ai/tools`), `AiCompleteInput.Toolsets` / `AiCompleteResult.ToolRuns` (`AiToolRunSummary`), the `AiProfileView` governance fields (`MaxEffort`, `AllowCaching`, `AllowStructuredOutput`, `FallbackModel`, `Toolsets`, `MaxToolTurns`, `EndUserFacing`, `AllowedDataClasses`, `StrictIDRedaction`), and `ErrCodeAiBudgetExceeded`, `ErrCodeAiRefused`, `ErrCodeAiToolsetDenied`, `ErrCodeAiToolFailed`, `ErrCodeAiLoopLimit`. *Behaviour change:* `AI_BUDGET_EXCEEDED` and `AI_TOOL_FAILED` join the final codes (returned after one attempt).

**v1.15.0 changes** *(pending, not tagged; 2026-11-22, Enterprise License)*: new `client.License.Get()` (`GET /api/v1/license`, scope `license:read`; `LicenseView{Edition{Plan, Source}, Bypass, License}`, `License` nil when no license covers the organisation). `ErrCodeLicenseRequired` (403 from `Fraud.Activate` after the licensing cut-over, no live license grant naming a fraud pack; its `billing` may be `LICENSED`) and `ErrCodeContactLicensing` (409 from `Issues.Create` for a plan-change request naming PRO or ENTERPRISE: sent to the licensing team as an issue, never a plan change; `Details["email"]` is the licensing address, `Details["id"]` the request, `Details["existing"]` true when an open one was answered). `Exports.Create` of `dataType` `invoices` also needs `billing:read` (403), and `Exports.Get` of one is 404 without it.

**v1.14.1 changes** *(pending, not tagged; 2026-11-22)*: docs and tests only, no behaviour change. `Workflows.Evaluate` / `EvaluateWithOptions` and `Events.Ingest` document `entityData` as your own parameters for the event (what the triggers' conditions and templates read; for a business event type PlatformXe defines no fields) and `eventType` as one of the values on [Workflow Event Types](https://docs.platformxe.com/services/workflows/event-types); the 400 for any other value, or an unknown entity type, never lists the values. `Evaluate` does not send a nil or empty map (`omitempty`; the route reads none); `Ingest` sends an empty map as `{}` and omits a nil one.

**v1.14.0 changes** *(pending, not tagged; 2026-11-20)*: Spec 03 PM-1 (2026-11-21): **Fix:** `DecideRequest` marshals to the body the decide routes read, `{subject: {id, kind}, action, resource: {kind, id?}, context?}` (it sent flat `subjectId` / `subjectKind` / `resourceKind`: every `Fraud.Decide` / `ShadowDecide` was a 400); the struct is unchanged. `ErrCodeCardNumberRefused` (400 `CARD_NUMBER_REFUSED`: card data in a decide request). `Pdf.Generate(GeneratePdfInput, ...*GeneratePdfCallOptions)` (`POST /api/v1/pdf/generate`, scope `pdf:generate`, 100/hr per key): `HTML` or `TemplateID` + `Data`, `GeneratePdfOptions` (size, orientation, margins, header / footer, filename, remote images, base64, URL lifetime); stored answer `FileID`, `PdfURL`, `ExpiresAt`, base64 answer `Content`, `ContentType`, both with `Size`, `Pages`, `GeneratedAt`. **Fix:** `Qr.GenerateBatchItems(QrBatchInput, ...*QrBatchCallOptions)` for `POST /api/v1/qr/batch` (scope `storage:upload`, 120/hr per key; the route did not exist before, so `GenerateBatch` was a 404): `BatchQRResult` gains `Items` (`QrBatchItemResult`: generated with `FileID` / `SignedURL` / `ExpiresAt`, or failed with `Error`), `TotalFailed`, `Zip`, `GeneratedAt`; `Results` and `Errors` were never sent and are Deprecated; `GenerateBatch(map)` is kept for the same route. New `Billing.ListInvoices(ListInvoicesParams)` / `GetInvoice(id)` (`GET /api/v1/billing/invoices` and `/{id}`, id path-escaped, scope `billing:read`; money as kobo strings). `IdempotencyKey` sends `x-idempotency-key`; without one, a 5xx or a transport failure on these POSTs is not re-sent. New codes `ErrCodeValidationError`, `ErrCodeForbidden`, `ErrCodeNotFound`, `ErrCodeTemplateNotFound`, `ErrCodeRenderTimeout`, `ErrCodePayloadTooLarge`, `ErrCodeOutputTooLarge`, `ErrCodeServiceDisabled`, `ErrCodeRateLimited`, `ErrCodeStorageUnavailable`, `ErrCodeRendererUnavailable`, `ErrCodeStorageFailed`.

**v1.13.0 changes** *(pending, not tagged; 2026-11-19)*: **Fix:** `Events.Replay` sends `fromTimestamp` / `toTimestamp`, the fields the route reads (it sent `from` / `to`: every replay was a 400); new `Events.ReplayTypes` also sends `eventTypes`; `EventReplayResult.Replayed` is the count the route answers (`ReplayedCount`, `SuccessCount`, `FailedCount` were never sent and are Deprecated). `EventSubscription.RestrictedEventTypes`. Fraud rules: `Rules.TransitionAtVersion` / `UpdateAtVersion` send `expectedVersion` (409 `ErrCodeVersionMismatch`), `Rules.ShadowReportForVersion` and `FraudRuleVersion`. New codes `ErrCodeRestrictedEventType` (400), `ErrCodeReservedSearchApp` (400), `ErrCodeFeedMissing` and `ErrCodeFeedNotRealtime` (409 on a publish). Subscription and rule ids are path-escaped. `Workflows.DryRun` posts `{entityData}` to `/api/v1/workflows/{id}` (it posted to a `/dry-run` path that does not exist: every call was a 404) and returns the route's result (`DryRunResult.WouldMatch`, `ConditionsEvaluated`, `ActionsWouldExecute`, `ActionsPreview`, `Validation`; `TriggerID`, `TriggerName`, `Matched` and `Actions` were never answered and are Deprecated); new `Workflows.DryRunEntityData`. `Storage.ReorderFiles` sends `PATCH` (it sent `POST`, which the route does not take). **Fix:** `Workflows.List` decodes `{triggers, pagination}` into `WorkflowListResponse.Triggers` / `Pagination` (it read `workflows`, which the route never answered, so the list was always empty; `Workflows` is Deprecated and filled from `Triggers`); `Create`, `Get`, `Update` and `Delete` decode the trigger under `trigger` (they decoded the top level, so the trigger came back empty and `Delete` said `Deleted: false` on success; `Delete` answers `Deleted: true` when the trigger was switched off). The workflow trigger id is path-escaped and an empty id returns `ErrWorkflowIDRequired` before any request. `DryRun` reads the context as Python does (a context whose every key is a trigger-context key (`eventType`, `entityType`, `entityId`, `entityData`, `payload`, `metadata`, `sourceApp`, `dryRun`, `organizationId`, `callerService`) and that carries an `entityData` (else `payload`) object sends that object; any other map is the entity data, sent whole) and fills the deprecated `TriggerID`, `Matched` and `Actions`. `Events.Ingest` sends a deprecated `payload` key as `entityData` when the map has none (the route reads `entityData` only, so the event data never reached a trigger) and never sends `payload`; `EmitEventResult` gains `EntityType` and `EntityID`. `Workflows.List` takes an optional `*WorkflowListOptions` (`Page`, `Limit`, `IsActive`, `TriggerType`, `EventType`: the route's query); `List()` still lists the first page (it could not reach page 2), and more than one option is an error. **Compile-time note:** the method's type is now variadic, so code that stores `client.Workflows.List` as a `func() (*WorkflowListResponse, error)` value, or an interface with `List() (...)`, must change; calls `List()` compile as before. Every request refuses a path with a `.` or `..` segment before it is sent (`ErrDotSegmentPath`): an id of `.` or `..` would address another route. `Workflows.Update` can now change `code`, `triggerType`, `eventType` and `entityType` (the PATCH route took none of them; a code in use is 409 `DUPLICATE`), and a `nil` map value clears a nullable field. Pairs with the Terraform provider 1.5.3, whose `go.mod` requires this version.

**v1.12.0 changes** *(released, tag `sdk-go/v1.12.0`; 2026-11-18)*: `Identity.ResolveRequest(IdentityResolveRequest)` sends the route's body with the required `purpose` (1 to 200 characters; the API answers 400 without it since 2026-11-18). The key must name the `identity:resolve` scope: a key of an organisation with no scopes or `*` is answered 403. `Identity.Resolve` is Deprecated: it has no purpose, so the API answers every call 400; it now sends the route's field names (`type`, `consent.granted`, `consent.reference`) where it sent `identifierType` / `consentRef`. `IdentityResolveResult` gains `Identifiers`, `Profile`, `Confidence`, `Provider`, `ResolvedAt` and `Outcome` (`found`, `not_found` billed, `provider_down` not billed); `LinkedIdentifiers` and `Metadata` were never returned and are Deprecated. Also `Identity.VerifyBusiness` (2026-11-13). Pairs with a `@caldera/platformxe-types` minor adding `IdentityResolveRequest.purpose` and the `outcome` field. Custom-events federation: `EventFederationGroupSummary.CreatedBy` and `EventFederationPushSummary.PushedBy` are `*string` (breaking at compile time for code that reads them as `string`): the API shows the actor labels (`createdBy`, `pushedBy`, `unpushedBy`) only to their own organisation (the group owner; the push's source) and null to every other member.

**Fix:** `Fraud.Rules.Publish` and `Archive` post to `/api/v1/fraud/rules/:id/transition` with `{"target": ...}` (they posted to `/publish` and `/archive`, which do not exist: every call was a 404). New `Fraud.Rules.Transition(id, target)`, `Draft`, `Shadow`, the `FraudRuleStatus*` constants and `FraudRuleTransitions` (a draft rule goes to shadow before it can be published), and `Fraud.Rules.ShadowReport(id, from, to)`. **Fix:** `IdentityLookupResult` has the lookup route's real shape (`Found`, the identifier fields, `PhoneNumbers`, `Profile`, `Raw.Provider`, `Attempted`, `Outcome`, `NotFound`, `NotFoundBy`); its `Type` / `Value` / `Data` / `Timestamp` were never returned and are Deprecated. New fixed-storage category registry and settings: `Documents.ListCategories`, `CreateCategory`, `UpdateCategory`, `DeactivateCategory`, `GetSettings`, `UpdateSettings`. Error codes `ErrCodeReplayInProgress` (409 from `Identity.Dlq.Replay`), `ErrCodeInternalError` (a replay that did not complete; the row stays unreplayed) and `ErrCodeCaseAtMlroStage` (409 from `Fraud.Cases.Transition`). `RasterizePdfInput.PdfBase64` documents the real limit: the 4.5 MB request body, about 3.3 MB of PDF.

**v1.11.0 changes** *(released — tag `sdk-go/v1.11.0`, 2026-11-08)*: `Permissions.CheckBatch` decodes the bare array the route answers into `Results` (it decoded `{"results": [...]}`, so `Results` was always empty), and still reads an object with `results`. `BatchCheckResult` gains `Source` and `RoleID`. No signature change.

**v1.9.0 changes** *(released)*: `Fraud.Activate(idempotencyKey)` turns the Detection Pack addon on for the key's own organisation (`POST /api/v1/fraud/activate`, scope `fraud:manage`); `Fraud.Terms.Status()` now answers `detectionPackEnabled` / `detectionPackEnabledAt`, also before the pack is on. Pairs with `@caldera/platformxe-types` 3.10.0.

**v1.8.0 changes** *(pending — tag `sdk-go/v1.8.0`)*: `Identity.VerifyRequest(IdentityVerifyRequest)` sends `matchAgainst.dateOfBirth` and `supporting.nin` (the holder's 11-digit NIN, `PASSPORT` only; any other type is a 400), which a Nigerian passport check needs. `Identity.Verify` now sends the route's real body `{ type, value, matchAgainst }`; it used to send `identifierType` and flat names, which the API answered 400. `IdentityVerifyResult` gains `Profile`, `Provider` and `AttemptedProviders`; `MatchDetails` was never returned and is Deprecated. Pairs with `@caldera/platformxe-types` 3.9.0.

**v1.7.2 changes** *(pending — tag `sdk-go/v1.7.2` cut on merge; first release under `github.com/calderaxe/platformxe-go`)*: response shapes corrected to what the API returns, with no signature change. `Identity.Providers()` entries carry `Healthy` (the API never sent `status` / `lastChecked` / `responseTime`; those stay as Deprecated). `Events.CreateSubscription` decodes `{ subscription, secret }`, so `ID` is set and `Secret` carries the one-time signing secret. `Events.ListSubscriptions` reads `Items` / `Total`, and the Deprecated `Subscriptions` is filled from them. `Permissions.ListOverrides` decodes the bare array the API returns; it used to fail on every call. Federation members carry `ID` / `GroupID`.

**v1.7.1 changes:** a redirect is followed only to the same scheme, host and port as the request (at most 3 hops); any other redirect is returned to the caller as the 3xx `*APIError`. Go's default policy forwarded the `x-api-key` header to a cross-host redirect target (it strips only `Authorization` / `Cookie`). No API shape change.

**v1.7.0 changes:** `client.Ai` / `client.Vision`; `*APIError` gains `Details` and `RetryAfter`; a 429 `AI_QUOTA_EXCEEDED` is returned after one attempt (every other 429 is still retried).

**v1.6.0 behaviour changes** (released with the `sdk-go/v1.6.0` tag, cut on merge):

- Any non-2xx response is an `*APIError`. Before, a non-2xx whose body was not a `{"success": false}` envelope (for example a 5xx `{"error": "..."}`) came back as data with a `nil` error, and a non-JSON body surfaced as an unmarshal error.
- A `POST`/`PATCH` `500` is no longer retried, and neither is a 5xx other than `500`/`502`/`503`/`504`. `429` and `502`/`503`/`504` are retried for every method.
- `FailOpen` covers transport failures only: a retried HTTP error status still failing after the last retry returns the `*APIError`.
- `DisableRetries: true` configures a single attempt (`Retries: 0` means the default of 2).

## Distribution

The Go SDK is hosted at `github.com/calderaxe/platformxe-go`. The source of truth lives in the PlatformXe monorepo at `packages/sdk-go/` and is mirrored to GitHub on every `sdk-go/v*` tag push so `go get …@v<semver>` resolves directly through the Go module proxy.

```bash
go get github.com/calderaxe/platformxe-go@v1.7.1
```

```go
import px "github.com/calderaxe/platformxe-go"
```

## Documentation

- **API reference + per-domain SDK guides:** [docs.platformxe.com](https://docs.platformxe.com)
- **Go reference:** [pkg.go.dev/github.com/calderaxe/platformxe-go](https://pkg.go.dev/github.com/calderaxe/platformxe-go)
- **OpenAPI 3.1 spec:** `https://platformxe.com/api/docs/openapi.json`
- **Status + incidents:** [status.platformxe.com](https://status.platformxe.com)

## License

Proprietary — © 2026 Caldera Technologies Ltd. All rights reserved.
