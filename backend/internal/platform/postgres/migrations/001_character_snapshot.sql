-- Character snapshot and idempotency records.
-- The snapshot row is the authoritative character state.
-- The idempotency row makes one (character_id, idempotency_key) apply once.

CREATE TABLE character_snapshot (
    character_id text PRIMARY KEY,
    account_id text NOT NULL,
    snapshot_version bigint NOT NULL,
    world_id text NOT NULL,
    document jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT character_snapshot_version_positive CHECK (snapshot_version >= 1),
    CONSTRAINT character_snapshot_ids_nonempty CHECK (
        char_length(character_id) > 0
        AND char_length(account_id) > 0
        AND char_length(world_id) > 0
    )
);

CREATE TABLE character_idempotency (
    character_id text NOT NULL,
    idempotency_key uuid NOT NULL,
    payload_hash text NOT NULL,
    status text NOT NULL,
    response_body text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (character_id, idempotency_key),
    CONSTRAINT character_idempotency_status CHECK (status IN ('in_progress', 'completed')),
    CONSTRAINT character_idempotency_hash_len CHECK (char_length(payload_hash) = 64),
    CONSTRAINT character_idempotency_response CHECK (
        (status = 'in_progress' AND response_body IS NULL)
        OR (status = 'completed' AND response_body IS NOT NULL)
    )
);
