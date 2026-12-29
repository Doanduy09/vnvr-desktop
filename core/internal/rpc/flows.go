package rpc

import (
	"github.com/vnvr-app/vnvr-desktop/core/internal/flows"
)

// Scenarios (docs/reference/scenarios.md). Local only.
const (
	MethodFlowsList   = "flows.list"
	MethodFlowsSave   = "flows.save"
	MethodFlowsTurn   = "flows.turn"
	MethodFlowsRemove = "flows.remove"
	MethodFlowsRuns   = "flows.runs"
	MethodFlowsTry    = "flows.try"
	MethodFlowsSpeak  = "flows.speak"
	MethodFlowsRun    = "flows.run"
	MethodFlowsStop   = "flows.stop"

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
type FlowsSpeakParams struct {
	Text   string `json:"text"`
	Volume int    `json:"volume"`
}

// FlowsRunParams runs a scenario once, now, on or off, saved or not: Event
// (a block right after Start; default the first) counts as having happened on
// Cam (default the first camera). Its blocks do their work for real, so Accept
// is needed when something leaves this computer. A flow with no id reports
// its progress as "new".
type FlowsRunParams struct {
	Flow   flows.Flow `json:"flow"`
	Event  string     `json:"event,omitempty"`
	Cam    *flows.Cam `json:"cam,omitempty"`
	Plate  string     `json:"plate,omitempty"`
	Accept bool       `json:"accept,omitempty"`
}

type FlowsRunResult struct {
	Run int64 `json:"run"`
}

type FlowsStopParams struct {
	Run int64 `json:"run"`
}

type FlowsChanged struct {
	ID string `json:"id"`
}
