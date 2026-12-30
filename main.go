// Lean Year is a voxel island whose fourth axis is one year: see README.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"leanyear/play"
	"leanyear/sound"
	"leanyear/view"
	"leanyear/world"
)

func main() {
	log.SetFlags(0)
	file := ""
	if dir, err := os.UserConfigDir(); err == nil {
		file = filepath.Join(dir, "lean-year", "year.json")
	}
	rows := flag.Int("rows", 0, "height of the picture in voxel-sized pixels, 180 to 1080; 0: as many as run smoothly")
	fresh := flag.Bool("fresh", false, "forget the hours found")
	seed := flag.Int("seed", 0, "another island; 0: the one kept, or 1")
	quiet := flag.Bool("quiet", false, "no sound")
	flag.StringVar(&file, "save", file, "file for the hours found; empty: keep nothing")
	flag.Parse()

	kept := play.Kept{Seed: 1}
	if !*fresh && file != "" {
		if b, err := os.ReadFile(file); err == nil {
			if err := json.Unmarshal(b, &kept); err != nil {
				log.Printf("%s: %v", file, err)
				kept = play.Kept{Seed: 1}
			}
		}
	}
	if *seed != 0 && *seed != kept.Seed {
		kept = play.Kept{Seed: *seed}
	}
	a := &app{g: play.New(kept.Seed), file: file, fixed: *rows, rows: 360}
	a.g.Restore(kept)
	a.v = view.New(a.g.W)
	if *rows != 0 {
		a.rows = float64(min(1080, max(180, *rows)))
	}
	if !*quiet {
		a.listen()
	}

	ebiten.SetWindowTitle("Lean Year")
	ebiten.SetWindowSize(1280, 720)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	err := ebiten.RunGame(a)
	a.keep()
	if err != nil && !errors.Is(err, ebiten.Termination) {
		log.Fatal(err)
	}
}

type app struct {
	g    *play.Game
	v    *view.View
	s    *sound.Synth
	file string

	img    *ebiten.Image
	pix    []byte
	w, h   int
	drawn  bool // the picture is that of the last step
	fixed  int
	rows   float64 // height to aim for
	slow   int     // pictures in a row that took too long, less quick ones
	mx, my int
	keys   []ebiten.Key
}

// listen starts the sound. Without a sound card there is none.
func (a *app) listen() {
	s := sound.New()
	p, err := audio.NewContext(sound.Rate).NewPlayerF32(s)
	if err != nil {
		log.Print("no sound: ", err)
		return
	}
	p.SetBufferSize(80 * time.Millisecond)
	p.Play()
	a.s = s
}

func (a *app) keep() {
	if a.file == "" {
		return
	}
	b, err := json.Marshal(a.g.Keep())
	if err == nil {
		if err = os.MkdirAll(filepath.Dir(a.file), 0o755); err == nil {
			err = os.WriteFile(a.file, b, 0o644)
		}
	}
	if err != nil {
		log.Print(err)
	}
}

func (a *app) Layout(w, h int) (int, int) { return max(1, w), max(1, h) }

func held(keys ...ebiten.Key) float64 {
	for _, k := range keys {
		if ebiten.IsKeyPressed(k) {
			return 1
		}
	}
	return 0
}

func (a *app) input() (in play.Input) {
	in.Right = held(ebiten.KeyD) - held(ebiten.KeyA)
	in.Ahead = held(ebiten.KeyW) - held(ebiten.KeyS)
	in.Turn = (held(ebiten.KeyArrowRight) - held(ebiten.KeyArrowLeft)) * 0.03
	in.Tilt = (held(ebiten.KeyArrowUp) - held(ebiten.KeyArrowDown)) * 0.02
	in.Zoom = (held(ebiten.KeyMinus, ebiten.KeyNumpadSubtract) - held(ebiten.KeyEqual, ebiten.KeyNumpadAdd)) * 0.02
	in.Lean = (held(ebiten.KeyE) - held(ebiten.KeyQ)) * 0.12
	in.Wind = held(ebiten.KeyX) - held(ebiten.KeyZ)
	_, wheel := ebiten.Wheel()
	wheel = min(3, max(-3, wheel))
	if held(ebiten.KeyControl) != 0 {
		in.Zoom -= wheel * 0.08
	} else {
		in.Lean += wheel
	}
	mx, my := ebiten.CursorPosition()
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) || ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight) {
		in.Turn += float64(mx-a.mx) * 0.006
		in.Tilt += float64(my-a.my) * 0.005
	}
	a.mx, a.my = mx, my
	in.Level = inpututil.IsKeyJustPressed(ebiten.KeySpace)
	in.Hints = inpututil.IsKeyJustPressed(ebiten.KeyTab)
	in.Hide = inpututil.IsKeyJustPressed(ebiten.KeyH)
	in.Home = inpututil.IsKeyJustPressed(ebiten.KeyHome)
	in.NewYear = inpututil.IsKeyJustPressed(ebiten.KeyN)
	a.keys = inpututil.AppendJustPressedKeys(a.keys[:0])
	in.Start = len(a.keys) > 0 || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	return in
}

func (a *app) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF11) || inpututil.IsKeyJustPressed(ebiten.KeyF) {
		ebiten.SetFullscreen(!ebiten.IsFullscreen())
	}
	if a.s != nil && inpututil.IsKeyJustPressed(ebiten.KeyM) {
		a.s.Mute()
	}
	a.g.Step(a.input())
	if a.v.W != a.g.W {
		a.v = view.New(a.g.W)
	}
	a.drawn = false
	for _, e := range a.g.Events {
		if e.Kind == play.Found {
			a.keep()
		}
		a.play(e)
	}
	if a.s != nil {
		a.s.Year(a.g.T)
	}
	return nil
}

func (a *app) play(e play.Event) {
	if a.s == nil {
		return
	}
	switch e.Kind {
	case play.Tick:
		a.s.Step(e.N)
	case play.Found:
		a.s.Found(e.N)
	case play.Level:
		a.s.Level()
	case play.Rocket:
		a.s.Rocket()
	case play.Burst:
		a.s.Burst()
	case play.Midnight:
		a.s.Midnight()
	case play.Footfall:
		k := sound.Soft
		switch world.Mat(e.N) {
		case world.Snow:
			k = sound.Snow
		case world.Plank, world.Timber, world.Trunk, world.Wicker, world.RoofA, world.RoofB:
			k = sound.Wood
		case world.Stone, world.Rock, world.Path, world.Brick, world.White, world.Ice, world.Rubble:
			k = sound.Hard
		}
		a.s.Foot(k)
	}
}

func (a *app) Draw(screen *ebiten.Image) {
	sw, sh := screen.Bounds().Dx(), screen.Bounds().Dy()
	k := max(1, int(math.Round(float64(sh)/a.rows))) // screen pixels to one of ours
	w, h := (sw+k-1)/k, (sh+k-1)/k
	if a.img == nil || a.w != w || a.h != h {
		if a.img != nil {
			a.img.Deallocate()
		}
		a.img, a.pix, a.w, a.h = ebiten.NewImage(w, h), make([]byte, w*h*4), w, h
		a.drawn = false
	}
	if !a.drawn {
		at := time.Now()
		s := a.g.Scene()
		a.v.Draw(s, a.pix, w, h)
		a.g.HUD(s, a.pix, w, h)
		a.img.WritePixels(a.pix)
		a.drawn = true
		a.pace(time.Since(at), k, sh)
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(k), float64(k))
	screen.DrawImage(a.img, &op)
}

// pace makes the pixels coarser when they take too long, and finer when
// there is time to spare.
func (a *app) pace(took time.Duration, k, sh int) {
	if a.fixed != 0 {
		return
	}
	switch {
	case took > 15*time.Millisecond:
		a.slow = max(0, a.slow) + 1
	case took < 5*time.Millisecond:
		a.slow = min(0, a.slow) - 1
	default:
		a.slow = 0
	}
	if a.slow > 40 && sh/(k+1) >= 200 {
		a.rows, a.slow = float64(sh)/float64(k+1), 0
	}
	if a.slow < -240 && k > 1 && sh/(k-1) <= 540 {
		a.rows, a.slow = float64(sh)/float64(k-1), 0
	}
}
