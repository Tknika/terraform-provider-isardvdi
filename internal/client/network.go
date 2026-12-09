package client

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/hashicorp/go-uuid"
)

// La API v4 de Isard tiene el servicio de redes de usuario pero sus rutas
// (/item/user/networks) están desactivadas. El provider gestiona las redes a
// través de la tabla de administración user_networks, reproduciendo lo que
// hace ese servicio al crearlas. Requiere un usuario con rol admin.
const userNetworksTable = "user_networks"

// Network representa una red de usuario
type Network struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Model       string                 `json:"model"`
	QoSID       string                 `json:"qos_id"`
	MetadataID  string                 `json:"-"`
	RawMetadata json.Number            `json:"metadata_id"`
	Allowed     map[string]interface{} `json:"allowed"`
	User        string                 `json:"user"`
	Group       string                 `json:"group"`
	Category    string                 `json:"category"`
	Created     string                 `json:"created"`
	Modified    string                 `json:"modified"`
}

// metadataIDFromUUID calcula el metadata_id (identificador de la red para
// OpenFlow) igual que Isard: los 64 bits bajos del UUID de la red.
func metadataIDFromUUID(id string) (uint64, error) {
	b, err := uuid.ParseUUID(id)
	if err != nil {
		return 0, err
	}
	var v uint64
	for _, x := range b[8:] {
		v = v<<8 | uint64(x)
	}
	return v, nil
}

// CreateNetwork crea una red de usuario propiedad del usuario autenticado y
// devuelve su id.
func (c *Client) CreateNetwork(name, description, model, qosID string, allowed map[string]interface{}) (string, error) {
	claims, err := c.Claims()
	if err != nil {
		return "", fmt.Errorf("error creando red: no se pudo identificar al usuario: %w", err)
	}

	id, err := uuid.GenerateUUID()
	if err != nil {
		return "", fmt.Errorf("error generando el id de la red: %w", err)
	}
	metadataID, err := metadataIDFromUUID(id)
	if err != nil {
		return "", fmt.Errorf("error calculando metadata_id: %w", err)
	}

	if model == "" {
		model = "virtio"
	}
	if qosID == "" {
		qosID = "unlimited"
	}
	if allowed == nil {
		// Por defecto, solo el propietario
		allowed = map[string]interface{}{"roles": false, "categories": false, "groups": false, "users": []string{}}
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	network := map[string]interface{}{
		"id":          id,
		"name":        name,
		"description": description,
		"kind":        "user_network",
		"model":       model,
		"qos_id":      qosID,
		"metadata_id": metadataID,
		"allowed":     allowed,
		"user":        claims.UserID,
		"group":       claims.GroupID,
		"category":    claims.CategoryID,
		"created":     now,
		"modified":    now,
	}
	if err := c.addTableItem(userNetworksTable, network); err != nil {
		return "", fmt.Errorf("error creando red: %w", err)
	}
	return id, nil
}

// GetNetwork obtiene una red de usuario. Devuelve un error que cumple
// IsNotFound si no existe.
func (c *Client) GetNetwork(networkID string) (*Network, error) {
	var network Network
	if err := c.getTableItem(userNetworksTable, networkID, &network); err != nil {
		return nil, err
	}
	network.MetadataID = formatMetadataID(network.RawMetadata)
	return &network, nil
}

// formatMetadataID devuelve metadata_id como entero. RethinkDB guarda los
// números como double, así que Isard lo devuelve a menudo en notación
// científica (1.32e+19).
func formatMetadataID(n json.Number) string {
	if v, err := strconv.ParseUint(n.String(), 10, 64); err == nil {
		return strconv.FormatUint(v, 10)
	}
	if f, err := n.Float64(); err == nil {
		return strconv.FormatFloat(f, 'f', 0, 64)
	}
	return n.String()
}

// UpdateNetwork actualiza los campos indicados (los nil no se cambian)
func (c *Client) UpdateNetwork(networkID string, name, description, model, qosID *string, allowed map[string]interface{}) error {
	payload := map[string]interface{}{
		"id":       networkID,
		"modified": time.Now().UTC().Format(time.RFC3339Nano),
	}
	if name != nil {
		payload["name"] = *name
	}
	if description != nil {
		payload["description"] = *description
	}
	if model != nil {
		payload["model"] = *model
	}
	if qosID != nil {
		payload["qos_id"] = *qosID
	}
	if allowed != nil {
		payload["allowed"] = allowed
	}
	if err := c.updateTableItem(userNetworksTable, payload); err != nil {
		return fmt.Errorf("error actualizando red: %w", err)
	}
	return nil
}

// DeleteNetwork elimina una red de usuario (no falla si ya no existe)
func (c *Client) DeleteNetwork(networkID string) error {
	if err := c.deleteTableItem(userNetworksTable, networkID); err != nil {
		return fmt.Errorf("error eliminando red: %w", err)
	}
	return nil
}
