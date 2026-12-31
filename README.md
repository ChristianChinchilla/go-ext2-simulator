# ExtreamFS

Simulador web y de línea de comandos para discos virtuales, particionamiento MBR/EBR y sistemas de archivos EXT2, desarrollado con un motor binario en Go y una interfaz administrativa en React y TypeScript.

![Go](https://img.shields.io/badge/Go-1.24-00ADD8?style=flat-square&logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-2563EB?style=flat-square&logo=react&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-5.8-3178C6?style=flat-square&logo=typescript&logoColor=white)
![Vite](https://img.shields.io/badge/Vite-7-646CFF?style=flat-square&logo=vite&logoColor=white)
![Nginx](https://img.shields.io/badge/Nginx-Alpine-009639?style=flat-square&logo=nginx&logoColor=white)
![Docker Compose](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white)

![Dashboard de ExtreamFS](docs/images/dashboard.png)

## Descripción y objetivo

ExtreamFS modela a nivel binario el ciclo completo de almacenamiento de un sistema de archivos EXT2 sobre archivos de disco virtual (`.mia`): creación de discos, escritura de registros MBR y EBR, asignación de particiones primarias, extendidas y lógicas, formateo de superbloque, bitmaps, inodos y bloques de datos, gestión de usuarios y permisos, y generación de reportes estructurales.

El objetivo del proyecto es ofrecer una herramienta visual, reproducible y segura para estudiar e inspeccionar estructuras internas de sistemas de archivos sin depender de imágenes de disco del sistema anfitrión ni de privilegios de administrador.

> **Alcance educativo:** ExtreamFS es un simulador educativo de EXT2 orientado a aprendizaje, pruebas y demostración técnica. No constituye una implementación completa del controlador EXT2 del kernel Linux ni está diseñado para almacenamiento productivo.

---

## Características principales

- **Simulación de sistemas de archivos EXT2:** inicialización y mantenimiento binario del superbloque, bitmaps de inodos y bloques, tabla de inodos, bloques de carpeta y bloques de archivo, junto con validación de permisos por propietario, grupo y otros usuarios.
- **Administración de discos virtuales:** creación de discos `.mia` con estrategias de ajuste (`FF`, `BF`, `WF`), lectura directa de estructuras binarias para calcular capacidades reales y protección en `rmdisk` para impedir la eliminación de discos con particiones montadas.
- **Particiones primarias, extendidas y lógicas:** gestión de hasta cuatro entradas en el MBR y cadenas enlazadas de EBR dentro de particiones extendidas, validando límites de capacidad sin doble contabilización del espacio ocupado.
- **Gestión de usuarios, grupos, archivos y directorios:** soporte para autenticación EXT2 (`login`, `logout`), creación de grupos y usuarios (`mkgrp`, `mkusr`), creación recursiva de directorios y archivos (`mkdir`, `mkfile`), confirmación explícita contra sobrescrituras accidentales y lectura de archivos (`cat`) con protección de `users.txt`.
- **Terminal interactiva y modo CLI:** editor de comandos con numeración de líneas, carga de archivos `.smia` y consola de salida detallada en la interfaz web, manteniendo compatibilidad con la ejecución directa por línea de comandos.
- **Montaje y desmontaje de particiones:** asignación consistente de identificadores por disco y partición mediante `mount`, listado con `mounted` y desmontaje controlado con `unmount` (bloqueado si existe una sesión EXT2 activa sobre la partición).
- **Generación y visualización de reportes:** generación de 10 reportes (`mbr`, `disk`, `inode`, `block`, `bm_inode`, `bm_block`, `tree`, `sb`, `file` y `ls`) en formatos HTML y TXT, con visor integrado aislado en `iframe sandbox`, controles de zoom y descarga directa.
- **Sesiones aisladas:** cada cliente opera sobre un espacio de trabajo independiente identificado por `X-Session-ID`, con directorios separados para discos, reportes y archivos, cuotas de almacenamiento y limpieza automática por inactividad.
- **Demostraciones interactivas:** tres scripts `.smia` precargados y seleccionables desde el Dashboard para revisar y ejecutar flujos completos; si el espacio de trabajo ya contiene recursos, la aplicación ofrece iniciar una sesión aislada sin alterar la anterior.

---

## Stack tecnológico

| Capa | Tecnología | Uso en el proyecto |
| --- | --- | --- |
| Backend | Go `1.24.10` (biblioteca estándar) | Motor binario EXT2, parser de comandos, API HTTP y gestor de workspaces sin dependencias externas |
| Frontend | React `19.1`, TypeScript `5.8`, Vite `7` | Aplicación SPA con Dashboard, Terminal, Administrador de discos y Visor de reportes |
| Calidad frontend | ESLint `9`, `tsc -b` | Verificación de tipos y reglas de estilo en el cliente |
| Servidor web y proxy | Nginx (imagen `nginx:1.27-alpine`) | Entrega de artefactos estáticos y proxy inverso `/api/*` hacia el backend |
| Contenerización | Docker y Docker Compose | Compilación multi-stage, red interna aislada, contenedores `read_only` y usuarios no-root |
| Integración continua | GitHub Actions (`.github/workflows/ci.yml`) | Pipeline de pruebas Go, detector `-race`, lint/build frontend y pruebas con Docker Compose |

---

## Arquitectura

En el despliegue con Docker Compose, el navegador se comunica exclusivamente con Nginx en `127.0.0.1:3000`. Nginx sirve la interfaz compilada y reenvía las peticiones `/api/*` hacia el servicio `backend` dentro de la red interna `extreamfs_internal`, manteniendo el puerto `8080` del backend inaccesible desde el exterior. El backend aísla cada sesión HTTP en un espacio de trabajo temporal propio dentro de `tmpfs`.

```mermaid
flowchart LR
    User["Navegador web"] -->|"HTTP 127.0.0.1:3000"| Nginx["Frontend Nginx (SPA + Proxy /api)"]
    Nginx -->|"Red interna /api/* + X-Session-ID"| API["Backend Go (API HTTP)"]
    CLI["Terminal local (modo CLI)"] --> Engine

    subgraph Backend["Servicio Backend (Go)"]
        API --> WM["WorkspaceManager (sesiones, cuotas, expiración)"]
        WM --> Engine["Motor EXT2 (MBR, EBR, Superbloque, Inodos, Bloques, Reportes)"]
    end

    Engine -->|"Aislamiento por sesión"| WS["Workspaces temporales en tmpfs (disks, reports, content)"]
```

### Endpoints principales de la API

| Método | Ruta (vía proxy `/api`) | Cabecera requerida | Descripción |
| --- | --- | --- | --- |
| `GET` | `/api/health` | Ninguna | Estado del backend y verificación de disponibilidad |
| `POST` | `/api/session` | Ninguna | Crea una sesión aislada y devuelve `sessionId` y cuotas |
| `GET` | `/api/session` | `X-Session-ID` | Valida una sesión existente y devuelve sus metadatos |
| `DELETE` | `/api/session` | `X-Session-ID` | Cierra la sesión y libera su espacio de trabajo |
| `POST` | `/api/execute` | `X-Session-ID` | Ejecuta un comando EXT2 en el espacio de trabajo activo |
| `GET` | `/api/disks` | `X-Session-ID` | Lista discos virtuales, capacidades y particiones reales |
| `GET` | `/api/reports` | `X-Session-ID` | Lista los reportes generados en la sesión activa |
| `GET` | `/api/reports/{id}` | `X-Session-ID` | Devuelve el contenido de un reporte por identificador |
| `GET` | `/api/reports/{id}/download` | `X-Session-ID` | Descarga un reporte con `Content-Disposition: attachment` |

---

## Vistas de la aplicación

### Dashboard

Muestra métricas reales de la sesión activa (discos virtuales, particiones por tipo, capacidad ocupada y libre, reportes generados), acceso rápido a las demostraciones guiadas y el estado del espacio de trabajo.

![Dashboard de ExtreamFS](docs/images/dashboard.png)

### Terminal

Integra un editor con numeración de líneas y carga de scripts `.smia` junto a una consola oscura que registra comando por comando la salida y el estado de ejecución devuelto por el backend.

![Terminal interactiva de ExtreamFS](docs/images/terminal.png)

### Discos virtuales

Inspecciona directamente los archivos `.mia` de la sesión para representar proporcionalmente MBR, particiones primarias, extendidas, EBR, particiones lógicas y espacio libre, permitiendo montar y desmontar particiones desde la interfaz.

![Administrador visual de discos de ExtreamFS](docs/images/disks.png)

### Reportes

Lista y filtra los reportes HTML y TXT generados en la sesión. Los reportes HTML se renderizan dentro de un `iframe` con atributo `sandbox` estricto, controles de zoom y botón de descarga.

![Visor de reportes de ExtreamFS](docs/images/reports.png)

---

## Instalación y ejecución con Docker Compose

### Requisitos

- Docker Engine y Docker Compose v2.

### Pasos

1. Clonar el repositorio y entrar al directorio del proyecto:

```bash
git clone https://github.com/ChristianChinchilla/go-ext2-simulator.git
cd go-ext2-simulator
```

2. (Opcional) Crear un archivo `.env` a partir de `.env.example` para ajustar puerto, orígenes CORS o cuotas de sesión:

```bash
cp .env.example .env
```

3. Compilar las imágenes y levantar los servicios en segundo plano:

```bash
docker compose up -d --build
```

4. Verificar que ambos contenedores se encuentren saludables:

```bash
docker compose ps
```

5. Abrir la aplicación en el navegador:

```text
http://localhost:3000
```

6. Detener y eliminar los contenedores al finalizar:

```bash
docker compose down
```

> **Persistencia de sesiones:** en `compose.yaml`, el directorio de workspaces del backend utiliza `tmpfs` (almacenamiento temporal en memoria). Las sesiones, discos virtuales y reportes son temporales y no persisten tras reiniciar o recrear los contenedores.

---

## Instalación alternativa sin Docker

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

En una segunda terminal, desde la raíz del repositorio:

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

| Variable | Valor por defecto | Descripción |
| --- | --- | --- |
| `SERVER_HOST` | `127.0.0.1` (`0.0.0.0` en Docker) | Interfaz de escucha del servidor HTTP |
| `SERVER_PORT` | `8080` | Puerto interno del servidor HTTP |
| `WORKSPACES_DIR` | `./workspaces` | Directorio raíz para espacios de trabajo de sesiones |
| `ALLOWED_ORIGINS` | `localhost:5173,3000` | Lista blanca de orígenes CORS separados por coma |
| `MAX_REQUEST_BODY_BYTES` | `65536` | Tamaño máximo permitido por petición HTTP (en bytes) |
| `MAX_ACTIVE_SESSIONS` | `25` | Número máximo de sesiones activas simultáneas |
| `MAX_DISKS_PER_SESSION` | `5` | Cantidad máxima de discos virtuales por sesión |
| `MAX_WORKSPACE_STORAGE_BYTES` | `52428800` | Cuota máxima de almacenamiento por sesión (50 MB) |
| `SESSION_TTL_SECONDS` | `1800` | Tiempo de inactividad antes de expirar una sesión (30 min) |
| `SESSION_CLEANUP_INTERVAL_SECONDS` | `60` | Intervalo de limpieza automática de sesiones expiradas |

---

## Ejemplos de uso y scripts de demostración

El directorio [`examples/`](examples/README.md) incluye tres scripts `.smia` verificados que pueden cargarse directamente desde el botón **Cargar demostracion** del Dashboard o ejecutarse en la terminal:

| Script | Flujo demostrado | Resultado principal |
| --- | --- | --- |
| `examples/basic-demo.smia` | Ciclo básico EXT2: disco, partición primaria, montaje, formateo, grupo/usuario, archivo y lectura con `cat` | 1 disco (`4 MB`), 1 partición montada (`271A`) y `/docs/notas/guia.txt` legible |
| `examples/partitions-demo.smia` | Particionamiento avanzado: 2 primarias, 1 extendida y 3 lógicas con cadena EBR | 1 disco (`6 MB`), 6 particiones (`2P / 1E / 3L`), 2 montadas y 2 reportes HTML |
| `examples/reports-demo.smia` | Sistema de archivos poblado con reportes visuales HTML y de texto TXT | 1 disco (`5 MB`), 3 particiones (`1P / 1E / 1L`) y 6 reportes (`4 HTML`, `2 TXT`) |

### Comandos soportados

| Categoría | Comandos |
| --- | --- |
| Discos y particiones | `mkdisk`, `rmdisk`, `fdisk`, `mount`, `mounted`, `unmount` |
| Sistema de archivos EXT2 | `mkfs`, `mkdir`, `mkfile`, `cat` |
| Usuarios y grupos | `login`, `logout`, `mkgrp`, `mkusr` |
| Reportes (`rep -name=...`) | `mbr`, `disk`, `inode`, `block`, `bm_inode`, `bm_block`, `tree`, `sb`, `file`, `ls` |

Ejemplo mínimo de sesión en la terminal:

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

## Pruebas automatizadas y calidad del código

### Backend (Go)

Ejecución de la suite completa en Linux `amd64`:

```bash
cd backend
go vet ./...
go test -v -count=1 -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -race -count=1 ./...
go build ./...
```

Resultados verificados localmente en entorno Linux `amd64` (contenedor `golang:1.24-bookworm`, Go `1.24.13`):

- **Pruebas unitarias y de integración:** `46` pruebas ejecutadas, `46` exitosas, `0` fallos, `0` omisiones (incluyendo validación de enlaces simbólicos, seguridad de rutas, escape XSS en reportes HTML, aislamiento y concurrencia de sesiones, `unmount` y API de discos/reportes).
- **Detector de condiciones de carrera (`go test -race -count=1 ./...`):** aprobado sin carreras detectadas.
- **Cobertura de sentencias (`go tool cover -func=coverage.out`):** `64.2%` en dicho entorno Linux `amd64`.
- **Nota sobre Windows 32 bits (`windows/386`):** en entornos Windows de 32 bits sin privilegios de creación de enlaces simbólicos, `TestSecurityRejectsSymlinksAndReparsePoints` se omite automáticamente (45 exitosas, 1 omitida) y el flag `-race` no está soportado por el toolchain en arquitecturas de 32 bits.

### Frontend (React + TypeScript)

```bash
cd frontend
npm ci
npm run lint
npm run build
```

Validado localmente en Linux `amd64` (`node:22-alpine`) y en Windows: `eslint` sin errores ni advertencias y compilación TypeScript + Vite exitosa tanto para desarrollo local como con `VITE_BACKEND_URL=/api`.

### Integración continua

El repositorio define el workflow [`.github/workflows/ci.yml`](.github/workflows/ci.yml) con tres jobs (`backend`, `frontend` y `docker-integration`). Sus comprobaciones fueron reproducidas y validadas localmente en contenedores Linux `amd64`. Validación remota de CI pendiente.

---

## Seguridad y limitaciones conocidas

### Controles de seguridad implementados

- **Confinamiento de rutas:** todas las operaciones sobre archivos (`mkdisk`, `rmdisk`, `fdisk`, `mkfile`, `rep`) validan rutas canónicas dentro del workspace de la sesión activa, bloqueando Path Traversal, rutas absolutas arbitrarias y enlaces simbólicos o puntos de reanálisis.
- **Protección contra XSS en reportes:** los valores ingresados por el usuario se escapan con `html/template` al generar reportes HTML, el backend responde con `Content-Security-Policy: sandbox` y el frontend renderiza cada reporte en un `iframe` con `sandbox=""` (sin `allow-scripts` ni `allow-same-origin`).
- **Aislamiento y cuotas de sesiones:** los identificadores de sesión se generan con 192 bits de entropía (`crypto/rand`), las peticiones protegidas validan `X-Session-ID` y cada workspace aplica límites de discos, almacenamiento total y expiración por inactividad sin eliminar workspaces con operaciones activas.
- **Endurecimiento HTTP y contenedores:** CORS por lista blanca configurable, límite de tamaño de cuerpo (`MAX_REQUEST_BODY_BYTES`), sanitización de contraseñas (`-pass`) y rutas internas en respuestas HTTP, contenedores ejecutados con usuarios no-root, sistema de archivos raíz de solo lectura (`read_only: true`) y `cap_drop: [ALL]`.

### Limitaciones conocidas

- **Alcance del sistema de archivos:** implementa un subconjunto educativo de EXT2 (sin journaling EXT3/EXT4, sin enlaces simbólicos internos ni gestión avanzada de permisos POSIX o bloques indirectos más allá de lo implementado en el motor).
- **Sesiones efímeras:** las sesiones, discos virtuales y reportes se almacenan temporalmente (en `tmpfs` bajo Docker o en `WORKSPACES_DIR` en local) y se eliminan al expirar o al reiniciar el contenedor.
- **Modelo de autenticación:** el aislamiento web se basa en tokens de sesión temporales (`X-Session-ID`) pensados para demostración individual, no en un sistema multiusuario persistente con cuentas registradas.
- **Sin terminación TLS integrada:** la configuración de Docker Compose expone HTTP únicamente en `127.0.0.1:3000`. Para cualquier despliegue público se debe colocar detrás de un proxy inverso con HTTPS/TLS y ajustar `ALLOWED_ORIGINS`.

---

## Estructura del repositorio

```text
go-ext2-simulator/
├── .github/
│   └── workflows/
│       └── ci.yml                 # Pipeline CI (backend, frontend y Docker Compose)
├── backend/
│   ├── commands/                  # Implementación de comandos EXT2, reportes, seguridad y pruebas
│   ├── structs/                   # Estructuras binarias (MBR, EBR, Superbloque, Inodos, Bloques)
│   ├── Dockerfile                 # Compilación multi-stage del backend (usuario no-root)
│   ├── go.mod                     # Módulo Go 1.24.10 sin dependencias externas
│   ├── main.go                    # Servidor HTTP, middleware de seguridad y modo CLI
│   └── workspace_manager.go       # Gestión de sesiones, aislamiento, cuotas y expiración
├── docs/
│   └── images/                    # Capturas reales optimizadas de la aplicación
├── examples/
│   ├── README.md                  # Documentación de scripts de demostración
│   ├── basic-demo.smia            # Ejemplo básico de ciclo EXT2
│   ├── partitions-demo.smia       # Ejemplo de particiones primarias, extendidas y lógicas
│   └── reports-demo.smia          # Ejemplo de generación de reportes HTML y TXT
├── frontend/
│   ├── src/
│   │   ├── components/            # Dashboard, Terminal, Discos virtuales, Reportes, Header, Sidebar
│   │   ├── data/                  # Definiciones de demostraciones interactivas
│   │   ├── services/              # Cliente HTTP de la API y gestión de X-Session-ID
│   │   ├── types/                 # Tipos TypeScript y utilidades de formato
│   │   └── utils/                 # Validación de seguridad para carga de demostraciones
│   ├── Dockerfile                 # Compilación multi-stage con Node 22 y Nginx Alpine
│   ├── nginx.conf                 # Configuración SPA, proxy inverso /api/ y cabeceras HTTP
│   └── package.json               # Dependencias y scripts de Vite, TypeScript y ESLint
├── manuales/                      # Documentación técnica y de usuario original del simulador
├── .dockerignore                  # Exclusiones de contexto para compilación de imágenes
├── .env.example                   # Plantilla de variables de entorno para Docker Compose
├── compose.yaml                   # Orquestación de frontend y backend con red interna y tmpfs
└── README.md                      # Documentación principal del proyecto
```
