# Events and AI

## Where events come from

- **From recorders and cameras:** VNVR receives the events the devices report: motion, line crossing, intrusion, video loss, tampering, and people/vehicles if the device has that smart feature. Events arrive only when the matching feature is turned on in the device.
- **From VNVR's AI on this computer:** detects **people** and **vehicles** on this computer, even for cameras without smart features.

Events are kept for 30 days.

## The Events page

- Filter by **Device**, **Channel**, **Event type** and **Day** (previous / next day arrows, or pick a date).
- Each row has the picture (when there is one), time, camera, type and duration. An event still going on shows **Ongoing**.
- New events appear as they happen. Each day shows up to the latest 500 events.
- Click the picture or **Play** to open the camera in **Playback** at the time of the event.

Event types: Motion, Line crossing, Intrusion, Person, Vehicle, Video loss, Tampering, Other.

## People and vehicle detection on this computer

1. On the **Live** page, select the camera.
2. In the **Details** panel, turn on **Detect people and vehicles**.
3. The first time, VNVR downloads about 75 MB of AI files (internet needed once); a progress bar shows the MB received. If the download fails, check the connection and click **Try again**.

From then on, each time a person or vehicle is seen VNVR creates an event with **a picture of that moment**. Detection runs entirely on this computer: no video is sent anywhere. (Only if you add a [question for an AI provider](ai-models.md) are pictures of that camera sent.) Event pictures are kept as they are, with nothing blurred.

Turn it on per camera, since each camera takes more processing. If this computer cannot run the AI, the Details panel says "AI detection is not available on this computer."

### Graphics card or CPU

Open **Monitor › Overview** and look at **Runs on**.

The label tells what the AI is running on:

- **DirectML**: the graphics card, on Windows.
- **CoreML**: the Mac's own chip.
- **CPU**: the computer's processor. The AI still detects, but with a lighter model and more work for the computer.

VNVR chooses by itself; there is nothing to set up. A Windows computer without a suitable graphics card uses the CPU.

If the graphics card fails while the AI is running, VNVR moves to the CPU and keeps detecting. To use the graphics card again, update its driver and restart the computer.

The **Cameras** tab shows the **fps** (frames per second) and the time per frame of each camera. If the fps drops a lot when you turn on more cameras, turn AI off where you need it least.

To detect other things, or use other models per camera and per zone, see [Choose the AI for each camera](ai-models.md).

AI events work everywhere else too: the Events page, [event recording](recording.md) and [Telegram alerts](telegram.md).
