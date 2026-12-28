package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FelipeSrutkoske/PortHavn/internal/config"
	"github.com/FelipeSrutkoske/PortHavn/internal/model"
	"github.com/FelipeSrutkoske/PortHavn/internal/ports"
)

type viewMode int

const (
	modeNormal viewMode = iota
	modeSearch
	modeConfirmKill
	modeInspectModal
	modeFreePorts
	modeDiff
	modeHelp
)

type toastLevel int

const (
	toastInfo toastLevel = iota
	toastSuccess
	toastWarning
	toastError
)

type tabItem struct {
	cat   model.Category
	label string
}

var defaultTabs = []tabItem{
	{model.CatAll, "Todos"},
	{model.CatDev, "Dev"},
	{model.CatDocker, "Docker"},
	{model.CatInfra, "Infra"},
	{model.CatPinned, "Fixadas"},
	{model.CatTCP, "TCP"},
	{model.CatUDP, "UDP"},
	{model.CatSystem, "Sistema"},
}

// Options configures the TUI session.
type Options struct {
	InitialQuery string
	InitialTab   model.Category
	RefreshEvery time.Duration
	Scanner      ports.Scanner
	ConfigPath   string
	BaselinePath string
}

type scanMsg struct {
	seq      uint64
	snapshot model.Snapshot
	err      error
}

type tickMsg time.Time

type killDoneMsg struct {
	result model.KillResult
}

type clearToastMsg struct {
	id int
}

type freePortsMsg struct {
	start int
	ports []int
}

// Model is the Bubble Tea state for PortHavn.
type Model struct {
	theme    theme
	scanner  ports.Scanner
	cfg      config.Config
	cfgPath  string
	interval time.Duration

	width  int
	height int

	snapshot model.Snapshot
	all      []model.PortEntry
	visible  []model.PortEntry
	prevKeys map[string]bool
	firstRun bool
	lastErr  string

	activeTab  int
	query      string
	sortMode   model.SortMode
	sortDesc   bool
	hideSystem bool
	cursor     int
	offset     int
	paused     bool
	loading    bool

	mode         viewMode
	killTarget   model.PortEntry
	killOwners   []model.PortEntry
	killOwnerIdx int
	killForce    bool
	killTree     bool
	killTreeInfo ports.TreeResult
	killDocker   bool

	inspectScroll int
	helpScroll    int
	diffScroll    int

	freeStart   int
	freeList    []int
	freeLoading bool
	freeCursor  int

	diffBaseline    *ports.Baseline
	diffResult      *ports.BaselineDiff
	diffErr         string
	diffPath        string
	diffProject     string
	diffProjectPath string

	toast      string
	toastLevel toastLevel
	toastID    int

	scanning bool
	scanSeq  uint64
}

// New creates a new PortHavn TUI model.
func New(opts Options) Model {
	if opts.Scanner == nil {
		opts.Scanner = ports.NewSystemScanner()
	}
	if opts.RefreshEvery <= 0 {
		opts.RefreshEvery = 2 * time.Second
	}
	cfgPath := strings.TrimSpace(opts.ConfigPath)
	if cfgPath == "" {
		cfgPath = config.Path()
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	absCwd, err := filepath.Abs(cwd)
	if err != nil {
		absCwd = cwd
	}
	diffPath := strings.TrimSpace(opts.BaselinePath)
	if diffPath == "" {
		diffPath = ports.BaselinePath(absCwd)
	}
	activeTab := 0
	for i, t := range defaultTabs {
		if t.cat == opts.InitialTab {
			activeTab = i
			break
		}
	}
	return Model{
		theme:           newTheme(),
		scanner:         opts.Scanner,
		cfg:             config.LoadFrom(cfgPath),
		cfgPath:         cfgPath,
		interval:        opts.RefreshEvery,
		prevKeys:        make(map[string]bool),
		firstRun:        true,
		activeTab:       activeTab,
		query:           opts.InitialQuery,
		loading:         true,
		scanning:        true,
		scanSeq:         1,
		freeStart:       3000,
		diffPath:        diffPath,
		diffProject:     filepath.Base(absCwd),
		diffProjectPath: absCwd,
	}
}

// Run starts the interactive PortHavn TUI program.
func Run(opts Options) error {
	m := New(opts)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.doScanCmd(m.scanSeq), m.tickCmd())
}

func (m *Model) startScan() tea.Cmd {
	m.scanSeq++
	m.scanning = true
	return m.doScanCmd(m.scanSeq)
}

func (m Model) doScanCmd(seq uint64) tea.Cmd {
	scanner := m.scanner
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		snap, err := scanner.Scan(ctx)
		return scanMsg{seq: seq, snapshot: snap, err: err}
	}
}

func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(m.interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m *Model) setToast(msg string, level toastLevel) tea.Cmd {
	m.toast = msg
	m.toastLevel = level
	m.toastID++
	id := m.toastID
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg {
		return clearToastMsg{id: id}
	})
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.clampScroll()
		return m, nil

	case tickMsg:
		var cmds []tea.Cmd
		cmds = append(cmds, m.tickCmd())
		if !m.paused && !m.scanning && m.mode != modeConfirmKill {
			cmds = append(cmds, m.startScan())
		}
		return m, tea.Batch(cmds...)

	case scanMsg:
		if msg.seq < m.scanSeq {
			return m, nil
		}
		m.scanning = false
		m.loading = false
		if msg.err != nil {
			m.lastErr = msg.err.Error()
			return m, nil
		}
		m.lastErr = ""
		m.applySnapshot(msg.snapshot)
		return m, nil

	case killDoneMsg:
		lvl := toastSuccess
		if msg.result.Changed {
			lvl = toastWarning
		} else if !msg.result.Released {
			lvl = toastWarning
		}
		return m, tea.Batch(m.setToast(msg.result.Message, lvl), m.startScan())

	case freePortsMsg:
		m.freeLoading = false
		m.freeStart = msg.start
		m.freeList = msg.ports
		m.freeCursor = 0
		return m, nil

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toast = ""
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) applySnapshot(snap model.Snapshot) {
	m.snapshot = snap
	entries := make([]model.PortEntry, len(snap.Entries))
	copy(entries, snap.Entries)

	newKeys := make(map[string]bool, len(entries))
	for i := range entries {
		k := entries[i].Key()
		newKeys[k] = true
		if !m.firstRun && !m.prevKeys[k] {
			entries[i].IsNew = true
		}
	}
	m.prevKeys = newKeys
	m.firstRun = false

	ports.ApplyPinned(entries, m.cfg.PinnedSet())
	m.all = entries
	m.recomputeVisible()
	if m.mode == modeDiff && m.diffBaseline != nil {
		d := ports.DiffBaseline(*m.diffBaseline, m.all, time.Now())
		m.diffResult = &d
	}
}

func (m *Model) recomputeVisible() {
	selectedKey := ""
	if e, ok := m.selectedEntry(); ok {
		selectedKey = e.Key()
	}

	cat := defaultTabs[m.activeTab].cat
	filtered := ports.FilterEntries(m.all, cat, m.query)
	if m.hideSystem && (cat == model.CatAll || cat == model.CatTCP || cat == model.CatUDP) {
		onlyUser := make([]model.PortEntry, 0, len(filtered))
		for _, e := range filtered {
			if !e.Process.Unknown {
				onlyUser = append(onlyUser, e)
			}
		}
		filtered = onlyUser
	}
	ports.SortEntries(filtered, m.sortMode, m.sortDesc)
	m.visible = filtered

	if selectedKey != "" {
		for i, e := range m.visible {
			if e.Key() == selectedKey {
				m.cursor = i
				m.clampScroll()
				return
			}
		}
		m.cursor = 0
		m.offset = 0
		m.clampScroll()
		return
	}
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.clampScroll()
}

func (m Model) selectedEntry() (model.PortEntry, bool) {
	if len(m.visible) == 0 || m.cursor < 0 || m.cursor >= len(m.visible) {
		return model.PortEntry{}, false
	}
	return m.visible[m.cursor], true
}

func (m Model) tableHeight() int {
	// header (2) + tabs (1) + optional search (1) + optional pinned (1) + panel borders (2) + table header (1) + status (1) + footer (1)
	overhead := 8
	if m.mode == modeSearch || m.query != "" {
		overhead++
	}
	if len(m.freePinnedPorts()) > 0 {
		overhead++
	}
	h := m.height - overhead
	if h < 3 {
		h = 3
	}
	return h
}

func (m *Model) clampScroll() {
	th := m.tableHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+th {
		m.offset = m.cursor - th + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
	maxOff := len(m.visible) - th
	if maxOff < 0 {
		maxOff = 0
	}
	if m.offset > maxOff {
		m.offset = maxOff
	}
}

func (m Model) freePinnedPorts() []int {
	if len(m.cfg.PinnedPorts) == 0 {
		return nil
	}
	occupied := make(map[int]bool, len(m.all))
	for _, e := range m.all {
		occupied[e.Port] = true
	}
	var free []int
	for _, p := range m.cfg.PinnedPorts {
		if !occupied[p] {
			free = append(free, p)
		}
	}
	sort.Ints(free)
	return free
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.mode {
	case modeSearch:
		return m.handleSearchKey(msg)
	case modeConfirmKill:
		return m.handleConfirmKillKey(msg)
	case modeInspectModal:
		step := maxInt(m.height-10, 3)
		switch msg.String() {
		case "esc", "enter", "q", "i":
			m.mode = modeNormal
		case "j", "down":
			m.inspectScroll++
		case "k", "up":
			if m.inspectScroll > 0 {
				m.inspectScroll--
			}
		case "pgdown":
			m.inspectScroll += step
		case "pgup":
			m.inspectScroll = maxInt(0, m.inspectScroll-step)
		case "g", "home":
			m.inspectScroll = 0
		case "x", "delete":
			if e, ok := m.selectedEntry(); ok {
				m.openKillModal(e, false)
			}
		case "X", "K":
			if e, ok := m.selectedEntry(); ok {
				m.openKillModal(e, true)
			}
		case "c":
			return m.copySelected("url")
		case "C":
			return m.copySelected("cmd")
		case "Y":
			return m.copySelected("pid")
		}
		return m, nil
	case modeFreePorts:
		switch msg.String() {
		case "esc", "q", "n":
			m.mode = modeNormal
		case "j", "down":
			if m.freeCursor < len(m.freeList)-1 {
				m.freeCursor++
			}
		case "k", "up":
			if m.freeCursor > 0 {
				m.freeCursor--
			}
		case "c", "enter":
			if len(m.freeList) > 0 && m.freeCursor >= 0 && m.freeCursor < len(m.freeList) {
				s := strconv.Itoa(m.freeList[m.freeCursor])
				copyToClipboard(s)
				m.mode = modeNormal
				return m, m.setToast(fmt.Sprintf("porta livre %s copiada", s), toastSuccess)
			}
		case "f":
			if len(m.freeList) > 0 && m.freeCursor >= 0 && m.freeCursor < len(m.freeList) {
				port := m.freeList[m.freeCursor]
				pinned := m.cfg.TogglePinned(port)
				if err := config.SaveTo(m.cfgPath, m.cfg); err != nil {
					return m, m.setToast(fmt.Sprintf("erro ao salvar config: %v", err), toastError)
				}
				ports.ApplyPinned(m.all, m.cfg.PinnedSet())
				m.recomputeVisible()
				if pinned {
					return m, m.setToast(fmt.Sprintf("porta %d fixada", port), toastSuccess)
				}
				return m, m.setToast(fmt.Sprintf("porta %d removida das fixadas", port), toastInfo)
			}
		case "r":
			m.freeLoading = true
			return m, m.findFreePortsCmd(m.freeStart)
		case "+":
			m.freeLoading = true
			return m, m.findFreePortsCmd(minInt(m.freeStart+100, 65535))
		case "-":
			next := m.freeStart - 100
			if next < 1024 {
				next = 1024
			}
			m.freeLoading = true
			return m, m.findFreePortsCmd(next)
		case "]":
			m.freeLoading = true
			return m, m.findFreePortsCmd(minInt(m.freeStart+1000, 65535))
		case "[":
			next := m.freeStart - 1000
			if next < 1024 {
				next = 1024
			}
			m.freeLoading = true
			return m, m.findFreePortsCmd(next)
		}
		return m, nil
	case modeDiff:
		switch msg.String() {
		case "esc", "q", "b":
			m.mode = modeNormal
		case "j", "down":
			m.diffScroll++
		case "k", "up":
			if m.diffScroll > 0 {
				m.diffScroll--
			}
		case "g", "home":
			m.diffScroll = 0
		case "s":
			base := ports.BuildBaseline(m.diffProject, m.diffProjectPath, m.all, time.Now())
			if err := ports.SaveBaselineTo(m.diffPath, base); err != nil {
				return m, m.setToast(fmt.Sprintf("erro ao salvar referência: %v", err), toastError)
			}
			m.diffBaseline = &base
			d := ports.DiffBaseline(base, m.all, time.Now())
			m.diffResult = &d
			m.diffErr = ""
			m.diffScroll = 0
			return m, m.setToast(fmt.Sprintf("referência salva (%d porta(s))", len(base.Entries)), toastSuccess)
		case "d":
			if m.diffBaseline == nil {
				return m, m.setToast("nenhuma referência salva para remover", toastInfo)
			}
			if err := ports.DeleteBaseline(m.diffPath); err != nil {
				return m, m.setToast(fmt.Sprintf("erro ao remover referência: %v", err), toastError)
			}
			m.diffBaseline = nil
			m.diffResult = nil
			m.diffErr = ""
			m.diffScroll = 0
			return m, m.setToast("referência removida", toastInfo)
		}
		return m, nil
	case modeHelp:
		step := maxInt(m.height-10, 3)
		switch msg.String() {
		case "esc", "q", "?", "enter":
			m.mode = modeNormal
		case "j", "down":
			m.helpScroll++
		case "k", "up":
			if m.helpScroll > 0 {
				m.helpScroll--
			}
		case "pgdown":
			m.helpScroll += step
		case "pgup":
			m.helpScroll = maxInt(0, m.helpScroll-step)
		case "g", "home":
			m.helpScroll = 0
		}
		return m, nil
	}

	// Normal mode keys
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "j", "down":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.clampScroll()
		}
	case "k":
		// If uppercase K is pressed, it's handled below; lowercase k is Vim up? Wait: users expect k = kill or up.
		// We use up/down + j/k for navigation, and x/d/X/K for kill — let's support BOTH intuitively:
		// Wait: in CLI port tools, `k` as kill or `x` as kill is very common. Let's check footer clarity!
		// Using arrows + j/k for navigation and x (SIGTERM), X/K (SIGKILL) is standard Vim-like Bubble Tea ergonomics.
		if m.cursor > 0 {
			m.cursor--
			m.clampScroll()
		}
	case "up":
		if m.cursor > 0 {
			m.cursor--
			m.clampScroll()
		}
	case "g", "home":
		m.cursor = 0
		m.clampScroll()
	case "G", "end":
		if len(m.visible) > 0 {
			m.cursor = len(m.visible) - 1
			m.clampScroll()
		}
	case "pgdown":
		m.cursor += m.tableHeight()
		if m.cursor >= len(m.visible) {
			m.cursor = len(m.visible) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
	case "pgup":
		m.cursor -= m.tableHeight()
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
	case "ctrl+d":
		step := maxInt(m.tableHeight()/2, 1)
		m.cursor += step
		if m.cursor >= len(m.visible) {
			m.cursor = len(m.visible) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
	case "ctrl+u":
		step := maxInt(m.tableHeight()/2, 1)
		m.cursor -= step
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
	case "tab", "l", "right":
		m.activeTab = (m.activeTab + 1) % len(defaultTabs)
		m.recomputeVisible()
	case "shift+tab", "h", "left":
		m.activeTab = (m.activeTab - 1 + len(defaultTabs)) % len(defaultTabs)
		m.recomputeVisible()
	case "1", "2", "3", "4", "5", "6", "7", "8":
		idx := int(msg.String()[0] - '1')
		if idx >= 0 && idx < len(defaultTabs) {
			m.activeTab = idx
			m.recomputeVisible()
		}
	case "u":
		if defaultTabs[m.activeTab].cat == model.CatSystem {
			return m, m.setToast("aba Sistema sempre exibe portas do sistema", toastInfo)
		}
		m.hideSystem = !m.hideSystem
		m.recomputeVisible()
		if m.hideSystem {
			return m, m.setToast("ocultando portas protegidas sem PID", toastInfo)
		}
		return m, m.setToast("exibindo todas as portas", toastInfo)
	case "/":
		m.mode = modeSearch
	case "esc":
		if m.query != "" {
			m.query = ""
			m.recomputeVisible()
		}
	case "s":
		m.sortMode = m.sortMode.Next()
		m.recomputeVisible()
		return m, m.setToast(fmt.Sprintf("ordenado por %s", m.sortMode.Label()), toastInfo)
	case "S":
		m.sortDesc = !m.sortDesc
		m.recomputeVisible()
	case "p", " ":
		m.paused = !m.paused
		if m.paused {
			return m, m.setToast("atualização automática pausada", toastInfo)
		}
		return m, tea.Batch(m.setToast("atualização automática retomada", toastSuccess), m.startScan())
	case "r":
		return m, tea.Batch(m.setToast("atualizando portas...", toastInfo), m.startScan())
	case "enter", "i":
		if _, ok := m.selectedEntry(); ok {
			m.inspectScroll = 0
			m.mode = modeInspectModal
		}
	case "b":
		m.openDiffModal()
	case "x", "delete":
		if e, ok := m.selectedEntry(); ok {
			m.openKillModal(e, false)
		}
	case "X", "K":
		if e, ok := m.selectedEntry(); ok {
			m.openKillModal(e, true)
		}
	case "f":
		if e, ok := m.selectedEntry(); ok {
			pinned := m.cfg.TogglePinned(e.Port)
			if err := config.SaveTo(m.cfgPath, m.cfg); err != nil {
				return m, m.setToast(fmt.Sprintf("erro ao salvar config: %v", err), toastError)
			}
			ports.ApplyPinned(m.all, m.cfg.PinnedSet())
			m.recomputeVisible()
			if pinned {
				return m, m.setToast(fmt.Sprintf("porta %d fixada", e.Port), toastSuccess)
			}
			return m, m.setToast(fmt.Sprintf("porta %d removida das fixadas", e.Port), toastInfo)
		}
	case "c", "y":
		return m.copySelected("url")
	case "C":
		return m.copySelected("cmd")
	case "Y":
		return m.copySelected("pid")
	case "n":
		start := 3000
		if qn, err := strconv.Atoi(strings.TrimSpace(m.query)); err == nil && qn > 0 && qn < 65500 {
			start = qn
		}
		m.freeStart = start
		m.freeList = nil
		m.freeCursor = 0
		m.freeLoading = true
		m.mode = modeFreePorts
		return m, m.findFreePortsCmd(start)
	case "?":
		m.helpScroll = 0
		m.mode = modeHelp
	}
	return m, nil
}

func (m *Model) openDiffModal() {
	m.diffScroll = 0
	m.diffErr = ""
	m.diffBaseline = nil
	m.diffResult = nil
	if _, err := os.Stat(m.diffPath); err == nil {
		base, loadErr := ports.LoadBaselineFrom(m.diffPath)
		if loadErr != nil {
			m.diffErr = loadErr.Error()
		} else {
			m.diffBaseline = &base
			d := ports.DiffBaseline(base, m.all, time.Now())
			m.diffResult = &d
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		m.diffErr = err.Error()
	}
	m.mode = modeDiff
}

func (m *Model) openKillModal(e model.PortEntry, force bool) {
	owners := make([]model.PortEntry, 0, 1+len(e.ExtraPIDs))
	primary := e
	primary.ExtraPIDs = nil
	owners = append(owners, primary)
	for _, extraPID := range e.ExtraPIDs {
		if extraPID <= 0 || extraPID == e.Process.PID {
			continue
		}
		extra := e
		extra.ExtraPIDs = nil
		extra.Process = model.ProcessInfo{
			PID: extraPID,
		}
		ports.EnrichFromProc(&extra.Process)
		if extra.Process.Name == "" {
			extra.Process.Name = e.Process.Name
		}
		ports.Classify(&extra)
		owners = append(owners, extra)
	}
	m.killOwners = owners
	m.killOwnerIdx = 0
	m.killTarget = owners[0]
	m.killForce = force
	m.killDocker = m.killTarget.Container != nil && !m.killTarget.ContainerAmbiguous
	m.killTree = len(m.killTarget.Process.Children) > 0 && !m.killDocker
	m.killTreeInfo = ports.TreeResult{}
	if m.killTree && m.killTarget.Process.PID > 0 {
		m.killTreeInfo = ports.InspectTree(m.killTarget.Process.PID)
	}
	m.mode = modeConfirmKill
}

func (m Model) currentKillPlan() ports.KillTargetPlan {
	return ports.BuildTargetPlan(m.killTarget, ports.KillOptions{
		Force:     m.killForce,
		Tree:      m.killTree && !m.killDocker,
		UseDocker: m.killDocker && m.killTarget.Container != nil && !m.killTarget.ContainerAmbiguous,
	}, func(int) ports.TreeResult {
		return m.killTreeInfo
	})
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.query = ""
		m.mode = modeNormal
		m.cursor = 0
		m.offset = 0
		m.recomputeVisible()
		return m, nil
	case tea.KeyEnter:
		m.mode = modeNormal
		return m, nil
	case tea.KeyCtrlU:
		if m.query != "" {
			m.query = ""
			m.cursor = 0
			m.offset = 0
			m.recomputeVisible()
		}
		return m, nil
	case tea.KeyCtrlW:
		if m.query != "" {
			runes := []rune(m.query)
			end := len(runes)
			for end > 0 && unicode.IsSpace(runes[end-1]) {
				end--
			}
			for end > 0 && !unicode.IsSpace(runes[end-1]) {
				end--
			}
			m.query = string(runes[:end])
			m.cursor = 0
			m.offset = 0
			m.recomputeVisible()
		}
		return m, nil
	case tea.KeyUp:
		if m.cursor > 0 {
			m.cursor--
			m.clampScroll()
		}
		return m, nil
	case tea.KeyDown:
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.clampScroll()
		}
		return m, nil
	case tea.KeyBackspace:
		if len(m.query) > 0 {
			runes := []rune(m.query)
			m.query = string(runes[:len(runes)-1])
			m.cursor = 0
			m.offset = 0
			m.recomputeVisible()
		}
		return m, nil
	case tea.KeyRunes:
		m.query += string(msg.Runes)
		m.cursor = 0
		m.offset = 0
		m.recomputeVisible()
		return m, nil
	case tea.KeySpace:
		m.query += " "
		m.cursor = 0
		m.offset = 0
		m.recomputeVisible()
		return m, nil
	}
	return m, nil
}

func (m Model) handleConfirmKillKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	plan := m.currentKillPlan()
	blocked := plan.Action == "blocked"
	switch msg.String() {
	case "esc", "n", "q":
		m.mode = modeNormal
		return m, nil
	case "tab", "o":
		if len(m.killOwners) > 1 {
			m.killOwnerIdx = (m.killOwnerIdx + 1) % len(m.killOwners)
			m.killTarget = m.killOwners[m.killOwnerIdx]
			m.killDocker = m.killTarget.Container != nil && !m.killTarget.ContainerAmbiguous
			m.killTreeInfo = ports.TreeResult{}
			if m.killTree && !m.killDocker && m.killTarget.Process.PID > 0 {
				m.killTreeInfo = ports.InspectTree(m.killTarget.Process.PID)
			}
		}
		return m, nil
	case "f":
		if blocked {
			return m, nil
		}
		m.killForce = !m.killForce
		return m, nil
	case "t":
		if blocked || m.killDocker {
			return m, nil
		}
		m.killTree = !m.killTree
		m.killTreeInfo = ports.TreeResult{}
		if m.killTree && m.killTarget.Process.PID > 0 {
			m.killTreeInfo = ports.InspectTree(m.killTarget.Process.PID)
		}
		return m, nil
	case "d":
		if blocked {
			return m, nil
		}
		if m.killTarget.Container != nil && !m.killTarget.ContainerAmbiguous {
			m.killDocker = !m.killDocker
		}
		return m, nil
	case "y", "enter":
		if blocked {
			m.mode = modeNormal
			reason := plan.BlockedReason
			if reason == "" {
				reason = fmt.Sprintf("ação bloqueada para a porta %d", plan.Port)
			}
			return m, m.setToast(reason, toastWarning)
		}
		target := plan.Entry
		opts := ports.KillOptions{
			Force:     m.killForce,
			Tree:      plan.Tree,
			UseDocker: plan.UseDocker,
			Scanner:   m.scanner,
		}
		m.mode = modeNormal
		toastCmd := m.setToast(fmt.Sprintf("encerrando porta %d...", target.Port), toastInfo)
		return m, tea.Batch(toastCmd, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			res := ports.KillEntry(ctx, target, opts)
			return killDoneMsg{result: res}
		})
	}
	return m, nil
}

func (m Model) copySelected(kind string) (tea.Model, tea.Cmd) {
	e, ok := m.selectedEntry()
	if !ok {
		return m, nil
	}
	var val, label string
	switch kind {
	case "pid":
		if e.Process.PID <= 0 {
			return m, m.setToast("PID indisponível para copiar", toastWarning)
		}
		val = strconv.Itoa(e.Process.PID)
		label = fmt.Sprintf("PID %s copiado", val)
	case "cmd":
		val = e.Process.Cmdline
		if val == "" {
			val = e.DisplayName()
		}
		label = "comando copiado"
	default:
		val = e.URL()
		label = fmt.Sprintf("%s copiado", val)
	}
	copyToClipboard(val)
	return m, m.setToast(label, toastSuccess)
}

func (m Model) findFreePortsCmd(start int) tea.Cmd {
	occupied := make(map[int]bool, len(m.all))
	for _, e := range m.all {
		occupied[e.Port] = true
	}
	return func() tea.Msg {
		found := ports.FindFreePorts(start, 65535, 5, occupied)
		return freePortsMsg{start: start, ports: found}
	}
}
