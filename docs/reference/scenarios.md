**English** · [Tiếng Việt](scenarios.vi.md)

# Scenarios

A scenario is a drawing: Start, one event, then checks that branch and actions. Source: `core/internal/flows` (engine), `core/internal/app/flows.go` (cameras, storage, RPC), `ui/src/lib/flows` and `ui/src/components/flows` (editor).

## How it works

```
camera ── vnvr-ai ── ai.Manager ──┬─ FlowAppear   something came into view, a better picture, gone
                                  ├─ FlowTracks   plates read while the vehicle is in view
                                  ├─ flowPlate    the final plate
                                  └─ flowFace     known person, stranger
camera / recorder events ─────────── flowEvent
Engine.Tick ──────────────────────── hold time, clock
                                         │
                                    flows.Engine: match the event blocks, rest, hours, busy
                                         │
                                    a run: block by block, branches at the same time
                                         │
                                    flows.Deps (core/internal/app/flows.go): pictures, AI providers, chats, speaker, webhook, events
```

- **The engine knows no camera, network or database.** Everything outside goes through `flows.Deps`, so the tests run with a fake one and a fake clock.
- **Core and editor each know the blocks.** `blocks` in `flow.go` and `SHAPES` in `graph.ts` list the outputs of every block and must agree. The core has the last word: it checks every scenario again when it is saved and turned on.
- **Two switches.** The camera's AI switch decides what is seen at all: off, the camera is not analysed and its own questions to AI providers wait. The scenario's switch decides what is done about it. Turning a scenario on offers to switch on what its cameras lack (`needs`); turning it off leaves that on.
- **A test run is a real run.** `flows.run` uses the same code as an event, with a picture taken now. Only `flows.try` does nothing.

| Where | What |
|---|---|
| `core/internal/flows/flow.go` | Format, limits, `Normalize`, `Problems` |
| `core/internal/flows/engine.go` | Events, runs, waiting for faces and plates, progress |
| `core/internal/speech` | Reading aloud on each operating system |
| `core/internal/app/flows.go` | Storage, RPC, `Deps`, `needs` and `sends`, history |
| `ui/src/lib/flows/graph.ts` | Drawing: joining, inserting, tidying, the same checks for the editor |
| `ui/src/lib/flows/blocks.ts` | Names, icons and one-line descriptions of the blocks |
| `ui/src/lib/flows/flows.svelte.ts` | Editor state, undo, saving, following a run |
| `ui/src/lib/flows/templates.ts` | Ready-made scenarios |
| `ui/src/lib/flows/share.ts` | Scenarios as files to pass on |
| `ui/src/components/flows/` | Page, canvas, palette, settings of a block |
| `ui/src/core/mock/flows.ts` | The mock core (`pnpm dev:mock`) |

## Adding a block

1. `flow.go`: the type, its entry in `blocks`, its fields in `Cfg`, and their limits in `Normalize` and `Problems`.
2. `engine.go`: what it does, in the runner. Anything outside the engine is a new method of `Deps`, done in `app/flows.go`.
3. If it sends something off the computer, add it to `flowSends`, so turning on asks first. If the camera must have something on, add it to `flowNeeds`.
4. `types.ts`, then `SHAPES`, `blocks.ts`, the form in `FlowBlockForm.svelte`, `FIELDS` in `share.ts`, and the mock.
5. Tests in `flows_test.go` and `flows.spec.ts`, the table below, and `ui/locales/vi.json`.

## Format

`Flow {id, name (≤ 60), icon?, on, nodes: [{id, type, x, y, cfg}], edges: [{id, from, port, to}], updated}`. At most 50 scenarios, 60 blocks and 120 wires each, texts ≤ 1000. Exactly one `start`, no loops. An output may have several wires: they all run.

| `type` | `cfg` | Outputs | What it does |
|---|---|---|---|
| `start` | `cams` (≤ 64), `rest` s, `busy: skip\|queue\|both`, `from`, `to` | out | The one beginning. `rest` counts per camera; no hours is all day |
| `see` | `class`, `zone?`, `hold` s | yes, no | Right after Start: the event (only `yes`). Further on: is it in view now? |
| `behave` | `rule`, `zone?` | yes | Event: an AI rule of the camera: `loiter`, `line_cross`, `crowd`, `parked`, `left_zone`, `near_vehicle`. `zone` is the area or line of the rule |
| `plate` |  | yes | Event: a plate was read |
| `device` | `kind: loss\|tamper\|motion` | yes | Event from the camera or recorder |
| `clock` | `every` s (60–86400) | yes | Event: time has passed |
| `face` | `people?`, `wait` s (≤ 120) | known, stranger, unsure | Compared on this computer; `unsure` when no clear face came in time |
| `ask` | `service`, `question`, `fail` | yes, no, unsure | Sends the picture to an AI provider; `fail` is the output taken on an error or at the daily limit |
| `list` | `group?` | yes, no | Is the plate in the vehicle list? |
| `hours` | `from`, `to` | yes, no | Local time, may pass midnight |
| `snap` | `cam?`, `object` | out | Takes the picture later blocks use |
| `zalo`, `tele` | `chats?` (none: every linked chat), `text`, `picture` | out | Message |
| `notice` | `text`, `loud` | out | In the app |
| `hook` | `url`, `text?`, `picture` | out | `vnvr.scenario` webhook |
| `mark` | `label` | out | Stores an `other` event with the picture; it never starts a scenario |
| `speak` | `where: computer\|remote`, `url`, `text`, `volume` %, `voice?`, `rate?` (50–200 %) | out | This computer's speakers, read by the voice chosen (see Voices), or a `vnvr.scenario` webhook with `speak: true` |
| `once` | `gap` s (10–86400) | yes, no | `yes` once in `gap` on each camera, else `no`. Counted in memory: a restart begins anew. A run by hand always goes on as `yes` and is not counted |
| `wait` | `secs` (1–3600) | out | The run stands still, then goes on |
| `end` |  |  | Ends the branch; optional |

Blocks that call something outside (`ask`, `snap`, `zalo`, `tele`, `hook`, `speak` with `remote`) also take `limit`, the seconds one try may last (≤ 120; 0: as long as the service allows), and `retry`, further tries after a failure (≤ 3, 3 s apart). A message whose answer came too late may be sent twice.

Texts may hold `{camera}`, `{time}`, `{person}`, `{plate}`, `{answer}`.

When the run did not begin with a `plate` event, `list` and a text with `{plate}` wait for the camera to read a plate: up to 15 s after a vehicle came into view, 5 s after anything else (not after `clock`). The plate of a vehicle parked there before is not taken for one that came. `needs` then includes `plates`. A plate or person nobody knows is written as “plate not read” or “somebody not recognised”. `speak` reads a plate sign by sign.

A node may have `off: true` (not Start and End). An event block then starts nothing. Any other block is passed over: the run goes on along its first output (`face`: `stranger`, `list`: `no`), and the step has `skip: true`. Blocks that are off count in neither `needs` nor `sends`.

An unfinished scenario can be saved but not turned on. `problems` has `{node?, code, field?, port?, warning?}`: `no_camera`, `no_event`, `not_an_event`, `event_inside`, `unreachable`, `empty`, `zone_many_cameras` (a zone needs a single camera), `event_off` (every block that could start it is off), `no_action`, `open_branch` (a warning).

## Running

- 80 runs at once; more events are dropped. Of all their blocks 16 work at the same time, `wait` not counted. A run lasts at most 15 minutes plus its `wait` blocks.
- Turning a scenario off or removing it stops its runs under way, except those started by hand.
- `busy` says what a new event on the same camera does during a run: skip, wait, or run too.
- Nothing starts while AI is paused, except `flows.run`.
- Detections come from the camera's own AI settings: a scenario adds no detector. The camera's alerts and the scenario both act on the same detection.
- A failed action is written in the history; the blocks after it still run.
- A step has `from` (the block before it), `data` (`camera`, `time`, `class`, `rule`, `person`, `plate`, `answer`, and `text` for what was sent, each up to 300 characters; never an address) and `picture: true` when it went on with one. Pictures of the last 20 runs stay in memory only, for `flows.picture`.
- `needs` tells what cameras lack: `ai`, `model`, `kind`, `rule`, `plates`, `people`, `camera`, or `module` (switched off for the whole computer, no `cam`).

## RPC (this computer only)

| Method | Params → result |
|---|---|
| `flows.list` | → `{flows: FlowState[], paused, sealed}`; `FlowState` is the flow with `problems`, `needs`, `sends`, `lastRun?` |
| `flows.save` | `{flow, accept?}` → `FlowState`; no `id` makes a new one |
| `flows.turn` | `{id, on, accept?}` |
| `flows.remove` / `flows.runs` | `{id}` / `{id}` → `{runs}`, newest first |
| `flows.try` | `{flow, event?, answers?}` → `{steps}`: walks the drawing and does nothing |
| `flows.run` | `{flow, event?, cam?, plate?, accept?, assume?}` → `{run}`: runs it once now on `cam`, on or off, saved or not. The blocks do their work for real. A `see` right after Start looks through the camera for up to 30 s and ends the run when it does not see the thing; `assume: true` takes it as seen. Any other event counts as having just happened. Refused at once when the camera's AI cannot see the thing |
| `flows.picture` | `{run, node}` → `{jpeg?}`: the picture the block went on with, at most 960 wide; none when no longer kept |
| `flows.stop` | `{run}`; what was already done stays done |
| `flows.speak` | `{text, volume, voice?, rate?}`: read it now on this computer. `{instead?}`: why the computer's own voice stood in (`key`, `nokey`, `service`) |
| `speech.get`, `speech.set` | `{voice, rate}` for the whole app |
| `speech.key.set` | `{service: azure\|google, key, region?, accept}`: tried, then kept in the vault; an empty key removes it |
| `speech.voices` | `{service}`: its voices for the app's language |

`accept: true` is required when a scenario that is on sends something out (`sends`: `ask`, `zalo`, `tele`, `hook`, `speak` with `remote` or an online voice), else `1200`. An AI provider a scenario asks cannot be removed. Notifications: `flows.changed {id}`, and `flows.progress {run, flow, cam, test?, node?, step?, end?, done?}` when a block begins (`node`), ends (`node`, `step`) and when the run is over (`end`).

## Sharing

A scenario is passed on as JSON: `{vnvr: "scenario", version: 1, name, icon, nodes, edges}`. Written and read by `ui/src/lib/flows/share.ts`, which knows for each block what a file may hold. Cameras, areas, people, vehicle groups, AI providers, chats and addresses belong to one computer: they are neither written nor read, so a file from a stranger cannot make a scenario send anything to an address of theirs. An imported scenario is off and not saved. A block of a newer VNVR is refused with that reason.

## Encryption

Settings whose key starts with `ai.` or `flows.` are stored with AES-GCM; the key `settings/key` is in the vault of the operating system and goes with VNVR backups. Older versions cannot read them. Model files are not encrypted.

## Tests

```bash
cd core && go test -race ./internal/flows ./internal/speech && go test -run Flow ./internal/app
cd ui && pnpm vitest run src/lib/flows src/core/mock/flows.spec.ts
```

## Voices

`core/internal/speech`. A voice is `computer` (macOS `say`, Windows speech, Linux `spd-say`), `azure:<name>` or `google:<name>`, the last two with the user's own key. With no voice chosen it is Azure's Hoài My (`vi-VN-HoaiMyNeural`; English: Ava) once there is an Azure key, else `computer`. The sound comes as WAV; the last 24 sentences stay in memory. When the service fails, the computer's voice reads.

The voices Microsoft Edge reads pages with are the same ones, but that service is locked to Edge, so VNVR uses Azure Speech.

## Limits

- `speak` reads text only, not sound files. When neither an online voice nor one of the computer reads the language, the step fails and says so.
- `left_zone` cannot tell the owner from a thief: only the `face` block can, when the face is clear. Vehicles parked close together may be mixed up. A vehicle that vanishes with nobody seen near it is not reported.
- The speakers of cameras, sirens and lights, counting and saving a clip are not blocks yet. A webhook can do them through another system.
- Whether a Zalo group can be linked depends on what Zalo allows its bots; it has not been tried with a real group.
- Speech on Windows and Linux is covered by unit tests only.
