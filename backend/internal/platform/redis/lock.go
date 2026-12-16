package redis

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"tenebris.dev/backend/internal/character"

	goredis "github.com/redis/go-redis/v9"
)

// SessionLocks is the Redis repository for one active session per character.
type SessionLocks struct {
	client *goredis.Client
}

// NewSessionLocks binds the lock scripts to the process Redis client.
func NewSessionLocks(client *goredis.Client) *SessionLocks {
	return &SessionLocks{client: client}
}

var _ character.LockStore = (*SessionLocks)(nil)

func lockKey(characterID string) string {
	return "session:lock:character:{" + characterID + "}"
}

func fenceKey(characterID string) string {
	return "session:fence:character:{" + characterID + "}"
}

func ownerKey(characterID string) string {
	return "session:owner:character:{" + characterID + "}"
}

// Acquire is atomic. The absent branch is the hash equivalent of SET NX:
// the script creates the lock only when the key is missing, then sets the TTL.
// The same join-token hash and server refresh the existing term instead of taking it.
const acquireScript = `
local lockKey = KEYS[1]
local fenceKey = KEYS[2]
local ownerKey = KEYS[3]
local serverID = ARGV[1]
local accountID = ARGV[2]
local tokenHash = ARGV[3]
local nowMS = ARGV[4]
local ttlMS = tonumber(ARGV[5])
local newSession = ARGV[6]

local function writeOwner(sessionID, fence)
  redis.call('HSET', ownerKey,
    'session_id', sessionID,
    'server_id', serverID,
    'account_id', accountID,
    'fence', fence)
end

if redis.call('EXISTS', lockKey) == 0 then
  local fence = tostring(redis.call('INCR', fenceKey))
  redis.call('HSET', lockKey,
    'session_id', newSession,
    'server_id', serverID,
    'account_id', accountID,
    'fence', fence,
    'acquired_at', nowMS,
    'renewed_at', nowMS,
    'join_token_hash', tokenHash)
  redis.call('PEXPIRE', lockKey, ttlMS)
  writeOwner(newSession, fence)
  return {'acquired', newSession, fence, serverID, accountID, nowMS, nowMS}
end

local curSession = redis.call('HGET', lockKey, 'session_id')
local curServer = redis.call('HGET', lockKey, 'server_id')
local curAccount = redis.call('HGET', lockKey, 'account_id')
local curHash = redis.call('HGET', lockKey, 'join_token_hash')
local curFence = redis.call('HGET', lockKey, 'fence')
local acquired = redis.call('HGET', lockKey, 'acquired_at')
if (not curServer) then curServer = '' end

if curHash == tokenHash and curAccount == accountID and curServer == serverID then
  redis.call('HSET', lockKey, 'renewed_at', nowMS)
  redis.call('PEXPIRE', lockKey, ttlMS)
  writeOwner(curSession, curFence)
  return {'renewed', curSession, curFence, curServer, curAccount, acquired, nowMS}
end

if curHash == tokenHash and curAccount == accountID then
  return {'mismatch', '', '', curServer, '', '', ''}
end

return {'conflict', '', '', curServer, '', '', ''}
`

// Heartbeat extends the TTL only when session_id, server_id, and fence match the hash.
const heartbeatScript = `
local lockKey = KEYS[1]
local sessionID = ARGV[1]
local serverID = ARGV[2]
local fence = ARGV[3]
local nowMS = ARGV[4]
local ttlMS = tonumber(ARGV[5])

if redis.call('EXISTS', lockKey) == 0 then
  return {'expired'}
end

local curSession = redis.call('HGET', lockKey, 'session_id')
local curServer = redis.call('HGET', lockKey, 'server_id')
local curFence = redis.call('HGET', lockKey, 'fence')
if (not curServer) then curServer = '' end

if curSession ~= sessionID then
  return {'conflict', curServer}
end
if curServer ~= serverID or curFence ~= fence then
  return {'mismatch', curServer}
end

redis.call('HSET', lockKey, 'renewed_at', nowMS)
redis.call('PEXPIRE', lockKey, ttlMS)
local accountID = redis.call('HGET', lockKey, 'account_id')
local acquired = redis.call('HGET', lockKey, 'acquired_at')
return {'ok', curSession, curFence, curServer, accountID, acquired, nowMS}
`

// Release deletes the lock only for the current owner.
// The fence counter and the last-owner record stay, so a stale session cannot
// delete a later term, and a repeated release by the last owner is a no-op success.
const releaseScript = `
local lockKey = KEYS[1]
local ownerKey = KEYS[2]
local sessionID = ARGV[1]
local serverID = ARGV[2]
local fence = ARGV[3]

local function matches(key)
  if redis.call('EXISTS', key) == 0 then
    return false
  end
  local curSession = redis.call('HGET', key, 'session_id')
  local curServer = redis.call('HGET', key, 'server_id')
  local curFence = redis.call('HGET', key, 'fence')
  return curSession == sessionID and curServer == serverID and curFence == fence
end

if redis.call('EXISTS', lockKey) == 1 then
  if matches(lockKey) then
    redis.call('DEL', lockKey)
    return {'released'}
  end
  local holder = redis.call('HGET', lockKey, 'server_id')
  if (not holder) then holder = '' end
  local curSession = redis.call('HGET', lockKey, 'session_id')
  if curSession == sessionID then
    return {'mismatch', holder}
  end
  return {'conflict', holder}
end

if matches(ownerKey) then
  return {'already_absent'}
end
return {'expired'}
`

// Acquire implements character.LockStore.
func (s *SessionLocks) Acquire(ctx context.Context, characterID, serverID, accountID, joinTokenHash, newSessionID string, now time.Time) (string, character.Lock, string, error) {
	keys := []string{lockKey(characterID), fenceKey(characterID), ownerKey(characterID)}
	args := []any{serverID, accountID, joinTokenHash, strconv.FormatInt(now.UnixMilli(), 10), strconv.FormatInt(character.LockTTL.Milliseconds(), 10), newSessionID}
	row, err := runScript(ctx, s.client, acquireScript, keys, args)
	if err != nil {
		return "", character.Lock{}, "", err
	}
	status := row[0]
	holder := ""
	if len(row) > 3 {
		holder = row[3]
	}
	switch status {
	case "acquired", "renewed":
		lock, err := lockFromRow(characterID, joinTokenHash, row)
		if err != nil {
			return "", character.Lock{}, "", err
		}
		if status == "renewed" {
			lock.JoinTokenHash = joinTokenHash
		}
		return status, lock, "", nil
	case "conflict", "mismatch":
		return status, character.Lock{}, holder, nil
	default:
		return "", character.Lock{}, "", fmt.Errorf("acquire script status %q", status)
	}
}

// Heartbeat implements character.LockStore.
func (s *SessionLocks) Heartbeat(ctx context.Context, owner character.Owner, now time.Time) (character.Lock, string, error) {
	keys := []string{lockKey(owner.CharacterID)}
	args := []any{owner.SessionID, owner.ServerID, strconv.FormatInt(owner.Fence, 10), strconv.FormatInt(now.UnixMilli(), 10), strconv.FormatInt(character.LockTTL.Milliseconds(), 10)}
	row, err := runScript(ctx, s.client, heartbeatScript, keys, args)
	if err != nil {
		return character.Lock{}, "", err
	}
	switch row[0] {
	case "ok":
		lock, err := lockFromHeartbeat(owner.CharacterID, row)
		return lock, "", err
	case "expired":
		return character.Lock{}, "", character.ErrLockExpired
	case "mismatch":
		holder := ""
		if len(row) > 1 {
			holder = row[1]
		}
		return character.Lock{}, holder, character.ErrLockMismatch
	case "conflict":
		holder := ""
		if len(row) > 1 {
			holder = row[1]
		}
		return character.Lock{}, holder, character.ErrLockHeld
	default:
		return character.Lock{}, "", fmt.Errorf("heartbeat script status %q", row[0])
	}
}

// Release implements character.LockStore.
func (s *SessionLocks) Release(ctx context.Context, owner character.Owner) (bool, string, error) {
	keys := []string{lockKey(owner.CharacterID), ownerKey(owner.CharacterID)}
	args := []any{owner.SessionID, owner.ServerID, strconv.FormatInt(owner.Fence, 10)}
	row, err := runScript(ctx, s.client, releaseScript, keys, args)
	if err != nil {
		return false, "", err
	}
	switch row[0] {
	case "released":
		return false, "", nil
	case "already_absent":
		return true, "", nil
	case "expired":
		return false, "", character.ErrLockExpired
	case "mismatch":
		holder := ""
		if len(row) > 1 {
			holder = row[1]
		}
		return false, holder, character.ErrLockMismatch
	case "conflict":
		holder := ""
		if len(row) > 1 {
			holder = row[1]
		}
		return false, holder, character.ErrLockHeld
	default:
		return false, "", fmt.Errorf("release script status %q", row[0])
	}
}

// Get reads the current lock. A missing key means the term expired or was released.
func (s *SessionLocks) Get(ctx context.Context, characterID string) (character.Lock, error) {
	fields, err := s.client.HGetAll(ctx, lockKey(characterID)).Result()
	if err != nil {
		return character.Lock{}, err
	}
	if len(fields) == 0 {
		return character.Lock{}, character.ErrLockExpired
	}
	fence, err := strconv.ParseInt(fields["fence"], 10, 64)
	if err != nil {
		return character.Lock{}, fmt.Errorf("lock fence: %w", err)
	}
	acquired, err := strconv.ParseInt(fields["acquired_at"], 10, 64)
	if err != nil {
		return character.Lock{}, fmt.Errorf("lock acquired_at: %w", err)
	}
	renewed, err := strconv.ParseInt(fields["renewed_at"], 10, 64)
	if err != nil {
		return character.Lock{}, fmt.Errorf("lock renewed_at: %w", err)
	}
	return character.Lock{
		CharacterID:   characterID,
		SessionID:     fields["session_id"],
		ServerID:      fields["server_id"],
		AccountID:     fields["account_id"],
		Fence:         fence,
		AcquiredAt:    time.UnixMilli(acquired),
		RenewedAt:     time.UnixMilli(renewed),
		JoinTokenHash: fields["join_token_hash"],
	}, nil
}

func lockFromRow(characterID, tokenHash string, row []string) (character.Lock, error) {
	if len(row) < 7 {
		return character.Lock{}, fmt.Errorf("acquire script row %d", len(row))
	}
	fence, err := strconv.ParseInt(row[2], 10, 64)
	if err != nil {
		return character.Lock{}, fmt.Errorf("fence: %w", err)
	}
	acquired, err := strconv.ParseInt(row[5], 10, 64)
	if err != nil {
		return character.Lock{}, fmt.Errorf("acquired_at: %w", err)
	}
	renewed, err := strconv.ParseInt(row[6], 10, 64)
	if err != nil {
		return character.Lock{}, fmt.Errorf("renewed_at: %w", err)
	}
	return character.Lock{
		CharacterID:   characterID,
		SessionID:     row[1],
		ServerID:      row[3],
		AccountID:     row[4],
		Fence:         fence,
		AcquiredAt:    time.UnixMilli(acquired),
		RenewedAt:     time.UnixMilli(renewed),
		JoinTokenHash: tokenHash,
	}, nil
}

func lockFromHeartbeat(characterID string, row []string) (character.Lock, error) {
	if len(row) < 7 {
		return character.Lock{}, fmt.Errorf("heartbeat script row %d", len(row))
	}
	return lockFromRow(characterID, "", row)
}

func runScript(ctx context.Context, client *goredis.Client, src string, keys []string, args []any) ([]string, error) {
	raw, err := goredis.NewScript(src).Run(ctx, client, keys, args...).Result()
	if err != nil {
		return nil, err
	}
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, fmt.Errorf("script result %T", raw)
	}
	out := make([]string, len(items))
	for i, item := range items {
		switch v := item.(type) {
		case string:
			out[i] = v
		case nil:
			out[i] = ""
		default:
			out[i] = fmt.Sprint(v)
		}
	}
	return out, nil
}
