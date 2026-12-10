# Access keys for Garuda Teams and Garuda Harness

Garuda Engine's open-source capabilities remain free under Apache-2.0. Garuda Teams
and Garuda Harness are in early access, by invitation, and are unlocked with
an **access key** issued by Garuda.

An access key enables its named products; it is not evidence of commercial production acceptance. The planned Knowledge Base is a separate approval-based subscription, not bundled with Teams or Harness. See [editions and availability](EDITIONS.md).

## Getting and entering a key

1. Ask for access at contact@getgaruda.in.
2. Garuda sends you a key that starts with `glk1.`. It names the products it
   unlocks and the date it expires.
3. Enter it in the dashboard (**Upgrade → Garuda Teams → Enter access key**),
   or on the command line:

   ```bash
   garuda license activate -      # paste the key, then press Enter
   garuda license status
   ```

The key is stored in `~/.garuda/license.key` (readable only by you). To set
it on a server instead, use the `GARUDA_LICENSE` environment variable, which
takes precedence over the stored key. `garuda license remove` deletes the
stored key.

## What the dashboard shows

| Situation | Sidebar badge | Product page |
| :--- | :--- | :--- |
| No key | Locked | What the product does, **Enter access key**, **Request access** |
| Key unlocks the product | Active | Who it was issued to, seats, expiry and days left, a link to your Teams or Harness if the key includes one |
| Key for the other product only | Locked | Says your key does not include this product |
| Key expired | Expired | When it expired, and how to get a new one |

**Compare plans** lists what the free engine includes and what Teams and
Harness add.

## Privacy and checking

- A key is checked on your machine against public keys built into this
  release. Nothing is sent to Garuda, and no network connection is needed.
- The API (`GET /api/v1/dashboard/license`) and the CLI report what a key
  unlocks and when it expires; they never return the key itself.
- A key that has been changed in any way, was signed by anyone other than
  Garuda, has expired or is not valid yet is refused with a plain reason.

## API

| Method | Path | Body | Result |
| :--- | :--- | :--- | :--- |
| GET | `/api/v1/dashboard/license` | | The current status |
| POST | `/api/v1/dashboard/license` | `{"key": "glk1..."}` | Checks and stores the key; 400 with the reason if it is refused |
| DELETE | `/api/v1/dashboard/license` | | Removes the stored key |

POST and DELETE return 409 when the key is set by `GARUDA_LICENSE`. All three
need a signed-in dashboard session.

Status fields: `state` (`none`, `active`, `expired`, `invalid`), `message`,
`licensee`, `email`, `products`, `seats`, `teams_url`, `harness_url`,
`issued_at`, `expires_at`, `days_left`, `source` (`env` or `file`) and
`can_change`.
