package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// eventPayload contains the parts of the workflow event payload that are
// needed to identify the repository's own default branch.
type eventPayload struct {
	Repository *struct {
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	} `json:"repository"`
	PullRequest *struct {
		Head *struct {
			Repo *struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
	} `json:"pull_request"`
}

func loadEventPayload() (*eventPayload, error) {
	path := os.Getenv("GITHUB_EVENT_PATH")
	if path == "" {
		return nil, fmt.Errorf("missing GITHUB_EVENT_PATH")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read event payload: %w", err)
	}

	var payload eventPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("parse event payload: %w", err)
	}

	return &payload, nil
}

// isOwnDefaultBranch reports whether branch is the default branch of the
// repository running the workflow. For pull requests, the head repository must
// be the same repository, so a fork branch that happens to share the default
// branch name is still checked.
func isOwnDefaultBranch(payload *eventPayload, branch string) bool {
	if payload == nil || payload.Repository == nil {
		return false
	}
	if payload.Repository.DefaultBranch == "" || branch != payload.Repository.DefaultBranch {
		return false
	}

	// A push or other non-pull-request event has no head repository and always
	// belongs to the repository itself.
	if payload.PullRequest == nil {
		return true
	}

	if payload.PullRequest.Head == nil || payload.PullRequest.Head.Repo == nil {
		return false
	}

	head := payload.PullRequest.Head.Repo.FullName
	if head == "" {
		return false
	}

	base := payload.Repository.FullName
	if base == "" {
		base = os.Getenv("GITHUB_REPOSITORY")
	}

	return base != "" && strings.EqualFold(head, base)
}
