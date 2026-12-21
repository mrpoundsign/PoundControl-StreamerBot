package streamerbot

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedPatch struct {
	ctx   string
	patch VisualPatch
}

type fakeHost struct {
	mu           sync.Mutex
	patches      []recordedPatch
	slotSettings map[string]map[string]any
	globals      map[string]any
	saveCount    int
	logs         []string
	timers       map[string]uint32
	wsConnects   []WSConnectRequest
	wsConnectRC  int32
	wsSends      []map[string]any
	wsSendRaw    []string
	wsCloses     []string
	dynOpts      map[string][]SelectOption
	now          time.Time
}

func newFakeHost() *fakeHost {
	return &fakeHost{
		slotSettings: make(map[string]map[string]any),
		globals:      make(map[string]any),
		timers:       make(map[string]uint32),
		dynOpts:      make(map[string][]SelectOption),
		now:          time.Unix(1700000000, 0),
	}
}

func (f *fakeHost) UpdateVisual(ctxID string, patch VisualPatch) {
	f.mu.Lock()
	f.patches = append(f.patches, recordedPatch{ctx: ctxID, patch: patch})
	f.mu.Unlock()
}

func (f *fakeHost) SaveSettings(ctxID string, settings map[string]any) error {
	f.mu.Lock()
	f.slotSettings[ctxID] = maps.Clone(settings)
	f.mu.Unlock()
	return nil
}

func (f *fakeHost) GetGlobalSettings() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.globals)
}

func (f *fakeHost) SaveGlobalSettings(settings map[string]any) error {
	f.mu.Lock()
	f.globals = maps.Clone(settings)
	f.saveCount++
	f.mu.Unlock()
	return nil
}

func (f *fakeHost) Log(msg string) {
	f.mu.Lock()
	f.logs = append(f.logs, msg)
	f.mu.Unlock()
}

func (f *fakeHost) SetTimer(timerID, _ string, intervalMs uint32) error {
	f.mu.Lock()
	if intervalMs == 0 {
		delete(f.timers, timerID)
	} else {
		f.timers[timerID] = intervalMs
	}
	f.mu.Unlock()
	return nil
}

func (f *fakeHost) WSConnect(req WSConnectRequest) int32 {
	f.mu.Lock()
	f.wsConnects = append(f.wsConnects, req)
	rc := f.wsConnectRC
	f.mu.Unlock()
	return rc
}

func (f *fakeHost) WSSend(_ string, data []byte) int32 {
	f.mu.Lock()
	f.wsSendRaw = append(f.wsSendRaw, string(data))
	var parsed map[string]any
	if json.Unmarshal(data, &parsed) == nil {
		f.wsSends = append(f.wsSends, parsed)
	}
	f.mu.Unlock()
	return 0
}

func (f *fakeHost) WSClose(connID string) int32 {
	f.mu.Lock()
	f.wsCloses = append(f.wsCloses, connID)
	f.mu.Unlock()
	return 0
}

func (f *fakeHost) SetDynamicOptions(key string, opts []SelectOption) error {
	f.mu.Lock()
	f.dynOpts[key] = slices.Clone(opts)
	f.mu.Unlock()
	return nil
}

func (f *fakeHost) Now() time.Time {
	return f.now
}

func (f *fakeHost) latestPatch(ctxID string) (VisualPatch, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, rec := range slices.Backward(f.patches) {
		if rec.ctx == ctxID {
			return rec.patch, true
		}
	}
	return VisualPatch{}, false
}

func (f *fakeHost) lastSentByRequest(reqType string) (map[string]any, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, msg := range slices.Backward(f.wsSends) {
		if msg["request"] == reqType {
			return msg, true
		}
	}
	return nil, false
}

func TestComputeAuth(t *testing.T) {
	const (
		password  = "s3cr3t!"
		salt      = "c2FsdA=="
		challenge = "Y2hhbGxlbmdl"
	)
	h1 := sha256.Sum256([]byte(password + salt))
	b1 := base64.StdEncoding.EncodeToString(h1[:])
	h2 := sha256.Sum256([]byte(b1 + challenge))
	want := base64.StdEncoding.EncodeToString(h2[:])

	if got := ComputeAuth(password, salt, challenge); got != want {
		t.Fatalf("ComputeAuth() = %q, want %q", got, want)
	}
}

func TestBuildWSURLAndParsers(t *testing.T) {
	if got := BuildWSURL("", 0, "", false); got != "ws://127.0.0.1:8080/" {
		t.Fatalf("default BuildWSURL = %q", got)
	}
	if got := BuildWSURL("::1", 8443, "sb", true); got != "wss://[::1]:8443/sb" {
		t.Fatalf("IPv6 TLS BuildWSURL = %q", got)
	}

	rawGlobals := json.RawMessage(`{
		"deaths": {"name": "deaths", "value": 42},
		"mood": "hyped",
		"live": true
	}`)
	parsed := ParseGlobalsMap(rawGlobals)
	if parsed["deaths"] != "42" || parsed["mood"] != "hyped" || parsed["live"] != "true" {
		t.Fatalf("ParseGlobalsMap = %+v", parsed)
	}

	if name, val, ok := ParseGlobalUpdatedEvent(map[string]any{
		"name":     "deaths",
		"newValue": float64(43),
	}); !ok || name != "deaths" || val != "43" {
		t.Fatalf("ParseGlobalUpdatedEvent(newValue) = (%q, %q, %v)", name, val, ok)
	}
	if name, val, ok := ParseGlobalUpdatedEvent(map[string]any{
		"name":  "mood",
		"value": "chill",
	}); !ok || name != "mood" || val != "chill" {
		t.Fatalf("ParseGlobalUpdatedEvent(value) = (%q, %q, %v)", name, val, ok)
	}

	args, err := ParseJSONArgs(`{"a": 1, "b": "two"}`)
	if err != nil || args["b"] != "two" {
		t.Fatalf("ParseJSONArgs = (%+v, %v)", args, err)
	}
	if _, err := ParseJSONArgs(`[1, 2]`); err == nil {
		t.Fatal("expected error for non-object JSON args")
	}
	if got := FormatCount(1250); got != "1.2K" && got != "1.3K" {
		t.Fatalf("FormatCount(1250) = %q", got)
	}
}

func TestHandshakeAuthActionsGlobalsAndLiveEvents(t *testing.T) {
	host := newFakeHost()
	host.globals = map[string]any{
		SettingHost:        "127.0.0.1",
		SettingPort:        8080,
		SettingPassword:    "topsecret",
		SettingAutoConnect: true,
	}
	p := NewPlugin(host)

	if err := p.OnStart(); err != nil {
		t.Fatalf("OnStart() error = %v", err)
	}
	if len(host.wsConnects) != 1 || host.wsConnects[0].URL != "ws://127.0.0.1:8080/" {
		t.Fatalf("unexpected wsConnects: %+v", host.wsConnects)
	}
	// Verify password is never written back in SaveGlobalSettings.
	if _, leaked := host.globals[SettingPassword]; leaked {
		t.Fatal("password must not be written back into SaveGlobalSettings payload")
	}

	if err := p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "open"}); err != nil {
		t.Fatalf("HandleWSEvent(open) error = %v", err)
	}
	helloJSON, _ := json.Marshal(map[string]any{
		"request": "Hello",
		"info": map[string]any{
			"name":    "Streamer.bot",
			"version": "0.2.6",
		},
		"authentication": map[string]any{
			"salt":      "salt123",
			"challenge": "chal456",
		},
	})
	if err := p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(helloJSON)}); err != nil {
		t.Fatalf("HandleWSEvent(Hello) error = %v", err)
	}

	authReq, ok := host.lastSentByRequest("Authenticate")
	if !ok {
		t.Fatal("expected Authenticate request after Hello")
	}
	if authReq["authentication"] != ComputeAuth("topsecret", "salt123", "chal456") {
		t.Fatalf("unexpected authentication digest: %v", authReq["authentication"])
	}

	authResp, _ := json.Marshal(map[string]any{
		"id":     authReq["id"],
		"status": "ok",
	})
	if err := p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(authResp)}); err != nil {
		t.Fatalf("HandleWSEvent(Authenticate ok) error = %v", err)
	}

	subReq, ok := host.lastSentByRequest("Subscribe")
	if !ok {
		t.Fatal("expected Subscribe request after auth")
	}
	_ = subReq

	getActionsReq, ok := host.lastSentByRequest("GetActions")
	if !ok {
		t.Fatal("expected GetActions request after auth")
	}
	actionsResp, _ := json.Marshal(map[string]any{
		"id":     getActionsReq["id"],
		"status": "ok",
		"actions": []map[string]any{
			{"id": "guid-2", "name": "Shoutout", "group": "Chat", "enabled": true},
			{"id": "guid-1", "name": "BRB Scene", "group": "OBS", "enabled": true},
		},
	})
	if err := p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(actionsResp)}); err != nil {
		t.Fatalf("HandleWSEvent(GetActions) error = %v", err)
	}

	actOpts := host.dynOpts[OptionsKeyActions]
	if len(actOpts) != 2 || actOpts[0].Label != "Chat / Shoutout" || actOpts[0].Value != "Shoutout" {
		t.Fatalf("unexpected dynamic action options: %+v", actOpts)
	}

	// Find the GetGlobals request and feed back persisted variables.
	getGlobalsReq, ok := host.lastSentByRequest("GetGlobals")
	if !ok {
		t.Fatal("expected GetGlobals request after auth")
	}
	globalsResp, _ := json.Marshal(map[string]any{
		"id":     getGlobalsReq["id"],
		"status": "ok",
		"variables": map[string]any{
			"deaths": map[string]any{"name": "deaths", "value": 7},
		},
	})
	if err := p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(globalsResp)}); err != nil {
		t.Fatalf("HandleWSEvent(GetGlobals) error = %v", err)
	}
	if gOpts := host.dynOpts[OptionsKeyGlobals]; len(gOpts) != 1 || gOpts[0].Value != "deaths" {
		t.Fatalf("unexpected dynamic global options: %+v", gOpts)
	}

	// Mount a Global Variable tile and verify initial render + live Misc.GlobalVariableUpdated push.
	if err := p.HandleEvent(ActionEvent{
		Type:       "willAppear",
		Context:    "ctx-global",
		ActionUUID: ActionGlobalVar,
		Settings: map[string]any{
			"variable": "deaths",
			"prefix":   "Deaths: ",
		},
	}); err != nil {
		t.Fatalf("willAppear(global) error = %v", err)
	}
	if patch, ok := host.latestPatch("ctx-global"); !ok || patch.Subtitle == nil || *patch.Subtitle != "Deaths: 7" {
		t.Fatalf("expected initial global subtitle 'Deaths: 7', got %+v", patch)
	}

	updEvent, _ := json.Marshal(map[string]any{
		"event": map[string]any{
			"source": "Misc",
			"type":   "GlobalVariableUpdated",
		},
		"data": map[string]any{
			"name":     "deaths",
			"newValue": 8,
		},
	})
	if err := p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(updEvent)}); err != nil {
		t.Fatalf("HandleWSEvent(GlobalVariableUpdated) error = %v", err)
	}
	if patch, ok := host.latestPatch("ctx-global"); !ok || patch.Subtitle == nil || *patch.Subtitle != "Deaths: 8" {
		t.Fatalf("expected updated global subtitle 'Deaths: 8', got %+v", patch)
	}

	// Execute Run Action via Keypad and Encoder dialRotate.
	if err := p.HandleEvent(ActionEvent{
		Type:       "keyDown",
		Context:    "ctx-run",
		ActionUUID: ActionDoAction,
		Settings: map[string]any{
			"action": "Shoutout",
			"args":   `{"user": "alice"}`,
		},
	}); err != nil {
		t.Fatalf("keyDown(DoAction) error = %v", err)
	}
	doReq, ok := host.lastSentByRequest("DoAction")
	if !ok {
		t.Fatal("expected DoAction request")
	}
	actObj, _ := doReq["action"].(map[string]any)
	if actObj["id"] != "guid-2" {
		t.Fatalf("expected resolved action id guid-2, got %+v", actObj)
	}
	doResp, _ := json.Marshal(map[string]any{"id": doReq["id"], "status": "ok"})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(doResp)})
	if patch, ok := host.latestPatch("ctx-run"); !ok || patch.Flash != "ok" {
		t.Fatalf("expected flash ok after DoAction response, got %+v", patch)
	}

	if err := p.HandleEvent(ActionEvent{
		Type:       "dialRotate",
		Context:    "ctx-dial",
		ActionUUID: ActionDoAction,
		Controller: "Encoder",
		Ticks:      -3,
		Settings: map[string]any{
			"action":     "BRB Scene",
			"encoderArg": "delta",
		},
	}); err != nil {
		t.Fatalf("dialRotate(DoAction) error = %v", err)
	}
	dialReq, _ := host.lastSentByRequest("DoAction")
	dialArgs, _ := dialReq["args"].(map[string]any)
	if dialArgs["delta"] != float64(-3) {
		t.Fatalf("expected encoder delta arg -3, got %+v", dialArgs)
	}

	// Active Viewers mount + poll + response.
	if err := p.HandleEvent(ActionEvent{
		Type:       "willAppear",
		Context:    "ctx-viewers",
		ActionUUID: ActionActiveViewers,
		Settings:   map[string]any{"pollSeconds": 10, "label": "Viewers: "},
	}); err != nil {
		t.Fatalf("willAppear(viewers) error = %v", err)
	}
	if host.timers[timerPollViewers] != 10000 {
		t.Fatalf("expected poll-viewers timer 10000ms, got %d", host.timers[timerPollViewers])
	}
	viewersReq, ok := host.lastSentByRequest("GetActiveViewers")
	if !ok {
		t.Fatal("expected GetActiveViewers request")
	}
	viewersResp, _ := json.Marshal(map[string]any{
		"id":     viewersReq["id"],
		"status": "ok",
		"count":  1500,
	})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(viewersResp)})
	if patch, ok := host.latestPatch("ctx-viewers"); !ok || patch.Subtitle == nil || *patch.Subtitle != "Viewers: 1.5K" {
		t.Fatalf("expected viewers subtitle 'Viewers: 1.5K', got %+v", patch)
	}

	// Code Trigger & Custom Request.
	if err := p.HandleEvent(ActionEvent{
		Type:       "keyDown",
		Context:    "ctx-code",
		ActionUUID: ActionCodeTrigger,
		Settings:   map[string]any{"triggerName": "MyTrig", "args": `{"x":1}`},
	}); err != nil {
		t.Fatalf("keyDown(CodeTrigger) error = %v", err)
	}
	if trigReq, ok := host.lastSentByRequest("ExecuteCodeTrigger"); !ok || trigReq["triggerName"] != "MyTrig" {
		t.Fatalf("unexpected ExecuteCodeTrigger payload: %+v", trigReq)
	}

	if err := p.HandleEvent(ActionEvent{
		Type:       "keyDown",
		Context:    "ctx-custom",
		ActionUUID: ActionCustomRequest,
		Settings:   map[string]any{"requestType": "SendMessage", "payload": `{"message":"hi"}`},
	}); err != nil {
		t.Fatalf("keyDown(CustomRequest) error = %v", err)
	}
	if custReq, ok := host.lastSentByRequest("SendMessage"); !ok || custReq["message"] != "hi" {
		t.Fatalf("unexpected SendMessage payload: %+v", custReq)
	}

	// Unmount Active Viewers cancels poll timer.
	_ = p.HandleEvent(ActionEvent{Type: "willDisappear", Context: "ctx-viewers", ActionUUID: ActionActiveViewers})
	if _, exists := host.timers[timerPollViewers]; exists {
		t.Fatal("expected poll-viewers timer canceled after willDisappear")
	}

	// Disconnect button stops reconnects cleanly.
	if err := p.HandleConfigAction(ConfigActionEvent{Action: SettingDisconnectBtn}); err != nil {
		t.Fatalf("HandleConfigAction(disconnect) error = %v", err)
	}
	if len(host.wsCloses) == 0 {
		t.Fatal("expected WSClose on disconnect button")
	}
}

func TestSandboxBlockedAndAuthFailureBehavior(t *testing.T) {
	host := newFakeHost()
	host.wsConnectRC = -3
	p := NewPlugin(host)

	if err := p.HandleGlobalSettings(map[string]any{
		SettingHost:        "192.168.1.50",
		SettingPort:        8080,
		SettingAutoConnect: true,
	}); err == nil || !strings.Contains(err.Error(), "Allowed Hosts") {
		t.Fatalf("expected Allowed Hosts hint on rc=-3, got %v", err)
	}

	// Auth failure must stop automatic reconnect loop.
	host.wsConnectRC = 0
	if err := p.HandleConfigAction(ConfigActionEvent{
		Action: SettingConnectBtn,
		Settings: map[string]any{
			SettingHost:        "127.0.0.1",
			SettingPort:        8080,
			SettingPassword:    "wrong",
			SettingAutoConnect: true,
		},
	}); err != nil {
		t.Fatalf("connect button error = %v", err)
	}
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "open"})
	helloJSON, _ := json.Marshal(map[string]any{
		"request":        "Hello",
		"authentication": map[string]any{"salt": "s", "challenge": "c"},
	})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(helloJSON)})
	authReq, _ := host.lastSentByRequest("Authenticate")
	authFail, _ := json.Marshal(map[string]any{
		"id":     authReq["id"],
		"status": "error",
		"error":  "invalid password",
	})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "message", Data: string(authFail)})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "closed"})
	if _, scheduled := host.timers[timerReconnect]; scheduled {
		t.Fatal("did not expect reconnect timer scheduled after authentication failure")
	}
}

func TestOfflineReconnectDoesNotSpamSettingsOrLogs(t *testing.T) {
	host := newFakeHost()
	host.globals = map[string]any{
		SettingHost:        "127.0.0.1",
		SettingPort:        8080,
		SettingAutoConnect: true,
	}
	p := NewPlugin(host)

	if err := p.OnStart(); err != nil {
		t.Fatalf("OnStart() error = %v", err)
	}
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "error", Error: "dial tcp 127.0.0.1:8080: connection refused"})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "closed", Error: "dial tcp 127.0.0.1:8080: connection refused"})

	savesAfterFirstFailure := host.saveCount
	logsAfterFirstFailure := len(host.logs)
	if logsAfterFirstFailure != 1 {
		t.Fatalf("expected 1 error log after first failure, got %d (%+v)", logsAfterFirstFailure, host.logs)
	}

	// Subsequent background reconnect cycles with the same error must not rewrite settings or repeat logs.
	for i := range 3 {
		if err := p.OnTimer(TimerEvent{TimerID: timerReconnect}); err != nil {
			t.Fatalf("OnTimer(reconnect) #%d error = %v", i, err)
		}
		_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "error", Error: "dial tcp 127.0.0.1:8080: connection refused"})
		_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "closed", Error: "dial tcp 127.0.0.1:8080: connection refused"})
	}

	if host.saveCount != savesAfterFirstFailure {
		t.Fatalf("expected no extra SaveGlobalSettings calls during identical offline retries, before=%d after=%d", savesAfterFirstFailure, host.saveCount)
	}
	if len(host.logs) != logsAfterFirstFailure {
		t.Fatalf("expected identical offline error log deduplicated, before=%d after=%d (%+v)", logsAfterFirstFailure, len(host.logs), host.logs)
	}

	// A different error message should log once and persist the updated status.
	_ = p.OnTimer(TimerEvent{TimerID: timerReconnect})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "error", Error: "dial tcp 127.0.0.1:8080: i/o timeout"})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "closed", Error: "dial tcp 127.0.0.1:8080: i/o timeout"})
	if len(host.logs) != logsAfterFirstFailure+1 {
		t.Fatalf("expected new error message to be logged once, got %d (%+v)", len(host.logs), host.logs)
	}
	if host.saveCount != savesAfterFirstFailure+1 {
		t.Fatalf("expected new error status to persist once, before=%d after=%d", savesAfterFirstFailure, host.saveCount)
	}
	if status, _ := host.globals[SettingStatus].(string); !strings.Contains(status, "i/o timeout") {
		t.Fatalf("expected updated disconnect status containing timeout, got %q", status)
	}

	// After a successful open, the same error message should be logged again on future failure.
	_ = p.OnTimer(TimerEvent{TimerID: timerReconnect})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "open"})
	_ = p.HandleWSEvent(WSEvent{ConnID: connIDMain, Event: "error", Error: "dial tcp 127.0.0.1:8080: i/o timeout"})
	if len(host.logs) != logsAfterFirstFailure+2 {
		t.Fatalf("expected error log to reset after successful open, got %d (%+v)", len(host.logs), host.logs)
	}
}
