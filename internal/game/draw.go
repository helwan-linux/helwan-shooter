// draw.go - all rendering code
package game

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type worldPal struct {
	sky, far, ground, accent color.RGBA
}

func worldPalette(world int) worldPal {
	switch world {
	case 1:
		return worldPal{color.RGBA{44, 34, 43, 255}, color.RGBA{112, 75, 65, 255}, color.RGBA{165, 112, 65, 255}, color.RGBA{255, 194, 105, 255}}
	case 2:
		return worldPal{color.RGBA{12, 18, 48, 255}, color.RGBA{27, 43, 82, 255}, color.RGBA{17, 24, 46, 255}, color.RGBA{65, 235, 230, 255}}
	case 3:
		return worldPal{color.RGBA{10, 39, 43, 255}, color.RGBA{22, 86, 67, 255}, color.RGBA{12, 48, 42, 255}, color.RGBA{115, 255, 125, 255}}
	case 4:
		return worldPal{color.RGBA{28, 53, 82, 255}, color.RGBA{80, 132, 163, 255}, color.RGBA{37, 73, 102, 255}, color.RGBA{185, 240, 255, 255}}
	case 5:
		return worldPal{color.RGBA{47, 15, 25, 255}, color.RGBA{101, 33, 35, 255}, color.RGBA{45, 22, 30, 255}, color.RGBA{255, 100, 35, 255}}
	case 6:
		return worldPal{color.RGBA{18, 12, 38, 255}, color.RGBA{60, 35, 100, 255}, color.RGBA{25, 15, 50, 255}, color.RGBA{180, 100, 255, 255}}
	case 7:
		return worldPal{color.RGBA{30, 30, 35, 255}, color.RGBA{70, 75, 85, 255}, color.RGBA{40, 42, 50, 255}, color.RGBA{255, 140, 50, 255}}
	case 8:
		return worldPal{color.RGBA{5, 8, 20, 255}, color.RGBA{20, 30, 60, 255}, color.RGBA{10, 15, 30, 255}, color.RGBA{100, 220, 255, 255}}
	case 9:
		return worldPal{color.RGBA{25, 10, 35, 255}, color.RGBA{65, 25, 85, 255}, color.RGBA{30, 12, 45, 255}, color.RGBA{255, 230, 80, 255}}
	}
	return worldPal{color.RGBA{5, 20, 10, 255}, color.RGBA{10, 70, 30, 255}, color.RGBA{8, 35, 15, 255}, color.RGBA{50, 255, 100, 255}}
}

// visualWorld is the world whose look is used for the current screen.
func (g *Game) visualWorld() int {
	if g.survivalMode {
		return 9
	}
	if g.world < 1 || g.world > worldCount {
		return 1
	}
	return g.world
}

func (g *Game) ambientWorld() int {
	switch g.screen {
	case playScreen, pauseScreen, resultScreen, gameOverScreen:
		return g.visualWorld()
	}
	return 8
}

func (g *Game) getDailyHash() string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%d", g.dailySeed)))
	return hex.EncodeToString(h[:4])
}

func truncateText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "."
}

func (g *Game) totalStars() int {
	total := 0
	for _, s := range g.save.Stars {
		total += s
	}
	return total
}

func (g *Game) worldStars(world int) int {
	total := 0
	for i := 0; i < levelsPerWorld; i++ {
		total += g.save.Stars[(world-1)*levelsPerWorld+i+1]
	}
	return total
}

// ---------------------------------------------------------------------------
// Layout helpers shared with the update code
// ---------------------------------------------------------------------------

func worldCardRect(i int) (x, y, w, h int) {
	col := i / 5
	row := i % 5
	return 40 + col*480, 100 + row*95, 440, 86
}

func levelCardRect(i int) (x, y, w, h int) {
	return 80 + (i%3)*290, 150 + (i/3)*150, 260, 120
}

func (g *Game) cursorIn(x, y, w, h int) bool {
	return g.cursorX >= x && g.cursorX <= x+w && g.cursorY >= y && g.cursorY <= y+h
}

// ---------------------------------------------------------------------------
// Main draw entry
// ---------------------------------------------------------------------------

func (g *Game) Draw(dst *ebiten.Image) {
	switch g.screen {
	case playScreen, pauseScreen, resultScreen, gameOverScreen:
		g.drawScene(dst)
	default:
		g.drawMenuBackdrop(dst)
	}

	switch g.screen {
	case nameScreen:
		g.drawNameScreen(dst)
	case menuScreen:
		g.drawMenu(dst)
	case worldScreen:
		g.drawWorlds(dst)
	case levelScreen:
		g.drawLevels(dst)
	case pauseScreen:
		ebitenutil.DrawRect(dst, 0, 0, screenW, screenH, withAlpha(colBlack, 0.6))
		g.drawPanel(dst, "PAUSED", "Take a breath, then get back in there.", colCyan)
		g.drawButton(dst, 400, 355, 200, 52, "RESUME")
		g.drawButton(dst, 400, 420, 200, 52, "MAIN MENU")
	case settingsScreen:
		g.drawSettings(dst)
	case resultScreen:
		g.drawResults(dst)
	case gameOverScreen:
		g.drawGameOver(dst)
	case achievementsScreen:
		g.drawAchievements(dst)
	case leaderboardScreen:
		g.drawLeaderboard(dst)
	}

	g.drawCrosshair(dst)
}

// drawScene renders the gameplay view into an off-screen image so that the
// whole picture can be shaken on impact.
func (g *Game) drawScene(dst *ebiten.Image) {
	if g.scene == nil {
		g.scene = ebiten.NewImage(screenW, screenH)
	}
	g.scene.Clear()
	g.drawPlaying(g.scene)

	dst.Fill(color.RGBA{4, 6, 12, 255})
	op := &ebiten.DrawImageOptions{}
	if g.screen == playScreen && g.shakeDuration > 0 {
		mag := float64(g.shakeIntensity) * math.Min(1, g.shakeDuration/0.15)
		op.GeoM.Translate((rand.Float64()*2-1)*mag, (rand.Float64()*2-1)*mag)
	}
	dst.DrawImage(g.scene, op)

	if g.screen == resultScreen || g.screen == gameOverScreen {
		ebitenutil.DrawRect(dst, 0, 0, screenW, screenH, withAlpha(colBlack, 0.55))
	}
}

// ---------------------------------------------------------------------------
// Backgrounds
// ---------------------------------------------------------------------------

func (g *Game) drawMenuBackdrop(dst *ebiten.Image) {
	t := g.fx.t
	drawVGradient(dst, 0, screenH, color.RGBA{6, 10, 24, 255}, color.RGBA{20, 34, 66, 255}, 10)
	g.fx.drawDots(dst, 8)

	const horizon = 400
	for k := -14; k <= 14; k++ {
		vector.StrokeLine(dst, 500, horizon, 500+float32(k)*110, screenH, 1, withAlpha(colCyan, 0.16), false)
	}
	for i := 0; i < 10; i++ {
		z := math.Mod(t*0.18+float64(i)/10, 1)
		y := float32(horizon + z*z*250)
		vector.StrokeLine(dst, 0, y, screenW, y, 1, withAlpha(colCyan, float32(0.05+0.3*z)), false)
	}
	ebitenutil.DrawRect(dst, 0, horizon-1, screenW, 2, withAlpha(colCyan, 0.5))
	drawVignette(dst, 0.55)
}

func (g *Game) drawWorldBackground(dst *ebiten.Image) {
	w := g.visualWorld()
	pal := worldPalette(w)
	far := pal.far
	t := g.fx.t

	drawVGradient(dst, 0, 440, scaleColor(pal.sky, 0.7), lerpColor(pal.sky, pal.accent, 0.22), 8)

	pulse := float32(0.85 + 0.15*math.Sin(t*0.8))
	drawGlow(dst, 820, 170, 70, pal.accent, pulse)
	vector.DrawFilledCircle(dst, 820, 170, 42, withAlpha(pal.accent, 0.85), true)

	drawVGradient(dst, 440, screenH, pal.ground, scaleColor(pal.ground, 0.55), 8)

	switch w {
	case 1:
		off := math.Mod(t*8, 170)
		for i := 0; i < 8; i++ {
			x := float64(i*170-40) - off
			vector.DrawFilledCircle(dst, float32(x+55), 435, 95, far, true)
		}
		off2 := math.Mod(t*14, 250)
		for i := 0; i < 5; i++ {
			ebitenutil.DrawRect(dst, float64(80+i*250)-off2, 385, 35, 75, far)
		}
	case 2:
		speed := 10.0
		off := math.Mod(t*speed, 88)
		base := int(t * speed / 88)
		for i := 0; i < 13; i++ {
			id := i + base
			h := float64(65 + (id*37)%150)
			x := float64(i*88) - off
			ebitenutil.DrawRect(dst, x, 440-h, 58, h, far)
			for wy := 455 - h; wy < 430; wy += 22 {
				if (id*7+int(wy)/22+int(t*1.5))%5 != 0 {
					ebitenutil.DrawRect(dst, x+12, wy, 7, 5, pal.accent)
					ebitenutil.DrawRect(dst, x+34, wy, 7, 5, pal.accent)
				}
			}
		}
	case 3:
		off := math.Mod(t*9, 125)
		for i := 0; i < 10; i++ {
			x := float32(float64(i*125+25) - off)
			vector.DrawFilledCircle(dst, x, 420, 52, far, true)
			ebitenutil.DrawRect(dst, float64(x)-9, 410, 18, 70, far)
			vector.DrawFilledCircle(dst, x+26, 385, 23, withAlpha(pal.accent, 0.8), true)
		}
	case 4:
		off := math.Mod(t*8, 145)
		for i := 0; i < 9; i++ {
			x := float64(i*145-20) - off
			vector.DrawFilledCircle(dst, float32(x+65), 438, 85, far, true)
		}
		for i := 0; i < 8; i++ {
			ebitenutil.DrawRect(dst, float64(i*155+15)-math.Mod(t*8, 155), 455, 95, 4, withAlpha(pal.accent, 0.8))
		}
	case 5, 9:
		off := math.Mod(t*8, 145)
		for i := 0; i < 9; i++ {
			x := float64(i*145-25) - off
			vector.DrawFilledCircle(dst, float32(x+70), 440, 88, far, true)
		}
		glow := float32(0.55 + 0.45*math.Sin(t*2))
		for i := 0; i < 7; i++ {
			x := float64(i*180+20) - math.Mod(t*10, 180)
			ebitenutil.DrawRect(dst, x, 472+float64(i%2*10), 95, 5, withAlpha(pal.accent, glow))
		}
	case 6, 8:
		off := math.Mod(t*12, 180)
		for i := 0; i < 7; i++ {
			x := float64(i*180+50) - off
			ebitenutil.DrawRect(dst, x, 360, 40, 80, far)
			ebitenutil.DrawRect(dst, x+16, 345, 8, 15, pal.accent)
		}
		if w == 8 {
			vector.DrawFilledCircle(dst, 170, 150, 58, lerpColor(far, pal.accent, 0.25), true)
			vector.StrokeCircle(dst, 170, 150, 82, 3, withAlpha(pal.accent, 0.5), true)
		}
	case 7:
		off := math.Mod(t*14, 100)
		for i := 0; i < 11; i++ {
			x := float64(i*100) - off
			ebitenutil.DrawRect(dst, x, 340, 60, 100, far)
			ebitenutil.DrawRect(dst, x+20, 320, 20, 30, pal.accent)
		}
		for k := 0; k < 6; k++ {
			a := t*0.8 + float64(k)*math.Pi/3
			c, s := float32(math.Cos(a)), float32(math.Sin(a))
			vector.StrokeLine(dst, 150-c*34, 250-s*34, 150+c*34, 250+s*34, 6, far, true)
		}
		vector.StrokeCircle(dst, 150, 250, 28, 6, far, true)
	default:
		off := math.Mod(t*14, 70)
		for i := 0; i < 16; i++ {
			x := float64(i*70) - off
			ebitenutil.DrawRect(dst, x, 350, 30, 90, far)
			ebitenutil.DrawRect(dst, x+10, 370, 10, 10, pal.accent)
		}
	}

	// horizon glow and perspective floor
	ebitenutil.DrawRect(dst, 0, 438, screenW, 3, withAlpha(pal.accent, 0.55))
	lineCol := withAlpha(pal.accent, 0.18)
	for k := -12; k <= 12; k++ {
		vector.StrokeLine(dst, 500+float32(k)*30, 440, 500+float32(k)*120, screenH-35, 1, lineCol, false)
	}
	for i := 0; i < 8; i++ {
		z := math.Mod(t*0.25+float64(i)/8, 1)
		y := float32(440 + z*z*175)
		vector.StrokeLine(dst, 0, y, screenW, y, 1, withAlpha(pal.accent, float32(0.1+0.25*z)), false)
	}

	g.fx.drawDots(dst, w)
}

// ---------------------------------------------------------------------------
// Gameplay scene
// ---------------------------------------------------------------------------

func (g *Game) findBoss() *target {
	for i := range g.targets {
		if g.targets[i].kind == bossTarget {
			return &g.targets[i]
		}
	}
	return nil
}

func (g *Game) drawPlaying(dst *ebiten.Image) {
	g.drawWorldBackground(dst)

	for _, t := range g.targets {
		g.drawTarget(dst, t)
	}

	for _, e := range g.effects {
		prog := float32(e.age / e.duration)
		col := color.RGBA{255, 235, 150, 255}
		if e.hit {
			col = color.RGBA{255, 120, 80, 255}
		}
		vector.StrokeCircle(dst, e.x, e.y, e.radius*prog, 1+3*(1-prog), withAlpha(col, 1-prog), true)
	}

	for _, p := range g.particles {
		a := float32(p.life / p.maxLife)
		vector.DrawFilledCircle(dst, p.x, p.y, p.size*(0.4+0.6*a), withAlpha(p.col, a), true)
	}

	g.fx.drawPopups(dst)

	if g.freezeLeft > 0 {
		pulse := float32(0.5 + 0.5*math.Sin(g.fx.t*6))
		ebitenutil.DrawRect(dst, 0, 103, screenW, screenH-103, withAlpha(color.RGBA{120, 210, 255, 255}, 0.10+0.05*pulse))
		drawTextCentered(dst, fmt.Sprintf("TIME FREEZE  %.1f", g.freezeLeft), 500, screenH-75, 2, color.RGBA{190, 240, 255, 255})
	}

	// urgent red border when time is running out
	if g.timer < 8 && g.freezeLeft <= 0 && g.screen == playScreen {
		p := float32(0.5 + 0.5*math.Sin(g.fx.t*10))
		c := withAlpha(colRed, 0.35*p)
		ebitenutil.DrawRect(dst, 0, 103, screenW, 6, c)
		ebitenutil.DrawRect(dst, 0, screenH-41, screenW, 6, c)
		ebitenutil.DrawRect(dst, 0, 103, 6, screenH-103, c)
		ebitenutil.DrawRect(dst, screenW-6, 103, 6, screenH-103, c)
	}

	g.drawHUD(dst)
	g.drawBanner(dst)
	drawVignette(dst, 0.5)
	g.fx.drawFlash(dst)
}

func (g *Game) drawBanner(dst *ebiten.Image) {
	now := time.Now()
	if g.message == "" || !now.Before(g.messageTill) {
		return
	}
	rem := g.messageTill.Sub(now).Seconds()
	a := float32(math.Min(1, rem/0.35))
	sc := fitScale(g.message, 2, 900)
	w := textWidth(g.message, sc)
	y := 150.0
	if g.findBoss() != nil {
		y = 158.0
	}
	ebitenutil.DrawRect(dst, (screenW-w)/2-16, y-8, w+32, glyphH*sc+16, withAlpha(colBlack, 0.38*a))
	drawTextCentered(dst, g.message, 500, y, sc, withAlpha(colGold, a))
}

func (g *Game) drawHUD(dst *ebiten.Image) {
	pal := worldPalette(g.visualWorld())
	t := g.fx.t

	ebitenutil.DrawRect(dst, 0, 0, screenW, 100, withAlpha(colPanel, 0.92))
	ebitenutil.DrawRect(dst, 0, 100, screenW, 3, withAlpha(pal.accent, 0.9))
	for _, x := range []float64{250, 500, 740} {
		ebitenutil.DrawRect(dst, x, 14, 1, 72, withAlpha(colWhite, 0.12))
	}

	// left block: stage / wave / lives
	if g.survivalMode {
		drawScaledText(dst, "SURVIVAL MODE", 24, 10, 1, colRed)
		drawTextShadow(dst, fmt.Sprintf("WAVE %02d", g.survivalWave+1), 24, 26, 3, colRed)
		drawScaledText(dst, "LIVES", 24, 80, 1, colDim)
		for i := 0; i < g.survivalLives; i++ {
			cx := float32(80 + i*20)
			vector.DrawFilledCircle(dst, cx, 88, 7, colRed, true)
			vector.StrokeCircle(dst, cx, 88, 7, 1.5, colWhite, true)
		}
	} else {
		wn := g.world - 1
		if wn < 0 || wn >= len(worldNames) {
			wn = 0
		}
		drawScaledText(dst, fmt.Sprintf("WORLD %d  %s", g.world, strings.ToUpper(worldNames[wn])), 24, 10, 1, pal.accent)
		drawTextShadow(dst, fmt.Sprintf("STAGE %02d", g.level), 24, 26, 3, colWhite)
		drawScaledText(dst, "WAVE", 24, 80, 1, colDim)
		for i := 0; i < g.wavesTotal; i++ {
			cx := float32(70 + i*18)
			if i < g.wave {
				vector.DrawFilledCircle(dst, cx, 88, 6, pal.accent, true)
			} else {
				vector.StrokeCircle(dst, cx, 88, 6, 1.5, withAlpha(colDim, 0.7), true)
			}
		}
	}

	// score and combo
	drawScaledText(dst, "SCORE", 270, 10, 1, colDim)
	drawTextShadow(dst, fmt.Sprintf("%06d", g.score), 270, 26, 3, colGold)
	mult := 1 + g.combo/4
	comboCol := colPink
	if g.combo == 0 {
		comboCol = colDim
	}
	drawScaledText(dst, fmt.Sprintf("COMBO %dx   MULT x%d", g.combo, mult), 270, 78, 1, comboCol)
	ebitenutil.DrawRect(dst, 270, 94, 210, 3, withAlpha(colWhite, 0.12))
	ebitenutil.DrawRect(dst, 270, 94, 210*float64(g.combo%4)/4, 3, colPink)

	// ammo
	drawScaledText(dst, "AMMO", 520, 10, 1, colDim)
	if g.survivalMode || g.world == 1 {
		drawTextShadow(dst, "INFINITE", 520, 32, 2, colCyan)
	} else {
		ac := colCyan
		if g.ammo <= 5 && int(t*4)%2 == 0 {
			ac = colRed
		}
		drawTextShadow(dst, fmt.Sprintf("%02d", g.ammo), 520, 26, 3, ac)
		n := g.ammo
		if n > 30 {
			n = 30
		}
		for i := 0; i < n; i++ {
			ebitenutil.DrawRect(dst, 520+float64(i)*7, 80, 5, 12, withAlpha(ac, 0.9))
		}
	}

	// time
	drawScaledText(dst, "TIME", 760, 10, 1, colDim)
	ratio := 1.0
	if g.timerMax > 0 {
		ratio = clamp01(g.timer / g.timerMax)
	}
	tc := lerpColor(colRed, colGreen, math.Min(1, ratio*2))
	if g.freezeLeft > 0 {
		tc = color.RGBA{170, 235, 255, 255}
	} else if g.timer < 8 && int(t*4)%2 == 0 {
		tc = colWhite
	}
	secs := int(math.Ceil(math.Max(0, g.timer)))
	drawTextShadow(dst, fmt.Sprintf("%02d", secs), 760, 26, 3, tc)
	ebitenutil.DrawRect(dst, 760, 82, 210, 8, withAlpha(colWhite, 0.12))
	ebitenutil.DrawRect(dst, 760, 82, 210*ratio, 8, tc)

	// boss health bar
	if b := g.findBoss(); b != nil {
		bw := 520.0
		bx := (screenW - bw) / 2
		by := 112.0
		ebitenutil.DrawRect(dst, bx-3, by-3, bw+6, 18, withAlpha(colBlack, 0.55))
		hpRatio := float64(b.hp) / float64(b.maxHP)
		fill := lerpColor(colRed, colPink, hpRatio)
		ebitenutil.DrawRect(dst, bx, by, bw*hpRatio, 12, fill)
		if b.maxHP <= 30 {
			for i := 1; i < b.maxHP; i++ {
				ebitenutil.DrawRect(dst, bx+bw*float64(i)/float64(b.maxHP), by, 1, 12, withAlpha(colBlack, 0.6))
			}
		}
		drawScaledText(dst, "BOSS", bx-36, by-2, 1, colWhite)
		if b.enraged {
			drawScaledText(dst, "ENRAGED", bx+bw+8, by-2, 1, colRed)
		}
	}

	// footer
	ebitenutil.DrawRect(dst, 0, screenH-35, screenW, 35, withAlpha(colPanel, 0.9))
	ebitenutil.DrawRect(dst, 0, screenH-35, screenW, 2, withAlpha(pal.accent, 0.5))
	acc := 0
	if g.shots > 0 {
		acc = g.hits * 100 / g.shots
	}
	drawScaledText(dst, "ESC PAUSE   F11 FULLSCREEN", 24, screenH-26, 1, colDim)
	drawTextCentered(dst, fmt.Sprintf("ACCURACY %d%%   BEST COMBO %d   PERFECT SHOTS %d", acc, g.maxCombo, g.perfects), 500, screenH-26, 1, colDim)
}

func (g *Game) drawTarget(dst *ebiten.Image, t target) {
	col := targetColor(t.kind)
	x, y := float32(t.x), float32(t.y)
	r := t.radius * float32(easeOutCubic(t.age/0.28))
	if r < 1 {
		return
	}
	tm := g.fx.t
	pulse := float32(0.5 + 0.5*math.Sin(tm*4+t.phase))

	if !t.visible {
		vector.StrokeCircle(dst, x, y, r, 1.5, withAlpha(col, 0.28), true)
		return
	}

	drawGlow(dst, x, y, r, col, 0.55+0.45*pulse)

	switch t.kind {
	case normalTarget:
		vector.DrawFilledCircle(dst, x, y, r, color.RGBA{225, 232, 240, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.72, color.RGBA{70, 155, 220, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.43, color.RGBA{235, 80, 90, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.16, color.RGBA{255, 235, 150, 255}, true)
		vector.StrokeCircle(dst, x, y, r+4+3*pulse, 1, withAlpha(col, 0.35), true)

	case bonusTarget:
		for k := 0; k < 4; k++ {
			a := tm*2 + float64(k)*math.Pi/2
			c, s := float32(math.Cos(a)), float32(math.Sin(a))
			vector.StrokeLine(dst, x+c*r*0.9, y+s*r*0.9, x+c*r*1.6, y+s*r*1.6, 2.5, withAlpha(col, 0.85), true)
		}
		vector.DrawFilledCircle(dst, x, y, r, col, true)
		vector.DrawFilledCircle(dst, x, y, r*0.55, color.RGBA{255, 245, 170, 255}, true)
		drawTextMid(dst, "+", float64(x), float64(y), 2, color.RGBA{120, 75, 0, 255})

	case hazardTarget:
		for k := 0; k < 8; k++ {
			a := -tm*1.5 + float64(k)*math.Pi/4
			c, s := float32(math.Cos(a)), float32(math.Sin(a))
			vector.StrokeLine(dst, x+c*r*0.95, y+s*r*0.95, x+c*r*(1.3+0.12*pulse), y+s*r*(1.3+0.12*pulse), 3, col, true)
		}
		vector.DrawFilledCircle(dst, x, y, r, color.RGBA{220, 55, 75, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.52, color.RGBA{80, 20, 35, 255}, true)
		vector.StrokeCircle(dst, x, y, r+3, 2, withAlpha(colRed, 0.4+0.5*pulse), true)
		drawTextMid(dst, "!", float64(x), float64(y), 2, colWhite)

	case armoredTarget:
		vector.DrawFilledCircle(dst, x, y, r, col, true)
		vector.DrawFilledCircle(dst, x, y, r*0.66, color.RGBA{90, 100, 120, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.42, color.RGBA{240, 220, 170, 255}, true)
		vector.StrokeCircle(dst, x, y, r*0.82, 3, color.RGBA{200, 205, 215, 255}, true)
		drawTextMid(dst, fmt.Sprintf("%d", t.hp), float64(x), float64(y), 2, color.RGBA{60, 45, 30, 255})

	case fastTarget:
		for k := 1; k <= 4; k++ {
			fk := float32(k)
			vector.DrawFilledCircle(dst, x-float32(t.vx)*fk*3, y-float32(t.vy)*fk*3, r*(1-0.14*fk), withAlpha(col, 0.32-0.07*fk), true)
		}
		vector.DrawFilledCircle(dst, x, y, r, col, true)
		vector.DrawFilledCircle(dst, x, y, r*0.48, color.RGBA{20, 100, 100, 255}, true)
		vector.StrokeCircle(dst, x, y, r*0.75, 2, withAlpha(colWhite, 0.7), true)

	case ammoTarget:
		vector.DrawFilledCircle(dst, x, y, r, color.RGBA{80, 175, 255, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.66, color.RGBA{210, 240, 255, 255}, true)
		vector.StrokeCircle(dst, x, y, r+3+2*pulse, 1.5, withAlpha(col, 0.5), true)
		drawTextMid(dst, "A", float64(x), float64(y), 2, color.RGBA{20, 65, 110, 255})

	case fadingTarget:
		vector.DrawFilledCircle(dst, x, y, r, color.RGBA{150, 80, 220, 255}, true)
		vector.DrawFilledCircle(dst, x, y, r*0.5, color.RGBA{210, 170, 255, 255}, true)
		for k := 0; k < 3; k++ {
			a := tm*3 + float64(k)*2.094
			vector.DrawFilledCircle(dst, x+float32(math.Cos(a))*r*1.25, y+float32(math.Sin(a))*r*1.25, 3, withAlpha(colWhite, 0.8), true)
		}

	case freezeTarget:
		vector.DrawFilledCircle(dst, x, y, r, withAlpha(col, 0.55), true)
		vector.StrokeCircle(dst, x, y, r, 2, colWhite, true)
		for k := 0; k < 3; k++ {
			a := tm*0.8 + float64(k)*math.Pi/3
			c, s := float32(math.Cos(a)), float32(math.Sin(a))
			vector.StrokeLine(dst, x-c*r*0.85, y-s*r*0.85, x+c*r*0.85, y+s*r*0.85, 2.5, colWhite, true)
		}
		vector.DrawFilledCircle(dst, x, y, r*0.2, colWhite, true)

	case bombTarget:
		vector.DrawFilledCircle(dst, x, y, r, color.RGBA{40, 35, 45, 255}, true)
		vector.StrokeCircle(dst, x, y, r, 3, col, true)
		vector.StrokeCircle(dst, x, y, r+6+4*pulse, 1.5, withAlpha(col, 0.5), true)
		vector.StrokeLine(dst, x+r*0.5, y-r*0.7, x+r*0.9, y-r*1.15, 3, color.RGBA{200, 170, 110, 255}, true)
		flick := float32(0.6 + 0.4*math.Sin(tm*30))
		vector.DrawFilledCircle(dst, x+r*0.9, y-r*1.15, 4*flick, color.RGBA{255, 220, 90, 255}, true)
		drawTextMid(dst, "BOMB", float64(x), float64(y), 1, colWhite)

	case bossTarget:
		g.drawBoss(dst, t, x, y, r, pulse)
	}

	if g.freezeLeft > 0 {
		vector.StrokeCircle(dst, x, y, r+3, 2, withAlpha(color.RGBA{190, 240, 255, 255}, 0.85), true)
	}
	if t.hitFlash > 0 {
		f := float32(math.Min(1, t.hitFlash/0.1))
		vector.DrawFilledCircle(dst, x, y, r, withAlpha(colWhite, f*0.7), true)
	}
}

func (g *Game) drawBoss(dst *ebiten.Image, t target, x, y, r, pulse float32) {
	tm := g.fx.t
	base := color.RGBA{125, 65, 190, 255}
	mid := color.RGBA{55, 35, 95, 255}
	rot := tm * 0.9
	if t.enraged {
		base = color.RGBA{190, 50, 75, 255}
		mid = color.RGBA{85, 25, 45, 255}
		rot = tm * 1.8
	}

	vector.DrawFilledCircle(dst, x, y, r, base, true)
	vector.DrawFilledCircle(dst, x, y, r*0.78, mid, true)
	for k := 0; k < 8; k++ {
		a := rot + float64(k)*math.Pi/4
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		vector.StrokeLine(dst, x+c*r*0.8, y+s*r*0.8, x+c*r*0.98, y+s*r*0.98, 9, color.RGBA{30, 20, 50, 255}, true)
	}
	vector.StrokeCircle(dst, x, y, r, 4, scaleColor(base, 1.3), true)
	vector.DrawFilledCircle(dst, x, y, r*0.55, withAlpha(color.RGBA{235, 75, 100, 255}, 0.9), true)

	core := r * 0.36 * (1 + 0.06*pulse)
	vector.DrawFilledCircle(dst, x, y, core, color.RGBA{255, 225, 120, 255}, true)
	vector.DrawFilledCircle(dst, x, y, core*0.4, color.RGBA{255, 255, 235, 255}, true)
	vector.StrokeCircle(dst, x, y, r*0.36+4, 2, withAlpha(colWhite, 0.4+0.5*pulse), true)
}

func (g *Game) overTarget() bool {
	for _, t := range g.targets {
		if !t.visible {
			continue
		}
		if math.Hypot(float64(g.cursorX)-t.x, float64(g.cursorY)-t.y) <= float64(t.radius)+3 {
			return true
		}
	}
	return false
}

func (g *Game) drawCrosshair(dst *ebiten.Image) {
	if g.screen != playScreen {
		return
	}
	x, y := float32(g.cursorX), float32(g.cursorY)
	c := colWhite
	if g.overTarget() {
		c = color.RGBA{255, 90, 90, 255}
	}
	gap := float32(5 + 7*g.kick)
	ring := 16 + gap*0.3
	vector.StrokeCircle(dst, x, y, ring, 4, withAlpha(c, 0.18), true)
	vector.StrokeCircle(dst, x, y, ring, 1.5, c, true)
	vector.StrokeLine(dst, x-gap-9, y, x-gap, y, 2.5, c, true)
	vector.StrokeLine(dst, x+gap, y, x+gap+9, y, 2.5, c, true)
	vector.StrokeLine(dst, x, y-gap-9, x, y-gap, 2.5, c, true)
	vector.StrokeLine(dst, x, y+gap, x, y+gap+9, 2.5, c, true)
	vector.DrawFilledCircle(dst, x, y, 2, colGold, true)
}

// ---------------------------------------------------------------------------
// UI building blocks
// ---------------------------------------------------------------------------

func (g *Game) drawButtonEx(dst *ebiten.Image, x, y, w, h int, label string, accent color.RGBA, enabled bool) {
	hover := enabled && g.cursorIn(x, y, w, h)
	bx, by, bw, bh := float64(x), float64(y), float64(w), float64(h)

	fill := color.RGBA{24, 34, 58, 255}
	border := withAlpha(accent, 0.8)
	if !enabled {
		fill = color.RGBA{20, 24, 34, 255}
		border = withAlpha(colDim, 0.35)
	}
	if hover {
		fill = lerpColor(fill, accent, 0.35)
		ebitenutil.DrawRect(dst, bx-3, by-3, bw+6, bh+6, withAlpha(accent, 0.22))
		border = accent
	}
	ebitenutil.DrawRect(dst, bx, by, bw, bh, fill)
	ebitenutil.DrawRect(dst, bx, by, bw, bh*0.45, withAlpha(colWhite, 0.05))
	ebitenutil.DrawRect(dst, bx, by, bw, 2, border)
	ebitenutil.DrawRect(dst, bx, by+bh-2, bw, 2, withAlpha(accent, 0.3))
	ebitenutil.DrawRect(dst, bx, by, 4, bh, border)

	sc := fitScale(label, 2, bw-28)
	tcol := colWhite
	if !enabled {
		tcol = colDim
	}
	drawTextMid(dst, label, bx+bw/2+1, by+bh/2+1, sc, withAlpha(colBlack, 0.6))
	drawTextMid(dst, label, bx+bw/2, by+bh/2, sc, tcol)
}

func (g *Game) drawButton(dst *ebiten.Image, x, y, w, h int, label string) {
	g.drawButtonEx(dst, x, y, w, h, label, colCyan, true)
}

func drawPanelFrame(dst *ebiten.Image, x, y, w, h float64, accent color.RGBA) {
	ebitenutil.DrawRect(dst, x-3, y-3, w+6, h+6, withAlpha(accent, 0.18))
	ebitenutil.DrawRect(dst, x, y, w, h, withAlpha(colPanel, 0.96))
	ebitenutil.DrawRect(dst, x, y, w, 3, accent)
	for _, cx := range []float64{x, x + w - 22} {
		ebitenutil.DrawRect(dst, cx, y+h-3, 22, 3, accent)
	}
	ebitenutil.DrawRect(dst, x, y+h-22, 3, 22, accent)
	ebitenutil.DrawRect(dst, x+w-3, y+h-22, 3, 22, accent)
}

func (g *Game) drawPanel(dst *ebiten.Image, title, subtitle string, accent color.RGBA) {
	drawPanelFrame(dst, 190, 185, 620, 370, accent)
	drawTextCentered(dst, title, 500, 205, fitScale(title, 3, 560), accent)
	if subtitle != "" {
		drawTextCentered(dst, subtitle, 500, 268, fitScale(subtitle, 2, 560), colWhite)
	}
}

func (g *Game) drawEmblem(dst *ebiten.Image, cx, cy, r float32) {
	t := g.fx.t
	vector.StrokeCircle(dst, cx, cy, r, 3, withAlpha(colCyan, 0.8), true)
	vector.StrokeCircle(dst, cx, cy, r*0.62, 2, withAlpha(colCyan, 0.5), true)
	vector.StrokeCircle(dst, cx, cy, r*0.25, 2, withAlpha(colGold, 0.8), true)
	vector.DrawFilledCircle(dst, cx, cy, 3, colRed, true)
	for k := 0; k < 4; k++ {
		a := t*0.7 + float64(k)*math.Pi/2
		c, s := float32(math.Cos(a)), float32(math.Sin(a))
		vector.StrokeLine(dst, cx+c*r*0.3, cy+s*r*0.3, cx+c*r*1.25, cy+s*r*1.25, 2.5, withAlpha(colCyan, 0.7), true)
	}
}

func (g *Game) drawTitle(dst *ebiten.Image, y float64) {
	t := g.fx.t
	title := "HELWAN SHOOTER"
	sc := 5.0
	x := (screenW - textWidth(title, sc)) / 2
	glow := float32(0.5 + 0.5*math.Sin(t*2))
	for _, o := range [][2]float64{{-3, 0}, {3, 0}, {0, -3}, {0, 3}} {
		drawScaledText(dst, title, x+o[0], y+o[1], sc, withAlpha(colCyan, 0.10+0.10*glow))
	}
	c := lerpColor(colCyan, colWhite, 0.5+0.5*math.Sin(t*1.5))
	drawTextShadow(dst, title, x, y, sc, c)
}

func (g *Game) drawMenu(dst *ebiten.Image) {
	g.drawTitle(dst, 36)
	drawTextCentered(dst, "COMPETITIVE EDITION", 500, 122, 2, colGold)
	if g.playerData.PlayerName != "" {
		drawTextCentered(dst, "PLAYER  "+strings.ToUpper(g.playerData.PlayerName), 500, 164, 1, colCyan)
	}

	play := "PLAY CAMPAIGN"
	if g.save.UnlockedLevel > 1 {
		play = "CONTINUE"
	}
	g.drawButton(dst, 400, 190, 200, 45, play)
	g.drawButton(dst, 400, 245, 200, 45, "LEVEL SELECT")
	g.drawButtonEx(dst, 400, 300, 200, 45, "SURVIVAL MODE", colRed, true)
	g.drawButton(dst, 400, 355, 200, 45, "LEADERBOARD")
	g.drawButton(dst, 400, 410, 200, 45, "ACHIEVEMENTS")
	g.drawButton(dst, 400, 465, 200, 45, "SETTINGS")
	g.drawButtonEx(dst, 400, 520, 200, 38, "CHANGE PLAYER", colDim, true)

	g.drawEmblem(dst, 160, 330, 72)
	g.drawEmblem(dst, 840, 330, 72)

	drawTextCentered(dst, fmt.Sprintf("STAGE %d / %d      STARS %d / %d", g.save.UnlockedLevel, totalLevels, g.totalStars(), totalLevels*3), 500, 574, 1, colGold)
	drawTextCentered(dst, fmt.Sprintf("DAILY SEED  %s", g.getDailyHash()), 500, 594, 1, color.RGBA{140, 200, 160, 255})
	drawTextCentered(dst, "LEFT CLICK: SHOOT    ESC: PAUSE / BACK    F11: FULLSCREEN", 500, 618, 1, colDim)
}

func (g *Game) drawNameScreen(dst *ebiten.Image) {
	g.drawTitle(dst, 60)
	drawTextCentered(dst, "ENTER YOUR PLAYER NAME", 500, 170, 2, colWhite)
	drawTextCentered(dst, "Existing names load their saved campaign.", 500, 212, 1, colDim)
	drawTextCentered(dst, "New names start a separate profile.", 500, 232, 1, colDim)

	ebitenutil.DrawRect(dst, 297, 292, 406, 64, withAlpha(colCyan, 0.15))
	ebitenutil.DrawRect(dst, 300, 295, 400, 58, color.RGBA{24, 34, 58, 255})
	ebitenutil.DrawRect(dst, 300, 295, 400, 2, colCyan)
	if g.playerNameInput == "" {
		drawTextMid(dst, "Type name here...", 500, 324, 2, withAlpha(colDim, 0.6))
	} else {
		shown := g.playerNameInput
		if int(g.fx.t*2)%2 == 0 {
			shown += "_"
		}
		drawTextMid(dst, shown, 500, 324, 2, colWhite)
	}
	g.drawButton(dst, 400, 390, 200, 52, "CONTINUE")
	if g.playerData.PlayerName != "" {
		drawTextCentered(dst, fmt.Sprintf("LAST PLAYER: %s", g.playerData.PlayerName), 500, 470, 1, colCyan)
	}
	drawTextCentered(dst, "TYPE NAME, THEN PRESS ENTER   |   BACKSPACE: DELETE", 500, 530, 1, colDim)
	if time.Now().Before(g.messageTill) && g.message != "" {
		drawTextCentered(dst, g.message, 500, 570, 2, color.RGBA{255, 150, 130, 255})
	}
}

func drawMiniWorld(dst *ebiten.Image, x, y, w, h float64, pal worldPal, dim float32) {
	steps := int(h / 4)
	for i := 0; i < steps; i++ {
		tt := float64(i) / float64(steps)
		ebitenutil.DrawRect(dst, x, y+float64(i)*4, w, 4, lerpColor(scaleColor(pal.sky, 0.8), lerpColor(pal.sky, pal.accent, 0.3), tt))
	}
	ebitenutil.DrawRect(dst, x, y+h*0.7, w, h*0.3, pal.ground)
	ebitenutil.DrawRect(dst, x+w*0.1, y+h*0.45, w*0.18, h*0.25, pal.far)
	ebitenutil.DrawRect(dst, x+w*0.38, y+h*0.35, w*0.14, h*0.35, pal.far)
	ebitenutil.DrawRect(dst, x+w*0.6, y+h*0.5, w*0.16, h*0.2, pal.far)
	vector.DrawFilledCircle(dst, float32(x+w*0.82), float32(y+h*0.28), float32(h*0.14), withAlpha(pal.accent, 0.9), true)
	ebitenutil.DrawRect(dst, x, y, w, 2, withAlpha(pal.accent, 0.9))
	if dim > 0 {
		ebitenutil.DrawRect(dst, x, y, w, h, withAlpha(colBlack, dim))
	}
}

func (g *Game) drawWorlds(dst *ebiten.Image) {
	drawTextCentered(dst, "CHOOSE YOUR WORLD", 500, 36, 3, colWhite)

	for i := 0; i < worldCount; i++ {
		x, y, w, h := worldCardRect(i)
		pal := worldPalette(i + 1)
		unlocked := g.save.UnlockedLevel >= i*levelsPerWorld+1
		hover := unlocked && g.cursorIn(x, y, w, h)
		fx, fy, fw, fh := float64(x), float64(y), float64(w), float64(h)

		if hover {
			ebitenutil.DrawRect(dst, fx-3, fy-3, fw+6, fh+6, withAlpha(pal.accent, 0.3))
		}
		bg := color.RGBA{20, 28, 48, 255}
		if hover {
			bg = lerpColor(bg, pal.accent, 0.16)
		}
		ebitenutil.DrawRect(dst, fx, fy, fw, fh, bg)
		ebitenutil.DrawRect(dst, fx, fy, 6, fh, withAlpha(pal.accent, 0.9))
		ebitenutil.DrawRect(dst, fx, fy+fh-2, fw, 2, withAlpha(pal.accent, 0.3))

		var dim float32
		if !unlocked {
			dim = 0.6
		}
		drawMiniWorld(dst, fx+fw-102, fy+12, 90, fh-24, pal, dim)

		numCol := pal.accent
		nameCol := colWhite
		if !unlocked {
			numCol = colDim
			nameCol = colDim
		}
		drawTextShadow(dst, fmt.Sprintf("%02d", i+1), fx+18, fy+14, 3, numCol)
		name := strings.ToUpper(worldNames[i])
		drawTextShadow(dst, name, fx+76, fy+12, fitScale(name, 2, 250), nameCol)
		drawScaledText(dst, truncateText(worldDescriptions[i], 41), fx+76, fy+40, 1, colDim)

		if unlocked {
			stars := g.worldStars(i + 1)
			drawScaledText(dst, fmt.Sprintf("STARS %d/%d", stars, levelsPerWorld*3), fx+76, fy+62, 1, colGold)
			ebitenutil.DrawRect(dst, fx+160, fy+67, 150, 5, withAlpha(colWhite, 0.12))
			ebitenutil.DrawRect(dst, fx+160, fy+67, 150*float64(stars)/float64(levelsPerWorld*3), 5, colGold)
		} else {
			drawScaledText(dst, fmt.Sprintf("LOCKED - CLEAR STAGE %d", i*levelsPerWorld), fx+76, fy+62, 1, colRed)
		}
	}

	g.drawButton(dst, 40, 590, 150, 40, "BACK")
}

func (g *Game) drawLevels(dst *ebiten.Image) {
	wn := g.world - 1
	if wn < 0 || wn >= worldCount {
		wn = 0
	}
	pal := worldPalette(wn + 1)
	drawTextCentered(dst, fmt.Sprintf("WORLD %d", wn+1), 500, 30, 2, pal.accent)
	name := strings.ToUpper(worldNames[wn])
	drawTextCentered(dst, name, 500, 60, fitScale(name, 4, 900), colWhite)

	for i := 0; i < levelsPerWorld; i++ {
		level := wn*levelsPerWorld + i + 1
		x, y, w, h := levelCardRect(i)
		fx, fy, fw, fh := float64(x), float64(y), float64(w), float64(h)
		unlocked := level <= g.save.UnlockedLevel
		hover := unlocked && g.cursorIn(x, y, w, h)
		isBoss := i == levelsPerWorld-1

		accent := pal.accent
		if isBoss {
			accent = colRed
		}
		if hover {
			ebitenutil.DrawRect(dst, fx-3, fy-3, fw+6, fh+6, withAlpha(accent, 0.3))
		}
		bg := color.RGBA{20, 28, 48, 255}
		if hover {
			bg = lerpColor(bg, accent, 0.16)
		}
		ebitenutil.DrawRect(dst, fx, fy, fw, fh, bg)
		ebitenutil.DrawRect(dst, fx, fy, fw, 3, withAlpha(accent, 0.9))
		ebitenutil.DrawRect(dst, fx, fy+fh-2, fw, 2, withAlpha(accent, 0.3))

		tc := colWhite
		if !unlocked {
			tc = colDim
		}
		drawTextShadow(dst, fmt.Sprintf("STAGE %02d", level), fx+16, fy+14, 2, tc)
		if isBoss {
			drawTextShadow(dst, "BOSS", fx+fw-16-textWidth("BOSS", 2), fy+14, 2, colRed)
		}

		stars := g.save.Stars[level]
		for k := 0; k < 3; k++ {
			sc := withAlpha(colDim, 0.45)
			filled := false
			if k < stars {
				sc = colGold
				filled = true
			}
			drawStar(dst, float32(fx+40+float64(k)*38), float32(fy+68), 14, sc, filled)
		}
		if unlocked {
			drawScaledText(dst, fmt.Sprintf("BEST %06d", g.save.BestScores[level]), fx+16, fy+94, 1, colGold)
		} else {
			ebitenutil.DrawRect(dst, fx, fy, fw, fh, withAlpha(colBlack, 0.5))
			drawTextMid(dst, "LOCKED", fx+fw/2, fy+fh/2+6, 2, colRed)
		}
	}

	drawTextCentered(dst, worldDescriptions[wn], 500, 470, 2, colDim)
	g.drawButton(dst, 40, 590, 150, 40, "WORLDS")
}

func (g *Game) drawResults(dst *ebiten.Image) {
	age := g.fx.t - g.resultStart
	title := "STAGE CLEARED!"
	if g.level%levelsPerWorld == 0 {
		title = "BOSS DEFEATED!"
	}
	drawPanelFrame(dst, 190, 185, 620, 370, colGold)
	drawTextCentered(dst, title, 500, 205, 3, colGold)

	for k := 0; k < 3; k++ {
		cx := float32(420 + k*80)
		appear := easeOutCubic((age - 0.3 - float64(k)*0.3) / 0.25)
		if k < g.lastStars {
			if appear > 0 {
				drawGlow(dst, cx, 282, float32(24*appear), colGold, 0.8)
				drawStar(dst, cx, 282, float32(24*appear), colGold, true)
			} else {
				drawStar(dst, cx, 282, 24, withAlpha(colDim, 0.35), false)
			}
		} else {
			drawStar(dst, cx, 282, 24, withAlpha(colDim, 0.35), false)
		}
	}

	shown := int(float64(g.score) * clamp01(age/0.8))
	drawTextCentered(dst, fmt.Sprintf("SCORE %d", shown), 500, 316, 2, colWhite)
	extra := ""
	if g.newBest {
		extra = "   NEW BEST!"
	}
	drawTextCentered(dst, fmt.Sprintf("ACCURACY %d%%    TIME BONUS +%d    MAX COMBO %d%s", g.lastAccuracy, g.timeBonus, g.maxCombo, extra), 500, 352, 1, colDim)

	if g.level < totalLevels {
		g.drawButton(dst, 400, 378, 200, 48, "NEXT STAGE")
	} else {
		g.drawButtonEx(dst, 400, 378, 200, 48, "CAMPAIGN COMPLETE", colGold, true)
	}
	g.drawButton(dst, 400, 434, 200, 48, "LEVEL SELECT")
	g.drawButton(dst, 400, 490, 200, 48, "MAIN MENU")
}

var gameOverTips = []string{
	"Hit the center of a target for a PERFECT bonus.",
	"Never shoot red hazards - clear the others and they vanish.",
	"Shoot the blue A targets to refill your ammunition.",
	"Bombs wipe out every target around them. Use them!",
	"Bosses only take damage on the glowing core.",
	"Keep your combo alive to multiply your score.",
	"Snowflake targets freeze time for a few seconds.",
}

func (g *Game) drawGameOver(dst *ebiten.Image) {
	drawPanelFrame(dst, 190, 185, 620, 370, colRed)
	drawTextCentered(dst, "GAME OVER", 500, 205, 4, colRed)
	if g.gameOverReason != "" {
		drawTextCentered(dst, g.gameOverReason, 500, 268, 2, colWhite)
	}
	acc := 0
	if g.shots > 0 {
		acc = g.hits * 100 / g.shots
	}
	drawTextCentered(dst, fmt.Sprintf("SCORE %d     ACCURACY %d%%     BEST COMBO %d", g.score, acc, g.maxCombo), 500, 310, 1, colGold)
	tip := gameOverTips[(g.level+g.shots)%len(gameOverTips)]
	drawTextCentered(dst, "TIP: "+tip, 500, 332, 1, colDim)
	g.drawButton(dst, 400, 360, 200, 52, "RETRY")
	g.drawButton(dst, 400, 425, 200, 52, "MAIN MENU")
}

func (g *Game) drawSettings(dst *ebiten.Image) {
	drawTextCentered(dst, "SETTINGS & STATISTICS", 500, 70, 3, colWhite)

	sound := "SOUND: ON"
	if g.muted {
		sound = "SOUND: OFF"
	}
	g.drawButton(dst, 400, 200, 200, 52, sound)
	fs := "FULLSCREEN: OFF"
	if ebiten.IsFullscreen() {
		fs = "FULLSCREEN: ON"
	}
	g.drawButton(dst, 400, 265, 200, 52, fs)

	accuracy := 0
	if g.save.TotalShots > 0 {
		accuracy = g.save.TotalHits * 100 / g.save.TotalShots
	}
	drawTextCentered(dst, fmt.Sprintf("TOTAL SHOTS: %d", g.save.TotalShots), 500, 350, 2, color.RGBA{190, 210, 230, 255})
	drawTextCentered(dst, fmt.Sprintf("TOTAL HITS: %d", g.save.TotalHits), 500, 385, 2, color.RGBA{190, 210, 230, 255})
	drawTextCentered(dst, fmt.Sprintf("OVERALL ACCURACY: %d%%", accuracy), 500, 420, 2, color.RGBA{190, 210, 230, 255})
	g.drawButton(dst, 400, 500, 200, 52, "BACK")
}

func (g *Game) drawAchievements(dst *ebiten.Image) {
	unlockedCount := 0
	for _, a := range achievementDefs {
		if g.save.Achievements[a.id] {
			unlockedCount++
		}
	}
	drawTextCentered(dst, "ACHIEVEMENTS", 500, 30, 3, colWhite)
	drawTextCentered(dst, fmt.Sprintf("UNLOCKED %d / %d", unlockedCount, len(achievementDefs)), 500, 80, 1, colGold)

	for i, a := range achievementDefs {
		y := 104 + float64(i)*44
		done := g.save.Achievements[a.id]
		bg := color.RGBA{20, 28, 48, 255}
		edge := withAlpha(colDim, 0.35)
		tc := colDim
		if done {
			bg = color.RGBA{36, 40, 52, 255}
			edge = colGold
			tc = colWhite
		}
		ebitenutil.DrawRect(dst, 200, y, 600, 38, bg)
		ebitenutil.DrawRect(dst, 200, y, 4, 38, edge)
		cx, cy := float32(228), float32(y+19)
		if done {
			vector.DrawFilledCircle(dst, cx, cy, 11, colGold, true)
			drawTextMid(dst, "OK", float64(cx), float64(cy), 1, color.RGBA{80, 50, 0, 255})
		} else {
			vector.StrokeCircle(dst, cx, cy, 11, 2, withAlpha(colDim, 0.6), true)
		}
		drawScaledText(dst, strings.ToUpper(a.title), 254, y+4, 2, tc)
		drawScaledText(dst, a.desc, 254, y+24, 1, colDim)
	}
	g.drawButton(dst, 400, 510, 200, 45, "BACK")
}

func (g *Game) drawLeaderboard(dst *ebiten.Image) {
	drawTextCentered(dst, "LOCAL LEADERBOARD - TOP 10", 500, 40, 3, colWhite)
	if len(g.localLeaderboard) == 0 {
		drawTextCentered(dst, "No scores recorded yet. Finish a level to appear here.", 500, 160, 2, colDim)
	}
	me := strings.ToLower(strings.TrimSpace(g.playerData.PlayerName))
	for i, entry := range g.localLeaderboard {
		if i >= maxLeaderboardEntries {
			break
		}
		y := 110 + float64(i)*38
		mine := strings.ToLower(strings.TrimSpace(entry.Name)) == me && me != ""
		bg := color.RGBA{20, 28, 48, 255}
		if mine {
			bg = color.RGBA{34, 56, 84, 255}
		}
		ebitenutil.DrawRect(dst, 200, y, 600, 32, bg)
		rc := colWhite
		switch i {
		case 0:
			rc = colGold
		case 1:
			rc = color.RGBA{200, 210, 225, 255}
		case 2:
			rc = color.RGBA{220, 150, 90, 255}
		}
		ebitenutil.DrawRect(dst, 200, y, 4, 32, rc)
		drawTextShadow(dst, fmt.Sprintf("%2d", i+1), 216, y+8, 2, rc)
		drawTextShadow(dst, truncateText(entry.Name, 20), 270, y+8, 2, colWhite)
		score := fmt.Sprintf("%d PTS", entry.Score)
		drawTextShadow(dst, score, 784-textWidth(score, 2), y+8, 2, colGold)
	}
	g.drawButton(dst, 400, 510, 200, 45, "BACK")
}
