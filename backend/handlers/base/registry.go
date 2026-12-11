package base

import "sync"

// handlerRegistry caches handler instances per (config, cluster) so each HTTP
// request reuses the wrapper around the shared informer instead of rebuilding
// it (and re-running WaitForSync) on every call.
var handlerRegistry sync.Map

// handlerCreateOnce ensures a handler is constructed exactly once even when
// several requests race on the first use. Constructors may create their own
// informer (custom resources), so running create twice would leave the stored
// handler watching an informer that never had its event handler registered.
var handlerCreateOnce sync.Map

// clusterInitOnce guards the one-time per-cluster setup performed the first
// time a request selects a cluster: resource discovery and the fan-out that
// starts every informer. It lives here rather than beside that middleware so
// Reset can clear it together with the caches it gates.
var clusterInitOnce sync.Map

// GetOrCreateHandler returns the cached handler for key, constructing it via
// create on first use. Concurrent first calls are serialised per key.
func GetOrCreateHandler[T any](key string, create func() T) T {
	if v, ok := handlerRegistry.Load(key); ok {
		return v.(T)
	}

	once, _ := handlerCreateOnce.LoadOrStore(key, &sync.Once{})
	once.(*sync.Once).Do(func() {
		handlerRegistry.Store(key, create())
	})

	if v, ok := handlerRegistry.Load(key); ok {
		return v.(T)
	}
	// A config reset cleared the registry while create was running; fall back
	// to a fresh instance instead of returning a zero value.
	return create()
}

// ClusterInit runs init exactly once for key.
func ClusterInit(key string, init func()) {
	once, _ := clusterInitOnce.LoadOrStore(key, &sync.Once{})
	once.(*sync.Once).Do(init)
}

// Reset drops every cached handler and every init guard.
func Reset() {
	clearSyncMap(&handlerRegistry)
	clearSyncMap(&handlerCreateOnce)
	clearSyncMap(&informerInitOnce)
	clearSyncMap(&clusterInitOnce)
	clearSyncMap(&forbiddenLogged)
}

func clearSyncMap(m *sync.Map) {
	m.Range(func(key, _ any) bool {
		m.Delete(key)
		return true
	})
}
