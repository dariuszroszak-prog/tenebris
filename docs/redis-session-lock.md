# Redis Session Lock

Contract for the single active character session in Redis.

This document follows the three-tier split and the backend-authority rules in `12_Development_Rules.md`, `15_Decisions_Log.md` (Backend-Authoritative Inventory & Session Locking), `16_Unreal_Vertical_Slice_Plan.md`, and `character-snapshot-idempotency.md`. It matches the auth and character skeletons in `backend/internal/auth/` and `backend/internal/character/`.

It is the data contract for a later implementation. It does not add routes or Redis schema by itself.

PostgreSQL remains the store for the character snapshot and the idempotency record. Redis holds the live lock and, separately, short-lived join tokens. The UE client never opens either store and never calls these routes. The dedicated server is the caller. The backend accepts a lock change only after the checks in this contract.

---

# Purpose

One character has one live session. The lock is the guard against two simultaneous entries, against two writers duplicating inventory or currency, and against a race when the character moves between dedicated servers or instances.

While the lock exists:

- A second join for that `character_id` does not receive a writable session.
- Snapshot saves, loot, and later critical writes (`trade`, `craft`, `zone_transfer`) run only for the lock owner.
- A second dedicated server or instance does not become the owner beside the first.

The vertical slice runs one zone, Radiant Reach Borderlands, on one dedicated server. The lock still records `server_id` so a second process cannot take the character while the first session is live. A later zone or instance change keeps this one key. It does not create a second lock. The new process becomes `server_id` only through a later handoff that updates that field for the same `session_id` after the previous server's snapshot has committed. Until that handoff exists, a different `server_id` fails acquire, heartbeat, release, and save.

A crashed or disconnected owner stops heartbeating. The key expires on its TTL. The last committed snapshot stays in PostgreSQL. A new session may then acquire the lock. Combat results that never committed stay uncommitted.

---

# Key and value

Lock key:

```text
session:lock:character:{character_id}
```

One key per character. The value is a Redis hash.

| Field | Meaning |
| --- | --- |
| `session_id` | UUID issued by the backend when this ownership term starts. The dedicated server stores it in memory and sends it back. |
| `server_id` | Opaque id of the dedicated server process, or of a future instance process, that hosts the character. Non-empty, at most 128 bytes. |
| `account_id` | Account on the verified join token. Must be the account that owns the character. |
| `fence` | Monotonic version of the ownership term. Integer, copied from the fence counter at acquire. |
| `acquired_at` | Unix time in milliseconds when this term started. |
| `renewed_at` | Unix time in milliseconds of the last successful acquire or heartbeat. |
| `join_token_hash` | SHA-256 of the join token that created this term. Used so a lost acquire response can be retried with the same token. The raw token is not stored in this hash. |

Fence counter, no TTL, not deleted on release:

```text
session:fence:character:{character_id}
```

The counter survives expiry so the next term receives a new `fence`. A delayed request from the previous term still carries the old `fence` and fails the owner check.

Join tokens themselves stay in the auth store described by `backend/internal/auth`. This lock stores only the hash above.

## TTL and heartbeat

| Parameter | Value |
| --- | --- |
| Lock TTL | 60 seconds |
| Heartbeat interval | 20 seconds |

The owner sends a heartbeat at least every 20 seconds. Each accepted acquire or heartbeat sets the key TTL to 60 seconds and writes `renewed_at`. If the backend accepts no owner operation for 60 seconds, Redis removes the lock key. The fence counter remains.

An accepted owner check on snapshot load or snapshot save refreshes the TTL in the same way. Release deletes the key and does not refresh it.

The heartbeat does not write PostgreSQL and does not take an `Idempotency-Key`.

---

# Who may call

The dedicated server calls the backend after `POST /v1/auth/join-tokens/verify` succeeds. The token names one `account_id` and one `character_id`, matching `JoinToken` in the auth skeleton.

The backend issues `session_id`. The caller does not choose it on the first acquire.

Owner of a live lock means all of the following match the hash:

- `session_id`
- `server_id`
- `fence`
- `account_id` equal to the character's account

Acquire, heartbeat, release, load, and a new snapshot write proceed only for that owner, with the acquire exception in the next section.

---

# Acquire

Route reserved on the character skeleton: `POST /v1/characters/{character_id}/session`.

The body carries `server_id` and the join token. The backend checks the token, then runs one atomic Redis script on the lock key.

The script has three results:

| Lock state | Result |
| --- | --- |
| Key absent | Create the hash, `INCR` the fence counter, copy it to `fence`, set `acquired_at` and `renewed_at`, set TTL to 60 seconds. Return the new owner record. |
| Key present and `session_id` is the one already bound to this join-token hash, and `server_id` matches | Refresh `renewed_at` and TTL. Keep `fence` and `session_id`. Return the same owner record. |
| Key present for any other `session_id`, or the same `session_id` with a different `server_id`, or a different `account_id` | Leave the hash unchanged. Return a conflict. The response includes the holder's `server_id` and omits the holder's `session_id`. |

A retry of the first acquire with the same join token, after the response was lost, hits the second row and returns the `session_id` already stored. It does not open a second term.

A second place of entry uses a different token or a different `session_id`. While the key exists, that attempt is the third row. The second session does not load a writable snapshot.

Response on success:

```json
{
  "character_id": "chr_01",
  "session_id": "3f1c1c3e-7b2a-4e0d-9c1a-6a5b4c3d2e1f",
  "server_id": "radiant-reach-1",
  "account_id": "acc_01",
  "fence": 4,
  "ttl_seconds": 60,
  "heartbeat_interval_seconds": 20
}
```

---

# Heartbeat

Planned route: `POST /v1/characters/{character_id}/session/heartbeat`.

The body carries `session_id`, `server_id`, and `fence`. One atomic script updates the lock only when that triple matches the hash. It sets `renewed_at` to now and the TTL to 60 seconds. `fence`, `session_id`, `server_id`, and `account_id` stay as they are.

Any other live hash, or a missing key, leaves Redis unchanged. The dedicated server then stops simulating that character and stops sending snapshot writes for that term. After the TTL has removed the key, a new join may acquire a new term.

---

# Release

Route reserved on the skeleton: `POST /v1/characters/{character_id}/session/release`.

The body carries `session_id`, `server_id`, and `fence`. One atomic script deletes the lock key only when that triple matches. The fence counter stays.

| State | Result |
| --- | --- |
| Triple matches | Delete the lock key. |
| Key already absent, and this `session_id` is the one the caller was issued | Success. Logout replay after a completed save uses this path. |
| Key present for another owner | Leave the key. Conflict. |

`logout_save` in `character-snapshot-idempotency.md` commits the snapshot in PostgreSQL first, then releases this lock. A retry of that logout returns the stored snapshot result and releases the key when this owner still holds it.

---

# Snapshot save and load

`POST /v1/characters/{character_id}/saves` and `GET /v1/characters/{character_id}` follow `character-snapshot-idempotency.md`. This document adds the lock gate in front of a new write and in front of a writable load.

A new save (`Idempotency-Key` not yet completed) is applied only when, immediately before the PostgreSQL commit, the lock key exists and `session_id`, `server_id`, `fence`, and `account_id` match the save. The save body carries those owner fields together with the `session_id` already required by the snapshot contract. The check is part of the same ordering as step 1 in that document's transaction section, and it is repeated immediately before commit because Redis is outside the PostgreSQL transaction.

When the check passes, the backend refreshes the lock TTL to 60 seconds.

When the check fails, the backend rolls the database transaction back. Inventory, currencies, and `snapshot_version` stay as stored.

| Lock at save time | Backend result |
| --- | --- |
| Key absent (expired or never acquired) | Reject the new write. Code `session_lock_expired`. |
| Key held by another `session_id` | Reject the new write. Code `session_lock_held`. Holder `server_id` is included. Holder `session_id` is omitted. |
| `server_id` or `fence` differs from the live hash | Reject the new write. Code `session_lock_mismatch`. |
| Owner matches | Continue with revision and idempotency rules. On success, refresh TTL. |

A completed idempotency replay is unchanged: the same character, key, and payload return the stored response and do not write the snapshot again, including when this lock has since expired. That replay releases the lock only for `logout_save`, and only under the release rules above.

`GET` returns the snapshot only for the current owner. A missing or conflicting lock does not return a writable copy.

---

# Conflict outcomes

| Caller | Redis and PostgreSQL |
| --- | --- |
| Second session while the key is live | Lock unchanged. No snapshot write. |
| Same session and same `server_id`, acquire or heartbeat | TTL reset to 60 seconds. `fence` unchanged. |
| Same `session_id`, different `server_id`, before an explicit handoff | Lock unchanged. No snapshot write. |
| Heartbeat or release with a stale `fence` | Lock unchanged. No snapshot write. |
| New save after TTL expiry | No snapshot write until a new acquire creates a new term. |
| Owner `logout_save` | Snapshot commits, then the lock key is deleted. |
| Previous owner releases after a new term exists | New lock stays. The old `session_id` or `fence` does not delete it. |

---

# Skeleton mapping

| Contract | Skeleton today |
| --- | --- |
| Acquire and release | `Repository.AcquireSession` and `Repository.ReleaseSession` |
| `session_id` on a save | `Save.SessionID` |
| One lock per character in Redis; snapshot and idempotency row in PostgreSQL | `Repository` comments and `internal/platform/redis` |
| Join token checked before acquire | `auth.JoinToken` (`AccountID`, `CharacterID`) |
| `POST /v1/characters/{id}/session` and `POST /v1/characters/{id}/session/release` | `character.Register` comments. No handlers yet. |

Not on the Go types yet: the Redis hash fields, the fence counter, TTL, heartbeat, and `POST /v1/characters/{id}/session/heartbeat`. This document does not change the Go files.
