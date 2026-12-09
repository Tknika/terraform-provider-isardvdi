# Changelog

Todos los cambios notables de este proyecto serán documentados en este archivo.

El formato está basado en [Keep a Changelog](https://keepachangelog.com/es/1.0.0/),
y este proyecto adhiere a [Semantic Versioning](https://semver.org/lang/es/).

## [Unreleased]

Migración a la API v4 de Isard. Isard 4.0 retiró la API v3, así que esta versión solo
funciona con Isard 4.0 o posterior; para servidores con API v3 hay que seguir usando la
0.2.x. Propuesta de versión: **0.3.0** (incluye cambios incompatibles).

### Cambiado
- **BREAKING CHANGE**: El provider usa la API v4 de Isard (`/api/v4`) y ya no funciona con servidores con API v3.
- **BREAKING CHANGE** `isardvdi_deployment`: `allowed.roles` y `allowed.categories` quedan obsoletos. La API v4 solo permite dar acceso a un deployment por usuarios y grupos; si tienen valores, el plan da error. Usa `allowed.groups` o `allowed.users`.
- **BREAKING CHANGE** `isardvdi_deployment`: `user_permissions` solo admite `recreate` (la API v4 no tiene otros permisos).
- **BREAKING CHANGE** `isardvdi_media`: `kind` solo admite `iso`, `floppy` y `qcow2` (la API v4 ya no acepta `disk`; usa `qcow2`). Se valida en el plan.
- **BREAKING CHANGE** `isardvdi_media`: en `allowed`, una lista vacía (`[]`) significa ahora "todos", como en Isard; antes se descartaba. Sin definir sigue significando "nadie".
- **BREAKING CHANGE** `isardvdi_media`: cambiar `description`, `allowed.roles` o `allowed.categories` recrea el media, porque la API v4 no permite editarlos. Antes el cambio se daba por aplicado sin enviarse a Isard.
- **BREAKING CHANGE** `isardvdi_network`: requiere un usuario con rol admin. Las rutas de redes de usuario están desactivadas en la API v4 y el provider usa la tabla de administración `user_networks`.
- `isardvdi_vm` e `isardvdi_deployment`: `viewers` pasa de lista a conjunto (set); el orden ya no importa. Los estados existentes se leen sin cambios.
- `isardvdi_vm`: cambiar `template_id` recrea el desktop (antes no tenía efecto).
- `isardvdi_templates`: lista los templates propios del usuario autenticado (como la API v3); `category`, `group` y `user_id` son los de ese usuario. `icon` y `desktop_size` quedan obsoletos y siempre son null (la API v4 no los devuelve).
- `isardvdi_medias`: `path` queda obsoleto y siempre es null (la API v4 no lo devuelve).
- `isardvdi_deployment`: si Isard rechaza la edición o el borrado por tener desktops arrancados, se detienen con parada forzada, se espera hasta 120 s y se reintenta.
- `isardvdi_vm`: `force_stop_on_destroy` espera hasta 60 s (antes 10 s). Con la API v4 normalmente no hace falta: Isard ya elimina un desktop encendido.

### Agregado
- `isardvdi_deployment`: `wait_for_ip` arranca los desktops tras crear o actualizar el deployment y espera a que reporten su IP (wireguard) antes de terminar el apply, hasta `ip_wait_timeout_seconds` (300 s por defecto). Si se agota el tiempo, el apply no falla: avisa de los desktops sin IP. Las VMs quedan encendidas. Requiere la interfaz `wireguard` en `network_interfaces` (incluida por defecto); sin ella, el plan da error.
- `isardvdi_deployment`: atributo de solo lectura `desktops` con el `id`, `name`, `ip`, `user` y `user_name` de cada desktop, para usarlo por ejemplo como inventario de Ansible. Ejemplo en `examples/deployment_with_wireguard_ip`.
- `isardvdi_vm`: modificación sin recrear de `name`, `description`, `vcpus`, `memory`, `network_interfaces`, `isos`, `floppies` y `viewers` (antes `Update` no hacía nada). Isard exige el desktop parado; si no lo está, error claro.
- `isardvdi_vm`: los `viewers` se envían por fin a Isard (antes se ignoraban).
- `isardvdi_media`: los grupos y usuarios de `allowed` se cambian sin recrear el media.
- `isardvdi_network`: `model` se puede cambiar (antes no se enviaba).
- Detección de cambios hechos fuera de Terraform: hardware de `isardvdi_vm` e `isardvdi_deployment`, usuarios de `isardvdi_deployment`, nombre, descripción y permisos de `isardvdi_media`.
- Renovación automática del token cuando caduca durante operaciones largas (ya en `main`, #14).

### Arreglado
- `isardvdi_media`: la creación espera a que termine la descarga (hasta 60 min). Antes, una VM o un deployment que usaba el media recién creado fallaba o perdía la ISO, porque Isard no deja adjuntar un media que aún se está descargando.
- `isardvdi_media`: el id se obtiene de la respuesta de alta; antes se esperaba 2 s y se buscaba por nombre (fallaba con nombres repetidos).
- `isardvdi_network_interface`: el borrado externo de una interfaz se detecta y Terraform propone recrearla.
- `isardvdi_vm` e `isardvdi_deployment`: el id se guarda en el estado nada más crear el recurso, para no dejar recursos huérfanos si falla la lectura posterior.
- `isardvdi_network`: `description` sin configurar ya no genera diferencias; `metadata_id` se muestra como entero y no cambia entre modificaciones.
- Data source `isardvdi_users`: `accessed` llega con decimales en la v4 y rompía la lectura.
- Valores desconocidos tras el apply y diferencias espurias en `isardvdi_vm` e `isardvdi_deployment` (#13).
- Actualización de deployments (#14) y creación y lectura de `isardvdi_qos_net` e `isardvdi_network_interface` (#15).

### Notas
- Los deployments se crean con `reservables: {"vgpus": null}`. Sin ese campo Isard guarda `null` y sus endpoints de información del deployment (`get-info`, `info`, `hardware`, que usa también la interfaz web) fallan con 500 al validar la respuesta.
- RethinkDB guarda los números como double, así que el `metadata_id` de las redes tiene la precisión de un double (igual que si la red la creara el propio Isard).

## [0.2.2] - 2026-02-17

### Agregado
- Soporte para especificar `viewers` al crear VMs persistentes (escritorios). Los viewers disponibles incluyen: `browser_vnc`, `file_spice`, `file_rdpgw`, `browser_rdp`.
- Soporte para especificar interfaces de red personalizadas (`network_interfaces`) al crear VMs persistentes. Si no se especifica, se usan las interfaces del template.

### Cambiado
- **BREAKING CHANGE**: Campo `interfaces` renombrado a `network_interfaces` en el recurso `isardvdi_vm`
- Mejorado el manejo de hardware personalizado (`vcpus` y `memory`) en la creación de VMs. Ahora se copian correctamente los valores del template y se pueden sobrescribir con valores personalizados.

### Arreglado
- Corrección en la creación de VMs persistentes para incluir todos los campos de hardware requeridos del template
- Corrección en el manejo de campos `vcpus` y `memory` para que se puedan personalizar correctamente al crear VMs

## [0.2.1] - 2026-02-12

### Cambiado
- **BREAKING CHANGE**: Provider renombrado de `isard` a `isardvdi`
  - Todos los recursos cambian de `isard_*` a `isardvdi_*`
  - Todos los data sources cambian de `isard_*` a `isardvdi_*`
  - El provider ahora se declara como `provider "isardvdi"` en lugar de `provider "isard"`
  - El source del provider es ahora `registry.terraform.io/tknika/isardvdi`
- Actualizado módulo Go de `terraform-provider-isard` a `terraform-provider-isardvdi`
- Actualizada toda la documentación con el nuevo nombre

### Migración desde v0.2.0

Para migrar desde la versión 0.2.0, necesitas actualizar tu código Terraform:

1. Actualiza el bloque `required_providers`:
```hcl
terraform {
  required_providers {
    isardvdi = {  # antes: isard
      source = "registry.terraform.io/tknika/isardvdi"  # antes: tknika/isard
      version = "~> 0.2.1"
    }
  }
}
```

2. Actualiza el bloque del provider:
```hcl
provider "isardvdi" {  # antes: provider "isard"
  endpoint     = "localhost"
  auth_method  = "form"
  cathegory_id = "default"
  username     = "admin"
  password     = "IsardVDI"
}
```

3. Actualiza todos los recursos y data sources:
```hcl
# Antes:
resource "isard_vm" "example" { ... }
data "isard_templates" "all" { ... }

# Ahora:
resource "isardvdi_vm" "example" { ... }
data "isardvdi_templates" "all" { ... }
```

4. Ejecuta:
```bash
terraform state replace-provider registry.terraform.io/tknika/isard registry.terraform.io/tknika/isardvdi
terraform init -upgrade
```

## [0.2.0] - 2026-01-XX

### Agregado
- Soporte inicial para gestión de VMs persistentes
- Soporte para deployments
- Soporte para medios (ISOs y floppies)
- Soporte para redes virtuales
- Soporte para interfaces de red del sistema
- Soporte para perfiles QoS de red
- Data sources para templates, usuarios, grupos, medias e interfaces de red
- Autenticación mediante token JWT y formulario
- Configuración SSL flexible

### Seguridad
- Soporte para verificación SSL configurable

