package domain

import "math/rand"

type GameConfig struct {
	Width, Height int32
	FoodStatic    int32
	StateDelayMs  int32
}

type Field struct {
	Config GameConfig
	Snakes map[uint32]*Snake
	Foods  []Coord
}

func NewField(config GameConfig) *Field {
	return &Field{
		Config: config,
		Snakes: make(map[uint32]*Snake),
		Foods:  make([]Coord, 0, config.FoodStatic+1),
	}
}

func (field *Field) MoveSnake(id uint32) {
	snake, ok := field.Snakes[id]
	if !ok {
		return
	}

	snake.Move()
	snake.Points[0] = field.toroid(snake.Points[0])
	head := snake.Points[0]

	ateFood := false
	for i, food := range field.Foods {
		if food.Equal(head) {
			field.Foods = append(field.Foods[:i], field.Foods[i+1:]...)
			ateFood = true
			break
		}
	}

	if ateFood {
		snake.Grow()
	}
}

func (field *Field) toroid(c Coord) Coord {
	res := c.Copy()
	if res.X < 0 {
		res.X = res.X + field.Config.Width
	} else if res.X >= field.Config.Width {
		res.X = res.X - field.Config.Width
	}
	if res.Y < 0 {
		res.Y = res.Y + field.Config.Height
	} else if res.Y >= field.Config.Height {
		res.Y = res.Y - field.Config.Height
	}
	return res
}

func (field *Field) SpawnFood() {
	for len(field.Foods) < int(field.Config.FoodStatic) {
		x := rand.Int31n(field.Config.Width)
		y := rand.Int31n(field.Config.Height)
		field.Foods = append(field.Foods, Coord{X: x, Y: y})
	}
}
