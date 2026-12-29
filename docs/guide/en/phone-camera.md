# Use a phone as a camera

An old phone can be a camera for the computer that runs VNVR (the Hub). It appears on the Hub like any other camera: live view, recording, AI and events.

## What you need

- A computer with its [Hub](hub.md) on, and the phone paired with it.
- The phone has the **Owner** role and may see **all cameras** (change this in **Hub › Paired devices** on the computer).
- VNVR 0.8.0 or later on the computer, and a phone app newer than 1.1.1. Version 1.1.1 does not have this yet.

## Turn on the camera

On the phone, open **Settings**, tap the Hub's name, scroll to **Devices on the Hub** and tap **Use this phone as a camera**.

1. Give the camera a **Name**. It is used the first time only; later, rename it on the Hub.
2. Choose the **Rear** or **Front** camera.
3. Tap **Turn on the camera**, read the question, then tap **Turn on the camera** again. The first time, let VNVR use the camera.

## While the camera is on

1. The state. **Sending pictures**: somebody is watching or the Hub is recording. **Ready**: the camera is on but nobody needs its picture, so the phone sends nothing.
2. **Dark screen**: the screen goes black to avoid glare and save power while the camera keeps running. Tap to show it again.
3. **Turn off the camera**: the Hub stops getting pictures and stops recording it.

To have the Hub record the phone, turn on **Record this camera** on the computer, as for any other camera.

## Good to know

- **VNVR must stay open on the screen.** Locking the phone or opening another app stops the camera; open VNVR again and it carries on. Do not darken the phone with the power button: use **Dark screen**.
- Keep the phone plugged in. Hours of use warm it and wear its battery; keep it out of the sun and out from under covers.
- Picture only; no sound is sent.
- Everyone who can see the Hub's cameras sees what the phone sees.
- When the network drops, the phone tries again by itself. Nothing is recorded meanwhile.

## If it does not work

| VNVR says | What to do |
|---|---|
| This Hub cannot take this phone's camera | Update VNVR on the Hub, then give the phone the **Owner** role with all cameras. |
| This phone's camera did not open | Close other apps that use the camera, then turn it on again. |
| This camera was removed from the Hub | Somebody removed it on the Hub. Tap **Close**, then turn it on again if you still want it. |

If **Use this phone as a camera** is not there, the Hub is out of date or not connected, or the phone may not manage devices.
