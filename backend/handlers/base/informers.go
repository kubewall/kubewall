package base

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/charmbracelet/log"
	"github.com/kubewall/kubewall/backend/handlers/helpers"
	"github.com/r3labs/sse/v2"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/tools/cache"
)

// informerInitOnce prevents duplicate AddEventHandler registrations.
var informerInitOnce sync.Map

// forbiddenLogged records which informers already reported an RBAC denial, so
// a reflector retrying in the background only produces one warning instead of
// one per backoff attempt.
var forbiddenLogged sync.Map

// informerGuardKey identifies the one-time initialisation of a single informer.
func informerGuardKey(informerCacheKey, kind string) string {
	return fmt.Sprintf("%s|%s", informerCacheKey, kind)
}

type Resource interface {
	GetName() string
	GetNamespace() string
}

func ResourceEventHandler[T Resource](handler *BaseHandler, additionalEvents ...map[string]func()) cache.ResourceEventHandlerFuncs {
	handleEvent := func(obj any) {
		resource, ok := obj.(T)
		if !ok {
			return
		}
		// GetList
		handler.Container.EventProcessor().AddEvent(handler.Kind, handler.processListEvents(resource.GetName()))

		var streamName string
		if resource.GetNamespace() == "" {
			streamName = fmt.Sprintf("%s-%s-%s-%s", handler.QueryConfig, handler.QueryCluster, handler.Kind, resource.GetName())
		} else {
			streamName = fmt.Sprintf("%s-%s-%s-%s-%s", handler.QueryConfig, handler.QueryCluster, handler.Kind, resource.GetNamespace(), resource.GetName())
		}
		// GetDetails
		handler.Container.EventProcessor().AddEvent(streamName, handler.processDetailsEvents(handler.Kind, resource.GetNamespace(), resource.GetName()))

		// GetYAML
		handler.Container.EventProcessor().AddEvent(streamName+"-yaml", handler.processYAMLEvents(handler.Kind, resource.GetNamespace(), resource.GetName()))

		for _, event := range additionalEvents {
			for key, e := range event {
				handler.Container.EventProcessor().AddEvent(key, e)
			}
		}
	}

	return cache.ResourceEventHandlerFuncs{
		AddFunc:    handleEvent,
		UpdateFunc: func(oldObj, newObj any) { handleEvent(newObj) },
		DeleteFunc: handleEvent,
	}
}

// stopCh bounds every informer this handler starts to the lifetime of its
// cluster, so a config reload stops the reflectors instead of orphaning them.
func (h *BaseHandler) stopCh() <-chan struct{} {
	return h.Container.ClusterDone(h.QueryConfig, h.QueryCluster)
}

func (h *BaseHandler) StartInformer(events cache.ResourceEventHandlerFuncs) {
	h.baseInformer(events)
	if !h.informerReadable() {
		// Another handler sharing the factory may still start this informer,
		// but there is no reason to trigger it from here.
		return
	}
	go h.Container.SharedInformerFactory(h.QueryConfig, h.QueryCluster).Start(h.stopCh())
}

func (h *BaseHandler) StartExtensionInformer(events cache.ResourceEventHandlerFuncs) {
	h.baseInformer(events)
	if !h.informerReadable() {
		return
	}
	go h.Container.ExtensionSharedFactoryInformer(h.QueryConfig, h.QueryCluster).Start(h.stopCh())
}

func (h *BaseHandler) StartDynamicInformer(events cache.ResourceEventHandlerFuncs) {
	h.baseInformer(events)
	if !h.informerReadable() {
		return
	}
	if h.StartInformerDirectly {
		go h.Informer.Run(h.stopCh())
		return
	}
	go h.Container.DynamicSharedInformerFactory(h.QueryConfig, h.QueryCluster).Start(h.stopCh())
}

// informerReadable reports whether the current identity may list/watch this
// handler's kind. In cluster-wide mode it is always true, preserving the
// behaviour for identities with full access.
func (h *BaseHandler) informerReadable() bool {
	if h.InformerResource != "" {
		return helpers.CanListWatchResource(h.Container, h.QueryConfig, h.QueryCluster,
			h.Kind, h.InformerGroup, h.InformerResource)
	}
	return helpers.CanListWatchKind(h.Container, h.QueryConfig, h.QueryCluster, h.Kind)
}

func (h *BaseHandler) baseInformer(events cache.ResourceEventHandlerFuncs) {
	once, _ := informerInitOnce.LoadOrStore(informerGuardKey(h.InformerCacheKey, h.Kind), &sync.Once{})
	once.(*sync.Once).Do(func() {
		h.Container.Cache().Set(h.InformerCacheKey, true)

		if !h.informerReadable() {
			// The identity cannot read this kind. Swallow reflector errors (the
			// default handler would log every backoff attempt) and skip the
			// event handler: the store stays empty and the UI degrades to an
			// empty list instead of an endlessly retrying informer.
			_ = h.Informer.SetWatchErrorHandler(func(*cache.Reflector, error) {})
			log.Warn("resource is not readable by the current identity, informer disabled",
				"kind", h.Kind,
				"namespace", helpers.WatchNamespace(h.Container, h.QueryConfig, h.QueryCluster))
			return
		}

		_ = h.Informer.SetWatchErrorHandler(func(_ *cache.Reflector, err error) {
			if apierrors.IsForbidden(err) {
				if _, logged := forbiddenLogged.LoadOrStore(informerGuardKey(h.InformerCacheKey, h.Kind), struct{}{}); !logged {
					log.Warn("failed to watch, forbidden by RBAC", "error", err, "kind", h.Kind)
				}
				return
			}
			log.Warn("failed to watch, will backoff and retry", "error", err, "kind", h.Kind)
		})
		if _, err := h.Informer.AddEventHandler(events); err != nil {
			log.Warn("failed to load baseInformer", "error", err, "kind", h.Kind)
		}
	})
}

func (h *BaseHandler) WaitForSync(ctx context.Context) {
	if !h.informerReadable() {
		// No point in burning the sync timeout on a reflector that cannot list.
		return
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	if !cache.WaitForCacheSync(ctx.Done(), h.Informer.HasSynced) {
		log.Warn("failed to sync informer within timeout", "kind", h.Kind)
		return
	}

	h.Container.EventProcessor().AddEvent(h.Kind, h.processListEvents(""))
}

func (h *BaseHandler) processListEvents(resourceName string) func() {
	return func() {
		items := h.Informer.GetStore().List()
		data := h.marshalListData(items, resourceName)
		streamID := fmt.Sprintf("%s-%s-%s", h.QueryConfig, h.QueryCluster, h.Kind)
		h.Container.SSE().Publish(streamID, &sse.Event{
			Data: data,
		})
	}
}

func (h *BaseHandler) processDetailsEvents(kind, namespace, name string) func() {
	return func() {
		streamID, item, exists, _ := h.getStreamIDAndItem(kind, namespace, name)
		data := h.marshalDetailData(item, exists)
		h.Container.SSE().Publish(streamID, &sse.Event{
			Data: data,
		})
	}
}

func (h *BaseHandler) processYAMLEvents(kind, namespace, name string) func() {
	return func() {
		streamID, item, exists, _ := h.getStreamIDAndItem(kind, namespace, name)
		data := h.marshalYAML(item, exists)
		h.Container.SSE().Publish(fmt.Sprintf("%s-yaml", streamID), &sse.Event{
			Data: data,
		})
	}
}
