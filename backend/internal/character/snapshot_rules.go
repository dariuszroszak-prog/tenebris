package character

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"unicode"
)

var (
	// ErrNotFound means the character has no snapshot row.
	ErrNotFound = errors.New("snapshot not found")
	// ErrCharacterExists means create was asked to overwrite a character.
	ErrCharacterExists = errors.New("character exists")
	// ErrVersionConflict means base_snapshot_version is not the stored revision.
	ErrVersionConflict = errors.New("snapshot version conflict")
	// ErrIdempotencyMismatch means the key was already used for another payload.
	ErrIdempotencyMismatch = errors.New("idempotency mismatch")
	// ErrIdempotencyInProgress means the same key is still inside another attempt.
	ErrIdempotencyInProgress = errors.New("idempotency in progress")
	// ErrInvalidSnapshot means the payload breaks a persistence rule.
	ErrInvalidSnapshot = errors.New("invalid snapshot")
)

var (
	rarities = map[string]struct{}{
		"common": {}, "uncommon": {}, "rare": {}, "epic": {}, "legendary": {},
	}
	definitions = map[string]bool{
		"IT_RustyIronBlade":  false,
		"IT_LightGuardArmor": false,
		"IT_WolfEssence":     true,
	}
	races      = map[string]struct{}{"human": {}, "elf": {}, "orc": {}, "forged": {}}
	alignments = map[string]struct{}{"light": {}, "miasma": {}}
)

func reject(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidSnapshot, reason)
}

// prepareCreate checks a new character and fills backend-issued instance ids.
// The stored revision starts at 1.
func prepareCreate(doc SnapshotDoc) (SnapshotDoc, error) {
	if doc.SnapshotVersion != 0 {
		return SnapshotDoc{}, reject("snapshot_version is assigned by the backend")
	}
	if err := checkIdentityShape(doc); err != nil {
		return SnapshotDoc{}, err
	}
	if err := checkProgressShape(doc); err != nil {
		return SnapshotDoc{}, err
	}
	if err := checkResourcesShape(doc.Resources); err != nil {
		return SnapshotDoc{}, err
	}
	if err := checkPosition(doc); err != nil {
		return SnapshotDoc{}, err
	}
	if err := checkGold(doc, -1); err != nil {
		return SnapshotDoc{}, err
	}
	if err := normalizeItems(&doc, false); err != nil {
		return SnapshotDoc{}, err
	}
	if err := allocateInstances(&doc); err != nil {
		return SnapshotDoc{}, err
	}
	doc.SnapshotVersion = 1
	return doc, nil
}

func buildNext(stored SnapshotDoc, operation string, base int64, proposed SnapshotDoc, grant *Grant) (SnapshotDoc, error) {
	if proposed.SnapshotVersion != 0 && proposed.SnapshotVersion != base {
		return SnapshotDoc{}, reject("snapshot_version does not match base_snapshot_version")
	}
	if proposed.CharacterID != stored.CharacterID || proposed.AccountID != stored.AccountID {
		return SnapshotDoc{}, reject("character identity")
	}
	if proposed.Name != stored.Name || proposed.Race != stored.Race || proposed.Alignment != stored.Alignment || proposed.ClassPath != stored.ClassPath {
		return SnapshotDoc{}, reject("character identity")
	}
	if proposed.WorldID != SliceWorldID {
		return SnapshotDoc{}, reject("world_id")
	}
	if proposed.Stats != stored.Stats {
		return SnapshotDoc{}, reject("stats")
	}
	delta := proposed.Level - stored.Level
	if proposed.Level < 1 || proposed.Level > 5 || delta < -1 || delta > 1 {
		return SnapshotDoc{}, reject("level")
	}
	if proposed.XP < 0 || proposed.XP > 1_000_000_000 {
		return SnapshotDoc{}, reject("xp")
	}
	if err := checkResourcesShape(proposed.Resources); err != nil {
		return SnapshotDoc{}, err
	}
	if proposed.Level == stored.Level && (proposed.Resources.HPMax != stored.Resources.HPMax || proposed.Resources.EnergyMax != stored.Resources.EnergyMax) {
		return SnapshotDoc{}, reject("resource maximum")
	}
	if err := checkPosition(proposed); err != nil {
		return SnapshotDoc{}, err
	}
	if err := checkGold(proposed, goldAmount(stored)); err != nil {
		return SnapshotDoc{}, err
	}
	if err := normalizeItems(&proposed, true); err != nil {
		return SnapshotDoc{}, err
	}
	storedSet, err := itemSet(stored)
	if err != nil {
		return SnapshotDoc{}, err
	}
	proposedSet, err := itemSet(proposed)
	if err != nil {
		return SnapshotDoc{}, err
	}
	if !sameItems(storedSet, proposedSet) {
		return SnapshotDoc{}, reject("inventory")
	}
	if operation == "loot" {
		if err := applyGrant(&proposed, grant); err != nil {
			return SnapshotDoc{}, err
		}
	} else if grant != nil {
		return SnapshotDoc{}, reject("grant")
	}
	proposed.SnapshotVersion = stored.SnapshotVersion + 1
	return proposed, nil
}

func checkIdentityShape(doc SnapshotDoc) error {
	if !validOpaqueID(doc.CharacterID, 64) || !validOpaqueID(doc.AccountID, 64) {
		return reject("character_id or account_id")
	}
	if doc.WorldID != SliceWorldID {
		return reject("world_id")
	}
	if _, ok := races[doc.Race]; !ok {
		return reject("race")
	}
	if _, ok := alignments[doc.Alignment]; !ok {
		return reject("alignment")
	}
	if doc.ClassPath != "" && doc.ClassPath != "guardian" {
		return reject("class_path")
	}
	if !validName(doc.Name) {
		return reject("name")
	}
	for _, stat := range []int{doc.Stats.STR, doc.Stats.DEX, doc.Stats.INT, doc.Stats.WIS, doc.Stats.VIT} {
		if stat < 1 || stat > 999 {
			return reject("stats")
		}
	}
	return nil
}

func checkProgressShape(doc SnapshotDoc) error {
	if doc.Level < 1 || doc.Level > 5 {
		return reject("level")
	}
	if doc.XP < 0 || doc.XP > 1_000_000_000 {
		return reject("xp")
	}
	return nil
}

func checkResourcesShape(res Resources) error {
	if res.HPMax < 1 || res.EnergyMax < 1 || res.HP < 0 || res.Energy < 0 || res.HP > res.HPMax || res.Energy > res.EnergyMax {
		return reject("resources")
	}
	return nil
}

func checkPosition(doc SnapshotDoc) error {
	if !finiteCoord(doc.Position.X) || !finiteCoord(doc.Position.Y) || !finiteCoord(doc.Position.Z) || !finiteYaw(doc.Yaw) {
		return reject("position")
	}
	return nil
}

func finiteCoord(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= -1e7 && v <= 1e7
}

func finiteYaw(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= -1e6 && v <= 1e6
}

func checkGold(doc SnapshotDoc, previous int) error {
	if len(doc.Currencies) != 1 || doc.Currencies[0].CurrencyID != "gold" {
		return reject("currencies")
	}
	amount := doc.Currencies[0].Amount
	if amount < 0 || amount > 1_000_000_000 {
		return reject("currencies")
	}
	if previous >= 0 && amount != previous {
		return reject("currencies")
	}
	return nil
}

func goldAmount(doc SnapshotDoc) int {
	if len(doc.Currencies) != 1 {
		return 0
	}
	return doc.Currencies[0].Amount
}

func validName(name string) bool {
	if len(name) < 1 || len(name) > 32 {
		return false
	}
	for i, r := range name {
		if r > unicode.MaxASCII {
			return false
		}
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r == ' ' || r == '-' || r == '\'' {
			if i == 0 && r == ' ' {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func normalizeItems(doc *SnapshotDoc, requireInstance bool) error {
	if doc.Inventory.Equipped == nil {
		return reject("inventory")
	}
	if doc.Inventory.Bag == nil {
		doc.Inventory.Bag = []Item{}
	}
	seenDef := map[string]int{}
	for _, item := range doc.Inventory.Equipped.pointers() {
		if *item == nil {
			continue
		}
		if err := normalizeItem(*item, true, requireInstance); err != nil {
			return err
		}
		(*item).Quantity = 0
		seenDef[(*item).DefinitionID]++
	}
	for i := range doc.Inventory.Bag {
		if err := normalizeItem(&doc.Inventory.Bag[i], false, requireInstance); err != nil {
			return err
		}
		seenDef[doc.Inventory.Bag[i].DefinitionID] += doc.Inventory.Bag[i].Quantity
	}
	for def, count := range seenDef {
		stackable := definitions[def]
		if !stackable && count != 1 {
			return reject("inventory")
		}
	}
	if requireInstance {
		if _, err := itemSet(*doc); err != nil {
			return err
		}
	}
	return nil
}

func normalizeItem(item *Item, equipped, requireInstance bool) error {
	stackable, ok := definitions[item.DefinitionID]
	if !ok {
		return reject("definition_id")
	}
	if _, ok := rarities[item.Rarity]; !ok {
		return reject("rarity")
	}
	if stackable && equipped {
		return reject("inventory")
	}
	if requireInstance {
		if !validOpaqueID(item.InstanceID, 64) {
			return reject("instance_id")
		}
	} else if item.InstanceID != "" {
		return reject("instance_id")
	}
	if equipped {
		if item.Quantity != 0 && item.Quantity != 1 {
			return reject("quantity")
		}
		return nil
	}
	if item.Quantity < 1 || item.Quantity > 1_000_000 {
		return reject("quantity")
	}
	if !stackable && item.Quantity != 1 {
		return reject("quantity")
	}
	return nil
}

func allocateInstances(doc *SnapshotDoc) error {
	for _, item := range doc.Inventory.Equipped.pointers() {
		if *item == nil {
			continue
		}
		id, err := newUUIDv4()
		if err != nil {
			return err
		}
		(*item).InstanceID = id
	}
	for i := range doc.Inventory.Bag {
		id, err := newUUIDv4()
		if err != nil {
			return err
		}
		doc.Inventory.Bag[i].InstanceID = id
	}
	return nil
}

func applyGrant(doc *SnapshotDoc, grant *Grant) error {
	if grant == nil || grant.Quantity < 1 || grant.Quantity > 100 {
		return reject("grant")
	}
	stackable, ok := definitions[grant.DefinitionID]
	if !ok {
		return reject("definition_id")
	}
	if stackable {
		for i := range doc.Inventory.Bag {
			if doc.Inventory.Bag[i].DefinitionID != grant.DefinitionID {
				continue
			}
			sum := doc.Inventory.Bag[i].Quantity + grant.Quantity
			if sum > 1_000_000 {
				return reject("quantity")
			}
			doc.Inventory.Bag[i].Quantity = sum
			return nil
		}
		id, err := newUUIDv4()
		if err != nil {
			return err
		}
		doc.Inventory.Bag = append(doc.Inventory.Bag, Item{
			InstanceID:   id,
			DefinitionID: grant.DefinitionID,
			Rarity:       "common",
			Quantity:     grant.Quantity,
		})
		return nil
	}
	if grant.Quantity != 1 {
		return reject("grant")
	}
	set, err := itemSet(*doc)
	if err != nil {
		return err
	}
	for _, item := range set {
		if item.DefinitionID == grant.DefinitionID {
			return reject("inventory")
		}
	}
	id, err := newUUIDv4()
	if err != nil {
		return err
	}
	doc.Inventory.Bag = append(doc.Inventory.Bag, Item{
		InstanceID:   id,
		DefinitionID: grant.DefinitionID,
		Rarity:       "common",
		Quantity:     1,
	})
	return nil
}

type itemIdentity struct {
	DefinitionID string
	Rarity       string
	Quantity     int
}

func itemSet(doc SnapshotDoc) (map[string]itemIdentity, error) {
	if doc.Inventory.Equipped == nil {
		return nil, reject("inventory")
	}
	out := map[string]itemIdentity{}
	add := func(item *Item, qty int) error {
		if item == nil {
			return nil
		}
		if _, exists := out[item.InstanceID]; exists {
			return reject("instance_id")
		}
		out[item.InstanceID] = itemIdentity{DefinitionID: item.DefinitionID, Rarity: item.Rarity, Quantity: qty}
		return nil
	}
	for _, item := range doc.Inventory.Equipped.pointers() {
		if err := add(*item, 1); err != nil {
			return nil, err
		}
	}
	for i := range doc.Inventory.Bag {
		if err := add(&doc.Inventory.Bag[i], doc.Inventory.Bag[i].Quantity); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func sameItems(a, b map[string]itemIdentity) bool {
	if len(a) != len(b) {
		return false
	}
	for id, item := range a {
		other, ok := b[id]
		if !ok || other != item {
			return false
		}
	}
	return true
}

func payloadHash(operation, characterID, sessionID string, base int64, snap SnapshotDoc, grant *Grant) (string, error) {
	rawSnap, err := marshalJSON(snap)
	if err != nil {
		return "", err
	}
	var generic any
	if err := json.Unmarshal(rawSnap, &generic); err != nil {
		return "", err
	}
	payload := map[string]any{
		"base_snapshot_version": base,
		"character_id":          characterID,
		"operation":             operation,
		"session_id":            sessionID,
		"snapshot":              generic,
	}
	if grant != nil {
		payload["grant"] = map[string]any{
			"definition_id": grant.DefinitionID,
			"quantity":      grant.Quantity,
		}
	}
	canon, err := canonicalize(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)
	return hex.EncodeToString(sum[:]), nil
}

func canonicalize(v any) ([]byte, error) {
	var buf bytesBuffer
	if err := writeCanon(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type bytesBuffer struct {
	data []byte
}

func (b *bytesBuffer) WriteByte(c byte) error {
	b.data = append(b.data, c)
	return nil
}

func (b *bytesBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *bytesBuffer) Bytes() []byte { return b.data }

func writeCanon(buf *bytesBuffer, v any) error {
	switch value := v.(type) {
	case nil:
		_, err := buf.Write([]byte("null"))
		return err
	case bool:
		if value {
			_, err := buf.Write([]byte("true"))
			return err
		}
		_, err := buf.Write([]byte("false"))
		return err
	case string:
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		_, err = buf.Write(raw)
		return err
	case float64:
		if math.Trunc(value) == value && !math.IsInf(value, 0) && value >= math.MinInt64 && value <= math.MaxInt64 {
			_, err := buf.Write([]byte(fmt.Sprintf("%d", int64(value))))
			return err
		}
		_, err := buf.Write([]byte(strconv.FormatFloat(value, 'f', -1, 64)))
		return err
	case int:
		_, err := buf.Write([]byte(fmt.Sprintf("%d", value)))
		return err
	case int64:
		_, err := buf.Write([]byte(fmt.Sprintf("%d", value)))
		return err
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if err := buf.WriteByte('{'); err != nil {
			return err
		}
		for i, key := range keys {
			if i > 0 {
				if err := buf.WriteByte(','); err != nil {
					return err
				}
			}
			raw, err := json.Marshal(key)
			if err != nil {
				return err
			}
			if _, err := buf.Write(raw); err != nil {
				return err
			}
			if err := buf.WriteByte(':'); err != nil {
				return err
			}
			if err := writeCanon(buf, value[key]); err != nil {
				return err
			}
		}
		return buf.WriteByte('}')
	case []any:
		if err := buf.WriteByte('['); err != nil {
			return err
		}
		for i, item := range value {
			if i > 0 {
				if err := buf.WriteByte(','); err != nil {
					return err
				}
			}
			if err := writeCanon(buf, item); err != nil {
				return err
			}
		}
		return buf.WriteByte(']')
	default:
		return fmt.Errorf("canonical type %T", v)
	}
}
