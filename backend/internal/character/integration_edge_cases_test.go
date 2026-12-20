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

func postSaveRaw(t *testing.T, client *http.Client, baseURL, charID, idemKey string, payload map[string]any) (*http.Response, []byte) {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/saves", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("save request failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, body
}

func TestSaveValidationErrors(t *testing.T) {
	baseURL := apiBaseURL()
	client := &http.Client{Timeout: 5 * time.Second}

	charID := fmt.Sprintf("chr_val_%d", time.Now().UnixNano())
	created := createTestCharacter(t, client, baseURL, charID)

	basePayload := func(op string, baseVer int64, grant any) map[string]any {
		snap := created
		snap.SnapshotVersion = baseVer
		snap.Position.X += 1.0
		out := map[string]any{
			"operation":             op,
			"session_id":            "sess-val-01",
			"server_id":             "srv-val-01",
			"fence":                 1,
			"base_snapshot_version": baseVer,
			"snapshot":              snap,
		}
		if grant != nil {
			out["grant"] = grant
		}
		return out
	}

	cases := []struct {
		name string
		key  string
		body map[string]any
	}{
		{
			name: "non_uuid_idempotency_key",
			key:  "not-a-uuid",
			body: basePayload("auto_save", 1, nil),
		},
		{
			name: "zero_base_version",
			key:  "11111111-1111-4111-8111-111111111111",
			body: basePayload("auto_save", 0, nil),
		},
		{
			name: "unknown_operation",
			key:  "22222222-2222-4222-8222-222222222222",
			body: basePayload("manual_patch", 1, nil),
		},
		{
			name: "loot_without_grant",
			key:  "33333333-3333-4333-8333-333333333333",
			body: basePayload("loot", 1, nil),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := postSaveRaw(t, client, baseURL, charID, tc.key, tc.body)
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d body=%s", resp.StatusCode, string(body))
			}
		})
	}
}

func TestLogoutSaveReleasesSessionLock(t *testing.T) {
	baseURL := apiBaseURL()
	client := &http.Client{Timeout: 5 * time.Second}

	charID := fmt.Sprintf("chr_out_%d", time.Now().UnixNano())
	serverID := "srv-out-01"
	created := createTestCharacter(t, client, baseURL, charID)
	lock := acquireTestSession(t, client, baseURL, charID, serverID, created)

	nextSnap := created
	nextSnap.SnapshotVersion = 1
	nextSnap.Position.X += 2.0

	payload := map[string]any{
		"operation":             "logout_save",
		"session_id":            lock.SessionID,
		"server_id":             serverID,
		"fence":                 lock.Fence,
		"base_snapshot_version": 1,
		"snapshot":              nextSnap,
	}
	resp, body := postSaveRaw(t, client, baseURL, charID, "44444444-4444-4444-8444-444444444444", payload)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on logout_save, got %d body=%s", resp.StatusCode, string(body))
	}

	hbBody, _ := json.Marshal(map[string]any{
		"character_id": charID,
		"session_id":   lock.SessionID,
		"server_id":    serverID,
		"fence":        lock.Fence,
	})
	hbReq, _ := http.NewRequest(http.MethodPost, baseURL+"/v1/characters/"+charID+"/session/heartbeat", bytes.NewReader(hbBody))
	hbReq.Header.Set("Content-Type", "application/json")
	hbResp, err := client.Do(hbReq)
	if err != nil {
		t.Fatal(err)
	}
	hbRaw, _ := io.ReadAll(hbResp.Body)
	_ = hbResp.Body.Close()
	if hbResp.StatusCode == http.StatusOK {
		t.Fatalf("expected heartbeat to fail after logout_save release, got 200 body=%s", string(hbRaw))
	}
}