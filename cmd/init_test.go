package cmd

import (
	"io/ioutil"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInit(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping test in short mode")
	}
	cases := map[string]struct {
		args                 []string
		modulePathFlag       string
		expectFilesExist     []string
		expectFilesToContain map[string]string
	}{
		"create project with path argument": {
			args: []string{"foobar"},
			expectFilesExist: []string{
				"foobar/go.mod",
				"foobar/gqlgen.yml",
				"foobar/cmd/api/main.go",
				"foobar/deployment/tilores/main.tf",
				"foobar/rule-config.json",
				"foobar/graph/model/hits.go",
				"foobar/graph/model/duplicates.go",
				"foobar/schema/review.graphqls",
				"foobar/graph/review.resolvers.go",
				"foobar/schema/entitystream.graphqls",
				"foobar/graph/entitystream.resolvers.go",
				"foobar/tilores.json",
			},
			expectFilesToContain: map[string]string{
				"foobar/go.mod": "module foobar",
				// the review operations reach the dispatcher and are gated by
				// scopes the deployment has to offer
				"foobar/graph/review.resolvers.go":    "r.Dispatcher.ResolveReviewCase",
				"foobar/deployment/tilores/main.tf":   "tilores/mutation.review",
				"foobar/graph/generated/generated.go": "ResolveReviewCase",
				// a case for two entities is part of the schema and bound
				// to the plugin api
				"foobar/schema/review.graphqls": "otherEntityID: ID",
				// reading the entity stream reaches the dispatcher, and a read needs
				// the same scope as an acknowledge
				"foobar/graph/entitystream.resolvers.go": "r.Dispatcher.AcknowledgeEntityStreamEvents",
				"foobar/schema/entitystream.graphqls":    `entityStreamEvents(input: EntityStreamEventsInput!): EntityStreamEventsOutput! @hasPrivilege(privilege: "tilores/mutation.entityStream")`,
				// connection bans were removed, the mutation stays deprecated as a
				// no-op that does not reach the dispatcher
				"foobar/schema/mutation.graphqls":    `@deprecated(reason: "Connection bans were removed. This mutation does nothing.")`,
				"foobar/graph/mutation.resolvers.go": "return &model.RemoveConnectionBanOutput{Removed: true}, nil",
			},
		},
		"create project without path argument with module path": {
			args:           []string{},
			modulePathFlag: "example.com/test/foopkg",
			expectFilesExist: []string{
				"go.mod",
				"gqlgen.yml",
				"cmd/api/main.go",
			},
			expectFilesToContain: map[string]string{
				"go.mod": "module example.com/test/foopkg",
			},
		},
		"create project without path argument or flags": {
			args: []string{},
			expectFilesExist: []string{
				"go.mod",
				"gqlgen.yml",
				"cmd/api/main.go",
			},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir, err := createTempDir()
			require.NoError(t, err)
			defer os.RemoveAll(dir)

			modulePath = c.modulePathFlag

			err = initializeProject(c.args)
			assert.NoError(t, err)

			for _, file := range c.expectFilesExist {
				assert.FileExists(t, dir+"/"+file)
			}

			for file, expectedPartialContent := range c.expectFilesToContain {
				actualContent, err := ioutil.ReadFile(dir + "/" + file)
				require.NoError(t, err)
				assert.Contains(t, string(actualContent), expectedPartialContent)
			}
		})
	}
}

func createTempDir() (string, error) {
	dir, err := os.MkdirTemp("", applicationNameLower)
	if err != nil {
		return "", err
	}

	err = os.Chdir(dir)
	if err != nil {
		return "", err
	}

	return dir, nil
}
