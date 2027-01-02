package contract

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// The UI's server asks the backend about every session. In `task ui:dev:full`
// it runs on the host, where only Caddy's port is published, so it must ask
// through that port. Caddy itself is in the container network and must not
// follow a BACKEND_HOST that a developer set for the UI's server.
//
// spec: sign-in / Work shows only the programs a person may read
func TestDevFullReachesTheBackendThroughCaddy(t *testing.T) {
	read := func(path string, into any) {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.NoError(t, yaml.Unmarshal(data, into))
	}
	var tasks struct {
		Tasks map[string]struct {
			Cmds []yaml.Node `yaml:"cmds"`
		} `yaml:"tasks"`
	}
	read("../../ui/Taskfile.yml", &tasks)
	var vite []string
	for _, cmd := range tasks.Tasks["dev:full"].Cmds {
		if strings.Contains(cmd.Value, "npm run dev") {
			vite = append(vite, cmd.Value)
		}
	}
	require.Len(t, vite, 1)
	require.Contains(t, vite[0], "BACKEND_HOST=localhost:{{.DEV_UI_PORT}} npm run dev")

	var compose struct {
		Services map[string]struct {
			Ports       []string `yaml:"ports"`
			Environment []string `yaml:"environment"`
		} `yaml:"services"`
	}
	read("../../ui/docker-compose.dev.yml", &compose)
	require.Empty(t, compose.Services["backend"].Ports)
	require.Equal(t, []string{"${DEV_UI_PORT:-3001}:3000"}, compose.Services["caddy"].Ports)
	require.Contains(t, compose.Services["caddy"].Environment, "BACKEND_HOST=backend:8080")
	require.Contains(t, compose.Services["caddy"].Environment, "GRAPHQL_HOST=backend:8080")
}
