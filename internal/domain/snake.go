package domain

type Direction uint

const (
	UP Direction = iota
	DOWN
	LEFT
	RIGHT
)

func (d Direction) IsOpposite(other Direction) bool {
	switch d {
	case UP:
		return other == DOWN
	case DOWN:
		return other == UP
	case LEFT:
		return other == RIGHT
	case RIGHT:
		return other == LEFT
	}
	return false
}

type Coord struct {
	X, Y int32
}

func (c Coord) Copy() Coord {
	return Coord{c.X, c.Y}
}

func (c Coord) ApplyDir(dir Direction) Coord {
	coord := c.Copy()
	switch dir {
	case UP:
		coord.Y++
	case DOWN:
		coord.Y--
	case LEFT:
		coord.X++
	case RIGHT:
		coord.X--
	}
	return coord
}

func (c Coord) Equal(o Coord) bool {
	return c.X == o.X && c.Y == o.Y
}

type SnakeState uint

const (
	ALIVE SnakeState = iota
	ZOMBIE
)

type Snake struct {
	State         SnakeState
	PlayerId      uint32
	Points        []Coord
	HeadDirection Direction
	prevTail      *Coord
}

func NewSnake(playerId uint32, head Coord, direction Direction) *Snake {
	coords := make([]Coord, 2)
	coords[0] = head
	coords[1] = head.ApplyDir(direction)
	return &Snake{
		State:         ALIVE,
		PlayerId:      playerId,
		Points:        coords,
		HeadDirection: direction,
		prevTail:      nil,
	}
}

func (s *Snake) Move() {
	dir := s.HeadDirection
	newHead := s.Points[0].Copy()

	switch dir {
	case UP:
		newHead.Y--
	case DOWN:
		newHead.Y++
	case LEFT:
		newHead.X--
	case RIGHT:
		newHead.X++
	}
	s.prevTail = &s.Points[len(s.Points)-1]
	s.Points = append([]Coord{newHead}, s.Points[0:len(s.Points)-1]...)
}

func (s *Snake) Grow() {
	if s.prevTail == nil {
		return
	}
	s.Points = append(s.Points, *s.prevTail)
	s.prevTail = nil
}

func (s *Snake) Steer(d Direction) {
	if s.HeadDirection.IsOpposite(d) {
		return
	}
	s.HeadDirection = d
}
