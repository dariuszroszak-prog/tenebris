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

Three-tier network architecture. Authority is split on purpose.

UE Client:

- Rendering, player input, UI/UMG, and client-side prediction.
- Completely untrusted for stats, damage, gold, and inventory.
- Prediction is for responsiveness only. The server result wins.

UE Dedicated Server:

- Authoritative for movement, collisions, combat, cooldowns, and enemy AI.
- The world is divided into zones, channels, and instances.
- The vertical slice runs one zone. Do not add many zones before movement, combat, and character save are stable.

External Backend + Database (for example PostgreSQL + Redis):

- Authoritative for accounts, login tokens, characters, inventory, currencies, and transactions.
- The UE client never connects directly to the database. Persistent reads and writes go through the backend API.
- An active character session lock blocks a second live session for the same character. This is the protection against item duplication.
- Critical operations (loot, trades, crafting, zone transfer, auto-save, logout save) use transactional updates and idempotency keys.
- Character state is written on auto-save and on logout.

Build the stable loop first: movement, combat, and character save. Auctions, guilds, raids, and many zones come after that loop is reliable.