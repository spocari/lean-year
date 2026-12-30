# Lean Year

Voxel island with four axes: three of space, one of time. The fourth is one
year, March 1 to December 31.

The picture is a 3D slice of that 4D block. Slice can lean: left of screen
earlier, right of screen later. Walk right into winter, left into spring.

- Whatever grows becomes stairs: clock tower, sunflower.
- Whatever moves becomes a bridge: ferry, balloon, whale.
- Whatever is walled off was open once.

12 lost hours, 7 out of reach without a lean. All 12: midnight.

![Lean Year](docs/lean-year.png)

## Run

Go 1.27 or newer. Windows needs nothing else.

```powershell
go run .
```

| Input | Action |
| --- | --- |
| W A S D | walk |
| Wheel, or Q E | lean the year |
| Space | level it |
| Drag, or arrows | look around |
| Ctrl+wheel, or + - | zoom |
| Tab | hints |
| Home | back to the start; hours stay found |
| H, M, F, Esc | hide text, mute, full screen, quit |
| Z X, N | after the finale: wind time, another year |

| Flag | Effect |
| --- | --- |
| `-rows 270` | fixed picture height; lower is faster. Default adapts |
| `-seed 7` | other coast, other trees, same puzzles |
| `-fresh` | forget hours found |
| `-quiet` | no sound |

Hours found are kept in `%AppData%\lean-year\year.json`.

## How it works

| Part | Method | Files |
| --- | --- | --- |
| World | 176 x 64 x 144 voxels, 160 steps of time. 4 million columns, some 8,000 distinct, so each is a 64-bit mask plus an index. Made in about 0.2 s | `world/` |
| Picture | CPU ray-caster, no shader. One ray a pixel through x, z and t; a column's mask answers for all heights at once. Sun shadows, ambient occlusion, lamps, water, bloom | `view/` |
| Light | One day stretched over the year: dawn in March, noon in July, night in December | `view/color.go` |
| Walker | Body sits at one moment. A step right by d moves it lean x d through time | `play/game.go` |
| Sound | Synthesized. Each step of time is an eighth note of "Auld Lang Syne" (traditional): walking plays it, walking back plays it backwards | `sound/` |

Ebitengine is used in `main.go` alone: window, input, sound out, one
`WritePixels` a frame.

## Tested

- Bot with player input finds each hour on 8 seeds, and plays start to finale to next year.
- Level year, 8 seeds: hours III, VI, VIII to XII confirmed out of reach.
- Ray-caster compared with a slow reference, leaning and level.
- 640x360: about 50 ms a frame on 4 shared cores at 2.1 GHz. Scales with cores.

## Not tested

- Real Ebitengine: module download not reachable where this was built. `main.go` compiled and driven against a small stand-in with the same calls.
- Windows, a real window, frame rate on a desktop PC.
- Sound by ear. Pitch and loudness measured only.
- Fun, by a human.

```powershell
go test ./...
go test ./view -bench .
go run ./cmd/shot -t 145 -lean 1.5 -o shot.png   # picture without a window
```
