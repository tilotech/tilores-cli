package step

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeTerraform logs its workspace and arguments and fails as the file "fail" says:
// "cycle" at the first apply, "changes" at the apply with targets, "plan" at the plan after
// the cycle, "other" at every apply. Like terraform, a plan after a cycle ends with the cycle too.
const fakeTerraform = `#!/bin/sh
echo "$TF_WORKSPACE: $*" | sed "s#-out=[^ ]*#-out=PLAN#; s#-json .*#-json PLAN#" >> "$FAKE_DIR/calls"
fail=$(cat "$FAKE_DIR/fail")
case "$1" in
apply)
  case "$*" in *-target=*) targeted=yes ;; esac
  if [ "$fail" = other ] || { [ "$fail" = changes ] && [ "$targeted" = yes ]; }; then
    echo "Error: access denied" >&2; exit 1
  fi
  if [ "$fail" != none ] && [ ! -e "$FAKE_DIR/cycled" ]; then
    touch "$FAKE_DIR/cycled"
    printf '\033[31mError: \033[0m\033[0m\033[1mCycle: a, b\033[0m\n' >&2; exit 1
  fi ;;
plan)
  if [ "$fail" = plan ]; then echo "Error: access denied" >&2; exit 1; fi
  printf '\033[31mError: \033[0m\033[1mCycle: a, b\033[0m\n' >&2; exit 1 ;;
show)
  cat "$FAKE_DIR/plan.json" ;;
esac
`

const fakePlan = `{"resource_changes": [
  {"address": "aws_a.updated", "change": {"actions": ["update"]}},
  {"address": "module.m[0].aws_b.created[\"key\"]", "change": {"actions": ["create"]}},
  {"address": "aws_c.replaced", "change": {"actions": ["create", "delete"]}},
  {"address": "aws_d.unchanged", "change": {"actions": ["no-op"]}},
  {"address": "aws_e.removed", "change": {"actions": ["delete"]}},
  {"address": "data.aws_f.read", "change": {"actions": ["read"]}}
]}`

func TestTerraformApply(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake terraform is a shell script")
	}

	apply := "ws: apply -auto-approve -var=x=y"
	plan := []string{"ws: plan -out=PLAN -var=x=y", "ws: show -json PLAN"}
	changes := `ws: apply -auto-approve -target=aws_a.updated -target=module.m[0].aws_b.created["key"] -target=aws_c.replaced -var=x=y`

	cases := map[string]struct {
		fail        string
		plan        string
		expectCalls []string
		expectError bool
	}{
		"no cycle": {
			fail:        "none",
			expectCalls: []string{apply},
		},
		"cycle": {
			fail:        "cycle",
			plan:        fakePlan,
			expectCalls: []string{apply, plan[0], plan[1], changes, apply},
		},
		"cycle and the changes fail": {
			fail:        "changes",
			plan:        fakePlan,
			expectCalls: []string{apply, plan[0], plan[1], changes},
			expectError: true,
		},
		"cycle without changes": {
			fail:        "cycle",
			plan:        `{"resource_changes": [{"address": "aws_e.removed", "change": {"actions": ["delete"]}}]}`,
			expectCalls: []string{apply, plan[0], plan[1]},
			expectError: true,
		},
		"cycle and the plan fails": {
			fail:        "plan",
			expectCalls: []string{apply, plan[0]},
			expectError: true,
		},
		"other error": {
			fail:        "other",
			expectCalls: []string{apply},
			expectError: true,
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "terraform"), []byte(fakeTerraform), 0o700)) //nolint:gosec // must be executable
			require.NoError(t, os.WriteFile(filepath.Join(dir, "fail"), []byte(c.fail), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "plan.json"), []byte(c.plan), 0o600))
			t.Setenv("FAKE_DIR", dir)
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			err := TerraformApply("ws", "-var=x=y")()

			if c.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls"))
			require.NoError(t, err)
			assert.Equal(t, c.expectCalls, strings.Split(strings.TrimSpace(string(calls)), "\n"))
		})
	}
}
