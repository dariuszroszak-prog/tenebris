package character

import (
	"errors"
	"testing"
)

func baseValidSnapshot() SnapshotDoc {
	return SnapshotDoc{
		CharacterID:     "chr_test_01",
		AccountID:       "11111111-1111-1111-1111-111111111111",
		SnapshotVersion: 0,
		Name:            "Vesper",
		Race:            "human",
		Alignment:       "light",
		ClassPath:       "guardian",
		WorldID:         SliceWorldID,
		Position:        Position{X: 0, Y: 0, Z: 0},
		Yaw:             0,
		Level:           1,
		XP:              0,
		Stats:           Stats{STR: 10, DEX: 8, INT: 5, WIS: 7, VIT: 12},
		Resources:       Resources{HP: 100, HPMax: 100, Energy: 50, EnergyMax: 50},
		Inventory: Inventory{
			Equipped: &Equipped{},
			Bag:      []Item{},
		},
		Currencies: []Currency{{CurrencyID: "gold", Amount: 0}},
	}
}

func TestPrepareCreate(t *testing.T) {
	t.Run("creates valid snapshot with version 1 and backend instance IDs", func(t *testing.T) {
		doc := baseValidSnapshot()
		doc.Inventory.Bag = []Item{
			{DefinitionID: "IT_WolfEssence", Rarity: "common", Quantity: 5},
		}
		created, err := prepareCreate(doc)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if created.SnapshotVersion != 1 {
			t.Fatalf("expected snapshot_version=1, got %d", created.SnapshotVersion)
		}
		if len(created.Inventory.Bag) != 1 || created.Inventory.Bag[0].InstanceID == "" {
			t.Fatalf("expected backend-assigned instance_id for bag item")
		}
	})
	t.Run("rejects non-zero snapshot_version", func(t *testing.T) {
		doc := baseValidSnapshot()
		doc.SnapshotVersion = 1
		if _, err := prepareCreate(doc); !errors.Is(err, ErrInvalidSnapshot) {
			t.Fatalf("expected ErrInvalidSnapshot, got %v", err)
		}
	})
	t.Run("rejects client-supplied instance_id on create", func(t *testing.T) {
		doc := baseValidSnapshot()
		doc.Inventory.Bag = []Item{
			{InstanceID: "11111111-1111-1111-1111-111111111111", DefinitionID: "IT_WolfEssence", Rarity: "common", Quantity: 1},
		}
		if _, err := prepareCreate(doc); !errors.Is(err, ErrInvalidSnapshot) {
			t.Fatalf("expected ErrInvalidSnapshot, got %v", err)
		}
	})
}

func TestApplyGrant(t *testing.T) {
	t.Run("stacks WolfEssence up to limit", func(t *testing.T) {
		doc := baseValidSnapshot()
		doc.Inventory.Bag = []Item{
			{InstanceID: "inst-wolf", DefinitionID: "IT_WolfEssence", Rarity: "common", Quantity: 3},
		}
		if err := applyGrant(&doc, &Grant{DefinitionID: "IT_WolfEssence", Quantity: 7}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if doc.Inventory.Bag[0].Quantity != 10 {
			t.Fatalf("expected quantity=10, got %d", doc.Inventory.Bag[0].Quantity)
		}
	})
	t.Run("rejects WolfEssence exceeding 1_000_000", func(t *testing.T) {
		doc := baseValidSnapshot()
		doc.Inventory.Bag = []Item{
			{InstanceID: "inst-wolf", DefinitionID: "IT_WolfEssence", Rarity: "common", Quantity: 999_950},
		}
		if err := applyGrant(&doc, &Grant{DefinitionID: "IT_WolfEssence", Quantity: 100}); !errors.Is(err, ErrInvalidSnapshot) {
			t.Fatalf("expected ErrInvalidSnapshot, got %v", err)
		}
	})
	t.Run("rejects duplicate non-stackable item already in bag", func(t *testing.T) {
		doc := baseValidSnapshot()
		doc.Inventory.Bag = []Item{
			{InstanceID: "inst-blade", DefinitionID: "IT_RustyIronBlade", Rarity: "common", Quantity: 1},
		}
		if err := applyGrant(&doc, &Grant{DefinitionID: "IT_RustyIronBlade", Quantity: 1}); !errors.Is(err, ErrInvalidSnapshot) {
			t.Fatalf("expected ErrInvalidSnapshot, got %v", err)
		}
	})
	t.Run("rejects non-stackable grant with quantity greater than 1", func(t *testing.T) {
		doc := baseValidSnapshot()
		if err := applyGrant(&doc, &Grant{DefinitionID: "IT_RustyIronBlade", Quantity: 2}); !errors.Is(err, ErrInvalidSnapshot) {
			t.Fatalf("expected ErrInvalidSnapshot, got %v", err)
		}
	})
}