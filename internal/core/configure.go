package core

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Configuration is the part of a definition that rk configure manages. Everything else in
// sbxenv.yaml is left as it is.
type Configuration struct {
	Agent                string
	Workspace            string
	AdditionalWorkspaces []string
	Kits                 []string
	Template             string
	Secrets              map[string]SecretSource
}

func (d Definition) Configuration() Configuration {
	return Configuration{
		Agent:                d.Agent,
		Workspace:            d.Workspace,
		AdditionalWorkspaces: slices.Clone(d.AdditionalWorkspaces),
		Kits:                 slices.Clone(d.Kits),
		Template:             d.Template,
		Secrets:              maps.Clone(d.Secrets),
	}
}

func sameKit(a, b string) bool {
	if isLocalKit(a) || isLocalKit(b) {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return SameSource(a, b)
}

// KitChoices are the kits to offer when configuring d: the available ones, plus kits in the
// definition that rk doesn't know, so they can be kept or dropped. Identity kits are left out.
// selected holds the option paths that d uses.
func KitChoices(d Definition, available []Kit, reg *Registry, home string) (options []Kit, selected []string) {
	options = slices.Clone(available)
	idDir := reg.IdentityKitsDir(home)
	for _, k := range d.Kits {
		if (isLocalKit(k) && IsWithin(k, idDir) && k != idDir) || (!isLocalKit(k) && reg.RemoteIdentityFor(k) != nil) {
			continue
		}
		i := slices.IndexFunc(options, func(o Kit) bool { return sameKit(o.Path, k) })
		if i < 0 {
			options = append(options, Kit{Name: KitHandle(k) + " (in definition)", Path: k, Remote: !isLocalKit(k)})
			i = len(options) - 1
		}
		selected = append(selected, options[i].Path)
	}
	return options, selected
}

// IdentitySecrets carries a definition's secrets over to a new identity: the old identity's entry
// goes and the new one's default from rk.yaml comes in. Unchanged, they are kept as they are.
func IdentitySecrets(current map[string]SecretSource, oldID, newID string, defaults map[string]SecretSource) map[string]SecretSource {
	out := maps.Clone(current)
	if oldID == newID {
		return out
	}
	if out == nil {
		out = map[string]SecretSource{}
	}
	delete(out, oldID)
	if s, ok := defaults[newID]; ok && newID != "" {
		out[newID] = s
	}
	return out
}

// Reconfigure rewrites d's sbxenv.yaml with c, keeping keys, kit parameters and comments it
// doesn't manage. The result must pass the same checks as rk ls.
func Reconfigure(d Definition, c Configuration, reg *Registry, home string) ([]byte, error) {
	root := reg.Get(d.Tenant)
	if root == nil {
		return nil, fmt.Errorf("tenant %q is not registered", d.Tenant)
	}
	data, err := os.ReadFile(d.File())
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", d.File(), err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s: not a mapping", d.File())
	}
	m := doc.Content[0]
	resolve := func(p string) string {
		if !filepath.IsAbs(p) {
			p = filepath.Join(d.Dir, p)
		}
		return filepath.Clean(p)
	}

	setScalar(m, "agent", c.Agent)

	if c.Workspace == "" {
		mapDel(m, "workspace")
	} else if ws := mapGet(m, "workspace"); ws != nil && ws.Kind == yaml.MappingNode {
		setScalar(ws, "path", rel(d.Dir, c.Workspace))
	} else {
		setScalar(m, "workspace", rel(d.Dir, c.Workspace))
	}

	if err := editSeq(m, "additionalWorkspaces", c.AdditionalWorkspaces,
		func(n *yaml.Node) string {
			if p := mapGet(n, "path"); p != nil {
				return resolve(p.Value)
			}
			return ""
		},
		func(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) },
		func(p string) any { return map[string]string{"path": rel(d.Dir, p)} },
	); err != nil {
		return nil, err
	}

	if err := editSeq(m, "kits", c.Kits,
		func(n *yaml.Node) string {
			src := kitSource(*n)
			if isLocalKit(src) {
				src = resolve(src)
			}
			return src
		},
		sameKit,
		func(k string) any {
			if filepath.IsAbs(k) {
				return rel(d.Dir, k)
			}
			return k
		},
	); err != nil {
		return nil, err
	}

	opts := mapGet(m, "sandboxOptions")
	if c.Template == "" {
		if opts != nil && opts.Kind == yaml.MappingNode {
			mapDel(opts, "template")
			if len(opts.Content) == 0 {
				mapDel(m, "sandboxOptions")
			}
		}
	} else {
		if opts == nil || opts.Kind != yaml.MappingNode {
			opts = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			mapSet(m, "sandboxOptions", opts)
		}
		setScalar(opts, "template", c.Template)
	}

	if err := editSecrets(m, c.Secrets); err != nil {
		return nil, err
	}
	return encodeDefinition(&doc, data, d, *root, reg, home)
}

// encodeDefinition writes doc back in data's indentation, and checks it as rk ls would.
func encodeDefinition(doc *yaml.Node, data []byte, d Definition, root Root, reg *Registry, home string) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(detectIndent(data))
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	if _, err := parseDefinition(buf.Bytes(), d.Dir, root, reg, home); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// RepinKit points d's entries for the kit src, the same kit at another ref, at src. Kit parameters,
// comments and the rest of the file stay as they are. changed is false when no entry needed it.
func RepinKit(d Definition, src string, reg *Registry, home string) (data []byte, changed bool, err error) {
	root := reg.Get(d.Tenant)
	if root == nil {
		return nil, false, fmt.Errorf("tenant %q is not registered", d.Tenant)
	}
	old, err := os.ReadFile(d.File())
	if err != nil {
		return nil, false, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(old, &doc); err != nil {
		return nil, false, fmt.Errorf("%s: %w", d.File(), err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, false, fmt.Errorf("%s: not a mapping", d.File())
	}
	seq := mapGet(doc.Content[0], "kits")
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return old, false, nil
	}
	for _, n := range seq.Content {
		v := n
		if n.Kind == yaml.MappingNode {
			v = mapGet(n, "source")
		}
		if v == nil || v.Kind != yaml.ScalarNode || isLocalKit(v.Value) || v.Value == src || !SameSource(v.Value, src) {
			continue
		}
		v.Value, v.Style = src, 0
		changed = true
	}
	if !changed {
		return old, false, nil
	}
	data, err = encodeDefinition(&doc, old, d, *root, reg, home)
	return data, err == nil, err
}

func SaveDefinitionFile(d Definition, data []byte) error {
	info, err := os.Stat(d.File())
	if err != nil {
		return err
	}
	tmp := d.File() + ".rk-tmp"
	if err := os.WriteFile(tmp, data, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp, d.File())
}

func detectIndent(data []byte) int {
	best := 0
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if n := len(line) - len(trimmed); n > 0 && (best == 0 || n < best) {
			best = n
		}
	}
	if best < 2 || best > 8 {
		return 4
	}
	return best
}

func mapIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func mapGet(m *yaml.Node, key string) *yaml.Node {
	if m.Kind != yaml.MappingNode {
		return nil
	}
	if i := mapIndex(m, key); i >= 0 {
		return m.Content[i+1]
	}
	return nil
}

func mapSet(m *yaml.Node, key string, v *yaml.Node) {
	if i := mapIndex(m, key); i >= 0 {
		old := m.Content[i+1]
		v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
		m.Content[i+1] = v
		return
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
}

func mapDel(m *yaml.Node, key string) {
	if i := mapIndex(m, key); i >= 0 {
		m.Content = slices.Delete(m.Content, i, i+2)
	}
}

func setScalar(m *yaml.Node, key, value string) {
	if v := mapGet(m, key); v != nil && v.Kind == yaml.ScalarNode {
		if v.Value != value {
			v.Value, v.Tag, v.Style = value, "!!str", 0
		}
		return
	}
	mapSet(m, key, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}

func encodeNode(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

// editSeq keeps the items of m[key] that are still wanted, in their order and form, drops the
// rest and appends the wanted values that weren't there.
func editSeq(m *yaml.Node, key string, want []string, value func(*yaml.Node) string, same func(a, b string) bool, render func(string) any) error {
	seq := mapGet(m, key)
	if seq != nil && seq.Kind != yaml.SequenceNode {
		return fmt.Errorf("%s must be a list", key)
	}
	used := make([]bool, len(want))
	var items []*yaml.Node
	if seq != nil {
		for _, n := range seq.Content {
			v := value(n)
			for i, w := range want {
				if !used[i] && same(v, w) {
					used[i] = true
					items = append(items, n)
					break
				}
			}
		}
	}
	for i, w := range want {
		if used[i] || slices.ContainsFunc(want[:i], func(x string) bool { return same(x, w) }) {
			continue
		}
		n, err := encodeNode(render(w))
		if err != nil {
			return err
		}
		items = append(items, n)
	}
	if len(items) == 0 {
		mapDel(m, key)
		return nil
	}
	if seq == nil {
		seq = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		mapSet(m, key, seq)
	}
	seq.Content = items
	return nil
}

func editSecrets(m *yaml.Node, want map[string]SecretSource) error {
	if len(want) == 0 {
		mapDel(m, "secrets")
		return nil
	}
	sec := mapGet(m, "secrets")
	if sec != nil && sec.Kind != yaml.MappingNode {
		return errors.New("secrets must be a mapping")
	}
	if sec == nil {
		sec = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		mapSet(m, "secrets", sec)
	}
	for i := 0; i+1 < len(sec.Content); {
		if _, ok := want[sec.Content[i].Value]; !ok {
			sec.Content = slices.Delete(sec.Content, i, i+2)
			continue
		}
		i += 2
	}
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if cur := mapGet(sec, name); cur != nil {
			var have SecretSource
			if cur.Decode(&have) == nil && reflect.DeepEqual(have, want[name]) {
				continue
			}
		}
		n, err := encodeNode(want[name])
		if err != nil {
			return err
		}
		mapSet(sec, name, n)
	}
	return nil
}
