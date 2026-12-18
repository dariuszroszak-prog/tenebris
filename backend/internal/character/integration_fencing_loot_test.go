//go:build integration

package character

import (
"bytes"
"encoding/json"
"fmt"
"io"
"net/http"
"testing"
"time"
)

func createTestCharacter(t *testing.T, client *http.Client, baseURL, charID string) SnapshotDoc {
t.Helper()

doc := baseValidSnapshot()
doc.CharacterID = charID
doc.SnapshotVersion = 0

raw, err := json.Marshal(doc)
if err != nil {
t.Fatal(err)
}
resp, err := client.Post(baseURL+"/v1/characters", "application/json", bytes.NewReader(raw))
if err != nil {
t.Fatalf("create character failed: %v", err)
}
body, _ := io.ReadAll(resp.Body)
_ = resp.Body.Close()
if resp.StatusCode != http.StatusCreated {
t.Fatalf("unexpected create status %d: %s", resp.StatusCode, string(body))
}
return doc
}

func assertErrorCode(t *testing.T, body []byte, wantCode string) {
t.Helper()

var errResp struct {
Code string `json:"code"`
}
if err := json.Unmarshal(body, &errResp); err != nil {
t.Fatalf("unmarshal error body %q: %v", string(body), err)
}
if errResp.Code != wantCode {
t.Fatalf("expected error code %q, got %q (body: %s)", wantCode, errResp.Code, string(body))
}
}

func TestSessionFencingForeignTokenAndLoot(t *testing.T) {
baseURL := apiBaseURL()
client := &http.Client{Timeout: 5 * time.Second}

charID := fmt.Sprintf("chr_fence_%d", time.Now().UnixNano())
otherCharID := fmt.Sprintf("chr_other_%d", time.Now().UnixNano())

doc := createTestCharacter(t, client, baseURL, charID)
otherDoc := createTestCharacter(t, client, baseURL, otherCharID)

// 1. Cudzy join_token (dla otherCharID) nie moe przej sesji charID.
foreignTokenReq, _ := json.Marshal(map[string]any{
"account_id":   otherDoc.AccountID,
"character_id": otherCharID,
})
respForeignTok, err := client.Post(baseURL+"/v1/auth/join-tokens", "application/json", bytes.NewReader(foreignTokenReq))
if err != nil {
t.Fatalf("issue foreign token failed: %v", err)
}
rawForeignTok, _ := io.ReadAll(respForeignTok.Body)
_ = respForeignTok.Body.Close()
if respForeignTok.StatusCode != http.StatusOK && respForeignTok.StatusCode != http.StatusCreated {
t.Fatalf("unexpected foreign token status %d: %s", respForeignTok.StatusCode, string(rawForeignTok))
}
var foreignTokResp struct {
Token string `json:"token"`
}
if err := json.Unmarshal(rawForeignTok, &foreignTokResp); err != nil {
t.Fatalf("unmarshal foreign token: %v", err)
}

foreignLockReq, _ := json.Marshal(map[string]any{
"character_id": charID,
"server_id":    "srv-rogue-01",
"join_token":   foreignTokResp.Token,
})
respForeignLock, err := client.Post(baseURL+"/v1/characters/"+charID+"/session", "application/json", bytes.NewReader(foreignLockReq))
if err != nil {
t.Fatalf("foreign session lock failed: %v", err)
}
rawForeignLock, _ := io.ReadAll(respForeignLock.Body)
_ = respForeignLock.Body.Close()
if respForeignLock.StatusCode == http.StatusOK {
t.Fatalf("expected foreign join_token to be rejected, got 200: %s", string(rawForeignLock))
}

// 2. Poprawna sesja dla srv-a i zapis operacj loot (wersja 1 -> 2).
lockA := acquireTestSession(t, client, baseURL, charID, "srv-a", doc)
defer releaseTestSession(t, client, baseURL, charID, "srv-b", lockA)

saveDoc := baseValidSnapshot()
saveDoc.CharacterID = charID
saveDoc.SnapshotVersion = 1

grant := Grant{
DefinitionID: "WolfEssence",
Quantity:     5,
}
lootPayload := saveBody{
Operation:           "loot",
SessionID:           lockA.SessionID,
ServerID:            "srv-a",
Fence:               lockA.Fence,
BaseSnapshotVersion: 1,
Snapshot:            &saveDoc,
Grant:               &grant,
}
rawLoot, err := json.Marshal(lootPayload)
if err != nil {
t.Fatal(err)
}
lootKey, err := newUUIDv4()
if err != nil {
t.Fatal(err)
}

reqLoot, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(rawLoot))
if err != nil {
t.Fatal(err)
}
reqLoot.Header.Set("Content-Type", "application/json")
reqLoot.Header.Set("Idempotency-Key", lootKey)

respLoot, err := client.Do(reqLoot)
if err != nil {
t.Fatalf("loot save failed: %v", err)
}
rawRespLoot, _ := io.ReadAll(respLoot.Body)
_ = respLoot.Body.Close()
if respLoot.StatusCode != http.StatusOK {
t.Fatalf("unexpected loot save status %d: %s", respLoot.StatusCode, string(rawRespLoot))
}

// 3. Zwolnienie sesji przez srv-a i ponowne przejcie przez srv-b (nowy fence / session_id).
releaseTestSession(t, client, baseURL, charID, "srv-a", lockA)
lockB := acquireTestSession(t, client, baseURL, charID, "srv-b", doc)
defer releaseTestSession(t, client, baseURL, charID, "srv-b", lockB)

// Stary waciciel (lockA) próbuje zapisa wersj 2 -> 3 po fencing/release.
staleDoc := baseValidSnapshot()
staleDoc.CharacterID = charID
staleDoc.SnapshotVersion = 2

stalePayload := saveBody{
Operation:           "auto_save",
SessionID:           lockA.SessionID,
ServerID:            "srv-a",
Fence:               lockA.Fence,
BaseSnapshotVersion: 2,
Snapshot:            &staleDoc,
}
rawStale, err := json.Marshal(stalePayload)
if err != nil {
t.Fatal(err)
}
staleKey, err := newUUIDv4()
if err != nil {
t.Fatal(err)
}

reqStale, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(rawStale))
if err != nil {
t.Fatal(err)
}
reqStale.Header.Set("Content-Type", "application/json")
reqStale.Header.Set("Idempotency-Key", staleKey)

respStale, err := client.Do(reqStale)
if err != nil {
t.Fatalf("stale save failed: %v", err)
}
rawRespStale, _ := io.ReadAll(respStale.Body)
_ = respStale.Body.Close()
if respStale.StatusCode == http.StatusOK {
t.Fatalf("expected stale owner save to be rejected, got 200: %s", string(rawRespStale))
}
if respStale.StatusCode == http.StatusConflict {
assertErrorCode(t, rawRespStale, "lock_fence_mismatch")
}
}
