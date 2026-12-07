package streamerbot

import "time"

// PluginVersion can be overridden at build time via -ldflags.
var PluginVersion = "0.1.0"

// VisualPatch mirrors PoundControl's plugin.VisualPatch ABI.
type VisualPatch struct {
	Title           *string        `json:"title,omitempty"`
	Subtitle        *string        `json:"subtitle,omitempty"`
	Color           *string        `json:"color,omitempty"`
	BackgroundColor *string        `json:"backgroundColor,omitempty"`
	ImageURI        *string        `json:"image,omitempty"`
	State           *int           `json:"state,omitempty"`
	Feedback        map[string]any `json:"feedback,omitempty"`
	Flash           string         `json:"flash,omitempty"` // "", "ok", or "alert"
}

// ActionEvent mirrors PoundControl's plugin.ActionEvent ABI.
type ActionEvent struct {
	Type       string         `json:"event"`
	Context    string         `json:"context"`
	ActionUUID string         `json:"action"`
	Controller string         `json:"controller,omitempty"`
	Settings   map[string]any `json:"settings,omitempty"`
	State      int            `json:"state,omitempty"`
	Ticks      int            `json:"ticks,omitempty"`
}

// TimerEvent mirrors PoundControl's GuestTimerEvent ABI.
type TimerEvent struct {
	TimerID string `json:"timerId"`
	Context string `json:"context"`
}

// ConfigActionEvent mirrors PoundControl's GuestConfigActionEvent ABI.
type ConfigActionEvent struct {
	Action   string         `json:"action"`
	Settings map[string]any `json:"settings,omitempty"`
}

// WSConnectRequest mirrors PoundControl's GuestWSConnectRequest ABI.
type WSConnectRequest struct {
	ConnID    string            `json:"connId"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers,omitempty"`
	TimeoutMs int               `json:"timeoutMs,omitempty"`
}

// WSEvent mirrors PoundControl's GuestWSEvent ABI.
type WSEvent struct {
	ConnID string `json:"connId"`
	Event  string `json:"event"` // "open", "message", "error", "closed"
	Data   string `json:"data,omitempty"`
	Error  string `json:"error,omitempty"`
}

// SelectOption mirrors PoundControl's plugin.SelectOption ABI.
type SelectOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Host abstracts the PoundControl Wasm host imports so the entire plugin is unit-testable in native Go.
type Host interface {
	UpdateVisual(ctxID string, patch VisualPatch)
	SaveSettings(ctxID string, settings map[string]any) error
	GetGlobalSettings() map[string]any
	SaveGlobalSettings(settings map[string]any) error
	Log(msg string)
	SetTimer(timerID, ctxID string, intervalMs uint32) error
	WSConnect(req WSConnectRequest) int32
	WSSend(connID string, data []byte) int32
	WSClose(connID string) int32
	SetDynamicOptions(key string, opts []SelectOption) error
	Now() time.Time
}
