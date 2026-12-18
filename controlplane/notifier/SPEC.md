# Notifier specification

**Version:** 0.1.1 · **Status:** draft · **Decisions:** D-079, D-139, D-146, D-191, D-241, D-242, D-252, D-264. Also D-394, D-487, D-521, D-528, D-568, D-602, D-652, D-674, D-700 to D-729, D-734
**Implementation plan:** `docs/design/build-plan.md`: P5c for the link mails. The slices of the events add the rest.

The notifier informs people and other systems about changes in Konfidence.
It sends mails and webhooks, and it decides nothing about a rollout.
Read this spec before you add an event, a mail, or a setting of a person.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/notifier`.
"The core" means `konfidence.cloud/controlplane/core`. It owns every table that this spec names.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Event | A fact that the core records when something changes, such as a new release. |
| Event type | The name of a kind of event, such as `cloud.konfidence.release.created`. |
| Endpoint | A URL of an organisation that receives webhooks. It has a secret and a filter. |
| Webhook delivery | One attempt to send one event to one endpoint. Below, "delivery" always means a webhook delivery. |
| Link mail | A mail that carries a link of the issuer: an invite or a reset (D-487). |
| Notice | A mail to one person about one event. |
| Notice setting | The choice of one person to get notices of one event type, or none. |
| Mail server | The SMTP relay in the section `notifier` of the configuration file. |
| Log | The record of mails and deliveries of the last 2 days. |

## 3. The core records, and the notifier only sends

```text
change in the core ──tx──► event row
                      ├──► one DeliverWebhook job per matching endpoint ──► webhooks queue
                      └──► one SendNotice job per person who wants it ─────► mails queue
issuer creates a link ──► core encrypts a mail token ──► SendLinkMail job ──► mails queue

notifier ──1── GetMail or GetDelivery(lease) ──► core: recipient, content, ciphertext
         ──2── Decrypt or SignDelivery(lease) ──► core ──► keyring: link token, or signature
         ──3── SMTP to the mail server, or HTTPS POST to the endpoint
         ──4── FinishMail or FinishDelivery(lease, outcome) ──► core writes the log
```

- The notifier MUST only open connections to the core, the mail server, and endpoints. It serves nothing (D-700).
- The core MUST choose every recipient and every endpoint. The notifier MUST NOT read a table.
- The core MUST create the event and its jobs in the transaction of the change (D-701).

## 4. The catalog declares three kinds on two queues

| Kind | Queue | Timeout | Attempts | Priority | Right |
| --- | --- | --- | --- | --- | --- |
| `SendLinkMail` | `mails` | 30 s | 10 | Interactive | `organisation.edit` |
| `SendNotice` | `mails` | 30 s | 10 | Normal | `organisation.edit` |
| `DeliverWebhook` | `webhooks` | 30 s | 1 | Normal | `webhook.edit` |

- The notifier MUST own both queues. A slow endpoint never delays an invite (D-702).
- Each kind MUST carry one ID only: the mail or the delivery (D-241).
- A link mail of a superadmin MUST carry no organisation. Only superadmins see its job (D-252).
- `DeliverWebhook` MUST have one attempt. A lease expiry then ends the delivery as failed, and it never repeats (D-703).
- D-242 sets 30 s and 10 attempts for mails.

## 5. Every event belongs to an organisation

```json
{
  "specversion": "1.0",
  "id": "evt_01JFXA9Q3Z8M2V6K4T7N5R1B0C",
  "source": "https://konfidence.example.com/acme-k7q2m",
  "type": "cloud.konfidence.release.created",
  "subject": "projects/shop-p3x9/applications/checkout-a1b2/releases/42",
  "time": "2026-12-18T10:15:00Z",
  "datacontenttype": "application/json",
  "data": { "release": { "...": "the public API message of the release" } }
}
```

- An event MUST follow CloudEvents 1.0 in structured mode (D-704).
- `type` MUST be `cloud.konfidence.<noun>.<verb in the past>`. It carries no version (D-704).
- `data` MUST hold the public API message of the subject at the time of the event (D-705).
- `data` MUST follow the compatibility rules of the public API spec §15.
- `source` MUST be the URL of the organisation in the UI. `subject` MUST name the resource below it.
- `id` MUST be `evt_` plus a UUIDv7, in the encoding of public API spec §6.
- Every event MUST belong to one organisation. It MAY also belong to a project (D-706).
- The core MUST keep an event for 2 days, and delete it afterwards (D-707).

### 5.1 The catalogue lists every event type

| Event type | Scope | Notice to, on by default | Source |
| --- | --- | --- | --- |
| `release.created` | project | none | R-040 |
| `build.failed` | project | the person who pushed the commit | |
| `bundle.done` | project | none | R-040, D-528 |
| `promotion.started` | project | none | D-107 |
| `promotion.succeeded` | project | none | D-107 |
| `promotion.failed` | project | the person who started it | D-107 |
| `rollback.started` | project | none | D-107 |
| `ring.accepted` | project | none | D-417 |
| `approval.requested` | project | every approver | D-092, D-096 |
| `approval.granted` | project | the person who asked | |
| `approval.rejected` | project | the person who asked | |
| `gate.failed` | project | the person who started the promotion | D-023 |
| `gate.overridden` | project | none | D-381 |
| `landscape.offline` | project | none | D-043 |
| `landscape.drifted` | project | none | D-023 |
| `repository.failing` | project | the administrators of the project | D-521 |
| `repository.recovered` | project | none | D-521 |
| `member.invited` | organisation | none | |
| `member.joined` | organisation | none | |
| `member.signed_in` | organisation | none | |
| `member.removed` | organisation | none | |
| `role.granted` | organisation | the person who got the role | |
| `role.revoked` | organisation | the person who lost the role | |
| `project.created` | organisation | none | |
| `project.deleted` | organisation | none | |
| `settings.changed` | organisation | none | sign-in, single sign-on, and mail recipients |

The table omits the prefix `cloud.konfidence.`. D-708 fixes the catalogue.

- The slice that builds the subject of an event MUST build its event. Version 0.1.1 builds none.
- `member.joined` MUST mean the first login of a member in the organisation.
- `member.signed_in` MUST mean every later login (D-709).
- An event of the organisation MUST reach only endpoints and administrators, never other members.
- The spec of each area MUST name the message in `data`.

## 6. An administrator manages the endpoints of the organisation

| Field | Rule |
| --- | --- |
| URL | `https`, or `http` only to an allowed address (section 8). At most 2048 characters. |
| Event types | one or more of section 5.1 |
| Projects | empty for every project, or a list of projects of the organisation |
| Secret | `whsec_` plus 32 random bytes in base64 |
| Description | optional, at most 200 characters |

- Only holders of `webhook.edit` on the organisation MUST see or change endpoints and their log (D-710).
- `webhook.edit` MUST belong to the catalogue of the access model, at the scope of the organisation.
- The built-in role Administrator MUST hold `webhook.edit`. No other built-in role holds it.
- The core MUST create the secret, and MUST show it once, when it creates or rotates it.
- The core MUST store the secret only as ciphertext of the keyring purpose `WEBHOOK_SECRET` (D-711).
- The context of that ciphertext MUST be the ID of the endpoint.
- "Rotate secret" MUST replace the secret at once. Version 0.1.1 signs with one secret only.
- An endpoint MUST receive an event only when its types and its projects match.

## 7. The notifier delivers each webhook at most once

```http
POST /hooks/konfidence HTTP/1.1
Host: ci.example.com
Content-Type: application/cloudevents+json
User-Agent: Konfidence-Notifier/0.1.0
webhook-id: evt_01JFXA9Q3Z8M2V6K4T7N5R1B0C
webhook-timestamp: 1797588900
webhook-signature: v1,K5oZfzN95Z9UVu1EsfQmfVNQhnkZ2pj9o9NDN/H/pI4=

{"specversion":"1.0","id":"evt_01JFXA9Q3Z8M2V6K4T7N5R1B0C", ...}
```

- A delivery MUST follow Standard Webhooks 1.0 with the symmetric signature `v1` (D-712).
- The signature MUST be HMAC-SHA-256 over `<webhook-id>.<webhook-timestamp>.<body>`, with the decoded secret.
- The keyring MUST compute the signature through `HmacWithSecret`. The notifier never holds the secret (D-734).
- `webhook-id` MUST be the ID of the event, so a receiver drops a second copy.
- The notifier MUST wait at most 10 s for an answer (D-713).
- Only a status of `2xx` MUST count as success. A redirect MUST count as failure.
- The notifier MUST NOT retry. A failed delivery stays failed until a person redelivers it (D-703).
- "Redeliver" MUST create a new delivery of the same event, with a new timestamp and the same `webhook-id`.
- An endpoint whose last delivery failed MUST show "failing" in the UI. The core MUST NOT turn it off.
- Every failed delivery MUST create one notice to the administrators, at most one per endpoint and hour.

### 7.1 The log shows each delivery like GitHub does

| Kept for 2 days | Limit |
| --- | --- |
| request headers and body | 64 KiB per body, marked when cut |
| response status, headers, and body | 64 KiB per body, marked when cut |
| start, duration, and outcome | none |
| the public error text, such as "the address is not allowed" | 2 KiB (D-267) |

- The core MUST keep the log of a delivery for 2 days, and delete it afterwards (D-714).
- The notifier MUST NOT read more than 64 KiB of a response body.
- The log MUST hide the value of the header `Authorization`.
- A waiting gate MUST link to the failed delivery that its event got, such as `bundle.done` (D-715).

## 8. The notifier refuses internal addresses

| Range | Refused |
| --- | --- |
| `127.0.0.0/8`, `::1/128` | always, unless `allowedCIDRs` lists it |
| `169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254` | always, also with `allowedCIDRs` |
| `0.0.0.0/8`, `::/128`, multicast, and broadcast | always |
| `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7` | only with `refusePrivate: true` |

- The notifier MUST resolve the host, check every address, and connect only to a checked address (D-716).
- The notifier MUST NOT use a proxy from the environment for webhooks.
- `http` MUST work only when the address lies in `allowedCIDRs`. Every other URL needs `https`.
- A refused address MUST fail the delivery with a public error text that names the rule.
- The core MUST check the URL by the same rules when an administrator saves it.
- On-premises targets live in private ranges, so they work by default (D-716).

## 9. The configuration file names the mail server

```yaml
notifier:
  mail:
    host: smtp.example.com
    port: 587
    tls: auto
    username: ${SMTP_USERNAME:-}
    passwordFile: /secrets/smtp/password
    from: "Konfidence <konfidence@example.com>"
  webhooks:
    refusePrivate: false
    allowedCIDRs: []
```

| Key | Rule |
| --- | --- |
| `mail.host` | empty means no mail server |
| `mail.port` | default 587 |
| `mail.tls` | `auto` uses STARTTLS when offered. `starttls` requires it, `implicit` speaks TLS from the start, and `none` never uses TLS. Default `auto`. |
| `mail.username` | optional. Without it, the notifier sends without login. |
| `mail.password`, `mail.passwordFile` | optional. Both together MUST stop the start. |
| `mail.from` | required when `mail.host` is set |

- The mail server MUST live in the configuration file, never in the database (D-717).
- A value MAY come from the environment through `${NAME}` (runtime spec §11.1), or from a file through `passwordFile`.
- The notifier MUST read `passwordFile` again for each connection, so a rotated secret works without a restart.
- The notifier MUST NOT require TLS or a login, because many on-premises relays offer neither (D-718).
- `konfidence config validate` MUST check this section like every other one.

## 10. A link mail carries a token of its own

```text
issuer: invite or reset ──► core: link row with two token hashes
   ├── UI token  ──────────────► shown to the person who created the link (D-394)
   └── mail token ──Encrypt(LINK_MAIL, context = link ID)──► ciphertext in the mail row
notifier ──► Decrypt through the core ──► mail with the link ──► core deletes the ciphertext
```

- The core MUST create a second token for the mail, and store only its hash and its ciphertext (D-719).
- The ciphertext MUST use the keyring purpose `LINK_MAIL`, with the ID of the link as context.
- The core MUST delete the ciphertext when the mail finishes, the link is used, or the link expires.
- Both tokens MUST end the link. The first one used wins.
- Only the mail token MUST mark the address as verified. The UI token verifies nothing (D-674, D-720).
- The UI MUST keep showing the link to its creator. With a mail server it adds "Also sent by e-mail to <address>" (D-721).
- Without a mail server, the notifier MUST finish the mail as "not sent: no mail server". The UI then shows that text.
- After 10 failed attempts, the UI MUST show "not delivered" on the link. The link still works.
- An answer `250` of the mail server MUST count as delivered. Version 0.1.1 reads no bounces.

| Mail | Sent to | Expires |
| --- | --- | --- |
| Invite to an organisation | the invited address | 7 days (D-648) |
| Invite as a superadmin | the invited address | 24 hours (D-647) |
| Reset of a member | the address of the member | as the issuer spec §8 sets |
| Reset of a superadmin | the address of the superadmin | 24 hours (D-605) |
| Test mail | the superadmin who pressed "Send test mail" | none |

- A person MUST NOT be able to turn off a link mail.
- "Send test mail" MUST show the answer of the mail server, or its error, to the superadmin (D-722).

### 10.1 Every mail looks the same

- A mail MUST hold a plain text part and an HTML part (D-723).
- The HTML part MUST embed the logo of Konfidence as an inline PNG. It MUST NOT load anything remote.
- A mail MUST NOT carry a tracking pixel or a tracked link.
- Every link MUST start with `publicURL` (D-602).
- Version 0.1.1 MUST send English only, from templates compiled into the binary.
- The Figma page "Mails" shows each mail. The templates follow it.

### 10.2 The mail log holds no content

| Kept for 2 days | Who sees it |
| --- | --- |
| recipient, kind, start, outcome, and answer of the mail server | holders of `organisation.edit` for mails of their organisation |
| the same | superadmins for mails without an organisation |

- The log MUST NOT hold the subject or the body, because a link mail carries the token.
- A log line MUST hold only the ID of the mail and the domain of the recipient (D-652).

## 11. Each person chooses the notices

- A person MUST manage notice settings in the personal menu (D-724).
- A notice setting MUST be one switch per event type. The column "Notice to" of section 5.1 sets the default.
- A person MUST be able to mute one project. A muted project sends that person no notice.
- A person MUST be able to turn off every notice, including those that need them.
- The core MUST pick the recipients in the transaction of the event, from the settings.
- `GetMail` MUST check the right of the person again, because rights change between event and mail.
- Without `project.read` on the project, the notifier MUST finish the notice as "skipped".
- Version 0.1.1 sends each notice at once. It sends no digest.

## 12. NotifierService serves the notifier only

```proto
package konfidence.internal.notifier.v1;

service NotifierService {
  rpc GetMail(GetMailRequest) returns (GetMailResponse);
  rpc FinishMail(FinishMailRequest) returns (FinishMailResponse);
  rpc GetDelivery(GetDeliveryRequest) returns (GetDeliveryResponse);
  rpc FinishDelivery(FinishDeliveryRequest) returns (FinishDeliveryResponse);
  rpc Decrypt(DecryptRequest) returns (DecryptResponse);
  rpc SignDelivery(SignDeliveryRequest) returns (SignDeliveryResponse);
}
```

- Every method MUST take the lease token of the job (internal API spec §6).
- `GetMail` MUST return the recipient, the template, its values, and the ciphertext of a link mail.
- `GetDelivery` MUST return the URL and the body. It MUST NOT return the secret or its ciphertext.
- `Decrypt` MUST forward only the ciphertext of the mail of the job. Other ciphertexts MUST get `permission_denied`.
- `SignDelivery` MUST take a timestamp and return the header `webhook-signature` for the body of the job.
- The core MUST sign through `HmacWithSecret` with the secret of the endpoint of the job (D-734).
- `FinishMail` and `FinishDelivery` MUST write the log and complete the job in one transaction.

| Component service | Finishing method | Job kind |
| --- | --- | --- |
| `NotifierService` | `FinishMail` | `SendLinkMail`, `SendNotice` |
| `NotifierService` | `FinishDelivery` | `DeliverWebhook` |

The keyring gains two purposes of AES-256-GCM.

| Purpose | Scopes | The core calls for the notifier |
| --- | --- | --- |
| `LINK_MAIL` | the installation | `Decrypt`, for the mail of its job |
| `WEBHOOK_SECRET` | each organisation | `HmacWithSecret`, for the endpoint of its job |

- `EncryptRequest` and `HmacWithSecret` MUST carry `organisation_id` for `WEBHOOK_SECRET`.

Three other specs change in the slice that needs the change: keyring, internal API, and access model.
P5c adds `LINK_MAIL` and the rows of `NotifierService`.
The slice of endpoints adds `WEBHOOK_SECRET` and `webhook.edit`.

## 13. Conformance is tested through outcomes

Each test guards an outcome that a user notices (TC-39).
The tests use `tools/mailsink`, a Go SMTP server that lists received mails over HTTP.
They use a local HTTPS receiver instead of a real endpoint.

| Test | Outcome |
| --- | --- |
| an administrator invites an address, with a mail server | the mail arrives, its link opens the invite, and the address counts as verified |
| an endpoint answers `500` to `release.created`, and an administrator presses "Redeliver" | the receiver gets the event twice, with the same `webhook-id` and a valid signature |
| an endpoint points at `169.254.169.254` | the delivery fails with the rule in the log, and no request leaves |

- The Playwright flow of P4a MUST read the invite from `tools/mailsink` instead of the UI.
- The slice of each event adds its own outcome test.

## 14. The notifier changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| add an event type | yes | Add it to section 5.1, its notice default, and its message. |
| change the `data` of an event | as the public API allows | Follow public API spec §15. |
| remove an event type | no | Deprecate it, keep sending it for three minor versions, then remove it. |
| change a mail template | yes | Change the template and its Figma frame together. |
| change the mail server | yes | Change the configuration file and restart. A new `passwordFile` needs no restart. |

## 15. Version 0.1.1 does not cover these cases

- Chat. A team connects chat through an endpoint and an adapter of its own (D-139).
- Proof of the sender through a token of the issuer on webhooks. It comes later, per endpoint.
- The audit log (Q-398). `member.signed_in` is no audit record.
- Automatic retries, and turning off an endpoint after `410 Gone`.
- Asymmetric signatures and two secrets during a rotation.
- Bounces, a mail server per organisation, and mails in other languages.
- Digests of notices.
- Approval from a mail or a chat message. An approval needs the statement of a person (D-485).

## Appendix A. Example: a receiver checks a delivery

```go
func verify(secret []byte, id, ts string, body []byte, header string) bool {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	want := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
	for _, sig := range strings.Fields(header) {
		if hmac.Equal([]byte(sig), []byte(want)) {
			return true
		}
	}
	return false
}
```
