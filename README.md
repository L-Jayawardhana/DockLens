# 🐳 DockLens

![Go Version](https://img.shields.io/badge/Go-1.25+-00ADD8?style=flat&logo=go)
![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey)
![License](https://img.shields.io/badge/License-MIT-blue.svg)

**DockLens** is a blazing-fast, lightweight Terminal UI (TUI) for monitoring and managing Docker environments.

Built entirely in Go, it interacts directly with the Docker Engine SDK to provide real-time insights without the heavy resource footprint of traditional desktop applications. Designed for developers who live in the terminal.

---

## 🖼️ UI Preview

![DockLens Welcome Screen](assets/docklens-welcome.png)

---

## 🆕 Latest Upgrades

- **🚀 v2.1.0 Release**: Docker context support, light theme, better macOS terminals, and many reliability fixes.
- **🔌 Docker Contexts**: Connects to the same daemon as the `docker` command, including Docker Desktop, Colima, OrbStack and Rancher Desktop.
- **🌗 Light Theme**: Colors adapt to the terminal background; `DOCKLENS_THEME` overrides the choice.
- **📐 Small Terminals**: Logs, help and confirmations stay usable at 80x24.
- **🚀 v2.0.0 Release**: Compose groups, container up/down, live logs, container shell, and a restructured codebase.
- **🧩 Compose Groups**: Containers grouped by Compose project, with start/stop/restart/kill/remove for the whole group.
- **🐚 Container Shell**: `e` opens a shell in a new window of your current terminal, `E` in the same terminal.
- **📡 Live Log Streaming**: Logs follow in real time; `f` pauses, `J`/`K` scroll back.
- **⏯️ Container Up/Down**: Start, stop, restart and remove containers from the detail panel.
- **🚀 v1.0.0 Release**: First public release with install script, version command, and all core features.
- **🎬 Welcome Screen**: New startup page with DockLens branding, quick description, and `enter` to continue.
- **👤 Developer Credits**: Welcome screen footer now includes developer, GitHub username, and contact email in a clean horizontal layout.
- **💾 System Disk Usage**: System tab now shows real Docker `system df` usage values (images, volumes, cache, reclaimable).
- **🧹 Working System Prune**: System Prune now runs real Docker prune actions and shows reclaim summary.
- **🧩 Tab UI Fixes**: Top tab boxes now render with complete bottom borders.
- **📜 Live Container Logs**: Running containers can fetch and display real logs directly in the detail view.

---

## ✨ Features

- **🚢 Container Management**: View all containers (running and stopped) with real-time status badges.
- **🐚 Container Shell**: Press `e` to open a shell (bash, or sh) inside a running container in a new terminal window, so DockLens stays on screen. `E` uses the current terminal (also the fallback over SSH). Set `DOCKLENS_TERMINAL` (e.g. `kitty` or `alacritty -e`; on macOS also `Terminal`, `iTerm` or `ghostty`) to choose the terminal app.
- **🧩 Compose Groups**: Containers are grouped by Docker Compose project. Start, stop, restart, kill or remove a whole project at once.
- **📊 Live Resource Monitoring**: Live CPU percentage and memory usage (MiB) with visual progress bars.
- **📜 Live Logs**: The selected container's logs stream in real time. Pause with `f`, scroll back with `J`/`K`.
- **🖼️ Image Explorer**: List local Docker images, tags, and sizes.
- **📦 Volume & Network Insights**: Simple overview of your Docker storage and networking layers.
- **⚡ Auto-Refresh**: 3-second live refresh cycle keeps your view synced with the Docker daemon (disk usage refreshes every 30 seconds).
- **⌨️ Vim-Style Navigation**: Fluid navigation using `j`/`k` or arrow keys.
- **🎨 Modern Aesthetics**: A premium "Command Center" interface powered by Lip Gloss.

---

## 🛠️ Tech Stack

* **Language:** Go 1.25+
* **TUI Framework:** [Bubble Tea](https://github.com/charmbracelet/bubbletea)
* **Styling:** [Lip Gloss](https://github.com/charmbracelet/lipgloss)
* **Docker API:** [Docker Engine SDK for Go](https://github.com/moby/moby)

---

## 🚀 Getting Started

### Prerequisites

* Docker daemon running.
* Permission to access the Docker socket (on Linux, typically by being in the `docker` group).
* The `docker` command on your `PATH`, only for opening container shells (`e` / `E`).
* Go 1.25 or higher, only for building from source.

---

### Platform & Support

- **Development environment:** This project was developed in an Arch Linux environment.
- **Supported platforms:** Linux and macOS. Windows binaries are built but not yet tested, and the install script doesn't support Windows.
- **Docker connection:** DockLens connects to the same daemon as the `docker` command: `DOCKER_HOST` if set, otherwise the active [Docker context](https://docs.docker.com/engine/manage-resources/contexts/), otherwise the default socket. Docker Desktop, Colima, OrbStack and Rancher Desktop work without extra setup. Contexts that use `ssh://` are not supported.
- **macOS permission:** The first time you press `e`, macOS asks whether your terminal may control Terminal, iTerm or Ghostty. If you declined, allow it in System Settings → Privacy & Security → Automation, or use `E`.
- **Colors:** DockLens adapts to light and dark terminal backgrounds. If it guesses wrong (e.g. inside tmux), set `DOCKLENS_THEME=light` or `DOCKLENS_THEME=dark`.
- **Font:** Tab and menu icons use [Nerd Font](https://www.nerdfonts.com/) glyphs. Without a Nerd Font, some icons show as boxes.

---

### Quick Install (Latest Release)

Install with one command:

```bash
curl -fsSL https://raw.githubusercontent.com/L-Jayawardhana/DockLens/main/scripts/install.sh | sh
```

This installs to `/usr/local/bin`. To install elsewhere, set `INSTALL_DIR`:

```bash
curl -fsSL https://raw.githubusercontent.com/L-Jayawardhana/DockLens/main/scripts/install.sh | INSTALL_DIR=~/.local/bin sh
```

Verify installed version:

```bash
docklens --version
```

After installation you can run DockLens from your terminal with:

```bash
docklens
```

### Homebrew (macOS and Linux)

```bash
brew tap L-Jayawardhana/docklens
brew install docklens
# verify installation
docklens --version
```

After installation you can run DockLens from your terminal with:

```bash
docklens
```

---

### Build from Source

```bash
git clone https://github.com/L-Jayawardhana/DockLens.git
cd DockLens
make run          # or: go run ./cmd/docklens
make build        # builds ./docklens
make install      # builds and installs to /usr/local/bin (PREFIX=... to change)
make check        # vet + tests + gofmt check (what CI runs)
```

---

## 🗂️ Project Structure

```
cmd/docklens/      Entry point: flags, version, starts the TUI
internal/docker/   Docker Engine access (containers, images, logs, prune…) — no UI code
internal/ui/       Bubble Tea app — one file per tab plus update/view/commands
  docker.go        The Docker interface the UI depends on (faked in tests)
scripts/           Install script
goreleaser.yaml    Release builds and Homebrew formula
PKGBUILD           Arch Linux package
```

---

## ⌨️ Controls

| Key | Action |
|-----|--------|
| `tab` / `shift+tab`, `h` / `l`, `←` / `→` | Switch between tabs |
| `1`–`5` | Jump to a tab |
| `j` / `k`, `↓` / `↑` | Navigate items in the left panel |
| `g` / `G` | Jump to first / last item |
| `J` / `K` | Scroll logs (scrolling up pauses live follow), or the detail panel on other tabs |
| `f` | Pause / resume live logs |
| `enter` / `space` | Open actions menu (for containers: shell, logs, start, stop, restart, kill, remove) |
| `s` | Start / stop the selected container (up / down) |
| `r` | Restart the selected container |
| `e` | Open a shell inside the running container in a **new terminal window** |
| `E` | Open the shell in **this** terminal instead (`exit` returns to DockLens) |
| `d` | Remove the selected container (must be stopped) |
| `s` / `r` / `d` on a group | Start-stop / restart / remove every container in that Compose project |
| `space` on a group | Collapse / expand the group |
| `p` | System prune (System tab): stopped containers, untagged images, anonymous volumes, unused networks, build cache |
| `y` | Confirm a destructive action (kill, remove, prune) |
| `esc` | Close menu or help |
| `?` | Show help (`j` / `k` scroll it on short terminals) |
| `q` / `ctrl+c` | Quit DockLens |

---

## 🤝 Contributing

Contributions make the open-source community an amazing place to learn, inspire, and create. Any contributions you make are **greatly appreciated**.

1. Fork the Project
2. Create your Feature Branch (`git checkout -b feature/AmazingFeature`)
3. Commit your Changes (`git commit -m 'Add some AmazingFeature'`)
4. Push to the Branch (`git push origin feature/AmazingFeature`)
5. Open a Pull Request

---

## 📄 License

Distributed under the MIT License. See `LICENSE` for more information.

