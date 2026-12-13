Project Rules:

Do not add systems without reason.

Avoid unnecessary complexity.

Core gameplay first.

Every feature must answer:

Why does this improve MMO experience?

Priorities:

1. fun combat
2. multiplayer
3. progression
4. content
5. cosmetics


## Network & Data Integrity Rules
- The UE client is untrusted for health, stats, damage, gold, and inventory state.
- The UE dedicated server is authoritative for movement, collisions, combat resolution, and cooldown validation.
- The UE client never connects directly to the production database; all persistent reads/writes go through the backend API.
- Critical state changes (loot, trades, crafting, zone transfer, logout save) must use transactional backend updates and idempotent requests.