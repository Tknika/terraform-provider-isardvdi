package client

// ListNetworkInterfaces obtiene la lista de todas las interfaces de red
func (c *Client) ListNetworkInterfaces() ([]NetworkInterface, error) {
	var interfaces []NetworkInterface
	if err := c.apiRequest("GET", "/admin/items/table/interfaces", nil, &interfaces); err != nil {
		return nil, err
	}
	return interfaces, nil
}
