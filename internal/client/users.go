package client

import "net/url"

// User representa un usuario en Isard VDI
type User struct {
	ID                      string                 `json:"id"`
	Name                    string                 `json:"name"`
	Username                string                 `json:"username,omitempty"`
	UID                     string                 `json:"uid,omitempty"`
	Email                   string                 `json:"email,omitempty"`
	Active                  bool                   `json:"active,omitempty"`
	Role                    string                 `json:"role,omitempty"`
	Category                string                 `json:"category,omitempty"`
	Group                   string                 `json:"group,omitempty"`
	SecondaryGroups         []string               `json:"secondary_groups,omitempty"`
	Provider                string                 `json:"provider,omitempty"`
	Accessed                float64                `json:"accessed,omitempty"`
	EmailVerified           interface{}            `json:"email_verified,omitempty"`
	DisclaimerAcknowledged  interface{}            `json:"disclaimer_acknowledged,omitempty"`
	RoleName                string                 `json:"role_name,omitempty"`
	CategoryName            string                 `json:"category_name,omitempty"`
	GroupName               string                 `json:"group_name,omitempty"`
	SecondaryGroupsNames    []string               `json:"secondary_groups_names,omitempty"`
}

// GetEmailVerified convierte email_verified a bool
func (u *User) GetEmailVerified() bool {
	if u.EmailVerified == nil {
		return false
	}
	switch v := u.EmailVerified.(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case int:
		return v != 0
	default:
		return false
	}
}

// GetDisclaimerAcknowledged convierte disclaimer_acknowledged a bool
func (u *User) GetDisclaimerAcknowledged() bool {
	if u.DisclaimerAcknowledged == nil {
		return false
	}
	switch v := u.DisclaimerAcknowledged.(type) {
	case bool:
		return v
	case float64:
		return v != 0
	case int:
		return v != 0
	default:
		return false
	}
}

// SearchUsersRequest representa la petición de búsqueda de usuarios
type SearchUsersRequest struct {
	Term string `json:"term"`
}

// GetUsers obtiene la lista de usuarios con información completa
// (incluye los nombres de rol, categoría y grupo)
func (c *Client) GetUsers() ([]User, error) {
	var users []User
	if err := c.apiRequest("GET", "/admin/items/users/management/users", nil, &users); err != nil {
		return nil, err
	}
	return users, nil
}

// SearchUsers busca usuarios por término (nombre). La v4 solo devuelve
// id, name, uid, category y category_name.
func (c *Client) SearchUsers(term string) ([]User, error) {
	var users []User
	if err := c.apiRequest("POST", "/admin/items/users/search", SearchUsersRequest{Term: term}, &users); err != nil {
		return nil, err
	}
	return users, nil
}

// GetUser obtiene un usuario específico por ID
func (c *Client) GetUser(userID string) (*User, error) {
	var user User
	if err := c.apiRequest("GET", "/admin/item/user/"+url.PathEscape(userID), nil, &user); err != nil {
		return nil, err
	}
	return &user, nil
}
