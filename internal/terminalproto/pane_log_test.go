package terminalproto

import "testing"

// A pane log request and its answer cross the connection as messages of a
// session; a request names one of three actions and nothing else, and an
// answer cannot say a full log still runs.
func TestPaneLogMessages(t *testing.T) {
	envelope := Message{Version: Version, RequestID: "request-0123456789", SessionID: "session-0123456789", Generation: 1}
	for _, body := range []Body{PaneLog{Action: PaneLogOn}, PaneLog{Action: PaneLogOff}, PaneLog{Action: PaneLogStatus},
		PaneLogState{}, PaneLogState{On: true, Path: "/home/me/.reet/desks/logs/s.log", Bytes: 5}, PaneLogState{Path: "/home/me/x.log", Bytes: PaneLogMaxBytes, Full: true}} {
		m := envelope
		m.Body = body
		data, err := Encode(m)
		if err != nil {
			t.Fatalf("%#v: %v", body, err)
		}
		if decoded, err := Decode(data); err != nil || decoded.Body.kind() != body.kind() {
			t.Fatalf("%#v did not come back: %v", body, err)
		}
	}
	for _, body := range []Body{PaneLog{}, PaneLog{Action: "tail"}, PaneLogState{On: true, Full: true}, PaneLogState{Path: "relative.log"}, PaneLogState{Bytes: -1}} {
		m := envelope
		m.Body = body
		if _, err := Encode(m); err == nil {
			t.Fatalf("%#v was accepted", body)
		}
	}
	m := envelope
	m.SessionID, m.Body = "", PaneLog{Action: PaneLogOn}
	if _, err := Encode(m); err == nil {
		t.Fatal("a pane log request without a session was accepted")
	}
	if _, err := Decode([]byte(`{"version":1,"requestId":"request-0123456789","sessionId":"session-0123456789","generation":1,"kind":"pane_log","body":{"action":"on","path":"/tmp/x"}}`)); err == nil {
		t.Fatal("a pane log request carrying a path was accepted")
	}
}
