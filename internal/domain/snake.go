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
	PlayerId      int32
	Points        []Coord
	HeadDirection Direction
	NextDirection Direction
}

func NewSnake(playerId int32, head Coord, direction Direction) *Snake {
	coords := make([]Coord, 2)
	coords[0] = head
	coords[1] = head.ApplyDir(direction)
	return &Snake{
		State:         ALIVE,
		PlayerId:      playerId,
		Points:        coords,
		HeadDirection: direction,
		NextDirection: direction,
	}
}

func (s *Snake) GetNextHead() Coord {
	head := s.Points[0]
	switch s.NextDirection {
	case UP:
		head.Y--
	case DOWN:
		head.Y++
	case LEFT:
		head.X--
	case RIGHT:
		head.X++
	}
	return head
}

func (s *Snake) Move(newHead Coord, grow bool) {
	s.Points = append([]Coord{newHead}, s.Points...)

	if !grow {
		s.Points = s.Points[:len(s.Points)-1]
	}

	s.HeadDirection = s.NextDirection
}

func (s *Snake) Turn(d Direction) {
	if s.HeadDirection.IsOpposite(d) {
		return
	}
	s.NextDirection = d
}
