package domain

import "math/rand"

type GameConfig struct {
	Width, Height int32
	FoodStatic    int32
	StateDelayMs  int32
}

type CellType uint8

const (
	CellEmpty CellType = iota
	CellFood
	CellSnake
)

type Cell struct {
	Type     CellType
	PlayerID uint32
}

type Field struct {
	Config GameConfig
	Snakes map[uint32]*Snake
	Foods  []Coord
	grid   [][]Cell
}

func NewField(config GameConfig) *Field {
	f := &Field{
		Config: config,
		Snakes: make(map[uint32]*Snake),
		Foods:  make([]Coord, 0, config.FoodStatic+1),
		grid:   make([][]Cell, config.Height),
	}
	for y := range f.grid {
		f.grid[y] = make([]Cell, config.Width)
	}

	return f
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
	targetFood := int(field.Config.FoodStatic) + len(field.Snakes)

	needed := targetFood - len(field.Foods)
	if needed <= 0 {
		return
	}

	w := int(field.Config.Width)
	h := int(field.Config.Height)
	totalCells := w * h

	for i := 0; i < needed; i++ {
		startIdx := rand.Intn(totalCells)
		currentIdx := startIdx
		placed := false

		for {
			y := int32(currentIdx / w)
			x := int32(currentIdx % w)

			if field.grid[y][x].Type == CellEmpty {
				c := Coord{X: x, Y: y}
				field.Foods = append(field.Foods, c)
				field.SetCell(c, Cell{Type: CellFood})
				placed = true
				break
			}

			currentIdx++

			if currentIdx >= totalCells {
				currentIdx = 0
			}

			if currentIdx == startIdx {
				break
			}
		}

		if !placed {
			return
		}
	}
}

func (field *Field) removeFoodAt(c Coord) {
	for i, food := range field.Foods {
		if food.Equal(c) {
			field.Foods = append(field.Foods[:i], field.Foods[i+1:]...)
			return
		}
	}
}

func (field *Field) SetCell(c Coord, cell Cell) {
	if c.X < 0 || c.X >= field.Config.Width ||
		c.Y < 0 || c.Y >= field.Config.Height {
		return
	}
	field.grid[c.Y][c.X] = cell
}

func (field *Field) GetCell(c Coord) Cell {
	if c.X < 0 || c.X >= field.Config.Width ||
		c.Y < 0 || c.Y >= field.Config.Height {
		return Cell{Type: CellEmpty}
	}
	return field.grid[c.Y][c.X]
}

func (field *Field) RebuildGrid() {
	for y := range field.grid {
		for x := range field.grid[y] {
			field.grid[y][x] = Cell{Type: CellEmpty}
		}
	}

	for _, food := range field.Foods {
		field.SetCell(food, Cell{Type: CellFood})
	}

	for id, snake := range field.Snakes {
		for _, p := range snake.Points {
			field.SetCell(p, Cell{Type: CellSnake, PlayerID: id})
		}
	}
}
