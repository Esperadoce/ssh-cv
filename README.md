# ssh-cv

> An interactive CV accessible directly from your terminal via SSH — built with the [Charm](https://charm.sh) stack.

```
ssh cv.hicham.dev -p 2222
```

![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go)
![Charm](https://img.shields.io/badge/Charm-Wish%20%2B%20BubbleTea%20%2B%20LipGloss-FF00AA?style=flat-square)
![Docker](https://img.shields.io/badge/Docker-ready-2496ED?style=flat-square&logo=docker)

---

## What is this?

A full interactive TUI (Terminal UI) served over SSH. No website, no browser — just a terminal.
Anyone can view my CV by running a single SSH command.

It also has a **Snake game** on tab 6. Because why not.

## Preview

```
 ██╗  ██╗██████╗
 ██║  ██║██╔══██╗   BOUCHIKHI
 ███████║██████╔╝   Senior .NET Developer  -  IT Professional
 ██╔══██║██╔══██╗   Lyon, France
 ██║  ██║██████╔╝
 ╚═╝  ╚═╝╚═════╝   [ C# - .NET Core - Azure - Go - TypeScript ]

 1:About | 2:Experience | 3:Projects | 4:Skills | 5:Contact | 6:Snake
```

## Controls

| Key | Action |
|-----|--------|
| `← →` or `h l` | Navigate tabs |
| `1` – `6` | Jump to tab |
| Arrow keys | Control snake (tab 6) |
| `r` | Restart snake |
| `q` | Quit |

---

## Stack

| Library | Role |
|---------|------|
| [charmbracelet/wish](https://github.com/charmbracelet/wish) | SSH server |
| [charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | TUI framework |
| [charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | Styling |

---

## Run with Docker

```bash
# Pull and run
docker run -d \
  --name ssh-cv \
  --restart unless-stopped \
  -p 2222:2222 \
  -v ssh-cv-data:/data \
  esperadoce/ssh-cv

# Connect
ssh localhost -p 2222
```

> No SSH key needed — connect with any client, hit Enter if prompted for a password.

---

## Build from source

**Requirements:** Go 1.22+

```bash
git clone https://github.com/Esperadoce/ssh-cv
cd ssh-cv

go mod tidy
go run .

# In another terminal:
ssh localhost -p 2222
```

---

## Deploy on a VPS

### 1. Install Docker

```bash
curl -fsSL https://get.docker.com | sh
```

### 2. Run the container

```bash
docker run -d \
  --name ssh-cv \
  --restart unless-stopped \
  -p 2222:2222 \
  -v ssh-cv-data:/data \
  esperadoce/ssh-cv
```

### 3. Open the firewall

```bash
# UFW (Ubuntu/Debian)
sudo ufw allow 2222/tcp

# firewalld (CentOS/RHEL)
sudo firewall-cmd --add-port=2222/tcp --permanent && sudo firewall-cmd --reload
```

### 4. Test it

```bash
ssh yourserver.com -p 2222
```

---

## Update

```bash
docker pull esperadoce/ssh-cv
docker rm -f ssh-cv
docker run -d --name ssh-cv --restart unless-stopped \
  -p 2222:2222 -v ssh-cv-data:/data esperadoce/ssh-cv
```

---

## Build & push to Docker Hub (for maintainer)

```bash
# Build multi-arch (amd64 + arm64 for VPS/Raspberry Pi support)
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t esperadoce/ssh-cv:latest \
  --push .
```

---

## Project structure

```
ssh-cv/
├── main.go       # SSH server + full TUI (tabs + snake game)
├── go.mod        # Go module
├── Dockerfile    # Multi-stage build → minimal Alpine image
└── .gitignore
```

---

## Author

**Hicham Bouchikhi** — Senior .NET Developer, Lyon, France
[github.com/Esperadoce](https://github.com/Esperadoce) · [linkedin.com/in/hicham-bouchikhi](https://linkedin.com/in/hicham-bouchikhi)
