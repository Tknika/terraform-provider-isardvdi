---
page_title: "isardvdi_deployment Resource - terraform-provider-isardvdi"
subcategory: ""
description: |-
  Manages a deployment in Isard VDI.
---

# isardvdi_deployment (Resource)

Gestiona un deployment en Isard VDI. Los deployments permiten crear múltiples desktops a partir de una plantilla para diferentes usuarios, grupos o categorías.

## Ejemplo de Uso

```terraform
# Crear un deployment básico
resource "isardvdi_deployment" "example" {
  name         = "Deployment de Prueba"
  description  = "Deployment para el equipo de desarrollo"
  template_id  = "template-uuid-123"
  desktop_name = "Desktop Dev"
  visible      = false

  allowed = {
    groups = ["group-uuid-1", "group-uuid-2"]
  }
}

# Deployment con hardware personalizado
resource "isardvdi_deployment" "custom_hardware" {
  name         = "Deployment Alto Rendimiento"
  description  = "Deployment con recursos mejorados"
  template_id  = "template-uuid-456"
  desktop_name = "Desktop Performance"
  visible      = true
  
  vcpus      = 4
  memory     = 8.0
  network_interfaces = ["interface-uuid-1"]

  allowed = {
    users = ["user-uuid-1", "user-uuid-2"]
  }
}

# Deployment para un grupo completo
resource "isardvdi_deployment" "category_deployment" {
  name         = "Deployment Estudiantes"
  description  = "Desktops para todos los estudiantes"
  template_id  = "template-uuid-789"
  desktop_name = "Desktop Estudiante"
  visible      = true

  allowed = {
    groups = ["group-students-uuid"]
  }

  user_permissions = ["recreate"]
}

# Deployment con múltiples interfaces de red
resource "isardvdi_deployment" "network_deployment" {
  name         = "Deployment Red Avanzada"
  description  = "Deployment con configuración de red compleja"
  template_id  = "template-uuid-abc"
  desktop_name = "Desktop Network"
  
  network_interfaces = [
    "interface-uuid-1",
    "interface-uuid-2",
    "interface-uuid-3"
  ]

  allowed = {
    groups = ["network-team-uuid"]
    users  = ["admin-user-uuid"]
  }
}

# Deployment con viewers específicos
resource "isardvdi_deployment" "custom_viewers" {
  name         = "Deployment con Viewers Personalizados"
  description  = "Deployment con solo viewers web"
  template_id  = "template-uuid-def"
  desktop_name = "Desktop Web Access"
  visible      = true
  
  # Solo habilitar viewers basados en navegador
  viewers = ["browser_vnc", "browser_rdp"]

  allowed = {
    groups = ["remote-team-uuid"]
  }
}

# Deployment esperando la IP wireguard de los desktops
resource "isardvdi_deployment" "with_ip" {
  name         = "Deployment con IP"
  description  = "Deployment que arranca y espera IP de los desktops"
  template_id  = "template-uuid-ip"
  desktop_name = "Desktop IP"
  visible      = true

  # Arranca los desktops tras crear/actualizar y espera a que reporten IP
  wait_for_ip             = true
  ip_wait_timeout_seconds = 300

  allowed = {
    groups = ["group-uuid-1"]
  }
}

output "desktops_ips" {
  value = isardvdi_deployment.with_ip.desktops
}

# Deployment con force_stop_on_destroy habilitado
resource "isardvdi_deployment" "safe_destroy" {
  name         = "Deployment con Stop Automático"
  description  = "Las VMs se detendrán antes de eliminar"
  template_id  = "template-uuid-xyz"
  desktop_name = "Desktop Safe"
  visible      = true
  
  # Detener todas las VMs antes de eliminar el deployment
  force_stop_on_destroy = true

  allowed = {
    groups = ["production-team-uuid"]
  }
}

# Deployment con ISOs adjuntos
resource "isardvdi_deployment" "with_media" {
  name         = "Deployment con ISOs"
  description  = "Deployment con medios ISO adjuntos"
  template_id  = "template-uuid-abc"
  desktop_name = "Desktop con Media"
  visible      = true
  
  # Adjuntar ISOs a todos los desktops
  isos = [
    "ubuntu-22.04-iso-id",
    "drivers-iso-id"
  ]

  allowed = {
    groups = ["students-group-uuid"]
  }
}

# Deployment con medios usando data source
data "isardvdi_medias" "installation_iso" {
  name_filter = "Windows Server"
  kind        = "iso"
  status      = "Downloaded"
}

resource "isardvdi_deployment" "windows_deployment" {
  name         = "Deployment Windows"
  description  = "Deployment con ISO de instalación"
  template_id  = "windows-template-uuid"
  desktop_name = "Windows Desktop"
  visible      = true
  
  vcpus  = 4
  memory = 8
  
  # Usar ISO del data source
  isos = length(data.isardvdi_medias.installation_iso.medias) > 0 ? [
    data.isardvdi_medias.installation_iso.medias[0].id
  ] : []

  allowed = {
    groups = ["group-uuid"]
  }
}

# Deployment con todos los viewers disponibles
resource "isardvdi_deployment" "all_viewers" {
  name         = "Deployment Acceso Completo"
  description  = "Deployment con todos los métodos de acceso"
  template_id  = "template-uuid-ghi"
  desktop_name = "Desktop Full Access"
  
  viewers = [
    "browser_rdp",
    "browser_vnc",
    "file_rdpgw",
    "file_rdpvpn",
    "file_spice"
  ]

  allowed = {
    users = ["power-user-uuid"]
  }
}
```

## Esquema de Argumentos

### Requeridos

- `name` (String) Nombre del deployment. Mínimo 4 caracteres, máximo 50.
- `template_id` (String) ID de la plantilla a utilizar para crear los desktops del deployment. **Nota:** Cambiar este valor forzará la recreación del deployment.
- `desktop_name` (String) Nombre base para los desktops creados en el deployment.
- `allowed` (Object, Requerido) Usuarios y grupos para los que se crea un desktop. Ver [Allowed](#nested-schema-para-allowed) más abajo.

### Opcionales

- `description` (String) Descripción del deployment. Máximo 255 caracteres.
- `visible` (Boolean) Si los desktops del deployment son visibles para los usuarios. Por defecto: `false`.
- `vcpus` (Number) Número de CPUs virtuales para los desktops. Por defecto: `2`.
- `memory` (Number) Memoria RAM en GB para los desktops. Por defecto: `2`.
- `network_interfaces` (List of String) Lista de IDs de interfaces de red a utilizar. Por defecto: `["default", "wireguard"]`.
- `isos` (List of String) Lista de IDs de medios ISO a adjuntar a los desktops del deployment. Estos aparecerán como unidades de CD/DVD en cada VM creada.
- `floppies` (List of String) Lista de IDs de medios floppy a adjuntar a los desktops del deployment. Raramente usado en VMs modernas.
- `viewers` (Set of String) Conjunto de viewers habilitados para los desktops (el orden no importa). Si no se especifica, usa los viewers del template. Valores disponibles:
  - `browser_rdp` - Visor RDP en el navegador
  - `browser_vnc` - Visor VNC en el navegador (noVNC)
  - `file_rdpgw` - Archivo RDP con gateway
  - `file_rdpvpn` - Archivo RDP con VPN
  - `file_spice` - Visor SPICE (archivo de configuración)
- `user_permissions` (List of String) Permisos de los usuarios sobre sus desktops. La API v4 solo admite `recreate` (permite a cada usuario recrear su desktop).
- `force_stop_on_destroy` (Boolean) Si es `true`, detiene todas las máquinas virtuales del deployment antes de eliminarlo usando parada forzada y espera hasta 120 segundos a que se detengan completamente. Por defecto: `false`. Nota: si Isard rechaza el borrado porque hay VMs arrancadas (error 428), el proveedor las detiene y reintenta igualmente.
- `wait_for_ip` (Boolean) Si es `true`, tras crear o actualizar el deployment, Terraform arranca todos sus desktops y espera a que reporten IP (wireguard) antes de finalizar el apply, rellenando el atributo `desktops`. Por defecto: `false`. **Importante:** las VMs quedan encendidas al terminar el apply; el proveedor no las detiene automáticamente. Requiere la interfaz `wireguard` en `network_interfaces` (está en el valor por defecto): es la única red por la que Isard conoce la IP de un desktop. Si se define `network_interfaces` sin ella, el plan da error. El sistema operativo del desktop debe pedir IP por DHCP en esa interfaz al arrancar.
- `ip_wait_timeout_seconds` (Number) Tiempo máximo en segundos a esperar a que los desktops reporten IP cuando `wait_for_ip` es `true`. Por defecto: `300`. Si se agota el tiempo, el apply no falla: se emite un warning listando los desktops sin IP y estos quedan con `ip = ""`.

### Atributos de Solo Lectura

- `id` (String) Identificador único del deployment.
- `desktops` (List of Object) Lista de desktops del deployment con su IP. Se rellena al terminar el apply cuando `wait_for_ip` es `true`, y al refrescar el estado si algún desktop está arrancado con IP (también con `wait_for_ip = false`). Si el deployment está parado se conserva el último valor. Cada elemento contiene:
  - `id` (String) Identificador del desktop.
  - `name` (String) Nombre del desktop.
  - `ip` (String) IP (wireguard) del desktop. Vacía si el desktop no está arrancado o aún no la ha reportado.
  - `user` (String) ID del usuario propietario del desktop.
  - `user_name` (String) Nombre de usuario (username) del propietario del desktop.

## Nested Schema para `allowed`

El bloque `allowed` configura para qué usuarios y grupos se crea un desktop del deployment:

### Opcionales

- `groups` (List of String) Lista de IDs de grupos permitidos. Vacía o sin definir: ningún grupo.
- `users` (List of String) Lista de IDs de usuarios permitidos. Vacía o sin definir: ningún usuario.
- `roles` (List of String) **Obsoleto.** La API v4 no permite dar acceso a un deployment por rol: solo se acepta vacío o sin definir.
- `categories` (List of String) **Obsoleto.** La API v4 no permite dar acceso a un deployment por categoría: solo se acepta vacío o sin definir.

**Nota:** Debe haber al menos un grupo o un usuario. El propietario del deployment (el usuario con el que se autentica el proveedor) siempre tiene su propio desktop, aunque no aparezca en `users`.

Cambiar `groups` o `users` no recrea el deployment: Isard borra los desktops de quien deja de tener acceso y crea los de los nuevos usuarios.

## Viewers Disponibles

El parámetro `viewers` permite controlar qué métodos de visualización están disponibles para los desktops del deployment. Si no se especifica, se utilizarán los viewers configurados en el template.

### Tipos de Viewers

- **`browser_rdp`** - Visor RDP basado en navegador web. Permite conectarse a desktops Windows sin necesidad de instalar software adicional.
- **`browser_vnc`** - Visor VNC en el navegador (noVNC). Proporciona acceso gráfico multiplataforma desde el navegador.
- **`file_rdpgw`** - Archivo de configuración RDP con gateway. Descarga un archivo .rdp configurado para conectarse a través de un gateway RDP.
- **`file_rdpvpn`** - Archivo de configuración RDP con VPN. Descarga un archivo .rdp configurado para conectarse a través de VPN.
- **`file_spice`** - Visor SPICE (Simple Protocol for Independent Computing Environments). Proporciona alto rendimiento para desktops Linux/KVM.

### Ejemplos de Configuración

```terraform
# Solo viewers web (sin instalación de cliente)
viewers = ["browser_vnc", "browser_rdp"]

# Solo SPICE para máximo rendimiento
viewers = ["file_spice"]

# RDP con múltiples opciones de conexión
viewers = ["browser_rdp", "file_rdpgw", "file_rdpvpn"]

# Todos los viewers disponibles
viewers = ["browser_rdp", "browser_vnc", "file_rdpgw", "file_rdpvpn", "file_spice"]
```

**Recomendaciones:**
- Para usuarios remotos sin VPN, usar `browser_vnc` o `browser_rdp`
- Para máximo rendimiento en red local, usar `file_spice`
- Para compatibilidad con clientes RDP nativos, incluir `file_rdpgw` o `file_rdpvpn`

## Importación

Los deployments pueden ser importados usando su ID:

```bash
terraform import isardvdi_deployment.example deployment-uuid-123
```

## Notas Adicionales

- **Desktops Automáticos:** Al crear un deployment, Isard VDI creará automáticamente un desktop para cada usuario que coincida con los criterios especificados en `allowed`.
- **Hardware:** Si especificas `vcpus`, `memory` o `network_interfaces`, estos valores sobrescriben los del template para todos los desktops del deployment.
- **Visibilidad:** El atributo `visible` controla si los desktops son visibles inmediatamente para los usuarios o si están ocultos hasta que sean habilitados.
- **Eliminación:** Al eliminar un deployment, todos los desktops asociados también serán eliminados permanentemente.
- **Manejo Automático de VMs en Ejecución:** Isard no permite editar ni eliminar un deployment con VMs arrancadas (error 428). En ese caso el proveedor automáticamente:
  1. Detiene todas las VMs del deployment con parada forzada
  2. Espera hasta 120 segundos a que se detengan
  3. Reintenta la operación

  Tras una edición, las VMs quedan paradas. Este comportamiento no requiere configuración y funciona independientemente del valor de `force_stop_on_destroy`.
- **Force Stop on Destroy:** Si `force_stop_on_destroy` está habilitado, Terraform detendrá las VMs proactivamente antes de intentar eliminar. Esto puede ser más rápido en algunos casos, pero no es estrictamente necesario gracias al manejo automático del error 428.
- **Actualización:** Los cambios se aplican sin recrear el deployment (salvo `template_id`), enviando solo lo que cambia. Los cambios hechos fuera de Terraform (nombre, descripción, visibilidad, hardware, usuarios) se detectan en el siguiente plan; el hardware se lee del primer desktop del deployment.
- **Un solo tipo de desktop:** La API v4 permite deployments con varios tipos de desktop (varios templates). El proveedor gestiona deployments de un único tipo; si se importa uno con varios, solo gestiona el primero y muestra un aviso.
- **`wait_for_ip`:** El proveedor solo expone la IP de los desktops. Las VMs quedan encendidas tras el apply para permitir el acceso (por ejemplo, SSH). El campo `desktops` se mantiene tal cual estaba en el state si el deployment está detenido (`wait_for_ip = false` o desktops sin IP), evitando diffs espurios en sucesivos `terraform plan`.
