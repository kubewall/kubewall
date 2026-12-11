package endpoints

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	discoveryv1 "k8s.io/api/discovery/v1"

	"github.com/kubewall/kubewall/backend/container"
	"github.com/kubewall/kubewall/backend/handlers/base"
	"github.com/kubewall/kubewall/backend/handlers/helpers"
	"github.com/labstack/echo/v5"
)

type EndpointsHandler struct {
	BaseHandler base.BaseHandler
}

func NewEndpointsRouteHandler(container container.Container, routeType base.RouteType) echo.HandlerFunc {
	return func(c *echo.Context) error {
		handler := NewEndpointsHandler(c.Request().Context(), c.QueryParam("config"), c.QueryParam("cluster"), container)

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

func NewEndpointsHandler(ctx context.Context, config, cluster string, container container.Container) *EndpointsHandler {
	cacheKey := fmt.Sprintf("%s-%s-handlers/network/endpoints.NewEndpointsHandler", config, cluster)
	return base.GetOrCreateHandler(cacheKey, func() *EndpointsHandler {
		return newEndpointsHandler(ctx, config, cluster, container)
	})
}

func newEndpointsHandler(ctx context.Context, config, cluster string, container container.Container) *EndpointsHandler {
	informer := container.SharedInformerFactory(config, cluster).Discovery().V1().EndpointSlices().Informer()
	informer.SetTransform(helpers.StripUnusedFields)

	handler := &EndpointsHandler{
		BaseHandler: base.BaseHandler{
			Kind:             "Endpoints",
			Container:        container,
			Informer:         informer,
			RestClient:       container.ClientSet(config, cluster).CoreV1().RESTClient(),
			QueryConfig:      config,
			QueryCluster:     cluster,
			InformerCacheKey: fmt.Sprintf("%s-%s-endpointsInformer", config, cluster),
			// The handler lists EndpointSlices but presents them as Endpoints.
			InformerGroup:    "discovery.k8s.io",
			InformerResource: "endpointslices",
			TransformFunc:    transformItems,
		},
	}

	cache := base.ResourceEventHandler[*discoveryv1.EndpointSlice](&handler.BaseHandler)
	handler.BaseHandler.StartInformer(cache)
	handler.BaseHandler.WaitForSync(ctx)
	return handler
}

func transformItems(items []any, b *base.BaseHandler) ([]byte, error) {
	var list []discoveryv1.EndpointSlice

	for _, obj := range items {
		if item, ok := obj.(*discoveryv1.EndpointSlice); ok {
			list = append(list, *item)
		}
	}
	t := TransformEndpoint(list)

	return json.Marshal(t)
}
