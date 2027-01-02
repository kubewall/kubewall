package poddisruptionbudgets

import (
	"testing"

	"github.com/stretchr/testify/assert"
	policyV1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
)

func intOrStringPtr(value intstr.IntOrString) *intstr.IntOrString {
	return &value
}

func TestTransformPodDisruptionBudgetItemThresholds(t *testing.T) {
	tests := []struct {
		name           string
		minAvailable   *intstr.IntOrString
		maxUnavailable *intstr.IntOrString
		wantMin        string
		wantMax        string
	}{
		{
			name:         "percentage minAvailable",
			minAvailable: intOrStringPtr(intstr.FromString("50%")),
			wantMin:      "50%",
		},
		{
			name:         "integer minAvailable",
			minAvailable: intOrStringPtr(intstr.FromInt32(2)),
			wantMin:      "2",
		},
		{
			name:           "percentage maxUnavailable",
			maxUnavailable: intOrStringPtr(intstr.FromString("25%")),
			wantMax:        "25%",
		},
		{
			name:           "integer maxUnavailable",
			maxUnavailable: intOrStringPtr(intstr.FromInt32(1)),
			wantMax:        "1",
		},
		{
			name:           "zero maxUnavailable",
			maxUnavailable: intOrStringPtr(intstr.FromInt32(0)),
			wantMax:        "0",
		},
		{
			name: "neither threshold",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := policyV1.PodDisruptionBudget{
				Spec: policyV1.PodDisruptionBudgetSpec{
					MinAvailable:   tt.minAvailable,
					MaxUnavailable: tt.maxUnavailable,
				},
			}

			got := TransformPodDisruptionBudgetItem(item)

			assert.Equal(t, tt.wantMin, got.Spec.MinAvailable, "minAvailable")
			assert.Equal(t, tt.wantMax, got.Spec.MaxUnavailable, "maxUnavailable")
		})
	}
}
