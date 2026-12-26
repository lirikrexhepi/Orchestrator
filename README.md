# Orchestrator

Run and supervise AI coding agents from your desktop and your phone. Orchestrator is a native Windows app built with Go and React ([Wails](https://wails.io/)), plus an installable iOS home-screen app that connects back to your PC.

- **Website:** https://lirikrexhepi.github.io/Orchestrator/
- **Phone app:** https://orchestrator-mobile.vercel.app

![Orchestrator home](website/public/assets/shots/desktop-home-dune-2000.webp)

## Features

- **Many agents, one place.** Run Claude Code, Codex, OpenCode and Antigravity side by side.
- **Built for speed.** Start new chats quickly and flip between active threads with `Ctrl` + arrow keys or `Ctrl` + `Space` for grid view.
- **Per-task models and worktrees.** Pick a model for each task and start every agent in its own git worktree so they never step on each other.
- **Review before it lands.** Stage, commit and publish from the agent's own worktree.
- **Autonomous bots and rooms.** Schedule recurring checks and group bots into shared rooms.
- **Remote control and linked machines.** Pair computers over Tailscale or LAN TLS, offload heavy runs mid-chat, and approve actions from your phone.

## Desktop

| Home | Chat |
|---|---|
| ![Home](website/public/assets/shots/desktop-home-dune-1000.webp) | ![Chat](website/public/assets/shots/desktop-chat-dune-1000.webp) |

| Diffs | Models |
|---|---|
| ![Diffs](website/public/assets/shots/desktop-git-dune-1000.webp) | ![Models](website/public/assets/shots/desktop-models-dune-1000.webp) |

| Bots | Linked devices |
|---|---|
| ![Bots](website/public/assets/shots/desktop-bots-dune-1000.webp) | ![Devices](website/public/assets/shots/desktop-devices-dune-1000.webp) |

## Phone

The phone app is a home-screen web app served by the desktop app over your network. Open **Settings > Devices** on the desktop and turn on **Phone access** to sign in. From there you can follow chats live, approve or deny agent actions, read diffs, browse files, switch models and open previews while away from your desk.

<p>
  <img src="website/public/assets/shots/mobile-chat-live.webp" width="180" alt="Live chat">
  <img src="website/public/assets/shots/mobile-approval.webp" width="180" alt="Approval request">
</p>

## Layout

- `desktop/`: the Wails app (Go entry point, React frontend in `desktop/frontend`, build assets)
- `internal/`: Go packages shared by the desktop app and the phone server
- `internal/remote/mobile/`: the phone app (React + Vite), embedded into the desktop binary at build time
- `cmd/`: developer tools
- `scripts/`: Windows install, update, and publish scripts
- `tools/`: Vite plugins shared by both UIs
- `website/`: product page (Vite + React + Tailwind v4, deployed to GitHub Pages)

## Setup locally

### Prerequisites

- Windows 10 or 11
- [Go](https://go.dev/dl/) 1.25 or newer
- [Node.js](https://nodejs.org/) 22 or newer (includes npm)
- [Wails CLI v2](https://wails.io/docs/gettingstarted/installation): `go install github.com/wailsapp/wails/v2/cmd/wails@latest`
- At least one agent CLI installed and signed in (for example Claude Code or Codex)

Run `wails doctor` to confirm your toolchain is ready.

### Run in development

```powershell
git clone https://github.com/lirikrexhepi/Orchestrator.git
cd Orchestrator/desktop
wails dev
```

This starts the desktop app with live reload for the Go backend and the React frontend.

### Build

From `desktop/`:

```powershell
wails build
```

The executable is written to `desktop/build/bin/orchestrator.exe`. The build also compiles the phone app, which is embedded into the binary and not committed.

To replace the installed exe with a fresh build, run `scripts/update-exe.ps1` from the repo root.

### Phone app on its own

```powershell
cd internal/remote/mobile
npm install
npm run dev
```
