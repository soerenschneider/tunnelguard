package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	defaultMetricsFile         = "/var/lib/node_exporter/tunnelguard.prom"
	defaultWireguardInterface  = "wg0"
	defaultWireguardConfigFile = "/etc/wireguard/wg0.conf"
)

// interfaceNameRegex is the rule wg-quick applies to interface names.
var interfaceNameRegex = regexp.MustCompile(`^[a-zA-Z0-9_=+.-]{1,15}$`)

type TunnelguardConfig struct {
	Interface  string `json:"wg_interface_name"`
	ConfigFile string `json:"wg_config_file"`

	PeerNames map[string]string `json:"peer_names"`

	MetricsFile string `json:"metrics_file"`
}

func getDefault() TunnelguardConfig {
	return TunnelguardConfig{
		Interface:   defaultWireguardInterface,
		ConfigFile:  defaultWireguardConfigFile,
		MetricsFile: defaultMetricsFile,
	}
}

func readConfig(file string) (*TunnelguardConfig, error) {
	conf := getDefault()
	if file == "" {
		return &conf, nil
	}

	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}

	// Reject unknown keys: a typo would otherwise silently fall back to the
	// default value.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&conf); err != nil {
		if strings.Contains(err.Error(), `unknown field "pubkey_dict"`) {
			return nil, errors.New(`config key "pubkey_dict" was renamed to "peer_names"`)
		}
		return nil, fmt.Errorf("could not parse config file: %w", err)
	}

	if err := conf.Validate(); err != nil {
		return nil, err
	}

	return &conf, nil
}

func (c *TunnelguardConfig) Validate() error {
	var errs []error

	if !interfaceNameRegex.MatchString(c.Interface) {
		errs = append(errs, fmt.Errorf("invalid wg_interface_name %q: must be 1-15 characters of [a-zA-Z0-9_=+.-]", c.Interface))
	}

	if strings.TrimSpace(c.ConfigFile) == "" {
		errs = append(errs, errors.New("wg_config_file must not be empty"))
	}

	return errors.Join(errs...)
}
