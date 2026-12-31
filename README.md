# ExtreamFS

Simulador web y de linea de comandos para discos virtuales, particionamiento MBR/EBR y sistemas de archivos EXT2, desarrollado con un motor binario en Go y una interfaz administrativa en React y TypeScript.

![Go](https://img.shields.io/badge/Go-1.24-00ADD8?style=flat-square&logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-2563EB?style=flat-square&logo=react&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-5.8-3178C6?style=flat-square&logo=typescript&logoColor=white)
![Vite](https://img.shields.io/badge/Vite-7-646CFF?style=flat-square&logo=vite&logoColor=white)
![Nginx](https://img.shields.io/badge/Nginx-Alpine-009639?style=flat-square&logo=nginx&logoColor=white)
![Docker Compose](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white)

![Dashboard de ExtreamFS](docs/images/dashboard.png)

## Descripcion y objetivo

ExtreamFS modela a nivel binario el ciclo completo de almacenamiento de un sistema de archivos EXT2 sobre archivos de disco virtual (`.mia`): creacion de discos, escritura de registros MBR y EBR, asignacion de particiones primarias, extendidas y logicas, formateo de superbloque, bitmaps, inodos y bloques de datos, gestion de usuarios y permisos, y generacion de reportes estructurales.

El objetivo del proyecto es ofrecer una herramienta visual, reproducible y segura para estudiar e inspeccionar estructuras internas de sistemas de archivos sin depender de imagenes de disco del sistema anfitrion ni de privilegios de administrador.

> **Alcance educativo:** ExtreamFS es un simulador educativo de EXT2 orientado a aprendizaje, pruebas y demostracion tecnica. No constituye una implementacion completa del controlador EXT2 del kernel Linux ni esta disenado para almacenamiento productivo.

---

## Caracteristicas principales

- **Simulacion de sistemas de archivos EXT2:** inicializacion y mantenimiento binario del superbloque, bitmaps de inodos y bloques, tabla de inodos, bloques de carpeta y bloques de archivo, junto con validacion de permisos por propietario, grupo y otros usuarios.
- **Administracion de discos virtuales:** creacion de discos `.mia` con estrategias de ajuste (`FF`, `BF`, `WF`), lectura directa de estructuras binarias para calcular capacidades reales y proteccion en `rmdisk` para impedir la eliminacion de discos con particiones montadas.
- **Particiones primarias, extendidas y logicas:** gestion de hasta cuatro entradas en el MBR y cadenas enlazadas de EBR dentro de particiones extendidas, validando limites de capacidad sin doble contabilizacion del espacio ocupado.
- **Gestion de usuarios, grupos, archivos y directorios:** soporte para autenticacion EXT2 (`login`, `logout`), creacion de grupos y usuarios (`mkgrp`, `mkusr`), creacion recursiva de directorios y archivos (`mkdir`, `mkfile`), confirmacion explicita contra sobrescrituras accidentales y lectura de archivos (`cat`) con proteccion de `users.txt`.
- **Terminal interactiva y modo CLI:** editor de comandos con numeracion de lineas, carga de archivos `.smia` y consola de salida detallada en la interfaz web, manteniendo compatibilidad con la ejecucion directa por linea de comandos.
- **Montaje y desmontaje de particiones:** asignacion consistente de identificadores por disco y particion mediante `mount`, listado con `mounted` y desmontaje controlado con `unmount` (bloqueado si existe una sesion EXT2 activa sobre la particion).
- **Generacion y visualizacion de reportes:** generacion de 10 reportes (`mbr`, `disk`, `inode`, `block`, `bm_inode`, `bm_block`, `tree`, `sb`, `file` y `ls`) en formatos HTML y TXT, con visor integrado aislado en `iframe sandbox`, controles de zoom y descarga directa.
- **Sesiones aisladas:** cada cliente opera sobre un espacio de trabajo independiente identificado por `X-Session-ID`, con directorios separados para discos, reportes y archivos, cuotas de almacenamiento y limpieza automatica por inactividad.
- **Demostraciones interactivas:** tres scripts `.smia` precargados y seleccionables desde el Dashboard para revisar y ejecutar flujos completos; si el espacio de trabajo ya contiene recursos, la aplicacion ofrece iniciar una sesion aislada sin alterar la anterior.

---

## Stack tecnologico

| Capa | Tecnologia | Uso en el proyecto |
| --- | --- | --- |
| Backend | Go `1.24.10` (biblioteca estandar) | Motor binario EXT2, parser de comandos, API HTTP y gestor de workspaces sin dependencias externas |
| Frontend | React `19.1`, TypeScript `5.8`, Vite `7` | Aplicacion SPA con Dashboard, Terminal, Administrador de discos y Visor de reportes |
| Calidad frontend | ESLint `9`, `tsc -b` | Verificacion de tipos y reglas de estilo en el cliente |
| Servidor web y proxy | Nginx (imagen `nginx:1.27-alpine`) | Entrega de artefactos estaticos y proxy inverso `/api/*` hacia el backend |
| Contenerizacion | Docker y Docker Compose | Compilacion multi-stage, red interna aislada, contenedores `read_only` y usuarios no-root |
| Integracion continua | GitHub Actions (`.github/workflows/ci.yml`) | Pipeline de pruebas Go, detector `-race`, lint/build frontend y pruebas con Docker Compose |

---

## Arquitectura

En el despliegue con Docker Compose, el navegador se comunica exclusivamente con Nginx en `127.0.0.1:3000`. Nginx sirve la interfaz compilada y reenvia las peticiones `/api/*` hacia el servicio `backend` dentro de la red interna `extreamfs_internal`, manteniendo el puerto `8080` del backend inaccesible desde el exterior. El backend aisla cada sesion HTTP en un espacio de trabajo temporal propio dentro de `tmpfs`.

```mermaid
flowchart LR
    User["Navegador web"] -->|"HTTP 127.0.0.1:3000"| Nginx["Frontend Nginx (SPA + Proxy /api)"]
    Nginx -->|"Red interna /api/* + X-Session-ID"| API["Backend Go (API HTTP)"]
    CLI["Terminal local (modo CLI)"] --> Engine

    subgraph Backend["Servicio Backend (Go)"]
        API --> WM["WorkspaceManager (sesiones, cuotas, expiracion)"]
        WM --> Engine["Motor EXT2 (MBR, EBR, Superbloque, Inodos, Bloques, Reportes)"]
    end

    Engine -->|"Aislamiento por sesion"| WS["Workspaces temporales en tmpfs (disks, reports, content)"]
```

### Endpoints principales de la API

| Metodo | Ruta (via proxy `/api`) | Cabecera requerida | Descripcion |
| --- | --- | --- | --- |
| `GET` | `/api/health` | Ninguna | Estado del backend y verificacion de disponibilidad |
| `POST` | `/api/session` | Ninguna | Crea una sesion aislada y devuelve `sessionId` y cuotas |
| `GET` | `/api/session` | `X-Session-ID` | Valida una sesion existente y devuelve sus metadatos |
| `DELETE` | `/api/session` | `X-Session-ID` | Cierra la sesion y libera su espacio de trabajo |
| `POST` | `/api/execute` | `X-Session-ID` | Ejecuta un comando EXT2 en el espacio de trabajo activo |
| `GET` | `/api/disks` | `X-Session-ID` | Lista discos virtuales, capacidades y particiones reales |
| `GET` | `/api/reports` | `X-Session-ID` | Lista los reportes generados en la sesion activa |
| `GET` | `/api/reports/{id}` | `X-Session-ID` | Devuelve el contenido de un reporte por identificador |
| `GET` | `/api/reports/{id}/download` | `X-Session-ID` | Descarga un reporte con `Content-Disposition: attachment` |

---

## Vistas de la aplicacion

### Dashboard

Muestra metricas reales de la sesion activa (discos virtuales, particiones por tipo, capacidad ocupada y libre, reportes generados), acceso rapido a las demostraciones guiadas y el estado del espacio de trabajo.

![Dashboard de ExtreamFS](docs/images/dashboard.png)

### Terminal

Integra un editor con numeracion de lineas y carga de scripts `.smia` junto a una consola oscura que registra comando por comando la salida y el estado de ejecucion devuelto por el backend.

![Terminal interactiva de ExtreamFS](docs/images/terminal.png)

### Discos virtuales

Inspecciona directamente los archivos `.mia` de la sesion para representar proporcionalmente MBR, particiones primarias, extendidas, EBR, particiones logicas y espacio libre, permitiendo montar y desmontar particiones desde la interfaz.

![Administrador visual de discos de ExtreamFS](docs/images/disks.png)

### Reportes

Lista y filtra los reportes HTML y TXT generados en la sesion. Los reportes HTML se renderizan dentro de un `iframe` con atributo `sandbox` estricto, controles de zoom y boton de descarga.

![Visor de reportes de ExtreamFS](docs/images/reports.png)

---

## Instalacion y ejecucion con Docker Compose

### Requisitos

- Docker Engine y Docker Compose v2.

### Pasos

1. Clonar el repositorio y entrar al directorio del proyecto:

```bash
git clone https://github.com/ChristianChinchilla/go-ext2-simulator.git
cd go-ext2-simulator
```

2. (Opcional) Crear un archivo `.env` a partir de `.env.example` para ajustar puerto, origenes CORS o cuotas de sesion:

```bash
cp .env.example .env
```

3. Compilar las imagenes y levantar los servicios en segundo plano:

```bash
docker compose up -d --build
```

4. Verificar que ambos contenedores se encuentren saludables:

```bash
docker compose ps
```

5. Abrir la aplicacion en el navegador:

```text
http://localhost:3000
```

6. Detener y eliminar los contenedores al finalizar:

```bash
docker compose down
```

> **Persistencia de sesiones:** en `compose.yaml`, el directorio de workspaces del backend utiliza `tmpfs` (almacenamiento temporal en memoria). Las sesiones, discos virtuales y reportes son temporales y no persisten tras reiniciar o recrear los contenedores.

---

## Instalacion alternativa sin Docker

### Requisitos

- Go `1.24` o superior.
- Node.js `22` (o compatible con Vite `7`) y `npm`.

### 1. Ejecutar el backend en modo servidor HTTP

```bash
cd backend
go run . -server
```

Por defecto, fuera de contenedores el backend escucha exclusivamente en `http://127.0.0.1:8080` y permite peticiones CORS desde `http://localhost:5173`, `http://127.0.0.1:5173`, `http://localhost:3000` y `http://127.0.0.1:3000`.

### 2. Ejecutar el frontend en desarrollo

En una segunda terminal, desde la raiz del repositorio:

```bash
cd frontend
npm ci
npm run dev
```

Abrir `http://localhost:5173` en el navegador. Si el backend se ejecuta en otro puerto local, configurar `VITE_BACKEND_URL` antes de iniciar Vite.

### 3. Ejecutar el backend en modo CLI (opcional)

```bash
cd backend
go run .
```

### Variables de entorno principales del backend

| Variable | Valor por defecto | Descripcion |
| --- | --- | --- |
| `SERVER_HOST` | `127.0.0.1` (`0.0.0.0` en Docker) | Interfaz de escucha del servidor HTTP |
| `SERVER_PORT` | `8080` | Puerto interno del servidor HTTP |
| `WORKSPACES_DIR` | `./workspaces` | Directorio raiz para espacios de trabajo de sesiones |
| `ALLOWED_ORIGINS` | `localhost:5173,3000` | Lista blanca de origenes CORS separados por coma |
| `MAX_REQUEST_BODY_BYTES` | `65536` | Tamano maximo permitido por peticion HTTP (en bytes) |
| `MAX_ACTIVE_SESSIONS` | `25` | Numero maximo de sesiones activas simultaneas |
| `MAX_DISKS_PER_SESSION` | `5` | Cantidad maxima de discos virtuales por sesion |
| `MAX_WORKSPACE_STORAGE_BYTES` | `52428800` | Cuota maxima de almacenamiento por sesion (50 MB) |
| `SESSION_TTL_SECONDS` | `1800` | Tiempo de inactividad antes de expirar una sesion (30 min) |
| `SESSION_CLEANUP_INTERVAL_SECONDS` | `60` | Intervalo de limpieza automatica de sesiones expiradas |

---

## Ejemplos de uso y scripts de demostracion

El directorio [`examples/`](examples/README.md) incluye tres scripts `.smia` verificados que pueden cargarse directamente desde el boton **Cargar demostracion** del Dashboard o ejecutarse en la terminal:

| Script | Flujo demostrado | Resultado principal |
| --- | --- | --- |
| `examples/basic-demo.smia` | Ciclo basico EXT2: disco, particion primaria, montaje, formateo, grupo/usuario, archivo y lectura con `cat` | 1 disco (`4 MB`), 1 particion montada (`271A`) y `/docs/notas/guia.txt` legible |
| `examples/partitions-demo.smia` | Particionamiento avanzado: 2 primarias, 1 extendida y 3 logicas con cadena EBR | 1 disco (`6 MB`), 6 particiones (`2P / 1E / 3L`), 2 montadas y 2 reportes HTML |
| `examples/reports-demo.smia` | Sistema de archivos poblado con reportes visuales HTML y de texto TXT | 1 disco (`5 MB`), 3 particiones (`1P / 1E / 1L`) y 6 reportes (`4 HTML`, `2 TXT`) |

### Comandos soportados

| Categoria | Comandos |
| --- | --- |
| Discos y particiones | `mkdisk`, `rmdisk`, `fdisk`, `mount`, `mounted`, `unmount` |
| Sistema de archivos EXT2 | `mkfs`, `mkdir`, `mkfile`, `cat` |
| Usuarios y grupos | `login`, `logout`, `mkgrp`, `mkusr` |
| Reportes (`rep -name=...`) | `mbr`, `disk`, `inode`, `block`, `bm_inode`, `bm_block`, `tree`, `sb`, `file`, `ls` |

Ejemplo minimo de sesion en la terminal:

```text
mkdisk -size=4 -unit=M -fit=FF
fdisk -size=2 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Sistema
mount -diskName=VDIC-A -name=Sistema
mkfs -id=271A -type=full
login -user=root -pass=123 -id=271A
mkdir -path=/docs -p
mkfile -path=/docs/nota.txt -size=32
cat -file1=/docs/nota.txt
rep -id=271A -path=superbloque.html -name=sb
logout
```

---

## Pruebas automatizadas y calidad del codigo

### Backend (Go)

Ejecucion de la suite completa en Linux `amd64`:

```bash
cd backend
go vet ./...
go test -v -count=1 -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -race -count=1 ./...
go build ./...
```

Resultados verificados localmente en entorno Linux `amd64` (contenedor `golang:1.24-bookworm`, Go `1.24.13`):

- **Pruebas unitarias y de integracion:** `46` pruebas ejecutadas, `46` exitosas, `0` fallos, `0` omisiones (incluyendo validacion de enlaces simbolicos, seguridad de rutas, escape XSS en reportes HTML, aislamiento y concurrencia de sesiones, `unmount` y API de discos/reportes).
- **Detector de condiciones de carrera (`go test -race -count=1 ./...`):** aprobado sin carreras detectadas.
- **Cobertura de sentencias (`go tool cover -func=coverage.out`):** `64.2%` en dicho entorno Linux `amd64`.
- **Nota sobre Windows 32 bits (`windows/386`):** en entornos Windows de 32 bits sin privilegios de creacion de enlaces simbolicos, `TestSecurityRejectsSymlinksAndReparsePoints` se omite automaticamente (45 exitosas, 1 omitida) y el flag `-race` no esta soportado por el toolchain en arquitecturas de 32 bits.

### Frontend (React + TypeScript)

```bash
cd frontend
npm ci
npm run lint
npm run build
```

Validado localmente en Linux `amd64` (`node:22-alpine`) y en Windows: `eslint` sin errores ni advertencias y compilacion TypeScript + Vite exitosa tanto para desarrollo local como con `VITE_BACKEND_URL=/api`.

### Integracion continua

El repositorio define el workflow [`.github/workflows/ci.yml`](.github/workflows/ci.yml) con tres jobs (`backend`, `frontend` y `docker-integration`). Sus comprobaciones fueron reproducidas y validadas localmente en contenedores Linux `amd64`; la ejecucion remota en los runners de GitHub Actions se encuentra pendiente debido a un bloqueo de facturacion en la cuenta del repositorio.

---

## Seguridad y limitaciones conocidas

### Controles de seguridad implementados

- **Confinamiento de rutas:** todas las operaciones sobre archivos (`mkdisk`, `rmdisk`, `fdisk`, `mkfile`, `rep`) validan rutas canonicas dentro del workspace de la sesion activa, bloqueando Path Traversal, rutas absolutas arbitrarias y enlaces simbolicos o puntos de reanalisis.
- **Proteccion contra XSS en reportes:** los valores ingresados por el usuario se escapan con `html/template` al generar reportes HTML, el backend responde con `Content-Security-Policy: sandbox` y el frontend renderiza cada reporte en un `iframe` con `sandbox=""` (sin `allow-scripts` ni `allow-same-origin`).
- **Aislamiento y cuotas de sesiones:** los identificadores de sesion se generan con 192 bits de entropia (`crypto/rand`), las peticiones protegidas validan `X-Session-ID` y cada workspace aplica limites de discos, almacenamiento total y expiracion por inactividad sin eliminar workspaces con operaciones activas.
- **Endurecimiento HTTP y contenedores:** CORS por lista blanca configurable, limite de tamano de cuerpo (`MAX_REQUEST_BODY_BYTES`), sanitizacion de contrasenas (`-pass`) y rutas internas en respuestas HTTP, contenedores ejecutados con usuarios no-root, sistema de archivos raiz de solo lectura (`read_only: true`) y `cap_drop: [ALL]`.

### Limitaciones conocidas

- **Alcance del sistema de archivos:** implementa un subconjunto educativo de EXT2 (sin journaling EXT3/EXT4, sin enlaces simbolicos internos ni gestion avanzada de permisos POSIX o bloques indirectos mas alla de lo implementado en el motor).
- **Sesiones efimeras:** las sesiones, discos virtuales y reportes se almacenan temporalmente (en `tmpfs` bajo Docker o en `WORKSPACES_DIR` en local) y se eliminan al expirar o al reiniciar el contenedor.
- **Modelo de autenticacion:** el aislamiento web se basa en tokens de sesion temporales (`X-Session-ID`) pensados para demostracion individual, no en un sistema multiusuario persistente con cuentas registradas.
- **Sin terminacion TLS integrada:** la configuracion de Docker Compose expone HTTP unicamente en `127.0.0.1:3000`. Para cualquier despliegue publico se debe colocar detras de un proxy inverso con HTTPS/TLS y ajustar `ALLOWED_ORIGINS`.

---

## Estructura del repositorio

```text
go-ext2-simulator/
├── .github/
│   └── workflows/
│       └── ci.yml                 # Pipeline CI (backend, frontend y Docker Compose)
├── backend/
│   ├── commands/                  # Implementacion de comandos EXT2, reportes, seguridad y pruebas
│   ├── structs/                   # Estructuras binarias (MBR, EBR, Superbloque, Inodos, Bloques)
│   ├── Dockerfile                 # Compilacion multi-stage del backend (usuario no-root)
│   ├── go.mod                     # Modulo Go 1.24.10 sin dependencias externas
│   ├── main.go                    # Servidor HTTP, middleware de seguridad y modo CLI
│   └── workspace_manager.go       # Gestion de sesiones, aislamiento, cuotas y expiracion
├── docs/
│   └── images/                    # Capturas reales optimizadas de la aplicacion
├── examples/
│   ├── README.md                  # Documentacion de scripts de demostracion
│   ├── basic-demo.smia            # Ejemplo basico de ciclo EXT2
│   ├── partitions-demo.smia       # Ejemplo de particiones primarias, extendidas y logicas
│   └── reports-demo.smia          # Ejemplo de generacion de reportes HTML y TXT
├── frontend/
│   ├── src/
│   │   ├── components/            # Dashboard, Terminal, Discos virtuales, Reportes, Header, Sidebar
│   │   ├── data/                  # Definiciones de demostraciones interactivas
│   │   ├── services/              # Cliente HTTP de la API y gestion de X-Session-ID
│   │   ├── types/                 # Tipos TypeScript y utilidades de formato
│   │   └── utils/                 # Validacion de seguridad para carga de demostraciones
│   ├── Dockerfile                 # Compilacion multi-stage con Node 22 y Nginx Alpine
│   ├── nginx.conf                 # Configuracion SPA, proxy inverso /api/ y cabeceras HTTP
│   └── package.json               # Dependencias y scripts de Vite, TypeScript y ESLint
├── manuales/                      # Documentacion tecnica y de usuario original del simulador
├── .dockerignore                  # Exclusiones de contexto para compilacion de imagenes
├── .env.example                   # Plantilla de variables de entorno para Docker Compose
├── compose.yaml                   # Orquestacion de frontend y backend con red interna y tmpfs
└── README.md                      # Documentacion principal del proyecto
```
