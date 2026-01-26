package gui

import (
	"errors"
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/validation"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/neelalala/snake/internal/domain"
	"image"
	"image/color"
	"image/draw"
	"strconv"
)

func (gw *GameWindow) ShowGameView() {
	gw.content.Objects = []fyne.CanvasObject{gw.gameScreen}
	gw.content.Refresh()
	gw.gameScreen.Refresh()
}

func (gw *GameWindow) ShowMenuView() {
	gw.content.Objects = []fyne.CanvasObject{gw.settingsForm}
	gw.content.Refresh()
}

func (gw *GameWindow) UpdateGameState(state GameState) {
	gw.lastState = state
	gw.UpdateLeaderboard(state.Players)

	newImage := gw.drawGameToImage(state)

	fyne.Do(func() {
		gw.gameScreen.Image = newImage
		gw.gameScreen.Refresh()
	})
}

func (gw *GameWindow) GetSettings() GameSettings {
	w := clampParse(gw.widthEntry.Text, 10, 100, 40)
	h := clampParse(gw.heightEntry.Text, 10, 100, 30)
	f := clampParse(gw.foodEntry.Text, 0, 100, 1)
	d := clampParse(gw.delayEntry.Text, 100, 3000, 100)

	if w <= 0 {
		w = 40
	}
	if h <= 0 {
		h = 30
	}
	if f < 0 {
		f = 1
	}
	if d <= 10 {
		d = 100
	}

	pName := gw.nameEntry.Text
	if pName == "" {
		pName = "Unnamed"
	}

	gName := gw.gameNameEntry.Text
	if gName == "" {
		gName = "Unnamed Game"
	}

	return GameSettings{
		PlayerName: pName,
		GameName:   gName,
		Width:      w,
		Height:     h,
		Food:       f,
		DelayMs:    d,
	}
}

func (gw *GameWindow) drawGameToImage(state GameState) image.Image {
	const cellSize = 20

	width := state.Width * cellSize
	height := state.Height * cellSize

	img := image.NewRGBA(image.Rect(0, 0, width, height))

	bgColor := color.RGBA{20, 20, 20, 255}
	foodColor := color.RGBA{255, 50, 50, 255}
	myColor := color.RGBA{50, 200, 50, 255}
	enemyColor := color.RGBA{100, 100, 200, 255}

	draw.Draw(img, img.Bounds(), &image.Uniform{bgColor}, image.Point{}, draw.Src)

	drawRect := func(x, y int, c color.Color) {
		rect := image.Rect(x*cellSize, y*cellSize, (x+1)*cellSize, (y+1)*cellSize)

		rect = rect.Inset(1)
		draw.Draw(img, rect, &image.Uniform{c}, image.Point{}, draw.Src)
	}

	for _, f := range state.Food {
		drawRect(f.X, f.Y, foodColor)
	}

	for _, snake := range state.Snakes {
		col := enemyColor
		if snake.IsMe {
			col = myColor
		}

		for _, p := range snake.Body {
			drawRect(p.X, p.Y, col)
		}
	}

	return img
}

func (gw *GameWindow) createSettingsForm(defName string, defCfg domain.GameConfig) {
	gw.nameEntry = widget.NewEntry()
	gw.nameEntry.SetText(defName)
	gw.nameEntry.Validator = validation.NewRegexp(`.+`, "Имя не может быть пустым")

	gw.gameNameEntry = widget.NewEntry()
	gw.gameNameEntry.SetText(defName + "'s game")
	gw.gameNameEntry.Validator = validation.NewRegexp(`.+`, "Название не может быть пустым")

	gw.widthEntry = widget.NewEntry()
	gw.widthEntry.SetText(strconv.Itoa(int(defCfg.Width)))
	gw.widthEntry.Validator = makeIntValidator(10, 100)

	gw.heightEntry = widget.NewEntry()
	gw.heightEntry.SetText(strconv.Itoa(int(defCfg.Height)))
	gw.heightEntry.Validator = makeIntValidator(10, 100)

	gw.foodEntry = widget.NewEntry()
	gw.foodEntry.SetText(strconv.Itoa(int(defCfg.FoodStatic)))
	gw.foodEntry.Validator = makeIntValidator(0, 100)

	gw.delayEntry = widget.NewEntry()
	gw.delayEntry.SetText(strconv.Itoa(int(defCfg.StateDelayMs)))
	gw.delayEntry.Validator = makeIntValidator(100, 3000)

	form := widget.NewForm(
		widget.NewFormItem("Ваше имя", gw.nameEntry),
		widget.NewFormItem("Название игры", gw.gameNameEntry),
		widget.NewFormItem("Ширина поля", gw.widthEntry),
		widget.NewFormItem("Высота поля", gw.heightEntry),
		widget.NewFormItem("Кол-во еды (static)", gw.foodEntry),
		widget.NewFormItem("Задержка (ms)", gw.delayEntry),
	)

	content := container.NewVBox(
		widget.NewLabelWithStyle("Настройки новой игры", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		form,
	)

	fixedSizeContent := container.New(layout.NewGridWrapLayout(fyne.NewSize(400, 450)), content)

	gw.settingsForm = container.NewCenter(fixedSizeContent)
}

func makeIntValidator(min, max int) fyne.StringValidator {
	return func(s string) error {
		val, err := strconv.Atoi(s)
		if err != nil {
			return errors.New("должно быть числом")
		}
		if val < min || val > max {
			return fmt.Errorf("от %d до %d", min, max)
		}
		return nil
	}
}

func clampParse(s string, min, max, def int) int {
	val, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	if val < min {
		return min
	}
	if val > max {
		return max
	}
	return val
}
