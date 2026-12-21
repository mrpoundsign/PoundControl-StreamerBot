package streamerbot

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	connIDMain = "main"

	timerReconnect    = "reconnect"
	timerHelloTimeout = "hello-timeout"
	timerPollViewers  = "poll-viewers"

	defaultPollSeconds = 30
	minPollSeconds     = 5
)

var reconnectBackoffsMs = []uint32{3000, 6000, 15000, 30000}

type connState string

const (
	stateDisconnected   connState = "disconnected"
	stateConnecting     connState = "connecting"
	stateAuthenticating connState = "authenticating"
	stateConnected      connState = "connected"
	stateError          connState = "error"
)

type connConfig struct {
	host        string
	port        int
	endpoint    string
	useTLS      bool
	password    string
	autoConnect bool
}

type pendingKind string

const (
	pendingAuth       pendingKind = "auth"
	pendingGetInfo    pendingKind = "getInfo"
	pendingGetActions pendingKind = "getActions"
	pendingGetGlobals pendingKind = "getGlobals"
	pendingGetViewers pendingKind = "getViewers"
	pendingSubscribe  pendingKind = "subscribe"
	pendingSlotOp     pendingKind = "slotOp"
)

type pendingReq struct {
	kind  pendingKind
	ctxID string
}

type trackedSlot struct {
	context    string
	actionUUID string
	settings   map[string]any
}

// Plugin implements the Streamer.bot WebSocket integration using PoundControl's Host ABI.
type Plugin struct {
	host Host

	mu               sync.Mutex
	hydrated         bool
	persisted        map[string]any
	cfg              connConfig
	state            connState
	statusText       string
	manualDisconnect bool
	authFailed       bool
	reconnecting     bool
	reconnectAttempt int
	lastSavedUIJSON  string
	lastErrorLog     string
	serverInfo       ServerInfo

	actions       []ActionItem
	actionsByID   map[string]ActionItem
	actionsByName map[string]ActionItem
	globals       map[string]string

	viewerCount    int
	hasViewerCount bool
	activePollMs   uint32

	reqSeq  uint64
	pending map[string]pendingReq
	slots   map[string]trackedSlot
}

// NewPlugin constructs a Streamer.bot Plugin backed by host.
func NewPlugin(host Host) *Plugin {
	return &Plugin{
		host:          host,
		persisted:     make(map[string]any),
		cfg:           defaultConnConfig(),
		state:         stateDisconnected,
		statusText:    "Disconnected",
		actionsByID:   make(map[string]ActionItem),
		actionsByName: make(map[string]ActionItem),
		globals:       make(map[string]string),
		pending:       make(map[string]pendingReq),
		slots:         make(map[string]trackedSlot),
	}
}

func defaultConnConfig() connConfig {
	return connConfig{
		host:        "127.0.0.1",
		port:        8080,
		endpoint:    "/",
		useTLS:      false,
		autoConnect: true,
	}
}

// OnStart hydrates global settings and initiates an automatic connection if enabled.
func (p *Plugin) OnStart() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.hydrateLocked()
	if !p.cfg.autoConnect {
		p.statusText = "Disconnected (auto-connect disabled)"
		p.saveUIStateLocked()
		return nil
	}
	return p.connectLocked()
}

// HandleGlobalSettings applies saved Settings -> Streamer.bot configuration changes.
func (p *Plugin) HandleGlobalSettings(gs map[string]any) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	prevCfg := p.cfg
	p.applySettingsMapLocked(gs, true)
	p.hydrated = true

	if !p.cfg.autoConnect {
		p.cancelTimerLocked(timerReconnect)
	}

	endpointChanged := prevCfg.host != p.cfg.host ||
		prevCfg.port != p.cfg.port ||
		prevCfg.endpoint != p.cfg.endpoint ||
		prevCfg.useTLS != p.cfg.useTLS ||
		prevCfg.password != p.cfg.password

	if endpointChanged || (p.cfg.autoConnect && p.state == stateDisconnected && !p.manualDisconnect) {
		if endpointChanged || p.cfg.autoConnect {
			return p.connectLocked()
		}
	}
	p.saveUIStateLocked()
	return nil
}

// HandleConfigAction processes interactive Settings -> Streamer.bot button clicks.
func (p *Plugin) HandleConfigAction(ev ConfigActionEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.hydrateLocked()

	switch strings.TrimSpace(ev.Action) {
	case SettingConnectBtn:
		p.applySettingsMapLocked(ev.Settings, false)
		return p.connectLocked()
	case SettingRefreshBtn:
		if p.state != stateConnected {
			return errors.New("not connected to Streamer.bot")
		}
		p.requestCatalogSyncLocked()
		return nil
	case SettingDisconnectBtn:
		p.manualDisconnect = true
		p.authFailed = false
		p.reconnecting = false
		p.lastErrorLog = ""
		p.cancelTimerLocked(timerReconnect)
		p.cancelTimerLocked(timerHelloTimeout)
		p.cancelTimerLocked(timerPollViewers)
		p.activePollMs = 0
		clear(p.pending)
		p.state = stateDisconnected
		p.statusText = "Disconnected"
		_ = p.host.WSClose(connIDMain)
		p.saveUIStateLocked()
		return nil
	default:
		return fmt.Errorf("unknown config action %q", ev.Action)
	}
}

// HandleEvent dispatches PoundControl slot lifecycle and input events.
func (p *Plugin) HandleEvent(ev ActionEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.hydrateLocked()

	switch ev.Type {
	case "willAppear", "didReceiveSettings":
		p.slots[ev.Context] = trackedSlot{
			context:    ev.Context,
			actionUUID: ev.ActionUUID,
			settings:   maps.Clone(ev.Settings),
		}
		p.renderSlotLocked(p.slots[ev.Context])
		p.syncViewerPollTimerLocked()
		if ev.ActionUUID == ActionActiveViewers && p.state == stateConnected && !p.hasViewerCount {
			p.sendRequestLocked("GetActiveViewers", nil, pendingGetViewers, "")
		}
		return nil

	case "willDisappear":
		delete(p.slots, ev.Context)
		p.syncViewerPollTimerLocked()
		return nil

	case "keyDown":
		return p.handleTriggerLocked(ev, false)

	case "dialRotate":
		return p.handleTriggerLocked(ev, true)

	case "dialPress":
		return p.handleTriggerLocked(ev, false)
	}
	return nil
}

// OnTimer handles reconnect backoff, Hello fallback timeouts, and Active Viewers polling.
func (p *Plugin) OnTimer(tev TimerEvent) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.hydrateLocked()

	switch tev.TimerID {
	case timerHelloTimeout:
		p.cancelTimerLocked(timerHelloTimeout)
		if p.state == stateAuthenticating {
			p.onAuthenticatedLocked()
		}
	case timerReconnect:
		p.cancelTimerLocked(timerReconnect)
		if p.state == stateDisconnected || p.state == stateError {
			if p.cfg.autoConnect && !p.manualDisconnect && !p.authFailed {
				_ = p.connectWithOptionsLocked(true)
			}
		}
	case timerPollViewers:
		if p.state == stateConnected && p.hasViewerSlotLocked() {
			p.sendRequestLocked("GetActiveViewers", nil, pendingGetViewers, "")
		}
	}
	return nil
}

// HandleWSEvent processes asynchronous WebSocket lifecycle and frame events from PoundControl.
func (p *Plugin) HandleWSEvent(ev WSEvent) error {
	if ev.ConnID != connIDMain {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	p.hydrateLocked()

	switch ev.Event {
	case "open":
		p.reconnecting = false
		p.lastErrorLog = ""
		p.cancelTimerLocked(timerReconnect)
		p.state = stateAuthenticating
		p.statusText = "Connected — awaiting Streamer.bot handshake..."
		_ = p.host.SetTimer(timerHelloTimeout, "", 1500)
		p.saveUIStateLocked()

	case "message":
		p.handleWSMessageLocked(ev.Data)

	case "error":
		if ev.Error != "" {
			if ev.Error != p.lastErrorLog {
				p.host.Log("WebSocket error: " + ev.Error)
				p.lastErrorLog = ev.Error
			}
			if p.state == stateConnecting || p.state == stateAuthenticating {
				p.state = stateError
			}
			if !p.reconnecting {
				p.statusText = "Connection error: " + ev.Error
				p.saveUIStateLocked()
			}
		}

	case "closed":
		p.reconnecting = false
		p.cancelTimerLocked(timerHelloTimeout)
		p.cancelTimerLocked(timerPollViewers)
		p.activePollMs = 0
		clear(p.pending)
		if !p.manualDisconnect && !p.authFailed {
			if ev.Error != "" {
				p.state = stateError
				p.statusText = "Disconnected: " + ev.Error
			} else {
				p.state = stateDisconnected
				p.statusText = "Disconnected"
			}
		} else if p.manualDisconnect {
			p.state = stateDisconnected
			p.statusText = "Disconnected"
		}
		p.saveUIStateLocked()
		if p.cfg.autoConnect && !p.manualDisconnect && !p.authFailed {
			p.scheduleReconnectLocked()
		}
	}
	return nil
}

func (p *Plugin) hydrateLocked() {
	if p.hydrated {
		return
	}
	gs := p.host.GetGlobalSettings()
	p.applySettingsMapLocked(gs, true)
	p.hydrated = true
}

func (p *Plugin) applySettingsMapLocked(gs map[string]any, replacePersisted bool) {
	if gs == nil {
		gs = map[string]any{}
	}
	if replacePersisted {
		p.persisted = cloneEditableSettings(gs)
	} else {
		maps.Copy(p.persisted, cloneEditableSettings(gs))
	}

	if h, ok := stringSetting(gs, SettingHost); ok {
		if trimmed := strings.TrimSpace(h); trimmed != "" {
			p.cfg.host = trimmed
		} else {
			p.cfg.host = "127.0.0.1"
		}
	}
	if port, ok := intSetting(gs, SettingPort); ok && port > 0 && port <= 65535 {
		p.cfg.port = port
	}
	if ep, ok := stringSetting(gs, SettingEndpoint); ok {
		if trimmed := strings.TrimSpace(ep); trimmed != "" {
			p.cfg.endpoint = trimmed
		} else {
			p.cfg.endpoint = "/"
		}
	}
	if tlsVal, ok := boolSetting(gs, SettingUseTLS); ok {
		p.cfg.useTLS = tlsVal
	}
	if pw, exists := gs[SettingPassword]; exists {
		p.cfg.password = strings.TrimSpace(fmt.Sprint(pw))
	} else if replacePersisted {
		p.cfg.password = ""
	}
	if ac, ok := boolSetting(gs, SettingAutoConnect); ok {
		p.cfg.autoConnect = ac
	}
}

func cloneEditableSettings(gs map[string]any) map[string]any {
	out := make(map[string]any, len(gs))
	for k, v := range gs {
		switch k {
		case SettingPassword, SettingStatus, SettingConnectBtn, SettingRefreshBtn, SettingDisconnectBtn:
			continue
		default:
			out[k] = v
		}
	}
	return out
}

func (p *Plugin) connectLocked() error {
	return p.connectWithOptionsLocked(false)
}

func (p *Plugin) connectWithOptionsLocked(silent bool) error {
	p.cancelTimerLocked(timerReconnect)
	p.cancelTimerLocked(timerHelloTimeout)
	p.manualDisconnect = false
	p.authFailed = false
	p.reconnecting = silent
	if !silent {
		p.lastErrorLog = ""
	}
	clear(p.pending)

	wsURL := BuildWSURL(p.cfg.host, p.cfg.port, p.cfg.endpoint, p.cfg.useTLS)
	p.state = stateConnecting
	if !silent {
		p.statusText = "Connecting to " + wsURL + "..."
		p.saveUIStateLocked()
	}

	rc := p.host.WSConnect(WSConnectRequest{
		ConnID:    connIDMain,
		URL:       wsURL,
		TimeoutMs: 10000,
	})
	if rc == -3 {
		hostPort := p.cfg.host + ":" + strconv.Itoa(p.cfg.port)
		msg := fmt.Sprintf("Host %s blocked by sandbox — approve it under Settings → Plugins → Allowed Hosts", hostPort)
		p.reconnecting = false
		p.state = stateError
		p.statusText = msg
		p.saveUIStateLocked()
		p.host.Log(msg)
		return errors.New(msg)
	}
	if rc != 0 {
		msg := fmt.Sprintf("Failed to open WebSocket (code %d)", rc)
		p.reconnecting = false
		p.state = stateError
		if !silent || p.statusText != msg {
			p.statusText = msg
			p.saveUIStateLocked()
		}
		if p.cfg.autoConnect {
			p.scheduleReconnectLocked()
		}
		return errors.New(msg)
	}
	return nil
}

func (p *Plugin) handleWSMessageLocked(raw string) {
	var env WSEnvelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		p.host.Log("decode Streamer.bot message: " + err.Error())
		return
	}

	if strings.EqualFold(env.Request, "Hello") {
		p.cancelTimerLocked(timerHelloTimeout)
		if env.Info != nil {
			p.serverInfo = *env.Info
		}
		if env.Authentication != nil && env.Authentication.Salt != "" && env.Authentication.Challenge != "" {
			if p.cfg.password == "" {
				p.authFailed = true
				p.state = stateError
				p.statusText = "Authentication required — enter WebSocket password in Settings"
				p.saveUIStateLocked()
				_ = p.host.WSClose(connIDMain)
				return
			}
			authStr := ComputeAuth(p.cfg.password, env.Authentication.Salt, env.Authentication.Challenge)
			p.sendRequestLocked("Authenticate", map[string]any{
				"authentication": authStr,
			}, pendingAuth, "")
			return
		}
		p.onAuthenticatedLocked()
		return
	}

	if env.ID != "" {
		if req, ok := p.pending[env.ID]; ok {
			delete(p.pending, env.ID)
			p.handleResponseLocked(req, env)
			return
		}
	}

	if env.Event != nil && strings.EqualFold(env.Event.Source, "Misc") && strings.EqualFold(env.Event.Type, "GlobalVariableUpdated") {
		if name, val, ok := ParseGlobalUpdatedEvent(env.Data); ok {
			_, existed := p.globals[name]
			p.globals[name] = val
			if !existed {
				p.pushGlobalDynamicOptionsLocked()
			}
			p.refreshGlobalSlotsLocked(name)
		}
	}
}

func (p *Plugin) handleResponseLocked(req pendingReq, env WSEnvelope) {
	isErr := strings.EqualFold(env.Status, "error")
	switch req.kind {
	case pendingAuth:
		if isErr {
			errMsg := env.Error
			if errMsg == "" {
				errMsg = "authentication failed"
			}
			p.authFailed = true
			p.state = stateError
			p.statusText = "Authentication failed: " + errMsg
			p.saveUIStateLocked()
			_ = p.host.WSClose(connIDMain)
			return
		}
		p.onAuthenticatedLocked()

	case pendingGetInfo:
		if !isErr && env.Info != nil {
			p.serverInfo = *env.Info
			p.updateConnectedStatusLocked()
		}

	case pendingGetActions:
		if !isErr {
			p.setActionsLocked(env.Actions)
			p.updateConnectedStatusLocked()
		}

	case pendingGetGlobals:
		if !isErr {
			parsed := ParseGlobalsMap(env.Variables)
			if len(parsed) == 0 {
				parsed = ParseGlobalsMap(env.Globals)
			}
			if len(parsed) > 0 {
				maps.Copy(p.globals, parsed)
				p.pushGlobalDynamicOptionsLocked()
				p.refreshGlobalSlotsLocked("")
			}
		}

	case pendingGetViewers:
		if !isErr {
			cnt := 0
			if env.Count != nil {
				cnt = *env.Count
			} else if len(env.Viewers) > 0 {
				var list []json.RawMessage
				if json.Unmarshal(env.Viewers, &list) == nil {
					cnt = len(list)
				}
			}
			p.viewerCount = cnt
			p.hasViewerCount = true
			p.refreshViewerSlotsLocked()
		}

	case pendingSlotOp:
		if req.ctxID != "" {
			flash := "ok"
			if isErr {
				flash = "alert"
				if env.Error != "" {
					p.host.Log("Streamer.bot request error: " + env.Error)
				}
			}
			p.host.UpdateVisual(req.ctxID, VisualPatch{Flash: flash})
		}
	}
}

func (p *Plugin) onAuthenticatedLocked() {
	p.state = stateConnected
	p.reconnectAttempt = 0
	p.cancelTimerLocked(timerReconnect)
	p.updateConnectedStatusLocked()
	p.requestCatalogSyncLocked()
	p.syncViewerPollTimerLocked()
}

func (p *Plugin) requestCatalogSyncLocked() {
	p.sendRequestLocked("Subscribe", map[string]any{
		"events": map[string][]string{
			"Misc": {"GlobalVariableUpdated"},
		},
	}, pendingSubscribe, "")
	p.sendRequestLocked("GetActions", nil, pendingGetActions, "")
	p.sendRequestLocked("GetGlobals", map[string]any{"persisted": true}, pendingGetGlobals, "")
	p.sendRequestLocked("GetGlobals", map[string]any{"persisted": false}, pendingGetGlobals, "")
	if p.serverInfo.Version == "" {
		p.sendRequestLocked("GetInfo", nil, pendingGetInfo, "")
	}
	if p.hasViewerSlotLocked() {
		p.sendRequestLocked("GetActiveViewers", nil, pendingGetViewers, "")
	}
}

func (p *Plugin) updateConnectedStatusLocked() {
	label := "Connected"
	if p.serverInfo.Name != "" || p.serverInfo.Version != "" {
		parts := make([]string, 0, 2)
		if p.serverInfo.Name != "" {
			parts = append(parts, p.serverInfo.Name)
		} else {
			parts = append(parts, "Streamer.bot")
		}
		if p.serverInfo.Version != "" {
			parts = append(parts, "v"+strings.TrimPrefix(p.serverInfo.Version, "v"))
		}
		label = "Connected (" + strings.Join(parts, " ") + ")"
	}
	if len(p.actions) > 0 {
		label += fmt.Sprintf(" — %d actions", len(p.actions))
	}
	p.statusText = label
	p.saveUIStateLocked()
}

func (p *Plugin) sendRequestLocked(requestType string, fields map[string]any, kind pendingKind, ctxID string) bool {
	p.reqSeq++
	id := "sb-" + strconv.FormatUint(p.reqSeq, 10)
	payload := make(map[string]any, len(fields)+2)
	maps.Copy(payload, fields)
	payload["request"] = requestType
	payload["id"] = id

	raw, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	if kind != "" {
		p.pending[id] = pendingReq{kind: kind, ctxID: ctxID}
	}
	rc := p.host.WSSend(connIDMain, raw)
	if rc != 0 {
		delete(p.pending, id)
		return false
	}
	return true
}

func (p *Plugin) setActionsLocked(items []ActionItem) {
	p.actions = slices.Clone(items)
	clear(p.actionsByID)
	clear(p.actionsByName)

	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b ActionItem) int {
		if c := cmp.Compare(strings.ToLower(a.Group), strings.ToLower(b.Group)); c != 0 {
			return c
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	opts := make([]SelectOption, 0, len(sorted))
	for _, act := range sorted {
		if act.ID != "" {
			p.actionsByID[act.ID] = act
		}
		if act.Name != "" {
			key := strings.ToLower(strings.TrimSpace(act.Name))
			if _, exists := p.actionsByName[key]; !exists {
				p.actionsByName[key] = act
			}
			lbl := act.Name
			if act.Group != "" && !strings.EqualFold(act.Group, "None") {
				lbl = act.Group + " / " + act.Name
			}
			opts = append(opts, SelectOption{
				Label: lbl,
				Value: act.Name,
			})
		}
	}
	_ = p.host.SetDynamicOptions(OptionsKeyActions, opts)
}

func (p *Plugin) pushGlobalDynamicOptionsLocked() {
	names := make([]string, 0, len(p.globals))
	for k := range p.globals {
		names = append(names, k)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	opts := make([]SelectOption, 0, len(names))
	for _, n := range names {
		opts = append(opts, SelectOption{Label: n, Value: n})
	}
	_ = p.host.SetDynamicOptions(OptionsKeyGlobals, opts)
}

func (p *Plugin) handleTriggerLocked(ev ActionEvent, isRotate bool) error {
	if p.state != stateConnected {
		p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
		return errors.New("not connected to Streamer.bot")
	}

	switch ev.ActionUUID {
	case ActionDoAction:
		actionRef, _ := stringSetting(ev.Settings, "action")
		rawArgs, _ := stringSetting(ev.Settings, "args")
		extraArgs := map[string]any{}
		if isRotate {
			argKey, _ := stringSetting(ev.Settings, "encoderArg")
			argKey = strings.TrimSpace(argKey)
			if argKey == "" {
				argKey = "ticks"
			}
			extraArgs[argKey] = ev.Ticks
		} else if ev.Type == "dialPress" {
			extraArgs["dialPressed"] = true
		}
		return p.dispatchDoActionLocked(ev.Context, actionRef, rawArgs, extraArgs)

	case ActionCodeTrigger:
		trig, _ := stringSetting(ev.Settings, "triggerName")
		trig = strings.TrimSpace(trig)
		if trig == "" {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return errors.New("code trigger name is required")
		}
		rawArgs, _ := stringSetting(ev.Settings, "args")
		args, err := ParseJSONArgs(rawArgs)
		if err != nil {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return err
		}
		fields := map[string]any{"triggerName": trig}
		if len(args) > 0 {
			fields["args"] = args
		}
		if !p.sendRequestLocked("ExecuteCodeTrigger", fields, pendingSlotOp, ev.Context) {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return errors.New("failed to send ExecuteCodeTrigger")
		}
		return nil

	case ActionGlobalVar:
		pressAction, _ := stringSetting(ev.Settings, "pressAction")
		if strings.TrimSpace(pressAction) != "" {
			pressArgs, _ := stringSetting(ev.Settings, "pressArgs")
			return p.dispatchDoActionLocked(ev.Context, pressAction, pressArgs, nil)
		}
		p.sendRequestLocked("GetGlobals", map[string]any{"persisted": true}, pendingGetGlobals, "")
		p.sendRequestLocked("GetGlobals", map[string]any{"persisted": false}, pendingGetGlobals, "")
		p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "ok"})
		return nil

	case ActionActiveViewers:
		if !p.sendRequestLocked("GetActiveViewers", nil, pendingGetViewers, "") {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return errors.New("failed to send GetActiveViewers")
		}
		p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "ok"})
		return nil

	case ActionCustomRequest:
		reqType, _ := stringSetting(ev.Settings, "requestType")
		reqType = strings.TrimSpace(reqType)
		if reqType == "" {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return errors.New("request name is required")
		}
		rawPayload, _ := stringSetting(ev.Settings, "payload")
		fields, err := ParseJSONArgs(rawPayload)
		if err != nil {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return err
		}
		if !p.sendRequestLocked(reqType, fields, pendingSlotOp, ev.Context) {
			p.host.UpdateVisual(ev.Context, VisualPatch{Flash: "alert"})
			return fmt.Errorf("failed to send %s", reqType)
		}
		return nil
	}
	return nil
}

func (p *Plugin) dispatchDoActionLocked(ctxID, actionRef, rawArgs string, extraArgs map[string]any) error {
	ref := strings.TrimSpace(actionRef)
	if ref == "" {
		p.host.UpdateVisual(ctxID, VisualPatch{Flash: "alert"})
		return errors.New("action name or ID is required")
	}

	args, err := ParseJSONArgs(rawArgs)
	if err != nil {
		p.host.UpdateVisual(ctxID, VisualPatch{Flash: "alert"})
		return err
	}
	if len(extraArgs) > 0 {
		if args == nil {
			args = make(map[string]any, len(extraArgs))
		}
		maps.Copy(args, extraArgs)
	}

	actionObj := map[string]any{}
	if act, ok := p.actionsByID[ref]; ok {
		actionObj["id"] = act.ID
	} else if act, ok := p.actionsByName[strings.ToLower(ref)]; ok && act.ID != "" {
		actionObj["id"] = act.ID
	} else {
		actionObj["name"] = ref
	}

	fields := map[string]any{"action": actionObj}
	if len(args) > 0 {
		fields["args"] = args
	}
	if !p.sendRequestLocked("DoAction", fields, pendingSlotOp, ctxID) {
		p.host.UpdateVisual(ctxID, VisualPatch{Flash: "alert"})
		return errors.New("failed to send DoAction")
	}
	return nil
}

func (p *Plugin) renderSlotLocked(slot trackedSlot) {
	switch slot.actionUUID {
	case ActionGlobalVar:
		varName, _ := stringSetting(slot.settings, "variable")
		varName = strings.TrimSpace(varName)
		prefix, _ := stringSetting(slot.settings, "prefix")
		suffix, _ := stringSetting(slot.settings, "suffix")
		emptyText, ok := stringSetting(slot.settings, "emptyText")
		if !ok || emptyText == "" {
			emptyText = "--"
		}
		val, found := p.globals[varName]
		if !found || val == "" {
			val = emptyText
		}
		sub := prefix + val + suffix
		p.host.UpdateVisual(slot.context, VisualPatch{Subtitle: &sub})

	case ActionActiveViewers:
		prefix, _ := stringSetting(slot.settings, "label")
		val := "--"
		if p.hasViewerCount {
			val = FormatCount(p.viewerCount)
		}
		sub := prefix + val
		p.host.UpdateVisual(slot.context, VisualPatch{Subtitle: &sub})
	}
}

func (p *Plugin) refreshGlobalSlotsLocked(changedVar string) {
	for _, slot := range p.slots {
		if slot.actionUUID != ActionGlobalVar {
			continue
		}
		if changedVar != "" {
			varName, _ := stringSetting(slot.settings, "variable")
			if strings.TrimSpace(varName) != changedVar {
				continue
			}
		}
		p.renderSlotLocked(slot)
	}
}

func (p *Plugin) refreshViewerSlotsLocked() {
	for _, slot := range p.slots {
		if slot.actionUUID == ActionActiveViewers {
			p.renderSlotLocked(slot)
		}
	}
}

func (p *Plugin) hasViewerSlotLocked() bool {
	for _, slot := range p.slots {
		if slot.actionUUID == ActionActiveViewers {
			return true
		}
	}
	return false
}

func (p *Plugin) syncViewerPollTimerLocked() {
	var minIntervalMs uint32
	for _, slot := range p.slots {
		if slot.actionUUID != ActionActiveViewers {
			continue
		}
		secs, ok := intSetting(slot.settings, "pollSeconds")
		if !ok {
			secs = defaultPollSeconds
		}
		if secs <= 0 {
			continue
		}
		if secs < minPollSeconds {
			secs = minPollSeconds
		}
		ms := uint32(secs) * 1000
		if minIntervalMs == 0 || ms < minIntervalMs {
			minIntervalMs = ms
		}
	}
	if minIntervalMs != p.activePollMs {
		p.activePollMs = minIntervalMs
		_ = p.host.SetTimer(timerPollViewers, "", minIntervalMs)
	}
}

func (p *Plugin) scheduleReconnectLocked() {
	idx := p.reconnectAttempt
	if idx >= len(reconnectBackoffsMs) {
		idx = len(reconnectBackoffsMs) - 1
	}
	delay := reconnectBackoffsMs[idx]
	p.reconnectAttempt++
	_ = p.host.SetTimer(timerReconnect, "", delay)
}

func (p *Plugin) cancelTimerLocked(timerID string) {
	_ = p.host.SetTimer(timerID, "", 0)
}

func (p *Plugin) saveUIStateLocked() {
	out := make(map[string]any, len(p.persisted)+4)
	maps.Copy(out, p.persisted)
	// Always omit password so PoundControl preserves the OS keyring secret.
	delete(out, SettingPassword)

	out[SettingStatus] = p.statusText
	connectLabel := "Connect / Reconnect"
	if p.state == stateConnecting || p.state == stateAuthenticating {
		connectLabel = "Connecting..."
	}
	out[SettingConnectBtn] = map[string]any{
		"label":    connectLabel,
		"disabled": p.state == stateConnecting || p.state == stateAuthenticating,
	}
	out[SettingRefreshBtn] = map[string]any{
		"label":    "Refresh Actions & Globals",
		"disabled": p.state != stateConnected,
	}
	out[SettingDisconnectBtn] = map[string]any{
		"label":    "Disconnect",
		"disabled": p.state == stateDisconnected,
	}
	if encoded, err := json.Marshal(out); err == nil {
		sig := string(encoded)
		if sig == p.lastSavedUIJSON {
			return
		}
		p.lastSavedUIJSON = sig
	}
	_ = p.host.SaveGlobalSettings(out)
}

func stringSetting(m map[string]any, key string) (string, bool) {
	if m == nil {
		return "", false
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return "", false
	}
	s, ok := raw.(string)
	if ok {
		return s, true
	}
	return fmt.Sprint(raw), true
}

func intSetting(m map[string]any, key string) (int, bool) {
	if m == nil {
		return 0, false
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func boolSetting(m map[string]any, key string) (bool, bool) {
	if m == nil {
		return false, false
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return false, false
	}
	switch v := raw.(type) {
	case bool:
		return v, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return false, false
		}
		return b, true
	default:
		return false, false
	}
}
