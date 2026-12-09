package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// APIPrefix es el prefijo de todas las rutas de la API v4 de Isard.
const APIPrefix = "/api/v4"

// APIError es el error que devuelve apiRequest cuando Isard responde con un
// código distinto de 2xx.
type APIError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s %s: status %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

// ErrNotFound indica que el elemento pedido no existe en Isard.
var ErrNotFound = errors.New("not found")

// IsNotFound indica si el error es ErrNotFound o un 404 de la API.
func IsNotFound(err error) bool {
	if errors.Is(err, ErrNotFound) {
		return true
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// IsStatus indica si el error es una respuesta de la API con ese código.
func IsStatus(err error, status int) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == status
}

func (c *Client) currentToken() string {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.Token
}

// apiRequest hace una petición JSON a la API v4. path es relativo a /api/v4
// (por ejemplo "/items/templates"). payload se serializa como JSON si no es
// nil y la respuesta se decodifica en out si no es nil.
func (c *Client) apiRequest(method, path string, payload, out interface{}) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("%s %s: error serializando la petición: %w", method, path, err)
		}
		// bytes.Reader permite a http.NewRequest rellenar GetBody, necesario
		// para que reauthTransport pueda reenviar el cuerpo tras un 401.
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, "https://"+c.HostURL+APIPrefix+path, body)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.currentToken())
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer res.Body.Close()

	respBody, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("%s %s: error leyendo la respuesta: %w", method, path, err)
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return &APIError{Method: method, Path: path, StatusCode: res.StatusCode, Body: strings.TrimSpace(string(respBody))}
	}

	if out != nil && len(bytes.TrimSpace(respBody)) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("%s %s: error interpretando la respuesta: %w", method, path, err)
		}
	}
	return nil
}

// Tablas de administración (/admin/.../table/...): qos_net, interfaces,
// user_networks... Solo accesibles con rol admin (lectura también manager).

// getTableItem lee un elemento por id. Con un id inexistente Isard responde
// 200 con {"id": null}, que aquí se convierte en ErrNotFound.
func (c *Client) getTableItem(table, id string, out interface{}) error {
	var raw json.RawMessage
	if err := c.apiRequest("POST", "/admin/items/table/"+url.PathEscape(table), map[string]string{"id": id}, &raw); err != nil {
		return err
	}
	var probe struct {
		ID interface{} `json:"id"`
	}
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return fmt.Errorf("%s %s: %w", table, id, ErrNotFound)
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return fmt.Errorf("%s %s: error interpretando la respuesta: %w", table, id, err)
	}
	if probe.ID == nil || probe.ID == "" {
		return fmt.Errorf("%s %s: %w", table, id, ErrNotFound)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: error interpretando la respuesta: %w", table, id, err)
	}
	return nil
}

// listTable devuelve todos los elementos de una tabla.
func (c *Client) listTable(table string, out interface{}) error {
	return c.apiRequest("GET", "/admin/items/table/"+url.PathEscape(table), nil, out)
}

// addTableItem inserta un elemento (item debe incluir el id).
func (c *Client) addTableItem(table string, item interface{}) error {
	return c.apiRequest("POST", "/admin/item/table/add/"+url.PathEscape(table), item, nil)
}

// updateTableItem actualiza los campos enviados de un elemento (item debe
// incluir el id). Isard no comprueba que exista: con un id inexistente
// responde 204 sin hacer nada.
func (c *Client) updateTableItem(table string, item interface{}) error {
	return c.apiRequest("PUT", "/admin/item/table/update/"+url.PathEscape(table), item, nil)
}

// deleteTableItem borra un elemento. Si ya no existe no se considera error.
func (c *Client) deleteTableItem(table, id string) error {
	err := c.apiRequest("DELETE", "/admin/item/table/"+url.PathEscape(table)+"/"+url.PathEscape(id), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// TokenClaims son los datos del usuario que Isard incluye en el token JWT.
type TokenClaims struct {
	UserID     string `json:"user_id"`
	RoleID     string `json:"role_id"`
	CategoryID string `json:"category_id"`
	GroupID    string `json:"group_id"`
	Name       string `json:"name"`
}

// Claims devuelve el usuario al que pertenece el token actual. No verifica la
// firma: solo lee los datos que el propio Isard ha emitido para este cliente.
func (c *Client) Claims() (*TokenClaims, error) {
	parts := strings.Split(c.currentToken(), ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("el token no tiene formato JWT")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil, fmt.Errorf("error decodificando el token: %w", err)
	}

	var envelope struct {
		Data *TokenClaims `json:"data"`
		TokenClaims
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, fmt.Errorf("error interpretando el token: %w", err)
	}
	if envelope.Data != nil && envelope.Data.UserID != "" {
		return envelope.Data, nil
	}
	if envelope.UserID == "" {
		return nil, fmt.Errorf("el token no incluye user_id")
	}
	return &envelope.TokenClaims, nil
}

// FlexString es un texto que la API puede devolver como string, false o null
// (por ejemplo url_web de un media). Los valores no textuales se leen como "".
type FlexString string

func (f *FlexString) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*f = FlexString(s)
		return nil
	}
	*f = ""
	return nil
}
