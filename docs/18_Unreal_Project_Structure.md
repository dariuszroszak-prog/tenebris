# Tenebris: The Broken Dawn
# Unreal Project Structure

---

# Content Folder

Tenebris/

---

## Characters

Player characters.

Contains:

- Humans
- Elves
- Orcs
- Forged

---

## Player

Main player systems.

Contains:

- Character Blueprint
- Controller
- Camera
- Input

---

## Combat

Combat systems.

Contains:

- attacks
- abilities
- damage
- status effects

---

## Enemies

Enemy systems.

Contains:

- AI
- creatures
- bosses

---

## Items

Items and equipment.

Contains:

- weapons
- armor
- consumables

---

## UI

Interface.

Contains:

- health bars
- inventory
- skill bar
- menus

---

## World

Maps and environment.

Contains:

- villages
- forests
- dungeons

---

## Systems

Global gameplay systems.

Contains:

- XP
- levels
- persistence/session sync (via backend API, not local client saves)
- quests

---

## Audio

Sound and music.

---

## Art

Imported assets.

---

## Testing

Temporary prototypes and prompt-generated experiments (e.g., Ludus AI drafts) before moving/cleaning up into final folders.

---

# Naming Rules

Blueprints:

BP_Name

Example:

BP_PlayerCharacter


Widgets:

W_Name

Example:

W_HealthBar


Maps:

MAP_Name

Example:

MAP_RadiantVillage


Items:

IT_Name

Example:

IT_IronSword

Data / Structures:

DT_Name / S_Name / E_Name

Example:

DT_Items, S_CharacterSnapshot
---

# Rule

Prototype assets can be replaced later.

Gameplay comes first.

# Three-Tier Runtime Boundaries

The Unreal project is only two of the three tiers. The database is not inside this project.

UE Client (this project, client target):

- Rendering, player input, UI/UMG, and client-side prediction.
- Untrusted for stats, damage, gold, and inventory.

UE Dedicated Server (this project, server target):

- Authoritative for movement, collisions, combat, cooldowns, and enemy AI.
- Vertical slice map is one zone: `MAP_RadiantVillage` / Radiant Reach Borderlands.
- Later zones, channels, and instances are separate server processes. Do not build them before the single-zone loop is stable.

External Backend + Database (separate service, for example PostgreSQL + Redis):

- Authoritative for accounts, login tokens, characters, inventory, currencies, and transactions.
- No UE module opens a database connection.
- Active character session lock and idempotency keys live in the backend.
- Auto-save and logout save are backend writes.

---

# Source Folder (C++ & Network Boundaries)

Source/Tenebris/

Keep authority and networking boundaries clear in code:

- **Core / Network:** GameMode, PlayerState, PlayerController, replication rules, server authority checks (movement, collisions, combat, cooldowns, enemy AI)
- **Backend / Persistence Client:** HTTP/RPC integration with the external backend (join token verification, character load/save, transactional inventory/loot/XP sync, idempotency keys, session lock handling). No direct database connection from UE
- **Gameplay / Abilities:** combat, stats, progression, enemy AI hooks. Server applies the result; the client only predicts and displays it
- **Client / UI:** presentation, HUD/UMG bindings, input, client-side prediction, visual/audio feedback (untrusted for stats, gold, or item ownership)