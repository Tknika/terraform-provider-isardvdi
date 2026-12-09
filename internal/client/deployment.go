package client

import (
	"fmt"
	"net/url"
	"strings"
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
	// TotalDesktops es el número de desktops esperado (usuarios x tipos) y
	// ExistingDesktops los que ya existen; difieren mientras Isard los crea.
	TotalDesktops    int
	ExistingDesktops int
	Desktops         []DeploymentDesktop
}

// DeploymentDesktop es un desktop concreto de un usuario del deployment.
type DeploymentDesktop struct {
	UserID    string
	UserName  string
	DesktopID string
	Name      string
	Status    string
	// IP solo se rellena con DeploymentDesktopIPs / StartDeploymentAndWaitForIPs
	IP string
}

type deploymentResponse struct {
	Info struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		TagVisible  bool   `json:"tag_visible"`
		Total       int    `json:"total_desktops"`
		Existing    int    `json:"existing_desktops"`
		Desktops    []struct {
			TagDesktopID string `json:"tag_desktop_id"`
			Name         string `json:"name"`
			Template     string `json:"template"`
		} `json:"desktops"`
	} `json:"info"`
	Users []struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Desktops []struct {
			DesktopID string `json:"desktop_id"`
			Name      string `json:"name"`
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

		TotalDesktops:    resp.Info.Total,
		ExistingDesktops: resp.Info.Existing,
	}
	if len(resp.Info.Desktops) > 0 {
		d.TemplateID = resp.Info.Desktops[0].Template
		d.DesktopName = resp.Info.Desktops[0].Name
	}
	for _, u := range resp.Users {
		for _, desk := range u.Desktops {
			d.Desktops = append(d.Desktops, DeploymentDesktop{
				UserID:    u.ID,
				UserName:  u.Username,
				DesktopID: desk.DesktopID,
				Name:      desk.Name,
				Status:    desk.Status,
			})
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

// DeploymentDesktopIPs rellena la IP de cada desktop. La API v4 no la incluye
// en GET /item/deployment/{id}: hay que pedir el detalle de los desktops de
// cada usuario. Solo se consulta a los usuarios con algún desktop arrancado.
func (c *Client) DeploymentDesktopIPs(deploymentID string, desktops []DeploymentDesktop) error {
	users := map[string]bool{}
	for _, d := range desktops {
		if !IsDesktopStopped(d.Status) {
			users[d.UserID] = true
		}
	}

	ips := map[string]string{}
	for userID := range users {
		var detail []struct {
			ID string  `json:"id"`
			IP *string `json:"ip"`
		}
		path := deploymentPath(deploymentID, "/desktops/user/"+url.PathEscape(userID)+"/detail")
		if err := c.apiRequest("GET", path, nil, &detail); err != nil {
			return fmt.Errorf("error obteniendo las IPs de los desktops: %w", err)
		}
		for _, d := range detail {
			if d.IP != nil {
				ips[d.ID] = *d.IP
			}
		}
	}

	for i := range desktops {
		desktops[i].IP = ips[desktops[i].DesktopID]
	}
	return nil
}

// StartDeploymentAndWaitForIPs arranca los desktops de un deployment y espera
// hasta que todos tengan una IP asignada (típicamente la de wireguard,
// reportada una vez arrancado el guest).
//
// Justo después de crear un deployment Isard todavía está creando sus
// desktops: la lista crece durante unos segundos y algunos aparecen en
// Creating. Si se arranca en ese momento, Isard ignora el start de parte de
// ellos y otros se quedan indefinidamente en WaitingIP. Por eso primero se
// espera a que el deployment esté listo (todos los desktops creados y la lista
// estable), luego se arranca, y el start se reintenta mientras quede algún
// desktop en Stopped.
//
// Si se agota el timeout no devuelve error: devuelve los desktops obtenidos en
// la última consulta junto con los que todavía no tienen IP, para que el
// llamante pueda emitir un warning.
func (c *Client) StartDeploymentAndWaitForIPs(deploymentID string, maxWaitSeconds int) (desktops []DeploymentDesktop, pendientes []string, err error) {
	const (
		pollInterval   = 2 * time.Second
		retryStartGap  = 10 * time.Second
		stablePollsReq = 3 // consultas seguidas con la misma lista y nada creándose
	)

	deadline := time.Now().Add(time.Duration(maxWaitSeconds) * time.Second)
	var lastStart time.Time
	var lastStartErr error

	ready := false
	stablePolls := 0
	lastCount := -1
	expected := 0

	for {
		deployment, err := c.GetDeployment(deploymentID)
		if err != nil {
			return nil, nil, fmt.Errorf("error obteniendo información del deployment: %w", err)
		}
		desktops = deployment.Desktops

		if !ready {
			creating := deployment.ExistingDesktops < deployment.TotalDesktops
			for _, d := range desktops {
				if isCreatingState(d.Status) {
					creating = true
				}
			}
			if len(desktops) > 0 && !creating && len(desktops) == lastCount {
				stablePolls++
			} else {
				stablePolls = 0
			}
			lastCount = len(desktops)
			if stablePolls+1 >= stablePollsReq {
				ready = true
				expected = len(desktops)
			}
		}

		if ready {
			if err := c.DeploymentDesktopIPs(deploymentID, desktops); err != nil {
				return nil, nil, err
			}
		}

		pendientes = nil
		needsStart := false
		for _, d := range desktops {
			if d.IP == "" {
				pendientes = append(pendientes, fmt.Sprintf("%s (%s, %s)", d.Name, d.DesktopID, d.Status))
			}
			if d.Status == "Stopped" {
				needsStart = true
			}
		}

		if ready && len(desktops) >= expected && len(pendientes) == 0 {
			return desktops, nil, nil
		}

		if time.Now().After(deadline) {
			if !ready {
				pendientes = append(pendientes, "el deployment no terminó de crear sus desktops")
			}
			if lastStartErr != nil {
				pendientes = append(pendientes, fmt.Sprintf("último error al arrancar: %s", lastStartErr))
			}
			return desktops, pendientes, nil
		}

		if ready && needsStart && time.Since(lastStart) >= retryStartGap {
			lastStart = time.Now()
			lastStartErr = c.StartDeployment(deploymentID)
		}

		time.Sleep(pollInterval)
	}
}

// isCreatingState indica si un desktop está todavía en fase de creación
// (Creating, CreatingDisk, CreatingDomain, Downloading...).
func isCreatingState(state string) bool {
	return strings.HasPrefix(state, "Creat") || strings.HasPrefix(state, "Download")
}
