package rpc

import (
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/plate"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/stats"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/violations"
	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
)

// What the cameras saw last, for the list beside the live pictures: one item
// per person or vehicle, with everything known about it. Not offered to
// paired phones. NotifyAISeen (AISeenNotice) says there is a new one.
const (
	MethodAISeenRecent = "ai.seen.recent"
	MethodAISeenScene  = "ai.seen.scene"
	NotifyAISeen       = "ai.seen.new"
)

// AISeenRecentParams: 1 to 64 Channels; Before continues after the last id of
// a list; Limit 1..50 (default 50). The rest narrows it down, over everything
// stored: From and To (when it came into view), Kinds ("person", "vehicle",
// "object"), Classes, Violations (only those that broke a rule), Object (this id) and Text (at
// most 40 characters): part of a plate, or of the name or group of a known
// vehicle, or of the name of somebody recognised.
type AISeenRecentParams struct {
	Channels []AISearchChannel `json:"channels"`
	Before   int64             `json:"before,omitempty"`
	Limit    int               `json:"limit,omitempty"`

	From       time.Time `json:"from,omitzero"`
	To         time.Time `json:"to,omitzero"`
	Kinds      []string  `json:"kinds,omitempty"`
	Classes    []string  `json:"classes,omitempty"`
	Violations bool      `json:"violations,omitempty"`
	Text       string    `json:"text,omitempty"`
	Object     int64     `json:"object,omitempty"`
}

// AISeenItem is somebody or something that went past a camera.
type AISeenItem struct {
	stats.RecentObject
	// Plate: the camera reads plates; its text is empty when unreadable.
	Plate *plate.Hit `json:"plate,omitempty"`
	// Vehicle: the plate is on the list of known vehicles.
	Vehicle *AISeenVehicle `json:"vehicle,omitempty"`
	// Person was recognised for sure. Remembered until the core stops.
	Person     *model.PersonRef       `json:"person,omitempty"`
	Violations []violations.Violation `json:"violations,omitempty"`
}

// AISeenVehicle is a known vehicle.
type AISeenVehicle struct {
	ID    int64  `json:"id"`
	Name  string `json:"name,omitempty"`
	Group string `json:"group,omitempty"`
	Note  string `json:"note,omitempty"`
}

// AISeenRecentResult is newest first; More says older ones follow.
type AISeenRecentResult struct {
	Seen []AISeenItem `json:"seen"`
	More bool         `json:"more,omitempty"`
}

// AISeenSceneParams asks for the whole view of the camera when object ID was
// seen best. Only the last few hundred are remembered, until the core stops;
// NotFound for the others.
type AISeenSceneParams struct {
	ID int64 `json:"id"`
}

// AISeenSceneResult is the picture, unaltered, and where the object is in it
// (x1, y1, x2, y2 in 0..1).
type AISeenSceneResult struct {
	Mime string    `json:"mime"`
	Data []byte    `json:"data"`
	Box  []float64 `json:"box"`
}

// AISeenNotice names the camera that saw something new.
type AISeenNotice struct {
	DeviceID string `json:"deviceId"`
	Channel  int    `json:"channel"`
}
