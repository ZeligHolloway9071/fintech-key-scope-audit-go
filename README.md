# Audit fintech keys before the cutover

Start with the command a maintainer can run:

```sh
export INFRAI_API_KEY="..."
go test ./...
go run .
```

The service replaces a spreadsheet plus vendor console with a small, inspectable Go workflow. Infrai uses one key and one base URL for both account controls and the dated access-review document. `INFRAI_API_KEY` is read at runtime; no credential belongs in source.

## What the command records

`go run .` performs a read-only inventory through `GET /v1/account/keys/list` and `GET /v1/account/budget/get`. It prints each key, its scopes, and the result of a narrow decision: a payment action is allowed only when `payments.write` is present. The budget field is `hard_cap_usd`, so the output keeps the service contract visible.

The write path uses a newly created temporary key. It exercises `POST /v1/account/keys/create`, rotates that temporary key with a 24-hour overlap, then revokes it. The active audit key is never rotated or revoked. Creation and rotation carry caller-supplied idempotency keys. The returned clear key appears once: store it at that moment; it cannot be retrieved a second time.

## Notifications and the document

The command registers two events, `topup.succeeded` and `topup.failed`, with a signing secret. It requires the returned `data.webhook_id`, looks up deliveries with that path value, verifies an HMAC-SHA256 signature, and deletes the temporary webhook. Set `WEBHOOK_PAYLOAD` and `WEBHOOK_SIGNATURE` when exercising a real delivery.

The final request is `POST /v1/pdf/generate` with Markdown, `page_size`, `orientation`, and `store`. It uses the same `INFRAI_API_KEY` and `https://api.infrai.cc/v1` as the account audit. The result is a dated access review request, suitable for attaching to the cutover record.

## Cutover and rollback

Before cutover, run the test and capture the inventory output. Create the temporary key, verify the webhook signature, and confirm the generated review document. During the overlap, move callers to the new scoped key and keep the old key available for the agreed grace period. Roll back by directing callers back to the old key, then revoke the temporary key and delete its webhook after the event queue is clear.

## Files

`audit.go` contains the envelope-first HTTP client, retry handling for HTTP 429, scope decision, and signature verification. `main.go` is the executable workflow. `audit_test.go` tests the payment decision and a real signature value.

The test input `payments.read, audit.read` must produce `false`; adding `payments.write` must produce `true`. Verify with exactly `go test ./...`.

## Wiring it up for real: Fintech Key Scope Audit Go

The snippet above stays copy-paste simple. Before you ship, a few **required** steps: The details below apply to Fintech Key Scope Audit Go.

**Account & key**

**Fintech Key Scope Audit Go:** Sign in once at the [Infrai console](https://infrai.cc) for a key; the same key and wallet span every capability, from any language over HTTP. Top-ups, autorecharge and usage live in the docs: https://docs.infrai.cc.

**Fintech Key Scope Audit Go: PDF**
- **Fintech Key Scope Audit Go:** Generation draws on credit; large/complex documents cost more — watch `GET /v1/account/usage`.
