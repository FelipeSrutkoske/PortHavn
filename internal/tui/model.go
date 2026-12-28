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

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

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
	modeTheme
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
	short string
}

var defaultTabs = []tabItem{
	{model.CatAll, "Todas", "Todas"},
	{model.CatDev, "Dev", "Dev"},
	{model.CatDocker, "Docker", "Dock"},
	{model.CatPinned, "Fixadas", "Fix"},
	{model.CatInfra, "Infra", "Infra"},
	{model.CatTCP, "TCP", "TCP"},
	{model.CatUDP, "UDP", "UDP"},
	{model.CatSystem, "Sistema", "Sys"},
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
	cmd    string
}

type clearToastMsg struct {
	id int
}

type freePortsMsg struct {
	start int
	ports []int
}

// Model is the Bubble Tea v2 state for PortHavn.
type Model struct {
	styles   styles
	keys     keyMap
	themeIdx int
	prevID   string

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
	lastCmd  string

	activeTab  int
	query      string
	sortMode   model.SortMode
	sortDesc   bool
	hideSystem bool
	cursor     int
	offset     int
	paused     bool
	loading    bool

	searchInput       textinput.Model
	inspectorViewport viewport.Model
	inspectModalVP    viewport.Model
	diffViewport      viewport.Model
	helpViewport      viewport.Model
	spinner           spinner.Model

	mode         viewMode
	killTarget   model.PortEntry
	killOwners   []model.PortEntry
	killOwnerIdx int
	killForce    bool
	killTree     bool
	killTreeInfo ports.TreeResult
	killDocker   bool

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

	scanning         bool
	scanSeq          uint64
	lastListWheelAt  time.Time
	lastListWheelDir int
	quitting         bool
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

	cfg := config.LoadFrom(cfgPath)
	resolvedTheme := config.ResolveTheme(cfg.Theme)
	th := lookupTheme(resolvedTheme)

	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))

	si := textinput.New()
	si.CharLimit = 80
	si.SetWidth(30)
	si.Placeholder = "porta, PID, serviço ou dir..."
	si.SetValue(opts.InitialQuery)

	m := Model{
		styles:            stylesForTheme(th),
		keys:              defaultKeyMap(),
		themeIdx:          themeIndex(th.ID),
		prevID:            th.ID,
		scanner:           opts.Scanner,
		cfg:               cfg,
		cfgPath:           cfgPath,
		interval:          opts.RefreshEvery,
		prevKeys:          make(map[string]bool),
		firstRun:          true,
		activeTab:         activeTab,
		query:             opts.InitialQuery,
		loading:           true,
		scanning:          true,
		scanSeq:           1,
		freeStart:         3000,
		diffPath:          diffPath,
		diffProject:       filepath.Base(absCwd),
		diffProjectPath:   absCwd,
		lastCmd:           "ss -H -tulpn",
		searchInput:       si,
		inspectorViewport: viewport.New(),
		inspectModalVP:    viewport.New(),
		diffViewport:      viewport.New(),
		helpViewport:      viewport.New(),
		spinner:           sp,
	}
	return m
}

// Run starts the interactive PortHavn TUI program.
func Run(opts Options) error {
	m := New(opts)
	p := tea.NewProgram(m)
	_, err := p.Run()
	return err
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.doScanCmd(m.scanSeq), m.tickCmd())
}

func (m *Model) startScan() tea.Cmd {
	m.scanSeq++
	m.scanning = true
	return tea.Batch(m.spinner.Tick, m.doScanCmd(m.scanSeq))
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

func scanCommandForSource(source string) string {
	if source == "lsof" {
		return "lsof -nP -iTCP -sTCP:LISTEN -iUDP"
	}
	return "ss -H -tulpn"
}

func killPlanCommand(plan ports.KillTargetPlan) string {
	if plan.Action == "blocked" {
		return ""
	}
	if plan.UseDocker && plan.Entry.Container != nil {
		runtime := plan.Entry.Container.Runtime
		if runtime == "" {
			runtime = "docker"
		}
		action := "stop"
		if plan.Action == "docker kill" {
			action = "kill"
		}
		ref := plan.Entry.Container.Name
		if ref == "" {
			ref = plan.Entry.Container.ID
		}
		return fmt.Sprintf("%s %s %s", runtime, action, ref)
	}
	sig := "-TERM"
	if plan.Action == "SIGKILL" {
		sig = "-KILL"
	}
	return fmt.Sprintf("kill %s %d", sig, plan.PID)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeViewports()
		m.clampScroll()
		m.syncInspector()
		if m.mode == modeInspectModal {
			m.syncInspectModal()
		} else if m.mode == modeDiff {
			m.syncDiffModal()
		} else if m.mode == modeHelp {
			m.syncHelpModal()
		}
		return m, nil

	case spinner.TickMsg:
		if !m.scanning && !m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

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
		if msg.snapshot.Source != "" && !strings.HasPrefix(m.lastCmd, "kill ") && !strings.HasPrefix(m.lastCmd, "docker ") && !strings.HasPrefix(m.lastCmd, "podman ") {
			m.lastCmd = scanCommandForSource(msg.snapshot.Source)
		}
		m.applySnapshot(msg.snapshot)
		return m, nil

	case killDoneMsg:
		if msg.cmd != "" {
			m.lastCmd = msg.cmd
		}
		lvl := toastSuccess
		if msg.result.Changed || !msg.result.Released {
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

	case clipboardDoneMsg:
		return m, m.setToast(msg.label, toastSuccess)

	case tea.PasteMsg:
		if m.mode == modeSearch {
			var cmd tea.Cmd
			m.searchInput, cmd = m.searchInput.Update(msg)
			m.query = m.searchInput.Value()
			m.cursor = 0
			m.offset = 0
			m.recomputeVisible()
			return m, cmd
		}
		return m, nil

	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)

	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)

	case tea.KeyPressMsg:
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
	if m.mode == modeDiff {
		if m.diffBaseline != nil {
			d := ports.DiffBaseline(*m.diffBaseline, m.all, time.Now())
			m.diffResult = &d
		}
		m.syncDiffModal()
	}
	if m.mode == modeInspectModal {
		m.syncInspectModal()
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
				m.syncInspector()
				return
			}
		}
		m.cursor = 0
		m.offset = 0
		m.clampScroll()
		m.syncInspector()
		return
	}
	if m.cursor >= len(m.visible) {
		m.cursor = len(m.visible) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.clampScroll()
	m.syncInspector()
}

func (m Model) selectedEntry() (model.PortEntry, bool) {
	if len(m.visible) == 0 || m.cursor < 0 || m.cursor >= len(m.visible) {
		return model.PortEntry{}, false
	}
	return m.visible[m.cursor], true
}

func (m Model) paneDimensions() (leftW, leftH, rightW, rightH int) {
	const headerH = 3
	const footerH = 2
	bodyH := max(8, m.height-headerH-footerH)

	if m.width < 90 {
		leftW = max(20, m.width)
		rightW = leftW
		leftH = max(5, bodyH*55/100)
		rightH = max(4, bodyH-leftH)
		return
	}

	leftW = max(42, min(m.width-34, m.width*58/100))
	rightW = max(30, m.width-leftW)
	leftH = bodyH
	rightH = bodyH
	return
}

func (m Model) leftHeaderLinesCount() int {
	// tabsRow (1) + divider (1) + tableHeader (1)
	lines := 3
	if m.mode == modeSearch || m.query != "" {
		lines++
	}
	return lines
}

func (m Model) tableHeight() int {
	_, leftH, _, _ := m.paneDimensions()
	innerH := max(1, leftH-2)
	// header lines + mini-hint bar (1)
	h := innerH - m.leftHeaderLinesCount() - 1
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) resizeViewports() {
	if m.width == 0 || m.height == 0 {
		return
	}
	leftW, _, rightW, rightH := m.paneDimensions()
	searchW := max(12, leftW-24)
	m.searchInput.SetWidth(searchW)

	// Right inspector pane: border (2) + header (1) + divider (1)
	m.inspectorViewport.SetWidth(max(16, rightW-4))
	m.inspectorViewport.SetHeight(max(1, rightH-4))

	inspModalW := max(40, min(m.width-4, 92))
	inspModalH := max(10, min(m.height-2, 34))
	m.inspectModalVP.SetWidth(max(24, inspModalW-4))
	m.inspectModalVP.SetHeight(max(3, inspModalH-6))

	diffModalW := max(40, min(m.width-4, 92))
	diffModalH := max(10, min(m.height-2, 32))
	m.diffViewport.SetWidth(max(24, diffModalW-4))
	m.diffViewport.SetHeight(max(3, diffModalH-6))

	helpW := max(40, min(m.width-4, 100))
	helpH := max(10, min(m.height-2, 34))
	m.helpViewport.SetWidth(max(24, helpW-4))
	m.helpViewport.SetHeight(max(3, helpH-6))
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

func (m *Model) syncInspector() {
	m.resizeViewports()
	vpW := max(16, m.inspectorViewport.Width())
	e, ok := m.selectedEntry()
	if !ok {
		msg := "Selecione uma porta para ver detalhes."
		if m.loading {
			msg = m.spinner.View() + " Escaneando portas locais..."
		} else if len(m.visible) == 0 && len(m.all) > 0 {
			msg = "Nenhuma porta neste filtro.\nPressione Esc para limpar a busca ou troque de aba (1-8)."
		}
		m.inspectorViewport.SetContent(m.styles.emptyState.Width(vpW).Render(msg))
		m.inspectorViewport.GotoTop()
		return
	}
	m.inspectorViewport.SetContent(m.formatDetails(e, vpW, true))
	m.inspectorViewport.GotoTop()
}

func (m *Model) syncInspectModal() {
	m.resizeViewports()
	vpW := max(24, m.inspectModalVP.Width())
	e, ok := m.selectedEntry()
	if !ok {
		m.inspectModalVP.SetContent(m.styles.emptyState.Width(vpW).Render("Porta encerrada."))
		m.inspectModalVP.GotoTop()
		return
	}
	prevY := m.inspectModalVP.YOffset()
	m.inspectModalVP.SetContent(m.formatDetails(e, vpW, true))
	m.inspectModalVP.SetYOffset(prevY)
}

func (m *Model) syncDiffModal() {
	m.resizeViewports()
	vpW := max(24, m.diffViewport.Width())
	prevY := m.diffViewport.YOffset()
	m.diffViewport.SetContent(m.renderDiffBody(vpW))
	m.diffViewport.SetYOffset(prevY)
}

func (m *Model) syncHelpModal() {
	m.resizeViewports()
	vpW := max(24, m.helpViewport.Width())
	m.helpViewport.SetContent(m.renderHelpGuideContent(vpW))
}

func (m *Model) openHelpModal() {
	m.mode = modeHelp
	m.syncHelpModal()
	m.helpViewport.GotoTop()
}

func (m *Model) openInspectModal() {
	if _, ok := m.selectedEntry(); !ok {
		return
	}
	m.mode = modeInspectModal
	m.syncInspectModal()
	m.inspectModalVP.GotoTop()
}

func (m *Model) openThemeModal() {
	m.prevID = m.styles.theme.ID
	m.themeIdx = themeIndex(m.prevID)
	m.mode = modeTheme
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

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		m.quitting = true
		return m, tea.Quit
	}

	switch m.mode {
	case modeSearch:
		return m.handleSearchKey(msg)
	case modeConfirmKill:
		return m.handleConfirmKillKey(msg)
	case modeInspectModal:
		return m.handleInspectModalKey(msg)
	case modeFreePorts:
		return m.handleFreePortsKey(msg)
	case modeDiff:
		return m.handleDiffKey(msg)
	case modeTheme:
		return m.handleThemeKey(msg)
	case modeHelp:
		return m.handleHelpKey(msg)
	}

	// Normal mode keys
	switch {
	case key.Matches(msg, m.keys.Quit):
		m.quitting = true
		return m, tea.Quit

	case key.Matches(msg, m.keys.Down):
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.clampScroll()
			m.syncInspector()
		}
	case key.Matches(msg, m.keys.Up):
		if m.cursor > 0 {
			m.cursor--
			m.clampScroll()
			m.syncInspector()
		}
	case key.Matches(msg, m.keys.Top):
		m.cursor = 0
		m.clampScroll()
		m.syncInspector()
	case key.Matches(msg, m.keys.Bottom):
		if len(m.visible) > 0 {
			m.cursor = len(m.visible) - 1
			m.clampScroll()
			m.syncInspector()
		}
	case key.Matches(msg, m.keys.PageDown):
		m.cursor += m.tableHeight()
		if m.cursor >= len(m.visible) {
			m.cursor = len(m.visible) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
		m.syncInspector()
	case key.Matches(msg, m.keys.PageUp):
		m.cursor -= m.tableHeight()
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
		m.syncInspector()
	case key.Matches(msg, m.keys.HalfDown):
		step := max(m.tableHeight()/2, 1)
		m.cursor += step
		if m.cursor >= len(m.visible) {
			m.cursor = len(m.visible) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
		m.syncInspector()
	case key.Matches(msg, m.keys.HalfUp):
		step := max(m.tableHeight()/2, 1)
		m.cursor -= step
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.clampScroll()
		m.syncInspector()

	case key.Matches(msg, m.keys.InspDown):
		m.inspectorViewport.ScrollDown(3)
	case key.Matches(msg, m.keys.InspUp):
		m.inspectorViewport.ScrollUp(3)

	case key.Matches(msg, m.keys.NextTab):
		m.activeTab = (m.activeTab + 1) % len(defaultTabs)
		m.recomputeVisible()
	case key.Matches(msg, m.keys.PrevTab):
		m.activeTab = (m.activeTab - 1 + len(defaultTabs)) % len(defaultTabs)
		m.recomputeVisible()
	case msg.String() == "1", msg.String() == "2", msg.String() == "3", msg.String() == "4",
		msg.String() == "5", msg.String() == "6", msg.String() == "7", msg.String() == "8":
		idx := int(msg.String()[0] - '1')
		if idx >= 0 && idx < len(defaultTabs) {
			m.activeTab = idx
			m.recomputeVisible()
		}

	case key.Matches(msg, m.keys.HideSystem):
		if defaultTabs[m.activeTab].cat == model.CatSystem {
			return m, m.setToast("aba Sistema sempre exibe portas do sistema", toastInfo)
		}
		m.hideSystem = !m.hideSystem
		m.recomputeVisible()
		if m.hideSystem {
			return m, m.setToast("ocultando portas protegidas sem PID", toastInfo)
		}
		return m, m.setToast("exibindo todas as portas", toastInfo)

	case key.Matches(msg, m.keys.Search):
		m.mode = modeSearch
		m.searchInput.SetValue(m.query)
		m.searchInput.CursorEnd()
		return m, m.searchInput.Focus()

	case msg.String() == "esc":
		if m.query != "" {
			m.query = ""
			m.searchInput.SetValue("")
			m.recomputeVisible()
		}

	case key.Matches(msg, m.keys.Sort):
		m.sortMode = m.sortMode.Next()
		m.recomputeVisible()
		return m, m.setToast(fmt.Sprintf("ordenado por %s", m.sortMode.Label()), toastInfo)
	case key.Matches(msg, m.keys.SortDir):
		m.sortDesc = !m.sortDesc
		m.recomputeVisible()

	case key.Matches(msg, m.keys.Pause):
		m.paused = !m.paused
		if m.paused {
			return m, m.setToast("atualização automática pausada", toastInfo)
		}
		return m, tea.Batch(m.setToast("atualização automática retomada", toastSuccess), m.startScan())

	case key.Matches(msg, m.keys.Refresh):
		return m, tea.Batch(m.setToast("atualizando portas...", toastInfo), m.startScan())

	case key.Matches(msg, m.keys.Inspect):
		m.openInspectModal()

	case key.Matches(msg, m.keys.Diff):
		m.openDiffModal()

	case key.Matches(msg, m.keys.Kill):
		if e, ok := m.selectedEntry(); ok {
			m.openKillModal(e, false)
		}
	case key.Matches(msg, m.keys.ForceKill):
		if e, ok := m.selectedEntry(); ok {
			m.openKillModal(e, true)
		}

	case key.Matches(msg, m.keys.Pin):
		if e, ok := m.selectedEntry(); ok {
			return m.togglePinPort(e.Port)
		}

	case key.Matches(msg, m.keys.CopyURL):
		return m.copySelected("url")
	case key.Matches(msg, m.keys.CopyCmd):
		return m.copySelected("cmd")
	case key.Matches(msg, m.keys.CopyPID):
		return m.copySelected("pid")

	case key.Matches(msg, m.keys.FreePorts):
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

	case key.Matches(msg, m.keys.Theme):
		m.openThemeModal()

	case key.Matches(msg, m.keys.Help):
		m.openHelpModal()
	}
	return m, nil
}

func (m Model) togglePinPort(port int) (tea.Model, tea.Cmd) {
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

func (m Model) handleInspectModalKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter", "q", "i":
		m.mode = modeNormal
	case "j", "down":
		m.inspectModalVP.ScrollDown(1)
	case "k", "up":
		m.inspectModalVP.ScrollUp(1)
	case "pgdown", "ctrl+d", "J":
		m.inspectModalVP.PageDown()
	case "pgup", "ctrl+u", "K":
		m.inspectModalVP.PageUp()
	case "g", "home":
		m.inspectModalVP.GotoTop()
	case "G", "end":
		m.inspectModalVP.GotoBottom()
	case "x", "delete":
		if e, ok := m.selectedEntry(); ok {
			m.openKillModal(e, false)
		}
	case "X":
		if e, ok := m.selectedEntry(); ok {
			m.openKillModal(e, true)
		}
	case "p", "f":
		if e, ok := m.selectedEntry(); ok {
			return m.togglePinPort(e.Port)
		}
	case "c":
		return m.copySelected("url")
	case "C":
		return m.copySelected("cmd")
	case "Y":
		return m.copySelected("pid")
	}
	return m, nil
}

func (m Model) handleFreePortsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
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
			m.mode = modeNormal
			return m, copyToClipboardCmd(s, fmt.Sprintf("porta livre %s copiada", s))
		}
	case "p", "f":
		if len(m.freeList) > 0 && m.freeCursor >= 0 && m.freeCursor < len(m.freeList) {
			return m.togglePinPort(m.freeList[m.freeCursor])
		}
	case "r", "R":
		m.freeLoading = true
		return m, m.findFreePortsCmd(m.freeStart)
	case "+", "=":
		m.freeLoading = true
		return m, m.findFreePortsCmd(min(m.freeStart+100, 65535))
	case "-":
		m.freeLoading = true
		return m, m.findFreePortsCmd(max(m.freeStart-100, 1024))
	case "]":
		m.freeLoading = true
		return m, m.findFreePortsCmd(min(m.freeStart+1000, 65535))
	case "[":
		m.freeLoading = true
		return m, m.findFreePortsCmd(max(m.freeStart-1000, 1024))
	}
	return m, nil
}

func (m Model) handleDiffKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "b":
		m.mode = modeNormal
	case "j", "down":
		m.diffViewport.ScrollDown(1)
	case "k", "up":
		m.diffViewport.ScrollUp(1)
	case "pgdown", "ctrl+d":
		m.diffViewport.PageDown()
	case "pgup", "ctrl+u":
		m.diffViewport.PageUp()
	case "g", "home":
		m.diffViewport.GotoTop()
	case "G", "end":
		m.diffViewport.GotoBottom()
	case "s":
		base := ports.BuildBaseline(m.diffProject, m.diffProjectPath, m.all, time.Now())
		if err := ports.SaveBaselineTo(m.diffPath, base); err != nil {
			return m, m.setToast(fmt.Sprintf("erro ao salvar referência: %v", err), toastError)
		}
		m.diffBaseline = &base
		d := ports.DiffBaseline(base, m.all, time.Now())
		m.diffResult = &d
		m.diffErr = ""
		m.syncDiffModal()
		m.diffViewport.GotoTop()
		return m, m.setToast(fmt.Sprintf("referência salva (%d porta(s))", len(base.Entries)), toastSuccess)
	case "d", "D":
		if m.diffBaseline == nil {
			return m, m.setToast("nenhuma referência salva para remover", toastInfo)
		}
		if err := ports.DeleteBaseline(m.diffPath); err != nil {
			return m, m.setToast(fmt.Sprintf("erro ao remover referência: %v", err), toastError)
		}
		m.diffBaseline = nil
		m.diffResult = nil
		m.diffErr = ""
		m.syncDiffModal()
		m.diffViewport.GotoTop()
		return m, m.setToast("referência removida", toastInfo)
	}
	return m, nil
}

func (m Model) handleThemeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	themes := availableThemes()
	switch msg.String() {
	case "esc", "q":
		m.styles = stylesForTheme(lookupTheme(m.prevID))
		m.mode = modeNormal
		m.syncInspector()
		return m, nil
	case "up", "k":
		if m.themeIdx > 0 {
			m.themeIdx--
			m.styles = stylesForTheme(themes[m.themeIdx])
			m.syncInspector()
		}
		return m, nil
	case "down", "j":
		if m.themeIdx < len(themes)-1 {
			m.themeIdx++
			m.styles = stylesForTheme(themes[m.themeIdx])
			m.syncInspector()
		}
		return m, nil
	case "enter":
		chosen := themes[m.themeIdx]
		m.cfg.Theme = chosen.ID
		m.styles = stylesForTheme(chosen)
		m.mode = modeNormal
		m.syncInspector()
		if err := config.SaveTo(m.cfgPath, m.cfg); err != nil {
			return m, m.setToast(fmt.Sprintf("erro ao salvar tema: %v", err), toastError)
		}
		return m, m.setToast("Tema alterado para "+chosen.Name, toastSuccess)
	}
	return m, nil
}

func (m Model) handleHelpKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q", "?", "h", "enter":
		m.mode = modeNormal
	case "j", "down":
		m.helpViewport.ScrollDown(1)
	case "k", "up":
		m.helpViewport.ScrollUp(1)
	case "pgdown", "ctrl+d":
		m.helpViewport.PageDown()
	case "pgup", "ctrl+u":
		m.helpViewport.PageUp()
	case "g", "home":
		m.helpViewport.GotoTop()
	case "G", "end":
		m.helpViewport.GotoBottom()
	}
	return m, nil
}

func (m *Model) openDiffModal() {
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
	m.syncDiffModal()
	m.diffViewport.GotoTop()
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
		extra.Process = model.ProcessInfo{PID: extraPID}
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

func (m Model) handleSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.query = ""
		m.searchInput.SetValue("")
		m.searchInput.Blur()
		m.mode = modeNormal
		m.cursor = 0
		m.offset = 0
		m.recomputeVisible()
		return m, nil
	case "enter":
		m.searchInput.Blur()
		m.mode = modeNormal
		return m, nil
	case "up":
		if m.cursor > 0 {
			m.cursor--
			m.clampScroll()
			m.syncInspector()
		}
		return m, nil
	case "down":
		if m.cursor < len(m.visible)-1 {
			m.cursor++
			m.clampScroll()
			m.syncInspector()
		}
		return m, nil
	case "ctrl+u":
		m.query = ""
		m.searchInput.SetValue("")
		m.cursor = 0
		m.offset = 0
		m.recomputeVisible()
		return m, nil
	}

	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	nextQuery := m.searchInput.Value()
	if nextQuery != m.query {
		m.query = nextQuery
		m.cursor = 0
		m.offset = 0
		m.recomputeVisible()
	}
	return m, cmd
}

func (m Model) handleConfirmKillKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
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
	case "y", "s", "enter":
		if blocked {
			m.mode = modeNormal
			reason := plan.BlockedReason
			if reason == "" {
				reason = fmt.Sprintf("ação bloqueada para a porta %d", plan.Port)
			}
			return m, m.setToast(reason, toastWarning)
		}
		target := plan.Entry
		executedCmd := killPlanCommand(plan)
		if executedCmd != "" {
			m.lastCmd = executedCmd
		}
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
			return killDoneMsg{result: res, cmd: executedCmd}
		})
	}
	return m, nil
}

func (m Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	mouse := msg.Mouse()
	var delta int
	switch mouse.Button {
	case tea.MouseWheelUp:
		delta = -1
	case tea.MouseWheelDown:
		delta = 1
	default:
		return m, nil
	}

	const wheelLines = 1
	const listWheelBurstCooldown = 40 * time.Millisecond

	switch m.mode {
	case modeHelp:
		if delta < 0 {
			m.helpViewport.ScrollUp(wheelLines)
		} else {
			m.helpViewport.ScrollDown(wheelLines)
		}
		return m, nil
	case modeInspectModal:
		if delta < 0 {
			m.inspectModalVP.ScrollUp(wheelLines)
		} else {
			m.inspectModalVP.ScrollDown(wheelLines)
		}
		return m, nil
	case modeDiff:
		if delta < 0 {
			m.diffViewport.ScrollUp(wheelLines)
		} else {
			m.diffViewport.ScrollDown(wheelLines)
		}
		return m, nil
	case modeTheme:
		themes := availableThemes()
		next := m.themeIdx + delta
		if next >= 0 && next < len(themes) {
			m.themeIdx = next
			m.styles = stylesForTheme(themes[m.themeIdx])
			m.syncInspector()
		}
		return m, nil
	case modeFreePorts:
		next := m.freeCursor + delta
		if next >= 0 && next < len(m.freeList) {
			m.freeCursor = next
		}
		return m, nil
	case modeNormal, modeSearch:
		leftW, leftH, _, _ := m.paneDimensions()
		overRight := (m.width >= 90 && mouse.X >= leftW) || (m.width < 90 && mouse.Y >= 3+leftH)
		if overRight {
			if delta < 0 {
				m.inspectorViewport.ScrollUp(wheelLines)
			} else {
				m.inspectorViewport.ScrollDown(wheelLines)
			}
			return m, nil
		}
		now := time.Now()
		if !m.lastListWheelAt.IsZero() && m.lastListWheelDir == delta && now.Sub(m.lastListWheelAt) < listWheelBurstCooldown {
			return m, nil
		}
		next := m.cursor + delta
		if next >= 0 && next < len(m.visible) && next != m.cursor {
			m.cursor = next
			m.lastListWheelAt = now
			m.lastListWheelDir = delta
			m.clampScroll()
			m.syncInspector()
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	mouse := msg.Mouse()
	if mouse.Button != tea.MouseLeft {
		return m, nil
	}
	if m.mode != modeNormal && m.mode != modeSearch {
		return m, nil
	}

	leftW, leftH, _, _ := m.paneDimensions()
	const headerH = 3
	// Inside left pane borders (X in [2, leftW-3], Y in [headerH+1, headerH+leftH-2]).
	if mouse.X < 2 || mouse.X >= leftW-2 {
		return m, nil
	}
	if mouse.Y < headerH+1 || mouse.Y >= headerH+leftH-1 {
		return m, nil
	}

	innerW := max(16, leftW-4)
	relX := mouse.X - 2
	relY := mouse.Y - (headerH + 1)

	// Click on tabs row (relY == 0).
	if relY == 0 {
		_, hits := m.computeTabsRow(innerW)
		for _, h := range hits {
			if relX >= h.startX && relX < h.endX {
				if h.tabIdx != m.activeTab {
					m.activeTab = h.tabIdx
					m.recomputeVisible()
				}
				return m, nil
			}
		}
		return m, nil
	}

	// Click on a port table row.
	firstRowRelY := m.leftHeaderLinesCount()
	th := m.tableHeight()
	if relY >= firstRowRelY && relY < firstRowRelY+th {
		idx := m.offset + (relY - firstRowRelY)
		if idx >= 0 && idx < len(m.visible) {
			m.cursor = idx
			m.clampScroll()
			m.syncInspector()
		}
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
	return m, copyToClipboardCmd(val, label)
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
