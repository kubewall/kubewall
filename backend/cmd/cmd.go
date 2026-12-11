package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"

	"github.com/charmbracelet/log"
	"github.com/kubewall/kubewall/backend/config"
	"github.com/kubewall/kubewall/backend/container"
	"github.com/kubewall/kubewall/backend/routes"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/pkg/browser"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.PersistentFlags().String("certFile", "", "absolute path to certificate file")
	rootCmd.PersistentFlags().String("keyFile", "", "absolute path to key file")
	rootCmd.PersistentFlags().StringP("port", "p", ":7080", "port to listen on [deprecated, use --listen instead]")
	rootCmd.PersistentFlags().StringP("listen", "l", "[::]:7080", "IP and port to listen on (e.g., localhost:7080, :7080, or [::]:7080)")
	rootCmd.PersistentFlags().Int("k8s-client-qps", 100, "maximum QPS to the master from client")
	rootCmd.PersistentFlags().Int("k8s-client-burst", 200, "Maximum burst for throttle")
	rootCmd.PersistentFlags().Bool("no-open-browser", false, "Do not open the default browser")
	rootCmd.PersistentFlags().String("namespace-scope", config.NamespaceScopeAuto,
		"namespace scope mode: auto restricts informers to the kubeconfig context namespace when cluster-wide list is denied; off always watches cluster-wide")
}

var rootCmd = &cobra.Command{
	Use:   "kubewall",
	Short: "kubewall",
	Long:  `kubewall is a single binary web app to manage multiple clusters https://github.com/kubewall/kubewall`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return Serve(cmd)
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func Serve(cmd *cobra.Command) error {
	env := config.NewEnv()

	k8sClientQPS, err := cmd.Flags().GetInt("k8s-client-qps")
	if err != nil {
		return err
	}
	k9sClientBurst, err := cmd.Flags().GetInt("k8s-client-burst")
	if err != nil {
		return err
	}
	// Determine listen address
	listenAddr, err := cmd.Flags().GetString("listen")
	if err != nil {
		return err
	}
	// Backward compatibility: fallback to --port if --listen is not set
	port, err := cmd.Flags().GetString("port")
	if err != nil {
		return err
	}
	if port != ":7080" {
		log.Warn("Flag --port is deprecated, use --listen instead. This will be removed in a future release.")
		switch {
		case port == "":
			listenAddr = "localhost:7080" // default
		case port[0] == ':':
			listenAddr = "localhost" + port
		default:
			listenAddr = "localhost:" + port
		}
	}
	certFile, err := cmd.Flags().GetString("certFile")
	if err != nil {
		return err
	}
	keyFile, err := cmd.Flags().GetString("keyFile")
	if err != nil {
		return err
	}
	noOpen, err := cmd.Flags().GetBool("no-open-browser")
	if err != nil {
		return err
	}

	namespaceScope, err := cmd.Flags().GetString("namespace-scope")
	if err != nil {
		return err
	}
	if !cmd.Flags().Changed("namespace-scope") {
		if envScope := strings.TrimSpace(os.Getenv("KUBEWALL_NAMESPACE_SCOPE")); envScope != "" {
			namespaceScope = envScope
		}
	}
	config.NamespaceScopeMode = normalizeNamespaceScope(namespaceScope)

	isSecure := certFile != "" || keyFile != ""

	cfg := config.NewAppConfig(Version, listenAddr, k8sClientQPS, k9sClientBurst, isSecure)
	cfg.LoadAppConfig()

	c := container.NewContainer(env, cfg)
	e := echo.NewWithConfig(echo.Config{Logger: slog.New(log.Default())})
	startBanner()
	routes.ConfigureRoutes(e, c)

	if !isSecure && !strings.Contains(c.Config().ListenAddr, "[::]:7080") && !strings.Contains(c.Config().ListenAddr, "localhost") {
		log.Warn("SSE may not work properly without TLS. Use --certFile and --keyFile for HTTPS, or bind to localhost with --listen localhost:7080 to avoid issues.")
	}

	listening := make(chan struct{})
	startConfig := echo.StartConfig{
		Address:          c.Config().ListenAddr,
		HideBanner:       true,
		ListenerAddrFunc: func(net.Addr) { close(listening) },
	}

	errCh := make(chan error, 1)
	if c.Config().IsSecure {
		e.Pre(middleware.HTTPSRedirect())
		go func() {
			errCh <- startTLS(cmd.Context(), e, startConfig, certFile, keyFile)
		}()
	} else {
		go func() {
			errCh <- startConfig.Start(cmd.Context(), e)
		}()
	}

	if err := waitForServerStart(listening, errCh); err != nil {
		return err
	}

	if !noOpen {
		openDefaultBrowser(c.Config().IsSecure, c.Config().ListenAddr)
	}

	return <-errCh
}

// normalizeNamespaceScope maps the flag/env value to a supported mode. Unknown
// values fall back to auto, which is also the historical cluster-wide behaviour
// for identities that can read the whole cluster.
func normalizeNamespaceScope(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), config.NamespaceScopeOff) {
		return config.NamespaceScopeOff
	}
	return config.NamespaceScopeAuto
}

// waitForServerStart blocks until the server's listener has successfully
// bound to its address, or returns the startup error if it fails to bind.
func waitForServerStart(listening <-chan struct{}, errCh <-chan error) error {
	select {
	case err := <-errCh:
		return err
	case <-listening:
		return nil
	}
}

func startTLS(ctx context.Context, e *echo.Echo, startConfig echo.StartConfig, certFile, keyFile string) error {
	certificate, err := os.ReadFile(certFile)
	if err != nil {
		return err
	}
	key, err := os.ReadFile(keyFile)
	if err != nil {
		return err
	}
	return startConfig.StartTLS(ctx, e, certificate, key)
}

func openDefaultBrowser(isSecure bool, listenAddr string) {
	// Split IP and Port
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		// fallback if listenAddr is invalid
		host = "localhost"
		port = "7080"
	}
	// Default to localhost if no IP is provided (e.g., ":7080")
	if host == "" || host == "::" {
		host = "localhost"
	}
	scheme := "http"
	if isSecure {
		scheme = "https"
	}
	url := fmt.Sprintf("%s://%s:%s", scheme, host, port)
	// this will allow container apps to run
	browser.OpenURL(url)
}

func startBanner() {
	fmt.Println(" _          _                        _ _ ")
	fmt.Println("| | ___   _| |__   _____      ____ _| | |")
	fmt.Println("| |/ / | | | '_ \\ / _ \\ \\ /\\ / / _` | | |")
	fmt.Println("|   <| |_| | |_) |  __/\\ V  V / (_| | | |")
	fmt.Println("|_|\\_\\\\__,_|_.__/ \\___| \\_/\\_/ \\__,_|_|_|")
	fmt.Println("___________________________________________")
	fmt.Println("version:", Version)
	fmt.Println("commit:", Commit)
	fmt.Println("https://github.com/kubewall/kubewall")
	fmt.Println("___________________________________________")
}
