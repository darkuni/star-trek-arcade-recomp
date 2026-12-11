// Package cabinet is Sega's 1982 Star Trek (Strategic Operations Simulator)
// as an ebiten.Game that other programs can run: the standalone startrek
// command and the MonroeWorld's Arcade++ collection both use it. Update
// returns ebiten.Termination when the player quits. In a host, Esc's settings
// menu offers END GAME (back to the title screen) and EXIT TO ARCADE++ in
// place of QUIT.
package cabinet

import (
	"errors"
	"fmt"
	"github.com/darkuni/star-trek-arcade-recomp/internal/hiscore"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/darkuni/star-trek-arcade-recomp/internal/assets"
	"github.com/darkuni/star-trek-arcade-recomp/internal/board"
	"github.com/darkuni/star-trek-arcade-recomp/internal/vecrender"
	"github.com/darkuni/star-trek-arcade-recomp/internal/vecrender/gpu"
)

const tps = 60

type Cabinet struct {
	b   *board.Board
	gpu *gpu.GPU
	set Settings

	menu      menu
	dips      *dipView
	toast     string
	toastTime int

	list     []vecrender.Segment
	listSeq  int
	drawnSeq int
	strokes  []gpu.Stroke
	frame    []gpu.Stroke

	pad      padTracker
	coinHold int
	spinFrac float64
	captured bool
	lastMX   int

	audio   *audioOut
	samples []float32
	showFPS bool
	ticks   int

	err  string
	quit bool

	// embedded: running inside a host program (Arcade++), which owns full
	// screen; ownFS is the standalone program's own full-screen choice
	embedded bool
	ownFS    bool

	hi *hiscore.Table // the high-score table, kept between sessions
}

// Name is the game's title; ROMZip the MAME set it needs.
const (
	Name   = "Star Trek"
	ROMZip = "startrek.zip"
)

func romSearch() []string {
	var p []string
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		p = append(p, filepath.Join(d, "startrek.zip"), filepath.Join(d, "roms", "startrek.zip"), filepath.Join(d, "roms"))
	}
	p = append(p, "startrek.zip", filepath.Join("roms", "startrek.zip"))
	if h, err := os.UserHomeDir(); err == nil {
		p = append(p, filepath.Join(h, "startrek.zip"))
	}
	return p
}

// Options for New.
type Options struct {
	// ROMPath is the ROM zip (or a folder of the ROM files); empty searches
	// the usual places.
	ROMPath string
	// Audio is the host's audio context. Nil makes one at 48 kHz.
	Audio *audio.Context
	// Embedded means a host owns the window and full screen.
	Embedded bool
}

// New loads the ROMs, boots the machine and starts its sound. A ROM problem
// comes back as an error whose text explains it.
func New(opt Options) (*Cabinet, error) {
	g := &Cabinet{set: loadSettings(), embedded: opt.Embedded}
	g.ownFS = g.set.Fullscreen
	if opt.Embedded {
		g.set.Fullscreen = ebiten.IsFullscreen()
	}
	search := romSearch()
	if opt.ROMPath != "" {
		search = append([]string{opt.ROMPath}, search...)
	}
	rom, err := assets.Load(search...)
	if err != nil {
		var me *assets.MissingError
		if errors.As(err, &me) {
			return nil, errors.New("Star Trek ROMs not found or incomplete.\n\nPut your startrek.zip (MAME 'startrek' set) next to this program.\n\nMissing:\n  " +
				strings.Join(me.Missing, "\n  "))
		}
		return nil, err
	}
	g.b = board.New(rom)
	g.b.Frame = func(s []vecrender.Segment) {
		g.list = append(g.list[:0], s...)
		g.listSeq++
	}
	g.initDips() // saved switches go on the board before it starts
	g.b.Reset()
	if g.gpu, err = gpu.New(g.set.Params()); err != nil {
		return nil, err
	}
	g.buildMenu()
	g.audio = newAudio(opt.Audio)
	{
		mem := g.b.RAM[:] // MAME hiscore.dat's startrek entry
		g.hi = hiscore.New("startrek",
			hiscore.Region{Mem: mem, Off: 0x110, Len: 0x72, Start: 0x25, End: 0x31},
			hiscore.Region{Mem: mem, Off: 0x18b, Len: 0x1b, Start: 0x53, End: 0x50})
	}
	g.applySettings()
	return g, nil
}

// Fullscreen is the remembered full-screen choice, for the window.
func (g *Cabinet) Fullscreen() bool { return g.set.Fullscreen }

// Close stops the sound and frees the mouse.
func (g *Cabinet) Close() {
	g.setCapture(false)
	g.audio.close()
}

// endGame is a PCB reset: the game starts again from its title screen.
func (g *Cabinet) endGame() {
	g.b.Reset()
	g.audio.clear()
	g.menu.open = false
}

// gameRect is the 4:3 tube area inside the window, in device pixels.
func gameRect(w, h int) (x, y, gw, gh int) {
	gw, gh = w, w*3/4
	if gh > h {
		gh, gw = h, h*4/3
	}
	return (w - gw) / 2, (h - gh) / 2, gw, gh
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func (g *Cabinet) say(s string) {
	g.toast = s
	g.toastTime = tps * 2
}

func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

// The mouse drives the spinner. It is captured whenever the game is playing
// and focused (hidden pointer, unlimited movement), released for the menu or
// when the window loses focus.
func (g *Cabinet) setCapture(on bool) {
	if on == g.captured {
		return
	}
	g.captured = on
	if on {
		ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	} else {
		ebiten.SetCursorMode(ebiten.CursorModeVisible)
	}
	g.lastMX, _ = ebiten.CursorPosition()
}

func (g *Cabinet) Update() error {
	if g.quit {
		g.quit = false // a host may carry on with the game ("no" to leaving)
		g.setCapture(false)
		return ebiten.Termination
	}
	g.ticks++
	if g.toastTime > 0 {
		g.toastTime--
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) || (inpututil.IsKeyJustPressed(ebiten.KeyEnter) && ebiten.IsKeyPressed(ebiten.KeyAlt)) {
		g.set.Fullscreen = !g.set.Fullscreen
		g.applySettings()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF3) {
		g.showFPS = !g.showFPS
	}
	if os.Getenv("STARTREK_DEBUG") != "" && g.ticks%120 == 0 && g.b != nil {
		fmt.Printf("tick %d  game time %.1fs  TPS %.1f  FPS %.1f  frames %d\n", g.ticks, float64(g.b.CPU.Cycles)/board.CPUHz, ebiten.ActualTPS(), ebiten.ActualFPS(), g.b.Frames)
	}
	ps := g.pad.poll()
	if ps.quit {
		g.quit = true
	}

	// DIP switch screen (from the menu): the game stays paused.
	if g.dipsOpen() {
		g.setCapture(false)
		g.dipInput(ps)
		return nil
	}
	if g.menu.open {
		g.setCapture(false)
		g.menuInput(ps)
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyTab) || ps.menuEdge {
		g.menu.open = true
		g.menu.sel = 0
		g.audio.clear()
		return nil
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF2) {
		g.cycleLook()
		g.applySettings()
		g.say("LOOK: " + g.set.look())
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.set.InvertY = !g.set.InvertY
		g.applySettings()
		g.say("REVERSE SPINNER: " + onOff(g.set.InvertY))
	}
	if g.b == nil {
		return nil
	}
	// The mouse is always captured while playing (no desktop pointer over the
	// game); the menu or losing focus releases it.
	g.setCapture(ebiten.IsFocused())
	in := &g.b.Ctl

	// Spinner: captured mouse X, gamepad stick / D-pad, arrow keys.
	spin := 0.0
	mx, _ := ebiten.CursorPosition()
	if g.captured {
		spin += float64(mx-g.lastMX) * 0.5
	}
	g.lastMX = mx
	if ps.stickActive {
		spin += ps.sx * 8
	}
	if ebiten.IsKeyPressed(ebiten.KeyLeft) || ebiten.IsKeyPressed(ebiten.KeyA) {
		spin -= 6
	}
	if ebiten.IsKeyPressed(ebiten.KeyRight) || ebiten.IsKeyPressed(ebiten.KeyD) {
		spin += 6
	}
	spin *= float64(g.set.SpinSpeed) / 100
	if g.set.InvertY {
		spin = -spin
	}
	g.spinFrac += spin
	whole := math.Trunc(g.spinFrac)
	g.spinFrac -= whole
	in.Spin = int(clamp(whole, -127, 127))

	mb := func(b ebiten.MouseButton) bool { return g.captured && ebiten.IsMouseButtonPressed(b) }
	k := ebiten.IsKeyPressed
	in.Fire = k(ebiten.KeyZ) || k(ebiten.KeySpace) || k(ebiten.KeyControlLeft) || mb(ebiten.MouseButtonLeft) || ps.fire1
	in.Photon = k(ebiten.KeyX) || k(ebiten.KeyAltLeft) || mb(ebiten.MouseButtonRight) || ps.fire2
	in.Impulse = k(ebiten.KeyC) || k(ebiten.KeyUp) || k(ebiten.KeyW) || ps.fire3
	in.Warp = k(ebiten.KeyV) || k(ebiten.KeyShiftLeft) || mb(ebiten.MouseButtonMiddle) || ps.fire4
	in.Start1 = k(ebiten.Key1) || ps.start
	in.Start2 = k(ebiten.Key2)
	if inpututil.IsKeyJustPressed(ebiten.Key5) || inpututil.IsKeyJustPressed(ebiten.Key6) || ps.coin {
		g.coinHold = 6
	}
	in.Coin1 = g.coinHold > 0
	if g.coinHold > 0 {
		g.coinHold--
	}
	in.Test = k(ebiten.KeyF1)
	in.Service = k(ebiten.Key9)

	g.b.RunCycles(board.CPUHz / tps)
	g.hi.Frame()
	g.samples = g.b.Snd.TakeSamples(g.samples[:0])
	g.audio.push(g.samples)
	return nil
}

func (g *Cabinet) Draw(screen *ebiten.Image) {
	if g.err != "" {
		ebitenutil.DebugPrintAt(screen, g.err, 20, 20)
		return
	}
	if g.dipsOpen() {
		g.drawDips(screen)
		return
	}
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	x, y, gw, gh := gameRect(w, h)
	fgw, fgh := float32(gw), float32(gh)
	newFrame := g.listSeq != g.drawnSeq
	if newFrame {
		g.drawnSeq = g.listSeq
		g.strokes = g.strokes[:0]
		for _, s := range g.list {
			g.strokes = append(g.strokes, gpu.Stroke{
				X0: s.X0 * fgw, Y0: s.Y0 * fgh, X1: s.X1 * fgw, Y1: s.Y1 * fgh, R: s.R, G: s.G, B: s.B,
			})
		}
	}
	overlay := g.menu.open || g.toastTime > 0
	if !overlay {
		g.gpu.Draw(screen, float64(x), float64(y), gw, gh, g.strokes, newFrame)
	} else {
		g.frame = g.frame[:0]
		dim := float32(1)
		if g.menu.open {
			dim = 0.15
		}
		for _, s := range g.strokes {
			s.R, s.G, s.B = s.R*dim, s.G*dim, s.B*dim
			g.frame = append(g.frame, s)
		}
		if g.menu.open {
			g.frame = g.menuStrokes(g.frame, fgw, fgh)
		} else {
			th := fgh / 40
			g.frame = vecText(g.frame, g.toast, (fgw-textWidth(g.toast, th))/2, fgh*0.12, th, 1, 0.95, 0.1)
		}
		p := g.gpu.P
		g.gpu.P.Persistence = 0
		g.gpu.Draw(screen, float64(x), float64(y), gw, gh, g.frame, true)
		g.gpu.P = p
	}
	if g.showFPS {
		ebitenutil.DebugPrintAt(screen, fmt.Sprintf("FPS %.0f  TPS %.0f  strokes %d", ebiten.ActualFPS(), ebiten.ActualTPS(), len(g.strokes)), x+10, y+gh-20)
	}
}

func (g *Cabinet) Layout(ow, oh int) (int, int) {
	s := ebiten.Monitor().DeviceScaleFactor()
	return int(float64(ow) * s), int(float64(oh) * s)
}

// WindowSize is the standalone window size, overridable for testing with
// STARTREK_WIN=WxH.
func WindowSize() (int, int) {
	var w, h int
	if _, err := fmt.Sscanf(os.Getenv("STARTREK_WIN"), "%dx%d", &w, &h); err == nil && w > 0 && h > 0 {
		return w, h
	}
	return 1280, 960
}
