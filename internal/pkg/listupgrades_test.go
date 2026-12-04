package pkg

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testUpgrades has fixed upgrade folders, so that a new upgrade does not change
// the tests. Their names sort v0.100.0 before v0.24.0 and v0.9.0. The file
// notes.md is not an upgrade.
var testUpgrades = fstest.MapFS{
	"upgrades/v0.100.0/01_step.json": {},
	"upgrades/v0.101.0/01_step.json": {},
	"upgrades/v0.24.0/01_step.json":  {},
	"upgrades/v0.9.0/01_step.json":   {},
	"upgrades/notes.md":              {},
}

// The real upgrade folders must have version names, and the upgrades must be
// ordered by their version.
func TestListUpgradesIsOrderedByVersion(t *testing.T) {
	upgrades, err := ListUpgrades("v0.0.0")
	require.NoError(t, err)
	require.NotEmpty(t, upgrades)

	for i := 1; i < len(upgrades); i++ {
		previous, err := parseVersion(upgrades[i-1])
		require.NoError(t, err)
		current, err := parseVersion(upgrades[i])
		require.NoError(t, err)
		assert.True(t, isLowerVersion(previous, current), "%v must come after %v", upgrades[i-1], upgrades[i])
	}
}

func TestListUpgradesAfterAVersion(t *testing.T) {
	cases := map[string]struct {
		version  string
		expected []string
	}{
		"all upgrades, ordered by version": {
			version:  "v0.0.0",
			expected: []string{"v0.9.0", "v0.24.0", "v0.100.0", "v0.101.0"},
		},
		"only the upgrades after an upgrade version": {
			version:  "v0.24.0",
			expected: []string{"v0.100.0", "v0.101.0"},
		},
		"a version between two upgrades": {
			version:  "v0.50.0",
			expected: []string{"v0.100.0", "v0.101.0"},
		},
		"no upgrade after the latest version": {
			version:  "v0.101.0",
			expected: []string{},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			upgrades, err := listUpgrades(testUpgrades, c.version)
			require.NoError(t, err)
			assert.Equal(t, c.expected, upgrades)
		})
	}
}

func TestLatestUpgradeVersion(t *testing.T) {
	latest, err := latestUpgradeVersion(testUpgrades)
	require.NoError(t, err)
	assert.Equal(t, "v0.101.0", latest)
}
