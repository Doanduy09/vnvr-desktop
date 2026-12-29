# Scenarios: the camera sees, VNVR acts

A scenario joins what a camera sees to what should be done. For example: a stranger at night, take a picture, ask an AI whether they are climbing the gate, and if so speak through the speaker and send a Zalo message.

The computer running VNVR must be on for scenarios to run.

## Start from a sample

Open **Scenarios** in the left column.

1. The scenarios you have. The switch on a card turns the whole scenario on or off.
2. Samples ready to use: stranger at night, classroom, phone during working hours, unknown vehicle at the gate, smoke or fire, dog on the sofa. **Draw it yourself** has only the Start block.
3. **New scenario** also opens an empty drawing.

A sample needs three more things from you:

1. Click the **Start** block and choose the cameras.
2. Click each block with a warning sign and fill in what is missing, such as the AI provider.
3. Click **Try it**, then **Save** and turn the scenario on.

## The drawing

1. **Blocks.** Drag a block onto a wire or the ground, or click it to add it at the end.
2. **The + sign** appears when the mouse is over a wire. Click it to put a block in between.
3. **The settings of the block** you selected. **Use this block** turns off one block without removing it: the run passes over it and goes on. If you turn off an event block right after Start, that event no longer starts the scenario.
4. **The switch of the whole scenario.**

To join two blocks, drag from the dot under one to the other. A dot can have several wires, and those ways all run. **Tidy up** arranges the drawing again.

### Blocks that start a scenario

The block right after **Start** is the event that starts a run. You can put several there; the one that happens starts its own way.

| Block | Runs when |
|---|---|
| **Detect** (Person, Vehicle, Dog...) | The camera sees it. The list comes from the models on this computer, so [adding a model](ai-models.md) adds blocks. |
| **Behaviour** | An AI rule of the camera happens, such as loitering. |
| **Licence plate read** | The camera has read the plate of a vehicle. |
| **Camera reports** | No picture, camera covered or motion, as told by the camera or recorder. |
| **On a timer** | Every 1 minute to 1 hour. Good for questions to an AI, such as "is there smoke?". |

### Blocks that check and branch

Each result goes its own way.

| Block | Ways |
|---|---|
| **Recognise a person** | Known, Stranger, Face not clear. Faces are compared on this computer only. |
| **Ask AI** | Yes, No, Not sure. The picture is sent to the AI provider you choose. |
| **Plate on the list** | Yes, No. The vehicles are in **Monitor › Vehicle management**. |
| **Between hours** | Yes, No. |
| **Detect** further down | Yes, No: does the camera see it right now? |

### Blocks that do something

- **Take a picture**: the whole picture or a close up, from the camera that saw it or another one.
- **Send to Zalo**, **Send to Telegram**: link a chat first in **Settings › Notifications**.
- **Notify in the app**: shows a notice, with a sound if you like.
- **Play on a speaker**: reads your words aloud on **This computer**, or sends them to a speaker elsewhere through an **API or webhook**. Click **Play it now** to hear it first.
- **Call another system**: sends the words and the picture to n8n, Home Assistant or your own software.
- **Save to Events**: shown on the Events page with the picture.

### Fill in details

Below the message are buttons for the camera, the time, the person's name, the plate and the AI's answer. Click one to insert it; VNVR puts in the real details when it runs.

A camera needs a moment to read a plate. A message with the plate in it waits up to 15 seconds when a vehicle comes into view, or 5 seconds for other events. If no plate is read, the message says so. Plate reading must be on for the camera.

## Hours and rest

Click the **Start** block to set:

- **When**: all day, or between hours. Hours past midnight work too, such as 22:00 to 06:00.
- **Rest between two runs**: counted for each camera, so that somebody standing there does not cause message after message.
- **Something new while it runs**: ignore it, wait and then run, or run side by side.

## Try it

1. **Run for real** does everything once: the speaker plays, messages are sent. It works while the scenario is off. If something leaves the computer, VNVR asks first. **Simulate** only shows the way; nothing is sent or played.
2. When simulating, you choose the result of each check.
3. The way it took is green. A finished block has a tick, a failed one a red mark.
4. The result. While it runs, there is a **Stop** button here.

The **Try it** button in the bar at the top uses the choice made here. At first that is **Run for real**.

The **Past runs** tab keeps the latest runs. Click one to see the way it took and which block failed.

## Turn it on

1. What VNVR will do by itself, without asking again.
2. What leaves the computer, and where it goes.
3. What is switched on in the cameras' AI because the scenario needs it. Turning the scenario off does not undo it.

**You still have to do this** appears when something is missing, such as a linked Zalo chat. Until then that block does nothing.

## Scenarios and monitoring

[The AI of a camera](events-and-ai.md) decides **what is seen**. A scenario decides **what happens next**.

- If the AI of a camera is off, its detection blocks do not run. While monitoring is paused, no scenario starts by itself.
- Alerts you set on a camera are sent separately. If an alert and a scenario both send to the same chat, you get two messages.

## Use it fairly

- An AI can be wrong. Do not let a scenario judge a person: send the picture to someone who can look. Words on a speaker should remind everybody, not name one person.
- Tell the people who may be recorded, above all in classrooms and at work, and follow the rules where you live.
- The smoke or fire scenario does not replace a fire alarm.
- Scenarios and AI settings are encrypted on this computer. A [VNVR backup](backup.md) includes them.

A computer can have 50 scenarios of up to 60 blocks each. VNVR cannot yet play through a camera's own speaker or play sound files.

## When something goes wrong

| You see | What to do |
|---|---|
| A scenario is on but does not run | See whether the Start block says AI is off, whether monitoring is paused, and whether the hours are right. |
| **A camera is not set up for it** | Click that line to switch on what the camera lacks. |
| The plate is always missing | Turn on plate reading for the camera. It must see plates clearly and stand close to where vehicles pass. |
| The speaker is silent | Click **Play it now** in the block. Check the volume of the computer running VNVR, not the one you are viewing from. |
| No Zalo or Telegram message | Send a test in **Settings › Notifications**, then look at the error in **Past runs**. |
| Too many messages | Raise **Rest between two runs** or **How long in view**. |
