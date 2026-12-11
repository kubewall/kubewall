package helpers

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/log"
	"github.com/kubewall/kubewall/backend/config"
	"github.com/kubewall/kubewall/backend/container"
	authv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	watchNamespaceCacheKeyFormat = "%s-%s-watchNamespace"
	kindAccessCacheKeyFormat     = "%s-%s-canListWatch-%s"

	// authorizationTimeout bounds the one-time permission probes so a slow or
	// unreachable API server cannot hold up a cluster's first request.
	authorizationTimeout = 10 * time.Second
)

// ResolveNamespaceScope decides whether the cluster's informers should be
// restricted to a single namespace and, when they should, rebuilds the
// informer factories before any informer is registered.
//
// Detection is driven by an authorization probe for list pods at cluster
// scope: identities that can list pods cluster-wide keep the historical
// cluster-wide behaviour, while namespace-limited identities are scoped to the
// namespace from the kubeconfig context (or the mounted service account
// namespace when running in-cluster).
//
// A failed probe leaves the cluster untouched, so an API server that cannot be
// reached, or a user that cannot create selfsubjectaccessreviews, keeps the old
// behaviour instead of losing data.
func ResolveNamespaceScope(c container.Container, configName, clusterName string) {
	if config.NamespaceScopeMode == config.NamespaceScopeOff {
		return
	}

	cluster := getCluster(c, configName, clusterName)
	if cluster == nil || cluster.Namespace == "" {
		return
	}

	clientSet := c.ClientSet(configName, clusterName)
	if clientSet == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), authorizationTimeout)
	defer cancel()

	clusterWide, err := canI(ctx, clientSet, "", "", "pods", "list")
	if err != nil {
		log.Debug("namespace scope detection skipped, keeping cluster-wide informers",
			"config", configName, "cluster", clusterName, "err", err)
		return
	}
	if clusterWide {
		return
	}

	cluster.ScopeInformerFactoriesToNamespace(cluster.Namespace)
	c.Cache().Set(fmt.Sprintf(watchNamespaceCacheKeyFormat, configName, clusterName), cluster.Namespace)
	log.Info("namespace-scoped informers enabled",
		"config", configName, "cluster", clusterName, "namespace", cluster.Namespace)
}

// WatchNamespace returns the namespace the cluster's namespaced informers are
// scoped to, or "" when they watch the whole cluster.
func WatchNamespace(c container.Container, configName, clusterName string) string {
	cacheKey := fmt.Sprintf(watchNamespaceCacheKeyFormat, configName, clusterName)
	if value, ok := c.Cache().GetIfPresent(cacheKey); ok {
		if namespace, ok := value.(string); ok {
			return namespace
		}
	}
	if cluster := getCluster(c, configName, clusterName); cluster != nil {
		return cluster.GetWatchNamespace()
	}
	return ""
}

// CanListWatchKind reports whether the current identity may list and watch
// kind. It is consulted before an informer is started, in both cluster-wide and
// namespace-scoped mode: identities that are only partially authorized then
// degrade to an empty page after one warning instead of waiting out the sync
// timeout on every startup.
//
// Resource kinds that discovery does not know about, and probes that fail, are
// treated as allowed so an unavailable authorization API cannot hide resources
// the user can actually read.
func CanListWatchKind(c container.Container, configName, clusterName, kind string) bool {
	return canListWatch(c, configName, clusterName, kind, "", "", false)
}

// CanListWatchResource is CanListWatchKind for handlers whose informer watches
// a specific group/resource that cannot be derived from Kind (custom resources,
// EndpointSlices rendered as Endpoints).
func CanListWatchResource(c container.Container, configName, clusterName, kind, group, resource string) bool {
	return canListWatch(c, configName, clusterName, kind, group, resource, true)
}

func canListWatch(c container.Container, configName, clusterName, kind, group, resource string, explicit bool) bool {
	identity := kind
	if explicit {
		identity = fmt.Sprintf("%s/%s", group, resource)
	}
	cacheKey := fmt.Sprintf(kindAccessCacheKeyFormat, configName, clusterName, identity)
	if value, ok := c.Cache().GetIfPresent(cacheKey); ok {
		allowed, _ := value.(bool)
		return allowed
	}

	allowed := probeResourceAccess(c, configName, clusterName, kind, group, resource, explicit)
	c.Cache().Set(cacheKey, allowed)
	return allowed
}

func probeResourceAccess(c container.Container, configName, clusterName, kind, group, resourceName string, explicit bool) bool {
	var resource Resource
	if explicit {
		found, ok := FindResourceByGroupResource(c, configName, clusterName, group, resourceName)
		if !ok {
			return true
		}
		resource = found
	} else {
		found, ok := LookupResourceByKind(c, configName, clusterName, kind)
		if !ok || found.Name == "" {
			return true
		}
		resource = found
	}

	clientSet := c.ClientSet(configName, clusterName)
	if clientSet == nil {
		return true
	}

	// Namespaced resources are probed in the watched namespace (or cluster-wide
	// when the cluster is not namespace-scoped); cluster-scoped resources
	// (nodes, clusterroles, CRDs, ...) can only be probed at cluster scope.
	probeNamespace := ""
	if resource.Namespaced {
		probeNamespace = WatchNamespace(c, configName, clusterName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), authorizationTimeout)
	defer cancel()

	allowed, err := canI(ctx, clientSet, probeNamespace, resource.Group, resource.Name, "list")
	if err != nil {
		log.Debug("resource access probe failed, assuming allowed",
			"config", configName, "cluster", clusterName, "kind", kind, "err", err)
		return true
	}
	if !allowed {
		return false
	}

	allowed, err = canI(ctx, clientSet, probeNamespace, resource.Group, resource.Name, "watch")
	if err != nil {
		return true
	}
	return allowed
}

// canI asks the API server whether the current identity may perform verb on
// resource. An empty namespace probes cluster scope.
func canI(ctx context.Context, clientSet *kubernetes.Clientset, namespace, group, resource, verb string) (bool, error) {
	review := &authv1.SelfSubjectAccessReview{
		Spec: authv1.SelfSubjectAccessReviewSpec{
			ResourceAttributes: &authv1.ResourceAttributes{
				Namespace: namespace,
				Verb:      verb,
				Group:     group,
				Resource:  resource,
			},
		},
	}

	response, err := clientSet.AuthorizationV1().SelfSubjectAccessReviews().Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return false, err
	}
	return response.Status.Allowed, nil
}

func getCluster(c container.Container, configName, clusterName string) *config.Cluster {
	kubeConfig, ok := c.Config().GetKubeConfigInfo(configName)
	if !ok || kubeConfig == nil {
		return nil
	}
	return kubeConfig.Clusters[clusterName]
}
