package client

// Group representa un grupo en Isard VDI
type Group struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	ParentCategory string                 `json:"parent_category"`
	LinkedGroups   []string               `json:"linked_groups"`
	Enrollment     map[string]interface{} `json:"enrollment,omitempty"`
}

// GetGroups obtiene la lista de grupos (requiere rol admin o manager)
func (c *Client) GetGroups() ([]Group, error) {
	var groups []Group
	if err := c.apiRequest("GET", "/admin/items/groups", nil, &groups); err != nil {
		return nil, err
	}
	return groups, nil
}
