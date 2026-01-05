package domain

type Game struct {
	Config     GameConfig
	Name       string
	CanJoin    bool
	StateOrder int32
	Snakes     map[int32]*Snake
	Foods      []Coord
	Players    map[int32]*Player
}
