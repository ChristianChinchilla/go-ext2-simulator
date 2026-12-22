package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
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

func ExecuteMount(diskName string, name string) {
	if name == "" {
		fmt.Println("Error: el parámetro -name es obligatorio para mount.")
		return
	}
	//asegurar que el nombre tiene extension .mia
	if !strings.HasSuffix(strings.ToLower(diskName), ".mia") {
		diskName += ".mia"
	}

	//buscar el disco dentro del directorio de discos
	fullPath := filepath.Join(DisksDirectory, diskName)

	//verificar que el archivo existe
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		fmt.Printf("Error: El disco '%s' no existe en el directorio de discos.\n", diskName)
		return
	}

	//abrir el archivo del disco en modo lectura escritura
	file, err := os.OpenFile(fullPath, os.O_RDWR, 0644)
	if err != nil {
		fmt.Printf("Error al abrir el archivo: %v\n", err)
		return
	}
	defer file.Close()

	//leer el mbr
	var mbr structs.MBR
	if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
		fmt.Printf("Error al leer el MBR: %v\n", err)
		return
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
					fmt.Printf("Error: Solo se pueden montar particiones primarias. La partición '%s' es de tipo '%c'.\n", name, partition.Part_type)
					return
				}
			}
		}
	}

	if foundPartition == nil {
		fmt.Printf("Error: No se encontró la partición '%s' en el disco '%s'.\n", name, diskName)
		return
	}

	//normalizar clave de disco para asociar letra y contador de forma consistente
	diskKey := normalizeDiskKey(fullPath)

	//verificar si la particion ya esta montada (insensible a mayusculas)
	for _, mounted := range mountedPartitions {
		if normalizeDiskKey(mounted.Path) == diskKey && strings.EqualFold(mounted.Name, foundPartitionName) {
			fmt.Printf("Error: La particion '%s' del disco '%s' ya esta montada con ID '%s'.\n", foundPartitionName, diskName, mounted.ID)
			return
		}
	}

	//generar el id y correlativo evitando duplicados
	id, err := generatePartitionID(diskKey)
	if err != nil {
		fmt.Printf("Error al generar ID de montaje: %v\n", err)
		return
	}
	correlativo := generateCorrelativo()

	//actualizar la particion en el mbr del disco
	mbr.Mbr_partitions[partitionIndex].Part_correlative = int64(correlativo)
	copy(mbr.Mbr_partitions[partitionIndex].Part_id[:], []byte(id))

	//escribir el mbr actualizado de vuelta al disco
	file.Seek(0, 0)
	if err := binary.Write(file, binary.LittleEndian, &mbr); err != nil {
		fmt.Printf("Error al actualizar el MBR: %v\n", err)
		return
	}

	//crear la entrada de particion montada
	mountedPartition := MountedPartition{
		ID:   id,
		Path: fullPath,
		Name: foundPartitionName,
		Size: foundPartition.Part_s,
	}

	//agregar a la lista de particiones montadas
	mountedPartitions = append(mountedPartitions, mountedPartition)

	//mostrar mensaje de exito
	fmt.Printf("Partición '%s' montada exitosamente.\n", name)
	fmt.Printf("   Disco: %s\n", diskName)
	fmt.Printf("   ID asignado: %s\n", id)
	fmt.Printf("   Correlativo: %d\n", correlativo)
	fmt.Printf("   Tamaño: %d bytes\n", foundPartition.Part_s)
}

// generar correlativo secuencial
func generateCorrelativo() int {
	return len(mountedPartitions) + 1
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
	partitionNumber := diskCounters[diskKey] + 1
	id := fmt.Sprintf("%s%d%c", idPrefix, partitionNumber, currentLetter)
	for GetMountedPartition(id) != nil {
		partitionNumber++
		id = fmt.Sprintf("%s%d%c", idPrefix, partitionNumber, currentLetter)
	}

	diskCounters[diskKey] = partitionNumber
	return id, nil
}

func getLetterForDisk(diskKey string) (byte, error) {
	if letter, exists := diskLetters[diskKey]; exists {
		return letter, nil
	}

	letters := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if len(diskLetters) >= len(letters) {
		return 0, fmt.Errorf("se alcanzo el limite maximo de letras de montaje (A-Z)")
	}

	letter := letters[len(diskLetters)]
	diskLetters[diskKey] = letter
	return letter, nil
}

func ExecuteMounted() {
	if len(mountedPartitions) == 0 {
		fmt.Println("No hay particiones montadas.")
		return
	}

	fmt.Println("Particiones montadas:")
	for _, mounted := range mountedPartitions {
		fmt.Printf("ID: %s\n", mounted.ID)
		fmt.Printf("Nombre: %s\n", mounted.Name)
		fmt.Printf("Ruta: %s\n", mounted.Path)
		fmt.Println("-------------------------")
	}
}

// funcion para obtener una particion montada por id
func GetMountedPartition(id string) *MountedPartition {
	for i, mounted := range mountedPartitions {
		if mounted.ID == id {
			return &mountedPartitions[i]
		}
	}
	return nil
}

// retorna los identificadores de particiones montadas que pertenecen al disco indicado
func GetMountedPartitionIDsByDisk(diskPath string) []string {
	targetKey := normalizeDiskKey(diskPath)
	var ids []string
	for _, mounted := range mountedPartitions {
		if normalizeDiskKey(mounted.Path) == targetKey {
			ids = append(ids, mounted.ID)
		}
	}
	return ids
}
