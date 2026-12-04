package handlers

import (
	"encoding/json"
	"log"
	"os/exec"
	"strings"

	"github.com/go-git/go-git/v6"
)

type GitHandler struct {
	path           string
	repo           *git.Repository
	trackedAuthors []string
}

// Create a new handler
func NewGitHandler(path string, trackedAuthors []string) *GitHandler {
	g := new(GitHandler)
	g.path = path
	repo, err := git.PlainOpen(path)

	if err != nil {
		log.Printf("Unable to open repo %s\n", err.Error())
	}
	g.repo = repo
	g.trackedAuthors = trackedAuthors
	return g
}

// Execute single gh command on some path
func (g *GitHandler) execGHCommand(args []string, path string) string {
	// GH Must exist since otherwise server crashes anyhow
	binary, _ := exec.LookPath("gh")
	args = append([]string{"gh"}, args...)
	cmd := exec.Cmd{Path: binary, Args: args, Dir: path}
	out, err := cmd.Output()
	if err != nil {
		log.Println("Error when executing gh on %s", path)
		return ""
	}
	return string(out)

}

// Get currently switched "branch" (or ref)
func (g *GitHandler) Branch() string {
	if g.repo == nil {
		return ""
	}
	headRef, err := g.repo.Head()
	if err != nil {
		log.Printf("Unable to fetch branch %s\n", err.Error())
		return ""
	}
	return headRef.Name().Short()
}

func (g *GitHandler) Name() string {
	if g.repo == nil {
		return ""
	}
	remotes, err := g.repo.Remotes()
	if err != nil {
		log.Printf("Unable to fetch branch %s\n", err.Error())
		return ""
	}
	// If no remote return normal branch name
	if len(remotes) == 0 {
		parts := strings.Split(g.path, "/")
		return parts[len(parts)-1]
	}
	// Otherwise return the URL
	urlParts := strings.Split(remotes[0].Config().URLs[0], "/")
	// WARN: This explodes on ?= variants btw
	lastURL := urlParts[len(urlParts)-1]
	return strings.Replace(lastURL, ".git", "", 1)
}

func (g *GitHandler) PRs() int {
	if g.repo == nil {
		return 0
	}
	trackedAuthorsJoined := strings.Join(g.trackedAuthors, ",")
	jsonOutput := g.execGHCommand([]string{"pr", "list", "--author", trackedAuthorsJoined, "--json", "title"}, g.path)
	var unmarshalled []struct{ Title string }
	json.Unmarshal([]byte(jsonOutput), &unmarshalled)
	return len(unmarshalled)
}
