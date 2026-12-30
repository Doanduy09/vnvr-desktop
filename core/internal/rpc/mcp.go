package rpc

import "time"

// Agents and smart homes (docs/reference/mcp.md).
const (
	MethodMCPGet       = "mcp.get"
	MethodMCPSet       = "mcp.set"
	MethodMCPKeyAdd    = "mcp.key.add"
	MethodMCPKeyRemove = "mcp.key.remove"
)

// MCPKey lets one program in. Without any of Pictures, Plates and Control it
// reads cameras, events, counts and scenarios.
type MCPKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Cams are "<device id>:<channel>"; none: every camera, also later ones.
	Cams     []string  `json:"cams,omitempty"`
	Pictures bool      `json:"pictures,omitempty"`
	Plates   bool      `json:"plates,omitempty"`
	Control  bool      `json:"control,omitempty"`
	Created  time.Time `json:"created"`
	// UsedAt and UsedBy (an address) are of the last call, until VNVR is closed.
	UsedAt time.Time `json:"usedAt,omitzero"`
	UsedBy string    `json:"usedBy,omitempty"`
}

type MCPState struct {
	On   bool `json:"on"`
	Port int  `json:"port"`
	// Lan: also programs on other computers of the private network.
	Lan       bool     `json:"lan"`
	Open      bool     `json:"open"`
	Error     string   `json:"error,omitempty"` // "busy": another program has the port
	Addresses []string `json:"addresses"`       // private ones of this computer
	Keys      []MCPKey `json:"keys"`
}

// MCPSetParams: Accept is needed to turn it on, and to let other computers in.
type MCPSetParams struct {
	On     bool `json:"on"`
	Port   int  `json:"port"`
	Lan    bool `json:"lan"`
	Accept bool `json:"accept,omitempty"`
}

// MCPKeyAddParams: Accept, the user agreed to what the key allows.
type MCPKeyAddParams struct {
	Name     string   `json:"name"`
	Cams     []string `json:"cams,omitempty"`
	Pictures bool     `json:"pictures,omitempty"`
	Plates   bool     `json:"plates,omitempty"`
	Control  bool     `json:"control,omitempty"`
	Accept   bool     `json:"accept,omitempty"`
}

// MCPKeyAddResult: Key is told this once; only its hash is kept.
type MCPKeyAddResult struct {
	Key   string   `json:"key"`
	State MCPState `json:"state"`
}

type MCPKeyRemoveParams struct {
	ID string `json:"id"`
}
