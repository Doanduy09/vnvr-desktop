**English** · [Tiếng Việt](scenarios.vi.md)

# Scenarios

A scenario is a drawing: Start, one event, then checks that branch and actions. Source: `core/internal/flows` (engine), `core/internal/app/flows.go` (cameras, storage, RPC), `ui/src/lib/flows` and `ui/src/components/flows` (editor).

## Format

`Flow {id, name (≤ 60), icon?, on, nodes: [{id, type, x, y, cfg}], edges: [{id, from, port, to}], updated}`. At most 50 scenarios, 60 blocks and 120 wires each, texts ≤ 1000. Exactly one `start`, no loops. An output may have several wires: they all run.

| `type` | `cfg` | Outputs | What it does |
|---|---|---|---|
| `start` | `cams` (≤ 64), `rest` s, `busy: skip\|queue\|both`, `from`, `to` | out | The one beginning. `rest` counts per camera; no hours is all day |
| `see` | `class`, `zone?`, `hold` s | yes, no | Right after Start: the event (only `yes`). Further on: is it in view now? |
| `behave` | `rule`, `zone?` | yes | Event: an AI rule of the camera |
| `plate` |  | yes | Event: a plate was read |
| `device` | `kind: loss\|tamper\|motion` | yes | Event from the camera or recorder |
| `clock` | `every` s (60–86400) | yes | Event: time has passed |
| `face` | `people?`, `wait` s (≤ 120) | known, stranger, unsure | Compared on this computer; `unsure` when no clear face came in time |
| `ask` | `service`, `question`, `fail` | yes, no, unsure | Sends the picture to an online service; `fail` is the output taken on an error or at the daily limit |
| `list` | `group?` | yes, no | Is the plate in the vehicle list? |
| `hours` | `from`, `to` | yes, no | Local time, may pass midnight |
| `snap` | `cam?`, `object` | out | Takes the picture later blocks use |
| `zalo`, `tele` | `chats?` (none: every linked chat), `text`, `picture` | out | Message |
| `notice` | `text`, `loud` | out | In the app |
| `hook` | `url`, `text?`, `picture` | out | `vnvr.scenario` webhook |
| `mark` | `label` | out | Stores an `other` event with the picture; it never starts a scenario |
| `speak` | `where: computer\|remote`, `url`, `text`, `volume` % | out | This computer's speakers (macOS `say`, Windows speech, Linux `spd-say`), or a `vnvr.scenario` webhook with `speak: true` |
| `end` |  |  | Ends the branch; optional |

Texts may hold `{camera}`, `{time}`, `{person}`, `{plate}`, `{answer}`.

An unfinished scenario can be saved but not turned on. `problems` has `{node?, code, field?, port?, warning?}`: `no_camera`, `no_event`, `not_an_event`, `event_inside`, `unreachable`, `empty`, `zone_many_cameras` (a zone needs a single camera), `no_action`, `open_branch` (a warning).

## Running

- 16 runs at once and 64 waiting; more events are dropped. A run lasts at most 5 minutes.
- `busy` says what a new event on the same camera does during a run: skip, wait, or run too.
- Nothing starts while AI is paused.
- A failed action is written in the history; the blocks after it still run.
- `needs` tells what cameras lack: `ai`, `model`, `kind`, `rule`, `plates`, `people`, `camera`, or `module` (switched off for the whole computer, no `cam`).

## RPC (this computer only)

| Method | Params → result |
|---|---|
| `flows.list` | → `{flows: FlowState[], paused, sealed}`; `FlowState` is the flow with `problems`, `needs`, `sends`, `lastRun?` |
| `flows.save` | `{flow, accept?}` → `FlowState`; no `id` makes a new one |
| `flows.turn` | `{id, on, accept?}` |
| `flows.remove` / `flows.runs` | `{id}` / `{id}` → `{runs}`, newest first |
| `flows.try` | `{flow, event?, answers?}` → `{steps}`: walks the drawing and does nothing |
| `flows.speak` | `{text, volume}`: read it now on this computer |

`accept: true` is required when a scenario that is on sends something out (`sends`: `ask`, `zalo`, `tele`, `hook`, `speak`), else `1200`. A service a scenario asks cannot be removed. Notification `flows.changed {id}`.

## Encryption

Settings whose key starts with `ai.` or `flows.` are stored with AES-GCM; the key `settings/key` is in the vault of the operating system and goes with VNVR backups. Older versions cannot read them. Model files are not encrypted.
