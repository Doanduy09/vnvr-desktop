**English** · [Tiếng Việt](mcp.vi.md)

# Agents (MCP) and smart homes (HTTP)

Settings > MCP lets other programs use this computer's cameras. Code: `core/internal/mcp` (protocol), `core/internal/app/mcp.go` (port, keys, RPC), `core/internal/app/mcp_tools.go` (what they can do), `ui/src/components/McpSettings.svelte`.

One port, 8486 unless changed, takes HTTP and HTTPS (self-signed) and is closed until the user turns it on:

- `POST /mcp`: MCP over Streamable HTTP, JSON answers only, no session. Protocol 2026-07-28, and 2025-11-25, 2025-06-18 and 2025-03-26 with `initialize`.
- `/api/v1/<tool>`: the same tools for programs without MCP. `GET` with the arguments in the address for tools that only look; `POST` with a JSON object for all. Pictures come back as they are. Errors: `{"error": "…"}` with 401 (key), 404 (no such tool for this key), 422 (arguments, or VNVR refused), 429 (too many).

The key goes in `Authorization: Bearer <key>`, or as the password of Basic. Never in the address.

## Tools

| Tool | Arguments | Permission | Gives or does |
|---|---|---|---|
| `list_cameras` |  | read | Cameras: id, name, recorder, online, ptz, ai |
| `list_events` | camera, kind, minutes or from/to, limit | read | Events, newest first |
| `count_objects` | camera, minutes or from/to | read | In, out and passed, by class |
| `list_scenarios` |  | read | Scenarios and their last run |
| `get_picture` | camera | pictures | A JPEG now |
| `get_event_picture` | event | pictures | The picture of an event |
| `search_plates` | plate, camera, minutes or from/to, limit | plates | Vehicles by plate |
| `move_camera` | camera, direction, seconds (≤ 5) | control | Turns, then stops |
| `goto_preset` | camera, preset | control | A saved position |
| `turn_scenario` | scenario, on | control | On or off |
| `run_scenario` | scenario, camera | control | Runs it once, for real |
| `speak` | text, volume | control | On this computer's speakers |
| `notify` | text | control | A notice under the bell |

A camera id is `<device id>:<channel>`. Without a time, the last 60 minutes; at most 31 days.

## Security

- Closed by default, then only `127.0.0.1`; the user opens it to the private network separately. Addresses that are not private are refused.
- A key is 256 random bits, shown once; its SHA-256 is kept, in the settings encrypted on the disk (`mcp.config`). `settings.get` and `settings.set` refuse `mcp.*`. A restored backup brings no keys back and leaves the port closed.
- Reading is what every key may do; pictures, plates and control are given one by one, and cameras can be limited. What a key may not use does not appear in its list. A scenario is there only when the key sees all its cameras. Events of a whole device need a key for every camera. Cameras of another Hub are never there.
- No tool reads or changes passwords, settings, keys, device addresses, backups or the audit log, or adds, removes or deletes anything. A new tool is added in `mcpTools` on purpose; nothing is taken over from the RPC methods.
- Control and pictures are written in the audit log with the key's name (pictures once an hour for each camera).
- Requests with an `Origin` (web pages) are refused, and `GET` changes nothing. Per key and minute: 120 calls, 30 pictures, 30 changes; per address 20 wrong keys; 16 calls at once; 64 KB a request.
- Agents are told that names, labels and plates are data. That does not make an agent safe from text it reads: give Control only where a mistake does no harm.

## RPC

| Method | |
|---|---|
| `mcp.get` | → `{on, port, lan, open, error?: "busy", addresses, keys}` |
| `mcp.set` | `{on, port, lan, accept?}`; `accept` to turn it on or let the network in |
| `mcp.key.add` | `{name, cams?, pictures?, plates?, control?, accept}` → `{key, state}`; at most 20 |
| `mcp.key.remove` | `{id}`; works at once |

In the web interface `mcp.set` and `mcp.key.add` ask for the administrator password again.
