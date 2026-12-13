# Tenebris: The Broken Dawn
# Development Tasks

---

# Current Phase

Phase 1 - Unreal Vertical Slice

Goal:

Create the first playable Tenebris prototype.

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

[ ] Configure AI workflow (Ludus AI in UE editor for UI/AI/world prototypes + external coding agent for backend/netcode)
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

[ ] Verify client + dedicated server flow (authoritative movement, combat, Wolf AI)

[ ] Setup external backend + database connection (no direct client-to-DB access)

[ ] Character load on join (stats, level 1-5, XP, equipped items, inventory)

[ ] Backend-validated loot & XP/level persistence (e.g. Wolf Essence)

[ ] Auto-save, logout save, and active character session lock