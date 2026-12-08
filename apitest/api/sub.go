//go:build apitest

package api

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// SubProxies decodes a proxy-provider YAML document (the /proxies* body) and returns its
// proxies as a name->uuid map, skipping the empty-state direct fallback entry.
func SubProxies(body []byte) (map[string]string, error) {
	var doc struct {
		Proxies []struct {
			Name string `yaml:"name"`
			Type string `yaml:"type"`
			UUID string `yaml:"uuid"`
		} `yaml:"proxies"`
	}

	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("proxy-provider is not valid YAML: %w", err)
	}

	out := make(map[string]string, len(doc.Proxies))
	for _, p := range doc.Proxies {
		if p.Type == "direct" {
			continue
		}

		out[p.Name] = p.UUID
	}

	return out, nil
}

// SubProxyProviderURLs decodes a rendered mihomo subscription (/sub YAML body) and
// returns its proxy-providers map as providerKey -> url.
func SubProxyProviderURLs(body []byte) (map[string]string, error) {
	var doc struct {
		ProxyProviders map[string]struct {
			URL string `yaml:"url"`
		} `yaml:"proxy-providers"`
	}

	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("subscription is not valid YAML: %w", err)
	}

	out := make(map[string]string, len(doc.ProxyProviders))
	for k, v := range doc.ProxyProviders {
		out[k] = v.URL
	}

	return out, nil
}
