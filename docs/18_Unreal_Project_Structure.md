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

# Source Folder (C++ & Network Boundaries)

Source/Tenebris/

Keep authority and networking boundaries clear in code:

- **Core / Network:** GameMode, PlayerState, PlayerController, replication rules, server authority checks (movement, combat, cooldowns)
- **Backend / Persistence Client:** HTTP/RPC integration with external backend (join token verification, character load/save, transactional inventory/loot/XP sync, session lock handling) — no direct database connection from UE
- **Gameplay / Abilities:** combat, stats, progression, enemy AI hooks
- **Client / UI:** presentation, HUD/UMG bindings, visual/audio feedback (untrusted for stats, gold, or item ownership)