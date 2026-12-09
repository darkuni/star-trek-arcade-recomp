package cabinet

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/darkuni/star-trek-arcade-recomp/internal/dipui"
)

// The DIP switch screen opens from the settings menu. It is a pixel screen
// (the same one the other arcade ports use), drawn over the paused game at
// a whole-number scale; Esc goes back to the menu.
type dipView struct {
	s        *dipui.Screen
	canvas   *image.RGBA
	img      *ebiten.Image
	k        float64
	ox, oy   float64
	mx, my   int
	prevKeys [4]bool
}

func (g *Cabinet) initDips() {
	if g.b == nil {
		return
	}
	if g.set.DSW1 != nil {
		g.b.DSW1 = byte(*g.set.DSW1)
	}
	if g.set.DSW2 != nil {
		g.b.DSW2 = byte(*g.set.DSW2)
	}
	s := g.b.DIPScreen()
	s.Changed = func() {
		d1, d2 := int(g.b.DSW1), int(g.b.DSW2)
		g.set.DSW1, g.set.DSW2 = &d1, &d2
		g.set.save()
	}
	g.dips = &dipView{
		s:      s,
		canvas: image.NewRGBA(image.Rect(0, 0, dipui.CanvasW, dipui.CanvasH)),
		img:    ebiten.NewImage(dipui.CanvasW, dipui.CanvasH),
	}
}

func (g *Cabinet) dipsOpen() bool { return g.dips != nil && g.dips.s.Open }

func (g *Cabinet) openDips() {
	if g.dips == nil {
		g.say("NO ROMS")
		return
	}
	g.dips.s.Open, g.dips.s.Focus = true, -1
}

func (d *dipView) canvasPos(x, y int) (int, int) {
	if d.k == 0 {
		return -1, -1
	}
	return int((float64(x) - d.ox) / d.k), int((float64(y) - d.oy) / d.k)
}

// dipInput handles the DIP screen while it is open (the game stays paused).
func (g *Cabinet) dipInput(ps padState) {
	d, s := g.dips, g.dips.s
	k := inpututil.IsKeyJustPressed
	if k(ebiten.KeyEscape) || k(ebiten.KeyTab) || ps.backEdge || ps.menuEdge {
		s.Open = false // back to the menu
		return
	}
	cx, cy := ebiten.CursorPosition()
	mx, my := d.canvasPos(cx, cy)
	if cx != d.mx || cy != d.my {
		d.mx, d.my = cx, cy
		s.Hover(mx, my)
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		s.ClickAt(mx, my)
	}
	for _, id := range inpututil.AppendJustPressedTouchIDs(nil) {
		s.ClickAt(d.canvasPos(ebiten.TouchPosition(id)))
	}
	keys := [4]bool{ps.left, ps.right, false, false}
	edge := func(i int) bool { return keys[i] && !d.prevKeys[i] }
	switch {
	case k(ebiten.KeyLeft) || k(ebiten.KeyUp) || ps.upEdge || edge(0):
		s.Move(-1)
	case k(ebiten.KeyRight) || k(ebiten.KeyDown) || ps.downEdge || edge(1):
		s.Move(1)
	}
	if k(ebiten.KeyEnter) || k(ebiten.KeySpace) || ps.okEdge {
		s.Activate()
	}
	d.prevKeys = keys
}

// drawDips draws the DIP screen over the whole window, scaled by a whole
// number, centred.
func (g *Cabinet) drawDips(screen *ebiten.Image) {
	d := g.dips
	d.s.Frames = g.ticks
	d.s.Draw(d.canvas)
	d.img.WritePixels(d.canvas.Pix)
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	k := float64(w) / dipui.CanvasW
	if ky := float64(h) / dipui.CanvasH; ky < k {
		k = ky
	}
	if k >= 1 {
		k = float64(int(k))
	}
	d.k = k
	d.ox, d.oy = (float64(w)-k*dipui.CanvasW)/2, (float64(h)-k*dipui.CanvasH)/2
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(k, k)
	op.GeoM.Translate(d.ox, d.oy)
	screen.DrawImage(d.img, op)
}
