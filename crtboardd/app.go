package main

import (
	"crypto/mldsa"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"uuid"

	"crt.amberti.de/crtboardd/auth"
	"github.com/go-chi/chi/v5"
	"github.com/go-jose/go-jose/v5"
)

type connection struct {
	Client string
	// key used to sign responses for a connection
	ServerKey *mldsa.PrivateKey
	// Key expected by client to be used
	ClientKey *mldsa.PublicKey
}

type app struct {
	Config             Config
	PendingConnections map[string]connection
	ActiveConnections  map[string]connection
}

func newApp() *app {
	app := new(app)
	app.Config = *NewConfig()
	app.Config.Realize()
	app.PendingConnections = map[string]connection{}
	app.ActiveConnections = map[string]connection{}
	if app.Config.Local.AllowRequestSignatureSkip {
		app.setMockConfig()
		log.Println("Set mock key for response signing!")
	}
	return app
}

func (app *app) setMockConfig() {
	var conn connection
	key, _ := auth.GenerateOutgoingKeyPair(app.Config.Local.CrtboardWebHost)
	conn.ServerKey = key
	conn.Client = "mock"
	conn.ClientKey = key.PublicKey()
	app.ActiveConnections["0"] = conn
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
	key, err := auth.GenerateOutgoingKeyPair(app.Config.Local.CrtboardWebHost)
	uuid := uuid.NewV7().String()
	app.PendingConnections[uuid] = connection{Client: "", ServerKey: key, ClientKey: nil}
	if err != nil {
		http.Error(w, http.StatusText(401), 401)
	}
	var urlBuilder strings.Builder
	urlBuilder.WriteString("http://")
	urlBuilder.WriteString(app.Config.Local.CrtboardWebHost)
	urlBuilder.WriteString("/pair?hostname=")
	urlBuilder.WriteString(r.Host)
	urlBuilder.WriteString("&puk=")
	urlBuilder.WriteString(base64.URLEncoding.EncodeToString(key.PublicKey().Bytes()))
	http.Redirect(w, r, urlBuilder.String(), 302)
}

func (app *app) pairClient(w http.ResponseWriter, r *http.Request) {
	clientID := chi.URLParam(r, "clientID")
	defer r.Body.Close()
	jsonBody := struct {
		ServerPublicKey string `json:"serverPublicKey"`
		ClientPublicKey string `json:"clientPublicKey"`
	}{}
	err := json.UnmarshalRead(r.Body, &jsonBody)
	if err != nil {
		log.Println("Unable to parse due pair complete request")
		log.Println(err)
		http.Error(w, http.StatusText(401), 401)
		return
	}
	// After the pair returns we need to find the corresponding pending connection
	var foundUUID string
	var foundCandidate connection
	for uuid, candidate := range app.PendingConnections {
		b64EncodedString := base64.URLEncoding.EncodeToString(candidate.ServerKey.PublicKey().Bytes())
		if b64EncodedString == jsonBody.ServerPublicKey {
			// ie: we found the key we came for, it was authenticated
			// we need to import the ML-DSA-44 public key and promote this connection to an
			// active connection
			foundUUID = uuid
			foundCandidate = candidate
			break
		}
	}
	defer delete(app.PendingConnections, foundUUID)
	clientPublicKey, err := auth.ImportIncomingKey(jsonBody.ClientPublicKey)
	if err != nil {
		log.Println("Unable to import public ML-DSA-44 Key due to %s", err)
		http.Error(w, http.StatusText(401), 401)
		return
	}
	foundCandidate.ClientKey = clientPublicKey
	foundCandidate.Client = clientID
	app.ActiveConnections[clientID] = foundCandidate
	// finally let's return a meaningful thing.
	w.WriteHeader(http.StatusCreated)
}

type base64ConnectionRecord struct {
	Client string `json:"client"`
	Server string `json:"server"`
}

// Get a list of all clients
func (app *app) GetClients(w http.ResponseWriter, r *http.Request) {
	connections := struct {
		ActiveConnections  map[string]base64ConnectionRecord `json:"activeConnections"`
		PendingConnections map[string]base64ConnectionRecord `json:"pendingConnections"`
	}{}

	connections.ActiveConnections = map[string]base64ConnectionRecord{}
	connections.PendingConnections = map[string]base64ConnectionRecord{}

	for uuid, pendingConn := range app.PendingConnections {
		var record base64ConnectionRecord
		record.Server = base64.URLEncoding.EncodeToString(pendingConn.ServerKey.PublicKey().Bytes())
		record.Client = base64.URLEncoding.EncodeToString(pendingConn.ClientKey.Bytes())
		connections.PendingConnections[uuid] = record
	}

	// And same for connected ones

	for name, activeConn := range app.ActiveConnections {
		var record base64ConnectionRecord
		record.Server = base64.URLEncoding.EncodeToString(activeConn.ServerKey.PublicKey().Bytes())
		record.Client = base64.URLEncoding.EncodeToString(activeConn.ClientKey.Bytes())
		connections.ActiveConnections[name] = record
	}

	bytes, err := json.Marshal(connections)

	if len(connections.ActiveConnections) == 0 && len(connections.PendingConnections) == 0 {
		http.Error(w, http.StatusText(404), 404)
		return
	}

	if err != nil {
		log.Println("Unable to get connections due to %s", err)
		http.Error(w, http.StatusText(500), 500)
		return
	}

	w.Write(bytes)
	w.WriteHeader(http.StatusOK)
}

func (app *app) Status(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, "{\"status\": \"Ok!\"}")
}

func (app *app) GetAvailableGitResources(w http.ResponseWriter, r *http.Request) {
	repoNames := make([]string, len(app.Config.AvailableGitRepos))
	for i, repo := range app.Config.AvailableGitRepos {
		repoNames[i] = repo.Name
	}
	json.MarshalWrite(w, struct {
		Repos []string `json:"repos"`
	}{Repos: repoNames})
}

type filter struct {
	Selected bool `json:"selected"`
}

func (app *app) QueryGitResources(w http.ResponseWriter, r *http.Request) {
	currentFilter := filter{}
	err := json.UnmarshalRead(r.Body, &currentFilter)
	if err != nil {
		log.Println(err.Error())
		http.Error(w, http.StatusText(400), 400)
		return
	}
	repos := app.Config.GetGitReposByTrackStatus(currentFilter.Selected)
	repoNames := make([]string, len(repos))
	for i, repo := range repos {
		if currentFilter.Selected == repo.Selected {
			repoNames[i] = repo.Name
		}
	}
	json.MarshalWrite(
		w,
		struct {
			Repos  []string `json:"repos"`
			Filter filter   `json:"filter"`
		}{
			Repos:  repoNames,
			Filter: currentFilter,
		},
	)
}

// Get a pointer to a repository
func (app *app) findRepo(repo string) *AvailableGitRepo {
	for i, maybeRepo := range app.Config.AvailableGitRepos {
		if maybeRepo.Name == repo {
			return &app.Config.AvailableGitRepos[i]
		}
	}
	return nil
}

func (app *app) SelectGitRepo(w http.ResponseWriter, r *http.Request) {
	repo := chi.URLParam(r, "repo")
	if repo == "" {
		log.Println("Did not provide git repo")
		http.Error(w, http.StatusText(400), 400)
		return
	}
	maybeRepo := app.findRepo(repo)
	if maybeRepo == nil {
		log.Println("Could not find %s", repo)
		http.Error(w, http.StatusText(400), 400)
		return
	}
	maybeRepo.Selected = true
	json.MarshalWrite(w, maybeRepo)
}

func (app *app) DeselectGitRepo(w http.ResponseWriter, r *http.Request) {
	repo := chi.URLParam(r, "repo")
	if repo == "" {
		log.Println("Did not provide git repo")
		http.Error(w, http.StatusText(400), 400)
		return
	}
	maybeRepo := app.findRepo(repo)
	if maybeRepo == nil {
		log.Println("Could not find %s", repo)
		http.Error(w, http.StatusText(400), 400)
		return
	}
	maybeRepo.Selected = false
	// 204 Empty should be empty but signature requires a content-digest even for empty string
	// In https://crypto.stackexchange.com/a/26135 it is established this is the sha256 for ""
	w.Header().Set("Content-Digest", "sha-256=:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855=:")
	w.WriteHeader(204)
}

type StreamEvent struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

type StreamEventWithNonce struct {
	Type  string `json:"type"`
	Data  any    `json:"data"`
	Nonce string `json:"nonce"`
}

func (app *app) emitPing(_ ...any) StreamEvent {
	return StreamEvent{
		Type: "ping",
		Data: "pong",
	}
}

// Emit a single git event
func (app *app) emitGitEvent(eventsAndUnused ...any) StreamEvent {
	repoEvent, ok := eventsAndUnused[0].(GitEvent)
	if ok {
		return StreamEvent{
			Type: repoEvent.Type,
			Data: repoEvent.Data,
		}
	}
	return StreamEvent{
		Type: "invalid",
		Data: "null",
	}
}

// Wrap an emitter handler with a signer so that the emitted events
// are signed into JWS.
func (app *app) makeSignedEmitter(signer jose.Signer, emitter func(args ...any) StreamEvent) func(args ...any) (string, StreamEventWithNonce) {
	return func(args ...any) (string, StreamEventWithNonce) {
		event := emitter(args...)
		eventWithNonce := StreamEventWithNonce{
			Type:  event.Type,
			Data:  event.Data,
			Nonce: uuid.NewV7().String(),
		}
		marshalledString, err := json.Marshal(eventWithNonce)
		if err != nil {
			log.Println("Unable to marshall an event: %s", err.Error())
			return "", eventWithNonce
		}

		signedPayload, signErr := signer.Sign(marshalledString)

		if signErr != nil {
			log.Println("Unable to sign an event: %s", err.Error())
			return "", eventWithNonce
		}

		maybeCompactSerialized, _ := signedPayload.CompactSerialize()
		return maybeCompactSerialized, eventWithNonce
	}
}

// Turn a marshalled stream event emitter to emit their events to an io.Writer in
// HTTP SSE format
func (app *app) makeSSEEmitter(w http.ResponseWriter, rc *http.ResponseController, emitter func(args ...any) (string, StreamEventWithNonce)) func(args ...any) {
	return func(args ...any) {
		marshalledEvent, originalEvent := emitter(args...)
		_, err := fmt.Fprintf(w, "event: %s\nid: %s\ndata: %s\n\n", originalEvent.Type, originalEvent.Nonce, marshalledEvent)
		if err != nil {
			log.Println("Unable to emit encoded string payload")
			return
		}
		err = rc.Flush()

		if err != nil {
			log.Println("Unable to flush the buffer")
			return
		}
	}
}

func (app *app) GetEventStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	// Create a channel for client disconnection
	clientGone := r.Context().Done()
	clientID, ok := r.Context().Value("clientID").(string)
	if !ok {
		log.Println("Unable to get client")
		http.Error(w, http.StatusText(403), 403)
		return
	}
	signingKeyForServer := app.ActiveConnections[clientID].ServerKey

	if signingKeyForServer == nil {
		log.Println("Unable get create signing key")
		http.Error(w, http.StatusText(403), 403)
		return
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.MLDSA44, Key: signingKeyForServer}, nil)

	if err != nil {
		log.Println("Unable to create signer")
		http.Error(w, http.StatusText(403), 403)
		return
	}

	rc := http.NewResponseController(w)
	pingTimer := time.NewTicker(time.Second)
	gitTimer := time.NewTicker(5 * time.Second)

	emitPing := app.makeSSEEmitter(w, rc, app.makeSignedEmitter(signer, app.emitPing))
	emitGitEvent := app.makeSSEEmitter(w, rc, app.makeSignedEmitter(signer, app.emitGitEvent))

	defer pingTimer.Stop()
	for {
		select {
		case <-clientGone:
			fmt.Println("Client disconnected")
			return
		case <-pingTimer.C:
			emitPing()
		case <-gitTimer.C:
			gitEvents := app.Config.UpdateTrackedGitRepos()
			for _, repoEvent := range gitEvents {
				emitGitEvent(repoEvent)
			}
		}
	}
}
