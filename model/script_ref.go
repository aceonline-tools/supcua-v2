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
// the stored script with the same ID, as "A → B → A" names; nil when there is none.
func ReferenceCycle(scripts []Script, edited Script) []string {
	set := make([]Script, 0, len(scripts)+1)
	for _, s := range scripts {
		if s.ID != edited.ID {
			set = append(set, s)
		}
	}
	set = append(set, edited)
	byID := make(map[string]Script, len(set))
	for _, s := range set {
		byID[s.ID] = s
	}
	label := func(id string) string {
		if s, ok := byID[id]; ok && s.Name != "" {
			return s.Name
		}
		return id
	}
	var chain []string
	var visit func(id string, onPath map[string]bool) []string
	visit = func(id string, onPath map[string]bool) []string {
		if onPath[id] {
			if id != edited.ID {
				return nil
			}
			return append(append([]string(nil), chain...), label(id))
		}
		s, ok := byID[id]
		if !ok || len(chain) >= MaxScriptDepth {
			return nil
		}
		onPath[id] = true
		chain = append(chain, label(id))
		defer func() { chain = chain[:len(chain)-1]; delete(onPath, id) }()
		for _, ref := range ScriptRefs(s.Actions) {
			if c := visit(ref, onPath); c != nil {
				return c
			}
		}
		return nil
	}
	return visit(edited.ID, map[string]bool{})
}

// FormatChain renders a script chain as "A → B → C".
func FormatChain(names []string) string { return strings.Join(names, " → ") }
