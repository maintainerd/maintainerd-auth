package cache

import (
	"sync"
	"time"
)

// localPolicySetMaxEntries bounds this process's decoded policy sets.
//
// shortcut: a full map is dropped whole rather than LRU-evicted; add LRU if
// a deployment has more hot principals than this and the misses show up.
const localPolicySetMaxEntries = 1024

// localPolicySets keeps the PDP's DECODED policy sets in process, so a
// decision under an unchanged generation costs one Redis read and no decode
// (IAM-034). It is a layer over the Redis sets, invalidated the same way:
//
//   - every entry belongs to the Redis generation it was loaded under, and a
//     lookup under any other generation empties the map, so an invalidation
//     made on any replica reaches this one on its next decision, exactly as
//     the Redis sets do;
//   - InvalidatePolicySets and every user-context bump also purge it directly,
//     so on this replica a change applies at once even if Redis missed the bump;
//   - a purge advances the epoch, and a load that began before it is not kept,
//     so a set read before a change cannot be stored after it.
type localPolicySets struct {
	mu      sync.Mutex
	gen     string
	epoch   uint64
	entries map[string]localPolicySet
}

type localPolicySet struct {
	value   any
	expires time.Time
}

func (l *localPolicySets) purge() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.epoch++
	l.gen = ""
	l.entries = nil
}

// LocalPolicySet returns the decoded set kept for key under gen, if it has not
// expired by now, and the epoch to hand back to KeepLocalPolicySet after a load.
func (c *Cache) LocalPolicySet(gen, key string, now time.Time) (value any, epoch uint64, ok bool) {
	l := &c.local
	l.mu.Lock()
	defer l.mu.Unlock()
	if gen != l.gen {
		l.gen, l.entries = gen, nil
	}
	e, hit := l.entries[key]
	if !hit || !now.Before(e.expires) {
		return nil, l.epoch, false
	}
	return e.value, l.epoch, true
}

// KeepLocalPolicySet keeps a decoded set until expires, unless the generation
// moved or a purge ran since the LocalPolicySet call that returned epoch. The
// value is shared by every caller and must not be mutated.
func (c *Cache) KeepLocalPolicySet(gen, key string, epoch uint64, value any, expires time.Time) {
	l := &c.local
	l.mu.Lock()
	defer l.mu.Unlock()
	if gen != l.gen || epoch != l.epoch {
		return
	}
	if l.entries == nil || len(l.entries) >= localPolicySetMaxEntries {
		l.entries = make(map[string]localPolicySet)
	}
	l.entries[key] = localPolicySet{value: value, expires: expires}
}
