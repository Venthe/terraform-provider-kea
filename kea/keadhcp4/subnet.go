package keadhcp4

import (
	"context"

	"github.com/venthe/terraform-provider-kea/kea"
)

func (c *Client) GetSubnets(ctx context.Context) ([]Subnet, error) {
	result, err := kea.ExecWithResponse[struct {
		Subnets []Subnet `json:"subnets"`
	}](ctx, c.transport, "subnet4-list", nil)

	if err != nil {
		return nil, err
	}

	if result == nil {
		return []Subnet{}, nil
	}

	return result.Subnets, nil
}

// GetSubnet returns the subnet with the given ID, or nil when it does not exist.
func (c *Client) GetSubnet(ctx context.Context, id uint32) (*SubnetConfig, error) {
	result, err := kea.ExecWithResponse[struct {
		Subnets []SubnetConfig `json:"subnets"`
		Subnet4 []SubnetConfig `json:"subnet4"`
	}](ctx, c.transport, "subnet4-get", struct {
		ID uint32 `json:"id"`
	}{ID: id})
	if err != nil {
		return nil, err
	}

	if result == nil {
		return nil, nil
	}

	// Kea versions differ in which key carries the subnet.
	switch {
	case len(result.Subnets) > 0:
		return &result.Subnets[0], nil
	case len(result.Subnet4) > 0:
		return &result.Subnet4[0], nil
	}

	return nil, nil
}

// SetSubnet adds the subnet, or replaces it when its ID already exists, and persists the configuration.
func (c *Client) SetSubnet(ctx context.Context, subnet SubnetConfig) error {
	existing, err := c.GetSubnet(ctx, subnet.ID)
	if err != nil {
		return err
	}

	command := "subnet4-add"
	if existing != nil {
		command = "subnet4-update"
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	err = kea.Exec(ctx, c.transport, command, struct {
		Subnet4 []SubnetConfig `json:"subnet4"`
	}{Subnet4: []SubnetConfig{subnet}})
	if err != nil {
		return err
	}

	return c.writeConfig(ctx)
}

func (c *Client) DeleteSubnet(ctx context.Context, id uint32) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	err := kea.Exec(ctx, c.transport, "subnet4-del", struct {
		ID uint32 `json:"id"`
	}{ID: id})
	if err != nil {
		return err
	}

	return c.writeConfig(ctx)
}
