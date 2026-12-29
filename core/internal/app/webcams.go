package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vnvr-app/vnvr-desktop/core/internal/model"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
	"github.com/vnvr-app/vnvr-desktop/core/internal/webcam"
)

// Webcams lists the cameras of this computer (webcam.Service).
type Webcams interface {
	List(ctx context.Context) ([]webcam.Device, error)
}

// webcamTestTimeout leaves the user time to answer the system's question
// whether VNVR may use the camera.
const webcamTestTimeout = 45 * time.Second

var (
	errWebcamLocal   = rpc.NewError(rpc.CodeForbidden, "Add a camera of this computer in the VNVR app on this computer.")
	errWebcamMissing = rpc.NewError(rpc.CodeUnreachable, "This camera is not connected to this computer.")
	errWebcamDenied  = rpc.NewError(rpc.CodeUnsupported, "The system does not let VNVR use this camera. Allow VNVR in the system's privacy settings for the camera, then try again.")
	errWebcamBusy    = rpc.NewError(rpc.CodeUnreachable, "Another app is using this camera. Close it, then try again.")
	errWebcamFailed  = rpc.NewError(rpc.CodeUnreachable, "This camera gives no picture. Unplug it, plug it in again, then try again.")
)

func attachedID(d *model.Device) string {
	if !d.Info.Vendor.Attached() {
		return ""
	}
	return d.Info.Serial
}

func (a *App) normalizeWebcam(p *rpc.DevicesAddParams) (model.Device, error) {
	d := model.Device{Name: strings.TrimSpace(p.Name)}
	d.Info.Vendor, d.Info.Serial = model.VendorWebcam, p.Serial
	if utf8.RuneCountInString(d.Name) > 100 || p.Serial == "" || len(p.Serial) > 1024 {
		return d, invalid("Invalid parameters")
	}
	if p.Host != "" || p.Port != 0 || p.RTSPURL != "" || p.Link != model.LinkDirect {
		return d, invalid("A camera of this computer has no address")
	}
	if _, ok := a.d.Drivers.Get(model.VendorWebcam); !ok {
		return d, errUnsupported
	}
	return d, nil
}

func (a *App) webcamsList(ctx context.Context, x *rpc.Session, _ json.RawMessage) (any, error) {
	if x.Actor().Kind != rpc.ActorLocal {
		return nil, errWebcamLocal
	}
	res := rpc.WebcamsListResult{Webcams: []rpc.Webcam{}}
	if a.d.Webcams == nil {
		return res, nil
	}
	res.Supported = true
	l, err := a.d.Webcams.List(ctx)
	if err != nil {
		return nil, err
	}
	devs, err := a.d.Store.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range l {
		w := rpc.Webcam{ID: c.ID, Name: c.Name}
		for i := range devs {
			if devs[i].Info.Vendor == model.VendorWebcam && attachedID(&devs[i]) == c.ID {
				w.DeviceID = devs[i].ID
			}
		}
		res.Webcams = append(res.Webcams, w)
	}
	return res, nil
}
