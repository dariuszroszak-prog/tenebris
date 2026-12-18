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

func acquireTestSession(t *testing.T, client *http.Client, baseURL, charID, serverID string, doc SnapshotDoc) sessionAcquireResp {
	t.Helper()

	issueReqBody, err := json.Marshal(map[string]any{
		"account_id":   doc.AccountID,
		"character_id": charID,
	})
	if err != nil {
		t.Fatal(err)
	}
	respToken, err := client.Post(baseURL+"/v1/auth/join-tokens", "application/json", bytes.NewReader(issueReqBody))
	if err != nil {
		t.Fatalf("issue join token failed: %v", err)
	}
	rawTokenBody, _ := io.ReadAll(respToken.Body)
	_ = respToken.Body.Close()
	if respToken.StatusCode != http.StatusOK && respToken.StatusCode != http.StatusCreated {
		t.Fatalf("unexpected token status: %d body: %s", respToken.StatusCode, string(rawTokenBody))
	}

	var tokenResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rawTokenBody, &tokenResp); err != nil {
		t.Fatalf("unmarshal token response: %v", err)
	}

	lockReqBody, err := json.Marshal(map[string]any{
		"character_id": charID,
		"server_id":    serverID,
		"join_token":   tokenResp.Token,
	})
	if err != nil {
		t.Fatal(err)
	}
	respLock, err := client.Post(baseURL+"/v1/characters/"+charID+"/session", "application/json", bytes.NewReader(lockReqBody))
	if err != nil {
		t.Fatalf("session acquire failed: %v", err)
	}
	rawLockBody, _ := io.ReadAll(respLock.Body)
	_ = respLock.Body.Close()
	if respLock.StatusCode != http.StatusOK {
		t.Fatalf("unexpected session status: %d body: %s", respLock.StatusCode, string(rawLockBody))
	}

	var lockResp sessionAcquireResp
	if err := json.Unmarshal(rawLockBody, &lockResp); err != nil {
		t.Fatalf("unmarshal session response: %v", err)
	}
	return lockResp
}

func releaseTestSession(t *testing.T, client *http.Client, baseURL, charID, serverID string, lockResp sessionAcquireResp) {
	t.Helper()

	releaseBody, err := json.Marshal(map[string]any{
		"character_id": charID,
		"session_id":   lockResp.SessionID,
		"server_id":    serverID,
		"fence":        lockResp.Fence,
	})
	if err != nil {
		t.Fatal(err)
	}
	respRel, err := client.Post(baseURL+"/v1/characters/"+charID+"/session/release", "application/json", bytes.NewReader(releaseBody))
	if err != nil {
		t.Fatalf("session release failed: %v", err)
	}
	rawRelBody, _ := io.ReadAll(respRel.Body)
	_ = respRel.Body.Close()
	if respRel.StatusCode != http.StatusOK && respRel.StatusCode != http.StatusNoContent {
		t.Fatalf("unexpected release status: %d body: %s", respRel.StatusCode, string(rawRelBody))
	}
}

func TestSaveVersionConflictAndIdempotencyMismatch(t *testing.T) {
	baseURL := apiBaseURL()
	client := &http.Client{Timeout: 5 * time.Second}

	charID := fmt.Sprintf("chr_conf_%d", time.Now().UnixNano())
	serverID := "srv-conf-01"

	doc := baseValidSnapshot()
	doc.CharacterID = charID
	doc.SnapshotVersion = 0

	rawCreate, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	respCreate, err := client.Post(baseURL+"/v1/characters", "application/json", bytes.NewReader(rawCreate))
	if err != nil {
		t.Fatalf("create request failed: %v", err)
	}
	rawCreateBody, _ := io.ReadAll(respCreate.Body)
	_ = respCreate.Body.Close()
	if respCreate.StatusCode != http.StatusCreated {
		t.Fatalf("unexpected create status: %d body: %s", respCreate.StatusCode, string(rawCreateBody))
	}

	lockResp := acquireTestSession(t, client, baseURL, charID, serverID, doc)
	defer releaseTestSession(t, client, baseURL, charID, serverID, lockResp)

	// 1. Poprawny zapis bazowy (1 -> 2).
	saveDoc := baseValidSnapshot()
	saveDoc.CharacterID = charID
	saveDoc.SnapshotVersion = 1

	firstPayload := saveBody{
		Operation:           "auto_save",
		SessionID:           lockResp.SessionID,
		ServerID:            serverID,
		Fence:               lockResp.Fence,
		BaseSnapshotVersion: 1,
		Snapshot:            &saveDoc,
	}
	rawFirst, err := json.Marshal(firstPayload)
	if err != nil {
		t.Fatal(err)
	}
	firstKey, err := newUUIDv4()
	if err != nil {
		t.Fatal(err)
	}

	req1, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(rawFirst))
	if err != nil {
		t.Fatal(err)
	}
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("Idempotency-Key", firstKey)

	resp1, err := client.Do(req1)
	if err != nil {
		t.Fatalf("first save failed: %v", err)
	}
	rawResp1, _ := io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK {
		t.Fatalf("unexpected first save status %d: %s", resp1.StatusCode, string(rawResp1))
	}

	// 2. Ponowny zapis z tym samym Idempotency-Key, ale innym payloadem -> 409 idempotency_mismatch.
	otherDoc := baseValidSnapshot()
	otherDoc.CharacterID = charID
	otherDoc.SnapshotVersion = 1
	otherDoc.AccountID = doc.AccountID + "_other"

	mismatchPayload := saveBody{
		Operation:           "logout_save",
		SessionID:           lockResp.SessionID,
		ServerID:            serverID,
		Fence:               lockResp.Fence,
		BaseSnapshotVersion: 1,
		Snapshot:            &otherDoc,
	}
	rawMismatch, err := json.Marshal(mismatchPayload)
	if err != nil {
		t.Fatal(err)
	}

	reqMismatch, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(rawMismatch))
	if err != nil {
		t.Fatal(err)
	}
	reqMismatch.Header.Set("Content-Type", "application/json")
	reqMismatch.Header.Set("Idempotency-Key", firstKey)

	respMismatch, err := client.Do(reqMismatch)
	if err != nil {
		t.Fatalf("mismatch save failed: %v", err)
	}
	rawRespMismatch, _ := io.ReadAll(respMismatch.Body)
	_ = respMismatch.Body.Close()
	if respMismatch.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for idempotency mismatch, got %d: %s", respMismatch.StatusCode, string(rawRespMismatch))
	}

	// 3. Zapis z nowym kluczem, ale przestarzałym base_snapshot_version=1 -> 409 snapshot_version_conflict.
	secondKey, err := newUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	reqConflict, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(rawFirst))
	if err != nil {
		t.Fatal(err)
	}
	reqConflict.Header.Set("Content-Type", "application/json")
	reqConflict.Header.Set("Idempotency-Key", secondKey)

	respConflict, err := client.Do(reqConflict)
	if err != nil {
		t.Fatalf("conflict save failed: %v", err)
	}
	rawRespConflict, _ := io.ReadAll(respConflict.Body)
	_ = respConflict.Body.Close()
	if respConflict.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for version conflict, got %d: %s", respConflict.StatusCode, string(rawRespConflict))
	}
}