package runner

import (
	"fmt"
	"os"
	"regexp"

	githubactions "github.com/sethvargo/go-githubactions"

	"github.com/michisec/branchMatchRegex/internal/notify"
	"github.com/michisec/branchMatchRegex/internal/patterns"
)

type Inputs struct {
	Patterns            string
	Path                string
	Branch              string
	Token               string
	FailOnUnmatched     bool
	CommentOnUnmatched  bool
	Comment             string
	UseWildcardPatterns bool
	UseDefaultPatterns  bool
	IgnoreBranches      string
	IgnoreDefaultBranch bool
}

func ReadInputs(action *githubactions.Action) Inputs {
	// Commenting is enabled by default; only an explicit "false" disables it.
	return Inputs{
		Patterns:            action.GetInput("patterns"),
		Path:                action.GetInput("path"),
		Branch:              action.GetInput("branch"),
		Token:               action.GetInput("github-token"),
		FailOnUnmatched:     action.GetInput("failOnUnmatchedPattern") == "true",
		CommentOnUnmatched:  action.GetInput("commentOnUnmatchedPattern") != "false",
		Comment:             action.GetInput("comment"),
		UseWildcardPatterns: action.GetInput("useWildcardPatterns") == "true",
		UseDefaultPatterns:  action.GetInput("useDefaultPatterns") == "true",
		IgnoreBranches:      action.GetInput("ignoreBranches"),
		IgnoreDefaultBranch: action.GetInput("ignoreDefaultBranch") == "true",
	}
}

func Run(action *githubactions.Action, defaultPatterns []byte) error {
	warnDeprecatedTag(action)

	inputs := ReadInputs(action)
	logInputs(action, inputs)

	if ignored, pattern, err := ignoredByPatterns(inputs); err != nil {
		return err
	} else if ignored {
		action.Infof("Skipping branch '%s': matches ignoreBranches pattern '%s'", inputs.Branch, pattern)
		return nil
	}

	if inputs.IgnoreDefaultBranch {
		payload, err := loadEventPayload()
		if err != nil {
			action.Warningf("Could not determine the repository's default branch, so the branch is checked: %s", err)
		} else if isOwnDefaultBranch(payload, inputs.Branch) {
			action.Infof("Skipping branch '%s': branch is the repository's default branch", inputs.Branch)
			return nil
		}
	}

	action.Infof("Checking branch '%s' against provided patterns...", inputs.Branch)

	allPatterns, err := Collect(inputs, defaultPatterns)
	if err != nil {
		return err
	}

	for _, pattern := range allPatterns {
		action.Infof("Checking branch '%s' against pattern: %s", inputs.Branch, pattern)

		matched, err := Match(pattern, inputs.Branch)
		if err != nil {
			return err
		}

		if matched {
			action.Infof("Branch '%s' matches pattern: %s", inputs.Branch, pattern)
			return nil
		}
	}

	if inputs.CommentOnUnmatched {
		if err := notify.PostUnmatched(inputs.Token, inputs.Branch, allPatterns, inputs.Comment); err != nil {
			message := fmt.Sprintf("Could not post comment on pull request: %s", err)
			if notify.IsForbidden(err) {
				message += "; the default GITHUB_TOKEN is read-only for pull requests from forks, " +
					"so pass a write-capable token via the github-token input or post the comment from a trusted workflow " +
					"(see README: Commenting from fork pull requests)"
			}
			action.Warningf("%s", message)
		}
	}

	if inputs.FailOnUnmatched {
		return fmt.Errorf("branch '%s' does not match any patterns", inputs.Branch)
	}

	action.Warningf("Branch '%s' does not match any patterns", inputs.Branch)
	return nil
}

func ignoredByPatterns(inputs Inputs) (bool, string, error) {
	for _, pattern := range patterns.ParseInline(inputs.IgnoreBranches) {
		compiled := pattern
		if inputs.UseWildcardPatterns {
			compiled = patterns.ConvertWildcard(pattern)
		}

		matched, err := Match(compiled, inputs.Branch)
		if err != nil {
			return false, "", fmt.Errorf("invalid ignoreBranches pattern '%s': %w", pattern, err)
		}
		if matched {
			return true, pattern, nil
		}
	}

	return false, "", nil
}

func Collect(inputs Inputs, defaultPatterns []byte) ([]string, error) {
	var allPatterns []string

	allPatterns = append(allPatterns, patterns.ParseInline(inputs.Patterns)...)

	if inputs.UseDefaultPatterns {
		defaults, err := patterns.Parse(defaultPatterns, inputs.UseWildcardPatterns)
		if err != nil {
			return nil, fmt.Errorf("failed to get default patterns: %w", err)
		}
		allPatterns = append(allPatterns, defaults...)
	}

	if inputs.Path != "" {
		fromPath, err := patterns.Load(inputs.Path, inputs.UseWildcardPatterns)
		if err != nil {
			return nil, err
		}
		allPatterns = append(allPatterns, fromPath...)
	}

	return allPatterns, nil
}

func Match(pattern, branch string) (bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(branch), nil
}

func warnDeprecatedTag(action *githubactions.Action) {
	ref := os.Getenv("GITHUB_ACTION_REF")
	if ref != "v1" && ref != "v2" {
		return
	}

	action.Warningf("You are using a deprecated floating tag (%s). This tag is no longer updated. "+
		"Please pin to a specific SemVer tag (e.g., v3.0.0) or a commit SHA for better security and stability.", ref)
}

func logInputs(action *githubactions.Action, inputs Inputs) {
	action.Debugf("Patterns: %s", inputs.Patterns)
	action.Debugf("Path: %s", inputs.Path)
	action.Debugf("Fail on unmatched pattern: %t", inputs.FailOnUnmatched)
	action.Debugf("Comment on unmatched pattern: %t", inputs.CommentOnUnmatched)
	action.Debugf("Comment template: %s", inputs.Comment)
	action.Debugf("Use wildcard patterns: %t", inputs.UseWildcardPatterns)
	action.Debugf("Use default patterns: %t", inputs.UseDefaultPatterns)
	action.Debugf("Ignore branches: %s", inputs.IgnoreBranches)
	action.Debugf("Ignore default branch: %t", inputs.IgnoreDefaultBranch)
	action.Debugf("Branch: %s", inputs.Branch)
}
