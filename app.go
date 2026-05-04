package main

import (
	"context"

	application "AnySearch/internal/app"
	"AnySearch/internal/core/model"
)

// App is the Wails binding entrypoint.
type App struct {
	ctx     context.Context
	service *application.Service
}

// NewApp creates a new App application struct.
func NewApp() *App {
	return &App{
		service: application.NewService(),
	}
}

// startup is called when the app starts.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.service.Startup(ctx)
}

func (a *App) Search(query string, limit int, offset int) (model.SearchResponse, error) {
	return a.service.Search(model.SearchRequest{
		Query:  query,
		Limit:  limit,
		Offset: offset,
	})
}

func (a *App) SearchAdvanced(request model.SearchRequest) (model.SearchResponse, error) {
	return a.service.Search(request)
}

func (a *App) GetIndexStats() (model.IndexStats, error) {
	return a.service.GetIndexStats(), nil
}

func (a *App) GetSettings() (model.Settings, error) {
	return a.service.GetSettings(), nil
}

func (a *App) SaveSettings(settings model.Settings) error {
	return a.service.SaveSettings(settings)
}

func (a *App) StartIndex(paths []string) error {
	return a.service.StartIndex(paths)
}

func (a *App) RebuildIndex(path string) error {
	return a.service.RebuildIndex(path)
}

func (a *App) PauseIndexing() error {
	return a.service.PauseIndexing()
}

func (a *App) ResumeIndexing() error {
	return a.service.ResumeIndexing()
}

func (a *App) UpdateIndexingMode(background bool, priority string) error {
	return a.service.UpdateIndexingMode(background, priority)
}

func (a *App) ResetIndexState() error {
	return a.service.ResetIndexState()
}
