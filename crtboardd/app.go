package main

import (
	"encoding/json"
	"net/http"
)

type app struct {
	Config Config
}

func newApp() *app {
	app := new(app)
	app.Config = *NewConfig()
	app.Config.Realize()
	return app
}

// Get the currently executing config
func (app *app) getConfig(w http.ResponseWriter, r *http.Request) {
	bytes, err := json.Marshal(app.Config)
	if err != nil {
		http.Error(w, http.StatusText(500), 500)
		return
	}
	// Otherwise return the bytes.
	w.Header().Set("Content-Type", "application/json")
	w.Write(bytes)
}
