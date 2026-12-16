package step

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
)

// terraform writes colour codes between "Error: " and the name of the error.
var cycleError = regexp.MustCompile(`Error: (?:\x1b\[[0-9;]*m)*Cycle`)

// TerraformApply creates a step that runs terraform apply with the provided arguments.
//
// If terraform stops with a dependency cycle, the step first applies all changes
// without the destroys and then applies again, which only destroys. Such a cycle
// happens when an apply removes resources and Terraform before 1.10 wrote the
// state: it could store wrong create_before_destroy values, see
// https://github.com/hashicorp/terraform/issues/35966. Terraform finds the cycle
// before it changes anything.
func TerraformApply(workspace string, args ...string) Step {
	return func() error {
		cycle, err := terraformApply(workspace, args)
		if !cycle {
			return err
		}

		fmt.Println("Terraform stopped because of a dependency cycle and has not changed anything. " +
			"Applying all changes without the removals first, then the removals.")
		targets, targetsErr := terraformChangeTargets(workspace, args)
		if targetsErr != nil {
			return fmt.Errorf("could not find the changes to apply after a dependency cycle: %w", targetsErr)
		}
		if len(targets) == 0 {
			return err
		}
		if _, err = terraformApply(workspace, slices.Concat(targets, args)); err != nil {
			return err
		}
		_, err = terraformApply(workspace, args)
		return err
	}
}

// terraformApply runs terraform apply once and reports whether it stopped with a dependency cycle.
func terraformApply(workspace string, args []string) (bool, error) {
	command := createCommand("terraform", slices.Concat([]string{"apply", "-auto-approve"}, args)...)
	command.Env = append(command.Env, tfWorkspaceEnv(workspace))
	var stderr bytes.Buffer
	command.Stderr = io.MultiWriter(os.Stderr, &stderr)
	err := runCommand("could not apply: %v", command)()
	return err != nil && cycleError.Match(stderr.Bytes()), err
}

// terraformChangeTargets returns a -target argument for each resource that the plan creates,
// updates or replaces, but not for those that it only destroys.
func terraformChangeTargets(workspace string, args []string) ([]string, error) {
	dir, err := os.MkdirTemp("", "")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // the plan can hold secrets, but the directory is readable by the user only
	planFile := filepath.Join(dir, "plan")

	plan := createCommand("terraform", slices.Concat([]string{"plan", "-out=" + planFile}, args)...)
	plan.Env = append(plan.Env, tfWorkspaceEnv(workspace))
	plan.Stdout = io.Discard
	var stderr bytes.Buffer
	plan.Stderr = &stderr
	// The plan ends with the same cycle, but terraform writes the plan file before it.
	if err := runCommand("could not plan: %v", plan)(); err != nil && !cycleError.Match(stderr.Bytes()) {
		_, _ = os.Stderr.Write(stderr.Bytes())
		return nil, err
	}

	var out bytes.Buffer
	show := createCommand("terraform", "show", "-json", planFile)
	show.Env = append(show.Env, tfWorkspaceEnv(workspace))
	show.Stdout = &out
	if err := runCommand("could not read the plan: %v", show)(); err != nil {
		return nil, err
	}

	var changes struct {
		ResourceChanges []struct {
			Address string `json:"address"`
			Change  struct {
				Actions []string `json:"actions"`
			} `json:"change"`
		} `json:"resource_changes"`
	}
	if err := json.Unmarshal(out.Bytes(), &changes); err != nil {
		return nil, fmt.Errorf("could not read the plan: %w", err)
	}

	var targets []string
	for _, c := range changes.ResourceChanges {
		if slices.Contains(c.Change.Actions, "create") || slices.Contains(c.Change.Actions, "update") {
			targets = append(targets, "-target="+c.Address)
		}
	}
	return targets, nil
}

func tfWorkspaceEnv(workspace string) string {
	return fmt.Sprintf("TF_WORKSPACE=%v", workspace)
}
