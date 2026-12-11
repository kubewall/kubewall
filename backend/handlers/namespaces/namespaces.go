package namespaces

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kubewall/kubewall/backend/container"
	"github.com/kubewall/kubewall/backend/handlers/base"
	"github.com/kubewall/kubewall/backend/handlers/helpers"
	"github.com/labstack/echo/v5"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type NamespacesHandler struct {
	BaseHandler base.BaseHandler
}

func NewNamespacesRouteHandler(container container.Container, routeType base.RouteType) echo.HandlerFunc {
	return func(c *echo.Context) error {
		handler := NewNamespacesHandler(c.Request().Context(), c.QueryParam("config"), c.QueryParam("cluster"), container)

		switch routeType {
		case base.GetList:
			return handler.BaseHandler.GetList(c)
		case base.GetDetails:
			return handler.BaseHandler.GetDetails(c)
		case base.GetEvents:
			return handler.BaseHandler.GetEvents(c)
		case base.GetYaml:
			return handler.BaseHandler.GetYaml(c)
		case base.Delete:
			return handler.BaseHandler.Delete(c)
		default:
			return echo.NewHTTPError(http.StatusInternalServerError, "Unknown route type")
		}
	}
}

func NewNamespacesHandler(ctx context.Context, config, cluster string, container container.Container) *NamespacesHandler {
	cacheKey := fmt.Sprintf("%s-%s-handlers/namespaces.NewNamespacesHandler", config, cluster)
	return base.GetOrCreateHandler(cacheKey, func() *NamespacesHandler {
		return newNamespacesHandler(ctx, config, cluster, container)
	})
}

func newNamespacesHandler(ctx context.Context, config, cluster string, container container.Container) *NamespacesHandler {
	informer := container.SharedInformerFactory(config, cluster).Core().V1().Namespaces().Informer()
	informer.SetTransform(helpers.StripUnusedFields)

	handler := &NamespacesHandler{
		BaseHandler: base.BaseHandler{
			Kind:             "Namespace",
			Container:        container,
			Informer:         informer,
			RestClient:       container.ClientSet(config, cluster).CoreV1().RESTClient(),
			QueryConfig:      config,
			QueryCluster:     cluster,
			InformerCacheKey: fmt.Sprintf("%s-%s-namespaceInformer", config, cluster),
			TransformFunc:    transformItems,
		},
	}
	cache := base.ResourceEventHandler[*v1.Namespace](&handler.BaseHandler)

	// In namespace-scoped mode the identity usually cannot list namespaces
	// cluster-wide. Seed the store with the watched namespace so the UI's
	// namespace filter and details page still have one usable entry.
	if !helpers.CanListWatchKind(container, config, cluster, "Namespace") {
		if namespace := helpers.WatchNamespace(container, config, cluster); namespace != "" {
			_ = informer.GetStore().Add(&v1.Namespace{
				ObjectMeta: metav1.ObjectMeta{Name: namespace, CreationTimestamp: metav1.Now()},
				Status:     v1.NamespaceStatus{Phase: v1.NamespaceActive},
			})
		}
	}

	handler.BaseHandler.StartInformer(cache)
	handler.BaseHandler.WaitForSync(ctx)
	return handler
}

func transformItems(items []any, b *base.BaseHandler) ([]byte, error) {
	var namespacesList []v1.Namespace

	for _, obj := range items {
		if pod, ok := obj.(*v1.Namespace); ok {
			namespacesList = append(namespacesList, *pod)
		}
	}

	t := TransformNamespaces(namespacesList)

	return json.Marshal(t)
}
