package model

import "strings"

// MaxScriptDepth bounds how deeply run_script actions may nest.
const MaxScriptDepth = 16

// ScriptRefs returns the IDs of every script referenced by run_script actions in actions,
// descending into loop, then and else bodies. Order is first occurrence; duplicates are kept out.
func ScriptRefs(actions []Action) []string {
	var out []string
	seen := map[string]bool{}
	var walk func([]Action)
	walk = func(list []Action) {
		for _, a := range list {
			if a.Type == ActionRunScript && a.ScriptID != "" && !seen[a.ScriptID] {
				seen[a.ScriptID] = true
				out = append(out, a.ScriptID)
			}
			walk(a.Actions)
			walk(a.ThenActions)
			walk(a.ElseActions)
		}
	}
	walk(actions)
	return out
}

// ScriptReaches reports whether script from references script target, directly or through other
// scripts of the set. A script reaches itself only through a real reference.
func ScriptReaches(scripts []Script, from, target string) bool {
	byID := make(map[string]Script, len(scripts))
	for _, s := range scripts {
		byID[s.ID] = s
	}
	visited := map[string]bool{}
	var visit func(id string) bool
	visit = func(id string) bool {
		s, ok := byID[id]
		if !ok {
			return false
		}
		for _, ref := range ScriptRefs(s.Actions) {
			if ref == target {
				return true
			}
			if !visited[ref] {
				visited[ref] = true
				if visit(ref) {
					return true
				}
			}
		}
		return false
	}
	return visit(from)
}

// ReferenceCycle returns the first reference cycle that passes through edited once edited replaces
// the stored script with the same ID, as "A → B → A" names; nil when there is none. It is a full
// depth-first traversal with visited sets (no depth cutoff, linear in scripts plus references), so a
// cycle of any length is found and a DAG with heavily repeated references is not re-expanded.
func ReferenceCycle(scripts []Script, edited Script) []string {
	byID := make(map[string]Script, len(scripts)+1)
	for _, s := range scripts {
		byID[s.ID] = s
	}
	byID[edited.ID] = edited
	label := func(id string) string {
		if s, ok := byID[id]; ok && s.Name != "" {
			return s.Name
		}
		return id
	}
	const (
		active = 1
		done   = 2
	)
	state := map[string]int{}
	var path []string
	var visit func(id string) []string
	visit = func(id string) []string {
		switch state[id] {
		case done:
			return nil
		case active:
			if id != edited.ID {
				return nil // a cycle that does not involve the edited script is not this save's doing
			}
			names := make([]string, 0, len(path)+1)
			for _, p := range path {
				names = append(names, label(p))
			}
			return append(names, label(id))
		}
		s, ok := byID[id]
		if !ok {
			return nil
		}
		state[id] = active
		path = append(path, id)
		for _, ref := range ScriptRefs(s.Actions) {
			if c := visit(ref); c != nil {
				return c
			}
		}
		path = path[:len(path)-1]
		state[id] = done
		return nil
	}
	return visit(edited.ID)
}

// FormatChain renders a script chain as "A → B → C".
func FormatChain(names []string) string { return strings.Join(names, " → ") }
