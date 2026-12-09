package client

import (
	"fmt"

	"github.com/hashicorp/go-uuid"
)

const qosNetTable = "qos_net"

// QoSNet representa la estructura de un QoS de red en la API
type QoSNet struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Bandwidth   map[string]interface{} `json:"bandwidth,omitempty"`
}

// CreateQoSNet crea un nuevo QoS de red
func (c *Client) CreateQoSNet(name, description string, bandwidth map[string]interface{}) (string, error) {
	// La API acepta el id en el alta: generarlo aquí evita tener que buscar
	// después el perfil creado (la API no devuelve el id en la respuesta)
	qosID, err := uuid.GenerateUUID()
	if err != nil {
		return "", fmt.Errorf("error generando el id: %w", err)
	}

	payload := map[string]interface{}{
		"id":   qosID,
		"name": name,
	}
	if description != "" {
		payload["description"] = description
	}
	if len(bandwidth) > 0 {
		payload["bandwidth"] = toIsardBandwidth(bandwidth)
	}

	if err := c.addTableItem(qosNetTable, payload); err != nil {
		return "", fmt.Errorf("error creando QoS de red: %w", err)
	}
	return qosID, nil
}

// GetQoSNet obtiene la información de un QoS de red. Devuelve un error que
// cumple IsNotFound si no existe.
func (c *Client) GetQoSNet(qosID string) (*QoSNet, error) {
	var qos QoSNet
	if err := c.getTableItem(qosNetTable, qosID, &qos); err != nil {
		return nil, err
	}
	qos.Bandwidth = fromIsardBandwidth(qos.Bandwidth)
	return &qos, nil
}

// UpdateQoSNet actualiza un QoS de red existente
func (c *Client) UpdateQoSNet(qosID string, name, description *string, bandwidth map[string]interface{}) error {
	payload := map[string]interface{}{
		"id": qosID,
	}
	if name != nil {
		payload["name"] = *name
	}
	if description != nil {
		payload["description"] = *description
	}
	if len(bandwidth) > 0 {
		payload["bandwidth"] = toIsardBandwidth(bandwidth)
	}

	if err := c.updateTableItem(qosNetTable, payload); err != nil {
		return fmt.Errorf("error actualizando QoS de red: %w", err)
	}
	return nil
}

// DeleteQoSNet elimina un QoS de red (no falla si ya no existe)
func (c *Client) DeleteQoSNet(qosID string) error {
	if err := c.deleteTableItem(qosNetTable, qosID); err != nil {
		return fmt.Errorf("error eliminando QoS de red: %w", err)
	}
	return nil
}

// Isard guarda el ancho de banda con el formato de libvirt:
//
//	{"inbound": {"@average", "@peak", "@burst", "@floor"}, "outbound": {...}}
//
// donde inbound es el tráfico que entra a la VM (descarga) y outbound el que
// sale (subida). El provider usa claves planas (average_download, ...).
var bandwidthKeys = []struct{ flat, dir, attr string }{
	{"average_download", "inbound", "@average"},
	{"peak_download", "inbound", "@peak"},
	{"burst_download", "inbound", "@burst"},
	{"average_upload", "outbound", "@average"},
	{"peak_upload", "outbound", "@peak"},
	{"burst_upload", "outbound", "@burst"},
}

// toIsardBandwidth convierte las claves planas del provider al formato de Isard.
func toIsardBandwidth(flat map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for _, k := range bandwidthKeys {
		v, ok := flat[k.flat]
		if !ok {
			continue
		}
		dir, _ := out[k.dir].(map[string]interface{})
		if dir == nil {
			dir = map[string]interface{}{}
			out[k.dir] = dir
		}
		dir[k.attr] = v
	}
	return out
}

// fromIsardBandwidth convierte el formato de Isard a las claves planas del
// provider (valores float64, como los devuelve encoding/json).
func fromIsardBandwidth(api map[string]interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	for _, k := range bandwidthKeys {
		dir, ok := api[k.dir].(map[string]interface{})
		if !ok {
			continue
		}
		if v, ok := dir[k.attr].(float64); ok {
			out[k.flat] = v
		}
	}
	return out
}
