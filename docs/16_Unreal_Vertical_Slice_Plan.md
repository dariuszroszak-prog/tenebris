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

- Blueprints first for UI (UMG), world/atmosphere, visual feedback, and rapid prototype iteration (e.g., via Ludus AI)
- C++ for dedicated server authority, network replication, core combat/stat rules, and backend API integration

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

- **UE Client:** renders Light Village and Corrupted Forest, sends player input (movement, target selection, basic strike, defensive stance, shield ability), and displays UI/feedback. Untrusted for stats, damage, gold, or item ownership.
- **UE Dedicated Server:** runs the slice zone (`Radiant Reach Borderlands`) authoritatively — validates movement, collisions, combat resolution, cooldowns, and `Corrupted Wolf` AI states.
- **External Backend + Database:** handles authentication/join tokens, loads character snapshot on entry, commits XP/level/inventory/loot (`Wolf Essence`) updates transactionally, enforces character session locks, and saves state on auto-save and logout.
- **No direct DB access:** the UE client never connects directly to the database.

---

# Session & Save Loop (Vertical Slice)

1. Player authenticates and receives a join token + slice server target.
2. UE Dedicated Server verifies token, loads character state (level 1-5, XP, stats, equipped `Rusty Iron Blade` & `Light Guard Armor`, inventory) from backend, and spawns the character in `Light Village`.
3. Player moves to `Corrupted Forest`, fights `Corrupted Wolf`, gains XP/levels, and loots `Wolf Essence` validated by the server and committed via backend.
4. State persists on periodic auto-save and clean disconnect (`OnLogout`), releasing the active character session lock.