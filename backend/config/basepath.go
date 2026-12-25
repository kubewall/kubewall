package config

import (
	"fmt"
	"path"
	"strings"
)

// NormalizeBasePath canonicalizes a base path to the form used by the router
// and the generated HTML: empty for root, otherwise a leading slash with no
// trailing slash (for example "/kubewall").
func NormalizeBasePath(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "/" {
		return "", nil
	}

	if !strings.HasPrefix(value, "/") {
		value = "/" + value
	}

	cleaned := path.Clean(value)
	if cleaned == "/" || cleaned == "." {
		return "", nil
	}

	for _, r := range cleaned {
		switch {
		case r == '/', r == '-', r == '_', r == '.', r == '~':
			continue
		case r >= 'a' && r <= 'z':
			continue
		case r >= 'A' && r <= 'Z':
			continue
		case r >= '0' && r <= '9':
			continue
		default:
			return "", fmt.Errorf("base path may contain only letters, digits, '/', '-', '_', '.', and '~'")
		}
	}

	return cleaned, nil
}
