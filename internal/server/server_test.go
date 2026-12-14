package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gorilla/websocket"

	"kora/internal/models"
	"kora/internal/state"
)

func testWebFS() fstest.MapFS {
	return fstest.MapFS{
		"web/index.html": {Data: []byte("<html><body>kora</body></html>")},
	}
}

func TestWebSocketOriginCheckAndAGUIEventsFromStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	ws := t.TempDir()
	if _, err := state.AppendEvent(ws, models.Event{
		Agent:  "Rit",
		Role:   "CEO & Orchestrator",
		Status: "active",
		Kind:   "brief",
		Msg:    "AG-UI store stream test",
	}); err != nil {
		t.Fatalf("state.AppendEvent failed: %v", err)
	}

	srv, err := New(ws, testWebFS())
	if err != nil {
		t.Fatalf("server.New failed: %v", err)
	}
	defer srv.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", srv.handleWS)
	mux.HandleFunc("/api/agui/events", srv.handleAGUIEvents)

	ts := httptest.NewServer(mux)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"

	// 1. Non-localhost Origin must be rejected with HTTP 403.
	evilHeaders := http.Header{"Origin": []string{"https://evil.example.com"}}
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, evilHeaders)
	if err == nil {
		t.Fatalf("expected non-localhost WebSocket upgrade to fail")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP 403 for evil Origin, got resp=%v err=%v", resp, err)
	}

	// 2. Localhost Origin must succeed and receive state_sync.
	okHeaders := http.Header{"Origin": []string{"http://127.0.0.1:4173"}}
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, okHeaders)
	if err != nil {
		t.Fatalf("expected localhost WebSocket upgrade to succeed, got: %v", err)
	}
	defer conn.Close()

	var msg WSMessage
	if err := conn.ReadJSON(&msg); err != nil {
		t.Fatalf("ReadJSON failed: %v", err)
	}
	if msg.Type != "state_sync" {
		t.Fatalf("expected initial state_sync message, got %q", msg.Type)
	}

	// 3. /api/agui/events streams events from SQLite store.
	aguiResp, err := http.Get(ts.URL + "/api/agui/events")
	if err != nil {
		t.Fatalf("GET /api/agui/events failed: %v", err)
	}
	defer aguiResp.Body.Close()
	if aguiResp.StatusCode != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", aguiResp.StatusCode)
	}
	var payload struct {
		Protocol string         `json:"protocol"`
		Events   []models.Event `json:"events"`
	}
	if err := json.NewDecoder(aguiResp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode /api/agui/events: %v", err)
	}
	if payload.Protocol != "ag-ui" || len(payload.Events) != 1 || payload.Events[0].Msg != "AG-UI store stream test" {
		t.Fatalf("unexpected AG-UI payload: %+v", payload)
	}
}
