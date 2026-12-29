package app

import "github.com/vnvr-app/vnvr-desktop/core/internal/model"

// LiveWants exposes liveWants to the app_test package.
func (a *App) LiveWants(e model.Event) bool { return a.liveWants(e) }

// DeviceEvent hands the app an event as a device's stream would.
func (a *App) DeviceEvent(deviceID string, e model.Event) { a.onEvent(deviceID, e) }
