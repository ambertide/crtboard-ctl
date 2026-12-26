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
	Name     string
	Path     string
	Branch   string
	PRs      uint8
	Selected bool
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
		availableRepo.PRs = uint8(gitHandler.PRs())
	}
}
