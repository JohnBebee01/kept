//go:build ios

package main

import (
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	mvui "kept/cmd/kept/ui"
)

func main() {
	nsgo.Run(func(app *core.Scope) core.Node {
		dataDir := app.DataDir()
		if dataDir == "" {
			home, _ := os.UserHomeDir()
			dataDir = filepath.Join(home, "Library", "Application Support", "Kept")
		}
		_ = os.MkdirAll(dataDir, 0o700)
		model := mvui.NewAppModel(app, dataDir)
		return mvui.MainWindowView(app, model)
	})
}
