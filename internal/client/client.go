package client

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tknika/terraform-provider-isardvdi/internal/constants"
)

// Client holds the connection information
type Client struct {
	HTTPClient *http.Client
	HostURL    string
	Token      string

	// Credenciales guardadas para renovar el token cuando caduca (auth "form").
	// Los tokens de Isard duran ~5 minutos, menos que algunas esperas del provider.
	authMu     sync.Mutex
	categoryID string
	username   string
	password   string
}

// reauthTransport reintenta una vez las peticiones que devuelven 401 tras
// volver a hacer login, para que las operaciones largas (esperas, polling)
// sobrevivan a la caducidad del token.
type reauthTransport struct {
	base   http.RoundTripper
	client *Client
}

func (t *reauthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.base.RoundTrip(req)
	if err != nil || res.StatusCode != http.StatusUnauthorized {
		return res, err
	}

	usedToken := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
	if usedToken == "" || !t.client.canReauth() {
		return res, nil
	}
	if req.Body != nil && req.GetBody == nil {
		// No se puede reenviar el cuerpo: devolver el 401 original
		return res, nil
	}

	newToken, rerr := t.client.refreshToken(usedToken)
	if rerr != nil {
		return res, nil
	}

	retry := req.Clone(req.Context())
	if req.GetBody != nil {
		body, berr := req.GetBody()
		if berr != nil {
			return res, nil
		}
		retry.Body = body
	}
	retry.Header.Set("Authorization", "Bearer "+newToken)

	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return t.base.RoundTrip(retry)
}

func (c *Client) canReauth() bool {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	return c.username != "" && c.password != ""
}

// refreshToken vuelve a hacer login salvo que otra goroutine ya haya renovado
// el token que falló, y devuelve el token vigente.
func (c *Client) refreshToken(failedToken string) (string, error) {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	if c.Token != failedToken {
		return c.Token, nil
	}
	if err := c.formLogin(c.categoryID, c.username, c.password); err != nil {
		return "", err
	}
	return c.Token, nil
}

// NewClient creates a new client
func NewClient(host, token string, sslVerification bool) *Client {
	// Configurar transporte HTTP con opción de verificación SSL configurable
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: !sslVerification},
	}
	
	c := &Client{
		HostURL: host,
		Token:   token,
	}
	c.HTTPClient = &http.Client{
		Timeout:   60 * time.Second,
		Transport: &reauthTransport{base: tr, client: c},
	}
	return c
}

// SignIn performs the authentication flow
func (c *Client) SignIn(authMethod, categoryID, username, password string) error {
	if authMethod == "token" {
		// Cuando usamos token, simplemente lo usamos directamente sin hacer llamadas adicionales
		// El token ya está almacenado en c.Token desde NewClient
		return nil
	}

	if authMethod == "form" {
		c.authMu.Lock()
		defer c.authMu.Unlock()
		if err := c.formLogin(categoryID, username, password); err != nil {
			return err
		}
		c.categoryID, c.username, c.password = categoryID, username, password
		return nil
	}

	return nil
}

// formLogin hace login por formulario y guarda el token en c.Token.
// El llamante debe tener c.authMu.
func (c *Client) formLogin(categoryID, username, password string) error {
	reqURL := fmt.Sprintf("https://%s%s?provider=form&category_id=%s", c.HostURL, constants.LoginPath, categoryID)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("username", username)
	_ = writer.WriteField("password", password)
	if err := writer.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest("POST", reqURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "text/plain")

	return c.executeAuthRequest(req)
}

func (c *Client) executeAuthRequest(req *http.Request) error {
	body, err := c.doRequest(req)
	if err != nil {
		return err
	}

	// Intentamos parsear la respuesta para encontrar el token temporal (JSON)
	var authResp map[string]interface{}
	if err := json.Unmarshal(body, &authResp); err == nil {
		// Búsqueda del token en la respuesta
		// Caso 1: {"data": "token_string"}
		if token, ok := authResp["data"].(string); ok {
			c.Token = token
			return nil
		}
		// Caso 2: {"token": "token_string"}
		if token, ok := authResp["token"].(string); ok {
			c.Token = token
			return nil
		}

		// Caso 3: {"data": {"token": "token_string"}}
		if data, ok := authResp["data"].(map[string]interface{}); ok {
			if token, ok := data["token"].(string); ok {
				c.Token = token
				return nil
			}
		}
	}

	// Si falla el parseo JSON o no se encuentra estructura,
	// y el body no está vacío, asumimos que es el token en texto plano (auth form)
	if len(body) > 0 {
		// Podríamos añadir validación extra (ej. longitud mínima)
		c.Token = string(body)
		return nil
	}

	return fmt.Errorf("no se encontró el token en la respuesta de login. Respuesta cruda: %s", string(body))
}

// doRequest helper for executing requests
func (c *Client) doRequest(req *http.Request) ([]byte, error) {
	res, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}

	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("status: %d, body: %s", res.StatusCode, body)
	}

	return body, nil
}
