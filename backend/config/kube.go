package config

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/charmbracelet/log"
	apiextensionsclientset "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	apiextensionsinformers "k8s.io/apiextensions-apiserver/pkg/client/informers/externalversions"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"
)

// serviceAccountNamespaceFile holds the namespace of the service account the
// process runs as when kubewall is deployed inside a cluster.
const serviceAccountNamespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

type KubeConfigInfo struct {
	Name         string              `json:"name"`
	AbsolutePath string              `json:"absolutePath"`
	FileExists   bool                `json:"fileExists"`
	Clusters     map[string]*Cluster `json:"clusters"`
}

type Cluster struct {
	Name                     string                                       `json:"name"`
	Namespace                string                                       `json:"namespace"`
	AuthInfo                 string                                       `json:"authInfo"`
	Connected                bool                                         `json:"connected"`
	RestConfig               *rest.Config                                 `json:"-"`
	ClientSet                *kubernetes.Clientset                        `json:"-"`
	DynamicClient            *dynamic.DynamicClient                       `json:"-"`
	DiscoveryClient          *discovery.DiscoveryClient                   `json:"-"`
	SharedInformerFactory    informers.SharedInformerFactory              `json:"-"`
	ExtensionInformerFactory apiextensionsinformers.SharedInformerFactory `json:"-"`
	DynamicInformerFactory   dynamicinformer.DynamicSharedInformerFactory `json:"-"`
	MetricClient             *metricsclient.Clientset                     `json:"-"`
	mu                       sync.Mutex                                   `json:"-"`

	// WatchNamespace is non-empty when this cluster's namespaced informers
	// were restricted to a single namespace (see
	// ScopeInformerFactoriesToNamespace). It is process-local state, never
	// part of the config file.
	WatchNamespace string `json:"-"`

	// stopCh bounds the lifetime of every informer started for this cluster.
	// Informer factories are started with it instead of a never-closing channel
	// so a config reload can actually tear the watches down.
	stopCh   chan struct{}
	stopOnce sync.Once
}

// Done returns the channel closed when this cluster is shut down. Informer
// factories started with it stop their reflectors and drop their watch
// connections to the API server.
//
// A Cluster built outside this package has no stop channel; Done then returns
// nil, which blocks forever and preserves the run-until-exit behaviour.
func (c *Cluster) Done() <-chan struct{} {
	return c.stopCh
}

// Shutdown stops every informer started for this cluster. It is safe to call
// more than once and from multiple goroutines.
func (c *Cluster) Shutdown() {
	if c.stopCh == nil {
		return
	}
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
}

func (c *Cluster) GetClientSet() *kubernetes.Clientset {
	return c.ClientSet
}

func (c *Cluster) GetDynamicClient() *dynamic.DynamicClient {
	return c.DynamicClient
}

func (c *Cluster) GetDiscoveryClient() *discovery.DiscoveryClient {
	return c.DiscoveryClient
}

func (c *Cluster) GetSharedInformerFactory() informers.SharedInformerFactory {
	return c.SharedInformerFactory
}

func (c *Cluster) GetDynamicSharedInformerFactory() dynamicinformer.DynamicSharedInformerFactory {
	return c.DynamicInformerFactory
}

func (c *Cluster) GetExtensionInformerFactory() apiextensionsinformers.SharedInformerFactory {
	return c.ExtensionInformerFactory
}

// GetWatchNamespace returns the namespace this cluster's namespaced informers
// are scoped to, or "" when they watch every namespace.
func (c *Cluster) GetWatchNamespace() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.WatchNamespace
}

// ScopeInformerFactoriesToNamespace rebuilds the typed and dynamic informer
// factories so every namespaced resource is only listed and watched inside
// namespace. Cluster-scoped resources keep their cluster-wide watches.
//
// It must run before any informer is registered or started: handlers obtain
// their informer from the factory at construction time, and a factory that is
// already running cannot be swapped. Callers guard this by invoking it from the
// one-time cluster initialisation path.
func (c *Cluster) ScopeInformerFactoriesToNamespace(namespace string) {
	if namespace == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.WatchNamespace == namespace {
		return
	}

	c.WatchNamespace = namespace
	c.SharedInformerFactory = informers.NewSharedInformerFactoryWithOptions(
		c.ClientSet, 0, informers.WithNamespace(namespace))
	c.DynamicInformerFactory = dynamicinformer.NewFilteredDynamicSharedInformerFactory(
		c.DynamicClient, 0, namespace, nil)
}

func (c *Cluster) GetMetricClient() *metricsclient.Clientset {
	return c.MetricClient
}

func (c *Cluster) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.Connected
}

func (c *Cluster) MarkAsConnected() *Cluster {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.Connected = true
	return c
}

func LoadInClusterConfig() (KubeConfigInfo, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return KubeConfigInfo{}, err
	}
	config.QPS = float32(K8SQPS)
	config.Burst = K8SBURST
	kubeConfig, err := loadClientConfig(config)
	if err != nil {
		return KubeConfigInfo{}, err
	}
	kubeConfig.Name = InClusterKey
	kubeConfig.Namespace = inClusterNamespace()
	newConfig := KubeConfigInfo{
		Name:         InClusterKey,
		AbsolutePath: "",
		FileExists:   true,
		Clusters: map[string]*Cluster{
			InClusterKey: kubeConfig,
		},
	}
	return newConfig, nil
}

// inClusterNamespace returns the namespace the pod runs in, read from the
// mounted service account. It is empty when kubewall runs outside a cluster.
func inClusterNamespace() string {
	content, err := os.ReadFile(serviceAccountNamespaceFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func LoadK8ConfigFromFile(path string) (map[string]*Cluster, error) {
	cmdConfig, err := clientcmd.LoadFromFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig from file: %v", err)
	}

	// save from nil map
	clusters := make(map[string]*Cluster)

	for key, cluster := range cmdConfig.Contexts {
		rc, err := restConfig(path, key)
		if err != nil {
			log.Warn("failed to load restConfig for cluster", "err", err)
			// here we will ignore any invalid context and continue for next
			continue
		}

		kubeConfig, err := loadClientConfig(rc)
		if err != nil {
			log.Warn("failed to load clientConfig for cluster", "err", err)
			// here we will ignore any invalid context and continue for next
			continue
		}

		cfg := &Cluster{
			Name:                     key,
			Namespace:                cluster.Namespace,
			AuthInfo:                 cluster.AuthInfo,
			stopCh:                   make(chan struct{}),
			RestConfig:               kubeConfig.RestConfig,
			ClientSet:                kubeConfig.ClientSet,
			DynamicClient:            kubeConfig.DynamicClient,
			DiscoveryClient:          kubeConfig.DiscoveryClient,
			SharedInformerFactory:    kubeConfig.SharedInformerFactory,
			ExtensionInformerFactory: kubeConfig.ExtensionInformerFactory,
			DynamicInformerFactory:   kubeConfig.DynamicInformerFactory,
			MetricClient:             kubeConfig.MetricClient,
		}

		clusters[key] = cfg
	}

	return clusters, nil
}

func restConfig(path string, contextName string) (*rest.Config, error) {
	loadingRules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: path}
	overrides := &clientcmd.ConfigOverrides{CurrentContext: contextName}
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, overrides)

	restConfig, err := cc.ClientConfig()
	if err != nil {
		log.Error("failed to load Kubernetes client configuration",
			"configPath", path,
			"context", contextName,
			"error", err,
		)
		return nil, fmt.Errorf("failed to load Kubernetes client configuration: %w", err)
	}
	restConfig.ContentType = runtime.ContentTypeProtobuf
	restConfig.AcceptContentTypes = fmt.Sprintf("%s,%s", runtime.ContentTypeProtobuf, runtime.ContentTypeJSON)
	restConfig.QPS = float32(K8SQPS)
	restConfig.Burst = K8SBURST
	if restConfig.BearerToken != "" && isTLSClientConfigEmpty(restConfig) {
		restConfig.Insecure = true
	}

	return restConfig, nil
}

func isTLSClientConfigEmpty(restConfig *rest.Config) bool {
	tlsConfig := restConfig.TLSClientConfig
	return tlsConfig.CertFile == "" && tlsConfig.KeyFile == "" && tlsConfig.CAFile == "" &&
		tlsConfig.CertData == nil && tlsConfig.KeyData == nil && tlsConfig.CAData == nil
}

func loadClientConfig(restConfig *rest.Config) (*Cluster, error) {
	if restConfig == nil {
		return nil, fmt.Errorf("restConfig is nil")
	}

	// Create core clientset first (most critical)
	clientSet, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes clientset: %w", err)
	}

	sharedInformerFactory := informers.NewSharedInformerFactory(clientSet, 0)

	discoveryClient, err := discovery.NewDiscoveryClientForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes DiscoveryClient: %w", err)
	}

	clientset, err := apiextensionsclientset.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes apiextensionsClientset: %w", err)
	}
	externalInformer := apiextensionsinformers.NewSharedInformerFactory(clientset, 0)

	dynamicClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes dynamicClient: %w", err)
	}
	dynamicInformer := dynamicinformer.NewDynamicSharedInformerFactory(dynamicClient, 0)

	metricClient, err := metricsclient.NewForConfig(restConfig)
	if err != nil {
		log.Warn("failed to create metrics client, metrics will be unavailable", "err", err)
		// Continue without metrics client
	}

	return &Cluster{
		stopCh:                   make(chan struct{}),
		RestConfig:               restConfig,
		ClientSet:                clientSet,
		DynamicClient:            dynamicClient,
		DiscoveryClient:          discoveryClient,
		SharedInformerFactory:    sharedInformerFactory,
		ExtensionInformerFactory: externalInformer,
		DynamicInformerFactory:   dynamicInformer,
		MetricClient:             metricClient,
	}, nil
}
