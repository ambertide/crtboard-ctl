package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func statusHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "Ok!")
}

func main() {
	r := chi.NewRouter()
	app := newApp()

	// A good base middleware stack
	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromRemoteAddr) // pick one ClientIPFrom* based on your infra, see below
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Set a timeout value on the request context (ctx), that will signal
	// through ctx.Done() that the request has timed out and further
	// processing should be stopped.
	r.Use(middleware.Timeout(60 * time.Second))

	r.Get("/", statusHandler)
	r.Route("/config", func(r chi.Router) {
		r.Get("/", app.getConfig)
	})
	r.Route("/resource", func(r chi.Router) {
		r.Route("/asana", func(r chi.Router) {

		})
	})
	r.Route("/pair", func(r chi.Router) {
		r.Get("/flow", app.startAuthFlow)
		r.Put("/client/{clientID}", app.pairClient)
	})

	log.Fatal(http.ListenAndServe(":1024", r))
}
