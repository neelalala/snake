package gui

import (
	"fmt"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"sort"
)

func (gw *GameWindow) UpdateLeaderboard(players []Player) {
	sort.Slice(players, func(i, j int) bool {
		return players[i].Score > players[j].Score
	})

	fyne.Do(func() {
		gw.leaderboardData = players
		if gw.leaderboardList != nil {
			gw.leaderboardList.Refresh()
		}
	})
}

func (gw *GameWindow) UpdateGameInfo(cfg Config) {
	text := fmt.Sprintf("Ведущий: %s\nРазмер: %s\nЕда: %s",
		cfg.MasterName, cfg.Size, cfg.Food)

	fyne.Do(func() {
		gw.gameInfoLabel.SetText(text)
	})
}

func (gw *GameWindow) UpdateGamesList(games []Game) {
	fyne.Do(func() {
		gw.gamesContainer.RemoveAll()

		for _, g := range games {
			gw.addGameRow(g)
		}

		gw.gamesContainer.Refresh()
	})
}

func (gw *GameWindow) createSidebar() fyne.CanvasObject {
	leaderboard := gw.createLeaderboardSection()
	gameInfo := gw.createGameInfoSection()

	buttons := container.NewGridWithColumns(2,
		widget.NewButton("Выход", func() {
			if gw.events.OnExit != nil {
				gw.events.OnExit()
			} else {
				gw.Window.Close()
			}
		}),
		widget.NewButton("Новая игра", func() {
			if gw.events.OnNewGame != nil {
				settings := gw.GetSettings()
				gw.events.OnNewGame(settingsToDomainConfig(settings), settings.PlayerName, settings.GameName)
			}
		}),
	)

	serverList := gw.createServerListSection()

	topSection := container.NewGridWithColumns(2, leaderboard, gameInfo)

	sidebar := container.NewVBox(
		topSection,
		layout.NewSpacer(),
		buttons,
		layout.NewSpacer(),
		widget.NewLabel("Список игр:"),
		serverList,
	)

	return container.NewPadded(
		container.New(layout.NewGridWrapLayout(fyne.NewSize(350, 600)), sidebar),
	)
}

func (gw *GameWindow) createLeaderboardSection() fyne.CanvasObject {
	gw.leaderboardList = widget.NewList(
		func() int {
			return len(gw.leaderboardData)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("Template Name")
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			if i >= len(gw.leaderboardData) {
				return
			}
			p := gw.leaderboardData[i]

			text := fmt.Sprintf("%d. %s  %d", i+1, p.Name, p.Score)
			if p.IsMaster {
				text += " ⭐"
			}
			if p.IsDeputy {
				text += " 🌟"
			}
			label := o.(*widget.Label)
			label.SetText(text)

			if p.IsMe {
				label.TextStyle = fyne.TextStyle{Bold: true}
			} else {
				label.TextStyle = fyne.TextStyle{}
			}
		},
	)

	listContainer := container.NewGridWrap(fyne.NewSize(160, 150), gw.leaderboardList)
	return widget.NewCard("Рейтинг", "", listContainer)
}

func (gw *GameWindow) createGameInfoSection() fyne.CanvasObject {
	gw.gameInfoLabel = widget.NewLabel("Нет активной игры")
	return widget.NewCard("Текущая игра", "", gw.gameInfoLabel)
}

func (gw *GameWindow) createServerListSection() fyne.CanvasObject {
	rightHeader := container.NewHBox(
		makeFixedCell(widget.NewLabelWithStyle("#", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}), colWidthNum, rowHeight),
		makeFixedCell(widget.NewLabelWithStyle("Размер", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}), colWidthSize, rowHeight),
		makeFixedCell(widget.NewLabelWithStyle("Вход", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}), colWidthBtn, rowHeight),
	)

	headerLabel := widget.NewLabelWithStyle("Ведущий", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	headerContainer := container.NewBorder(nil, nil, nil, rightHeader, headerLabel)

	gw.gamesContainer = container.NewVBox()

	scroll := container.NewVScroll(gw.gamesContainer)
	scroll.SetMinSize(fyne.NewSize(150, 200))

	return container.NewBorder(headerContainer, nil, nil, nil, scroll)
}

func (gw *GameWindow) addGameRow(game Game) {
	joinBtn := widget.NewButton("➜", func() {
		pName := gw.nameEntry.Text
		if pName == "" {
			pName = "Unnamed"
		}

		if gw.events.OnJoinGame != nil {
			gw.events.OnJoinGame(game.Key, pName)
		}
	})
	if !game.CanJoin {
		joinBtn.Disable()
	}

	rightPart := container.NewHBox(
		makeFixedCell(widget.NewLabelWithStyle(fmt.Sprintf("%d", game.Players), fyne.TextAlignCenter, fyne.TextStyle{}), colWidthNum, rowHeight),
		makeFixedCell(widget.NewLabelWithStyle(game.Size, fyne.TextAlignCenter, fyne.TextStyle{}), colWidthSize, rowHeight),
		makeFixedCell(joinBtn, colWidthBtn, rowHeight),
	)

	nameLabel := widget.NewLabelWithStyle(game.Name, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	nameLabel.Truncation = fyne.TextTruncateEllipsis

	ipLabel := widget.NewLabelWithStyle("["+game.Key+"]", fyne.TextAlignLeading, fyne.TextStyle{Italic: true, Monospace: true})
	ipLabel.Truncation = fyne.TextTruncateEllipsis

	mainPart := container.NewVBox(nameLabel, ipLabel)

	rowContainer := container.NewBorder(nil, nil, nil, rightPart, mainPart)

	gw.gamesContainer.Add(rowContainer)
	gw.gamesContainer.Add(widget.NewSeparator())
}
