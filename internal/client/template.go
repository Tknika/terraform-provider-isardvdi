package client

// Template representa la estructura de un template en la API
type Template struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Group       string `json:"group"`
	UserID      string `json:"user_id"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Status      string `json:"status"`
	DesktopSize int64  `json:"desktop_size"`
}

// GetTemplates obtiene los templates que pertenecen al usuario autenticado.
//
// La API v4 ya no devuelve categoría, grupo ni propietario en este listado.
// Como son templates del propio usuario, se rellenan con los datos del token
// (igual que hacía la v3). Icon y DesktopSize ya no están disponibles.
func (c *Client) GetTemplates() ([]Template, error) {
	var resp struct {
		Templates []Template `json:"templates"`
	}
	if err := c.apiRequest("GET", "/items/templates", nil, &resp); err != nil {
		return nil, err
	}

	if claims, err := c.Claims(); err == nil {
		for i := range resp.Templates {
			resp.Templates[i].UserID = claims.UserID
			resp.Templates[i].Category = claims.CategoryID
			resp.Templates[i].Group = claims.GroupID
		}
	}

	return resp.Templates, nil
}
