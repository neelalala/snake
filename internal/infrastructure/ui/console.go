package infra

import (
	"github.com/neelalala/snake/internal/application/ui"
	"github.com/neelalala/snake/internal/domain"
	"github.com/nsf/termbox-go"
)

type ConsoleUI struct {
	events chan ui.Event
}

func NewConsoleUI() *ConsoleUI {
	return &ConsoleUI{
		events: make(chan ui.Event, 10),
	}
}

func (c *ConsoleUI) Events() <-chan ui.Event {
	return c.events
}

func (c *ConsoleUI) Run() error {
	err := termbox.Init()
	if err != nil {
		return err
	}

	for {
		ev := termbox.PollEvent()
		if ev.Type == termbox.EventKey {
			var dir domain.Direction
			switch ev.Key {
			case termbox.KeyArrowUp:
				dir = domain.UP
			case termbox.KeyArrowDown:
				dir = domain.DOWN
			case termbox.KeyArrowLeft:
				dir = domain.LEFT
			case termbox.KeyArrowRight:
				dir = domain.RIGHT
			case termbox.KeyEsc, termbox.KeyCtrlC:
				c.events <- ui.Event{
					Type: ui.EventExit,
				}
				close(c.events)
				return nil
			default:
				continue
			}
			c.events <- ui.Event{
				Type: ui.EventSteer,
				Dir:  dir,
			}
		}
	}
}

func (c *ConsoleUI) Stop() {
	termbox.Close()
}

func (c *ConsoleUI) RenderGame(field *domain.Field, currentID uint32) {
	termbox.Clear(termbox.ColorDefault, termbox.ColorDefault)

	for _, food := range field.Foods {
		termbox.SetCell(int(food.X), int(food.Y), 'O', termbox.ColorRed, termbox.ColorDefault)
	}

	for _, snake := range field.Snakes {
		color := termbox.ColorYellow
		if snake.PlayerId == currentID {
			color = termbox.ColorGreen
		}

		for i, p := range snake.Points {
			ch := '*'
			if i == 0 {
				ch = '#'
			}
			termbox.SetCell(int(p.X), int(p.Y), ch, color, termbox.ColorDefault)
		}
	}

	termbox.Flush()
}
