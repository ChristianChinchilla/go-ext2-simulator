# Scripts de demostracion de ExtreamFS

Este directorio contiene tres scripts `.smia` listos para explorar el simulador de discos virtuales y sistemas de archivos EXT2 utilizando exclusivamente comandos soportados y datos ficticios.

## Requisitos generales

- Los scripts precargados utilizan nombres e identificadores fijos (`VDIC-A` y `271A`), por lo que en la interfaz web solo se ejecutan sobre espacios de trabajo nuevos y vacios para evitar alterar o reformatear recursos existentes.
- Si la sesion activa ya tiene discos o reportes, el selector de demostraciones ofrece iniciar una nueva sesion aislada sin eliminar ni modificar la sesion anterior.
- Ninguno de los scripts elimina discos (`rmdisk`) ni utiliza banderas de sobrescritura forzada (`-f` / `-overwrite`).
- Todos los scripts operan por debajo de los limites predeterminados de cada espacio de trabajo (`MAX_DISKS_PER_SESSION=5` y `MAX_WORKSPACE_STORAGE_BYTES=50 MB`).

## Ejemplos incluidos

### 1. `basic-demo.smia`

- **Proposito:** recorrer el ciclo basico de un sistema de archivos EXT2 desde la creacion del disco hasta la lectura de archivos.
- **Operaciones:** crea un disco virtual de 4 MB (`VDIC-A.mia`), agrega una particion primaria (`Sistema`, 2 MB), la monta (`271A`), la formatea en EXT2 (`full`), inicia sesion con `root`, crea un grupo (`equipo`) y un usuario ficticio (`ana`), crea `/docs/notas/guia.txt` (48 bytes), lee su contenido con `cat` y cierra sesion con `logout`.
- **Resultados esperados:**
  - 1 disco virtual (`VDIC-A.mia`, 4.00 MB total, 2.00 MB ocupados).
  - 1 particion primaria montada (`271A`) sin sesion EXT2 bloqueando un desmontaje posterior.
  - Archivo `/docs/notas/guia.txt` legible mediante `cat`.

### 2. `partitions-demo.smia`

- **Proposito:** demostrar el particionamiento avanzado con MBR, particiones primarias, particion extendida y cadena de EBRs con multiples particiones logicas.
- **Operaciones:** crea un disco de 6 MB (`VDIC-A.mia`), crea dos primarias (`Primaria1` y `Primaria2` de 1 MB cada una con ajustes `FF` y `BF`), una extendida (`Extendida1`, 3 MB, `WF`) y tres logicas (`LogicaA` 512 KB, `LogicaB` 768 KB, `LogicaC` 512 KB), monta ambas primarias (`271A` y `272A`) y genera los reportes `particiones_disk.html` y `particiones_mbr.html`.
- **Resultados esperados:**
  - 1 disco virtual (`VDIC-A.mia`, 6.00 MB total, 5.00 MB ocupados sin doble conteo de las logicas, 1.00 MB libre fuera de la extendida).
  - 6 particiones totales (`2P / 1E / 3L`) y 2 montadas (`271A`, `272A`).
  - 2 reportes HTML (`particiones_disk.html` y `particiones_mbr.html`).

### 3. `reports-demo.smia`

- **Proposito:** generar y visualizar reportes visuales HTML y reportes en texto plano TXT a partir de un sistema de archivos EXT2 poblado.
- **Operaciones:** crea un disco de 5 MB (`VDIC-A.mia`) con una primaria (`Principal`, 2 MB), una extendida (`Contenedor`, 2 MB) y una logica (`DatosLog`, 512 KB), monta y formatea `Principal`, crea `/proyectos/web/index.txt` (64 bytes) y `/proyectos/resumen.txt` (32 bytes), genera seis reportes (`disk`, `sb`, `tree`, `ls`, `file` y `bm_inode`) y cierra sesion.
- **Resultados esperados:**
  - 1 disco virtual (`VDIC-A.mia`, 5.00 MB total, 4.00 MB ocupados).
  - 3 particiones (`1P / 1E / 1L`), 1 montada (`271A`).
  - 6 reportes listos en el visor y disponibles para descarga (`4 HTML` y `2 TXT`).

## Uso

- **Desde la interfaz web:** en el Dashboard pulsa **Cargar demostracion**, elige un ejemplo para cargarlo en el editor de la Terminal, revisa los comandos y pulsa **Ejecutar**.
- **Desde la terminal CLI:** ejecuta el backend en modo CLI y pasa el script por entrada estandar o copia sus comandos linea por linea.
