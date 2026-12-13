# Character Snapshot and Idempotency

Contract for persistent character state in the external backend.

This document follows the three-tier split and the backend-authority rules in `12_Development_Rules.md`, `15_Decisions_Log.md` (Backend-Authoritative Inventory & Session Locking), `16_Unreal_Vertical_Slice_Plan.md`, and the character module skeleton in `backend/internal/character/`.

It is the data contract for a later implementation. It does not add routes or schema by itself.

---

# Authority

Three tiers:

| Tier | Authority |
| --- | --- |
| UE Client | Rendering, input, UI, and prediction. Untrusted for stats, damage, gold, inventory, position, and resources. |
| UE Dedicated Server | Movement, collisions, combat, cooldowns, and enemy AI for the zone it runs. It submits the outcome of that simulation. |
| External backend (PostgreSQL + Redis) | Accounts, login tokens, characters, inventory, currencies, and transactions. |

The UE client never opens a database connection and never calls the character save API. The dedicated server is the caller. The backend still checks every write against the stored character, the active session lock, and this contract. A value that arrives in a JSON body becomes persistent only after those checks pass.

The vertical slice is one zone: Radiant Reach Borderlands (`world_id`: `radiant_reach_borderlands`). Levels in that slice are 1–5. Auctions, guilds, raids, and extra zones stay out of this contract until the save loop is stable. The same idempotency rules already cover the later critical operations named in the development rules: loot, trades, crafting, zone transfer, auto-save, and logout save.

---

# Snapshot

A snapshot is the authoritative character record the dedicated server loads after a join token is accepted, and the record a successful save commits.

## Identity and revision

| Field | Meaning |
| --- | --- |
| `character_id` | Stable character id. Matches `Snapshot.ID` in the Go skeleton. |
| `account_id` | Owning account. Matches `Snapshot.AccountID`. The character belongs to this account for the life of the record. |
| `snapshot_version` | Monotonic revision. Integer, starts at `1` when the character is created. Every committed change stores `snapshot_version + 1`. |

`snapshot_version` is the only revision counter. A save request carries `base_snapshot_version`, the version the caller read and is updating.

The backend applies a new save only when `base_snapshot_version` equals the stored `snapshot_version`. The committed row then has `snapshot_version = base_snapshot_version + 1`.

An older packet is a request whose `base_snapshot_version` is lower than the stored revision and whose `Idempotency-Key` is new. The backend rejects it and leaves the stored snapshot unchanged. A newer stored revision is never replaced by an older one.

A request whose `base_snapshot_version` is higher than the stored revision is rejected the same way. The caller reloads the current snapshot and continues from that revision.

Identity fields below are part of the snapshot and are fixed for an auto-save or logout save. Changing them requires a separate, explicit operation that does not exist in the vertical slice.

| Field | Slice rule |
| --- | --- |
| `name` | Set at creation. |
| `race` | `human`, `elf`, `orc`, or `forged`. Race does not lock class. |
| `alignment` | `light` or `miasma`. Alignment does not flip on save. |
| `class_path` | Empty until awakening. The slice prototype uses `guardian`. |

## Gameplay state

The dedicated server simulates the zone. The backend stores the last committed result and checks it. Client-predicted position, health, and loot are display data until the dedicated server submits them and the backend commits them.

| Field | Meaning |
| --- | --- |
| `world_id` | Zone id. The slice accepts only `radiant_reach_borderlands`. |
| `position` | `{ "x", "y", "z" }` in the dedicated server's world units (Unreal centimeters). |
| `yaw` | Facing, degrees, same space as the dedicated server. |
| `level` | Integer. Slice range is 1–5 inclusive. |
| `xp` | Integer experience toward the next level. |
| `stats` | Primary stats `str`, `dex`, `int`, `wis`, `vit`. Secondary combat numbers stay on the dedicated server, derived from class, level, equipment, and specialization. |
| `resources.hp` | Current health. Integer, `0 <= hp <= hp_max`. |
| `resources.hp_max` | Maximum health stored with the snapshot. |
| `resources.energy` | Current energy, the single persistent resource pool beside health for this contract. Integer, `0 <= energy <= energy_max`. |
| `resources.energy_max` | Maximum energy stored with the snapshot. |

`hp_max` and `energy_max` must match the maxima already stored for this `snapshot_version`, unless the same request is an accepted level-up and the backend's progression rule for that step produces the new maxima. This contract does not define a combat formula. It defines the check: the backend rejects a maximum that the caller invented in the payload.

`level` and `xp` change only by an accepted progression step or by the accepted death penalty (experience loss, and a level loss when experience falls below the current level). A save that sets an arbitrary level or an arbitrary XP total is rejected.

`world_id` outside the slice zone is rejected. Position and yaw are stored as the dedicated server's last simulated transform. They do not grant items, currency, or experience.

Light Village and Corrupted Forest are places inside `radiant_reach_borderlands`. They are not separate `world_id` values.

## Inventory

Inventory is an explicit structure. The backend does not accept a free-form blob, a client-owned item id, or a quantity that was not already stored or granted by this operation.

```json
{
  "equipped": {
    "head": null,
    "chest": {
      "instance_id": "01J...",
      "definition_id": "IT_LightGuardArmor",
      "rarity": "common"
    },
    "gloves": null,
    "legs": null,
    "boots": null,
    "main_hand": {
      "instance_id": "01J...",
      "definition_id": "IT_RustyIronBlade",
      "rarity": "common"
    },
    "off_hand": null,
    "necklace": null,
    "earrings": null,
    "rings": null
  },
  "bag": [
    {
      "instance_id": "01J...",
      "definition_id": "IT_WolfEssence",
      "quantity": 1,
      "rarity": "common"
    }
  ]
}
```

Equipped slots are the accepted equipment list: `head`, `chest`, `gloves`, `legs`, `boots`, `main_hand`, `off_hand`, `necklace`, `earrings`, `rings`. The slice uses one item per slot. An equipped item has quantity 1.

`instance_id` is allocated by the backend when a grant is committed. Callers repeat that id on later saves. A payload that introduces an `instance_id` the backend did not issue is rejected.

`definition_id` names the item definition (`IT_RustyIronBlade`, `IT_LightGuardArmor`, `IT_WolfEssence` in the slice). Rarity is `common`, `uncommon`, `rare`, `epic`, or `legendary`. Relics are a property of the definition, not a sixth rarity.

On auto-save and logout save, the set of `instance_id` values and their quantities must match the stored snapshot. The request may move an instance between a slot and the bag. It may not create, destroy, or resize a stack.

A loot grant is a different operation. It names the definition and the quantity to add (`IT_WolfEssence`, quantity 1 for the slice). The backend allocates `instance_id` or stacks onto an existing stack of that definition, inside the same transaction as the idempotency record. The dedicated server validates the kill. The backend validates that this grant is the one recorded for that idempotency key.

## Currencies

Currencies are a list of explicit balances. The slice currency is gold.

```json
{
  "currencies": [
    { "currency_id": "gold", "amount": 0 }
  ]
}
```

`amount` is an integer and is `>= 0`. A save may change `amount` only by a delta the operation allows. An auto-save of the vertical slice carries the stored gold amount forward. A payload that sets gold to an arbitrary total is rejected.

There is one balance per `currency_id`.

---

# Session lock

Redis holds one active session lock per `character_id`. PostgreSQL holds the snapshot and the idempotency record. The lock is what stops a second live session for the same character.

A save or other character transaction includes `session_id`. The backend applies the write only when Redis holds a lock for that `character_id` and the lock's session id is `session_id`.

If no lock exists, or the lock belongs to another session, the backend rejects the write and does not change the snapshot, the inventory, or the currency balances.

Logout save commits the snapshot and then releases the lock. A retried logout uses the same idempotency key, receives the stored result, and releases the lock if it is still held by that `session_id`. Releasing a lock that is already gone is a successful no-op for that replay.

The join token (`backend/internal/auth`) is checked before the lock is acquired. The token names one account and one character. Acquiring the lock for a character that already has a live lock fails. The second session does not load a writable copy.

---

# Save request

Planned route, already reserved on the skeleton: `POST /v1/characters/{character_id}/saves`.

Header:

```http
Idempotency-Key: 3f1c1c3e-7b2a-4e0d-9c1a-6a5b4c3d2e1f
```

Body:

| Field | Required | Role |
| --- | --- | --- |
| `operation` | yes | `auto_save`, `logout_save`, or `loot` in the slice. Later: `trade`, `craft`, `zone_transfer`. |
| `session_id` | yes | Must be the active lock. |
| `base_snapshot_version` | yes | Must equal the stored revision, except on an idempotent replay (see below). |
| `snapshot` | yes for saves | Gameplay state, inventory, and currencies described above. |
| `grant` | yes for `loot` | `{ "definition_id", "quantity" }` instead of a caller-built instance. |

`logout_save` sets the skeleton's `Save.Logout` and releases the session lock after the commit.

The backend commits the snapshot row and the idempotency record in one PostgreSQL transaction. A failure rolls both back.

Successful response body (stored and returned as-is on replay):

```json
{
  "character_id": "chr_01",
  "snapshot_version": 12,
  "operation": "auto_save",
  "snapshot": { }
}
```

`snapshot` in the response is the committed record, including `snapshot_version`. For `loot`, it includes the backend-allocated `instance_id`.

---

# Idempotency-Key

Every state-changing character request carries one `Idempotency-Key`. The value is a UUID. The backend rejects a missing or malformed key before it touches character state.

The key is scoped by character and operation identity:

```text
(character_id, idempotency_key)
```

The same UUID on two different characters is two scopes. Within one character, the key is used for one operation and one payload.

The payload fingerprint is SHA-256 over a canonical JSON encoding (object keys sorted, no insignificant whitespace) of:

- `operation`
- `character_id`
- the request body fields that define the operation (`session_id`, `base_snapshot_version`, `snapshot` or `grant`)

The header value is not part of the fingerprint. The fingerprint is stored with the idempotency row.

## Repeated request after a timeout or a network error

The dedicated server retries the same `character_id`, the same `Idempotency-Key`, and the same body.

1. The backend loads the idempotency row for `(character_id, idempotency_key)` before it applies a new revision.
2. When the row exists, the fingerprint matches, and the row is completed, the backend returns the stored response bytes. It does not increment `snapshot_version`, grant the item again, change gold, or write the snapshot again.
3. The original `base_snapshot_version` is therefore still valid for that replay even though the stored revision is already one higher. The key lookup, not a second version check, decides the replay.

That is the timeout case: the first transaction committed, the caller never saw the response, and the retry returns the earlier result.

## Same key, different payload or operation

When a row already exists for `(character_id, idempotency_key)` and the fingerprint differs, the backend rejects the request. It does not execute the new operation and does not change the snapshot. This covers a different `operation`, a different grant, a different inventory, or any other change in the canonical body.

The caller keeps the original key only for the original body. A new attempt uses a new UUID.

## Key still in progress

When the row exists, the fingerprint matches, and the first transaction is not completed, the backend does not start a second commit. The caller retries the same key and the same body later. When the first transaction commits, that retry takes the completed-replay path. When the first transaction rolls back, the row rolls back with it, and a retry may execute once.

## Ordering inside the transaction

For a new key:

1. Confirm the session lock matches `session_id`.
2. Insert the idempotency row for `(character_id, idempotency_key)` with the fingerprint and status in progress. A unique conflict means another request already owns this scope; follow the replay, mismatch, or in-progress rule.
3. Confirm `base_snapshot_version` equals the stored revision.
4. Validate world, resources, level, XP, inventory, and currencies as specified above.
5. Write the new snapshot at `snapshot_version + 1` and store the response on the idempotency row.
6. Commit.
7. For `logout_save`, release the Redis lock after the commit succeeds.

A failed check rolls the transaction back. The key can be reused only with the same body, which will try again from step 1. A completed key is never reused for a new effect.

---

# Rejection outcomes

The snapshot and the balances stay as they were.

| Condition | Result |
| --- | --- |
| Missing session lock, or `session_id` does not match the lock | Reject. No write. |
| `base_snapshot_version` does not equal the stored revision, and the key is new | Reject. Older or unknown revision does not overwrite. |
| Completed key, same fingerprint | Stored response. No second write. |
| Existing key, different fingerprint | Reject. No write. |
| Matching key still in progress | No second write. Caller retries the same request. |
| Unknown `instance_id`, unexpected quantity, unknown `definition_id`, negative or unstructured currency, `hp` or `energy` outside `0..max`, slice `level` outside 1–5, or `world_id` other than the slice zone | Reject. No write. |
| Auto-save or logout save changes `account_id`, `race`, `alignment`, `name`, or `class_path` | Reject. No write. |

---

# Load

`GET /v1/characters/{character_id}` returns the current snapshot, including `snapshot_version`, gameplay state, inventory, and currencies. The caller holds the session lock for that character. The response is not an idempotent write and does not take an `Idempotency-Key`.

The dedicated server spawns from this snapshot (slice: level, XP, stats, `IT_RustyIronBlade`, `IT_LightGuardArmor`, bag contents such as `IT_WolfEssence`). It does not spawn from client memory.

---

# Skeleton mapping

`backend/internal/character` already reserves this boundary:

| Contract | Skeleton today |
| --- | --- |
| `character_id`, `account_id`, identity, `level`, `xp`, `stats` | `Snapshot` |
| `session_id`, `Idempotency-Key`, snapshot body, logout | `Save` |
| Load, acquire lock, commit, release lock | `Repository` |
| PostgreSQL transaction for snapshot + idempotency row; Redis for the session lock | Repository comments |
| Routes for session, load, save, release | `Register` comments. No handlers yet. |

Fields specified here and not yet present on the Go struct: `snapshot_version`, `world_id`, `position`, `yaw`, `resources`, `inventory`, `currencies`. The contract is the target shape. This document does not change the Go files.
