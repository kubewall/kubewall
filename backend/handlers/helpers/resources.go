package helpers

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/log"
	"github.com/kubewall/kubewall/backend/container"
	"k8s.io/client-go/discovery"
)

const AllResourcesCacheKeyFormat = "%s-%s-allResourcesCache"
const IsMetricServerAvailableCacheKeyFormat = "%s-%s-isMetricServerAvailableCache"

type Resource struct {
	Namespaced bool   `json:"namespaced"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	// Group is the API group of the resource ("" for the core group). It is
	// needed by authorization checks, which identify resources by
	// group/resource rather than by kind.
	Group string `json:"group"`
}

func CacheAllResources(container container.Container, config, cluster string) error {
	clientSet := container.ClientSet(config, cluster)
	if clientSet == nil {
		return fmt.Errorf("clientset not found for config=%s, cluster=%s", config, cluster)
	}
	_, apiResourcesList, err := clientSet.Discovery().ServerGroupsAndResources()
	if err != nil && !discovery.IsGroupDiscoveryFailedError(err) {
		return err // Only fail if it's not a partial discovery error
	}
	// Log partial errors for observability
	if err != nil {
		log.Info("partial discovery error", err)
	}

	allResource := make([]Resource, 0, 2000)
	for _, group := range apiResourcesList {
		groupName := group.GroupVersion
		if i := strings.Index(groupName, "/"); i >= 0 {
			groupName = groupName[:i]
		} else {
			groupName = ""
		}
		for _, resource := range group.APIResources {
			// Subresources (pods/log, deployments/scale) are not useful for
			// informer authorization checks and would shadow their parent.
			if strings.Contains(resource.Name, "/") {
				continue
			}
			allResource = append(allResource, Resource{
				Namespaced: resource.Namespaced,
				Name:       resource.Name,
				Kind:       resource.Kind,
				Group:      groupName,
			})
		}
		if strings.Contains(group.GroupVersion, "metrics.k8s.io") {
			container.Cache().Set(fmt.Sprintf(IsMetricServerAvailableCacheKeyFormat, config, cluster), true)
		}
	}
	container.Cache().Set(fmt.Sprintf(AllResourcesCacheKeyFormat, config, cluster), allResource)
	return nil
}

func GetAllResourcesFromCache(container container.Container, config, cluster string) ([]Resource, error) {
	cacheKey := fmt.Sprintf(AllResourcesCacheKeyFormat, config, cluster)
	c, exists := container.Cache().GetIfPresent(cacheKey)
	if !exists {
		return nil, fmt.Errorf("%s not found in cache", cacheKey)
	}
	return c.([]Resource), nil
}

func RefreshAllResourcesCache(container container.Container, config, cluster string) error {
	container.Cache().Invalidate(fmt.Sprintf(AllResourcesCacheKeyFormat, config, cluster))
	return CacheAllResources(container, config, cluster)
}

// IsKindAvailable reports whether the cluster's API server serves kind, based on
// the discovery document cached per cluster before any informer starts (see
// ClusterCacheMiddleware). Kinds that only exist from a given Kubernetes version
// need this: starting a reflector against a cluster that does not serve them
// 404s in a retry loop, and WaitForSync burns its whole timeout on the request
// goroutine first.
//
// When the cache has not been populated there is nothing to check against, so
// this reports available rather than disabling a resource the cluster may serve.
func IsKindAvailable(container container.Container, config, cluster, kind string) bool {
	resources, err := GetAllResourcesFromCache(container, config, cluster)
	if err != nil {
		return true
	}
	for _, resource := range resources {
		if strings.EqualFold(kind, resource.Kind) {
			return true
		}
	}
	return false
}

func FindResourceByKind(container container.Container, config, cluster, kind string) (Resource, bool) {
	resources, err := GetAllResourcesFromCache(container, config, cluster)
	if err != nil {
		log.Error("failed to find resource FindResourceByKind", "err", err)
		return Resource{}, false
	}
	return matchResource(resources, kind)
}

// LookupResourceByKind is FindResourceByKind without the error log, for callers
// that treat a missing discovery cache as "unknown, do not block".
func LookupResourceByKind(container container.Container, config, cluster, kind string) (Resource, bool) {
	resources, err := GetAllResourcesFromCache(container, config, cluster)
	if err != nil {
		return Resource{}, false
	}
	return matchResource(resources, kind)
}

// FindResourceByGroupResource looks a resource up by its API group and plural
// name. It is used for custom resources where Kind alone may be ambiguous.
func FindResourceByGroupResource(container container.Container, config, cluster, group, resource string) (Resource, bool) {
	resources, err := GetAllResourcesFromCache(container, config, cluster)
	if err != nil {
		return Resource{}, false
	}
	for _, item := range resources {
		if item.Group == group && item.Name == resource {
			return item, true
		}
	}
	return Resource{}, false
}

// matchResource matches by Kind first and falls back to the plural resource
// name, because a few handlers use a name-shaped Kind (for example
// "LimitRanges" while discovery reports Kind "LimitRange").
func matchResource(resources []Resource, kind string) (Resource, bool) {
	for _, resource := range resources {
		if strings.EqualFold(kind, resource.Kind) || strings.EqualFold(kind, resource.Name) {
			return resource, true
		}
	}
	return Resource{}, false
}
