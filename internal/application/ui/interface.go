package ui

import "github.com/neelalala/snake/internal/domain"

type Interface interface {
	Run() error
	Stop()
	Events() <-chan Event
	RenderGame(field *domain.Field, currentID uint32)
}
