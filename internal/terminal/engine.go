package terminal

import (
	"image/color"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
)

const (
	DefaultScrollbackLines = 5000
	DefaultCols            = 80
	DefaultRows            = 24
	DefaultContextLines    = 60
)

var (
	defaultFG = color.NRGBA{R: 0xE5, G: 0xE7, B: 0xEB, A: 0xFF}
	defaultBG = color.NRGBA{R: 0x0D, G: 0x11, B: 0x17, A: 0xFF}
)

var osc7Pattern = regexp.MustCompile(`\x1b\]7;([^\x07\x1b]+)(?:\x07|\x1b\\)`)

// Cell represents a single rendered terminal cell snapshot for the GPU UI.
type Cell struct {
	Content   string
	Width     int
	FG        color.NRGBA
	BG        color.NRGBA
	Bold      bool
	Italic    bool
	Underline bool
	Reverse   bool
}

// ScreenSnapshot holds a thread-safe immutable view of the visible terminal viewport.
type ScreenSnapshot struct {
	Cols          int
	Rows          int
	CursorX       int
	CursorY       int
	CursorHidden  bool
	AltScreen     bool
	ScrollOffset  int
	ScrollbackLen int
	Lines         [][]Cell
}

// Point identifies a cell coordinate (X = column, Y = absolute line index across scrollback + active screen).
type Point struct {
	X int
	Y int
}

// Engine wraps charmbracelet/x/vt Emulator under a single mutex with scrollback navigation,
// text selection/clipboard extraction, resilient $PWD tracking, and context slicing.
type Engine struct {
	mu             sync.RWMutex
	emu            *vt.Emulator
	bracketedPaste bool // guarded by mu; set by the emulator callbacks
	mouseTracking  bool // the program asked for mouse reports (DECSET 1000, 1002 or 1003)
	mouseSGR       bool // and for the SGR encoding (DECSET 1006)
	cols           int
	rows           int
	scrollOffset   int
	altScreen      bool
	title          string

	pwd              string
	prevPWD          string
	homeDir          string
	pwdAuthoritative bool

	// Selection points use a stable Y: lines the history ring already dropped plus the absolute index, so a full
	// history discarding its oldest lines does not slide the selection onto other text. See selectionLocked.
	selActive bool
	selAnchor Point
	selFocus  Point

	onDirty func()

	respMu    sync.Mutex
	respFn    func([]byte)
	closeOnce sync.Once
}

// NewEngine initializes a VT100/ANSI/TrueColor terminal engine with scrollbackLines capacity.
func NewEngine(cols, rows, scrollbackLines int) *Engine {
	if cols <= 0 {
		cols = DefaultCols
	}
	if rows <= 0 {
		rows = DefaultRows
	}
	if scrollbackLines <= 0 {
		scrollbackLines = DefaultScrollbackLines
	}

	emu := vt.NewEmulator(cols, rows)
	emu.SetScrollbackSize(scrollbackLines)
	emu.SetDefaultForegroundColor(defaultFG)
	emu.SetDefaultBackgroundColor(defaultBG)

	eng := &Engine{
		emu:  emu,
		cols: cols,
		rows: rows,
	}

	// Callbacks run synchronously inside e.emu.Write while eng.mu is already write-locked.
	emu.SetCallbacks(vt.Callbacks{
		AltScreen: func(active bool) {
			eng.altScreen = active
			if active {
				eng.scrollOffset = 0
				eng.selActive = false
			}
		},
		Title: func(title string) {
			eng.title = title
		},
		EnableMode: func(mode ansi.Mode) {
			switch mode {
			case ansi.ModeBracketedPaste:
				eng.bracketedPaste = true
			case ansi.ModeMouseNormal, ansi.ModeMouseButtonEvent, ansi.ModeMouseAnyEvent:
				eng.mouseTracking = true
			case ansi.ModeMouseExtSgr:
				eng.mouseSGR = true
			}
		},
		DisableMode: func(mode ansi.Mode) {
			switch mode {
			case ansi.ModeBracketedPaste:
				eng.bracketedPaste = false
			case ansi.ModeMouseNormal, ansi.ModeMouseButtonEvent, ansi.ModeMouseAnyEvent:
				eng.mouseTracking = false
			case ansi.ModeMouseExtSgr:
				eng.mouseSGR = false
			}
		},
		WorkingDirectory: func(raw string) {
			if parsed := parseOSC7Path(raw); parsed != "" {
				eng.setPWDFromOSC7Locked(parsed)
			}
		},
	})

	go eng.drainResponses()

	return eng
}

// drainResponses continuously reads terminal query replies (DSR, DA, OSC color queries)
// that the emulator emits through its synchronous io.Pipe. Without a permanent reader,
// Emulator.Write would block forever while Engine.mu is held. It never takes Engine.mu.
func (e *Engine) drainResponses() {
	buf := make([]byte, 4096)
	for {
		n, err := e.emu.Read(buf)
		if n > 0 {
			e.respMu.Lock()
			fn := e.respFn
			e.respMu.Unlock()
			if fn != nil {
				fn(append([]byte(nil), buf[:n]...))
			}
		}
		if err != nil {
			return
		}
	}
}

// SetResponseWriter registers where terminal query replies are forwarded
// (the active local PTY or remote SSH shell). Replies are discarded while fn is nil.
func (e *Engine) SetResponseWriter(fn func([]byte)) {
	e.respMu.Lock()
	e.respFn = fn
	e.respMu.Unlock()
}

// Close stops the response drain goroutine and releases the emulator.
func (e *Engine) Close() error {
	var err error
	e.closeOnce.Do(func() {
		err = e.emu.Close()
	})
	return err
}

// SetOnDirty registers an optional callback invoked whenever new terminal output changes state.
func (e *Engine) SetOnDirty(fn func()) {
	e.mu.Lock()
	e.onDirty = fn
	e.mu.Unlock()
}

// Write feeds raw terminal bytes (from SSH shell or local PTY) into the VT emulator.
func (e *Engine) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	e.mu.Lock()
	if matches := osc7Pattern.FindAllSubmatch(p, -1); len(matches) > 0 {
		last := string(matches[len(matches)-1][1])
		if parsed := parseOSC7Path(last); parsed != "" {
			e.setPWDFromOSC7Locked(parsed)
		}
	}

	before := e.emu.Scrollback().Pushed()
	n, err := e.emu.Write(p)
	sbLen := e.emu.ScrollbackLen()
	// Anchor the reading position: while the user is scrolled up, lines that enter the history must not move
	// the text being read, so the offset grows by the number of lines pushed. The push counter keeps this exact
	// when the history is full and the ring drops the oldest lines; the offset is then clamped to what is kept.
	if pushed := e.emu.Scrollback().Pushed() - before; e.scrollOffset > 0 && !e.emu.IsAltScreen() && pushed > 0 {
		e.scrollOffset += pushed
	}
	if e.scrollOffset > sbLen {
		e.scrollOffset = sbLen
	}
	cb := e.onDirty
	e.mu.Unlock()

	if cb != nil {
		cb()
	}
	return n, err
}

// Resize updates the terminal grid dimensions cleanly.
func (e *Engine) Resize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	e.mu.Lock()
	e.cols = cols
	e.rows = rows
	e.emu.Resize(cols, rows)
	if sbLen := e.emu.ScrollbackLen(); e.scrollOffset > sbLen {
		e.scrollOffset = sbLen
	}
	cb := e.onDirty
	e.mu.Unlock()

	if cb != nil {
		cb()
	}
}

// BracketedPaste reports whether the program on this screen enabled bracketed paste (DECSET 2004).
func (e *Engine) BracketedPaste() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.bracketedPaste
}

// MouseReporting reports whether the program on this screen asked for mouse reports and whether it wants the
// SGR encoding.
func (e *Engine) MouseReporting() (tracking, sgr bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.mouseTracking, e.mouseSGR
}

// IsAltScreen reports whether the terminal is currently in alternate screen buffer (e.g. vim, htop).
func (e *Engine) IsAltScreen() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.emu.IsAltScreen()
}

// Title returns the latest OSC window title reported by the shell or TUI.
func (e *Engine) Title() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.title
}

// SetHomeDir sets the remote home directory used when resolving `cd` or `cd ~` locally.
func (e *Engine) SetHomeDir(home string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	cleaned := cleanRemotePath(home)
	if cleaned != "" {
		e.homeDir = cleaned
		if e.pwd == "" {
			e.pwd = cleaned
		}
	}
}

// SetPWDFromOSC7 updates the authoritative remote $PWD reported via OSC 7.
func (e *Engine) SetPWDFromOSC7(dir string) {
	cleaned := cleanRemotePath(dir)
	if cleaned == "" {
		return
	}
	e.mu.Lock()
	e.setPWDFromOSC7Locked(cleaned)
	e.mu.Unlock()
}

func (e *Engine) setPWDFromOSC7Locked(cleaned string) {
	if e.pwd != "" && e.pwd != cleaned {
		e.prevPWD = e.pwd
	}
	e.pwd = cleaned
	e.pwdAuthoritative = true
}

// TrackSubmittedCommand detects simple POSIX `cd` commands typed in normal shell mode
// as a resilient fallback when the remote shell does not emit OSC 7.
func (e *Engine) TrackSubmittedCommand(line string) {
	if e.IsAltScreen() {
		return
	}
	target, ok := parseSimpleCD(line)
	if !ok {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	var next string
	switch target {
	case "", "~":
		if e.homeDir != "" {
			next = e.homeDir
		} else {
			next = "~"
		}
	case "-":
		if e.prevPWD != "" {
			next = e.prevPWD
		}
	default:
		if strings.HasPrefix(target, "~/") {
			if e.homeDir != "" {
				next = path.Clean(e.homeDir + "/" + strings.TrimPrefix(target, "~/"))
			} else {
				next = path.Clean(target)
			}
		} else if strings.HasPrefix(target, "/") {
			next = path.Clean(target)
		} else if e.pwd != "" && strings.HasPrefix(e.pwd, "/") {
			next = path.Clean(e.pwd + "/" + target)
		} else if e.pwd != "" && e.pwd != "~" {
			next = path.Clean(e.pwd + "/" + target)
		} else {
			next = path.Clean(target)
		}
	}

	if next != "" {
		if e.pwd != "" && e.pwd != next {
			e.prevPWD = e.pwd
		}
		e.pwd = next
		e.pwdAuthoritative = false
	}
}

// PWD returns the latest tracked remote working directory.
func (e *Engine) PWD() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.pwd
}

// ScrollLines moves the viewport up (positive delta) into scrollback history or down (negative delta).
func (e *Engine) ScrollLines(delta int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.emu.IsAltScreen() {
		e.scrollOffset = 0
		return
	}
	maxOffset := e.emu.ScrollbackLen()
	next := e.scrollOffset + delta
	if next < 0 {
		next = 0
	}
	if next > maxOffset {
		next = maxOffset
	}
	e.scrollOffset = next
}

// ScrollToBottom snaps the viewport back to the live terminal bottom.
func (e *Engine) ScrollToBottom() {
	e.mu.Lock()
	e.scrollOffset = 0
	e.mu.Unlock()
}

// ScrollOffset returns how many lines above the live bottom the viewport is currently scrolled.
func (e *Engine) ScrollOffset() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.scrollOffset
}

// ScrollbackLen returns the number of lines currently stored in the scrollback ring buffer.
func (e *Engine) ScrollbackLen() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.emu.ScrollbackLen()
}

// StartSelection begins text selection at viewport coordinates (col, viewRow).
func (e *Engine) StartSelection(col, viewRow int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	pt := e.toStableLocked(e.viewportToAbsoluteLocked(col, viewRow))
	e.selActive = true
	e.selAnchor = pt
	e.selFocus = pt
}

// UpdateSelection extends the active selection to viewport coordinates (col, viewRow).
func (e *Engine) UpdateSelection(col, viewRow int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.selActive {
		return
	}
	e.selFocus = e.toStableLocked(e.viewportToAbsoluteLocked(col, viewRow))
}

// ClearSelection cancels any active text selection.
func (e *Engine) ClearSelection() {
	e.mu.Lock()
	e.selActive = false
	e.mu.Unlock()
}

// HasSelection reports whether a non-empty text selection is currently active.
func (e *Engine) HasSelection() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, _, ok := e.selectionLocked()
	return ok
}

// IsSelected reports whether viewport cell (col, viewRow) falls inside the active selection.
func (e *Engine) IsSelected(col, viewRow int) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	start, end, ok := e.selectionLocked()
	if !ok {
		return false
	}
	abs := e.viewportToAbsoluteLocked(col, viewRow)
	if abs.Y < start.Y || abs.Y > end.Y {
		return false
	}
	if start.Y == end.Y {
		return abs.X >= start.X && abs.X <= end.X
	}
	if abs.Y == start.Y {
		return abs.X >= start.X
	}
	if abs.Y == end.Y {
		return abs.X <= end.X
	}
	return true
}

// SelectedText extracts the currently selected text across scrollback and active screen for clipboard copy.
func (e *Engine) SelectedText() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	start, end, ok := e.selectionLocked()
	if !ok {
		return ""
	}
	sbLen := e.emu.ScrollbackLen()

	var lines []string
	for absY := start.Y; absY <= end.Y; absY++ {
		fromX := 0
		toX := e.cols - 1
		if absY == start.Y {
			fromX = start.X
		}
		if absY == end.Y {
			toX = end.X
		}
		if fromX < 0 {
			fromX = 0
		}
		if toX >= e.cols {
			toX = e.cols - 1
		}
		if toX < fromX {
			lines = append(lines, "")
			continue
		}

		var rowBuilder strings.Builder
		for x := fromX; x <= toX; x++ {
			c := e.absCellAtLocked(x, absY, sbLen)
			if c == nil || c.Width == 0 {
				continue
			}
			if c.Content == "" {
				rowBuilder.WriteByte(' ')
			} else {
				rowBuilder.WriteString(c.Content)
			}
		}
		lines = append(lines, strings.TrimRight(rowBuilder.String(), " "))
	}
	return strings.Join(lines, "\n")
}

// RecentLines returns up to maxLines recent non-empty lines from the bottom of scrollback + active screen
// for injection into the tab workspace context files (CLAUDE.md / GEMINI.md / AGENTS.md).
func (e *Engine) RecentLines(maxLines int) []string {
	if maxLines <= 0 {
		maxLines = DefaultContextLines
	}
	e.mu.RLock()
	defer e.mu.RUnlock()

	sbLen := e.emu.ScrollbackLen()
	totalLines := sbLen + e.rows
	startY := totalLines - maxLines
	if startY < 0 {
		startY = 0
	}

	collected := make([]string, 0, totalLines-startY)
	for absY := startY; absY < totalLines; absY++ {
		var row strings.Builder
		for x := 0; x < e.cols; x++ {
			c := e.absCellAtLocked(x, absY, sbLen)
			if c == nil || c.Width == 0 {
				continue
			}
			if c.Content == "" {
				row.WriteByte(' ')
			} else {
				row.WriteString(c.Content)
			}
		}
		collected = append(collected, strings.TrimRight(row.String(), " "))
	}

	// Trim leading/trailing completely blank lines while preserving internal blank lines.
	for len(collected) > 0 && collected[len(collected)-1] == "" {
		collected = collected[:len(collected)-1]
	}
	for len(collected) > 0 && collected[0] == "" {
		collected = collected[1:]
	}
	if len(collected) > maxLines {
		collected = collected[len(collected)-maxLines:]
	}
	return collected
}

// Snapshot captures the currently visible viewport grid (respecting scrollOffset) for 60 FPS GPU rendering.
func (e *Engine) Snapshot() ScreenSnapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()

	sbLen := e.emu.ScrollbackLen()
	offset := e.scrollOffset
	if e.emu.IsAltScreen() {
		offset = 0
	} else if offset > sbLen {
		offset = sbLen
	}

	cur := e.emu.CursorPosition()
	topAbsY := sbLen - offset

	lines := make([][]Cell, e.rows)
	for viewY := 0; viewY < e.rows; viewY++ {
		absY := topAbsY + viewY
		row := make([]Cell, e.cols)
		for x := 0; x < e.cols; x++ {
			row[x] = convertUVCell(e.absCellAtLocked(x, absY, sbLen))
		}
		lines[viewY] = row
	}

	cursorY := cur.Y + offset
	cursorHidden := e.emu.CursorHidden() || cursorY < 0 || cursorY >= e.rows

	return ScreenSnapshot{
		Cols:          e.cols,
		Rows:          e.rows,
		CursorX:       cur.X,
		CursorY:       cursorY,
		CursorHidden:  cursorHidden,
		AltScreen:     e.emu.IsAltScreen(),
		ScrollOffset:  offset,
		ScrollbackLen: sbLen,
		Lines:         lines,
	}
}

// droppedLocked is how many lines the history ring has discarded so far (also counts lines removed by ED 3).
func (e *Engine) droppedLocked() int {
	return e.emu.Scrollback().Pushed() - e.emu.ScrollbackLen()
}

func (e *Engine) toStableLocked(p Point) Point {
	p.Y += e.droppedLocked()
	return p
}

// selectionLocked returns the selection in current absolute coordinates, ordered start <= end. The start is
// clipped to (0, 0) when its line was dropped; ok is false when there is no selection or all of it was dropped.
func (e *Engine) selectionLocked() (start, end Point, ok bool) {
	if !e.selActive || e.selAnchor == e.selFocus {
		return Point{}, Point{}, false
	}
	start, end = orderedPoints(e.selAnchor, e.selFocus)
	dropped := e.droppedLocked()
	start.Y -= dropped
	end.Y -= dropped
	if end.Y < 0 {
		return Point{}, Point{}, false
	}
	if start.Y < 0 {
		start = Point{}
	}
	return start, end, true
}

func (e *Engine) viewportToAbsoluteLocked(col, viewRow int) Point {
	if col < 0 {
		col = 0
	}
	if col >= e.cols {
		col = e.cols - 1
	}
	if viewRow < 0 {
		viewRow = 0
	}
	if viewRow >= e.rows {
		viewRow = e.rows - 1
	}
	sbLen := e.emu.ScrollbackLen()
	offset := e.scrollOffset
	if e.emu.IsAltScreen() {
		offset = 0
	}
	return Point{
		X: col,
		Y: (sbLen - offset) + viewRow,
	}
}

func (e *Engine) absCellAtLocked(x, absY, sbLen int) *uv.Cell {
	if absY < 0 {
		return nil
	}
	if absY < sbLen {
		return e.emu.ScrollbackCellAt(x, absY)
	}
	screenY := absY - sbLen
	if screenY >= e.rows {
		return nil
	}
	return e.emu.CellAt(x, screenY)
}

func convertUVCell(c *uv.Cell) Cell {
	if c == nil {
		return Cell{
			Content: " ",
			Width:   1,
			FG:      defaultFG,
			BG:      defaultBG,
		}
	}
	fg := toNRGBA(c.Style.Fg, defaultFG)
	bg := toNRGBA(c.Style.Bg, defaultBG)
	reverse := (c.Style.Attrs & uv.AttrReverse) != 0
	if reverse {
		fg, bg = bg, fg
	}
	content := c.Content
	if content == "" {
		content = " "
	}
	return Cell{
		Content:   content,
		Width:     c.Width,
		FG:        fg,
		BG:        bg,
		Bold:      (c.Style.Attrs & uv.AttrBold) != 0,
		Italic:    (c.Style.Attrs & uv.AttrItalic) != 0,
		Underline: c.Style.Underline != uv.UnderlineNone,
		Reverse:   reverse,
	}
}

func toNRGBA(c color.Color, fallback color.NRGBA) color.NRGBA {
	if c == nil {
		return fallback
	}
	nrgba := color.NRGBAModel.Convert(c).(color.NRGBA)
	return nrgba
}

func orderedPoints(a, b Point) (Point, Point) {
	if a.Y < b.Y || (a.Y == b.Y && a.X <= b.X) {
		return a, b
	}
	return b, a
}

func parseOSC7Path(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "file://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return ""
		}
		if u.Path != "" {
			return path.Clean(u.Path)
		}
		return ""
	}
	if strings.HasPrefix(trimmed, "/") {
		return path.Clean(trimmed)
	}
	return ""
}

func cleanRemotePath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "/") {
		return path.Clean(trimmed)
	}
	return trimmed
}

func parseSimpleCD(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "", false
	}
	// Do not guess directory across compound shell pipelines or conditional chains.
	if strings.ContainsAny(trimmed, ";|&><`\n") || strings.Contains(trimmed, "$(") {
		return "", false
	}
	if trimmed == "cd" {
		return "~", true
	}
	if !strings.HasPrefix(trimmed, "cd ") && !strings.HasPrefix(trimmed, "cd\t") {
		return "", false
	}
	rest := strings.TrimSpace(trimmed[2:])
	if rest == "" {
		return "~", true
	}
	if len(rest) >= 2 && ((rest[0] == '"' && rest[len(rest)-1] == '"') || (rest[0] == '\'' && rest[len(rest)-1] == '\'')) {
		rest = rest[1 : len(rest)-1]
	} else if idx := strings.IndexAny(rest, " \t"); idx >= 0 {
		rest = rest[:idx]
	}
	return rest, true
}
