package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"crt.amberti.de/crtboardd/auth"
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

// Create a private public key pair to connect to a client
func (app *app) startAuthFlow(w http.ResponseWriter, r *http.Request) {
	puK, err := auth.GenerateOutgoingKeyPair(app.Config.Local.CrtboardWebHost)
	if err != nil {
		http.Error(w, http.StatusText(401), 401)
	}
	var urlBuilder strings.Builder
	urlBuilder.WriteString("http://")
	urlBuilder.WriteString(app.Config.Local.CrtboardWebHost)
	urlBuilder.WriteString("/pair?hostname=")
	urlBuilder.WriteString(r.Host)
	urlBuilder.WriteString("&puk=")
	urlBuilder.WriteString(base64.URLEncoding.EncodeToString(puK))
	http.Redirect(w, r, urlBuilder.String(), 302)
}

func (app *app) pairClient(w http.ResponseWriter, r *http.Request) {

}
