# Tenebris: The Broken Dawn
# AI Development Workflow

---

# Purpose

AI is used as a development assistant.

AI helps with:

- planning,
- documentation,
- coding assistance,
- debugging,
- asset ideas,
- balancing,
- design review.

AI does not replace project decisions.

Final decisions are stored in Decisions_Log.md.

---

# Project Memory System

Important files:

Decisions_Log.md

Contains:

- accepted decisions,
- rejected ideas,
- important changes.

System Documents:

Contain current project design.

Examples:

- Lore
- Classes
- Combat
- Economy
- World

---

# When Starting a New AI Session

Provide:

1. Project summary.
2. Current milestone.
3. Relevant files.

Example:

"We are working on Tenebris MMORPG.

Current phase:
Core Prototype.

Relevant files:
Combat.md
Classes.md
Tasks.md"

---

# AI Rules

AI should:

- respect existing decisions,
- avoid adding unnecessary systems,
- suggest alternatives before changing direction,
- keep MMO scale realistic.

AI should not:

- redesign the game without permission,
- add random features,
- create systems that conflict with lore.

---

# Task Format

Every development task should contain:

Goal:

What should be created.

Example:
Create basic enemy AI.

Context:

Where it belongs.

Example:
Forest zone.

Requirements:

Rules.

Example:
Enemy should attack player and return after distance.

---

# Development Order

Priority:

1. Fun gameplay loop.
2. Character control.
3. Combat.
4. Progression.
5. Multiplayer.
6. MMO systems.

---

# Avoiding Scope Problems

Do not build:

- raids before combat works,
- economy before items work,
- PvP before multiplayer works.

Build foundations first.

---

# Current Project Philosophy

Tenebris should feel like:

A classic MMORPG world with modern improvements.

The goal:

Create a living world where players cooperate, compete and create stories.


# Three-Way AI Workflow

AI work is split across three roles. Each tool owns a different layer.

Final project decisions still belong in Decisions_Log.md.

## Gemini — External Concept & Architecture Advisor

High-level work outside the repository:

- planning,
- design decisions,
- architectural consultation,
- verifying ideas before they become tasks,
- preparing guidelines and prompts for the other tools.

Gemini does not edit the local repo or the Unreal project directly.

## Cursor — Local Repo, Docs, Backend & Netcode Agent

Works in the local repository. This is the external coding agent for docs, backend, and sensitive netcode.

- Documentation in `docs/`.
- External backend, database schemas, and API contracts (for example PostgreSQL + Redis).
- Sensitive C++ networking code, replication rules, server authority checks, and anti-cheat / anti-dupe logic.

## Ludus AI — In-Editor Unreal Engine Agent

Rapid prototyping from prompts inside the Unreal Editor:

- Blueprints,
- UMG interfaces (inventory, HUD),
- enemy AI behaviors,
- locations and world/scene elements,
- materials and visual/audio effects.

Generated changes must be reviewed and tested in play / PIE before they are accepted.

---

# Multiplayer & Authority Rules for AI

When generating code, Blueprints, or tasks involving networking or progression, follow the three-tier network architecture:

- **UE Client:** rendering, player input, UI/UMG, and client-side prediction only. Untrusted for stats, damage, gold, and inventory.
- **UE Dedicated Server:** authoritative for movement, collisions, combat, cooldowns, and enemy AI. The world is divided into zones, channels, and instances. The vertical slice stays on one zone.
- **External Backend + Database:** authoritative for accounts, login tokens, characters, inventory, currencies, and transactions. No direct UE client access to the database.
- Active character session lock (one live session per character) and idempotency keys on critical operations. Auto-save and save on logout.
- Respect the development order: movement, combat, and character save come before auctions, guilds, raids, or many zones.