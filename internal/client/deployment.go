package client

import (
	"fmt"
	"net/url"
	"time"
)

// DeploymentSpec son los datos para crear un deployment de un único tipo de
// desktop (un template), que es el modelo que expone el provider. La API v4
// admite varios tipos por deployment (lista "desktops").
type DeploymentSpec struct {
	Name            string
	Description     string
	TemplateID      string
	DesktopName     string
	Visible         bool
	Groups          interface{} // false o lista de ids
	Users           interface{} // false o lista de ids
	UserPermissions []string
	// Hardware y viewers de los desktops: solo se envían los campos fijados
	// (Name y Description de Desktop no se usan aquí).
	Desktop DesktopSpec
}

// Deployment es lo que el provider lee de GET /item/deployment/{id}.
type Deployment struct {
	ID          string
	Name        string
	Description string
	Visible     bool
	// TemplateID y DesktopName son los del primer (y normalmente único) tipo
	// de desktop del deployment.
	TemplateID   string
	DesktopName  string
	DesktopTypes int
	Desktops     []DeploymentDesktop
}

// DeploymentDesktop es un desktop concreto de un usuario del deployment.
type DeploymentDesktop struct {
	UserID    string
	DesktopID string
	Status    string
}

type deploymentResponse struct {
	Info struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		TagVisible  bool   `json:"tag_visible"`
		Desktops    []struct {
			TagDesktopID string `json:"tag_desktop_id"`
			Name         string `json:"name"`
			Template     string `json:"template"`
		} `json:"desktops"`
	} `json:"info"`
	Users []struct {
		ID       string `json:"id"`
		Desktops []struct {
			DesktopID string `json:"desktop_id"`
			Status    string `json:"status"`
		} `json:"desktops"`
	} `json:"users"`
}

func deploymentPath(deploymentID, suffix string) string {
	return "/item/deployment/" + url.PathEscape(deploymentID) + suffix
}

// CreateDeployment crea un deployment y devuelve su id. Isard crea un desktop
// para cada usuario permitido y otro para el propietario.
func (c *Client) CreateDeployment(spec DeploymentSpec) (string, error) {
	desktop := spec.Desktop.Payload()
	desktop["template_id"] = spec.TemplateID
	desktop["name"] = spec.DesktopName
	// Sin reservables Isard guarda null y luego sus propios endpoints de
	// información del deployment (get-info, info, hardware) fallan con 500 al
	// validar la respuesta, también en la interfaz web. {"vgpus": null} es lo
	// que corresponde a "sin vGPUs".
	desktop["reservables"] = map[string]interface{}{"vgpus": nil}

	userPermissions := spec.UserPermissions
	if userPermissions == nil {
		userPermissions = []string{}
	}
	payload := map[string]interface{}{
		"name":             spec.Name,
		"description":      spec.Description,
		"visible":          spec.Visible,
		"allowed":          map[string]interface{}{"groups": spec.Groups, "users": spec.Users},
		"user_permissions": userPermissions,
		"desktops":         []interface{}{desktop},
	}

	var resp struct {
		ID string `json:"id"`
	}
	if err := c.apiRequest("POST", "/item/deployment", payload, &resp); err != nil {
		return "", fmt.Errorf("error creando deployment: %w", err)
	}
	if resp.ID == "" {
		return "", fmt.Errorf("error creando deployment: la API no devolvió el id")
	}
	return resp.ID, nil
}

// GetDeployment obtiene un deployment. Devuelve un error que cumple
// IsNotFound si no existe.
func (c *Client) GetDeployment(deploymentID string) (*Deployment, error) {
	var resp deploymentResponse
	if err := c.apiRequest("GET", deploymentPath(deploymentID, ""), nil, &resp); err != nil {
		return nil, err
	}

	d := &Deployment{
		ID:           deploymentID,
		Name:         resp.Info.Name,
		Description:  resp.Info.Description,
		Visible:      resp.Info.TagVisible,
		DesktopTypes: len(resp.Info.Desktops),
	}
	if len(resp.Info.Desktops) > 0 {
		d.TemplateID = resp.Info.Desktops[0].Template
		d.DesktopName = resp.Info.Desktops[0].Name
	}
	for _, u := range resp.Users {
		for _, desk := range u.Desktops {
			d.Desktops = append(d.Desktops, DeploymentDesktop{UserID: u.ID, DesktopID: desk.DesktopID, Status: desk.Status})
		}
	}
	return d, nil
}

// GetDeploymentAllowed devuelve los grupos y usuarios permitidos (false o
// lista de ids). Isard incluye siempre al propietario en users.
func (c *Client) GetDeploymentAllowed(deploymentID string) (groups, users interface{}, err error) {
	var resp struct {
		Selected struct {
			Groups interface{} `json:"groups"`
			Users  interface{} `json:"users"`
		} `json:"selected"`
	}
	if err := c.apiRequest("GET", deploymentPath(deploymentID, "/get-allowed"), nil, &resp); err != nil {
		return nil, nil, err
	}
	return resp.Selected.Groups, resp.Selected.Users, nil
}

// withStoppedDeployment ejecuta op y, si Isard la rechaza con 428 porque hay
// desktops arrancados, los detiene, espera y la reintenta una vez. Los
// desktops quedan parados; el llamante decide si volver a arrancarlos.
func (c *Client) withStoppedDeployment(deploymentID string, op func() error) error {
	err := op()
	if !IsStatus(err, 428) {
		return err
	}
	if stopErr := c.StopDeployment(deploymentID, true); stopErr != nil {
		return fmt.Errorf("%w (no se pudieron detener los desktops: %v)", err, stopErr)
	}
	if waitErr := c.WaitForDeploymentStopped(deploymentID, 120); waitErr != nil {
		return fmt.Errorf("los desktops no se detuvieron a tiempo: %w", waitErr)
	}
	return op()
}

// EditDeployment modifica un deployment de un único tipo de desktop. payload
// solo debe llevar los campos que cambian: name, description, visible,
// user_permissions y los campos "planos" desktop_name, hardware y
// guest_properties, que Isard aplica a todos los desktops. Si hay desktops
// arrancados se detienen antes.
func (c *Client) EditDeployment(deploymentID string, payload map[string]interface{}) error {
	err := c.withStoppedDeployment(deploymentID, func() error {
		return c.apiRequest("PUT", deploymentPath(deploymentID, "/edit"), payload, nil)
	})
	if err != nil {
		return fmt.Errorf("error editando deployment: %w", err)
	}
	return nil
}

// EditDeploymentUsers cambia los grupos y usuarios del deployment. Isard borra
// los desktops de quien deja de tener acceso y crea los de los nuevos.
func (c *Client) EditDeploymentUsers(deploymentID string, groups, users interface{}) error {
	payload := map[string]interface{}{"allowed": map[string]interface{}{"groups": groups, "users": users}}
	err := c.withStoppedDeployment(deploymentID, func() error {
		return c.apiRequest("PUT", deploymentPath(deploymentID, "/edit-users"), payload, nil)
	})
	if err != nil {
		return fmt.Errorf("error cambiando los usuarios del deployment: %w", err)
	}
	return nil
}

// DeleteDeployment elimina un deployment y sus desktops (no falla si ya no
// existe). Si Isard lo rechaza porque hay desktops arrancados, los detiene antes.
func (c *Client) DeleteDeployment(deploymentID string, permanent bool) error {
	path := deploymentPath(deploymentID, fmt.Sprintf("?permanent=%t", permanent))
	err := c.withStoppedDeployment(deploymentID, func() error {
		return c.apiRequest("DELETE", path, nil, nil)
	})
	if err != nil && !IsNotFound(err) {
		return fmt.Errorf("error eliminando deployment: %w", err)
	}
	return nil
}

// StartDeployment inicia todos los desktops de un deployment
func (c *Client) StartDeployment(deploymentID string) error {
	if err := c.apiRequest("PUT", deploymentPath(deploymentID, "/start"), nil, nil); err != nil {
		return fmt.Errorf("error iniciando deployment: %w", err)
	}
	return nil
}

// StopDeployment detiene todos los desktops de un deployment. Con force, los
// desktops arrancados pasan directamente a Stopping (parada forzada).
func (c *Client) StopDeployment(deploymentID string, force bool) error {
	payload := map[string]interface{}{"force": force}
	if err := c.apiRequest("PUT", deploymentPath(deploymentID, "/stop"), payload, nil); err != nil {
		return fmt.Errorf("error deteniendo deployment: %w", err)
	}
	return nil
}

// WaitForDeploymentStopped espera a que todos los desktops del deployment estén
// en Stopped o Failed: Isard rechaza con 428 la edición o el borrado mientras
// alguno esté arrancado o parándose.
func (c *Client) WaitForDeploymentStopped(deploymentID string, maxWaitSeconds int) error {
	deadline := time.Now().Add(time.Duration(maxWaitSeconds) * time.Second)
	for {
		d, err := c.GetDeployment(deploymentID)
		if err != nil {
			if IsNotFound(err) {
				return nil
			}
			return fmt.Errorf("error obteniendo información del deployment: %w", err)
		}

		var pending []string
		for _, desk := range d.Desktops {
			if !IsDesktopStopped(desk.Status) {
				pending = append(pending, desk.Status)
			}
		}
		if len(pending) == 0 {
			return nil
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("timeout esperando a que se detengan las VMs del deployment después de %d segundos (estados: %v)", maxWaitSeconds, pending)
		}
		time.Sleep(2 * time.Second)
	}
}
