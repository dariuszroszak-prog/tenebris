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


# Tooling Roles (UE Editor vs. Backend & Netcode)

Use specialized AI tools for the parts of the project they handle best:

- **Inside Unreal Engine (Ludus AI):**
  - Rapid prompt-driven creation and iteration of UE content and prototypes: Blueprints, UMG UI (inventory, HUD), enemy AI/behavior prototypes, world/scene elements, materials, and visual/audio effects.
  - Always review generated changes and test them in play/PIE before accepting.

- **Outside Unreal Engine (External Coding Agent):**
  - Backend services, authentication/session tokens, database schema and transactions (e.g., PostgreSQL + Redis), and API contracts.
  - Sensitive C++ networking code, replication rules, server authority checks, and anti-cheat/anti-dupe logic.

---

# Multiplayer & Authority Rules for AI

When generating code, Blueprints, or tasks involving networking or progression:

- Keep the **UE Dedicated Server** authoritative for movement, collisions, combat resolution, and cooldowns.
- Keep the **Backend + Database** authoritative for persistent character data, inventory, currency, and transactional state changes (no direct UE client-to-database access).
- Treat the **UE Client** as untrusted for stats, damage, gold, and item ownership; use client-side prediction only for responsiveness.
- Respect the development order: do not build complex MMO/economy/PvP systems on top of unstable movement, combat, or multiplayer foundations.