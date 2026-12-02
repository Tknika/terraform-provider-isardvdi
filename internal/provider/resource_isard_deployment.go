package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/float64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tknika/terraform-provider-isardvdi/internal/client"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource              = &deploymentResource{}
	_ resource.ResourceWithConfigure = &deploymentResource{}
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
	ID                 types.String `tfsdk:"id"`
	Name               types.String `tfsdk:"name"`
	Description        types.String `tfsdk:"description"`
	TemplateID         types.String `tfsdk:"template_id"`
	DesktopName        types.String `tfsdk:"desktop_name"`
	Visible            types.Bool   `tfsdk:"visible"`
	Allowed            types.Object `tfsdk:"allowed"`
	VCPUs              types.Int64  `tfsdk:"vcpus"`
	Memory             types.Float64 `tfsdk:"memory"`
	NetworkInterfaces  types.List   `tfsdk:"network_interfaces"`
	ISOs               types.List   `tfsdk:"isos"`
	Floppies           types.List   `tfsdk:"floppies"`
	UserPermissions    types.List   `tfsdk:"user_permissions"`
	Viewers            types.List   `tfsdk:"viewers"`
	ForceStopOnDestroy types.Bool   `tfsdk:"force_stop_on_destroy"`
	WaitForIP          types.Bool   `tfsdk:"wait_for_ip"`
	IPWaitTimeoutSeconds types.Int64 `tfsdk:"ip_wait_timeout_seconds"`
	Desktops           types.List   `tfsdk:"desktops"`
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

// desktopsToTerraformList convierte los desktops devueltos por la API en una types.List computed.
func desktopsToTerraformList(desktops []client.DeploymentDesktop) types.List {
	values := make([]attr.Value, len(desktops))
	for i, d := range desktops {
		values[i] = types.ObjectValueMust(desktopObjectType.AttrTypes, map[string]attr.Value{
			"id":        types.StringValue(d.ID),
			"name":      types.StringValue(d.Name),
			"ip":        types.StringValue(d.IP),
			"user":      types.StringValue(d.User),
			"user_name": types.StringValue(d.UserName),
		})
	}
	return types.ListValueMust(desktopObjectType, values)
}

// startAndWaitForIPs arranca el deployment y espera a que sus desktops tengan IP.
// Nunca añade errores, solo warnings: el deployment ya existe en Isard, y si la
// operación fallara con error Terraform no guardaría su ID en el estado
// (Create) y el deployment quedaría huérfano.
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

// completeUpdatePayload completa updateData con los campos que la API de
// edición exige y que el plan no gestiona, tomándolos de /deployment/info/{id}.
func (r *deploymentResource) completeUpdatePayload(deploymentID string, updateData map[string]interface{}, userPermissions []string) error {
	info, err := r.client.GetDeploymentInfo(deploymentID)
	if err != nil {
		return err
	}

	// hardware: el actual (interfaces como lista de IDs) + cambios del plan
	hardware := map[string]interface{}{}
	if current, ok := info["hardware"].(map[string]interface{}); ok {
		for k, v := range current {
			hardware[k] = v
		}
		if ifaces, ok := current["interfaces"].([]interface{}); ok {
			ids := make([]string, 0, len(ifaces))
			for _, iface := range ifaces {
				switch v := iface.(type) {
				case map[string]interface{}:
					if id, ok := v["id"].(string); ok {
						ids = append(ids, id)
					}
				case string:
					ids = append(ids, v)
				}
			}
			hardware["interfaces"] = ids
		}
	}
	if planned, ok := updateData["hardware"].(map[string]interface{}); ok {
		for k, v := range planned {
			hardware[k] = v
		}
	}
	if reservables, ok := info["reservables"].(map[string]interface{}); ok {
		hardware["reservables"] = reservables
	} else {
		hardware["reservables"] = map[string]interface{}{"vgpus": nil}
	}
	updateData["hardware"] = hardware

	// guest_properties: las actuales, sustituyendo los viewers si el plan los define
	guestProps := map[string]interface{}{}
	if current, ok := info["guest_properties"].(map[string]interface{}); ok {
		for k, v := range current {
			guestProps[k] = v
		}
	}
	if planned, ok := updateData["guest_properties"].(map[string]interface{}); ok {
		for k, v := range planned {
			guestProps[k] = v
		}
	}
	updateData["guest_properties"] = guestProps

	if image, ok := info["image"]; ok && image != nil {
		updateData["image"] = image
	}

	if userPermissions == nil {
		userPermissions = []string{}
	}
	updateData["user_permissions"] = userPermissions

	return nil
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
				MarkdownDescription: "Configuración de usuarios, grupos y categorías permitidos para acceder a este deployment",
				Attributes: map[string]schema.Attribute{
					"roles": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de roles permitidos",
					},
					"categories": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de categorías permitidas",
					},
					"groups": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de grupos permitidos",
					},
					"users": schema.ListAttribute{
						ElementType:         types.StringType,
						Optional:            true,
						MarkdownDescription: "Lista de IDs de usuarios permitidos",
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
				ElementType:         types.StringType,
				Optional:            true,
				Computed:            true,
				Default:             listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{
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
				MarkdownDescription: "Lista de permisos de usuario para el deployment",
			},
			"viewers": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Lista de viewers habilitados (ej: ['browser_vnc', 'file_spice', 'file_rdpgw', 'browser_rdp']). Si no se especifica, se usan los del template.",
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
				MarkdownDescription: "Si es true, arranca los desktops del deployment tras crearlo/actualizarlo y espera a que reporten IP (wireguard) antes de terminar el apply. Las VMs quedan encendidas (por defecto: false)",
			},
			"ip_wait_timeout_seconds": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(300),
				MarkdownDescription: "Tiempo máximo en segundos a esperar a que los desktops reporten IP cuando wait_for_ip es true (por defecto: 300)",
			},
			"desktops": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Lista de desktops del deployment con su IP (solo se rellena cuando wait_for_ip es true)",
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
							MarkdownDescription: "Nombre del usuario propietario del desktop",
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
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
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Extraer el objeto allowed
	allowedAttrs := plan.Allowed.Attributes()

	// Construir el mapa allowed para la API
	// La API espera false para campos no utilizados, no omitirlos
	allowed := make(map[string]interface{})
	
	if rolesAttr, ok := allowedAttrs["roles"]; ok {
		if roles, ok := rolesAttr.(types.List); ok && !roles.IsNull() {
			var rolesList []string
			diags := roles.ElementsAs(ctx, &rolesList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() {
				if len(rolesList) > 0 {
					allowed["roles"] = rolesList
				} else {
					allowed["roles"] = false
				}
			}
		}
	}
	
	if categoriesAttr, ok := allowedAttrs["categories"]; ok {
		if categories, ok := categoriesAttr.(types.List); ok && !categories.IsNull() {
			var categoriesList []string
			diags := categories.ElementsAs(ctx, &categoriesList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() {
				if len(categoriesList) > 0 {
					allowed["categories"] = categoriesList
				} else {
					allowed["categories"] = false
				}
			}
		}
	}
	
	if groupsAttr, ok := allowedAttrs["groups"]; ok {
		if groups, ok := groupsAttr.(types.List); ok && !groups.IsNull() {
			var groupsList []string
			diags := groups.ElementsAs(ctx, &groupsList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() {
				if len(groupsList) > 0 {
					allowed["groups"] = groupsList
				} else {
					allowed["groups"] = false
				}
			}
		}
	}
	
	if usersAttr, ok := allowedAttrs["users"]; ok {
		if users, ok := usersAttr.(types.List); ok && !users.IsNull() {
			var usersList []string
			diags := users.ElementsAs(ctx, &usersList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() {
				if len(usersList) > 0 {
					allowed["users"] = usersList
				} else {
					allowed["users"] = false
				}
			}
		}
	}

	// Preparar hardware personalizado si se especifica
	var vcpus *int64
	var memory *float64
	var interfaces []string
	var isos []string
	var floppies []string
	var userPermissions []string
	var viewers []string
	
	if !plan.VCPUs.IsNull() && !plan.VCPUs.IsUnknown() {
		v := plan.VCPUs.ValueInt64()
		vcpus = &v
	}
	
	if !plan.Memory.IsNull() && !plan.Memory.IsUnknown() {
		m := plan.Memory.ValueFloat64()
		memory = &m
	}
	
	if !plan.NetworkInterfaces.IsNull() && !plan.NetworkInterfaces.IsUnknown() {
		diags := plan.NetworkInterfaces.ElementsAs(ctx, &interfaces, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	
	if !plan.ISOs.IsNull() && !plan.ISOs.IsUnknown() {
		diags := plan.ISOs.ElementsAs(ctx, &isos, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	
	if !plan.Floppies.IsNull() && !plan.Floppies.IsUnknown() {
		diags := plan.Floppies.ElementsAs(ctx, &floppies, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	
	if !plan.UserPermissions.IsNull() && !plan.UserPermissions.IsUnknown() {
		diags := plan.UserPermissions.ElementsAs(ctx, &userPermissions, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	
	if !plan.Viewers.IsNull() && !plan.Viewers.IsUnknown() {
		diags := plan.Viewers.ElementsAs(ctx, &viewers, false)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	// Construir guest_properties si se especifican viewers
	var guestProperties map[string]interface{}
	if len(viewers) > 0 {
		viewersMap := make(map[string]interface{})
		for _, viewer := range viewers {
			viewersMap[viewer] = map[string]interface{}{"options": nil}
		}
		guestProperties = map[string]interface{}{
			"viewers": viewersMap,
		}
	}

	// Crear el deployment usando la API
	deploymentID, err := r.client.CreateDeployment(
		plan.Name.ValueString(),
		plan.Description.ValueString(),
		plan.TemplateID.ValueString(),
		plan.DesktopName.ValueString(),
		plan.Visible.ValueBool(),
		allowed,
		vcpus,
		memory,
		interfaces,
		guestProperties,
		nil, // image
		userPermissions,
		isos,
		floppies,
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creando el deployment",
			fmt.Sprintf("No se pudo crear el deployment: %s", err.Error()),
		)
		return
	}

	// Actualizar el plan con el ID devuelto por la API
	plan.ID = types.StringValue(deploymentID)

	// Obtener los valores finales del deployment creado
	deployment, err := r.client.GetDeployment(deploymentID)
	if err == nil {
		if deployment.Description != "" {
			plan.Description = types.StringValue(deployment.Description)
		}
		plan.Visible = types.BoolValue(deployment.Visible)
	}
	// description es Optional+Computed: si no se especificó y la API no la
	// devuelve, no puede quedar unknown tras el apply
	if plan.Description.IsUnknown() {
		plan.Description = types.StringValue("")
	}

	// Los valores de hardware (vcpus, memory, network_interfaces) ya están en el plan
	// por los defaults del schema o por los valores especificados por el usuario
	// No necesitamos leerlos de la API en Create ya que los enviamos nosotros

	// Si wait_for_ip es true, arrancar el deployment y esperar a que los desktops reporten IP
	plan.Desktops = emptyDesktopsList()
	if plan.WaitForIP.ValueBool() {
		plan.Desktops = r.startAndWaitForIPs(deploymentID, plan.IPWaitTimeoutSeconds.ValueInt64(), &resp.Diagnostics)
	}

	// Escribir el estado
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *deploymentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state deploymentResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Obtener el deployment de la API
	deployment, err := r.client.GetDeployment(state.ID.ValueString())
	if err != nil {
		// Si el deployment no existe (404), eliminarlo del estado
		if err.Error() == "deployment not found" {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error leyendo el deployment",
			fmt.Sprintf("No se pudo leer el deployment (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	// Actualizar el estado con los valores de la API
	state.Name = types.StringValue(deployment.Name)
	state.Description = types.StringValue(deployment.Description)
	state.DesktopName = types.StringValue(deployment.DesktopName)
	// GET /deployment/{id} devuelve el NOMBRE del template en "template";
	// el ID solo viene en /deployment/info/{id}. Si no se puede obtener,
	// se conserva el valor del estado para no forzar un reemplazo.
	if info, err := r.client.GetDeploymentInfo(state.ID.ValueString()); err == nil {
		if tplID, ok := info["template"].(string); ok && tplID != "" {
			state.TemplateID = types.StringValue(tplID)
		}
	}
	state.Visible = types.BoolValue(deployment.Visible)

	// Actualizar allowed
	if deployment.Allowed != nil {
		allowedBytes, err := json.Marshal(deployment.Allowed)
		if err == nil {
			var allowedMap map[string]interface{}
			if err := json.Unmarshal(allowedBytes, &allowedMap); err == nil {
				// Construir el objeto allowed para terraform
				allowedAttrs := make(map[string]attr.Value)
				
				// La API usa false para "sin restricción": en ese caso se conserva
				// lo que hubiera en el estado ([] o null) para evitar diffs espurios.
				var prevAllowed map[string]attr.Value
				if !state.Allowed.IsNull() && !state.Allowed.IsUnknown() {
					prevAllowed = state.Allowed.Attributes()
				}
				for _, key := range []string{"roles", "categories", "groups", "users"} {
					if items, ok := allowedMap[key].([]interface{}); ok {
						list := make([]attr.Value, len(items))
						for i, item := range items {
							list[i] = types.StringValue(fmt.Sprintf("%v", item))
						}
						allowedAttrs[key] = types.ListValueMust(types.StringType, list)
					} else if prev, ok := prevAllowed[key].(types.List); ok && !prev.IsNull() && len(prev.Elements()) == 0 {
						allowedAttrs[key] = prev
					} else {
						allowedAttrs[key] = types.ListNull(types.StringType)
					}
				}

				allowedType := types.ObjectType{
					AttrTypes: map[string]attr.Type{
						"roles":      types.ListType{ElemType: types.StringType},
						"categories": types.ListType{ElemType: types.StringType},
						"groups":     types.ListType{ElemType: types.StringType},
						"users":      types.ListType{ElemType: types.StringType},
					},
				}
				state.Allowed = types.ObjectValueMust(allowedType.AttrTypes, allowedAttrs)
			}
		}
	}

	// Nota: La API devuelve null para hardware en deployments
	// Los valores de vcpus, memory y network_interfaces se mantienen del state
	// ya que son los que se enviaron en la creación

	// Actualizar desktops (id/name/ip/user/user_name) si al menos uno tiene IP.
	// Si el deployment está parado (ninguna IP), se mantiene lo que ya había en state.
	hasIP := false
	for _, d := range deployment.Desktops {
		if len(d.IP) > 0 {
			hasIP = true
			break
		}
	}
	if hasIP {
		state.Desktops = desktopsToTerraformList(deployment.Desktops)
	} else if state.Desktops.IsNull() || state.Desktops.IsUnknown() {
		state.Desktops = emptyDesktopsList()
	}

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *deploymentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan deploymentResourceModel
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state deploymentResourceModel
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Construir los datos de actualización
	updateData := make(map[string]interface{})
	updateData["name"] = plan.Name.ValueString()
	updateData["description"] = plan.Description.ValueString()
	updateData["desktop_name"] = plan.DesktopName.ValueString()

	// Extraer el objeto allowed
	allowedAttrs := plan.Allowed.Attributes()

	// Construir el mapa allowed para la API
	allowed := make(map[string]interface{})
	
	if rolesAttr, ok := allowedAttrs["roles"]; ok {
		if roles, ok := rolesAttr.(types.List); ok && !roles.IsNull() {
			var rolesList []string
			diags := roles.ElementsAs(ctx, &rolesList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() && len(rolesList) > 0 {
				allowed["roles"] = rolesList
			}
		}
	}
	
	if categoriesAttr, ok := allowedAttrs["categories"]; ok {
		if categories, ok := categoriesAttr.(types.List); ok && !categories.IsNull() {
			var categoriesList []string
			diags := categories.ElementsAs(ctx, &categoriesList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() && len(categoriesList) > 0 {
				allowed["categories"] = categoriesList
			}
		}
	}
	
	if groupsAttr, ok := allowedAttrs["groups"]; ok {
		if groups, ok := groupsAttr.(types.List); ok && !groups.IsNull() {
			var groupsList []string
			diags := groups.ElementsAs(ctx, &groupsList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() && len(groupsList) > 0 {
				allowed["groups"] = groupsList
			}
		}
	}
	
	if usersAttr, ok := allowedAttrs["users"]; ok {
		if users, ok := usersAttr.(types.List); ok && !users.IsNull() {
			var usersList []string
			diags := users.ElementsAs(ctx, &usersList, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() && len(usersList) > 0 {
				allowed["users"] = usersList
			}
		}
	}

	updateData["allowed"] = allowed

	// Actualizar guest_properties si se especifican viewers
	if !plan.Viewers.IsNull() && !plan.Viewers.IsUnknown() {
		var viewers []string
		diags := plan.Viewers.ElementsAs(ctx, &viewers, false)
		resp.Diagnostics.Append(diags...)
		if !resp.Diagnostics.HasError() && len(viewers) > 0 {
			viewersMap := make(map[string]interface{})
			for _, viewer := range viewers {
				viewersMap[viewer] = map[string]interface{}{"options": nil}
			}
			updateData["guest_properties"] = map[string]interface{}{
				"viewers": viewersMap,
			}
		}
	}

	// Actualizar hardware si se especifica
	if !plan.VCPUs.IsNull() || !plan.Memory.IsNull() || !plan.NetworkInterfaces.IsNull() {
		hardware := make(map[string]interface{})
		
		if !plan.VCPUs.IsNull() && !plan.VCPUs.IsUnknown() {
			hardware["vcpus"] = plan.VCPUs.ValueInt64()
		}
		
		if !plan.Memory.IsNull() && !plan.Memory.IsUnknown() {
			hardware["memory"] = plan.Memory.ValueFloat64()
		}
		
		if !plan.NetworkInterfaces.IsNull() && !plan.NetworkInterfaces.IsUnknown() {
			var interfaces []string
			diags := plan.NetworkInterfaces.ElementsAs(ctx, &interfaces, false)
			resp.Diagnostics.Append(diags...)
			if !resp.Diagnostics.HasError() && len(interfaces) > 0 {
				// La API de edición espera una lista de IDs (strings), igual que en la creación
				hardware["interfaces"] = interfaces
			}
		}
		
		updateData["hardware"] = hardware
	}

	// El endpoint de edición de Isard exige el deployment completo
	// (hardware.reservables, guest_properties, image, user_permissions...):
	// partir de la configuración actual y superponer los cambios del plan.
	var userPermissions []string
	if !plan.UserPermissions.IsNull() && !plan.UserPermissions.IsUnknown() {
		resp.Diagnostics.Append(plan.UserPermissions.ElementsAs(ctx, &userPermissions, false)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.completeUpdatePayload(plan.ID.ValueString(), updateData, userPermissions); err != nil {
		resp.Diagnostics.AddError(
			"Error actualizando el deployment",
			fmt.Sprintf("No se pudo leer la configuración actual del deployment (ID: %s): %s", plan.ID.ValueString(), err.Error()),
		)
		return
	}

	// Actualizar el deployment usando la API
	err := r.client.UpdateDeployment(plan.ID.ValueString(), updateData)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error actualizando el deployment",
			fmt.Sprintf("No se pudo actualizar el deployment (ID: %s): %s", plan.ID.ValueString(), err.Error()),
		)
		return
	}

	// Si wait_for_ip es true, (re)arrancar el deployment y esperar a que los desktops reporten IP.
	// Si es false, mantener los desktops que ya había en el state.
	if plan.WaitForIP.ValueBool() {
		plan.Desktops = r.startAndWaitForIPs(plan.ID.ValueString(), plan.IPWaitTimeoutSeconds.ValueInt64(), &resp.Diagnostics)
	} else {
		plan.Desktops = state.Desktops
	}

	// Escribir el estado
	diags = resp.State.Set(ctx, plan)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *deploymentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state deploymentResourceModel
	diags := req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Si force_stop_on_destroy es true, detener todas las VMs del deployment primero
	if !state.ForceStopOnDestroy.IsNull() && state.ForceStopOnDestroy.ValueBool() {
		err := r.client.StopDeployment(state.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddWarning(
				"Advertencia al detener desktops del deployment",
				fmt.Sprintf("No se pudieron detener todos los desktops del deployment (ID: %s): %s. Se procederá con la eliminación.", state.ID.ValueString(), err.Error()),
			)
		} else {
			// Esperar a que las VMs se detengan completamente (máximo 120 segundos)
			err = r.client.WaitForDeploymentStopped(state.ID.ValueString(), 120)
			if err != nil {
				resp.Diagnostics.AddWarning(
					"Advertencia al esperar el stop de desktops",
					fmt.Sprintf("Timeout o error esperando a que se detengan las VMs del deployment (ID: %s): %s. Se procederá con la eliminación.", state.ID.ValueString(), err.Error()),
				)
			}
		}
	}

	// Eliminar el deployment usando la API (permanent=true)
	err := r.client.DeleteDeployment(state.ID.ValueString(), true)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error eliminando el deployment",
			fmt.Sprintf("No se pudo eliminar el deployment (ID: %s): %s", state.ID.ValueString(), err.Error()),
		)
		return
	}

	// El estado se elimina automáticamente si la función termina sin errores
}
