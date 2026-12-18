//go:build integration

package character

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"
)

func apiBaseURL() string {
	if v := os.Getenv("API_BASE_URL"); v != "" {
		return v
	}
	return "http://backend:8080"
}

type sessionAcquireResp struct {
	SessionID string `json:"session_id"`
	ServerID  string `json:"server_id"`
	Fence     int64  `json:"fence"`
}

func TestSaveIdempotencyRace(t *testing.T) {
	baseURL := apiBaseURL()
	client := &http.Client{Timeout: 5 * time.Second}

	charID := fmt.Sprintf("chr_integ_%d", time.Now().UnixNano())
	serverID := "srv-integ-01"

	// 1. Utworzenie postaci na bazie poprawnego SnapshotDoc.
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

	// 2. Pobranie join_token dla konta i postaci.
	issueReqBody, _ := json.Marshal(map[string]any{
		"account_id":   doc.AccountID,
		"character_id": charID,
	})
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

	// 3. Pobranie blokady sesji (session_id + fence).
	lockReqBody, _ := json.Marshal(map[string]any{
		"character_id": charID,
		"server_id":    serverID,
		"join_token":   tokenResp.Token,
	})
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

	// 4. Równoległy zapis z tym samym Idempotency-Key (UUID v4) i bazową wersją 1.
	saveDoc := baseValidSnapshot()
	saveDoc.CharacterID = charID
	saveDoc.SnapshotVersion = 1

	payload := saveBody{
		Operation:           "auto_save",
		SessionID:           lockResp.SessionID,
		ServerID:            serverID,
		Fence:               lockResp.Fence,
		BaseSnapshotVersion: 1,
		Snapshot:            &saveDoc,
	}
	rawSave, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}

	idemKey, err := newUUIDv4()
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	statuses := make([]int, 2)
	bodies := make([]string, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(rawSave))
			if err != nil {
				t.Errorf("build req %d: %v", idx, err)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", idemKey)

			resp, err := client.Do(req)
			if err != nil {
				t.Errorf("do req %d: %v", idx, err)
				return
			}
			raw, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			statuses[idx] = resp.StatusCode
			bodies[idx] = string(raw)
		}(i)
	}
	wg.Wait()

	for i := range statuses {
		if statuses[i] != http.StatusOK {
			t.Fatalf("save[%d] unexpected status %d: %s", i, statuses[i], bodies[i])
		}
	}
	if bodies[0] != bodies[1] {
		t.Fatalf("idempotency mismatch:\n[0]=%s\n[1]=%s", bodies[0], bodies[1])
	}

	// 5. Zwolnienie blokady sesji, żeby nie zostawiać wiszącego locka.
	releaseBody, _ := json.Marshal(map[string]any{
		"character_id": charID,
		"session_id":   lockResp.SessionID,
		"server_id":    serverID,
		"fence":        lockResp.Fence,
	})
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