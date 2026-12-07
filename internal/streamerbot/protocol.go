package streamerbot

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ServerInfo describes the connected Streamer.bot instance from Hello or GetInfo.
type ServerInfo struct {
	InstanceID string `json:"instanceId,omitempty"`
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	OS         string `json:"os,omitempty"`
	Mode       string `json:"mode,omitempty"`
}

// AuthChallenge holds the cryptographic salt and challenge sent in Streamer.bot's Hello frame.
type AuthChallenge struct {
	Salt      string `json:"salt"`
	Challenge string `json:"challenge"`
}

// ActionItem describes a single configured action returned by GetActions.
type ActionItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Group   string `json:"group,omitempty"`
	Enabled bool   `json:"enabled"`
}

// EventHeader identifies the source and type of a Streamer.bot WebSocket broadcast event.
type EventHeader struct {
	Source string `json:"source"`
	Type   string `json:"type"`
}

// WSEnvelope covers Hello, request responses, and pushed events from Streamer.bot.
type WSEnvelope struct {
	Request        string          `json:"request,omitempty"`
	ID             string          `json:"id,omitempty"`
	Status         string          `json:"status,omitempty"`
	Error          string          `json:"error,omitempty"`
	Session        string          `json:"session,omitempty"`
	Info           *ServerInfo     `json:"info,omitempty"`
	Authentication *AuthChallenge  `json:"authentication,omitempty"`
	Actions        []ActionItem    `json:"actions,omitempty"`
	Variables      json.RawMessage `json:"variables,omitempty"`
	Globals        json.RawMessage `json:"globals,omitempty"`
	Count          *int            `json:"count,omitempty"`
	Viewers        json.RawMessage `json:"viewers,omitempty"`
	Event          *EventHeader    `json:"event,omitempty"`
	Data           map[string]any  `json:"data,omitempty"`
}

// ComputeAuth calculates Streamer.bot's authentication challenge response:
// base64(sha256(base64(sha256(password + salt)) + challenge)).
func ComputeAuth(password, salt, challenge string) string {
	secretHash := sha256.Sum256([]byte(password + salt))
	secretB64 := base64.StdEncoding.EncodeToString(secretHash[:])
	authHash := sha256.Sum256([]byte(secretB64 + challenge))
	return base64.StdEncoding.EncodeToString(authHash[:])
}

// BuildWSURL constructs a normalized ws:// or wss:// URL for Streamer.bot's WebSocket server.
func BuildWSURL(host string, port int, endpoint string, useTLS bool) string {
	h := strings.TrimSpace(host)
	if h == "" {
		h = "127.0.0.1"
	}
	h = strings.Trim(h, "[]")
	if port <= 0 || port > 65535 {
		port = 8080
	}
	scheme := "ws"
	if useTLS {
		scheme = "wss"
	}
	ep := strings.TrimSpace(endpoint)
	if ep == "" {
		ep = "/"
	} else if !strings.HasPrefix(ep, "/") {
		ep = "/" + ep
	}
	u := url.URL{
		Scheme: scheme,
		Host:   net.JoinHostPort(h, strconv.Itoa(port)),
		Path:   ep,
	}
	return u.String()
}

// ParseJSONArgs parses an optional JSON object string into a map.
func ParseJSONArgs(raw string) (map[string]any, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(trimmed), &out); err != nil {
		return nil, fmt.Errorf("invalid JSON object: %w", err)
	}
	if out == nil {
		return nil, errors.New("JSON value must be an object (e.g. {\"key\": \"value\"})")
	}
	return maps.Clone(out), nil
}

// ParseGlobalsMap extracts name -> formatted string pairs from Streamer.bot GetGlobals responses,
// supporting both flat {name: value} maps and {name: {name, value}} entry objects.
func ParseGlobalsMap(raw json.RawMessage) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || len(obj) == 0 {
		return nil
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		name := strings.TrimSpace(k)
		val := v
		if nested, ok := v.(map[string]any); ok {
			if n, ok := nested["name"].(string); ok && strings.TrimSpace(n) != "" {
				name = strings.TrimSpace(n)
			}
			if inner, hasVal := nested["value"]; hasVal {
				val = inner
			}
		}
		if name == "" {
			continue
		}
		out[name] = FormatGlobalValue(val)
	}
	return out
}

// ParseGlobalUpdatedEvent extracts the variable name and formatted value from a Misc.GlobalVariableUpdated event.
func ParseGlobalUpdatedEvent(data map[string]any) (name, value string, ok bool) {
	if len(data) == 0 {
		return "", "", false
	}
	rawName, _ := data["name"].(string)
	name = strings.TrimSpace(rawName)
	if name == "" {
		return "", "", false
	}
	if v, hasNew := data["newValue"]; hasNew {
		return name, FormatGlobalValue(v), true
	}
	if v, hasVal := data["value"]; hasVal {
		return name, FormatGlobalValue(v), true
	}
	return name, "", true
}

// FormatGlobalValue converts a decoded JSON global variable value into a concise tile string.
func FormatGlobalValue(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case bool:
		return strconv.FormatBool(val)
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	default:
		encoded, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprint(val)
		}
		return string(encoded)
	}
}

// FormatCount formats viewer counts compactly for deck tiles (e.g. 842, 1.2K, 1.5M).
func FormatCount(n int) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	default:
		return strconv.Itoa(n)
	}
}
