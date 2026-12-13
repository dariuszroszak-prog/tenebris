# Tenebris: The Broken Dawn
# Development Tasks

---

# Current Phase

Phase 1 - Core Network & Vertical Slice Foundation

Goal:

Create the first playable Tenebris prototype on the three-tier network split: UE Client, UE Dedicated Server, External Backend + Database.

Build a stable loop of movement, combat, and character save in one zone before auctions, guilds, raids, or many zones.

---

# Completed

## Design Foundation

✅ Vision  
✅ Core Pillars  
✅ Lore  
✅ Races  
✅ Classes  
✅ Combat philosophy  
✅ World design  
✅ Economy concept  
✅ PvP/PvE direction  
✅ Art direction  

---

# Current Milestone

Milestone 1:

First Playable Scene

---

# Unreal Setup

[ ] Install Unreal Engine

[ ] Create Unreal project

[ ] Learn basic Unreal workflow

[ ] Setup folder structure

[ ] Create first test map

[ ] Configure the three-way AI workflow (Gemini for concept and architecture prompts, Cursor for docs/backend/netcode, Ludus AI in the UE editor for UI/AI/world prototypes — review before accept)
---

# Character Prototype

[ ] Third person character

[ ] Camera

[ ] Movement

[ ] Basic animation

[ ] Target selection

---

# Combat Prototype

[ ] Basic attack

[ ] Damage system

[ ] Health system

[ ] Death

[ ] Respawn

---

# First Enemy

Enemy:

Corrupted Wolf

Tasks:

[ ] Create enemy model placeholder

[ ] Enemy AI

[ ] Chase player

[ ] Attack player

[ ] Receive damage

[ ] Die

---

# Progression Prototype

[ ] XP

[ ] Level system prototype

[ ] Basic stats

---

# Items Prototype

[ ] Inventory

[ ] Weapon item

[ ] Loot drop

---

# First Environment

[ ] Light village

[ ] Corrupted forest

[ ] Safe zone

[ ] Danger zone

---

# Future

After vertical slice:

[ ] More races

[ ] More classes

[ ] Party system

[ ] Dungeons and raids

[ ] Crafting and player economy (auction house, trading, player shops)

[ ] Guilds

[ ] Multi-zone / shard scaling and advanced MMO systems

---

# Current Rule

Build a solid core loop (movement, combat, progression, and persistent character state) first. Do not build heavy MMO systems (economy, guilds, raids, multi-zone scaling) before the core loop and multiplayer baseline work reliably.


# Network & Persistence (Vertical Slice Baseline)

[ ] Verify client + dedicated server flow (authoritative movement, collisions, combat, cooldowns, Wolf AI)

[ ] Client-side prediction for movement and ability feedback only (server result wins; client untrusted for stats, damage, gold, inventory)

[ ] Setup external backend + database (for example PostgreSQL + Redis). No direct client-to-database access

[ ] Accounts and login tokens; dedicated server checks the join token before spawn

[ ] Character load on join (stats, level 1-5, XP, equipped items, inventory)

[ ] Backend-validated loot and XP/level persistence (for example Wolf Essence) with idempotency keys

[ ] Auto-save, logout save, and active character session lock (block a second session; anti-dupe)

[ ] Keep the slice on one zone (`Radiant Reach Borderlands`). Do not start auctions, guilds, raids, or extra zones in this milestone