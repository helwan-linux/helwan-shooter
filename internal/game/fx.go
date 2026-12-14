// fx.go - visual effects and drawing helpers
package game

import (
	"image"
	"image/color"
	"math"
	"math/rand"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Shared palette.
var (
	colCyan  = color.RGBA{90, 220, 255, 255}
	colGold  = color.RGBA{255, 215, 90, 255}
	colWhite = color.RGBA{255, 255, 255, 255}
	colDim   = color.RGBA{150, 165, 190, 255}
	colRed   = color.RGBA{255, 95, 95, 255}
	colGreen = color.RGBA{110, 235, 140, 255}
	colPink  = color.RGBA{255, 140, 255, 255}
	colBlack = color.RGBA{0, 0, 0, 255}
	colPanel = color.RGBA{14, 20, 38, 255}
)

const (
	glyphW       = 6
	glyphH       = 16
	maxTextRunes = 120
)

// textScratch is a small off-screen image used to render the built-in debug
// font so that it can be scaled and tinted.
var textScratch *ebiten.Image

func textWidth(s string, scale float64) float64 {
	return float64(utf8.RuneCountInString(s)) * glyphW * scale
}

// drawScaledText draws s with its top-left corner at (x, y), enlarged by scale
// and tinted with c.
func drawScaledText(dst *ebiten.Image, s string, x, y, scale float64, c color.Color) {
	if s == "" {
		return
	}
	if textScratch == nil {
		textScratch = ebiten.NewImage(maxTextRunes*glyphW+8, glyphH)
	}
	runes := []rune(s)
	if len(runes) > maxTextRunes {
		runes = runes[:maxTextRunes]
		s = string(runes)
	}
	w := len(runes)*glyphW + 2
	textScratch.Clear()
	ebitenutil.DebugPrintAt(textScratch, s, 0, 0)

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(c)
	op.Filter = ebiten.FilterNearest
	sub := textScratch.SubImage(image.Rect(0, 0, w, glyphH)).(*ebiten.Image)
	dst.DrawImage(sub, op)
}

// drawTextShadow draws text with a soft dark drop shadow.
func drawTextShadow(dst *ebiten.Image, s string, x, y, scale float64, c color.RGBA) {
	drawScaledText(dst, s, x+scale, y+scale, scale, withAlpha(colBlack, 0.75))
	drawScaledText(dst, s, x, y, scale, c)
}

// drawTextCentered draws text centred horizontally on cx.
func drawTextCentered(dst *ebiten.Image, s string, cx, y, scale float64, c color.RGBA) {
	drawTextShadow(dst, s, cx-textWidth(s, scale)/2, y, scale, c)
}

// drawTextMid draws text centred both horizontally and vertically on (cx, cy).
func drawTextMid(dst *ebiten.Image, s string, cx, cy, scale float64, c color.RGBA) {
	drawScaledText(dst, s, cx-textWidth(s, scale)/2, cy-glyphH*scale/2, scale, c)
}

// fitScale returns the biggest whole-number scale (up to maxScale) at which s
// still fits inside maxWidth pixels.
func fitScale(s string, maxScale int, maxWidth float64) float64 {
	for sc := maxScale; sc > 1; sc-- {
		if textWidth(s, float64(sc)) <= maxWidth {
			return float64(sc)
		}
	}
	return 1
}

// ---------------------------------------------------------------------------
// Colour helpers
// ---------------------------------------------------------------------------

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// withAlpha returns c as a correctly premultiplied colour with opacity a (0..1).
func withAlpha(c color.RGBA, a float32) color.RGBA {
	if a < 0 {
		a = 0
	}
	if a > 1 {
		a = 1
	}
	return color.RGBA{
		R: uint8(float32(c.R) * a),
		G: uint8(float32(c.G) * a),
		B: uint8(float32(c.B) * a),
		A: uint8(255 * a),
	}
}

func lerpU8(a, b uint8, t float64) uint8 {
	return uint8(float64(a) + (float64(b)-float64(a))*t)
}

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	t = clamp01(t)
	return color.RGBA{lerpU8(a.R, b.R, t), lerpU8(a.G, b.G, t), lerpU8(a.B, b.B, t), 255}
}

func scaleColor(c color.RGBA, f float64) color.RGBA {
	return color.RGBA{
		uint8(clamp01(float64(c.R)/255*f) * 255),
		uint8(clamp01(float64(c.G)/255*f) * 255),
		uint8(clamp01(float64(c.B)/255*f) * 255),
		255,
	}
}

func easeOutCubic(x float64) float64 {
	x = clamp01(x)
	inv := 1 - x
	return 1 - inv*inv*inv
}

func targetColor(k targetKind) color.RGBA {
	switch k {
	case bonusTarget:
		return color.RGBA{255, 205, 55, 255}
	case hazardTarget:
		return color.RGBA{255, 70, 90, 255}
	case bossTarget:
		return color.RGBA{190, 110, 255, 255}
	case armoredTarget:
		return color.RGBA{240, 150, 60, 255}
	case fastTarget:
		return color.RGBA{65, 235, 205, 255}
	case ammoTarget:
		return color.RGBA{90, 180, 255, 255}
	case fadingTarget:
		return color.RGBA{190, 120, 255, 255}
	case freezeTarget:
		return color.RGBA{170, 240, 255, 255}
	case bombTarget:
		return color.RGBA{255, 120, 40, 255}
	}
	return color.RGBA{255, 235, 150, 255}
}

// ---------------------------------------------------------------------------
// Shape helpers
// ---------------------------------------------------------------------------

// drawGlow paints a soft halo around (x, y).
func drawGlow(dst *ebiten.Image, x, y, r float32, c color.RGBA, strength float32) {
	for k := 0; k < 4; k++ {
		radius := r * (1.15 + 0.32*float32(3-k))
		alpha := strength * 0.05 * float32(k+1)
		vector.DrawFilledCircle(dst, x, y, radius, withAlpha(c, alpha), true)
	}
}

// drawStar draws a five-pointed star outline with a filled centre.
func drawStar(dst *ebiten.Image, cx, cy, r float32, c color.RGBA, filled bool) {
	var px, py [5]float32
	for k := 0; k < 5; k++ {
		a := -math.Pi/2 + float64(k)*2*math.Pi/5
		px[k] = cx + float32(math.Cos(a))*r
		py[k] = cy + float32(math.Sin(a))*r
	}
	width := r * 0.22
	if width < 1.5 {
		width = 1.5
	}
	for k := 0; k < 5; k++ {
		n := (k + 2) % 5
		vector.StrokeLine(dst, px[k], py[k], px[n], py[n], width, c, true)
	}
	if filled {
		vector.DrawFilledCircle(dst, cx, cy, r*0.5, c, true)
	}
}

func drawVGradient(dst *ebiten.Image, y0, y1 int, top, bottom color.RGBA, step int) {
	h := y1 - y0
	if h <= 0 || step <= 0 {
		return
	}
	for y := y0; y < y1; y += step {
		hh := step
		if y+hh > y1 {
			hh = y1 - y
		}
		t := float64(y-y0) / float64(h)
		ebitenutil.DrawRect(dst, 0, float64(y), screenW, float64(hh), lerpColor(top, bottom, t))
	}
}

func drawVignette(dst *ebiten.Image, strength float32) {
	const steps = 20
	for i := 0; i < steps; i++ {
		f := 1 - float32(i)/steps
		col := withAlpha(colBlack, strength*f*f)
		off := float64(i * 4)
		ebitenutil.DrawRect(dst, 0, off, screenW, 4, col)
		ebitenutil.DrawRect(dst, 0, screenH-off-4, screenW, 4, col)
		ebitenutil.DrawRect(dst, off, 0, 4, screenH, col)
		ebitenutil.DrawRect(dst, screenW-off-4, 0, 4, screenH, col)
	}
}

// ---------------------------------------------------------------------------
// Effect state
// ---------------------------------------------------------------------------

type ambientDot struct {
	x, y, vx, vy float32
	size, phase  float32
}

type popup struct {
	x, y  float64
	text  string
	col   color.RGBA
	age   float64
	life  float64
	scale float64
}

type fxState struct {
	t        float64
	dots     []ambientDot
	dotsFor  int
	popups   []popup
	flash    float32
	flashCol color.RGBA
	bolt     float64
	boltLife float64
	boltX    float32
}

func (fx *fxState) addPopup(x, y float64, text string, col color.RGBA, scale float64) {
	if len(fx.popups) > 40 {
		fx.popups = fx.popups[1:]
	}
	fx.popups = append(fx.popups, popup{x: x, y: y, text: text, col: col, life: 0.95, scale: scale})
}

func (fx *fxState) flashScreen(c color.RGBA, amount float32) {
	fx.flashCol = c
	if amount > fx.flash {
		fx.flash = amount
	}
}

func (fx *fxState) update(dt float64, world int) {
	fx.t += dt

	if fx.flash > 0 {
		fx.flash -= float32(dt) * 2.4
		if fx.flash < 0 {
			fx.flash = 0
		}
	}

	for i := 0; i < len(fx.popups); {
		p := &fx.popups[i]
		p.age += dt
		p.y -= 36 * dt
		if p.age >= p.life {
			fx.popups = append(fx.popups[:i], fx.popups[i+1:]...)
			continue
		}
		i++
	}

	if fx.dotsFor != world || len(fx.dots) == 0 {
		fx.initDots(world)
	}
	fx.updateDots(world)

	if world == 9 {
		fx.bolt -= dt
		if fx.bolt <= 0 {
			fx.bolt = 3 + rand.Float64()*5
			fx.boltLife = 0.22
			fx.boltX = float32(100 + rand.Intn(800))
			fx.flashScreen(color.RGBA{200, 180, 255, 255}, 0.5)
		}
		if fx.boltLife > 0 {
			fx.boltLife -= dt
		}
	}
}

func (fx *fxState) initDots(world int) {
	fx.dotsFor = world
	fx.dots = make([]ambientDot, 70)
	for i := range fx.dots {
		d := &fx.dots[i]
		d.x = rand.Float32() * screenW
		d.y = rand.Float32() * screenH
		d.phase = rand.Float32() * 6.28
		d.size = 1 + rand.Float32()*2

		switch world {
		case 1:
			d.vx = 0.4 + rand.Float32()*0.9
			d.vy = (rand.Float32() - 0.5) * 0.2
		case 2:
			d.vx = -0.8
			d.vy = 6 + rand.Float32()*5
			d.size = 6 + rand.Float32()*8
		case 3:
			d.vy = -0.3 - rand.Float32()*0.6
			d.size = 1.5 + rand.Float32()*2
		case 4:
			d.vy = 1 + rand.Float32()*1.4
			d.size = 1.5 + rand.Float32()*1.5
		case 5:
			d.vy = -1.2 - rand.Float32()*1.8
		case 6:
			d.size = 1 + rand.Float32()*2.5
		case 7:
			d.vx = (rand.Float32() - 0.5) * 2
			d.vy = 2 + rand.Float32()*3
		case 8:
			d.vx = -0.04
			d.size = 0.8 + rand.Float32()*1.6
		case 9:
			d.vx = -3
			d.vy = 9 + rand.Float32()*5
		case 10:
			d.x = float32(rand.Intn(screenW/14) * 14)
			d.vy = 3 + rand.Float32()*4
			d.size = 1 + rand.Float32()*2
		}
	}
}

func (fx *fxState) updateDots(world int) {
	for i := range fx.dots {
		d := &fx.dots[i]
		d.x += d.vx
		d.y += d.vy

		switch world {
		case 3, 4, 5:
			d.x += float32(math.Sin(fx.t*1.3+float64(d.phase))) * 0.35
		case 6:
			if rand.Intn(300) == 0 {
				d.x = rand.Float32() * screenW
				d.y = rand.Float32() * screenH
			}
			d.x += (rand.Float32() - 0.5) * 1.4
			d.y += (rand.Float32() - 0.5) * 1.4
		}

		if d.x < -20 {
			d.x = screenW + 20
		} else if d.x > screenW+20 {
			d.x = -20
		}
		if d.y < -20 {
			d.y = screenH + 20
		} else if d.y > screenH+20 {
			d.y = -20
		}
	}
}

func (fx *fxState) drawDots(dst *ebiten.Image, world int) {
	t := fx.t
	for _, d := range fx.dots {
		switch world {
		case 1:
			vector.DrawFilledCircle(dst, d.x, d.y, d.size*0.7, withAlpha(color.RGBA{255, 214, 150, 255}, 0.35), true)
		case 2:
			vector.StrokeLine(dst, d.x, d.y, d.x-d.vx*1.5, d.y-d.size, 1.2, withAlpha(color.RGBA{90, 240, 255, 255}, 0.4), false)
		case 3:
			a := float32(0.35 + 0.3*math.Sin(t*2+float64(d.phase)))
			vector.DrawFilledCircle(dst, d.x, d.y, d.size, withAlpha(color.RGBA{130, 255, 140, 255}, a), true)
		case 4:
			vector.DrawFilledCircle(dst, d.x, d.y, d.size*0.9, withAlpha(color.RGBA{235, 248, 255, 255}, 0.7), true)
		case 5:
			a := d.y / screenH
			if a < 0 {
				a = 0
			}
			if a > 1 {
				a = 1
			}
			vector.DrawFilledCircle(dst, d.x, d.y, d.size*0.8, withAlpha(color.RGBA{255, 140, 50, 255}, a*0.8), true)
		case 6:
			a := float32(0.25 + 0.5*math.Abs(math.Sin(t*6+float64(d.phase))))
			c := color.RGBA{90, 240, 255, 255}
			if d.phase > 3 {
				c = color.RGBA{200, 120, 255, 255}
			}
			vector.DrawFilledCircle(dst, d.x, d.y, d.size, withAlpha(c, a), true)
		case 7:
			vector.StrokeLine(dst, d.x, d.y, d.x-d.vx*2, d.y-d.vy*2, 1.5, withAlpha(color.RGBA{255, 160, 60, 255}, 0.6), false)
		case 8:
			a := float32(0.35 + 0.65*math.Abs(math.Sin(t*1.5+float64(d.phase))))
			vector.DrawFilledCircle(dst, d.x, d.y, d.size*0.7, withAlpha(color.RGBA{225, 240, 255, 255}, a), true)
		case 9:
			vector.StrokeLine(dst, d.x, d.y, d.x-d.vx*1.6, d.y-d.vy*1.6, 1.2, withAlpha(color.RGBA{190, 170, 255, 255}, 0.45), false)
		case 10:
			vector.StrokeLine(dst, d.x, d.y-d.size*9, d.x, d.y, 1.5, withAlpha(color.RGBA{40, 255, 110, 255}, 0.3), false)
			vector.DrawFilledCircle(dst, d.x, d.y, 1.8, withAlpha(color.RGBA{190, 255, 210, 255}, 0.9), true)
		}
	}

	if world == 9 && fx.boltLife > 0 {
		x := fx.boltX
		y := float32(0)
		for y < 440 {
			nx := x + (rand.Float32()-0.5)*60
			ny := y + 40 + rand.Float32()*30
			vector.StrokeLine(dst, x, y, nx, ny, 5, withAlpha(color.RGBA{170, 140, 255, 255}, 0.35), true)
			vector.StrokeLine(dst, x, y, nx, ny, 2, withAlpha(color.RGBA{255, 255, 255, 255}, 0.95), true)
			x, y = nx, ny
		}
	}
}

func (fx *fxState) drawPopups(dst *ebiten.Image) {
	for _, p := range fx.popups {
		prog := p.age / p.life
		a := float32(1 - prog*prog)
		sc := p.scale * (1 + 0.5*math.Max(0, 1-prog*6))
		x := p.x - textWidth(p.text, sc)/2
		drawScaledText(dst, p.text, x+1.5, p.y+1.5, sc, withAlpha(colBlack, a*0.7))
		drawScaledText(dst, p.text, x, p.y, sc, withAlpha(p.col, a))
	}
}

func (fx *fxState) drawFlash(dst *ebiten.Image) {
	if fx.flash <= 0 {
		return
	}
	ebitenutil.DrawRect(dst, 0, 0, screenW, screenH, withAlpha(fx.flashCol, fx.flash*0.55))
}
