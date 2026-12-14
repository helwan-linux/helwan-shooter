// game.go
package game

import (
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	screenW        = 1000
	screenH        = 650
	worldCount     = 10
	levelsPerWorld = 5
	totalLevels    = worldCount * levelsPerWorld
)

type gameScreen int

const (
	menuScreen gameScreen = iota
	worldScreen
	levelScreen
	playScreen
	pauseScreen
	settingsScreen
	resultScreen
	gameOverScreen
	survivalScreen
	achievementsScreen
	leaderboardScreen
	nameScreen
)

type targetKind int

const (
	normalTarget targetKind = iota
	bonusTarget
	hazardTarget
	bossTarget
	armoredTarget
	fastTarget
	ammoTarget
	fadingTarget
	freezeTarget
	bombTarget
)

type target struct {
	x, y      float64
	vx, vy    float64
	radius    float32
	kind      targetKind
	hp, maxHP int
	visible   bool
	phase     float64
	age       float64 // seconds since the target appeared
	hitFlash  float64 // short white flash after taking damage
	aux       float64 // world-specific behaviour timer
	enraged   bool    // bosses only
	stage     int     // bosses only: reinforcement stages already triggered
}

type impactEffect struct {
	x, y     float32
	age      float64
	duration float64
	radius   float32
	hit      bool
}

type particle struct {
	x, y    float32
	vx, vy  float32
	col     color.RGBA
	life    float64
	maxLife float64
	size    float32
}

type saveData struct {
	UnlockedLevel int             `json:"unlocked_level"`
	Stars         map[int]int     `json:"stars"`
	BestScores    map[int]int     `json:"best_scores"`
	TotalShots    int             `json:"total_shots"`
	TotalHits     int             `json:"total_hits"`
	Sound         bool            `json:"sound"`
	Achievements  map[string]bool `json:"achievements"`
}

type LevelConfigJSON struct {
	Level       int      `json:"level"`
	Speed       float64  `json:"speed"`
	Waves       int      `json:"waves"`
	TargetTypes []string `json:"target_types"`
	IsBoss      bool     `json:"is_boss"`
	BossHP      int      `json:"boss_hp"`
}

type WorldConfigJSON struct {
	WorldID        int               `json:"world_id"`
	WorldName      string            `json:"world_name"`
	Description    string            `json:"description"`
	Ammo           int               `json:"ammo"`
	Timer          float64           `json:"timer"`
	BackgroundType string            `json:"background_type"`
	Levels         []LevelConfigJSON `json:"levels"`
}

type LeaderboardEntry struct {
	Name  string `json:"name"`
	Score int    `json:"score"`
}

type achievementDef struct {
	id, title, desc string
}

var achievementDefs = []achievementDef{
	{"score_1k", "High Roller", "Score 1,000+ points in a single run"},
	{"combo_5", "Combo Master", "Reach a 5x combo"},
	{"combo_15", "Unstoppable", "Reach a 15x combo"},
	{"perfect_5", "Dead Eye", "Land 5 perfect center shots in one run"},
	{"boss_1", "Giant Slayer", "Defeat your first boss"},
	{"three_stars", "Perfectionist", "Earn 3 stars on any stage"},
	{"survivor", "Last One Standing", "Score 2,500+ points in Survival Mode"},
	{"world_5", "Veteran", "Clear World 5 and enter the Quantum Lab"},
	{"matrix_beat", "Transcendent", "Beat The Matrix"},
}

type Game struct {
	screen gameScreen
	save   saveData

	level        int
	world        int
	wave         int
	wavesTotal   int
	mouseWasDown bool
	clickPressed bool
	clickX       int
	clickY       int

	score         int
	shots         int
	hits          int
	ammo          int
	combo         int
	maxCombo      int
	perfects      int
	survivalMode  bool
	survivalLives int
	survivalWave  int
	dailySeed     int64

	timer           float64
	timerMax        float64
	freezeLeft      float64
	pendingMinions  int
	timeBonus       int
	lastStars       int
	lastAccuracy    int
	newBest         bool
	resultStart     float64
	gameOverReason  string
	kick            float64
	lastTick        time.Time
	currentWorldCfg WorldConfigJSON
	currentLevelCfg LevelConfigJSON

	targets   []target
	effects   []impactEffect
	particles []particle

	fx    fxState
	scene *ebiten.Image

	shakeDuration  float64
	shakeIntensity float32

	muted            bool
	cursorX          int
	cursorY          int
	message          string
	messageTill      time.Time
	audioContext     *audio.Context
	musicPlayer      *audio.Player
	bossPlayer       *audio.Player
	sfx              []*audio.Player
	localLeaderboard []LeaderboardEntry
	playerData       PlayerData
	playerNameInput  string
}

var worldNames = []string{
	"Desert Training",
	"Neon City",
	"Alien Jungle",
	"Frozen Base",
	"Volcano Fortress",
	"Quantum Lab",
	"Cyber Factory",
	"Deep Space",
	"Quantum Storm",
	"The Matrix",
}

var worldDescriptions = []string{
	"Warm-up range. Infinite ammo.",
	"Neon skyline. Fast, armored targets.",
	"Targets fade in and out of sight.",
	"Slippery targets and scarce ammo.",
	"Stealth targets and a fiery boss.",
	"Targets blink and teleport.",
	"Armored machines and bombs.",
	"Zero-g drift. Hazards everywhere.",
	"Lightning storm. Rapid shifts.",
	"The ultimate transcendent core.",
}

func New() *Game {
	ebiten.SetTPS(60)
	ebiten.SetVsyncEnabled(true)

	g := &Game{
		screen:           nameScreen,
		save:             newSaveData(),
		playerData:       defaultPlayerData(),
		localLeaderboard: make([]LeaderboardEntry, 0),
	}

	g.initAudio()
	g.loadPlayerData()
	g.initDailySeed()
	return g
}

func (g *Game) initDailySeed() {
	y, m, d := time.Now().Date()
	g.dailySeed = int64(y)*10000 + int64(m)*100 + int64(d)
}

func (g *Game) loadWorldConfig(worldNum int) {
	if worldNum < 1 || worldNum > worldCount {
		worldNum = 1
	}

	filename := fmt.Sprintf("world_%d.json", worldNum)
	candidates := []string{
		filepath.Join("worlds", filename),
		filepath.Join("..", "..", "worlds", filename),
	}

	// Also search relative to the executable so launching from a desktop
	// shortcut does not depend on the current working directory.
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "worlds", filename),
			filepath.Join(exeDir, "..", "share", "helwan-shooter", "worlds", filename),
			filepath.Join(exeDir, "..", "..", "share", "helwan-shooter", "worlds", filename),
		)
	}

	loaded := false
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		var cfg WorldConfigJSON
		if err := json.Unmarshal(data, &cfg); err != nil {
			continue
		}
		if cfg.WorldID != 0 && cfg.WorldID != worldNum {
			continue
		}
		if cfg.Timer <= 0 || len(cfg.Levels) == 0 {
			continue
		}

		g.currentWorldCfg = cfg
		loaded = true
		break
	}

	if loaded {
		return
	}

	// Safe fallback: the game remains playable even when world JSON files
	// are missing or cannot be read from the installation directory.
	g.currentWorldCfg = WorldConfigJSON{
		WorldID:        worldNum,
		WorldName:      worldNames[worldNum-1],
		Description:    worldDescriptions[worldNum-1],
		Ammo:           30,
		Timer:          45.0,
		BackgroundType: "default",
		Levels: []LevelConfigJSON{
			{Level: (worldNum-1)*levelsPerWorld + 1, Speed: 2.5, Waves: 3, TargetTypes: []string{"normal"}},
			{Level: (worldNum-1)*levelsPerWorld + 2, Speed: 3.0, Waves: 3, TargetTypes: []string{"normal", "fast"}},
			{Level: (worldNum-1)*levelsPerWorld + 3, Speed: 3.5, Waves: 4, TargetTypes: []string{"normal", "armored"}},
			{Level: (worldNum-1)*levelsPerWorld + 4, Speed: 4.0, Waves: 4, TargetTypes: []string{"bonus", "fast"}},
			{Level: (worldNum-1)*levelsPerWorld + 5, Speed: 4.5, Waves: 1, TargetTypes: []string{"boss"}, IsBoss: true, BossHP: 10},
		},
	}
}

func (g *Game) savePath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(configDir, "HelwanShooter", "progress.json")
}

func newSaveData() saveData {
	return saveData{
		UnlockedLevel: 1,
		Stars:         make(map[int]int),
		BestScores:    make(map[int]int),
		Sound:         true,
		Achievements:  make(map[string]bool),
	}
}

func (g *Game) loadPlayerData() {
	data, err := LoadPlayerData()
	if err != nil {
		g.playerData = defaultPlayerData()
	} else {
		g.playerData = data
	}
	g.localLeaderboard = append([]LeaderboardEntry(nil), g.playerData.Leaderboard...)
	// Always ask which profile to open. The last name is shown as a hint,
	// not automatically selected, so another local player can sign in.
	g.playerNameInput = ""
}

func (g *Game) activatePlayer(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		g.triggerMessage("ENTER A PLAYER NAME")
		return
	}
	name = normalizePlayerName(name)
	g.playerData.PlayerName = name
	g.loadProgress()
	g.muted = !g.save.Sound
	g.localLeaderboard = append([]LeaderboardEntry(nil), g.playerData.Leaderboard...)
	g.screen = menuScreen
	g.saveProgress()
}

func (g *Game) loadProgress() {
	key := playerProfileKey(g.playerData.PlayerName)
	if saved, ok := g.playerData.Profiles[key]; ok {
		g.save = normalizeSaveData(saved)
		return
	}

	g.save = newSaveData()
	// Import the old shared progress.json once, for the first named profile,
	// so existing players do not lose their campaign progress after upgrading.
	if len(g.playerData.Profiles) == 0 {
		path := g.legacySavePath()
		if data, err := os.ReadFile(path); err == nil {
			var saved saveData
			if json.Unmarshal(data, &saved) == nil {
				g.save = normalizeSaveData(saved)
			}
		}
	}
}

func normalizeSaveData(saved saveData) saveData {
	if saved.UnlockedLevel < 1 {
		saved.UnlockedLevel = 1
	}
	if saved.UnlockedLevel > totalLevels {
		saved.UnlockedLevel = totalLevels
	}
	if saved.Stars == nil {
		saved.Stars = make(map[int]int)
	}
	if saved.BestScores == nil {
		saved.BestScores = make(map[int]int)
	}
	if saved.Achievements == nil {
		saved.Achievements = make(map[string]bool)
	}
	return saved
}

func (g *Game) legacySavePath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(configDir, "HelwanShooter", "progress.json")
}

func (g *Game) saveProgress() {
	if strings.TrimSpace(g.playerData.PlayerName) == "" {
		return
	}
	if g.playerData.Profiles == nil {
		g.playerData.Profiles = make(map[string]saveData)
	}
	g.playerData.PlayerName = normalizePlayerName(g.playerData.PlayerName)
	g.save = normalizeSaveData(g.save)
	g.playerData.Profiles[playerProfileKey(g.playerData.PlayerName)] = g.save
	g.playerData.Achievements = make(map[string]bool, len(g.save.Achievements))
	for id, unlocked := range g.save.Achievements {
		if unlocked {
			g.playerData.Achievements[id] = true
		}
	}
	if err := SavePlayerData(g.playerData); err == nil {
		g.localLeaderboard = append([]LeaderboardEntry(nil), g.playerData.Leaderboard...)
	}
}

func (g *Game) recordCurrentScore() {
	if strings.TrimSpace(g.playerData.PlayerName) == "" {
		return
	}
	if err := RecordPlayerScore(g.playerData.PlayerName, g.score); err != nil {
		return
	}
	if data, err := LoadPlayerData(); err == nil {
		g.playerData = data
		g.localLeaderboard = append([]LeaderboardEntry(nil), data.Leaderboard...)
	}
}

func (g *Game) triggerMessage(text string) {
	g.message = text
	g.messageTill = time.Now().Add(1800 * time.Millisecond)
}

func (g *Game) buttonClicked(x, y, w, h int) bool {
	return g.clickPressed &&
		g.clickX >= x && g.clickX <= x+w &&
		g.clickY >= y && g.clickY <= y+h
}

func (g *Game) updateNameScreen() {
	for _, r := range ebiten.AppendInputChars(nil) {
		if unicode.IsPrint(r) && r != '\n' && r != '\r' && len([]rune(g.playerNameInput)) < 20 {
			g.playerNameInput += string(r)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) {
		runes := []rune(g.playerNameInput)
		if len(runes) > 0 {
			g.playerNameInput = string(runes[:len(runes)-1])
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || g.buttonClicked(400, 390, 200, 52) {
		name := strings.TrimSpace(g.playerNameInput)
		if name == "" {
			g.triggerMessage("TYPE YOUR NAME FIRST")
			return
		}
		g.activatePlayer(name)
	}
}

func (g *Game) updateMenu() {
	if g.buttonClicked(400, 190, 200, 45) {
		g.startLevel(g.save.UnlockedLevel)
	} else if g.buttonClicked(400, 245, 200, 45) {
		g.screen = worldScreen
	} else if g.buttonClicked(400, 300, 200, 45) {
		g.startSurvivalMode()
	} else if g.buttonClicked(400, 355, 200, 45) {
		g.screen = leaderboardScreen
	} else if g.buttonClicked(400, 410, 200, 45) {
		g.screen = achievementsScreen
	} else if g.buttonClicked(400, 465, 200, 45) {
		g.screen = settingsScreen
	} else if g.buttonClicked(400, 520, 200, 38) {
		g.playerNameInput = ""
		g.screen = nameScreen
	}
}

func (g *Game) updatePause() {
	if g.buttonClicked(400, 355, 200, 52) {
		g.screen = playScreen
		g.lastTick = time.Now()
	} else if g.buttonClicked(400, 420, 200, 52) {
		g.screen = menuScreen
	}
}

func (g *Game) updateAchievements() {
	if g.buttonClicked(400, 510, 200, 45) {
		g.screen = menuScreen
	}
}

func (g *Game) updateLeaderboard() {
	if g.buttonClicked(400, 510, 200, 45) {
		g.screen = menuScreen
	}
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenW, screenH
}

func (g *Game) triggerScreenShake(duration float64, intensity float32) {
	if g.shakeDuration > 0 && intensity < g.shakeIntensity {
		return
	}
	g.shakeDuration = duration
	g.shakeIntensity = intensity
}

func (g *Game) spawnParticles(x, y float32, col color.RGBA, count int) {
	g.spawnParticlesEx(x, y, col, count, 4.0)
}

func (g *Game) spawnParticlesEx(x, y float32, col color.RGBA, count int, maxSpeed float64) {
	if len(g.particles) > 700 {
		return
	}
	for i := 0; i < count; i++ {
		angle := rand.Float64() * math.Pi * 2
		speed := 1.0 + rand.Float64()*maxSpeed
		life := 0.3 + rand.Float64()*0.5
		g.particles = append(g.particles, particle{
			x:       x,
			y:       y,
			vx:      float32(math.Cos(angle) * speed),
			vy:      float32(math.Sin(angle) * speed),
			col:     col,
			life:    life,
			maxLife: life,
			size:    2.0 + rand.Float32()*3.0,
		})
	}
}

// unlockAchievement marks an achievement as earned. It returns true when the
// achievement was newly unlocked.
func (g *Game) unlockAchievement(id string) bool {
	if g.save.Achievements == nil {
		g.save.Achievements = make(map[string]bool)
	}
	if g.save.Achievements[id] {
		return false
	}
	g.save.Achievements[id] = true
	for _, a := range achievementDefs {
		if a.id == id {
			g.triggerMessage("ACHIEVEMENT: " + strings.ToUpper(a.title))
			g.fx.flashScreen(colGold, 0.4)
			break
		}
	}
	return true
}

func (g *Game) checkAchievements() {
	changed := false
	if g.score >= 1000 && g.unlockAchievement("score_1k") {
		changed = true
	}
	if g.maxCombo >= 5 && g.unlockAchievement("combo_5") {
		changed = true
	}
	if g.maxCombo >= 15 && g.unlockAchievement("combo_15") {
		changed = true
	}
	if g.perfects >= 5 && g.unlockAchievement("perfect_5") {
		changed = true
	}
	if g.survivalMode && g.score >= 2500 && g.unlockAchievement("survivor") {
		changed = true
	}
	if changed {
		g.saveProgress()
	}
}

func (g *Game) startLevel(level int) {
	if level < 1 || level > totalLevels {
		return
	}

	g.survivalMode = false
	g.level = level
	g.world = (level-1)/levelsPerWorld + 1
	g.loadWorldConfig(g.world)

	idx := (level - 1) % levelsPerWorld
	if idx < len(g.currentWorldCfg.Levels) {
		g.currentLevelCfg = g.currentWorldCfg.Levels[idx]
	} else {
		g.currentLevelCfg = LevelConfigJSON{
			Level:       level,
			Speed:       3.0,
			Waves:       3,
			TargetTypes: []string{"normal"},
		}
	}

	g.resetMatchState()
	msg := fmt.Sprintf("WORLD %d - STAGE %d", g.world, idx+1)
	if g.currentLevelCfg.IsBoss {
		msg += "  -  BOSS FIGHT!"
	}
	g.message = msg
	g.messageTill = time.Now().Add(2200 * time.Millisecond)

	g.createTargets()
	g.screen = playScreen
}

func (g *Game) startSurvivalMode() {
	g.survivalMode = true
	g.survivalLives = 3
	g.survivalWave = 0
	g.level = 1
	g.world = 1
	g.loadWorldConfig(1)
	g.currentLevelCfg = LevelConfigJSON{
		Level: 99,
		Speed: 3.0,
		Waves: 999,
		TargetTypes: []string{
			"normal", "normal", "fast", "fast", "fading", "armored",
			"hazard", "hazard", "bonus", "bomb", "freeze",
		},
		IsBoss: false,
	}

	g.resetMatchState()
	g.triggerMessage("SURVIVAL: 3 LIVES - HOW LONG CAN YOU LAST?")
	g.createTargets()
	g.screen = playScreen
}

func (g *Game) resetMatchState() {
	g.score = 0
	g.shots = 0
	g.hits = 0
	g.combo = 0
	g.maxCombo = 0
	g.perfects = 0
	g.freezeLeft = 0
	g.pendingMinions = 0
	g.timeBonus = 0
	g.kick = 0
	g.shakeDuration = 0
	g.gameOverReason = ""

	g.ammo = g.currentWorldCfg.Ammo
	if g.ammo <= 0 {
		g.ammo = 30
	}

	g.timer = g.currentWorldCfg.Timer
	if g.timer <= 0 {
		g.timer = 45.0
	}

	if g.survivalMode {
		g.ammo = 999
		g.timer = 60.0
	}
	g.timerMax = g.timer

	g.lastTick = time.Now()
	g.targets = nil
	g.effects = nil
	g.particles = nil
	g.fx.popups = nil
}

func (g *Game) createTargets() {
	g.targets = nil
	g.effects = nil
	g.wave = 1
	g.wavesTotal = g.currentLevelCfg.Waves

	if g.currentLevelCfg.IsBoss {
		g.wavesTotal = 1
		hp := g.currentLevelCfg.BossHP
		if hp <= 0 {
			hp = 5
		}
		if g.world > 1 {
			// Bosses take many accurate hits, so they come with extra ammunition.
			g.ammo += hp * 2
		}
		g.targets = append(g.targets, target{
			x:       screenW / 2,
			y:       330,
			vx:      1.0 + float64(g.world)*0.18,
			vy:      0.7 + float64(g.world)*0.10,
			radius:  80,
			kind:    bossTarget,
			hp:      hp,
			maxHP:   hp,
			visible: true,
		})
		return
	}

	g.spawnTargetWave()
}

func (g *Game) spawnTargetWave() {
	g.targets = nil
	count := 3 + g.world/3 + g.wave - 1
	if g.survivalMode {
		count = 4 + g.survivalWave/2
		if count > 9 {
			count = 9
		}
	}
	speed := g.currentLevelCfg.Speed

	types := g.currentLevelCfg.TargetTypes
	if len(types) == 0 {
		types = []string{"normal"}
	}

	for i := 0; i < count; i++ {
		radius := float32(34 - g.world)
		if radius < 22 {
			radius = 22
		}

		chosen := types[i%len(types)]
		if g.survivalMode {
			chosen = types[rand.Intn(len(types))]
			if i == 0 {
				chosen = "normal"
			}
		}

		tKind := normalTarget
		switch chosen {
		case "bonus":
			tKind = bonusTarget
			radius = 23
		case "hazard":
			tKind = hazardTarget
			radius = 25
		case "armored":
			tKind = armoredTarget
			radius = 27
		case "fast":
			tKind = fastTarget
			radius = 20
		case "ammo":
			tKind = ammoTarget
			radius = 22
		case "fading":
			tKind = fadingTarget
			radius = 24
		case "freeze":
			tKind = freezeTarget
			radius = 24
		case "bomb":
			tKind = bombTarget
			radius = 26
		}

		vx := (rand.Float64()*2 - 1) * speed
		vy := (rand.Float64()*2 - 1) * speed * 0.8
		minSpeed := speed * 0.35
		if math.Abs(vx) < minSpeed {
			if vx < 0 {
				vx = -minSpeed
			} else {
				vx = minSpeed
			}
		}
		hp := 1
		if tKind == armoredTarget {
			hp = 2
		}
		if tKind == fastTarget {
			vx *= 1.35
			vy *= 1.35
		}

		var px, py float64
		for try := 0; try < 25; try++ {
			px = float64(100 + rand.Intn(screenW-200))
			py = float64(160 + rand.Intn(screenH-250))
			free := true
			for _, o := range g.targets {
				if math.Hypot(o.x-px, o.y-py) < float64(radius+o.radius)+24 {
					free = false
					break
				}
			}
			if free {
				break
			}
		}

		g.targets = append(g.targets, target{
			x:       px,
			y:       py,
			vx:      vx,
			vy:      vy,
			radius:  radius,
			kind:    tKind,
			hp:      hp,
			maxHP:   hp,
			visible: true,
			phase:   rand.Float64() * math.Pi * 2,
			aux:     1.0 + rand.Float64()*2.5,
		})
	}

	// A wave must always contain something the player can shoot.
	live := false
	for _, t := range g.targets {
		if t.kind != hazardTarget {
			live = true
			break
		}
	}
	if !live && len(g.targets) > 0 {
		g.targets[0].kind = normalTarget
		g.targets[0].radius = 24
	}
}

func (g *Game) spawnMinions(n int) {
	for i := 0; i < n; i++ {
		kind := ammoTarget
		if i%2 == 1 || g.world == 1 {
			kind = bonusTarget
		}
		g.targets = append(g.targets, target{
			x:       float64(140 + rand.Intn(screenW-280)),
			y:       float64(180 + rand.Intn(330)),
			vx:      (rand.Float64()*2 - 1) * 2.2,
			vy:      (rand.Float64()*2 - 1) * 1.8,
			radius:  24,
			kind:    kind,
			hp:      1,
			maxHP:   1,
			visible: true,
			phase:   rand.Float64() * math.Pi * 2,
		})
	}
	g.triggerMessage("REINFORCEMENT TARGETS!")
}

func (g *Game) countLive() int {
	n := 0
	for i := range g.targets {
		if g.targets[i].kind != hazardTarget {
			n++
		}
	}
	return n
}

func (g *Game) removeTarget(i int) {
	g.targets = append(g.targets[:i], g.targets[i+1:]...)
}

func (g *Game) bossSpeedScale(t *target) float64 {
	s := 1.0
	if t.enraged {
		s = 1.35
	}
	if t.maxHP > 0 {
		s += (1 - float64(t.hp)/float64(t.maxHP)) * 0.35
	}
	return s
}

func (g *Game) Update() error {
	g.syncMusic()
	g.updateSfx()

	const dt = 1.0 / 60.0
	g.fx.update(dt, g.ambientWorld())

	if g.kick > 0 {
		g.kick -= dt * 6
		if g.kick < 0 {
			g.kick = 0
		}
	}

	if g.screen == playScreen {
		ebiten.SetCursorMode(ebiten.CursorModeHidden)
	} else {
		ebiten.SetCursorMode(ebiten.CursorModeVisible)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}

	if g.shakeDuration > 0 {
		g.shakeDuration -= dt
		if g.shakeDuration <= 0 {
			g.shakeDuration = 0
			g.shakeIntensity = 0
		}
	}

	for i := 0; i < len(g.particles); {
		p := &g.particles[i]
		p.x += p.vx
		p.y += p.vy
		p.vx *= 0.985
		p.vy = p.vy*0.985 + 0.06
		p.life -= dt
		if p.life <= 0 {
			g.particles = append(g.particles[:i], g.particles[i+1:]...)
			continue
		}
		i++
	}

	for i := 0; i < len(g.effects); {
		g.effects[i].age += dt
		if g.effects[i].age >= g.effects[i].duration {
			g.effects = append(g.effects[:i], g.effects[i+1:]...)
			continue
		}
		i++
	}

	mx, my := ebiten.CursorPosition()
	g.cursorX, g.cursorY = mx, my

	down := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	g.clickPressed = down && !g.mouseWasDown
	g.clickX, g.clickY = mx, my
	g.mouseWasDown = down

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		switch g.screen {
		case nameScreen:
			return nil
		case playScreen:
			g.screen = pauseScreen
			return nil
		case pauseScreen:
			g.screen = playScreen
			g.lastTick = time.Now()
			return nil
		case menuScreen:
			return nil
		default:
			g.screen = menuScreen
			return nil
		}
	}

	switch g.screen {
	case nameScreen:
		g.updateNameScreen()
	case menuScreen:
		g.updateMenu()
	case worldScreen:
		g.updateWorlds()
	case levelScreen:
		g.updateLevels()
	case playScreen:
		g.updatePlaying()
	case pauseScreen:
		g.updatePause()
	case settingsScreen:
		g.updateSettings()
	case resultScreen:
		g.updateResults()
	case gameOverScreen:
		g.updateGameOver()
	case achievementsScreen:
		g.updateAchievements()
	case leaderboardScreen:
		g.updateLeaderboard()
	}

	return nil
}

func (g *Game) updateWorlds() {
	for i := 0; i < worldCount; i++ {
		x, y, w, h := worldCardRect(i)
		if g.buttonClicked(x, y, w, h) {
			firstLevel := i*levelsPerWorld + 1
			if g.save.UnlockedLevel >= firstLevel {
				g.world = i + 1
				g.screen = levelScreen
			}
			return
		}
	}

	if g.buttonClicked(40, 590, 150, 40) {
		g.screen = menuScreen
	}
}

func (g *Game) updateLevels() {
	for i := 0; i < levelsPerWorld; i++ {
		level := (g.world-1)*levelsPerWorld + i + 1
		x, y, w, h := levelCardRect(i)

		if g.buttonClicked(x, y, w, h) {
			if level <= g.save.UnlockedLevel {
				g.startLevel(level)
			}
			return
		}
	}

	if g.buttonClicked(40, 590, 150, 40) {
		g.screen = worldScreen
	}
}

func (g *Game) updatePlaying() {
	now := time.Now()
	dt := now.Sub(g.lastTick).Seconds()
	g.lastTick = now

	if dt > 0.1 {
		dt = 0.1
	}

	frozen := g.freezeLeft > 0
	if frozen {
		g.freezeLeft -= dt
		if g.freezeLeft < 0 {
			g.freezeLeft = 0
		}
	} else {
		g.timer -= dt
	}

	if g.pendingMinions > 0 {
		g.spawnMinions(g.pendingMinions)
		g.pendingMinions = 0
	}

	reason := ""
	switch {
	case g.survivalMode && g.survivalLives <= 0:
		reason = "NO LIVES LEFT"
	case g.timer <= 0:
		reason = "TIME IS UP!"
	case !g.survivalMode && g.world > 1 && g.ammo <= 0 && g.countLive() > 0:
		reason = "OUT OF AMMUNITION!"
	}
	if reason != "" {
		g.gameOverReason = reason
		g.fx.flashScreen(colRed, 0.6)
		g.checkAchievements()
		g.recordCurrentScore()
		g.saveProgress()
		g.screen = gameOverScreen
		return
	}

	if g.clickPressed {
		g.shoot(float64(g.clickX), float64(g.clickY))
	}

	phaseSpeed := 2.8 + float64(g.world)*0.25
	for i := range g.targets {
		t := &g.targets[i]
		t.age += dt
		if t.hitFlash > 0 {
			t.hitFlash -= dt
		}
		t.phase += dt * phaseSpeed

		if !frozen {
			sp := 1.0
			if t.kind == bossTarget {
				sp = g.bossSpeedScale(t)
			}
			t.x += t.vx * sp
			t.y += t.vy * sp

			if t.kind != bossTarget {
				g.applyWorldBehaviour(t, dt)
			}
		}

		marginX := 90.0
		minY := 140.0
		maxY := float64(screenH - 75)
		if t.kind == bossTarget {
			marginX = 100
			minY = 195
			maxY = float64(screenH - 125)
		}
		if t.x < marginX {
			t.x = marginX
			t.vx = math.Abs(t.vx)
		} else if t.x > float64(screenW)-marginX {
			t.x = float64(screenW) - marginX
			t.vx = -math.Abs(t.vx)
		}
		if t.y < minY {
			t.y = minY
			t.vy = math.Abs(t.vy)
		} else if t.y > maxY {
			t.y = maxY
			t.vy = -math.Abs(t.vy)
		}

		if t.kind == fadingTarget || (g.world == 3 && t.kind != bossTarget) {
			t.visible = math.Sin(t.phase*1.7) > -0.25
		} else if g.world == 5 && t.kind != bossTarget {
			t.visible = math.Sin(t.phase*2.3) > -0.7
		} else {
			t.visible = true
		}
	}

	// Hazards cannot be cleared by shooting them, so once every other target
	// is gone the remaining hazards are dodged for a small bonus.
	if len(g.targets) > 0 && g.countLive() == 0 {
		for _, h := range g.targets {
			g.spawnParticlesEx(float32(h.x), float32(h.y), colGreen, 10, 2.5)
			g.fx.addPopup(h.x, h.y-float64(h.radius), "DODGED +20", colGreen, 1)
			g.score += 20
		}
		g.targets = nil
	}

	if len(g.targets) == 0 {
		if g.survivalMode {
			g.survivalWave++
			g.score += 500
			g.timer += 5
			g.currentLevelCfg.Speed = math.Min(7.5, 3.0+0.3*float64(g.survivalWave))
			msg := fmt.Sprintf("WAVE %d CLEARED!  +500 PTS  +5s", g.survivalWave)
			if g.survivalWave%5 == 0 && g.survivalLives < 5 {
				g.survivalLives++
				msg = fmt.Sprintf("WAVE %d CLEARED!  EXTRA LIFE!", g.survivalWave)
			}
			g.spawnTargetWave()
			g.triggerMessage(msg)
			g.fx.flashScreen(colGreen, 0.25)
			g.soundWin()
		} else if g.wave < g.wavesTotal {
			g.wave++
			g.score += 100
			g.timer += 3
			msg := fmt.Sprintf("WAVE %d / %d   +100 PTS  +3s", g.wave, g.wavesTotal)
			if g.world > 1 {
				g.ammo += 3
				msg += "  +3 AMMO"
			}
			g.message = msg
			g.messageTill = time.Now().Add(1500 * time.Millisecond)
			g.fx.flashScreen(colCyan, 0.2)
			g.spawnTargetWave()
		} else {
			g.finishLevel()
		}
	}
}

// applyWorldBehaviour gives some worlds their own movement quirks.
func (g *Game) applyWorldBehaviour(t *target, dt float64) {
	if g.survivalMode {
		return
	}
	switch g.world {
	case 4:
		// Frozen Base: slippery targets that change direction suddenly.
		t.aux -= dt
		if t.aux <= 0 {
			t.aux = 1.0 + rand.Float64()*1.8
			a := (rand.Float64()*2 - 1) * 0.9
			c, s := math.Cos(a), math.Sin(a)
			t.vx, t.vy = t.vx*c-t.vy*s, t.vx*s+t.vy*c
		}
	case 6:
		// Quantum Lab: targets blink to a nearby position.
		t.aux -= dt
		if t.aux <= 0 {
			t.aux = 1.8 + rand.Float64()*2.2
			g.spawnParticlesEx(float32(t.x), float32(t.y), color.RGBA{200, 120, 255, 255}, 8, 3)
			t.x += (rand.Float64()*2 - 1) * 140
			t.y += (rand.Float64()*2 - 1) * 90
			g.spawnParticlesEx(float32(t.x), float32(t.y), color.RGBA{90, 240, 255, 255}, 8, 3)
		}
	case 8:
		// Deep Space: gentle zero-gravity drifting.
		t.y += math.Sin(t.phase*1.3) * 0.7
	}
}

func (g *Game) updateSettings() {
	if g.buttonClicked(400, 200, 200, 52) {
		g.muted = !g.muted
		g.save.Sound = !g.muted
		g.saveProgress()
	} else if g.buttonClicked(400, 265, 200, 52) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	} else if g.buttonClicked(400, 500, 200, 52) {
		g.screen = menuScreen
	}
}

func (g *Game) updateResults() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || g.buttonClicked(400, 378, 200, 48) {
		if g.level < totalLevels {
			g.startLevel(g.level + 1)
		} else {
			g.screen = leaderboardScreen
		}
		return
	}
	if g.buttonClicked(400, 434, 200, 48) {
		g.world = (g.level-1)/levelsPerWorld + 1
		g.screen = levelScreen
	} else if g.buttonClicked(400, 490, 200, 48) {
		g.screen = menuScreen
	}
}

func (g *Game) updateGameOver() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) || g.buttonClicked(400, 360, 200, 52) {
		if g.survivalMode {
			g.startSurvivalMode()
		} else {
			g.startLevel(g.level)
		}
	} else if g.buttonClicked(400, 425, 200, 52) {
		g.screen = menuScreen
	}
}

// registerHit updates the combo counters for a successful hit.
func (g *Game) registerHit() {
	g.combo++
	if g.combo > g.maxCombo {
		g.maxCombo = g.combo
	}
	g.hits++
	g.save.TotalHits++

	switch g.combo {
	case 5, 10, 15, 20, 30, 40:
		g.fx.flashScreen(colGold, 0.3)
		g.triggerMessage(fmt.Sprintf("COMBO x%d!", g.combo))
	}
}

func (g *Game) shoot(x, y float64) {
	limited := !g.survivalMode && g.world > 1
	if limited && g.ammo <= 0 {
		g.soundEmpty()
		return
	}
	if limited {
		g.ammo--
	}

	g.kick = 1.0
	g.shots++
	g.save.TotalShots++
	g.soundShoot()

	g.effects = append(g.effects, impactEffect{
		x: float32(x), y: float32(y), duration: 0.14,
		radius: 14, hit: false,
	})

	for i := len(g.targets) - 1; i >= 0; i-- {
		t := &g.targets[i]
		if !t.visible {
			continue
		}

		distance := math.Hypot(x-t.x, y-t.y)
		if distance > float64(t.radius)+3 {
			continue
		}

		g.handleHit(i, x, y, distance)
		return
	}

	if g.combo >= 3 {
		g.fx.addPopup(x, y-16, "COMBO LOST", colDim, 1)
	}
	g.combo = 0
}

func (g *Game) handleHit(i int, shotX, shotY, distance float64) {
	t := g.targets[i] // copy: the slice may change below
	col := targetColor(t.kind)

	g.triggerScreenShake(0.16, 3.5)
	g.effects = append(g.effects, impactEffect{
		x: float32(t.x), y: float32(t.y), duration: 0.3,
		radius: t.radius + 10, hit: true,
	})
	g.spawnParticlesEx(float32(t.x), float32(t.y), col, 14, 4.5)

	switch t.kind {
	case hazardTarget:
		g.combo = 0
		g.score -= 30
		if g.score < 0 {
			g.score = 0
		}
		if g.survivalMode {
			g.survivalLives--
		}
		g.soundHazard()
		g.removeTarget(i)
		g.fx.addPopup(t.x, t.y-float64(t.radius), "-30", colRed, 2)
		g.fx.flashScreen(color.RGBA{255, 40, 60, 255}, 0.5)
		g.triggerScreenShake(0.3, 8)
		g.triggerMessage("HAZARD! COMBO LOST (-30)")
		return

	case bossTarget:
		g.handleBossHit(i, shotX, shotY, distance)
		return

	case bombTarget:
		g.registerHit()
		g.detonateBomb(i)
		g.checkAchievements()
		return
	}

	g.registerHit()
	perfect := distance <= float64(t.radius)*0.25
	basePts := 25

	switch t.kind {
	case bonusTarget:
		basePts = 150
	case ammoTarget:
		basePts = 40
		g.ammo += 4
		g.fx.addPopup(t.x, t.y+float64(t.radius)+6, "+4 AMMO", colCyan, 1)
	case armoredTarget:
		g.targets[i].hp--
		g.targets[i].hitFlash = 0.15
		if g.targets[i].hp > 0 {
			g.score += 15 * (1 + g.combo/5)
			g.soundDeflect()
			g.fx.addPopup(t.x, t.y-float64(t.radius), "ARMOR!", color.RGBA{240, 150, 60, 255}, 1)
			return
		}
		basePts = 60
	case fastTarget:
		basePts = 75
	case fadingTarget:
		basePts = 50
	case freezeTarget:
		basePts = 60
		g.freezeLeft = 4.0
		g.fx.flashScreen(color.RGBA{150, 220, 255, 255}, 0.6)
		g.triggerMessage("TIME FREEZE! 4 SECONDS")
		g.soundFreeze()
	}

	if perfect {
		basePts += 15
		g.perfects++
		g.fx.addPopup(t.x, t.y-float64(t.radius)-18, "PERFECT!", colGold, 1)
		g.soundPerfect()
	} else {
		g.soundHitCombo()
	}

	earned := basePts * (1 + g.combo/4)
	g.score += earned
	g.removeTarget(i)
	g.fx.addPopup(t.x, t.y-float64(t.radius), fmt.Sprintf("+%d", earned), col, 1.5)
	g.checkAchievements()
}

func (g *Game) detonateBomb(i int) {
	bx, by := g.targets[i].x, g.targets[i].y
	g.removeTarget(i)

	const blastRadius = 175.0
	g.effects = append(g.effects, impactEffect{
		x: float32(bx), y: float32(by), duration: 0.5,
		radius: blastRadius, hit: true,
	})
	g.spawnParticlesEx(float32(bx), float32(by), color.RGBA{255, 150, 50, 255}, 60, 8)
	g.fx.flashScreen(color.RGBA{255, 180, 80, 255}, 0.8)
	g.triggerScreenShake(0.4, 10)
	g.soundBoom()

	total := 0
	for j := len(g.targets) - 1; j >= 0; j-- {
		o := g.targets[j]
		if o.kind == bossTarget {
			continue
		}
		if math.Hypot(o.x-bx, o.y-by) > blastRadius {
			continue
		}
		if o.kind != hazardTarget {
			pts := 30 * (1 + g.combo/4)
			g.score += pts
			total += pts
			g.fx.addPopup(o.x, o.y-float64(o.radius), fmt.Sprintf("+%d", pts), colGold, 1)
			if o.kind == ammoTarget {
				g.ammo += 4
			}
		}
		g.spawnParticlesEx(float32(o.x), float32(o.y), targetColor(o.kind), 12, 5)
		g.removeTarget(j)
	}
	g.triggerMessage(fmt.Sprintf("BOOM! +%d PTS", total))
}

func (g *Game) handleBossHit(i int, shotX, shotY, distance float64) {
	b := &g.targets[i]
	coreRadius := float64(b.radius) * 0.36

	if distance > coreRadius {
		b.hitFlash = 0.08
		g.spawnParticlesEx(float32(shotX), float32(shotY), color.RGBA{200, 200, 255, 255}, 8, 3)
		g.fx.addPopup(shotX, shotY-14, "ARMOR", colDim, 1)
		g.soundDeflect()
		g.triggerMessage("BOSS ARMOR! AIM FOR THE GLOWING CORE")
		return
	}

	g.registerHit()
	b.hp--
	b.hitFlash = 0.2

	pts := 75 * (1 + g.combo/5)
	if distance <= coreRadius*0.45 {
		pts += 50
		g.perfects++
		g.fx.addPopup(shotX, shotY-34, "PERFECT!", colGold, 1)
		g.soundPerfect()
	} else {
		g.soundHitCombo()
	}
	g.score += pts
	g.fx.addPopup(shotX, shotY-14, fmt.Sprintf("+%d", pts), colGold, 2)
	g.triggerScreenShake(0.25, 7)

	if b.hp <= 0 {
		g.killBoss(i)
		g.checkAchievements()
		return
	}

	if !b.enraged && b.hp*2 <= b.maxHP {
		b.enraged = true
		g.fx.flashScreen(colRed, 0.6)
		g.triggerScreenShake(0.5, 9)
		g.triggerMessage("THE BOSS IS ENRAGED!")
	}
	if b.stage < 1 && b.hp*3 <= b.maxHP*2 {
		b.stage = 1
		g.pendingMinions += 2
	}
	if b.stage < 2 && b.hp*3 <= b.maxHP {
		b.stage = 2
		g.pendingMinions += 2
	}
	g.checkAchievements()
}

func (g *Game) killBoss(i int) {
	b := g.targets[i]
	g.score += 750

	g.spawnParticlesEx(float32(b.x), float32(b.y), color.RGBA{255, 220, 120, 255}, 60, 9)
	g.spawnParticlesEx(float32(b.x), float32(b.y), color.RGBA{255, 90, 90, 255}, 40, 7)
	g.spawnParticlesEx(float32(b.x), float32(b.y), color.RGBA{190, 120, 255, 255}, 40, 6)
	g.effects = append(g.effects, impactEffect{
		x: float32(b.x), y: float32(b.y), duration: 0.7,
		radius: 220, hit: true,
	})
	g.fx.flashScreen(colWhite, 0.9)
	g.fx.addPopup(b.x, b.y, "BOSS DEFEATED  +750", colGold, 3)
	g.triggerScreenShake(0.6, 12)
	g.triggerMessage("BOSS DEFEATED! +750 PTS")
	g.soundWin()
	g.unlockAchievement("boss_1")

	// Any reinforcements disappear together with the boss.
	g.targets = nil
}

func (g *Game) finishLevel() {
	accuracy := 0
	if g.shots > 0 {
		accuracy = g.hits * 100 / g.shots
	}
	if accuracy > 100 {
		accuracy = 100
	}

	g.timeBonus = int(math.Max(0, g.timer)) * 10
	g.score += g.timeBonus

	timeFrac := 0.0
	if g.timerMax > 0 {
		timeFrac = g.timer / g.timerMax
	}
	stars := 1
	if accuracy >= 50 && timeFrac >= 0.15 {
		stars = 2
	}
	if accuracy >= 75 && timeFrac >= 0.30 {
		stars = 3
	}
	g.lastStars = stars
	g.lastAccuracy = accuracy

	if stars > g.save.Stars[g.level] {
		g.save.Stars[g.level] = stars
	}

	g.newBest = g.score > g.save.BestScores[g.level]
	if g.newBest {
		g.save.BestScores[g.level] = g.score
	}

	if g.level < totalLevels && g.save.UnlockedLevel < g.level+1 {
		g.save.UnlockedLevel = g.level + 1
	}

	if stars == 3 {
		g.unlockAchievement("three_stars")
	}
	if g.level == 25 {
		g.unlockAchievement("world_5")
	}
	if g.level == totalLevels {
		g.unlockAchievement("matrix_beat")
	}

	// Celebration confetti.
	for k := 0; k < 8; k++ {
		cx := float32(80 + k*120)
		c := color.RGBA{255, 215, 90, 255}
		if k%3 == 1 {
			c = color.RGBA{90, 220, 255, 255}
		} else if k%3 == 2 {
			c = color.RGBA{255, 140, 255, 255}
		}
		g.spawnParticlesEx(cx, 120, c, 14, 5)
	}

	g.soundWin()
	g.checkAchievements()
	g.recordCurrentScore()
	g.saveProgress()
	g.resultStart = g.fx.t
	g.screen = resultScreen
}
