// Package settings reads ralph's settings: models.env in RALPH_HOME (model aliases), the main clone's
// .ralph/.env and the environment, in rising priority.
package settings

import (
	"regexp"
	"strings"
)

// Settings are the merged settings.
type Settings struct {
	values map[string]string
}

// Merge combines layers of settings; a later layer wins over an earlier one.
func Merge(layers ...map[string]string) Settings {
	values := map[string]string{}
	for _, layer := range layers {
		for k, v := range layer {
			values[k] = v
		}
	}
	return Settings{values: values}
}

// Load reads models.env and the project's .env (a missing one has no values) and merges them with environ
// (os.Environ()), which wins over both.
func Load(modelsEnv, projectEnv string, environ []string) (Settings, error) {
	models, err := ParseFile(modelsEnv)
	if err != nil {
		return Settings{}, err
	}
	project, err := ParseFile(projectEnv)
	if err != nil {
		return Settings{}, err
	}
	return Merge(models, project, EnvMap(environ)), nil
}

// EnvMap turns NAME=value entries (os.Environ()) into a map.
func EnvMap(environ []string) map[string]string {
	values := map[string]string{}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			values[k] = v
		}
	}
	return values
}

// Get returns the value of name, or "" without one.
func (s Settings) Get(name string) string { return s.values[name] }

// Lookup returns the value of name and whether it is set.
func (s Settings) Lookup(name string) (string, bool) {
	v, ok := s.values[name]
	return v, ok
}

var aliasVar = regexp.MustCompile(`^[A-Z0-9_]+$`)

// ModelID translates a model alias into the provider's model ID: RALPH_MODEL_<PROVIDER>_<ALIAS> ("-" in the
// alias becomes "_") when set and not empty, else model unchanged.
func (s Settings) ModelID(provider, model string) string {
	name := "RALPH_MODEL_" + strings.ToUpper(strings.ReplaceAll(provider+"_"+model, "-", "_"))
	if !aliasVar.MatchString(name) {
		return model
	}
	if id := s.Get(name); id != "" {
		return id
	}
	return model
}
