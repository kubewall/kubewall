package pods

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

func TestTransformPodListUsesMetricsFromSameNamespace(t *testing.T) {
	metrics := &v1beta1.PodMetricsList{
		Items: []v1beta1.PodMetrics{
			{
				ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "blue"},
				Containers: []v1beta1.ContainerMetrics{{
					Name: "app",
					Usage: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("100m"),
						corev1.ResourceMemory: resource.MustParse("128Mi"),
					},
				}},
			},
			{
				ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "green"},
				Containers: []v1beta1.ContainerMetrics{{
					Name: "app",
					Usage: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("250m"),
						corev1.ResourceMemory: resource.MustParse("64Mi"),
					},
				}},
			},
		},
	}
	pods := []corev1.Pod{
		{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "blue"}},
		{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "green"}},
	}

	got := TransformPodList(pods, metrics)
	require.Len(t, got, len(pods))

	byNamespace := make(map[string]PodList, len(got))
	for _, pod := range got {
		byNamespace[pod.Namespace] = pod
	}

	assert.Equal(t, "0.100000", byNamespace["blue"].CPU, "blue must not receive metrics from the same-named green pod")
	assert.Equal(t, "128.00", byNamespace["blue"].Memory)
	assert.Equal(t, "0.250000", byNamespace["green"].CPU)
	assert.Equal(t, "64.00", byNamespace["green"].Memory)
}
