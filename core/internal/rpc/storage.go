package rpc

import (
	"time"

	"github.com/vnvr-app/vnvr-desktop/core/internal/pictures"
)

// What pictures and recordings take on this computer, and clearing pictures.
const (
	MethodStorageGet           = "storage.get"
	MethodStoragePicturesClear = "storage.pictures.clear"
)

// StorageGetParams: Refresh measures again even when the last measurement is
// recent.
type StorageGetParams struct {
	Refresh bool `json:"refresh,omitempty"`
}

// StorageInfo is the last measurement. Large folders take a while, so
// measuring runs on its own: ask again while Measuring.
type StorageInfo struct {
	Measuring bool `json:"measuring"`
	// MeasuredAt is missing until the first measurement is done; ages count
	// back from it.
	MeasuredAt time.Time        `json:"measuredAt,omitzero"`
	Error      string           `json:"error,omitempty"`
	Pictures   []pictures.Usage `json:"pictures"`
	// Recordings are the videos recorded on this computer, by why.
	Recordings []StorageRecordings `json:"recordings"`
	// Saved are the clips and pictures the user saved.
	Saved pictures.Total `json:"saved"`
	// Disk holds the pictures; RecordingDisk is set when recordings go to
	// another one.
	Disk          StorageDisk  `json:"disk"`
	RecordingDisk *StorageDisk `json:"recordingDisk,omitempty"`
	// Clearing is the clearing that runs, Cleared the last one that ended.
	Clearing *StorageClear `json:"clearing,omitempty"`
	Cleared  *StorageClear `json:"cleared,omitempty"`
}

// StorageDisk is one disk.
type StorageDisk struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
	// Network: on another machine.
	Network bool `json:"network,omitempty"`
}

// StorageRecordings: Trigger is "continuous" or "event".
type StorageRecordings struct {
	Trigger string `json:"trigger"`
	pictures.Total
}

// StoragePicturesClearParams deletes the pictures of Kinds made before
// Before. Their records stay.
type StoragePicturesClearParams struct {
	Kinds  []pictures.Kind `json:"kinds"`
	Before time.Time       `json:"before"`
}

// StorageClear is a clearing: what was asked and what it has deleted.
type StorageClear struct {
	Kinds  []pictures.Kind `json:"kinds"`
	Before time.Time       `json:"before"`
	pictures.Result
	EndedAt time.Time `json:"endedAt,omitzero"`
	Error   string    `json:"error,omitempty"`
}
