package rpc

import "time"

// AICloudService is an account at a cloud AI (ai.cloud.*).
type AICloudService struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // claude, openai, gemini, gdecision, openrouter, custom, gvision
	Name     string `json:"name"`
	URL      string `json:"url,omitempty"` // custom only
	Model    string `json:"model,omitempty"`
	DailyMax int    `json:"dailyMax"`
	// HasKey: the key is on this computer. It is never sent back.
	HasKey bool `json:"hasKey"`
	// Today is how many pictures it got today.
	Today int `json:"today"`
}

// AICloudServiceSetParams adds a service (no ID) or changes one. It must
// answer about a drawn test picture first.
type AICloudServiceSetParams struct {
	ID       string `json:"id,omitempty"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	URL      string `json:"url,omitempty"`
	Model    string `json:"model,omitempty"`
	DailyMax int    `json:"dailyMax"`
	// Key: empty keeps the one there is.
	Key string `json:"key,omitempty"`
	// Accept: the user takes responsibility for sending pictures there.
	Accept bool `json:"accept"`
}

// AICloudServiceID names a service.
type AICloudServiceID struct {
	ID string `json:"id"`
}

// AICloudCheck is a question a service is asked about a camera from time to
// time; "yes" makes an event called Name.
type AICloudCheck struct {
	ID       string `json:"id"`
	Service  string `json:"service"`
	Name     string `json:"name"`
	Question string `json:"question"`
	// Every is the time between two pictures, in seconds.
	Every int `json:"every"`
	// Zone: only this area of the picture is sent.
	Zone     string `json:"zone,omitempty"`
	Schedule string `json:"schedule,omitempty"`
	Enabled  bool   `json:"enabled"`
}

// AICloudCheckState is a check and how it does.
type AICloudCheckState struct {
	AICloudCheck
	DeviceID string    `json:"deviceId"`
	Channel  int       `json:"channel"`
	LastAt   time.Time `json:"lastAt,omitzero"`
	Answer   string    `json:"answer,omitempty"` // yes, no, unsure
	Reason   string    `json:"reason,omitempty"`
	// Error is an English message key; Data fills its placeholders.
	Error string            `json:"error,omitempty"`
	Data  map[string]string `json:"data,omitempty"`
}

// AICloud is the services and every camera's checks.
type AICloud struct {
	Services []AICloudService    `json:"services"`
	Checks   []AICloudCheckState `json:"checks"`
}

// AICloudChecksSetParams replaces a camera's checks.
type AICloudChecksSetParams struct {
	DeviceID string         `json:"deviceId"`
	Channel  int            `json:"channel"`
	Checks   []AICloudCheck `json:"checks"`
	// Accept is needed while there are checks: pictures leave the computer.
	Accept bool `json:"accept"`
}

// AICloudChecksTestParams asks a check's question once, now.
type AICloudChecksTestParams struct {
	DeviceID string       `json:"deviceId"`
	Channel  int          `json:"channel"`
	Check    AICloudCheck `json:"check"`
	Accept   bool         `json:"accept"`
}

// AICloudAnswer is what the service said.
type AICloudAnswer struct {
	Answer string `json:"answer"`
	Reason string `json:"reason"`
	Ms     int64  `json:"ms"`
}

// AIMarketModel is a model of the library.
type AIMarketModel struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	License     string            `json:"license"`
	Author      string            `json:"author"`
	Homepage    string            `json:"homepage"`
	Description map[string]string `json:"description"` // by language: vi, en
	Classes     []string          `json:"classes"`
	Bytes       int64             `json:"bytes"`
	// State: "" not here, "installed", "update" (a newer version), "other"
	// (a model with this id came from elsewhere).
	State string `json:"state,omitempty"`
	// Installed is the version on this computer.
	Installed string `json:"installed,omitempty"`
	// TooNew: this model needs a newer VNVR.
	TooNew bool `json:"tooNew,omitempty"`
}

// AIMarket is the library as last read.
type AIMarket struct {
	Models []AIMarketModel `json:"models"`
	At     time.Time       `json:"at"`
	// Offline: the library could not be reached; Models are from At.
	Offline bool `json:"offline,omitempty"`
}

// AIMarketListParams: Refresh reads the library again now.
type AIMarketListParams struct {
	Refresh bool `json:"refresh,omitempty"`
}

// AIMarketInstallParams installs a model of the library, or updates it.
type AIMarketInstallParams struct {
	ID string `json:"id"`
	// Version the user saw; another one now is refused.
	Version string `json:"version"`
	Accept  bool   `json:"accept"`
}

// AIAddProgress is how far adding a model is. Only one is added at a time.
type AIAddProgress struct {
	// ID is the model of the library; empty for a pack from an address.
	ID    string `json:"id,omitempty"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"` // 0: not known
}
