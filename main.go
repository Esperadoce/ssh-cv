package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	bbtea "github.com/charmbracelet/wish/bubbletea"
	"github.com/charmbracelet/wish/logging"
)

const (
	host = "0.0.0.0"
	port = "2222"
)

// ── Snake types ───────────────────────────────────────────────────────────────

// tickMsg carries a generation ID so stale ticks from a previous game are ignored.
type tickMsg struct{ gen int }

type direction int

const (
	dirRight direction = iota
	dirDown
	dirLeft
	dirUp
)

type point struct{ x, y int }

func tickCmd(gen int) tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg{gen}
	})
}

// ── Palette ───────────────────────────────────────────────────────────────────

var (
	green   = lipgloss.Color("#00FF9C")
	cyan    = lipgloss.Color("#00FFFF")
	magenta = lipgloss.Color("#FF00AA")
	yellow  = lipgloss.Color("#FFD700")
	red     = lipgloss.Color("#FF4444")
	dim     = lipgloss.Color("#555555")
	text    = lipgloss.Color("#DDDDDD")
	black   = lipgloss.Color("#0D1117")
)

// ── Styles ────────────────────────────────────────────────────────────────────

var (
	activeTab = lipgloss.NewStyle().
			Bold(true).
			Foreground(black).
			Background(cyan).
			Padding(0, 2)

	inactiveTab = lipgloss.NewStyle().
			Foreground(dim).
			Padding(0, 2)

	tabBar = lipgloss.NewStyle().
		BorderBottom(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(dim)

	sectionTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(cyan).
			BorderBottom(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(green).
			MarginBottom(1)

	company = lipgloss.NewStyle().Bold(true).Foreground(yellow)
	role    = lipgloss.NewStyle().Bold(true).Foreground(green)
	date    = lipgloss.NewStyle().Foreground(dim).Italic(true)
	bullet  = lipgloss.NewStyle().Foreground(cyan)
	body    = lipgloss.NewStyle().Foreground(text)
	project = lipgloss.NewStyle().Bold(true).Foreground(magenta)
	tech    = lipgloss.NewStyle().Foreground(yellow)
	link    = lipgloss.NewStyle().Foreground(cyan).Underline(true)
	cat     = lipgloss.NewStyle().Bold(true).Foreground(yellow)

	footer = lipgloss.NewStyle().
		Foreground(dim).
		BorderTop(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(dim).
		Padding(0, 1)

	pill = lipgloss.NewStyle().
		Foreground(black).
		Background(cyan).
		Padding(0, 1).
		MarginRight(1)
)

// ── ASCII header ──────────────────────────────────────────────────────────────

const hbArt = ` ██╗  ██╗██████╗
 ██║  ██║██╔══██╗
 ███████║██████╔╝
 ██╔══██║██╔══██╗
 ██║  ██║██████╔╝
 ╚═╝  ╚═╝╚═════╝ `

// ── Model ─────────────────────────────────────────────────────────────────────

type model struct {
	tab    int
	width  int
	height int

	// Snake game
	snake   []point
	dir     direction
	nextDir direction
	food    point
	score   int
	best    int
	dead    bool
	started bool
	gen     int // incremented on every new game to invalidate stale ticks
}

func (m model) Init() tea.Cmd { return nil }

// moveNow advances the snake immediately (on key press) and resets the tick
// timer by bumping the generation. Holding an arrow key naturally speeds up
// the snake because each press = one instant move + fresh 120ms timer.
func (m model) moveNow() (model, tea.Cmd) {
	m.gen++
	m = m.advanceSnake()
	if m.dead {
		return m, nil
	}
	return m, tickCmd(m.gen)
}

// resumeSnake restarts the tick after returning to the snake tab.
func (m model) resumeSnake() (model, tea.Cmd) {
	if m.started && !m.dead {
		m.gen++
		return m, tickCmd(m.gen)
	}
	return m, nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tickMsg:
		// Discard ticks from a previous game or a previous tab session.
		if msg.gen != m.gen || m.tab != 5 || !m.started || m.dead {
			return m, nil
		}
		m = m.advanceSnake()
		return m, tickCmd(m.gen)

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "Q", "ctrl+c":
			return m, tea.Quit

		// ── Snake controls ────────────────────────────────────────────────────
		case "up", "k":
			if m.tab == 5 && m.started && !m.dead && m.dir != dirDown {
				m.nextDir = dirUp
				return m.moveNow()
			}
		case "down", "j":
			if m.tab == 5 && m.started && !m.dead && m.dir != dirUp {
				m.nextDir = dirDown
				return m.moveNow()
			}
		case "left":
			if m.tab == 5 {
				if m.started && !m.dead && m.dir != dirRight {
					m.nextDir = dirLeft
					return m.moveNow()
				}
			} else if m.tab > 0 {
				m.tab--
			}
		case "right":
			if m.tab == 5 {
				if m.started && !m.dead && m.dir != dirLeft {
					m.nextDir = dirRight
					return m.moveNow()
				}
			} else if m.tab < 5 {
				m.tab++
				if m.tab == 5 {
					return m.resumeSnake()
				}
			}
		case "h":
			if m.tab != 5 && m.tab > 0 {
				m.tab--
			}
		case "l":
			if m.tab != 5 && m.tab < 5 {
				m.tab++
				if m.tab == 5 {
					return m.resumeSnake()
				}
			}

		// ── Restart ───────────────────────────────────────────────────────────
		case "r", "R":
			if m.tab == 5 {
				m = m.initSnake()
				return m, tickCmd(m.gen)
			}
		case " ", "enter":
			if m.tab == 5 && (!m.started || m.dead) {
				m = m.initSnake()
				return m, tickCmd(m.gen)
			}

		// ── Number shortcuts ──────────────────────────────────────────────────
		case "1":
			m.tab = 0
		case "2":
			m.tab = 1
		case "3":
			m.tab = 2
		case "4":
			m.tab = 3
		case "5":
			m.tab = 4
		case "6":
			m.tab = 5
			if !m.started {
				m = m.initSnake()
				return m, tickCmd(m.gen)
			}
			return m.resumeSnake()
		}
	}
	return m, nil
}

// ── Snake logic ───────────────────────────────────────────────────────────────

func (m model) boardSize() (int, int) {
	bw := m.width - 8
	if bw > 58 {
		bw = 58
	}
	if bw < 20 {
		bw = 20
	}
	bh := m.height - 20
	if bh < 8 {
		bh = 8
	}
	return bw, bh
}

func (m model) initSnake() model {
	m.gen++ // invalidate any in-flight tick from the previous game
	bw, bh := m.boardSize()
	cx, cy := bw/2, bh/2
	m.snake = []point{{cx, cy}, {cx - 1, cy}, {cx - 2, cy}}
	m.dir = dirRight
	m.nextDir = dirRight
	m.score = 0
	m.dead = false
	m.started = true
	m.food = m.spawnFood()
	return m
}

func (m model) spawnFood() point {
	bw, bh := m.boardSize()
	for {
		p := point{rand.Intn(bw), rand.Intn(bh)}
		hit := false
		for _, s := range m.snake {
			if s == p {
				hit = true
				break
			}
		}
		if !hit {
			return p
		}
	}
}

func (m model) advanceSnake() model {
	m.dir = m.nextDir
	bw, bh := m.boardSize()
	head := m.snake[0]

	var next point
	switch m.dir {
	case dirRight:
		next = point{head.x + 1, head.y}
	case dirLeft:
		next = point{head.x - 1, head.y}
	case dirDown:
		next = point{head.x, head.y + 1}
	case dirUp:
		next = point{head.x, head.y - 1}
	}

	// Wall collision
	if next.x < 0 || next.x >= bw || next.y < 0 || next.y >= bh {
		m.dead = true
		if m.score > m.best {
			m.best = m.score
		}
		return m
	}

	// Self collision
	for _, s := range m.snake {
		if s == next {
			m.dead = true
			if m.score > m.best {
				m.best = m.score
			}
			return m
		}
	}

	m.snake = append([]point{next}, m.snake...)

	if next == m.food {
		m.score++
		m.food = m.spawnFood()
	} else {
		m.snake = m.snake[:len(m.snake)-1]
	}

	return m
}

// ── View helpers ──────────────────────────────────────────────────────────────

// fillLines pads every line to exactly `width` visible characters so that
// switching tabs fully overwrites ghost content from wider previous tabs.
func fillLines(s string, width int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		vis := lipgloss.Width(line)
		if vis < width {
			lines[i] = line + strings.Repeat(" ", width-vis)
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) View() string {
	if m.width == 0 {
		return "Loading…"
	}
	w := m.width

	headerStr := m.header()
	tabsStr := tabBar.Width(w).Render(m.tabs())
	contentStr := m.content()

	hint := "  <- ->  h l  navigate    1-6  jump tab    q  quit"
	if m.tab == 5 {
		hint = "  arrows  move    r  restart    1-5  other tabs    q  quit"
	}
	footerStr := footer.Width(w).Render(hint)

	// Pad content vertically so shorter tabs erase ghost lines from taller ones.
	chromeLines := strings.Count(headerStr, "\n") + 1 +
		1 +
		strings.Count(tabsStr, "\n") + 1 +
		2 +
		1 +
		strings.Count(footerStr, "\n") + 1
	contentLines := strings.Count(contentStr, "\n") + 1
	if pad := m.height - chromeLines - contentLines; pad > 0 {
		contentStr += strings.Repeat("\n", pad)
	}

	full := headerStr + "\n" +
		tabsStr + "\n\n" +
		contentStr + "\n" +
		footerStr

	// Pad every line horizontally so ghost columns from wider tabs are erased.
	return fillLines(full, w)
}

// ── Header ────────────────────────────────────────────────────────────────────

func (m model) header() string {
	art := lipgloss.NewStyle().Foreground(green).Bold(true).Render(hbArt)

	nameBlock := strings.Join([]string{
		lipgloss.NewStyle().Foreground(green).Bold(true).Render("BOUCHIKHI"),
		lipgloss.NewStyle().Foreground(cyan).Render("Senior .NET Developer  -  IT Professional"),
		lipgloss.NewStyle().Foreground(dim).Render("Lyon, France"),
		"",
		lipgloss.NewStyle().Foreground(yellow).Render("[ C# - .NET Core - Azure - Go - TypeScript ]"),
	}, "\n")

	return lipgloss.JoinHorizontal(lipgloss.Center,
		art,
		lipgloss.NewStyle().PaddingLeft(3).Render(nameBlock),
	)
}

// ── Tab bar ───────────────────────────────────────────────────────────────────

func (m model) tabs() string {
	labels := []string{"About", "Experience", "Projects", "Skills", "Contact", "Snake"}
	var parts []string
	for i, l := range labels {
		label := fmt.Sprintf("%d:%s", i+1, l)
		if i == m.tab {
			parts = append(parts, activeTab.Render(label))
		} else {
			parts = append(parts, inactiveTab.Render(label))
		}
	}
	return strings.Join(parts, lipgloss.NewStyle().Foreground(dim).Render(" | "))
}

// ── Content router ────────────────────────────────────────────────────────────

func (m model) content() string {
	pad := lipgloss.NewStyle().PaddingLeft(2)
	switch m.tab {
	case 0:
		return pad.Render(m.aboutTab())
	case 1:
		return pad.Render(m.experienceTab())
	case 2:
		return pad.Render(m.projectsTab())
	case 3:
		return pad.Render(m.skillsTab())
	case 4:
		return pad.Render(m.contactTab())
	case 5:
		return pad.Render(m.snakeTab())
	}
	return ""
}

// ── About ─────────────────────────────────────────────────────────────────────

func (m model) aboutTab() string {
	var b strings.Builder

	b.WriteString(sectionTitle.Render("// ABOUT ME"))
	b.WriteString("\n\n")

	bio := body.Render(`Passionate IT professional and Senior .NET Developer based in Lyon, France.
I specialize in enterprise software, data migration, and system modernisation.

10+ years across diverse domains -- from industrial automation compilers for
nuclear power plants, to high-performance ETL pipelines, to assistive tech
for people with disabilities. I thrive at the intersection of complex systems
and clean, purposeful code.`)
	b.WriteString(bio)
	b.WriteString("\n\n")

	b.WriteString(sectionTitle.Render("// AT A GLANCE"))
	b.WriteString("\n\n")

	rows := [][2]string{
		{"Experience", "10+ years"},
		{"Current Role", "Senior .NET Developer @ GIANT Consulting"},
		{"Specialization", "Enterprise .NET - Data Migration - System Modernisation"},
		{"Location", "Lyon, France"},
		{"Open Source", "github.com/Esperadoce"},
	}
	for _, r := range rows {
		k := lipgloss.NewStyle().Foreground(cyan).Bold(true).Width(16).Render(r[0])
		v := body.Render(r[1])
		b.WriteString(fmt.Sprintf("  %s  %s  %s\n",
			k,
			lipgloss.NewStyle().Foreground(dim).Render("|"),
			v,
		))
	}

	return b.String()
}

// ── Experience ────────────────────────────────────────────────────────────────

func (m model) experienceTab() string {
	var b strings.Builder

	b.WriteString(sectionTitle.Render("// EXPERIENCE"))
	b.WriteString("\n\n")

	type job struct {
		co      string
		title   string
		period  string
		loc     string
		bullets []string
	}

	jobs := []job{
		{
			co:     "GIANT Consulting",
			title:  "Senior .NET Developer",
			period: "2020 - Present",
			loc:    "Lyon, France",
			bullets: []string{
				"Architect and deliver enterprise-scale .NET software solutions",
				"ETL pipelines migrating 1M+ records in under 15 seconds",
				"Azure integrations with OpenID Connect auth flows",
				"Led data migration and system modernisation projects",
			},
		},
		{
			co:     "EDF via Siemens",
			title:  "Compiler Engineer",
			period: "2018 - 2020",
			loc:    "Lyon, France",
			bullets: []string{
				"Built an automata compiler for EDF nuclear power plant systems",
				"Mission-critical industrial automation software in C#",
				"Ensured high reliability in safety-critical environments",
			},
		},
		{
			co:     "Freelance",
			title:  "Full Stack Developer",
			period: "2015 - 2018",
			loc:    "Remote",
			bullets: []string{
				"Full-stack web apps with Node.js and Vue.js",
				"HubSpot CRM integrations and customisations",
				"REST APIs and front-ends delivered end-to-end",
			},
		},
	}

	for _, j := range jobs {
		b.WriteString(company.Render(">> "+j.co) + "  " + date.Render(j.period) + "\n")
		b.WriteString("   " + role.Render(j.title) + "  " + date.Render(j.loc) + "\n")
		for _, bl := range j.bullets {
			b.WriteString(bullet.Render("     - ") + body.Render(bl) + "\n")
		}
		b.WriteString("\n")
	}

	return b.String()
}

// ── Projects ──────────────────────────────────────────────────────────────────

func (m model) projectsTab() string {
	var b strings.Builder

	b.WriteString(sectionTitle.Render("// PROJECTS"))
	b.WriteString("\n\n")

	type proj struct {
		name  string
		stack string
		desc  string
	}

	projects := []proj{
		{
			name:  "ETL Data Migration Engine",
			stack: ".NET Core - SQL Server",
			desc:  "High-performance ETL pipeline migrating 1M+ records in under 15 seconds.\nZero data loss, built for enterprise data warehouse modernisation.",
		},
		{
			name:  "OpenID Connect Auth Platform",
			stack: "C# - Azure - OAuth 2.0",
			desc:  "Secure authentication platform for enterprise applications.\nFull OAuth 2.0 / OIDC flows with Azure AD integration.",
		},
		{
			name:  "Siemens Automata Compiler",
			stack: "C# - Industrial Automation",
			desc:  "Custom compiler translating automata state machines into executable code\nfor EDF nuclear power plant control systems. Mission-critical.",
		},
		{
			name:  "RedSilence",
			stack: "C# - Eye Tracking - Assistive Tech",
			desc:  "Assistive technology enabling communication for people with motor and\nspeech disabilities via eye-tracking hardware.",
		},
	}

	for _, p := range projects {
		b.WriteString(project.Render("# "+p.name) + "\n")
		b.WriteString("  " + tech.Render("["+p.stack+"]") + "\n")
		for _, line := range strings.Split(p.desc, "\n") {
			b.WriteString("  " + body.Render(line) + "\n")
		}
		b.WriteString("\n")
	}

	return b.String()
}

// ── Skills ────────────────────────────────────────────────────────────────────

func (m model) skillsTab() string {
	var b strings.Builder

	b.WriteString(sectionTitle.Render("// SKILLS"))
	b.WriteString("\n\n")

	type section struct {
		title  string
		skills []string
	}

	sections := []section{
		{"Languages", []string{"C#", "TypeScript", "JavaScript", "SQL", "Go"}},
		{"Frameworks", []string{".NET Core", "ASP.NET", "Node.js", "Express.js", "Vue.js"}},
		{"Cloud & DevOps", []string{"Azure", "Azure DevOps", "Docker", "CI/CD", "OpenID Connect"}},
		{"Databases & Tools", []string{"SQL Server", "ETL Pipelines", "Git", "REST APIs", "OAuth 2.0"}},
		{"Domains", []string{"Enterprise Software", "Data Migration", "Industrial Automation", "Assistive Tech"}},
	}

	for _, s := range sections {
		b.WriteString(cat.Render("  "+s.title) + "\n  ")
		for _, sk := range s.skills {
			b.WriteString(pill.Render(sk) + " ")
		}
		b.WriteString("\n\n")
	}

	return b.String()
}

// ── Contact ───────────────────────────────────────────────────────────────────

func (m model) contactTab() string {
	var b strings.Builder

	b.WriteString(sectionTitle.Render("// CONTACT"))
	b.WriteString("\n\n")
	b.WriteString(body.Render("Open to exciting opportunities and collaborations.") + "\n\n")

	contacts := []struct{ label, value string }{
		{"GitHub", "github.com/Esperadoce"},
		{"LinkedIn", "linkedin.com/in/hicham-bouchikhi"},
		{"Location", "Lyon, France"},
	}

	for _, c := range contacts {
		lbl := lipgloss.NewStyle().Foreground(cyan).Bold(true).Width(12).Render(c.label)
		val := link.Render(c.value)
		b.WriteString(fmt.Sprintf("  *  %s  %s\n\n", lbl, val))
	}

	b.WriteString("\n")
	quote := lipgloss.NewStyle().
		Foreground(dim).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(cyan).
		Padding(1, 3).
		Render(`"The best code is the code that solves real problems
 for real people."
                           -- Hicham Bouchikhi`)
	b.WriteString(quote)

	return b.String()
}

// ── Snake ─────────────────────────────────────────────────────────────────────

var (
	snakeHead = lipgloss.NewStyle().Foreground(green).Bold(true)
	snakeBody = lipgloss.NewStyle().Foreground(green)
	snakeFood = lipgloss.NewStyle().Foreground(yellow).Bold(true)
	snakeWall = lipgloss.NewStyle().Foreground(cyan)
	snakeDead = lipgloss.NewStyle().Foreground(red).Bold(true)
	snakeInfo = lipgloss.NewStyle().Foreground(cyan).Bold(true)
)

func (m model) snakeTab() string {
	var b strings.Builder

	b.WriteString(sectionTitle.Render("// SNAKE"))
	b.WriteString("\n")

	if !m.started {
		b.WriteString("\n")
		b.WriteString(body.Render("  Use arrow keys to move. Eat food (*) to grow.\n\n"))
		b.WriteString(lipgloss.NewStyle().Foreground(green).Bold(true).Render("  Press Enter or Space to start"))
		return b.String()
	}

	bw, bh := m.boardSize()

	// Build cell grid
	type cell int
	const (
		cellEmpty cell = iota
		cellHead
		cellBody
		cellFood
	)

	grid := make([][]cell, bh)
	for y := range grid {
		grid[y] = make([]cell, bw)
	}

	grid[m.food.y][m.food.x] = cellFood

	for _, s := range m.snake[1:] {
		if s.x >= 0 && s.x < bw && s.y >= 0 && s.y < bh {
			grid[s.y][s.x] = cellBody
		}
	}
	h := m.snake[0]
	if h.x >= 0 && h.x < bw && h.y >= 0 && h.y < bh {
		grid[h.y][h.x] = cellHead
	}

	// Score line
	scoreStr := snakeInfo.Render(fmt.Sprintf("Score: %d", m.score))
	bestStr := lipgloss.NewStyle().Foreground(dim).Render(fmt.Sprintf("  Best: %d", m.best))
	b.WriteString(scoreStr + bestStr + "\n")

	// Top border
	b.WriteString(snakeWall.Render("+"+strings.Repeat("-", bw)+"+") + "\n")

	for y := 0; y < bh; y++ {
		b.WriteString(snakeWall.Render("|"))
		for x := 0; x < bw; x++ {
			switch grid[y][x] {
			case cellHead:
				b.WriteString(snakeHead.Render("@"))
			case cellBody:
				b.WriteString(snakeBody.Render("o"))
			case cellFood:
				b.WriteString(snakeFood.Render("*"))
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString(snakeWall.Render("|") + "\n")
	}

	// Bottom border
	b.WriteString(snakeWall.Render("+"+strings.Repeat("-", bw)+"+") + "\n")

	// Always emit exactly 2 status lines so the zone has a fixed height.
	// Without this, switching between dead/alive states leaves ghost lines.
	b.WriteString("\n")
	if m.dead {
		b.WriteString(snakeDead.Render("  GAME OVER!") +
			body.Render("  Press r or Enter to play again"))
	} else {
		b.WriteString("  ") // blank — same height as the game-over line
	}

	return b.String()
}

// ── SSH server ────────────────────────────────────────────────────────────────

func teaHandler(s ssh.Session) (tea.Model, []tea.ProgramOption) {
	pty, _, active := s.Pty()
	if !active {
		fmt.Fprintln(s, "No active terminal -- connect with a PTY (ssh -t).")
		return nil, nil
	}
	m := model{width: pty.Window.Width, height: pty.Window.Height}
	return m, []tea.ProgramOption{tea.WithAltScreen()}
}

func main() {
	keyPath := os.Getenv("SSH_HOST_KEY")
	if keyPath == "" {
		keyPath = "/data/id_ed25519"
	}

	s, err := wish.NewServer(
		wish.WithAddress(net.JoinHostPort(host, port)),
		wish.WithHostKeyPath(keyPath),
		wish.WithPublicKeyAuth(func(_ ssh.Context, _ ssh.PublicKey) bool { return true }),
		wish.WithPasswordAuth(func(_ ssh.Context, _ string) bool { return true }),
		wish.WithMiddleware(
			bbtea.Middleware(teaHandler),
			logging.Middleware(),
		),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		os.Exit(1)
	}

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	fmt.Printf("SSH CV running on port %s -- ssh localhost -p %s\n", port, port)
	go func() {
		if err := s.ListenAndServe(); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			fmt.Fprintf(os.Stderr, "serve error: %v\n", err)
			os.Exit(1)
		}
	}()

	<-done
	fmt.Println("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := s.Shutdown(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "shutdown error: %v\n", err)
	}
}
