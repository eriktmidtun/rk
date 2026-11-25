package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Usage map[string]time.Time

func usagePath(home string) string {
	return filepath.Join(home, ".local", "state", "rk", "usage.json")
}

func LoadUsage(home string) Usage {
	u := Usage{}
	data, err := os.ReadFile(usagePath(home))
	if err != nil {
		return u
	}
	if json.Unmarshal(data, &u) != nil {
		return Usage{}
	}
	return u
}

func (u Usage) Touch(name string, at time.Time) { u[name] = at }

func (u Usage) Save(home string) error {
	p := usagePath(home)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(u, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

func (u Usage) Sort(defs []Definition) {
	sort.SliceStable(defs, func(i, j int) bool {
		ti, tj := u[defs[i].Name], u[defs[j].Name]
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return defs[i].Name < defs[j].Name
	})
}

func (u Usage) Forget(name string) { delete(u, name) }
