# Connect AI agents (MCP) and smart homes

An AI agent, or a smart home such as Home Assistant, can ask about cameras and events and do what you allow. This is off until you turn it on.

## Turn it on

1. Open **Settings**, find **Agents and smart homes** and turn on **Let other programs use VNVR**.
2. Under **Who can connect**, keep **This computer** if the program runs here. Choose **Own network** if it runs on another computer.
3. Click **Create a key**, name the program, and choose its cameras and what it may do.
4. Copy the key at once: VNVR shows it only this time.
5. Follow **How to connect** at the end: a command for MCP programs and an address for HTTP.

Give each program its own key. **Take back the key** cuts that program off at once.

## What a key may do

| Permission | What the program can do |
|---|---|
| **Read** (always) | Names of cameras, events, counts of people and vehicles, scenarios |
| **See pictures** | Take pictures from the cameras at any time, open those of events |
| **Search number plates** | Which vehicles passed, where and when |
| **Control** | Turn cameras, turn scenarios on or off and run them, speak on this computer, show notices |

No key gives passwords, settings, backups or the audit log, and none can add, remove or delete anything. Looking at pictures and control are written in the audit log.

## Stay safe

- An AI agent sends what it reads, pictures of people included, to its AI provider.
- An AI agent can misunderstand, or be misled by what it reads. Give **Control** only where a mistake does no harm.
- Over HTTP, the key and the pictures cross your network unencrypted. Use HTTPS, or a network you trust. HTTPS uses a self-signed certificate.
- To use it from the internet, put a tunnel or a VPN in front. Do not open the port on your router.
