package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"

	"crt.amberti.de/crtboardd/handlers"
)

/** These are like config types from .crtboardrc.json */

type AsanaModule struct {
	/** This is used by Asana REST API */
	PersonalAccessKey string
}

type GitModule struct {
	/** Abs paths to git repos crtboardctl may access */
	AvailableRepos []string
	TrackedAuthors []string
}

type Modules struct {
	Git   *GitModule
	Asana *AsanaModule
}

type LocalConfig struct {
	Modules Modules
	// Can be used to configure where the web interface is
	CrtboardWebHost           string
	AllowRequestSignatureSkip bool
}

/** These are the realised types */

type AvailableProject struct {
	Name     string
	Columns  string
	Selected bool
}

type AvailableGitRepo struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Branch   string `json:"branch"`
	PRs      int    `json:"PRs"`
	Selected bool   `json:"selected"`
}

type GitEventData struct {
	Name       *string `json:"name"`
	Branch     *string `json:"branch"`
	NewPrCount *int    `json:"newPrCount"`
}

type GitEvent struct {
	Type string       `json:"type"`
	Data GitEventData `json:"data"`
}

// Create a git switch event, call after changing bracnh name.
func (r *AvailableGitRepo) EmitGitSwitchEvent() GitEvent {
	event := GitEvent{}
	event.Type = "git/switch"
	eventData := GitEventData{}
	eventData.Branch = &r.Branch
	eventData.Name = &r.Name
	return event
}

func (r *AvailableGitRepo) EmitGitPRCountChangeEvent() GitEvent {
	event := GitEvent{}
	event.Type = "git/pr_count_change"
	eventData := GitEventData{}
	eventData.Name = &r.Branch
	eventData.NewPrCount = &r.PRs
	return event
}

// Caculate the new values for a git repo, set them
// and return a slice of events emitted.
func (r *AvailableGitRepo) update(c *Config) []GitEvent {
	events := []GitEvent{}
	handler := handlers.NewGitHandler(r.Path, c.Local.Modules.Git.TrackedAuthors)
	newBranch := handler.Branch()
	if newBranch != r.Branch {
		r.Branch = newBranch
		events = append(events, r.EmitGitSwitchEvent())
	}

	newPRCount := handler.PRs()

	if newPRCount != r.PRs {
		r.PRs = newPRCount
		events = append(events, r.EmitGitPRCountChangeEvent())
	}

	return events
}

/** Realised app config */
type Config struct {
	Local             LocalConfig
	AvailableGitRepos []AvailableGitRepo
	AvailableProjects []AvailableProject
}

// Try to locate and get the contents of the crtboardrc.json
func findRCFileContents() ([]byte, error) {
	c, err := os.ReadFile(".crtboardrc.json")
	if err == nil {
		return c, nil
	} // Otherwise try the parent directory
	c, err = os.ReadFile("../.crtboardrc.json")
	if err == nil {
		return c, nil
	} // Otherwise try the home directory
	c, err = os.ReadFile("~/.crtboardrc.json")
	if err != nil {
		return []byte{}, errors.New("Unable to find configuration")
	}
	return c, nil
}

// Find the .crtboardrc.json file and initialise it to config
// this does not however populate the asana and such and such
func NewConfig() *Config {
	configBytes, err := findRCFileContents()
	if err != nil {
		log.Fatal("Failed to locate proper configuration")
		panic(err)
	}
	localConfig := new(LocalConfig)
	parseErr := json.Unmarshal(configBytes, localConfig)

	if localConfig == nil || parseErr != nil {
		log.Fatal("Unable to properly parse config, possibly malformed")
		panic(parseErr)
	}

	config := new(Config)
	config.Local = *localConfig
	config.AvailableGitRepos = make([]AvailableGitRepo, len(localConfig.Modules.Git.AvailableRepos))
	config.AvailableProjects = []AvailableProject{}
	// Initial initialisation for repos
	for index, allowedRepoPath := range localConfig.Modules.Git.AvailableRepos {
		config.AvailableGitRepos[index] = AvailableGitRepo{Path: allowedRepoPath}
	}
	return config
}

// Realize a config, ie: discover git repos,
// populate Asana stuff, etc.
func (c *Config) Realize() {
	for i := range c.AvailableGitRepos {
		// Below is necessary because go has no _, &availableRepo
		// semantics,
		// see https://stackoverflow.com/a/4963886
		availableRepo := &c.AvailableGitRepos[i]
		gitHandler := handlers.NewGitHandler(availableRepo.Path, c.Local.Modules.Git.TrackedAuthors)
		availableRepo.Branch = gitHandler.Branch()
		availableRepo.Name = gitHandler.Name()
		availableRepo.PRs = gitHandler.PRs()
	}
}

// Get an array of pointers to available git repos
func (c *Config) GetGitReposByTrackStatus(selected bool) []*AvailableGitRepo {
	repos := make([]*AvailableGitRepo, len(c.AvailableGitRepos))
	n := 0
	for i, repo := range c.AvailableGitRepos {
		if selected == repo.Selected {
			repos[n] = &c.AvailableGitRepos[i]
			n++
		}
	}
	repos = repos[:n]
	return repos
}

// Update tracked repos and return their events
func (c *Config) UpdateTrackedGitRepos() []GitEvent {
	trackedRepos := c.GetGitReposByTrackStatus(true)
	events := []GitEvent{}
	for _, repo := range trackedRepos {
		emittedEventsDuringUpdate := repo.update(c)
		events = append(events, emittedEventsDuringUpdate...)
	}
	return events
}
