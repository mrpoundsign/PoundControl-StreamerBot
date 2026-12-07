package streamerbot

const (
	PluginUUID = "com.github.mrpoundsign.poundcontrol.streamerbot"

	ActionDoAction      = PluginUUID + ".do-action"
	ActionCodeTrigger   = PluginUUID + ".code-trigger"
	ActionGlobalVar     = PluginUUID + ".global-var"
	ActionActiveViewers = PluginUUID + ".active-viewers"
	ActionCustomRequest = PluginUUID + ".custom-request"

	OptionsKeyActions = "streamerbot.actions"
	OptionsKeyGlobals = "streamerbot.globals"

	SettingStatus        = "status"
	SettingHost          = "host"
	SettingPort          = "port"
	SettingEndpoint      = "endpoint"
	SettingUseTLS        = "useTLS"
	SettingPassword      = "password"
	SettingAutoConnect   = "autoConnect"
	SettingConnectBtn    = "connectBtn"
	SettingRefreshBtn    = "refreshBtn"
	SettingDisconnectBtn = "disconnectBtn"

	categoryStreamerBot = "Streamer.bot"
	colorAccent         = "#38BDF8"
	colorAmber          = "#F59E0B"
	colorGreen          = "#22C55E"
	colorPurple         = "#A855F7"
)

// Manifest mirrors PoundControl's GuestManifest ABI.
type Manifest struct {
	UUID                 string         `json:"uuid"`
	Name                 string         `json:"name"`
	Version              string         `json:"version"`
	Author               string         `json:"author,omitempty"`
	Description          string         `json:"description,omitempty"`
	Icon                 string         `json:"icon,omitempty"`
	CategoryIcon         string         `json:"categoryIcon,omitempty"`
	Permissions          Permissions    `json:"permissions,omitzero"`
	GlobalSettingsSchema []SettingField `json:"globalSettingsSchema,omitempty"`
	Actions              []Action       `json:"actions"`
}

// Permissions declares allowed network hosts for the Wasm sandbox.
type Permissions struct {
	AllowedHosts []string `json:"allowedHosts,omitempty"`
}

// Action describes a single Streamer.bot action exposed to PoundControl.
type Action struct {
	UUID           string         `json:"uuid"`
	Name           string         `json:"name"`
	Category       string         `json:"category,omitempty"`
	Tooltip        string         `json:"tooltip,omitempty"`
	Icon           string         `json:"icon,omitempty"`
	DefaultTitle   string         `json:"defaultTitle,omitempty"`
	DefaultColor   string         `json:"defaultColor,omitempty"`
	DefaultImage   string         `json:"defaultImage,omitempty"`
	HideTitle      bool           `json:"hideTitle,omitempty"`
	Controllers    []string       `json:"controllers,omitempty"`
	SettingsSchema []SettingField `json:"settingsSchema,omitempty"`
}

// SelectOptionField aliases SelectOption for manifest schema serialization.
type SelectOptionField = SelectOption

// SettingField mirrors PoundControl's plugin.SettingField ABI.
type SettingField struct {
	Key         string              `json:"key"`
	Label       string              `json:"label"`
	Type        string              `json:"type"`
	Section     string              `json:"section,omitempty"`
	Default     any                 `json:"default,omitempty"`
	Placeholder string              `json:"placeholder,omitempty"`
	Help        string              `json:"help,omitempty"`
	Options     []SelectOptionField `json:"options,omitempty"`
	OptionsKey  string              `json:"optionsKey,omitempty"`
	Required    bool                `json:"required,omitempty"`
}

// BuildManifest constructs the complete PoundControl plugin manifest for Streamer.bot.
func BuildManifest() Manifest {
	return Manifest{
		UUID:         PluginUUID,
		Name:         categoryStreamerBot,
		Version:      PluginVersion,
		Author:       "mrpoundsign",
		Description:  "Control Streamer.bot actions, code triggers, global variables, and viewer stats over WebSocket",
		Icon:         iconPlugin,
		CategoryIcon: iconPlugin,
		Permissions: Permissions{
			AllowedHosts: []string{"127.0.0.1", "localhost"},
		},
		GlobalSettingsSchema: []SettingField{
			{
				Key:     SettingStatus,
				Label:   "Connection Status",
				Type:    "info",
				Section: "General",
				Default: "Disconnected",
			},
			{
				Key:         SettingHost,
				Label:       "WebSocket Host",
				Type:        "text",
				Section:     "General",
				Default:     "127.0.0.1",
				Placeholder: "127.0.0.1",
				Help:        "For remote/LAN PCs, also approve the host:port under Settings → Plugins → Allowed Hosts.",
			},
			{
				Key:         SettingPort,
				Label:       "WebSocket Port",
				Type:        "number",
				Section:     "General",
				Default:     8080,
				Placeholder: "8080",
			},
			{
				Key:         SettingPassword,
				Label:       "WebSocket Password",
				Type:        "password",
				Section:     "General",
				Placeholder: "Optional Streamer.bot WebSocket Server password",
				Help:        "Stored securely in your OS keyring. Leave blank if authentication is disabled.",
			},
			{
				Key:     SettingAutoConnect,
				Label:   "Connect automatically on startup",
				Type:    "bool",
				Section: "General",
				Default: true,
			},
			{
				Key:     SettingConnectBtn,
				Label:   "Connect",
				Type:    "button",
				Section: "General",
				Default: map[string]any{"label": "Connect / Reconnect", "disabled": false},
			},
			{
				Key:     SettingRefreshBtn,
				Label:   "Refresh Catalog",
				Type:    "button",
				Section: "General",
				Default: map[string]any{"label": "Refresh Actions & Globals", "disabled": true},
			},
			{
				Key:     SettingDisconnectBtn,
				Label:   "Disconnect",
				Type:    "button",
				Section: "General",
				Default: map[string]any{"label": "Disconnect", "disabled": true},
			},
			{
				Key:         SettingEndpoint,
				Label:       "WebSocket Path",
				Type:        "text",
				Section:     "Advanced",
				Default:     "/",
				Placeholder: "/",
			},
			{
				Key:     SettingUseTLS,
				Label:   "Use Secure WebSocket (wss://)",
				Type:    "bool",
				Section: "Advanced",
				Default: false,
			},
		},
		Actions: []Action{
			{
				UUID:         ActionDoAction,
				Name:         "Run Action",
				Category:     categoryStreamerBot,
				Tooltip:      "Execute a Streamer.bot action with optional JSON arguments",
				Icon:         iconDoAction,
				DefaultTitle: "Run Action",
				DefaultColor: colorAccent,
				DefaultImage: iconDoAction,
				Controllers:  []string{"Keypad", "Encoder"},
				SettingsSchema: []SettingField{
					{
						Key:         "action",
						Label:       "Streamer.bot Action",
						Type:        "select",
						Section:     "General",
						OptionsKey:  OptionsKeyActions,
						Placeholder: "Select or enter action name / GUID",
						Required:    true,
					},
					{
						Key:         "args",
						Label:       "Arguments (JSON Object)",
						Type:        "multiline",
						Section:     "General",
						Placeholder: `{"message": "hello", "amount": 100}`,
						Help:        "Optional JSON object passed as args to the Streamer.bot action.",
					},
					{
						Key:         "encoderArg",
						Label:       "Encoder Ticks Arg Name",
						Type:        "text",
						Section:     "Advanced",
						Default:     "ticks",
						Placeholder: "ticks",
						Help:        "Argument key populated with the signed dial rotation delta when bound to an Encoder.",
					},
				},
			},
			{
				UUID:         ActionCodeTrigger,
				Name:         "Execute Code Trigger",
				Category:     categoryStreamerBot,
				Tooltip:      "Invoke a Streamer.bot Custom Code Trigger by name",
				Icon:         iconCodeTrigger,
				DefaultTitle: "Trigger",
				DefaultColor: colorAmber,
				DefaultImage: iconCodeTrigger,
				Controllers:  []string{"Keypad"},
				SettingsSchema: []SettingField{
					{
						Key:         "triggerName",
						Label:       "Code Trigger Name",
						Type:        "text",
						Section:     "General",
						Placeholder: "MyCustomTrigger",
						Required:    true,
					},
					{
						Key:         "args",
						Label:       "Arguments (JSON Object)",
						Type:        "multiline",
						Section:     "General",
						Placeholder: `{"key": "value"}`,
					},
				},
			},
			{
				UUID:         ActionGlobalVar,
				Name:         "Global Variable",
				Category:     categoryStreamerBot,
				Tooltip:      "Display a live Streamer.bot global variable and optionally run an action on press",
				Icon:         iconGlobalVar,
				DefaultTitle: "Global Var",
				DefaultColor: colorGreen,
				DefaultImage: iconGlobalVar,
				Controllers:  []string{"Keypad"},
				SettingsSchema: []SettingField{
					{
						Key:         "variable",
						Label:       "Global Variable Name",
						Type:        "select",
						Section:     "General",
						OptionsKey:  OptionsKeyGlobals,
						Placeholder: "Select or enter variable name",
						Required:    true,
					},
					{
						Key:         "prefix",
						Label:       "Display Prefix",
						Type:        "text",
						Section:     "General",
						Placeholder: "e.g. Deaths: ",
					},
					{
						Key:         "suffix",
						Label:       "Display Suffix",
						Type:        "text",
						Section:     "General",
						Placeholder: "e.g. pts",
					},
					{
						Key:         "pressAction",
						Label:       "Run Action on Press (Optional)",
						Type:        "select",
						Section:     "General",
						OptionsKey:  OptionsKeyActions,
						Placeholder: "Leave empty to refresh globals on press",
					},
					{
						Key:         "emptyText",
						Label:       "Fallback When Unset",
						Type:        "text",
						Section:     "Advanced",
						Default:     "--",
						Placeholder: "--",
					},
					{
						Key:         "pressArgs",
						Label:       "Press Action Args (JSON Object)",
						Type:        "multiline",
						Section:     "Advanced",
						Placeholder: `{"delta": 1}`,
					},
				},
			},
			{
				UUID:         ActionActiveViewers,
				Name:         "Active Viewers",
				Category:     categoryStreamerBot,
				Tooltip:      "Show live active viewer count from Streamer.bot; press to refresh",
				Icon:         iconActiveViewers,
				DefaultTitle: "Viewers",
				DefaultColor: colorAccent,
				DefaultImage: iconActiveViewers,
				Controllers:  []string{"Keypad"},
				SettingsSchema: []SettingField{
					{
						Key:         "pollSeconds",
						Label:       "Poll Interval (Seconds)",
						Type:        "number",
						Section:     "General",
						Default:     30,
						Placeholder: "30",
						Help:        "Minimum 5 seconds; 0 disables background polling (press still refreshes).",
					},
					{
						Key:         "label",
						Label:       "Subtitle Prefix (Optional)",
						Type:        "text",
						Section:     "General",
						Placeholder: "e.g. LIVE ",
					},
				},
			},
			{
				UUID:         ActionCustomRequest,
				Name:         "Custom WebSocket Request",
				Category:     categoryStreamerBot,
				Tooltip:      "Send an arbitrary Streamer.bot WebSocket request JSON payload",
				Icon:         iconCustomRequest,
				DefaultTitle: "SB Request",
				DefaultColor: colorPurple,
				DefaultImage: iconCustomRequest,
				Controllers:  []string{"Keypad"},
				SettingsSchema: []SettingField{
					{
						Key:         "requestType",
						Label:       "Request Name",
						Type:        "text",
						Section:     "General",
						Placeholder: "SendMessage",
						Required:    true,
					},
					{
						Key:         "payload",
						Label:       "Extra Request Fields (JSON Object)",
						Type:        "multiline",
						Section:     "General",
						Placeholder: `{"platform": "twitch", "message": "Hello from PoundControl!"}`,
						Help:        "Merged at the top level of the outgoing Streamer.bot WebSocket JSON request.",
					},
				},
			},
		},
	}
}
