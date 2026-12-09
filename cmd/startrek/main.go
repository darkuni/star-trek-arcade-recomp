// Command startrek runs Sega's 1982 Star Trek (Strategic Operations
// Simulator) as a native program.
//
// The game needs the original ROM set (startrek.zip); put it next to the
// program or give its path as the first argument. See package cabinet.
package main

import (
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"

	"github.com/darkuni/star-trek-arcade-recomp/cabinet"
)

func main() {
	var opt cabinet.Options
	if len(os.Args) > 1 {
		opt.ROMPath = os.Args[1]
	}
	ebiten.SetWindowTitle(cabinet.Name)
	ebiten.SetWindowSize(cabinet.WindowSize())
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetTPS(60)
	g, err := cabinet.New(opt)
	if err != nil {
		// no console on Windows: show the problem in the window
		_ = ebiten.RunGame(&errApp{err.Error()})
		os.Exit(1)
	}
	ebiten.SetFullscreen(g.Fullscreen())
	if err := ebiten.RunGame(g); err != nil && err != ebiten.Termination {
		panic(err)
	}
	g.Close()
}

type errApp struct{ msg string }

func (e *errApp) Update() error              { return nil }
func (e *errApp) Draw(s *ebiten.Image)       { ebitenutil.DebugPrintAt(s, e.msg, 20, 20) }
func (e *errApp) Layout(w, h int) (int, int) { return w, h }
