# 支持 namespace 级 informer（受限 RBAC 下可用）

- 日期：2026-12-11
- 状态：已实现，待本机构建验证
- 相关终端：hitch terminal 2（`kubewall` v0.0.23，context `netease-ld-release`，身份 `system:serviceaccount:ccc:ccc`）

## 1. 问题与根因

terminal 2 中 kubewall 启动后持续刷出：

```text
failed to watch, will backoff and retry error="failed to list *v1.Pod: pods is forbidden:
User \"system:serviceaccount:ccc:ccc\" cannot list resource \"pods\" ... at the cluster scope"

failed to sync informer within timeout kind=Pod
```

根因：

1. kubewall 的所有 informer 都是**集群级**创建的（`backend/config/kube.go:224`）：

   ```go
   sharedInformerFactory := informers.NewSharedInformerFactory(clientSet, 0)
   ```

   没有使用 `informers.WithNamespace(...)`。
2. 当前 kubeconfig context 的身份是 `system:serviceaccount:ccc:ccc`，只在 `ccc` namespace 内有权限，因此所有集群级 `list/watch` 都返回 `forbidden ... at the cluster scope`。
3. client-go reflector 会无限 backoff 重试；每个 handler 的 `WaitForSync` 还会阻塞 30s（`backend/handlers/base/informers.go:96-106`），于是日志刷屏、首屏变慢、页面数据为空。
4. 官方 Helm chart 默认给 SA 绑 `cluster-admin`，所以标准部署不会遇到；受限 SA 场景目前没有支持。

## 2. 目标

1. 受限（namespace 级）ServiceAccount 也能正常使用 kubewall：自动检测并把 informer 限制到 kubeconfig context 的 namespace。
2. 无权限的资源不再无限重试刷屏、不再让页面首屏空等 30s；只告警一次，并按空数据降级。
3. **默认行为对拥有集群权限的用户完全不变**（auto 模式下检测到集群权限就走现有逻辑）。

## 3. 行为定义

### 3.1 `--namespace-scope=auto`（默认）

每个 cluster 第一次被访问时（`ClusterCacheMiddleware` 内），执行一次权限探测：

1. 用 `SelfSubjectAccessReview` 检查 `list pods` @ cluster scope：
   - **allowed** → 保持集群模式，行为与现在完全一致。
   - **denied** 且 context namespace 非空 → 进入 namespace 模式。
2. namespace 模式：
   - typed informer factory 使用 `informers.NewSharedInformerFactoryWithOptions(clientSet, 0, informers.WithNamespace(ns))`；
   - dynamic informer factory 使用 `dynamicinformer.NewFilteredDynamicSharedInformerFactory(dynamicClient, 0, ns, nil)`；
   - 之后逐个 kind 做 `list` + `watch` 的 `SelfSubjectAccessReview` 预检（集群模式同样生效），denied 的 kind 标记为不可用：
     - 不注册事件处理器；
     - 不在 `WaitForSync` 里空等；
     - 每类只告警一次；
     - 列表/详情/YAML 返回空数据，页面快速打开。
3. in-cluster 场景：namespace 从 `/var/run/secrets/kubernetes.io/serviceaccount/namespace` 读取。

### 3.2 `--namespace-scope=off`

完全保持现状（全部集群级 watch）。

### 3.3 环境变量

`KUBEWALL_NAMESPACE_SCOPE` 可覆盖 flag，方便 Helm / 容器部署。

## 4. 实现设计

### 4.1 `backend/config/kube.go`

- `Cluster` 增加：

  ```go
  // WatchNamespace 非空表示该 cluster 的 namespaced informer 被限制在该 namespace。
  WatchNamespace string `json:"-"`
  ```

  以及 getter `GetWatchNamespace() string`。
- 新增方法（必须在任何 informer 启动前调用）：

  ```go
  func (c *Cluster) ScopeInformerFactoriesToNamespace(ns string)
  ```

  - 加锁、幂等；
  - 重建 `SharedInformerFactory` / `DynamicInformerFactory`；
  - `ExtensionInformerFactory`（CRD 是集群级）保持不变；
  - 不重建 `stopCh`，不影响配置 reload 时的 shutdown。
- `LoadInClusterConfig()` 读取并填充 `Cluster.Namespace`。

### 4.2 `backend/config/config.go`

- 新增常量与包级变量：

  ```go
  const (
      NamespaceScopeAuto = "auto"
      NamespaceScopeOff  = "off"
  )

  var NamespaceScopeMode = NamespaceScopeAuto
  ```

  不修改 `NewAppConfig` 签名，避免影响现有测试。

### 4.3 `backend/cmd/cmd.go`

- 新增 flag：

  ```go
  rootCmd.PersistentFlags().String("namespace-scope", "auto",
      "namespace watch mode: auto restricts informers to the kubeconfig context namespace when cluster-wide list is denied; off disables")
  ```

- 支持 `KUBEWALL_NAMESPACE_SCOPE` 覆盖，写入 `config.NamespaceScopeMode`。

### 4.4 `backend/handlers/helpers/resources.go`

- `Resource` 增加 `Group string` 字段，`CacheAllResources` 时从 `GroupVersion` 解析填充。
  （`SelfSubjectAccessReview` 需要 `group` + `resource`。）

### 4.5 新文件 `backend/handlers/helpers/scope.go`

核心函数：

```go
// ResolveNamespaceScope 决定是否进入 namespace 模式，并在需要时重建 informer factory。
func ResolveNamespaceScope(c container.Container, config, cluster string) error

// WatchNamespace 返回该 cluster 的 watch namespace；未进入 namespace 模式时返回 ""。
func WatchNamespace(c container.Container, config, cluster string) string

// CanListWatchKind 判断当前身份能否 list/watch 指定 kind。
// 探测失败（例如没有 selfsubjectaccessreviews 权限、网络错误）时返回 true，避免误伤。
func CanListWatchKind(c container.Container, config, cluster, kind string) bool
```

细节：

- `canI()` 封装 `AuthorizationV1().SelfSubjectAccessReviews().Create`，`Verb` 分别为 `list` / `watch`。
- 结果缓存在 `container.Cache()`（otter），key 包含 `config`、`cluster`、`kind`，配置 reload 时 `InvalidateAll()` 会清理。
- `ResolveNamespaceScope` 只在 `base.ClusterInit` 里调用一次；探测失败时保持集群模式，不阻塞启动（带 10s context timeout）。

### 4.6 `backend/handlers/base/informers.go` / `base.go`

- `BaseHandler` 增加可选字段 `InformerGroup` / `InformerResource`：当 informer 监控的资源不能从 `Kind` 推断时使用（自定义资源、以 Endpoints 展示的 EndpointSlices）。
- `baseInformer()` 的 `sync.Once` 内先做权限检查（仅 namespace 模式生效）：

  ```go
  if !h.informerReadable() {
      // 标记不可用（写入 cache，保证同一 kind 的所有 handler 实例共享结论）
      // 设置 no-op watch error handler，避免 client-go 默认日志刷屏
      // 不注册 event handler
      log.Warn("resource not readable, informer disabled", "kind", h.Kind, ...)
      return
  }
  ```

- `SetWatchErrorHandler`：对 `apierrors.IsForbidden` 去重——同一 kind 首次 `Warn`，后续静默，避免无限 backoff 时刷屏。
- `StartInformer` / `StartExtensionInformer` / `StartDynamicInformer`：不可读时不再触发 `factory.Start(...)`。
- `WaitForSync`：不可读时立即返回，不再空等 30s。
- 自定义资源改为使用独立的 `dynamicinformer.NewFilteredDynamicInformer`（`StartInformerDirectly`），按 discovery 结果决定是否带 namespace，避免 cluster-scoped CR 被错误地请求成 namespaced URL。

> 说明：informer 在构造时已向 factory 注册，其他 handler 调用 `factory.Start` 时仍可能启动它。但 watch error handler 已被替换为 no-op，因此不会再产生应用层日志洪泛；client-go 自身可能偶发打印 1 次。

### 4.7 `backend/routes/middleware/ClusterCacheMiddleware.go`

在 `base.ClusterInit` 回调中、`CacheAllResources` 之前调用：

```go
helpers.ResolveNamespaceScope(container, config, cluster)
```

`ClusterInit` 的 `sync.Once` 会阻塞并发请求，保证 factory 重建发生在所有 informer 启动之前。

### 4.8 `backend/handlers/namespaces/namespaces.go`（可选，建议做）

namespace 模式下 Namespaces（集群级）通常也被 deny，前端 namespace 过滤器会因为没有选项而隐藏。此时向 Namespaces informer 的 store 注入一个合成对象：

```go
&v1.Namespace{
    ObjectMeta: metav1.ObjectMeta{Name: ns},
    Status:     v1.NamespaceStatus{Phase: v1.NamespaceActive},
}
```

让 UI 至少能显示当前 namespace，详情/YAML 页面也可用。

### 4.9 `README.md`

新增章节 “Namespace-scoped mode / limited RBAC”：

- 适用场景（namespace 级 ServiceAccount / 受限 RBAC）；
- `--namespace-scope=auto|off` 与 `KUBEWALL_NAMESPACE_SCOPE`；
- 自动检测规则与回退行为；
- 已知限制（见下）。

## 5. 不做的事 / 已知限制

- 集群级资源（Nodes、PV、StorageClass、CRD、ClusterRole、PriorityClass、RuntimeClass、CSIDriver 等）在 namespace 模式下通常不可见——除非该 SA 本身拥有集群级权限。
- CRD 列表不可见时，“Custom Resources” 导航会受限；这是没有集群级 CRD 读权限的必然结果。
- 前端协议不改：无权限资源仍以空列表呈现；后续可加 “forbidden” 状态提示。
- 不做自动重试/权限变更监听；RBAC 变化需要重启或 reload config 才会重新探测（cache 4 小时过期）。

## 6. 验证

本地 sandbox 无法拉取 Go 依赖（内网 Nexus 被拦截），实现后需要在本机验证：

1. 构建（参考 `.goreleaser.yaml`）：
   ```bash
   yarn --cwd client install && yarn --cwd client run build
   rm -rf backend/routes/static && mv client/dist backend/routes/static
   cd backend && go build -o kubewall .
   ```
2. 用受限 context 启动：
   ```bash
   ./kubewall --namespace-scope=auto
   ```
   期望：
   - 只出现一条 `namespace-scoped mode enabled`;
   - 每个 denied kind 最多一条 warn；
   - 页面秒开，不再有 `failed to sync informer within timeout` 刷屏。
3. 用 admin context 启动：自动检测为集群模式，行为与现在一致。
4. `--namespace-scope=off`：行为回到现状。

## 7. 风险

- `SelfSubjectAccessReview` 需要 `create selfsubjectaccessreviews` 权限（默认 `system:basic-user` 已绑定 `system:authenticated`）。失败时回退为“允许”，不会误伤。
- factory 重建必须在 informer 注册/启动之前完成；由 `base.ClusterInit` 保证，并在方法内做幂等保护。
- namespace 模式基于 `list pods @ cluster scope` 的探测结果，极端情况下（只有 pod 有集群权限、其他资源受限）可能选到集群模式，此时仍由 per-kind 预检兜底。

## 8. 已完成的本地验证

- `go build ./...` ✅
- `go vet ./...` ✅
- `go test ./...` ✅（`backend/routes/static` 是 embed 构建产物，用临时占位文件验证后已删除）
- `go test -race ./handlers/base/...` ✅
- 未做真实集群联调：当前 sandbox 无法访问内网集群（代理被拦截），需要本机启动验证。

## 参考资料

- [client-go informers](https://pkg.go.dev/k8s.io/client-go/informers)
- [client-go dynamicinformer](https://pkg.go.dev/k8s.io/client-go/dynamic/dynamicinformer)
- [Kubernetes RBAC Authorization](https://kubernetes.io/docs/reference/access-authn-authz/rbac/)
- [SelfSubjectAccessReview API](https://kubernetes.io/docs/reference/kubernetes-api/authorization-resources/self-subject-access-review-v1/)