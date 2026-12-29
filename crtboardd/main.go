package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/yaronf/httpsign"
)

func statusHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "Ok!")
}

func CommonHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
		w.Header().Set("Nonce", uuid.NewV7().String())
		next.ServeHTTP(w, r)
	})
}

func makeSessionMiddleware(app *app) func(http.Handler) http.Handler {
	// We manage the sessions by binding the cookie value of
	// client-id to ctx clientID, since we use http message
	// signing to establish the provinance of a client -- server
	// connection this works like a single user website.
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Those have special auth stuff inside them
			// otherwise check if the user have a session id
			if app.Config.Local.AllowRequestSignatureSkip && r.Header.Get("crtboardd-skip-signature") == "true" {
				log.Println("Skipping auth per configuration and request header")
				ctx := context.WithValue(r.Context(), "clientID", "0")
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			clientID := r.Header.Get("client-id")
			activeClient, clientFound := app.ActiveConnections[clientID]
			if clientFound {
				// Verify the HTTP Message is properly signed
				// by the client's private key
				config := httpsign.NewVerifyConfig().SetKeyID("crtboard-client-key").SetVerifyCreated(false)
				verifier, err := httpsign.NewMLDSA44Verifier(activeClient.ClientKey, config, httpsign.Headers("@method", "@authority", "@path", "@query", "content-digest", "timestamp", "nonce", "client-id"))
				// TODO: Set NONCE validation here
				if err == nil {
					verificationErr := httpsign.VerifyRequest("sig1", *verifier, r)
					if verificationErr == nil {
						// easier reach for future
						ctx := context.WithValue(r.Context(), "clientID", clientID)
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}
					log.Println("Verification failed %s", verificationErr)
				} else {
					log.Println("Could not find client!")
				}
			}
			// otherwise if we reached this block we are fucked, user is like, evil or sth.
			http.Error(w, http.StatusText(403), 403)
			return
		})
	}
}

// Create the response signing middleware using the app
func makeResponseSignMiddleware(app *app) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fetchSigner := func(res http.Response, r *http.Request) (string, *httpsign.Signer) {
			clientID, ok := r.Context().Value("clientID").(string)
			if ok {
				conn := app.ActiveConnections[clientID]
				sigName := "sig1"
				signer, _ := httpsign.NewMLDSA44Signer(conn.ServerKey, httpsign.NewSignConfig().SetKeyID("crtboard-server-key"),
					httpsign.Headers("@status", "content-digest", "timestamp", "nonce"))
				return sigName, signer
			} else {
				log.Println("Unable to create the signer!")
			}
			return "", nil
		}

		config := httpsign.NewHandlerConfig().SetFetchSigner(fetchSigner).SetComputeDigest(true)
		return httpsign.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
			return
		}), *config)
	}
}

func main() {
	r := chi.NewRouter()
	app := newApp()
	sessionMiddleware := makeSessionMiddleware(app)
	responseSignMiddleware := makeResponseSignMiddleware(app)

	r.Use(cors.Handler(cors.Options{
		// AllowedOrigins:   []string{"https://foo.com"}, // Use this to allow specific origin hosts
		AllowedOrigins: []string{"*"},
		// AllowOriginFunc:  func(r *http.Request, origin string) bool { return true },
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "QUERY"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "Content-Digest", "Signature", "Signature-Input", "Nonce", "Timestamp", "client-id"},
		ExposedHeaders:   []string{"Link", "Content-Digest", "Signature", "Signature-Input", "Nonce", "Timestamp", "client-id"},
		AllowCredentials: false,
		MaxAge:           300, // Maximum value not ignored by any of major browsers
	}))

	// A good base middleware stack
	r.Use(middleware.RequestID)
	r.Use(middleware.ClientIPFromRemoteAddr) // pick one ClientIPFrom* based on your infra, see below
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(CommonHeadersMiddleware)

	r.Get("/", statusHandler)
	r.Route("/config", func(r chi.Router) {
		r.Get("/", app.getConfig)
	})

	r.Route("/pair", func(r chi.Router) {
		r.Use(middleware.Timeout(60 * time.Second))
		r.Get("/flow", app.startAuthFlow)
		r.Put("/client/{clientID}", app.pairClient)
		r.Get("/client", app.GetClients)
	})

	// Authenticated routes
	r.Group(func(r chi.Router) {
		r.Use(sessionMiddleware)
		r.Get("/events", app.GetEventStream)
		r.Group(func(r chi.Router) {
			r.Use(middleware.Timeout(60 * time.Second))
			// Even more authenticated routes,
			// ie: two way auth from server too!
			r.Use(responseSignMiddleware)
			r.Get("/status", app.Status)
			r.Route("/resource", func(r chi.Router) {
				r.Route("/asana", func(r chi.Router) {

				})
				r.Route("/git", func(r chi.Router) {
					r.Get("/", app.GetAvailableGitResources)
					r.Query("/", app.QueryGitResources)
					r.Put("/{repo}/selected", app.SelectGitRepo)
					r.Delete("/{repo}/selected", app.DeselectGitRepo)
				})
			})
		})
	})
	log.Fatal(http.ListenAndServe(":1024", r))
}
