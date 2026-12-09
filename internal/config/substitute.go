package config

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

var variableRE = regexp.MustCompile(`\$\{(.*?)\}`)

// substitution resolves devcontainer.json variables on the host, following
// devcontainers/cli: ${localEnv:NAME[:default]} (alias env),
// ${localWorkspaceFolder}, ${localWorkspaceFolderBasename},
// ${containerWorkspaceFolder} and ${containerWorkspaceFolderBasename}.
// Other variables, such as ${containerEnv:NAME}, are left as written.
type substitution struct {
	lookupEnv                func(string) (string, bool)
	localWorkspaceFolder     string
	containerWorkspaceFolder string
}

func (s substitution) value(v any) (any, error) {
	switch v := v.(type) {
	case string:
		return s.str(v)
	case []any:
		for i, e := range v {
			r, err := s.value(e)
			if err != nil {
				return nil, err
			}
			v[i] = r
		}
	case map[string]any:
		for k, e := range v {
			r, err := s.value(e)
			if err != nil {
				return nil, err
			}
			v[k] = r
		}
	}
	return v, nil
}

func (s substitution) str(v string) (string, error) {
	var err error
	out := variableRE.ReplaceAllStringFunc(v, func(match string) string {
		parts := strings.Split(match[2:len(match)-1], ":")
		switch parts[0] {
		case "env", "localEnv":
			if len(parts) < 2 {
				err = fmt.Errorf("%q in devcontainer.json can not be resolved because no environment variable name is given", match)
				return match
			}
			if val, ok := s.lookupEnv(parts[1]); ok {
				return val
			}
			if len(parts) > 2 {
				return parts[2]
			}
			return ""
		case "localWorkspaceFolder":
			return s.localWorkspaceFolder
		case "localWorkspaceFolderBasename":
			return path.Base(s.localWorkspaceFolder)
		case "containerWorkspaceFolder":
			if s.containerWorkspaceFolder == "" {
				return match
			}
			return s.containerWorkspaceFolder
		case "containerWorkspaceFolderBasename":
			if s.containerWorkspaceFolder == "" {
				return match
			}
			return path.Base(s.containerWorkspaceFolder)
		}
		return match
	})
	return out, err
}
