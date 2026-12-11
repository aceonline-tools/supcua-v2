package main

import (
	"log"
	"sort"

	"github.com/yanmad27/supcua-v2/hotkey"
	"github.com/yanmad27/supcua-v2/model"
)

// reg is one binding: a wanted one (id 0) or a live OS registration. bound runs after a
// successful registration (preview wiring). scriptID/name/field identify it in failure reports.
type reg struct {
	id       int
	hk       model.Hotkey
	cb       hotkey.HotkeyCallback
	bound    func(id int)
	scriptID string
	name     string
	field    string
}

var bindingChecker = hotkey.NewConflictChecker()

// regTx replaces a set of live registrations with a wanted set in the order that never loses a
// binding on failure: new combos are registered first (the registration IS the reservation); the
// old ones are released only on Commit, after the caller has persisted. A new combo equal to an
// old one that is going away cannot be registered while the old one lives (the OS refuses a
// duplicate), so only those old registrations are released early, and Abort re-registers them.
type regTx struct {
	reg      hotkeyRegistry
	next     map[string]reg // the live set once committed
	stale    []reg          // old registrations Commit releases
	added    []reg          // registered by this tx, released by Abort
	early    map[string]reg // old registrations released early, restored by Abort
	soft     []string       // non-strict wanted keys the OS refused (absent from next)
	finished bool
}

// buildTx registers what changed between old and want. strict says whether a refusal of a key must
// fail the whole transaction (a binding the user just asked for) or only be reported (one that was
// already configured and merely is not live). A returned key is the first strict failure; on it
// nothing is left registered and old is the live set again (early-released entries carry new ids).
func buildTx(r hotkeyRegistry, old, want map[string]reg, strict func(key string) bool) (*regTx, string, error) {
	tx := &regTx{reg: r, next: map[string]reg{}, early: map[string]reg{}}
	free := map[string]reg{} // old registrations that are removed or replaced
	for k, o := range old {
		if w, ok := want[k]; ok && bindingChecker.HotkeysEqual(o.hk, w.hk) {
			tx.next[k] = o
			continue
		}
		free[k] = o
	}
	var fresh, deferred []string
	for k, w := range want {
		if _, kept := tx.next[k]; kept {
			continue
		}
		wait := false
		for _, o := range free {
			if bindingChecker.HotkeysEqual(o.hk, w.hk) {
				wait = true
			}
		}
		if wait {
			deferred = append(deferred, k)
		} else {
			fresh = append(fresh, k)
		}
	}
	sort.Strings(fresh)
	sort.Strings(deferred)

	place := func(k string) (string, error, bool) { // key, error, strict failure
		w := want[k]
		id, err := r.Register(w.hk, w.cb)
		if err != nil {
			if strict(k) {
				return k, err, true
			}
			tx.soft = append(tx.soft, k)
			return "", nil, false
		}
		w.id = id
		if w.bound != nil {
			w.bound(id)
		}
		tx.next[k] = w
		tx.added = append(tx.added, w)
		return "", nil, false
	}
	for _, k := range fresh {
		if key, err, bad := place(k); bad {
			for k, v := range tx.Abort() {
				old[k] = v
			}
			return nil, key, err
		}
	}
	if len(deferred) > 0 {
		for k, o := range free {
			for _, dk := range deferred {
				if bindingChecker.HotkeysEqual(o.hk, want[dk].hk) {
					if err := r.Unregister(o.id); err != nil {
						log.Printf("warning: could not release hotkey %s early: %v", k, err)
					}
					tx.early[k] = o
					break
				}
			}
		}
		for _, k := range deferred {
			if key, err, bad := place(k); bad {
				for k, v := range tx.Abort() {
					old[k] = v
				}
				return nil, key, err
			}
		}
	}
	for k, o := range free {
		if _, gone := tx.early[k]; !gone {
			tx.stale = append(tx.stale, o)
		}
	}
	return tx, "", nil
}

// Commit releases the superseded registrations; the new ones become the live set (tx.next).
func (t *regTx) Commit() {
	if t.finished {
		return
	}
	t.finished = true
	for _, o := range t.stale {
		if err := t.reg.Unregister(o.id); err != nil {
			log.Printf("warning: could not release the old hotkey %s: %v", o.field, err)
		}
	}
}

// Abort releases what the tx registered and re-registers what it released early. It returns the
// restored old registrations (new ids) so the owner can update its live set.
func (t *regTx) Abort() map[string]reg {
	if t.finished {
		return nil
	}
	t.finished = true
	for _, a := range t.added {
		if err := t.reg.Unregister(a.id); err != nil {
			log.Printf("warning: could not release the reserved hotkey %s: %v", a.field, err)
		}
	}
	restored := map[string]reg{}
	for k, o := range t.early {
		id, err := t.reg.Register(o.hk, o.cb)
		if err != nil {
			log.Printf("warning: could not restore the previous hotkey %s: %v", k, err)
			continue
		}
		o.id = id
		if o.bound != nil {
			o.bound(id)
		}
		restored[k] = o
	}
	return restored
}
