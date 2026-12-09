package client

import (
	"fmt"
	"net/url"
	"sort"
	"time"
)

// Desktop representa un desktop tal como lo devuelve /item/desktop/{id}/get-info
type Desktop struct {
	ID          string
	Name        string
	Description string
	// TemplateID: la API v4 no devuelve el template de origen de un desktop,
	// así que siempre está vacío al leer.
	TemplateID string
	Status     string
	VCPUs      int64
	Memory     float64
	Interfaces []string
	ISOs       []string
	Floppies   []string
	Viewers    []string
}

// DesktopSpec son los datos para crear o editar un desktop persistente. Los
// punteros y slices nil no se envían: Isard conserva el valor del template
// (al crear) o el actual (al editar).
type DesktopSpec struct {
	Name        *string
	Description *string
	VCPUs       *int64
	Memory      *float64
	Interfaces  []string
	ISOs        []string
	Floppies    []string
	Viewers     []string
}

// desktopInfo es la parte de la respuesta de get-info que usa el provider.
type desktopInfo struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Status          string `json:"status"`
	GuestProperties struct {
		Viewers map[string]interface{} `json:"viewers"`
	} `json:"guest_properties"`
	Hardware struct {
		VCPUs      int64   `json:"vcpus"`
		Memory     float64 `json:"memory"`
		Interfaces []struct {
			ID string `json:"id"`
		} `json:"interfaces"`
		ISOs []struct {
			ID string `json:"id"`
		} `json:"isos"`
		Floppies []struct {
			ID string `json:"id"`
		} `json:"floppies"`
	} `json:"hardware"`
}

func desktopPath(desktopID string, suffix string) string {
	return "/item/desktop/" + url.PathEscape(desktopID) + suffix
}

// Payload construye el cuerpo de creación/edición con solo los campos fijados.
func (s DesktopSpec) Payload() map[string]interface{} {
	payload := map[string]interface{}{}
	if s.Name != nil {
		payload["name"] = *s.Name
	}
	if s.Description != nil {
		payload["description"] = *s.Description
	}

	hardware := map[string]interface{}{}
	if s.VCPUs != nil {
		hardware["vcpus"] = *s.VCPUs
	}
	if s.Memory != nil {
		hardware["memory"] = *s.Memory
	}
	if s.Interfaces != nil {
		hardware["interfaces"] = s.Interfaces
	}
	if s.ISOs != nil {
		hardware["isos"] = mediaRefs(s.ISOs)
	}
	if s.Floppies != nil {
		hardware["floppies"] = mediaRefs(s.Floppies)
	}
	if len(hardware) > 0 {
		payload["hardware"] = hardware
	}

	if s.Viewers != nil {
		viewers := map[string]interface{}{}
		for _, v := range s.Viewers {
			viewers[v] = map[string]interface{}{"options": nil}
		}
		payload["guest_properties"] = map[string]interface{}{"viewers": viewers}
	}
	return payload
}

// mediaRefs convierte ids de media al formato {id, name} que exige la v4.
// Isard solo usa el id para adjuntar el media.
func mediaRefs(ids []string) []map[string]string {
	refs := make([]map[string]string, len(ids))
	for i, id := range ids {
		refs[i] = map[string]string{"id": id, "name": id}
	}
	return refs
}

// CreatePersistentDesktop crea un desktop persistente a partir de un template
// y devuelve su id.
func (c *Client) CreatePersistentDesktop(templateID string, spec DesktopSpec) (string, error) {
	payload := spec.Payload()
	payload["template_id"] = templateID
	payload["persistent"] = true

	var resp struct {
		ID string `json:"id"`
	}
	if err := c.apiRequest("POST", "/item/desktop", payload, &resp); err != nil {
		return "", fmt.Errorf("error creando desktop: %w", err)
	}
	if resp.ID == "" {
		return "", fmt.Errorf("error creando desktop: la API no devolvió el id")
	}
	return resp.ID, nil
}

// EditDesktop modifica un desktop. Isard solo lo permite con el desktop parado.
func (c *Client) EditDesktop(desktopID string, spec DesktopSpec) error {
	if err := c.apiRequest("PUT", desktopPath(desktopID, "/edit"), spec.Payload(), nil); err != nil {
		return fmt.Errorf("error editando desktop: %w", err)
	}
	return nil
}

// GetDesktop obtiene la información de un desktop. Devuelve un error que
// cumple IsNotFound si no existe.
func (c *Client) GetDesktop(desktopID string) (*Desktop, error) {
	var info desktopInfo
	if err := c.apiRequest("GET", desktopPath(desktopID, "/get-info"), nil, &info); err != nil {
		return nil, err
	}

	d := &Desktop{
		ID:          desktopID,
		Name:        info.Name,
		Description: info.Description,
		Status:      info.Status,
		VCPUs:       info.Hardware.VCPUs,
		Memory:      info.Hardware.Memory,
		Interfaces:  []string{},
		ISOs:        []string{},
		Floppies:    []string{},
		Viewers:     []string{},
	}
	for _, i := range info.Hardware.Interfaces {
		d.Interfaces = append(d.Interfaces, i.ID)
	}
	for _, i := range info.Hardware.ISOs {
		d.ISOs = append(d.ISOs, i.ID)
	}
	for _, f := range info.Hardware.Floppies {
		d.Floppies = append(d.Floppies, f.ID)
	}
	for v := range info.GuestProperties.Viewers {
		d.Viewers = append(d.Viewers, v)
	}
	sort.Strings(d.Viewers)
	return d, nil
}

// DeleteDesktop elimina un desktop de forma permanente (no falla si ya no existe)
func (c *Client) DeleteDesktop(desktopID string) error {
	err := c.apiRequest("DELETE", desktopPath(desktopID, "?permanent=true"), nil, nil)
	if err != nil && !IsNotFound(err) {
		return fmt.Errorf("error eliminando desktop: %w", err)
	}
	return nil
}

// StopDesktop pide el apagado ordenado de un desktop
func (c *Client) StopDesktop(desktopID string) error {
	if err := c.apiRequest("PUT", desktopPath(desktopID, "/stop"), nil, nil); err != nil {
		return fmt.Errorf("error deteniendo desktop: %w", err)
	}
	return nil
}

// ForceStopDesktop fuerza la parada de un desktop
func (c *Client) ForceStopDesktop(desktopID string) error {
	if err := c.apiRequest("PUT", desktopPath(desktopID, "/force-stop"), nil, nil); err != nil {
		return fmt.Errorf("error forzando la parada del desktop: %w", err)
	}
	return nil
}

// GetDesktopStatus obtiene el estado actual de un desktop ("not_found" si no existe)
func (c *Client) GetDesktopStatus(desktopID string) (string, error) {
	var resp struct {
		Status string `json:"status"`
	}
	if err := c.apiRequest("GET", desktopPath(desktopID, ""), nil, &resp); err != nil {
		if IsNotFound(err) {
			return "not_found", nil
		}
		return "", err
	}
	if resp.Status == "" {
		return "unknown", nil
	}
	return resp.Status, nil
}

// IsDesktopStopped indica si el estado corresponde a un desktop parado
// (los únicos estados en los que Isard permite editarlo).
func IsDesktopStopped(status string) bool {
	switch status {
	case "Stopped", "stopped", "Shutdown", "shutdown", "Failed", "failed":
		return true
	}
	return false
}

// WaitForDesktopStopped espera a que un desktop se detenga completamente
func (c *Client) WaitForDesktopStopped(desktopID string, maxWaitSeconds int) error {
	deadline := time.Now().Add(time.Duration(maxWaitSeconds) * time.Second)
	for {
		status, err := c.GetDesktopStatus(desktopID)
		if err != nil {
			return fmt.Errorf("error obteniendo estado del desktop: %w", err)
		}
		if IsDesktopStopped(status) || status == "not_found" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout esperando a que se detenga el desktop después de %d segundos (estado: %s)", maxWaitSeconds, status)
		}
		time.Sleep(2 * time.Second)
	}
}
