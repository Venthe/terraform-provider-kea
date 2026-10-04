package keadhcp4

import (
	"sync"

	"github.com/venthe/terraform-provider-kea/kea"
)

type Client struct {
	transport kea.Transport

	// mu serialises commands that mutate the running configuration.
	mu sync.Mutex
}

func NewClient(transport kea.Transport) *Client {
	return &Client{transport: transport}
}
