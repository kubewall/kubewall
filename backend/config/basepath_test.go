package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeBasePath(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{name: "empty", value: "", want: ""},
		{name: "root", value: "/", want: ""},
		{name: "leading slash", value: "/kubewall", want: "/kubewall"},
		{name: "trailing slash", value: "/kubewall/", want: "/kubewall"},
		{name: "missing leading slash", value: "kubewall", want: "/kubewall"},
		{name: "nested", value: " /tools/kubewall/ ", want: "/tools/kubewall"},
		{name: "duplicate slashes", value: "//tools//kubewall//", want: "/tools/kubewall"},
		{name: "query string", value: "/kubewall?x=1", wantErr: true},
		{name: "fragment", value: "/kubewall#top", wantErr: true},
		{name: "space", value: "/my kubewall", wantErr: true},
		{name: "percent encoded", value: "/my%20kubewall", wantErr: true},
		{name: "backslash", value: `/my\kubewall`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeBasePath(tt.value)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
