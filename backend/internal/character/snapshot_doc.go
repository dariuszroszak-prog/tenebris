package character

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// SliceWorldID is the only zone the vertical slice persists.
const SliceWorldID = "radiant_reach_borderlands"

var slotNames = []string{
	"head", "chest", "gloves", "legs", "boots",
	"main_hand", "off_hand", "necklace", "earrings", "rings",
}

// SnapshotDoc is the authoritative character record stored in PostgreSQL.
type SnapshotDoc struct {
	CharacterID     string     `json:"character_id"`
	AccountID       string     `json:"account_id"`
	SnapshotVersion int64      `json:"snapshot_version,omitempty"`
	Name            string     `json:"name"`
	Race            string     `json:"race"`
	Alignment       string     `json:"alignment"`
	ClassPath       string     `json:"class_path"`
	WorldID         string     `json:"world_id"`
	Position        Position   `json:"position"`
	Yaw             float64    `json:"yaw"`
	Level           int        `json:"level"`
	XP              int        `json:"xp"`
	Stats           Stats      `json:"stats"`
	Resources       Resources  `json:"resources"`
	Inventory       Inventory  `json:"inventory"`
	Currencies      []Currency `json:"currencies"`
}

// Stats are the primary attributes.
type Stats struct {
	STR int `json:"str"`
	DEX int `json:"dex"`
	INT int `json:"int"`
	WIS int `json:"wis"`
	VIT int `json:"vit"`
}

// Position is the dedicated server transform in Unreal centimeters.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// Resources are the persisted health and energy pools.
type Resources struct {
	HP        int `json:"hp"`
	HPMax     int `json:"hp_max"`
	Energy    int `json:"energy"`
	EnergyMax int `json:"energy_max"`
}

// Inventory is the explicit equipment and bag. It is not a free-form blob.
type Inventory struct {
	Equipped *Equipped `json:"equipped"`
	Bag      []Item    `json:"bag"`
}

// Equipped is one item or null for each accepted slot.
type Equipped struct {
	Head     *Item `json:"head"`
	Chest    *Item `json:"chest"`
	Gloves   *Item `json:"gloves"`
	Legs     *Item `json:"legs"`
	Boots    *Item `json:"boots"`
	MainHand *Item `json:"main_hand"`
	OffHand  *Item `json:"off_hand"`
	Necklace *Item `json:"necklace"`
	Earrings *Item `json:"earrings"`
	Rings    *Item `json:"rings"`
}

// Item is one backend-issued instance.
type Item struct {
	InstanceID   string `json:"instance_id,omitempty"`
	DefinitionID string `json:"definition_id"`
	Rarity       string `json:"rarity"`
	Quantity     int    `json:"quantity,omitempty"`
}

// Currency is one named balance. The slice uses gold.
type Currency struct {
	CurrencyID string `json:"currency_id"`
	Amount     int    `json:"amount"`
}

// Grant is a loot addition. The backend allocates instance_id.
type Grant struct {
	DefinitionID string `json:"definition_id"`
	Quantity     int    `json:"quantity"`
}

// UnmarshalJSON requires every equipment slot key.
func (e *Equipped) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw) != len(slotNames) {
		return fmt.Errorf("%w: equipped slots", ErrInvalidSnapshot)
	}
	targets := e.pointers()
	for i, name := range slotNames {
		value, ok := raw[name]
		if !ok {
			return fmt.Errorf("%w: missing slot %s", ErrInvalidSnapshot, name)
		}
		if err := decodeSlot(targets[i], value); err != nil {
			return err
		}
	}
	return nil
}

func (e *Equipped) pointers() []**Item {
	return []**Item{
		&e.Head, &e.Chest, &e.Gloves, &e.Legs, &e.Boots,
		&e.MainHand, &e.OffHand, &e.Necklace, &e.Earrings, &e.Rings,
	}
}

func decodeSlot(dst **Item, raw json.RawMessage) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		*dst = nil
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var item Item
	if err := dec.Decode(&item); err != nil {
		return fmt.Errorf("%w: slot item", ErrInvalidSnapshot)
	}
	*dst = &item
	return nil
}

func marshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
