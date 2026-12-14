package game

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

const sampleRate = 44100

// initAudio initializes the audio system and generates the music tracks.
func (g *Game) initAudio() {
	if g.audioContext == nil {
		g.audioContext = audio.NewContext(sampleRate)
	}

	if g.musicPlayer == nil {
		g.musicPlayer = g.newMusicPlayer(generateBackgroundMusic(false), 0.45)
	}
	if g.bossPlayer == nil {
		g.bossPlayer = g.newMusicPlayer(generateBackgroundMusic(true), 0.5)
	}
}

func (g *Game) newMusicPlayer(data []byte, volume float64) *audio.Player {
	loop := audio.NewInfiniteLoop(bytes.NewReader(data), int64(len(data)))
	player, err := audio.NewPlayer(g.audioContext, loop)
	if err != nil {
		return nil
	}
	player.SetVolume(volume)
	return player
}

// generateBackgroundMusic creates an original 8-bit style loop with bass,
// kick and hi-hat. The boss variant is faster and in a minor key.
func generateBackgroundMusic(boss bool) []byte {
	noteDuration := 0.25
	melody := []float64{
		523.25, 659.25, 783.99, 659.25,
		587.33, 698.46, 880.00, 698.46,
		523.25, 659.25, 783.99, 1046.50,
		783.99, 659.25, 587.33, 523.25,
		392.00, 523.25, 659.25, 523.25,
		440.00, 587.33, 698.46, 587.33,
		392.00, 523.25, 659.25, 783.99,
		659.25, 587.33, 523.25, 392.00,
	}
	bass := []float64{
		130.81, 130.81, 164.81, 164.81,
		174.61, 174.61, 146.83, 146.83,
	}

	if boss {
		noteDuration = 0.16
		melody = []float64{
			220.00, 261.63, 329.63, 261.63, 220.00, 261.63, 349.23, 329.63,
			293.66, 349.23, 440.00, 349.23, 293.66, 349.23, 392.00, 349.23,
			246.94, 293.66, 392.00, 293.66, 246.94, 293.66, 440.00, 392.00,
			329.63, 261.63, 220.00, 261.63, 329.63, 440.00, 392.00, 329.63,
		}
		bass = []float64{
			110.00, 110.00, 87.31, 87.31,
			98.00, 98.00, 82.41, 82.41,
		}
	}

	samplesPerNote := int(float64(sampleRate) * noteDuration)
	totalSamples := samplesPerNote * len(melody)
	pcm := make([]byte, totalSamples*4)
	hatLen := int(0.03 * float64(sampleRate))

	for i := 0; i < totalSamples; i++ {
		noteIndex := i / samplesPerNote
		position := i % samplesPerNote
		t := float64(i) / float64(sampleRate)
		notePosition := float64(position) / float64(samplesPerNote)

		envelope := 1.0
		fade := 0.025
		if notePosition < fade {
			envelope = notePosition / fade
		} else if notePosition > 1.0-fade {
			envelope = (1.0 - notePosition) / fade
		}

		phase := math.Mod(t*melody[noteIndex], 1.0)
		melodySample := 0.20
		if phase >= 0.5 {
			melodySample = -0.20
		}

		bassFrequency := bass[(noteIndex/4)%len(bass)]
		bassSample := math.Sin(2*math.Pi*bassFrequency*t) * 0.10

		pulse := 0.88 + 0.12*math.Sin(2*math.Pi*2*t)
		tonal := (melodySample + bassSample) * envelope * pulse

		noteSec := float64(position) / float64(sampleRate)
		drum := 0.0
		if noteIndex%2 == 0 {
			if noteSec < 0.12 {
				freq := 50 + 110*math.Exp(-noteSec*30)
				drum += math.Sin(2*math.Pi*freq*noteSec) * 0.30 * math.Exp(-noteSec*18)
			}
		} else if position < hatLen {
			drum += (rand.Float64()*2 - 1) * 0.07 * (1 - float64(position)/float64(hatLen))
		}

		value := int16((tonal + drum) * 10000)
		offset := i * 4
		binary.LittleEndian.PutUint16(pcm[offset:], uint16(value))
		binary.LittleEndian.PutUint16(pcm[offset+2:], uint16(value))
	}

	return pcm
}

// syncMusic starts, pauses or switches the music according to the game state.
func (g *Game) syncMusic() {
	if g.musicPlayer == nil {
		return
	}

	active := g.musicPlayer
	other := g.bossPlayer
	if g.bossPlayer != nil && g.screen == playScreen && g.currentLevelCfg.IsBoss && !g.survivalMode {
		active, other = g.bossPlayer, g.musicPlayer
	}

	if other != nil && other.IsPlaying() {
		other.Pause()
	}

	shouldPlay := !g.muted && g.screen != pauseScreen
	if shouldPlay {
		if !active.IsPlaying() {
			active.Play()
		}
	} else if active.IsPlaying() {
		active.Pause()
	}
}

// updateSfx forgets finished sound effects so they can be collected.
func (g *Game) updateSfx() {
	old := len(g.sfx)
	n := 0
	for _, p := range g.sfx {
		if p.IsPlaying() {
			g.sfx[n] = p
			n++
		}
	}
	for i := n; i < old; i++ {
		g.sfx[i] = nil
	}
	g.sfx = g.sfx[:n]
}

// playSynthSequence synthesizes consecutive notes into one buffer and plays it.
func (g *Game) playSynthSequence(freqs []float64, noteSec float64, waveType string) {
	if g.muted || len(freqs) == 0 {
		return
	}
	if g.audioContext == nil {
		g.audioContext = audio.NewContext(sampleRate)
	}

	perNote := int(float64(sampleRate) * noteSec)
	if perNote < 1 {
		return
	}
	buf := make([]byte, perNote*len(freqs)*4)
	attack := int(0.004 * float64(sampleRate))

	for n, freq := range freqs {
		for i := 0; i < perNote; i++ {
			t := float64(i) / float64(sampleRate)
			var s float64
			switch waveType {
			case "square":
				if math.Sin(2*math.Pi*freq*t) > 0 {
					s = 0.5
				} else {
					s = -0.5
				}
			case "saw":
				s = 2.0 * (t*freq - math.Floor(0.5+t*freq))
			case "noise":
				s = rand.Float64()*2.0 - 1.0
			default:
				s = math.Sin(2 * math.Pi * freq * t)
			}

			env := 1.0 - float64(i)/float64(perNote)
			if i < attack {
				env *= float64(i) / float64(attack)
			}
			val := int16(s * env * 9000)
			off := (n*perNote + i) * 4
			binary.LittleEndian.PutUint16(buf[off:], uint16(val))
			binary.LittleEndian.PutUint16(buf[off+2:], uint16(val))
		}
	}

	player := audio.NewPlayerFromBytes(g.audioContext, buf)
	player.Play()
	if len(g.sfx) > 48 {
		g.sfx = g.sfx[1:]
	}
	g.sfx = append(g.sfx, player)
}

func (g *Game) playSynthSound(freq float64, durationSec float64, waveType string) {
	g.playSynthSequence([]float64{freq}, durationSec, waveType)
}

func (g *Game) soundShoot() {
	g.playSynthSound(440, 0.08, "square")
}

func (g *Game) soundHit() {
	g.playSynthSound(880, 0.12, "sine")
}

// soundHitCombo rises in pitch as the combo grows.
func (g *Game) soundHitCombo() {
	c := g.combo
	if c > 12 {
		c = 12
	}
	g.playSynthSound(700+float64(c)*55, 0.12, "sine")
}

func (g *Game) soundPerfect() {
	g.playSynthSequence([]float64{1046.5, 1568.0}, 0.07, "sine")
}

func (g *Game) soundDeflect() {
	g.playSynthSound(260, 0.07, "square")
}

func (g *Game) soundEmpty() {
	g.playSynthSound(120, 0.05, "square")
}

func (g *Game) soundFreeze() {
	g.playSynthSequence([]float64{1318.5, 1568.0, 1975.5}, 0.08, "sine")
}

func (g *Game) soundBoom() {
	g.playSynthSound(70, 0.35, "noise")
}

func (g *Game) soundHazard() {
	g.playSynthSound(150, 0.2, "saw")
}

func (g *Game) soundWin() {
	g.playSynthSequence([]float64{523.25, 659.25, 783.99, 1046.5}, 0.1, "sine")
}
