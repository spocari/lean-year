package world

// Mat is what a voxel is made of.
type Mat uint8

// The materials. Those that change over the year (grass, leaves) keep one
// number all year; the view colours them by date.
const (
	Air Mat = iota
	Grass
	Dirt
	Stone
	Rock // bare cliff
	Sand
	Snow
	Ice
	Pond // water above the sea: seen, never stood on
	Path
	Trunk
	LeafA // blossom in spring, red in autumn
	LeafB // green, then orange
	LeafC // green, then yellow
	Pine
	Wall
	Brick
	Timber
	Plank
	RoofA
	RoofB
	Glass // a window, lit when dark
	Dial  // the tower's clock face
	Hand
	Lamplight
	Iron
	Gold
	Ore
	Rubble
	Hedge
	Stalk
	Petal
	Heart // of the sunflower
	Pumpkin
	Wheat
	Flower
	Wool
	Face
	CoatA
	CoatB
	Whale
	Belly
	ClothA
	ClothB
	Wicker
	Rope
	White
	Red
	Coal
	Mats
)

// Solid says whether a walker stops at it.
func (m Mat) Solid() bool {
	switch m {
	case Air, Pond, Wheat, Flower, Pumpkin, Rope:
		return false
	}
	return true
}

// takesSnow says whether snow settles on it.
func (m Mat) takesSnow() bool {
	switch m {
	case Air, Pond, Ice, Glass, Dial, Hand, Lamplight, Gold, Whale, Belly, Wool, Face, CoatA, CoatB,
		Rope, Snow, Wheat, Flower, Pumpkin, Petal, Heart, Wicker, ClothA, ClothB:
		return false
	}
	return true
}
