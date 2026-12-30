// Command shot draws pictures of the game without a window, for looking and
// timing. It walks nowhere: it stands at a place and a time.
//
//	go run ./cmd/shot -x 78 -z 80 -t 60 -lean 1.5 -o shot.png
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"time"

	"leanyear/play"
	"leanyear/view"
)

func main() {
	w := flag.Int("w", 640, "width")
	h := flag.Int("h", 360, "height")
	out := flag.String("o", "shot.png", "file")
	n := flag.Int("n", 5, "draw this often, to time it")
	x := flag.Float64("x", 78, "")
	z := flag.Float64("z", 80, "")
	y := flag.Float64("y", -1, "height; -1: on top of what is there")
	t := flag.Float64("t", 60, "step of the year, 0 to 160")
	lean := flag.Float64("lean", 0, "steps a voxel, -2 to 2")
	yaw := flag.Float64("yaw", -7, "degrees")
	pitch := flag.Float64("pitch", 34, "degrees")
	dist := flag.Float64("dist", 78, "")
	seed := flag.Int("seed", 1, "")
	title := flag.Float64("title", 0, "seconds into the title instead")
	bare := flag.Bool("bare", false, "no text")
	flag.Parse()
	at := time.Now()
	g := play.New(*seed)
	fmt.Println("world", time.Since(at))
	if *title > 0 {
		for range int(*title * play.TPS) {
			g.Step(play.Input{})
		}
	} else {
		g.Place(*x, *y, *z, *t, *lean, *yaw*math.Pi/180, *pitch*math.Pi/180, *dist)
		for range play.TPS {
			g.Step(play.Input{})
		}
	}
	v := view.New(g.W)
	img := image.NewRGBA(image.Rect(0, 0, *w, *h))
	s := g.Scene()
	at = time.Now()
	for range *n {
		v.Draw(s, img.Pix, *w, *h)
	}
	fmt.Println("picture", time.Since(at)/time.Duration(*n))
	if !*bare {
		g.HUD(s, img.Pix, *w, *h)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
