package tv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestMuteState(t *testing.T) {
	for _, test := range []struct {
		reply string
		want  any
	}{
		{`{"volumeStatus":{"muteStatus":false},"muted":true}`, false},
		{`{"volumeStatus":{"mute":"ON"}}`, true},
		{`{"volumeStatus":{"muted":1}}`, true},
		{`{"muteStatus":" off "}`, false},
		{`{"mute":0}`, false},
		{`{"muted":"YES"}`, true},
		{`{"volumeStatus":{"muteStatus":"unknown"},"mute":true}`, true},
		{`{"returnValue":false,"mute":false}`, nil},
		{`{"volumeStatus":{"volume":32}}`, nil},
		{`{"muted":"unknown"}`, nil},
		{`{"mute":-1}`, nil},
	} {
		t.Run(test.reply, func(t *testing.T) {
			var payload map[string]any
			if err := json.Unmarshal([]byte(test.reply), &payload); err != nil {
				t.Fatal(err)
			}
			var got any
			if muted := muteState(payload); muted != nil {
				got = *muted
			}
			if got != test.want {
				t.Errorf("muteState = %v, want %v", got, test.want)
			}
		})
	}
}

func TestToggleMuteStopsWhenStateIsUnavailable(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		var request map[string]any
		if err := wsjson.Read(r.Context(), conn, &request); err != nil {
			t.Error(err)
			return
		}
		if request["uri"] != "ssap://audio/getVolume" {
			t.Errorf("unexpected request: %v", request["uri"])
		}
		reply := map[string]any{"id": request["id"], "type": "response", "payload": map[string]any{"volume": 10}}
		if err := wsjson.Write(r.Context(), conn, reply); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	s, err := dialWebOS(ctx, "wss"+strings.TrimPrefix(server.URL, "https"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.conn.CloseNow()
	if err := s.toggleMute(ctx); err == nil || !strings.Contains(err.Error(), "mute state") {
		t.Fatalf("expected missing mute state, got %v", err)
	}
	if s.nextID != 1 {
		t.Fatalf("expected only the volume lookup, got %d requests", s.nextID)
	}
}
