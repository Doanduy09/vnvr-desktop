package rpc

import (
	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
	"github.com/vnvr-app/vnvr-desktop/core/internal/speech"
)

// Scenarios (docs/reference/scenarios.md). Local only.
const (
	MethodFlowsList    = "flows.list"
	MethodFlowsSave    = "flows.save"
	MethodFlowsTurn    = "flows.turn"
	MethodFlowsRemove  = "flows.remove"
	MethodFlowsRuns    = "flows.runs"
	MethodFlowsTry     = "flows.try"
	MethodFlowsSpeak   = "flows.speak"
	MethodSpeechGet    = "speech.get"
	MethodSpeechSet    = "speech.set"
	MethodSpeechKeySet = "speech.key.set"
	MethodSpeechVoices = "speech.voices"
	MethodFlowsRun     = "flows.run"
	MethodFlowsStop    = "flows.stop"
	MethodFlowsPicture = "flows.picture"

	// NotifyFlows carries FlowsChanged after a run or a change.
	NotifyFlows = "flows.changed"
	// NotifyFlowsProgress carries a flows.Progress for each block that begins
	// or ends, and one when the run is over.
	NotifyFlowsProgress = "flows.progress"
)

// FlowNeed is something a camera lacks for a scenario to work there.
type FlowNeed struct {
	Cam  flows.Cam `json:"cam"`
	Node string    `json:"node"`
	// What is "ai" (off on the camera), "model" (none it uses finds Class),
	// "kind" (Class is not among what it reports), "rule" (no such rule on),
	// "plates" or "people" (not read there), "camera" (it is gone), or
	// "module" (Class is switched off on the whole computer; no Cam).
	What  string `json:"what"`
	Class string `json:"class,omitempty"`
	Rule  string `json:"rule,omitempty"`
}

// FlowState is a scenario and how it does.
type FlowState struct {
	flows.Flow
	Problems []flows.Problem `json:"problems"`
	Needs    []FlowNeed      `json:"needs"`
	// Sends lists where pictures or messages leave this computer to:
	// "ask", "zalo", "tele", "hook", "speak".
	Sends   []string   `json:"sends"`
	LastRun *flows.Run `json:"lastRun,omitempty"`
}

type FlowsListResult struct {
	Flows []FlowState `json:"flows"`
	// Paused: nothing runs while AI is paused.
	Paused bool `json:"paused"`
	// Sealed: these and the AI settings are encrypted on the disk.
	Sealed bool `json:"sealed"`
}

// FlowsSaveParams stores a scenario, finished or not. Accept is needed for
// one that is on and sends something out of this computer.
type FlowsSaveParams struct {
	Flow   flows.Flow `json:"flow"`
	Accept bool       `json:"accept,omitempty"`
}

type FlowsTurnParams struct {
	ID     string `json:"id"`
	On     bool   `json:"on"`
	Accept bool   `json:"accept,omitempty"`
}

type FlowID struct {
	ID string `json:"id"`
}

type FlowsRunsResult struct {
	Runs []flows.Run `json:"runs"` // newest first
}

// FlowsTryParams walks a scenario without doing anything.
type FlowsTryParams struct {
	Flow    flows.Flow        `json:"flow"`
	Event   string            `json:"event,omitempty"`
	Answers map[string]string `json:"answers,omitempty"`
}

type FlowsTryResult struct {
	Steps []flows.Step `json:"steps"`
}

// FlowsSpeakParams reads a sentence on this computer's speakers, to hear it.
// Voice and Rate as in the settings of a Speak block.
type FlowsSpeakParams struct {
	Text   string `json:"text"`
	Volume int    `json:"volume"`
	Voice  string `json:"voice,omitempty"`
	Rate   int    `json:"rate,omitempty"`
}

// FlowsSpeakResult: Instead says why the computer's own voice read it and not
// the one chosen: "key" (refused), "nokey" or "service" (no answer).
type FlowsSpeakResult struct {
	Instead string `json:"instead,omitempty"`
}

// SpeechSettings is how sentences are read aloud on this computer. A voice is
// "computer" or "service:name"; empty: Microsoft's once there is an Azure key,
// else the computer's. Used is the one that makes.
type SpeechSettings struct {
	Voice       string `json:"voice"`
	Rate        int    `json:"rate"` // percent of the usual speed
	Used        string `json:"used"`
	Lang        string `json:"lang"` // "vi" or "en"
	HasAzure    bool   `json:"hasAzure"`
	AzureRegion string `json:"azureRegion,omitempty"`
	HasGoogle   bool   `json:"hasGoogle"`
}

type SpeechSetParams struct {
	Voice string `json:"voice"`
	Rate  int    `json:"rate"`
}

// SpeechKeySetParams gives the key of a service ("azure" with its Region, or
// "google"), kept after the service took it; an empty Key removes it. Accept:
// the user knows that sentences are sent to the service.
type SpeechKeySetParams struct {
	Service string `json:"service"`
	Key     string `json:"key"`
	Region  string `json:"region,omitempty"`
	Accept  bool   `json:"accept,omitempty"`
}

type SpeechVoicesParams struct {
	Service string `json:"service"`
}

type SpeechVoicesResult struct {
	Voices []speech.Voice `json:"voices"`
}

// FlowsRunParams runs a scenario once, now, on or off, saved or not: Event
// (a block right after Start; default the first) counts as having happened on
// Cam (default the first camera), but a detection has to be seen there within
// 30 seconds, unless Assume. Its blocks do their work for real, so Accept
// is needed when something leaves this computer. A flow with no id reports
// its progress as "new".
type FlowsRunParams struct {
	Flow   flows.Flow `json:"flow"`
	Event  string     `json:"event,omitempty"`
	Cam    *flows.Cam `json:"cam,omitempty"`
	Plate  string     `json:"plate,omitempty"`
	Assume bool       `json:"assume,omitempty"`
	Accept bool       `json:"accept,omitempty"`
}

type FlowsRunResult struct {
	Run int64 `json:"run"`
}

type FlowsStopParams struct {
	Run int64 `json:"run"`
}

// FlowsPictureParams asks for the picture a block of a run went on with. Only
// those of the last runs are kept, in memory.
type FlowsPictureParams struct {
	Run  int64  `json:"run"`
	Node string `json:"node"`
}

type FlowsPictureResult struct {
	JPEG []byte `json:"jpeg,omitempty"` // none: no longer kept
}

type FlowsChanged struct {
	ID string `json:"id"`
}
