package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tknika/terraform-provider-isardvdi/internal/client"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                   = &deploymentResource{}
	_ resource.ResourceWithConfigure      = &deploymentResource{}
	_ resource.ResourceWithValidateConfig = &deploymentResource{}
)

// NewDeploymentResource is a helper function to simplify the provider implementation.
func NewDeploymentResource() resource.Resource {
	return &deploymentResource{}
}

// deploymentResource is the resource implementation.
type deploymentResource struct {
	client *client.Client
}

// deploymentResourceModel maps the resource schema data.
type deploymentResourceModel struct {
	ID                 types.String  `tfsdk:"id"`
	Name               types.String  `tfsdk:"name"`
	Description        types.String  `tfsdk:"description"`
	TemplateID         types.String  `tfsdk:"template_id"`
	DesktopName        types.String  `tfsdk:"desktop_name"`
	Visible            types.Bool    `tfsdk:"visible"`
	Allowed            types.Object  `tfsdk:"allowed"`
	VCPUs              types.Int64   `tfsdk:"vcpus"`
	Memory             types.Float64 `tfsdk:"memory"`
	NetworkInterfaces  types.List    `tfsdk:"network_interfaces"`
	ISOs               types.List    `tfsdk:"isos"`
	Floppies           types.List    `tfsdk:"floppies"`
	UserPermissions    types.List    `tfsdk:"user_permissions"`
	Viewers            types.Set     `tfsdk:"viewers"`
	ForceStopOnDestroy types.Bool    `tfsdk:"force_stop_on_destroy"`
	WaitForIP          types.Bool    `tfsdk:"wait_for_ip"`
	IPWaitTimeout      types.Int64   `tfsdk:"ip_wait_timeout_seconds"`
	Desktops           types.List    `tfsdk:"desktops"`
}

// desktopObjectType es el tipo de objeto usado en la lista computed "desktops".
var desktopObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"id":        types.StringType,
		"name":      types.StringType,
		"ip":        types.StringType,
		"user":      types.StringType,
		"user_name": types.StringType,
	},
}

// emptyDesktopsList devuelve una lista vacía (nunca null) del tipo de objeto desktop.
func emptyDesktopsList() types.List {
	return types.ListValueMust(desktopObjectType, []attr.Value{})
}

// desktopsToTerraformList convierte los desktops del deployment en la lista computed.
func desktopsToTerraformList(desktops []client.DeploymentDesktop) types.List {
	values := make([]attr.Value, len(desktops))
	for i, d := range desktops {
		values[i] = types.ObjectValueMust(desktopObjectType.AttrTypes, map[string]attr.Value{
			"id":        types.StringValue(d.DesktopID),
			"name":      types.StringValue(d.Name),
			"ip":        types.StringValue(d.IP),
			"user":      types.StringValue(d.UserID),
			"user_name": types.StringValue(d.UserName),
		})
	}
	return types.ListValueMust(desktopObjectType, values)
}

// startAndWaitForIPs arranca el deployment y espera a que sus desktops tengan IP.
// Nunca añade errores, solo warnings: el deployment ya existe en Isard y un
// error dejaría el apply a medias con el deployment marcado para recrear.
func (r *deploymentResource) startAndWaitForIPs(deploymentID string, timeoutSeconds int64, diags *diag.Diagnostics) types.List {
	desktops, pendientes, err := r.client.StartDeploymentAndWaitForIPs(deploymentID, int(timeoutSeconds))
	if err != nil {
		diags.AddWarning(
			"No se pudo obtener la IP de los desktops del deployment",
			fmt.Sprintf("El deployment (ID: %s) se ha creado/actualizado, pero falló la espera de IPs: %s. "+
				"La lista desktops se rellenará en el próximo refresh si los desktops están arrancados.", deploymentID, err.Error()),
		)
		return emptyDesktopsList()
	}

	if len(pendientes) > 0 {
		diags.AddWarning(
			"Algunos desktops no reportaron IP a tiempo",
			fmt.Sprintf("Los siguientes desktops del deployment (ID: %s) no tenían IP asignada tras %d segundos: %s",
				deploymentID, timeoutSeconds, strings.Join(pendientes, ", ")),
		)
	}

	return desktopsToTerraformList(desktops)
}

var deploymentAllowedAttrTypes = map[string]attr.Type{
	"roles":      types.ListType{ElemType: types.StringType},
	"categories": types.ListType{ElemType: types.StringType},
	"groups":     types.ListType{ElemType: types.StringType},
	"users":      types.ListType{ElemType: types.StringType},
}

// Metadata returns the resource type name.
func (r *deploymentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_deployment"
}

// Schema defines the schema for the resource.
func (r *deploymentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Gestiona un deployment en Isard VDI. Los deployments permiten crear múltiples desktops a partir de una plantilla para diferentes usuarios.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Identificador único del deployment",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Nombre del deployment (mínimo 4 caracteres, máximo 50)",
			},
			"description": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Descripción del deployment (máximo 255 caracteres)",
			},
			"template_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "ID de la plantilla a utilizar para crear los desktops del deployment",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"desktop_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Nombre base para los desktops creados en el deployment",
			},
			"visible": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Si los desktops del deployment son visibles para los usuarios (por defecto: false)",
			},
			"allowed": schema.SingleNestedAttribute{
				Required:            true,
				MarkdownDescription: "Usuarios y grupos para los que se crea un desktop del deployment. Debe haber al menos un grupo o un usuario",
				Attributes: map[string]schema.Attribute{
					"roles": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Obsoleto: la API v4 no permite dar acceso a un deployment por rol. Solo se acepta vacío o sin definir.",
						DeprecationMessage:  "La API v4 de Isard no admite roles en los deployments; usa groups o users.",
						Validators: []validator.List{
							listvalidator.SizeAtMost(0),
						},
					},
					"categories": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Obsoleto: la API v4 no permite dar acceso a un deployment por categoría. Solo se acepta vacío o sin definir.",
						DeprecationMessage:  "La API v4 de Isard no admite categorías en los deployments; usa groups o users.",
						Validators: []validator.List{
							listvalidator.SizeAtMost(0),
						},
					},
					"groups": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de grupos permitidos. Vacía o sin definir: ningún grupo",
					},
					"users": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de usuarios permitidos. Vacía o sin definir: ningún usuario. El propietario del deployment siempre tiene su desktop, aunque no aparezca aquí",
					},
				},
			},
			"vcpus": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(2),
				MarkdownDescription: "Número de CPUs virtuales para los desktops (por defecto: 2)",
			},
			"memory": schema.Float64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             float64default.StaticFloat64(2.0),
				MarkdownDescription: "Memoria RAM en GB para los desktops (por defecto: 2.0 GB)",
			},
			"network_interfaces": schema.ListAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default: listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{
					types.StringValue("default"),
					types.StringValue("wireguard"),
				})),
				MarkdownDescription: "Lista de IDs de interfaces de red a utilizar (por defecto: ['default', 'wireguard'])",
			},
			"isos": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de IDs de medios ISO a adjuntar a los desktops del deployment",
			},
			"floppies": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de IDs de medios floppy a adjuntar a los desktops del deployment",
			},
			"user_permissions": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Permisos de los usuarios sobre sus desktops del deployment. La API v4 solo admite `recreate`",
			},
			"viewers": schema.SetAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Conjunto de viewers habilitados (ej: ['browser_vnc', 'file_spice', 'file_rdpgw', 'browser_rdp']). Si no se especifica, se usan los del template. El orden no importa.",
			},
			"force_stop_on_destroy": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Si es true, detiene todas las máquinas virtuales del deployment antes de eliminarlo (por defecto: false)",
			},
			"wait_for_ip": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Si es true, arranca los desktops del deployment tras crearlo/actualizarlo y espera a que reporten IP (wireguard) antes de terminar el apply. Las VMs quedan encendidas (por defecto: false). Requiere la interfaz `wireguard` en network_interfaces (incluida por defecto)",
			},
			"ip_wait_timeout_seconds": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(300),
				MarkdownDescription: "Tiempo máximo en segundos a esperar a que los desktops reporten IP cuando wait_for_ip es true (por defecto: 300)",
			},
			"desktops": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Lista de desktops del deployment con su IP (se rellena cuando wait_for_ip es true, o al refrescar si hay desktops arrancados con IP)",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Identificador del desktop",
						},
						"name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Nombre del desktop",
						},
						"ip": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "IP (wireguard) del desktop. Vacía si el desktop no está arrancado o aún no la ha reportado",
						},
						"user": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "ID del usuario propietario del desktop",
						},
						"user_name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Nombre de usuario (username) del propietario del desktop",
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
// wireguardInterfaceID es la interfaz de Isard de la red de wireguard de los
// invitados (VLAN 4095). Es la única por la que Isard conoce la IP de un
// desktop: el DHCP de isard-vpn la asigna y la notifica por la MAC.
const wireguardInterfaceID = "wireguard"

// ValidateConfig comprueba que wait_for_ip solo se use con la interfaz de
// wireguard: sin ella Isard nunca conoce la IP y el apply esperaría hasta
// agotar ip_wait_timeout_seconds.
func (r *deploymentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var waitForIP types.Bool
	var interfaces types.List
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("wait_for_ip"), &waitForIP)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("network_interfaces"), &interfaces)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Sin network_interfaces se usa el valor por defecto, que incluye
	// wireguard. Con valores desconocidos (calculados en el apply) no se
	// puede comprobar todavía.
	if !waitForIP.ValueBool() || interfaces.IsNull() || interfaces.IsUnknown() {
		return
	}
	var ids []types.String
	resp.Diagnostics.Append(interfaces.ElementsAs(ctx, &ids, false)...)
	current := make([]string, 0, len(ids))
	for _, id := range ids {
		if id.IsUnknown() || id.ValueString() == wireguardInterfaceID {
			return
		}
		current = append(current, id.ValueString())
	}

	resp.Diagnostics.AddAttributeError(
		path.Root("network_interfaces"),
		"wait_for_ip requiere la interfaz wireguard",
		wireguardRequiredDetail(current),
	)
}

// wireguardRequiredDetail explica por qué hace falta la interfaz wireguard y
// muestra la línea de configuración corregida.
func wireguardRequiredDetail(current []string) string {
	return fmt.Sprintf(
		"Con wait_for_ip = true, Isard solo puede conocer la IP de los desktops a través de la red de wireguard, "+
			"y network_interfaces no la incluye.\n\n"+
			"Añádela:\n\n  network_interfaces = %s\n\n"+
			"o quita wait_for_ip si no necesitas la IP.",
		hclStringList(append(current, wireguardInterfaceID)),
	)
}

// hclStringList formatea una lista de strings como en HCL: ["a", "b"].
func hclStringList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func (r *deploymentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*client.Client)

	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)

		return
	}

	r.client = client
}

// Create creates a new resource.
func (r *deploymentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan deploymentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	groups, users := deploymentAllowedToAPI(ctx, plan.Allowed, &resp.Diagnostics)
	spec := client.DeploymentSpec{
		Name:            plan.Name.ValueString(),
		Description:     plan.Description.ValueString(),
		TemplateID:      plan.TemplateID.ValueString(),
		DesktopName:     plan.DesktopName.ValueString(),
		Visible:         plan.Visible.ValueBool(),
		Groups:          groups,
		Users:           users,
		UserPermissions: stringList(ctx, plan.UserPermissions, &resp.Diagnostics),
		Desktop: client.DesktopSpec{
			Interfaces: stringList(ctx, plan.NetworkInterfaces, &resp.Diagnostics),
			ISOs:       stringList(ctx, plan.ISOs, &resp.Diagnostics),
			Floppies:   stringList(ctx, plan.Floppies, &resp.Diagnostics),
			Viewers:    stringSet(ctx, plan.Viewers, &resp.Diagnostics),
		},
	}
	if !plan.VCPUs.IsNull() && !plan.VCPUs.IsUnknown() {
		v := plan.VCPUs.ValueInt64()
		spec.Desktop.VCPUs = &v
	}
	if !plan.Memory.IsNull() && !plan.Memory.IsUnknown() {
		m := plan.Memory.ValueFloat64()
		spec.Desktop.Memory = &m
	}
	if resp.Diagnostics.HasError() {
		return
	}

	deploymentID, err := r.client.CreateDeployment(spec)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creando el deployment",
			fmt.Sprintf("No se pudo crear el deployment: %s", err.Error()),
		)
		return
	}
	plan.ID = types.StringValue(deploymentID)

	// Guardar el id ya, para que si falla la lectura el deployment no quede
	// huérfano fuera del estado de Terraform.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), plan.ID)...)

	plan.Desktops = emptyDesktopsList()
	if found := r.readInto(ctx, &plan, &resp.Diagnostics); !found && !resp.Diagnostics.HasError() {
		resp.Diagnostics.AddError("Error leyendo el deployment creado", fmt.Sprintf("El deployment %s no aparece tras crearlo", deploymentID))
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Si wait_for_ip es true, arrancar el deployment y esperar a que los
	// desktops reporten IP. Se guarda antes el estado para que el deployment
	// no quede fuera de Terraform si la espera se interrumpe.
	if plan.WaitForIP.ValueBool() {
		resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
		plan.Desktops = r.startAndWaitForIPs(deploymentID, plan.IPWaitTimeout.ValueInt64(), &resp.Diagnostics)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *deploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state deploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	found := r.readInto(ctx, &state, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if !found {
		resp.State.RemoveResource(ctx)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// readInto actualiza m con lo que hay en Isard. Devuelve false si el
// deployment ya no existe.
func (r *deploymentResource) readInto(ctx context.Context, m *deploymentResourceModel, diags *diag.Diagnostics) bool {
	id := m.ID.ValueString()
	deployment, err := r.client.GetDeployment(id)
	if err != nil {
		if client.IsNotFound(err) {
			return false
		}
		diags.AddError("Error leyendo el deployment", fmt.Sprintf("No se pudo leer el deployment (ID: %s): %s", id, err.Error()))
		return true
	}

	m.Name = types.StringValue(deployment.Name)
	m.Description = types.StringValue(deployment.Description)
	m.Visible = types.BoolValue(deployment.Visible)
	if deployment.DesktopName != "" {
		m.DesktopName = types.StringValue(deployment.DesktopName)
	}
	if deployment.TemplateID != "" {
		m.TemplateID = types.StringValue(deployment.TemplateID)
	}
	if deployment.DesktopTypes > 1 {
		diags.AddWarning(
			"Deployment con varios tipos de desktop",
			fmt.Sprintf("El deployment %s tiene %d tipos de desktop; el provider solo gestiona el primero.", id, deployment.DesktopTypes),
		)
	}

	groups, users, err := r.client.GetDeploymentAllowed(id)
	if err != nil {
		diags.AddError("Error leyendo el deployment", fmt.Sprintf("No se pudieron leer los usuarios del deployment (ID: %s): %s", id, err.Error()))
		return true
	}
	owner := ""
	if claims, err := r.client.Claims(); err == nil {
		owner = claims.UserID
	}
	m.Allowed = deploymentAllowedFromAPI(ctx, m.Allowed, groups, users, owner, diags)

	// desktops: se actualiza si algún desktop arrancado tiene IP. Si el
	// deployment está parado se mantiene lo que hubiera en el estado, para no
	// crear diferencias en cada plan.
	if m.Desktops.IsNull() || m.Desktops.IsUnknown() {
		m.Desktops = emptyDesktopsList()
	}
	if len(deployment.Desktops) > 0 {
		if err := r.client.DeploymentDesktopIPs(id, deployment.Desktops); err != nil {
			diags.AddWarning("No se pudieron leer las IPs de los desktops", err.Error())
		} else {
			for _, d := range deployment.Desktops {
				if d.IP != "" {
					m.Desktops = desktopsToTerraformList(deployment.Desktops)
					break
				}
			}
		}
	}

	// El hardware se lee de un desktop del deployment (todos comparten la
	// misma configuración): es el valor real, también si alguien lo ha
	// cambiado desde Isard.
	if len(deployment.Desktops) > 0 {
		desktop, err := r.client.GetDesktop(deployment.Desktops[0].DesktopID)
		if err != nil && !client.IsNotFound(err) {
			diags.AddError("Error leyendo el deployment", fmt.Sprintf("No se pudo leer el hardware de los desktops del deployment (ID: %s): %s", id, err.Error()))
			return true
		}
		if err == nil {
			m.VCPUs = types.Int64Value(desktop.VCPUs)
			m.Memory = types.Float64Value(desktop.Memory)
			m.NetworkInterfaces = listFromAPI(ctx, m.NetworkInterfaces, desktop.Interfaces, diags)
			m.ISOs = listFromAPI(ctx, m.ISOs, desktop.ISOs, diags)
			m.Floppies = listFromAPI(ctx, m.Floppies, desktop.Floppies, diags)
			m.Viewers = setFromAPI(ctx, m.Viewers, desktop.Viewers, diags)
		}
	}
	return true
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *deploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state deploymentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()

	// Edición parcial: solo lo que cambia. Una lista que pasa a null no se
	// envía y Isard mantiene la configuración actual.
	payload := map[string]interface{}{}
	if !plan.Name.Equal(state.Name) {
		payload["name"] = plan.Name.ValueString()
	}
	if !plan.Description.IsUnknown() && !plan.Description.Equal(state.Description) {
		payload["description"] = plan.Description.ValueString()
	}
	if !plan.Visible.Equal(state.Visible) {
		payload["visible"] = plan.Visible.ValueBool()
	}
	if !plan.DesktopName.Equal(state.DesktopName) {
		payload["desktop_name"] = plan.DesktopName.ValueString()
	}
	if !plan.UserPermissions.Equal(state.UserPermissions) {
		perms := stringList(ctx, plan.UserPermissions, &resp.Diagnostics)
		if perms == nil {
			perms = []string{}
		}
		payload["user_permissions"] = perms
	}

	var desktop client.DesktopSpec
	if !plan.VCPUs.IsUnknown() && !plan.VCPUs.Equal(state.VCPUs) {
		v := plan.VCPUs.ValueInt64()
		desktop.VCPUs = &v
	}
	if !plan.Memory.IsUnknown() && !plan.Memory.Equal(state.Memory) {
		v := plan.Memory.ValueFloat64()
		desktop.Memory = &v
	}
	if !plan.NetworkInterfaces.IsNull() && !plan.NetworkInterfaces.Equal(state.NetworkInterfaces) {
		desktop.Interfaces = stringList(ctx, plan.NetworkInterfaces, &resp.Diagnostics)
	}
	if !plan.ISOs.IsNull() && !plan.ISOs.Equal(state.ISOs) {
		desktop.ISOs = stringList(ctx, plan.ISOs, &resp.Diagnostics)
	}
	if !plan.Floppies.IsNull() && !plan.Floppies.Equal(state.Floppies) {
		desktop.Floppies = stringList(ctx, plan.Floppies, &resp.Diagnostics)
	}
	if !plan.Viewers.IsNull() && !plan.Viewers.Equal(state.Viewers) {
		desktop.Viewers = stringSet(ctx, plan.Viewers, &resp.Diagnostics)
	}
	desktopPayload := desktop.Payload()
	for _, k := range []string{"hardware", "guest_properties"} {
		if v, ok := desktopPayload[k]; ok {
			payload[k] = v
		}
	}

	groups, users := deploymentAllowedToAPI(ctx, plan.Allowed, &resp.Diagnostics)
	allowedChanged := !plan.Allowed.Equal(state.Allowed)
	if resp.Diagnostics.HasError() {
		return
	}

	if len(payload) > 0 {
		if err := r.client.EditDeployment(id, payload); err != nil {
			resp.Diagnostics.AddError(
				"Error actualizando el deployment",
				fmt.Sprintf("No se pudo actualizar el deployment (ID: %s): %s", id, err.Error()),
			)
			return
		}
	}
	if allowedChanged {
		if err := r.client.EditDeploymentUsers(id, groups, users); err != nil {
			resp.Diagnostics.AddError(
				"Error actualizando el deployment",
				fmt.Sprintf("No se pudieron cambiar los usuarios del deployment (ID: %s): %s", id, err.Error()),
			)
			return
		}
	}

	plan.ID = state.ID
	plan.Desktops = state.Desktops
	if found := r.readInto(ctx, &plan, &resp.Diagnostics); !found && !resp.Diagnostics.HasError() {
		resp.Diagnostics.AddError("Error leyendo el deployment", fmt.Sprintf("El deployment %s ya no existe", id))
	}
	if resp.Diagnostics.HasError() {
		return
	}

	// Si wait_for_ip es true, (re)arrancar el deployment y esperar a que los
	// desktops reporten IP (una edición con VMs arrancadas las deja paradas).
	// Si es false, se mantiene lo que hubiera en el estado.
	if plan.WaitForIP.ValueBool() {
		plan.Desktops = r.startAndWaitForIPs(id, plan.IPWaitTimeout.ValueInt64(), &resp.Diagnostics)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *deploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state deploymentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id := state.ID.ValueString()

	if state.ForceStopOnDestroy.ValueBool() {
		if err := r.client.StopDeployment(id, true); err != nil {
			resp.Diagnostics.AddWarning(
				"Advertencia al detener desktops del deployment",
				fmt.Sprintf("No se pudieron detener los desktops del deployment (ID: %s): %s. Se procederá con la eliminación.", id, err.Error()),
			)
		} else if err := r.client.WaitForDeploymentStopped(id, 120); err != nil {
			resp.Diagnostics.AddWarning(
				"Advertencia al esperar el stop de desktops",
				fmt.Sprintf("Las VMs del deployment (ID: %s) no se detuvieron a tiempo: %s. Se procederá con la eliminación.", id, err.Error()),
			)
		}
	}

	// Si Isard lo rechaza por tener desktops arrancados, el cliente los
	// detiene y reintenta.
	if err := r.client.DeleteDeployment(id, true); err != nil {
		resp.Diagnostics.AddError(
			"Error eliminando el deployment",
			fmt.Sprintf("No se pudo eliminar el deployment (ID: %s): %s", id, err.Error()),
		)
	}
}

// deploymentAllowedToAPI convierte allowed a los grupos y usuarios de Isard:
// lista vacía o sin definir = false (ninguno). La API v4 no admite roles ni
// categorías en deployments: si tienen valores se devuelve un error.
func deploymentAllowedToAPI(ctx context.Context, obj types.Object, diags *diag.Diagnostics) (groups, users interface{}) {
	groups, users = false, false
	if obj.IsNull() || obj.IsUnknown() {
		return
	}
	attrs := obj.Attributes()
	for _, k := range []string{"roles", "categories"} {
		if vals := stringList(ctx, listAttr(attrs, k), diags); len(vals) > 0 {
			diags.AddAttributeError(
				path.Root("allowed").AtName(k),
				"Atributo no soportado por la API v4",
				fmt.Sprintf("La API v4 de Isard no permite dar acceso a un deployment por %s. Usa groups o users.", k),
			)
		}
	}
	if vals := stringList(ctx, listAttr(attrs, "groups"), diags); len(vals) > 0 {
		groups = vals
	}
	if vals := stringList(ctx, listAttr(attrs, "users"), diags); len(vals) > 0 {
		users = vals
	}
	return
}

func listAttr(attrs map[string]attr.Value, key string) types.List {
	if l, ok := attrs[key].(types.List); ok {
		return l
	}
	return types.ListNull(types.StringType)
}

// deploymentAllowedFromAPI construye allowed a partir de Isard. false se
// representa como [] o null según lo que hubiera en el estado, para no crear
// diferencias espurias. Isard añade siempre al propietario a users: se
// descarta salvo que ya estuviera en el estado. roles y categories no existen
// en la v4 y se conservan del estado.
func deploymentAllowedFromAPI(ctx context.Context, current types.Object, groups, users interface{}, owner string, diags *diag.Diagnostics) types.Object {
	var prev map[string]attr.Value
	if !current.IsNull() && !current.IsUnknown() {
		prev = current.Attributes()
	}

	toList := func(key string, api interface{}) attr.Value {
		prevList := listAttr(prev, key)
		var vals []string
		if items, ok := api.([]interface{}); ok {
			for _, it := range items {
				if s, ok := it.(string); ok {
					vals = append(vals, s)
				}
			}
		}
		if key == "users" && owner != "" && !listContains(prevList, owner) {
			vals = removeString(vals, owner)
		}
		if len(vals) == 0 {
			if !prevList.IsNull() && len(prevList.Elements()) == 0 {
				return prevList
			}
			return types.ListNull(types.StringType)
		}
		l, d := types.ListValueFrom(ctx, types.StringType, vals)
		diags.Append(d...)
		return l
	}

	attrs := map[string]attr.Value{
		"roles":      listAttr(prev, "roles"),
		"categories": listAttr(prev, "categories"),
		"groups":     toList("groups", groups),
		"users":      toList("users", users),
	}
	obj, d := types.ObjectValue(deploymentAllowedAttrTypes, attrs)
	diags.Append(d...)
	return obj
}

// listContains indica si una lista de strings de Terraform contiene value.
func listContains(list types.List, value string) bool {
	if list.IsNull() || list.IsUnknown() {
		return false
	}
	for _, e := range list.Elements() {
		if sv, ok := e.(types.String); ok && sv.ValueString() == value {
			return true
		}
	}
	return false
}

// removeString devuelve values sin las apariciones de value.
func removeString(values []string, value string) []string {
	out := values[:0]
	for _, v := range values {
		if v != value {
			out = append(out, v)
		}
	}
	return out
}
