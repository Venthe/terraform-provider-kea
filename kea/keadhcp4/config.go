package keadhcp4

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/venthe/terraform-provider-kea/kea"
)

const configRoot = "Dhcp4"

// GetGlobalParameters returns the top-level Dhcp4 configuration map.
func (c *Client) GetGlobalParameters(ctx context.Context) (map[string]json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, dhcp4, err := c.getConfig(ctx)
	return dhcp4, err
}

// SetGlobalParameters sets and removes top-level Dhcp4 parameters, then applies and persists the configuration.
func (c *Client) SetGlobalParameters(ctx context.Context, set map[string]any, remove []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	root, dhcp4, err := c.getConfig(ctx)
	if err != nil {
		return err
	}

	for _, key := range remove {
		delete(dhcp4, key)
	}

	for key, value := range set {
		raw, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode %s: %w", key, err)
		}
		dhcp4[key] = raw
	}

	encoded, err := json.Marshal(dhcp4)
	if err != nil {
		return err
	}
	root[configRoot] = encoded

	if err := kea.Exec(ctx, c.transport, "config-set", root); err != nil {
		return fmt.Errorf("config-set: %w", err)
	}

	return c.writeConfig(ctx)
}

func (c *Client) getConfig(ctx context.Context) (root, dhcp4 map[string]json.RawMessage, err error) {
	result, err := kea.ExecWithResponse[map[string]json.RawMessage](ctx, c.transport, "config-get", struct{}{})
	if err != nil {
		return nil, nil, fmt.Errorf("config-get: %w", err)
	}
	if result == nil {
		return nil, nil, fmt.Errorf("config-get: empty response")
	}

	root = *result
	// config-set rejects the integrity hash that config-get returns.
	delete(root, "hash")

	rawDhcp4, ok := root[configRoot]
	if !ok {
		return nil, nil, fmt.Errorf("config-get: response has no %s section", configRoot)
	}

	if err := json.Unmarshal(rawDhcp4, &dhcp4); err != nil {
		return nil, nil, fmt.Errorf("config-get: decode %s: %w", configRoot, err)
	}

	return root, dhcp4, nil
}

func (c *Client) writeConfig(ctx context.Context) error {
	if err := kea.Exec(ctx, c.transport, "config-write", struct{}{}); err != nil {
		return fmt.Errorf("config-write: %w", err)
	}
	return nil
}
