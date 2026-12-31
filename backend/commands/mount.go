package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// estructura para manejar particiones montadas en memoria
type MountedPartition struct {
	ID   string
	Path string
	Name string
	Size int64
}

// variable global para almacenar particiones montadas simulando ram
var mountedPartitions []MountedPartition
var diskCounters = make(map[string]int)
var diskLetters = make(map[string]byte)

// accesores de estado de montajes que respetan el espacio de trabajo activo o el estado CLI
func currentMountedPartitions() []MountedPartition {
	if activeRuntime != nil {
		return activeRuntime.MountedPartitions
	}
	return mountedPartitions
}

func appendMountedPartition(mp MountedPartition) {
	if activeRuntime != nil {
		activeRuntime.MountedPartitions = append(activeRuntime.MountedPartitions, mp)
		return
	}
	mountedPartitions = append(mountedPartitions, mp)
}

func removeMountedPartitionByID(id string) bool {
	if activeRuntime != nil {
		for i, mp := range activeRuntime.MountedPartitions {
			if mp.ID == id {
				activeRuntime.MountedPartitions = append(activeRuntime.MountedPartitions[:i], activeRuntime.MountedPartitions[i+1:]...)
				return true
			}
		}
		return false
	}
	for i, mp := range mountedPartitions {
		if mp.ID == id {
			mountedPartitions = append(mountedPartitions[:i], mountedPartitions[i+1:]...)
			return true
		}
	}
	return false
}

func currentDiskCounters() map[string]int {
	if activeRuntime != nil {
		if activeRuntime.DiskCounters == nil {
			activeRuntime.DiskCounters = make(map[string]int)
		}
		return activeRuntime.DiskCounters
	}
	return diskCounters
}

func currentDiskLetters() map[string]byte {
	if activeRuntime != nil {
		if activeRuntime.DiskLetters == nil {
			activeRuntime.DiskLetters = make(map[string]byte)
		}
		return activeRuntime.DiskLetters
	}
	return diskLetters
}

func ExecuteMount(diskName string, name string) {
	_ = RunMount(GetOutputWriter(), diskName, name)
}

func RunMount(w io.Writer, diskName string, name string) error {
	return WithOutputWriter(w, func() error {
		if name == "" {
			err := fmt.Errorf("el parametro -name es obligatorio para mount")
			outPrintf("Error: %v.\n", err)
			return err
		}
		safeDiskName, fullPath, err := resolveSafeDiskPath(diskName)
		if err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}
		diskName = safeDiskName

		//verificar que el archivo existe
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			errMsg := fmt.Errorf("el disco '%s' no existe en el directorio de discos", diskName)
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		//abrir el archivo del disco en modo lectura escritura
		file, err := os.OpenFile(fullPath, os.O_RDWR, 0644)
		if err != nil {
			errMsg := fmt.Errorf("no se pudo abrir el disco '%s'", diskName)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}
		defer file.Close()

		//leer el mbr
		var mbr structs.MBR
		if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al leer el MBR: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		//buscar la particion por nombre
		var foundPartition *structs.Partition
		var foundPartitionName string
		var partitionIndex int = -1

		for i, partition := range mbr.Mbr_partitions {
			if partition.Part_status != '0' {
				partitionNameBytes := partition.Part_name[:]
				nullIndex := len(partitionNameBytes)
				for j, b := range partitionNameBytes {
					if b == 0 {
						nullIndex = j
						break
					}
				}
				partitionName := strings.TrimSpace(string(partitionNameBytes[:nullIndex]))

				if strings.EqualFold(partitionName, name) || partitionName == name {
					if partition.Part_type == 'P' {
						partitionCopy := partition
						foundPartition = &partitionCopy
						foundPartitionName = partitionName
						partitionIndex = i
						break
					} else {
						errMsg := fmt.Errorf("solo se pueden montar particiones primarias; la particion '%s' es de tipo '%c'", name, partition.Part_type)
						outPrintf("Error: %v.\n", errMsg)
						return errMsg
					}
				}
			}
		}

		if foundPartition == nil {
			errMsg := fmt.Errorf("no se encontro la particion '%s' en el disco '%s'", name, diskName)
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		//normalizar clave de disco para asociar letra y contador de forma consistente
		diskKey := normalizeDiskKey(fullPath)

		//verificar si la particion ya esta montada (insensible a mayusculas)
		for _, mounted := range currentMountedPartitions() {
			if normalizeDiskKey(mounted.Path) == diskKey && strings.EqualFold(mounted.Name, foundPartitionName) {
				errMsg := fmt.Errorf("la particion '%s' del disco '%s' ya esta montada con ID '%s'", foundPartitionName, diskName, mounted.ID)
				outPrintf("Error: %v.\n", errMsg)
				return errMsg
			}
		}

		//generar el id y correlativo evitando duplicados
		id, err := generatePartitionID(diskKey)
		if err != nil {
			errMsg := fmt.Errorf("error al generar ID de montaje: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}
		correlativo := generateCorrelativo()

		//actualizar la particion en el mbr del disco
		mbr.Mbr_partitions[partitionIndex].Part_correlative = int64(correlativo)
		copy(mbr.Mbr_partitions[partitionIndex].Part_id[:], []byte(id))

		//escribir el mbr actualizado de vuelta al disco
		file.Seek(0, 0)
		if err := binary.Write(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al actualizar el MBR: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		//crear la entrada de particion montada
		mountedPartition := MountedPartition{
			ID:   id,
			Path: fullPath,
			Name: foundPartitionName,
			Size: foundPartition.Part_s,
		}

		//agregar a la lista de particiones montadas del espacio de trabajo activo
		appendMountedPartition(mountedPartition)

		//mostrar mensaje de exito
		outPrintf("Particion '%s' montada exitosamente.\n", foundPartitionName)
		outPrintf("   Disco: %s\n", diskName)
		outPrintf("   ID asignado: %s\n", id)
		outPrintf("   Correlativo: %d\n", correlativo)
		outPrintf("   Tamano: %d bytes\n", foundPartition.Part_s)
		return nil
	})
}

// generar correlativo secuencial
func generateCorrelativo() int {
	return len(currentMountedPartitions()) + 1
}

func normalizeDiskKey(diskPath string) string {
	return strings.ToLower(filepath.Clean(diskPath))
}

func generatePartitionID(diskKey string) (string, error) {
	//prefijo fijo del identificador de montaje
	idPrefix := "27"

	//obtener o asignar una letra unica y estable para este disco
	currentLetter, err := getLetterForDisk(diskKey)
	if err != nil {
		return "", err
	}

	//incrementar contador por disco asegurando que el ID no exista previamente
	counters := currentDiskCounters()
	partitionNumber := counters[diskKey] + 1
	id := fmt.Sprintf("%s%d%c", idPrefix, partitionNumber, currentLetter)
	for GetMountedPartition(id) != nil {
		partitionNumber++
		id = fmt.Sprintf("%s%d%c", idPrefix, partitionNumber, currentLetter)
	}

	counters[diskKey] = partitionNumber
	return id, nil
}

func getLetterForDisk(diskKey string) (byte, error) {
	lettersMap := currentDiskLetters()
	if letter, exists := lettersMap[diskKey]; exists {
		return letter, nil
	}

	letters := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if len(lettersMap) >= len(letters) {
		return 0, fmt.Errorf("se alcanzo el limite maximo de letras de montaje (A-Z)")
	}

	letter := letters[len(lettersMap)]
	lettersMap[diskKey] = letter
	return letter, nil
}

func ExecuteMounted() {
	_ = RunMounted(GetOutputWriter())
}

func RunMounted(w io.Writer) error {
	return WithOutputWriter(w, func() error {
		list := currentMountedPartitions()
		if len(list) == 0 {
			outPrintln("No hay particiones montadas.")
			return nil
		}

		outPrintln("Particiones montadas:")
		for _, mounted := range list {
			outPrintf("ID: %s\n", mounted.ID)
			outPrintf("Nombre: %s\n", mounted.Name)
			outPrintf("Ruta: %s\n", relativeDiskDisplayPath(mounted.Path))
			outPrintln("-------------------------")
		}
		return nil
	})
}

// funcion para obtener una particion montada por id
func GetMountedPartition(id string) *MountedPartition {
	list := currentMountedPartitions()
	for i, mounted := range list {
		if mounted.ID == id {
			return &list[i]
		}
	}
	return nil
}

// retorna los identificadores de particiones montadas que pertenecen al disco indicado
func GetMountedPartitionIDsByDisk(diskPath string) []string {
	targetKey := normalizeDiskKey(diskPath)
	var ids []string
	for _, mounted := range currentMountedPartitions() {
		if normalizeDiskKey(mounted.Path) == targetKey {
			ids = append(ids, mounted.ID)
		}
	}
	return ids
}
