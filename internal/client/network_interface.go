package client

import "fmt"

const interfacesTable = "interfaces"

// NetworkInterface representa la estructura de una interfaz de red en la API
type NetworkInterface struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Net         string                 `json:"net"`
	Kind        string                 `json:"kind,omitempty"`
	Model       string                 `json:"model,omitempty"`
	QoSID       string                 `json:"qos_id,omitempty"`
	Ifname      string                 `json:"ifname,omitempty"`
	Allowed     map[string]interface{} `json:"allowed,omitempty"`
}

// CreateNetworkInterface crea una nueva interfaz de red
func (c *Client) CreateNetworkInterface(id, name, description, net, kind, model, qosID, ifname string, allowed map[string]interface{}) error {
	payload := map[string]interface{}{
		"id":   id,
		"name": name,
		"net":  net,
	}
	if description != "" {
		payload["description"] = description
	}
	if kind != "" {
		payload["kind"] = kind
	}
	if model != "" {
		payload["model"] = model
	}
	if qosID != "" {
		payload["qos_id"] = qosID
	}
	if ifname != "" {
		payload["ifname"] = ifname
	}
	if allowed != nil {
		payload["allowed"] = allowed
	}

	if err := c.addTableItem(interfacesTable, payload); err != nil {
		return fmt.Errorf("error creando interfaz de red: %w", err)
	}
	return nil
}

// GetNetworkInterface obtiene la información de una interfaz de red. Devuelve
// un error que cumple IsNotFound si no existe.
func (c *Client) GetNetworkInterface(interfaceID string) (*NetworkInterface, error) {
	var iface NetworkInterface
	if err := c.getTableItem(interfacesTable, interfaceID, &iface); err != nil {
		return nil, err
	}
	return &iface, nil
}

// UpdateNetworkInterface actualiza una interfaz de red existente
func (c *Client) UpdateNetworkInterface(id string, name, description, net, kind, model, qosID, ifname *string, allowed map[string]interface{}) error {
	payload := map[string]interface{}{
		"id": id,
	}
	if name != nil {
		payload["name"] = *name
	}
	if description != nil {
		payload["description"] = *description
	}
	if net != nil {
		payload["net"] = *net
	}
	if kind != nil {
		payload["kind"] = *kind
	}
	if model != nil {
		payload["model"] = *model
	}
	if qosID != nil {
		payload["qos_id"] = *qosID
	}
	if ifname != nil {
		payload["ifname"] = *ifname
	}
	if allowed != nil {
		payload["allowed"] = allowed
	}

	if err := c.updateTableItem(interfacesTable, payload); err != nil {
		return fmt.Errorf("error actualizando interfaz de red: %w", err)
	}
	return nil
}

// DeleteNetworkInterface elimina una interfaz de red (no falla si ya no existe)
func (c *Client) DeleteNetworkInterface(interfaceID string) error {
	if err := c.deleteTableItem(interfacesTable, interfaceID); err != nil {
		return fmt.Errorf("error eliminando interfaz de red: %w", err)
	}
	return nil
}
