package client

import (
	"fmt"
	"net/url"
	"time"
)

// Media representa un media en Isard VDI
type Media struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	URL         FlexString             `json:"url_web,omitempty"`
	URLIsard    interface{}            `json:"url_isard,omitempty"`
	Kind        string                 `json:"kind"`
	Status      string                 `json:"status,omitempty"`
	User        string                 `json:"user"`
	Category    string                 `json:"category"`
	Group       string                 `json:"group"`
	Allowed     map[string]interface{} `json:"allowed,omitempty"`
	Icon        string                 `json:"icon,omitempty"`
	Path        string                 `json:"path,omitempty"`
	Progress    map[string]interface{} `json:"progress,omitempty"`
	Accessed    float64                `json:"accessed,omitempty"`
}

// mediaHypervisorsPool es el pool de hipervisores donde Isard descarga los
// medias. La API v4 lo exige al crear; las instalaciones estándar solo tienen
// "default".
const mediaHypervisorsPool = "default"

func mediaPath(mediaID, suffix string) string {
	return "/item/media/" + url.PathEscape(mediaID) + suffix
}

// CreateMedia crea un media que Isard descarga desde url y devuelve su id. La
// descarga continúa en segundo plano. allowed usa el formato de Isard: para
// roles, categories, groups y users, false (nadie), [] (todos) o una lista.
func (c *Client) CreateMedia(
	name string,
	description string,
	mediaURL string,
	kind string,
	allowed map[string]interface{},
) (string, error) {
	if allowed == nil {
		allowed = map[string]interface{}{"roles": false, "categories": false, "groups": false, "users": false}
	}
	payload := map[string]interface{}{
		"name":              name,
		"description":       description,
		"url":               mediaURL,
		"kind":              kind,
		"allowed":           allowed,
		"hypervisors_pools": []string{mediaHypervisorsPool},
	}

	var resp struct {
		ID string `json:"id"`
	}
	if err := c.apiRequest("POST", "/item/media", payload, &resp); err != nil {
		return "", fmt.Errorf("error creando media: %w", err)
	}
	if resp.ID == "" {
		return "", fmt.Errorf("error creando media: la API no devolvió el id")
	}
	return resp.ID, nil
}

// GetMedia obtiene un media por id. Devuelve un error que cumple IsNotFound si
// no existe.
func (c *Client) GetMedia(mediaID string) (*Media, error) {
	var media Media
	if err := c.apiRequest("GET", mediaPath(mediaID, ""), nil, &media); err != nil {
		return nil, err
	}
	return &media, nil
}

// WaitForMediaDownloaded espera a que Isard termine de descargar el media.
// Hasta entonces Isard no deja usarlo: lo descarta de los desktops y rechaza
// los deployments que lo incluyen.
func (c *Client) WaitForMediaDownloaded(mediaID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		media, err := c.GetMedia(mediaID)
		if err != nil {
			return err
		}
		switch media.Status {
		case "Downloaded":
			return nil
		case "DownloadFailed", "DownloadFailedInvalidFormat", "deleted", "Deleting":
			return fmt.Errorf("la descarga del media falló (estado: %s)", media.Status)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timeout esperando la descarga del media después de %s (estado: %s)", timeout, media.Status)
		}
		time.Sleep(3 * time.Second)
	}
}

// UpdateMediaAllowed cambia los grupos y usuarios que pueden usar el media.
// La API v4 no permite cambiar roles ni categorías de un media existente.
// Cada valor es false (nadie), [] (todos) o una lista de ids.
func (c *Client) UpdateMediaAllowed(mediaID string, groups, users interface{}) error {
	payload := map[string]interface{}{"groups": groups, "users": users}
	if err := c.apiRequest("PUT", mediaPath(mediaID, "/update-allowed"), payload, nil); err != nil {
		return fmt.Errorf("error actualizando los permisos del media: %w", err)
	}
	return nil
}

// GetMedias obtiene la lista de medias del usuario
func (c *Client) GetMedias() ([]Media, error) {
	var resp struct {
		Media []Media `json:"media"`
	}
	if err := c.apiRequest("GET", "/items/media", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Media, nil
}

// DeleteMedia elimina un media (no falla si ya no existe). Isard lo quita
// también de los desktops que lo tengan adjunto.
func (c *Client) DeleteMedia(mediaID string) error {
	err := c.apiRequest("DELETE", mediaPath(mediaID, ""), nil, nil)
	if err != nil && !IsNotFound(err) {
		return fmt.Errorf("error eliminando media: %w", err)
	}
	return nil
}
