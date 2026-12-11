package config

import (
	"os"
	"path/filepath"
	"sync"

	"k8s.io/client-go/util/homedir"
)

// QPS: queries per second allowed to the Kubernetes API
// Burst: maximum burst for throttle
var K8SQPS = 200
var K8SBURST = 400

const (
	defaultKubeConfigDir = ".kube"
	AppConfigDir         = ".kubewall"
	AppKubeConfigDir     = "kubeconfigs"
	InClusterKey         = "incluster"
)

// Namespace scope modes for --namespace-scope.
const (
	// NamespaceScopeAuto restricts a cluster's informers to the kubeconfig
	// context namespace only when the current identity cannot list resources
	// cluster-wide. Identities with cluster-wide access keep the old behaviour.
	NamespaceScopeAuto = "auto"
	// NamespaceScopeOff always uses cluster-wide informers.
	NamespaceScopeOff = "off"
)

// NamespaceScopeMode is set from --namespace-scope (or
// KUBEWALL_NAMESPACE_SCOPE) before any cluster is loaded.
var NamespaceScopeMode = NamespaceScopeAuto

type Env struct {
	KubeConfigs []KubeConfig `json:"kubeconfigs"`
}

type KubeConfig struct {
	Name         string `json:"name"`
	AbsolutePath string `json:"absolutePath"`
}

type AppConfig struct {
	Version    string                     `json:"version"`
	IsSecure   bool                       `json:"isSecure"`
	ListenAddr string                     `json:"listenAddr"`
	KubeConfig map[string]*KubeConfigInfo `json:"kubeConfigs"`
	mu         sync.RWMutex
}

func NewEnv() *Env {
	env := Env{
		KubeConfigs: make([]KubeConfig, 0),
	}
	createEnvDirAndFile()

	return &env
}

func NewAppConfig(version, listenAddr string, k8sClientQPS, k8sClientBurst int, isSecure bool) *AppConfig {
	K8SQPS = k8sClientQPS
	K8SBURST = k8sClientBurst
	return &AppConfig{
		Version:    version,
		IsSecure:   isSecure,
		ListenAddr: listenAddr,
		KubeConfig: make(map[string]*KubeConfigInfo),
	}
}

func (c *AppConfig) LoadAppConfig() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.loadAppConfigLocked()
}

// ReloadConfig tears down every loaded cluster and rebuilds the whole config.
func (c *AppConfig) ReloadConfig() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.shutdownClustersLocked()
	c.KubeConfig = make(map[string]*KubeConfigInfo)
	c.loadAppConfigLocked()
}

// shutdownClustersLocked stops the informers of every currently loaded cluster.
// Caller must hold c.mu.
func (c *AppConfig) shutdownClustersLocked() {
	for _, kubeConfig := range c.KubeConfig {
		shutdownKubeConfig(kubeConfig)
	}
}

func shutdownKubeConfig(kubeConfig *KubeConfigInfo) {
	if kubeConfig == nil {
		return
	}
	for _, cluster := range kubeConfig.Clusters {
		if cluster != nil {
			cluster.Shutdown()
		}
	}
}

// loadAppConfigLocked performs the actual config loading. Caller must hold c.mu.
func (c *AppConfig) loadAppConfigLocked() {
	c.buildKubeConfigs(filepath.Join(homedir.HomeDir(), defaultKubeConfigDir))
	c.buildKubeConfigs(filepath.Join(homedir.HomeDir(), AppConfigDir, AppKubeConfigDir))

	i, err := LoadInClusterConfig()
	if err == nil {
		c.KubeConfig[InClusterKey] = &i
	}
}

// GetKubeConfigInfo returns the KubeConfigInfo for the given config name.
// It is safe for concurrent use.
func (c *AppConfig) GetKubeConfigInfo(name string) (*KubeConfigInfo, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	info, ok := c.KubeConfig[name]
	return info, ok
}

func (c *AppConfig) buildKubeConfigs(dirPath string) {
	for _, filePath := range readAllFilesInDir(dirPath) {
		if clusters, err := LoadK8ConfigFromFile(filePath); err == nil {
			if len(clusters) > 0 {
				c.KubeConfig[filepath.Base(filePath)] = &KubeConfigInfo{
					Name:         filePath,
					AbsolutePath: filePath,
					FileExists:   true,
					Clusters:     clusters,
				}
			}
		}
	}
}

func readAllFilesInDir(dirPath string) []string {
	var files []string
	dirFiles, err := os.ReadDir(dirPath)
	if err != nil {
		return files
	}
	for _, file := range dirFiles {
		if file.IsDir() {
			continue
		}
		files = append(files, filepath.Join(dirPath, file.Name()))
	}
	return files
}

func (c *AppConfig) RemoveKubeConfig(configName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	shutdownKubeConfig(c.KubeConfig[configName])
	delete(c.KubeConfig, configName)
	return os.Remove(filepath.Join(homedir.HomeDir(), AppConfigDir, AppKubeConfigDir, configName))
}

func (c *AppConfig) ConfigExists(name string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	_, exists := c.KubeConfig[name]
	return exists
}

func (c *AppConfig) SaveKubeConfig(configName string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	filePath := filepath.Join(homedir.HomeDir(), AppConfigDir, AppKubeConfigDir, configName)
	if clusters, err := LoadK8ConfigFromFile(filePath); err == nil {
		if len(clusters) > 0 {
			shutdownKubeConfig(c.KubeConfig[configName])
			c.KubeConfig[configName] = &KubeConfigInfo{
				Name:         filePath,
				AbsolutePath: filePath,
				FileExists:   true,
				Clusters:     clusters,
			}
		}
	}
}

func createEnvDirAndFile() {
	ensureDirExists(filepath.Join(homedir.HomeDir(), AppConfigDir))
	ensureDirExists(filepath.Join(homedir.HomeDir(), AppConfigDir, AppKubeConfigDir))
}

func ensureDirExists(dirPath string) {
	if _, err := os.Stat(dirPath); os.IsNotExist(err) {
		os.MkdirAll(dirPath, 0755)
	}
}
