package main

import (
	"fmt"
	"net/url"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

type config struct {
	// MaxConcurrency bounds simultaneous chat requests per credential.
	// Doubao Work triggers risk controls on parallel conversations per account,
	// so the default is 1.
	MaxConcurrency int `yaml:"max_concurrency"`
	// ClientVersion is the Doubao CLI version sent to Passport and model-catalog
	// endpoints so Doubao returns the full office model roster.
	ClientVersion string `yaml:"client_version"`
	// PublicBaseURL optionally overrides the origin used to construct the QR
	// sign-in page URL when CPA is behind a reverse proxy or OMC host prefix.
	PublicBaseURL string `yaml:"public_base_url"`
	// ExcludeModels hides matching model IDs or keys from model discovery.
	ExcludeModels []string `yaml:"exclude_models"`
}

var configMu sync.RWMutex
var currentConfig = defaults()

func defaults() config {
	return config{
		MaxConcurrency: 1,
		ClientVersion:  defaultClientVersion,
	}
}

func getConfig() config {
	configMu.RLock()
	defer configMu.RUnlock()
	out := currentConfig
	if len(currentConfig.ExcludeModels) > 0 {
		out.ExcludeModels = append([]string(nil), currentConfig.ExcludeModels...)
	}
	return out
}

func configure(raw []byte) error {
	c := defaults()
	if len(raw) > 0 {
		if err := yaml.Unmarshal(raw, &c); err != nil {
			return fmt.Errorf("invalid plugin configuration")
		}
	}
	if c.MaxConcurrency < 1 || c.MaxConcurrency > 10 {
		return fmt.Errorf("invalid doubaowork plugin configuration: max_concurrency must be 1-10")
	}
	c.ClientVersion = strings.TrimSpace(c.ClientVersion)
	if c.ClientVersion == "" || len(c.ClientVersion) > 32 || strings.ContainsAny(c.ClientVersion, "\r\n\t ") {
		return fmt.Errorf("invalid doubaowork plugin configuration: client_version must be a short version string")
	}
	c.PublicBaseURL = strings.TrimRight(strings.TrimSpace(c.PublicBaseURL), "/")
	if c.PublicBaseURL != "" {
		u, err := url.Parse(c.PublicBaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("invalid doubaowork plugin configuration: public_base_url must be an http or https base URL")
		}
	}
	if len(c.ExcludeModels) > 0 {
		cleaned := make([]string, 0, len(c.ExcludeModels))
		for _, item := range c.ExcludeModels {
			item = strings.TrimSpace(item)
			if item != "" {
				cleaned = append(cleaned, item)
			}
		}
		c.ExcludeModels = cleaned
	}
	configMu.Lock()
	currentConfig = c
	configMu.Unlock()
	return nil
}
