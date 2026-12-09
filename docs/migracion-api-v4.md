# Migración del provider a la API v4 de IsardVDI

Documento de trabajo de la rama `feature/api-v4`. Isard `4.0.0-alpha1` ha retirado la
API v3 (`/api/v3/*` ya no existe), así que el provider deja de funcionar por completo.

## Lo que no cambia

- **Login**: `POST /authentication/login?provider=form&category_id=...` sigue igual y el
  token Bearer que devuelve sirve para la v4.
- **Renovación ante 401** (`reauthTransport`): se mantiene tal cual.

## Mapeo de endpoints

| Área | Función del cliente | v3 | v4 |
|---|---|---|---|
| Deployments | `CreateDeployment` | `POST /deployments` | `POST /item/deployment` ⚠️ modelo nuevo |
| | `GetDeployment` | `GET /deployment/{id}` | `GET /item/deployment/{id}` (template, nombre y estado de cada desktop) |
| | `GetDeploymentAllowed` (nuevo) | — | `GET /item/deployment/{id}/get-allowed` |
| | `GetDeploymentInfo` | `GET /deployment/info/{id}` | eliminado: `get-info`, `info` y `hardware` dan 500 en 4.0.0-alpha1; el hardware se lee de un desktop |
| | `EditDeployment` | `PUT /deployment/{id}` | `PUT /item/deployment/{id}/edit` (parcial, con los campos planos `desktop_name`, `hardware`, `guest_properties`) |
| | `EditDeploymentUsers` (nuevo) | — | `PUT /item/deployment/{id}/edit-users` |
| | `DeleteDeployment` | `DELETE /deployments/{id}/{permanent}` | `DELETE /item/deployment/{id}?permanent=` |
| | `Start/StopDeployment` | `PUT /deployments/start\|stop/{id}` | `PUT /item/deployment/{id}/start\|stop` |
| | `GetTemplateInfo` | `GET /template/{id}` | eliminado: ya no hace falta |
| Escritorios | `CreatePersistentDesktop` | `POST /persistent_desktop` | `POST /item/desktop` (`persistent: true`) |
| | `GetDesktop`, `GetDesktopStatus` | `GET /domain/info/{id}` | `GET /item/desktop/{id}/get-info`, `GET /item/desktop/{id}` |
| | `EditDesktop` (nuevo) | — | `PUT /item/desktop/{id}/edit` |
| | `DeleteDesktop` | `DELETE /desktop/{id}/true` | `DELETE /item/desktop/{id}?permanent=true` |
| | `StopDesktop` | `GET /desktop/stop/{id}` | `PUT /item/desktop/{id}/stop` |
| | `ForceStopDesktop` | `POST /admin/multiple_actions` | `PUT /item/desktop/{id}/force-stop` |
| Templates | `GetTemplates` | `GET /user/templates` | `GET /items/templates` |
| Grupos | `GetGroups` | `GET /admin/groups` | `GET /admin/items/groups` |
| Usuarios | `GetUsers`, `SearchUsers` | `GET /admin/users/management/users`, `POST /admin/users/search` | `GET /admin/items/users/management/users`, `POST /admin/items/users/search` |
| | `GetUser` | `GET /admin/user/{id}` | `GET /admin/item/user/{id}` |
| Media | `CreateMedia` | `POST /media` | `POST /item/media` (devuelve el id; exige `hypervisors_pools`) |
| | `GetMedia` | (lista `GET /media`) | `GET /item/media/{id}` (incluye `allowed`) |
| | `UpdateMediaAllowed` (nuevo) | — | `PUT /item/media/{id}/update-allowed` (solo grupos y usuarios) |
| | `GetMedias` | `GET /media` | `GET /items/media` |
| | `DeleteMedia` | `DELETE /media/{id}` | `DELETE /item/media/{id}` |
| Redes de usuario | `Create/Get/Update/DeleteNetwork` | `/user/networks[/{id}]` | tabla `user_networks` vía `/admin/item(s)/table/...` (solo admin): las rutas `/item/user/networks` existen en el código de Isard pero están desactivadas (import comentado en `api/__init__.py`) |
| Interfaces | `Create/Get/Update/Delete/ListNetworkInterface(s)` | `/admin/table/.../interfaces` | `POST /admin/item/table/add/interfaces`, `POST /admin/items/table/interfaces` (`{"id"}`; lista con `GET`), `PUT /admin/item/table/update/interfaces`, `DELETE /admin/item/table/interfaces/{id}` |
| QoS de red | `Create/Get/Update/DeleteQoSNet` | `/admin/table/.../qos_net` | igual que interfaces, con tabla `qos_net` |

Todas las rutas v4 llevan el prefijo `/api/v4`. Comprobado con el token actual: deployments,
templates, grupos, media y las tablas `interfaces`, `qos_net`, `users` y `user_networks` responden 200.

## Cambios de modelo relevantes

- **Deployments**: en v4 un deployment no tiene un `template_id` + `desktop_name`, sino una
  lista `desktops` (`template_id`, `name`, `hardware`, `guest_properties`, `image`, ...). Se
  puede mantener el esquema actual de Terraform enviando un único elemento en `desktops`.
- **Allowed** de deployments: solo `groups` y `users` (sin `roles` ni `categories`).
- **Redes de usuario**: sin endpoint de usuario; habrá que usar la tabla de administración o
  confirmar con Isard si hay alternativa.

## Orden propuesto

1. Cliente base: helper común de peticiones JSON (hoy cada función repite el mismo código).
2. Data sources (solo lectura): templates, grupos, usuarios, media, interfaces.
3. Tablas de administración: `isardvdi_qos_net`, `isardvdi_network_interface`.
4. `isardvdi_vm` (escritorio persistente).
5. `isardvdi_media`.
6. `isardvdi_deployment` (el cambio de modelo más grande).
7. `isardvdi_network` (redes de usuario).
8. Ejemplos, documentación y CHANGELOG (versión con cambio incompatible).

Cada paso se prueba contra el servidor de desarrollo antes de pasar al siguiente.

## Estado

- [x] 1. `apiRequest` en `internal/client/api.go`: JSON, prefijo `/api/v4`, `APIError` con
  `IsNotFound`/`IsStatus`, `Claims()` (usuario del token JWT) y `FlexString`.
- [x] 2. Data sources migrados y probados con Terraform contra el servidor de desarrollo
  (groups, users, network_interfaces con datos reales; templates y medias devuelven lista
  vacía porque el servidor aún no tiene ninguno).
  - `isardvdi_templates`: lista los templates del usuario (como en v3). `category`, `group` y
    `user_id` salen del token; `icon` y `desktop_size` ya no existen en v4 → obsoletos, null.
  - `isardvdi_medias`: `url` sale de `url_web`; `path` ya no existe en v4 → obsoleto, null.
  - `accessed` de usuarios pasa a ser decimal en v4.
- [x] 3. `isardvdi_qos_net` e `isardvdi_network_interface` sobre helpers de tabla comunes
  (`getTableItem`, `listTable`, `addTableItem`, `updateTableItem`, `deleteTableItem`).
  Comportamiento v4 comprobado: un id inexistente devuelve 200 con `{"id": null}` (→
  `ErrNotFound`), el update de un id inexistente devuelve 204 sin hacer nada y el delete de
  uno inexistente devuelve 404 (se trata como borrado). Probado con Terraform: crear, plan sin
  cambios, modificar, borrado externo detectado (Terraform propone recrear) y destroy.
- [x] 4. `isardvdi_vm`: alta con `POST /item/desktop` enviando solo los campos configurados
  (Isard usa `exclude_unset`, así que ya no hace falta pedir las interfaces al template),
  lectura del hardware real con `get-info`, borrado permanente, parada forzada con
  `force-stop`. Mejoras:
  - `Update` implementado con `PUT /item/desktop/{id}/edit` (antes no hacía nada). Isard
    exige el desktop parado; si no lo está, error claro.
  - `viewers` se envían por fin a Isard y pasan a ser un set (el orden no importa). Un
    estado guardado como lista se lee sin problemas.
  - `template_id` fuerza la recreación.
  - El id se guarda en el estado nada más crear, para no dejar desktops huérfanos.
  - Isard v4 elimina un desktop encendido sin pararlo antes.
  Probado con Terraform: alta mínima y completa (vcpus, memory, interfaces, ISO, viewers),
  plan sin cambios, modificación, viewers en otro orden sin cambios, error al modificar
  encendido, borrado externo detectado, destroy encendido con y sin `force_stop_on_destroy`.
- [x] 5. `isardvdi_media`: el alta devuelve el id (ya no hay que esperar 2 s y buscarlo por
  nombre), lectura con `GET /item/media/{id}`, `kind` validado (`iso`, `floppy`, `qcow2`; la v4
  ya no acepta `disk`). `allowed` se envía completo con la semántica de Isard (sin definir =
  nadie, `[]` = todos); antes las listas vacías se descartaban. Grupos y usuarios se cambian
  sin recrear; `description`, `roles` y `categories` fuerzan la recreación porque la v4 no
  permite editarlos (antes el provider daba el cambio por aplicado sin enviarlo). Un media
  borrado queda con estado `deleted` y se trata como inexistente.
  Probado con Terraform: kind no válido rechazado, alta con y sin allowed, plan sin cambios,
  cambio de grupos/usuarios, cambio de roles → recreación, cambio externo de permisos y
  borrado externo detectados, destroy.
- [x] 6. `isardvdi_deployment`: alta con un único elemento en `desktops` (el esquema de
  Terraform no cambia). La edición es parcial: ya no hay que leer el deployment entero y
  reenviarlo (`completeUpdatePayload` eliminado). Cambios de grupos/usuarios con
  `edit-users`, que borra los desktops de quien pierde el acceso. 428 (VMs arrancadas) al
  editar o borrar: parada forzada, espera y reintento.
  - `allowed.roles` y `allowed.categories` obsoletos: la v4 no los admite en deployments;
    con valores, error en el plan.
  - `viewers` pasa a set; `user_permissions` solo admite `recreate`.
  - Read detecta cambios externos de nombre, descripción, visibilidad, `desktop_name`,
    usuarios y hardware (leído del primer desktop).
  - **Fallo de Isard 4.0.0-alpha1:** `GET /item/deployment/{id}/get-info`, `/info` y
    `/hardware` responden 500 ("Failed to retrieve deployment") con deployments creados por
    la API. Pendiente de ver el traceback en los logs de `isard-apiv4`.
  Probado con Terraform: plan con roles rechazado, alta, plan sin cambios, cambio de
  hardware/nombres/viewers, cambio de grupos a usuarios, visibilidad, edición con desktops
  arrancados, cambio externo detectado y corregido, valores por defecto, borrado externo,
  destroy con desktops arrancados.
- [x] 7. `isardvdi_network`: sobre la tabla de administración `user_networks` (requiere admin),
  reproduciendo el servicio de Isard al crear: UUID, `metadata_id` = 64 bits bajos del UUID,
  `kind: user_network`, propietario del token, `allowed` solo propietario, `created`/`modified`.
  `model` ya se puede cambiar sin recrear; `description` no crea diferencias si no se configura;
  `metadata_id` se muestra como entero (RethinkDB lo guarda como double, igual que haría Isard)
  y no aparece como "known after apply" al modificar.
  Probado con Terraform: alta mínima y completa (con un `isardvdi_qos_net` propio), plan sin
  cambios, cambio de nombre y QoS, borrado externo detectado, destroy.
- [x] 8. Documentación de recursos y data sources sin rutas v3, README (Isard 4.0, 0.2.x para
  API v3), ejemplos (13/13 validan) y CHANGELOG en `[Unreleased]` con los cambios
  incompatibles (versión propuesta: 0.3.0).
  La prueba conjunta (todos los recursos y data sources en una sola configuración) destapó que
  una VM o deployment creado justo después de un media lo perdía o fallaba: Isard no deja
  adjuntar un media que se está descargando. `isardvdi_media` espera ahora a `Downloaded`.

## Pendiente fuera de la migración

- PR #12 (`wait_for_ip` en deployments): escrito para la v3; hay que rehacerlo sobre esta rama.
- Reportar a Isard el 500 de `get-info`/`info`/`hardware` de deployments (falta el traceback de
  `isard-apiv4`).
- Probar `edit-users` con varios usuarios reales (en el servidor de desarrollo solo existe admin).

Datos de prueba creados en el servidor de desarrollo (sin catálogo de descargas, porque Isard no está
registrado): media `alpine-virt-3.21` (ISO de Alpine 3.21 virt), desktop
`tf-base-alpine` (creado desde la ISO con la definición `win10Virtio`, la única
disponible junto a `win7Virtio`) y template `tf-alpine` a partir de él.

Nota para las pruebas: Isard solo permite una sesión por usuario, así que cada ejecución de
Terraform invalida el token de cualquier `curl` lanzado antes con el mismo usuario.
