package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

func ExecuteUnmount(id string) {
	_ = RunUnmount(GetOutputWriter(), id)
}

func RunUnmount(w io.Writer, id string) error {
	return WithOutputWriter(w, func() error {
		cleanID := strings.TrimSpace(id)
		if cleanID == "" {
			err := fmt.Errorf("el parametro -id es obligatorio para unmount")
			outPrintf("Error: %v.\n", err)
			return err
		}

		mounted := GetMountedPartition(cleanID)
		if mounted == nil {
			err := fmt.Errorf("no se encontro ninguna particion montada con ID '%s'", cleanID)
			outPrintf("Error: %v.\n", err)
			return err
		}

		// impedir desmontaje si existe una sesion EXT2 activa asociada a esta particion
		if session := GetCurrentSession(); session != nil && session.PartitionID == mounted.ID {
			err := fmt.Errorf("no se puede desmontar la particion '%s' porque tiene una sesion activa del usuario '%s'; ejecute 'logout' primero", mounted.ID, session.User)
			outPrintf("Error: %v.\n", err)
			return err
		}

		// abrir el disco para limpiar los metadatos de montaje en MBR y actualizar S_umtime si aplica
		file, err := os.OpenFile(mounted.Path, os.O_RDWR, 0644)
		if err != nil {
			errMsg := fmt.Errorf("no se pudo abrir el disco de la particion '%s'", mounted.ID)
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}
		defer file.Close()

		var mbr structs.MBR
		if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al leer el MBR del disco")
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		partitionIndex := -1
		for i, partition := range mbr.Mbr_partitions {
			if partition.Part_status != '0' && partition.Part_status != 0 {
				partName := strings.TrimSpace(strings.TrimRight(string(partition.Part_name[:]), "\x00"))
				if strings.EqualFold(partName, mounted.Name) {
					partitionIndex = i
					break
				}
			}
		}

		if partitionIndex == -1 {
			errMsg := fmt.Errorf("la particion '%s' ya no existe en el MBR del disco", mounted.Name)
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		// limpiar correlativo e ID de montaje en el MBR
		partStart := mbr.Mbr_partitions[partitionIndex].Part_start
		partSize := mbr.Mbr_partitions[partitionIndex].Part_s
		mbr.Mbr_partitions[partitionIndex].Part_correlative = 0
		for j := range mbr.Mbr_partitions[partitionIndex].Part_id {
			mbr.Mbr_partitions[partitionIndex].Part_id[j] = 0
		}

		if _, err := file.Seek(0, 0); err != nil {
			errMsg := fmt.Errorf("error posicionando inicio del MBR")
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}
		if err := binary.Write(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al actualizar el MBR durante unmount")
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		// si la particion esta formateada en EXT2, actualizar S_umtime en el superbloque
		sbSize := int64(binary.Size(structs.SuperBloque{}))
		if partStart >= 512 && partSize >= sbSize {
			if _, seekErr := file.Seek(partStart, 0); seekErr == nil {
				var sb structs.SuperBloque
				if readErr := binary.Read(file, binary.LittleEndian, &sb); readErr == nil && sb.S_magic == 0xEF53 {
					sb.S_umtime = time.Now().Unix()
					if _, seekErr2 := file.Seek(partStart, 0); seekErr2 == nil {
						_ = binary.Write(file, binary.LittleEndian, &sb)
					}
				}
			}
		}

		mountedName := mounted.Name
		diskDisplay := relativeDiskDisplayPath(mounted.Path)
		removeMountedPartitionByID(cleanID)

		outPrintf("Particion '%s' desmontada exitosamente.\n", mountedName)
		outPrintf("   ID liberado: %s\n", cleanID)
		outPrintf("   Disco: %s\n", diskDisplay)
		return nil
	})
}
