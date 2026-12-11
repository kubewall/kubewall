package helpers

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMatchResource(t *testing.T) {
	resources := []Resource{
		{Kind: "LimitRange", Name: "limitranges", Group: ""},
		{Kind: "Deployment", Name: "deployments", Group: "apps"},
	}

	t.Run("matches by kind", func(t *testing.T) {
		resource, ok := matchResource(resources, "Deployment")
		assert.True(t, ok)
		assert.Equal(t, "deployments", resource.Name)
		assert.Equal(t, "apps", resource.Group)
	})

	t.Run("falls back to the plural resource name", func(t *testing.T) {
		resource, ok := matchResource(resources, "LimitRanges")
		assert.True(t, ok)
		assert.Equal(t, "LimitRange", resource.Kind)
	})

	t.Run("is case insensitive", func(t *testing.T) {
		resource, ok := matchResource(resources, "deployments")
		assert.True(t, ok)
		assert.Equal(t, "deployments", resource.Name)
	})

	t.Run("reports unknown kinds", func(t *testing.T) {
		_, ok := matchResource(resources, "Workflow")
		assert.False(t, ok)
	})
}