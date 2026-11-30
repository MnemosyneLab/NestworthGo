package main

import (
	nestworthapp "github.com/waltwang/nestworth-go/internal/application"
	"github.com/waltwang/nestworth-go/internal/assistant"
	"github.com/waltwang/nestworth-go/internal/assistantdesktop"
	"github.com/waltwang/nestworth-go/internal/infrastructure/sqlite"
)

func openAssistantRuntime(app *nestworthapp.Service, databasePath, settingsPath string, database *sqlite.DB) (*assistant.Runtime, error) {
	return assistantdesktop.Open(app, databasePath, settingsPath, database)
}
