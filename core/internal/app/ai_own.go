package app

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/registry"
	"github.com/vnvr-app/vnvr-desktop/core/internal/ai/vision"
	"github.com/vnvr-app/vnvr-desktop/core/internal/rpc"
)

// A user's own model is one ONNX file, described in the app instead of in a
// pack (registry/own.go).

const (
	trialSide   = 1920 // longest side of the picture a model is tried on
	trialPixels = 40_000_000
)

func errTrialPicture() error {
	return rpc.NewError(rpc.CodeInvalid, "This picture cannot be read. Choose a JPEG or PNG picture.")
}

func ownModel(m rpc.AIOwnModel) registry.Own {
	return registry.Own{Draft: m.Draft, Name: m.Name, Format: m.Format, Width: m.Width, Height: m.Height, Labels: m.Labels, Detect: m.Detect,
		Color: m.Color, Letterbox: m.Letterbox, Scale: m.Scale, Threshold: m.Threshold}
}

func (a *App) aiDraftOpen(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIDraftOpenParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	var d registry.Draft
	if _, err = a.adding(ctx, r, "", func(ctx context.Context) (_ registry.Detector, err error) {
		d, err = r.OpenDraft(ctx, p.Path, p.URL)
		return
	}); err != nil {
		return nil, regErr(err)
	}
	return rpc.AIDraft{ID: d.ID, File: d.File, Bytes: d.Bytes, Name: d.Name, Formats: d.Formats, Counts: d.Counts, Width: d.Width, Height: d.Height, Fixed: d.Fixed, Labels: d.Labels}, nil
}

func (a *App) aiDraftDrop(_ context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIDetectorID
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	r.DropDraft(p.ID)
	return struct{}{}, nil
}

// trialPicture makes one JPEG of a reasonable size of a camera's or a
// user's picture.
func trialPicture(b []byte) ([]byte, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width < 16 || c.Height < 16 || c.Width*c.Height > trialPixels {
		return nil, errTrialPicture()
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, errTrialPicture()
	}
	return vision.FromImage(src).JPEG(90, trialSide)
}

func (a *App) aiDraftTry(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIDraftTryParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	pic := p.Picture
	if len(pic) == 0 {
		if pic, err = a.cameraPicture(ctx, p.DeviceID, p.Channel); err != nil {
			return nil, err
		}
	}
	if pic, err = trialPicture(pic); err != nil {
		return nil, err
	}
	res, err := r.TryOwn(ctx, ownModel(p.Model), pic)
	if err != nil {
		return nil, regErr(err)
	}
	out := rpc.AIDraftTryResult{Picture: pic, Seen: []rpc.AISeen{}, Ms: res.Ms}
	for _, s := range res.Seen {
		out.Seen = append(out.Seen, rpc.AISeen(s))
	}
	return out, nil
}

func (a *App) aiDraftAdd(ctx context.Context, x *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIDraftAddParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	if !p.Accept {
		return nil, errNotAccepted()
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	d, err := a.adding(ctx, r, "", func(ctx context.Context) (registry.Detector, error) { return r.AddOwn(ctx, ownModel(p.Model)) })
	if err != nil {
		return nil, regErr(err)
	}
	a.audit(ctx, x, "ai.detector.add", d.ID, map[string]any{"kind": d.Kind, "name": d.Name, "from": "onnx", "accepted": true})
	a.modelReplaced()
	return detectorRPC(d), nil
}

func (a *App) aiModelExport(ctx context.Context, _ *rpc.Session, raw json.RawMessage) (any, error) {
	var p rpc.AIModelExportParams
	if err := rpc.DecodeParams(raw, &p); err != nil {
		return nil, err
	}
	r, err := a.needReg()
	if err != nil {
		return nil, err
	}
	path, err := r.Export(ctx, p.ID, p.Folder)
	if err != nil {
		return nil, regErr(err)
	}
	return rpc.AIModelExportResult{Path: path}, nil
}
