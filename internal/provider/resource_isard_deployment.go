package provider

import (
	"context"
	"fmt"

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

	if found := r.readInto(ctx, &plan, &resp.Diagnostics); !found && !resp.Diagnostics.HasError() {
		resp.Diagnostics.AddError("Error leyendo el deployment creado", fmt.Sprintf("El deployment %s no aparece tras crearlo", deploymentID))
	}
	if resp.Diagnostics.HasError() {
		return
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

	// El hardware se lee de un desktop del deployment (todos comparten la
	// misma configuración). Los endpoints de información del deployment de
	// Isard 4.0.0-alpha1 fallan con 500.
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
	if found := r.readInto(ctx, &plan, &resp.Diagnostics); !found && !resp.Diagnostics.HasError() {
		resp.Diagnostics.AddError("Error leyendo el deployment", fmt.Sprintf("El deployment %s ya no existe", id))
	}
	if resp.Diagnostics.HasError() {
		return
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
