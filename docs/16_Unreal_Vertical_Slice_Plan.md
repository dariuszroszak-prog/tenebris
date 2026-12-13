# Tenebris: The Broken Dawn
# Unreal Vertical Slice Plan

---

# Purpose

Create a small playable experience proving the core identity of Tenebris.

This is not the final MMO.

This is a foundation for future development and recruiting collaborators.

---

# Engine

Unreal Engine

Development approach:

- Blueprints first for UI (UMG), world/atmosphere, visual feedback, and rapid prototype iteration (Ludus AI inside the editor; review before accept)
- C++ for dedicated server authority, network replication, core combat/stat rules, and backend API integration (Cursor)
- Architecture and task prompts checked first with Gemini, then recorded in Decisions_Log.md

Slice scope:

Prove one zone. Build a stable loop of movement, combat, and character save before auctions, guilds, raids, or many zones.

---

# Player Experience Goal

A player should understand Tenebris in 10 minutes.

The player should:

1. Enter the world.
2. See the contrast between Light and Miasma.
3. Fight corrupted creatures.
4. Feel character progression.
5. Want to explore more.

---

# Slice Location

Name:

Radiant Reach Borderlands

Contains:

## Light Village

Purpose:

Safe starting area.

Features:

- spawn point
- NPCs
- healing area
- equipment vendor

---

## Corrupted Forest

Purpose:

First combat zone.

Features:

- monsters
- danger
- atmosphere

---

# First Character

Race:

Human

Faction:

Light

Class:

Guardian

Role:

Tank / melee fighter

---

# Combat

Prototype includes:

- third person combat
- target selection
- basic attack
- 3 abilities

Abilities:

1. Basic strike

2. Defensive stance

3. Shield ability

---

# Enemy

Name:

Corrupted Wolf

AI:

- idle
- patrol
- detect player
- chase
- attack
- retreat
- death

---

# Progression

Prototype:

Level 1-5 only

Includes:

- XP gain
- level up
- basic stats

Do not implement:

- level 99
- subclasses
- advanced progression

---

# Items

First items:

Weapon:

Rusty Iron Blade

Armor:

Light Guard Armor

Loot:

Wolf Essence

---

# Visual Goal

Show:

Light:

- white stone
- warm colors
- safety

Miasma:

- dark forest
- corruption
- danger

---

# Success Criteria

Vertical slice is successful when:

A player can:

- enter village
- walk to forest
- fight enemies
- gain XP
- collect loot
- return safely

The prototype should feel like:

"this could become a real MMORPG world."

- character progress (XP/level 1-5) and loot (`Wolf Essence`) persist across reconnects via backend/database
- tested in client + dedicated server setup without client-side item/stat trust


# Network & Persistence Architecture (Slice Baseline)

Even in the vertical slice, keep multiplayer and data boundaries clear:

- **UE Client:** renders Light Village and Corrupted Forest, sends player input (movement, target selection, basic strike, defensive stance, shield ability), shows UI/UMG, and may use client-side prediction for responsiveness. Completely untrusted for stats, damage, gold, and inventory. The server result wins.
- **UE Dedicated Server:** runs the single slice zone (`Radiant Reach Borderlands`) authoritatively — movement, collisions, combat, cooldowns, and `Corrupted Wolf` AI. Later the world is zones, channels, and instances. This slice does not add those yet.
- **External Backend + Database** (for example PostgreSQL + Redis): authoritative for accounts, login tokens, the character, inventory, currencies, and transactions. Loads the character snapshot on entry. Commits XP, level, inventory, and loot (`Wolf Essence`) with transactions and idempotency keys. Holds the active character session lock. Saves on auto-save and on logout.
- **No direct DB access:** the UE client never connects directly to the database.

---

# Session & Save Loop (Vertical Slice)

1. Player authenticates and receives a join token + slice server target.
2. UE Dedicated Server verifies token, loads character state (level 1-5, XP, stats, equipped `Rusty Iron Blade` & `Light Guard Armor`, inventory) from backend, and spawns the character in `Light Village`.
3. Player moves to `Corrupted Forest`, fights `Corrupted Wolf`, gains XP/levels, and loots `Wolf Essence`. The dedicated server validates the result. The backend commits it with an idempotency key.
4. State persists on periodic auto-save and on logout (`OnLogout`). Logout releases the active character session lock.
5. A second client cannot join the same character while that lock is held.

The slice stops here. Auctions, guilds, raids, and extra zones are out of scope until this loop is stable.