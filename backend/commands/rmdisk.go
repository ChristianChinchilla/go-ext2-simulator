package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func ExecuteRmdisk(diskName string) {
	_ = ExecuteRmdiskWithResult(diskName)
}

func ExecuteRmdiskWithResult(diskName string) error {
	//asegurar que el nombre tenga la extension .mia
	if !strings.HasSuffix(strings.ToLower(diskName), ".mia") {
		diskName += ".mia"
	}

	//construir la ruta completa usando el directorio de discos
	fullPath := filepath.Join(DisksDirectory, diskName)

	//verificar que el archivo existe antes de eliminarlo
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		errMsg := fmt.Errorf("el archivo '%s' no existe", diskName)
		fmt.Printf("Error: %v.\n", errMsg)
		return errMsg
	}

	//impedir eliminacion si el disco tiene particiones montadas o sesion activa asociada
	mountedIDs := GetMountedPartitionIDsByDisk(fullPath)
	if len(mountedIDs) > 0 {
		session := GetCurrentSession()
		hasActiveSession := false
		if session != nil {
			for _, id := range mountedIDs {
				if session.PartitionID == id {
					hasActiveSession = true
					break
				}
			}
		}

		var errMsg error
		if hasActiveSession {
			errMsg = fmt.Errorf("no se puede eliminar el disco '%s' porque tiene particiones montadas (%s) y una sesion activa", diskName, strings.Join(mountedIDs, ", "))
		} else {
			errMsg = fmt.Errorf("no se puede eliminar el disco '%s' porque tiene particiones montadas (%s)", diskName, strings.Join(mountedIDs, ", "))
		}
		fmt.Printf("Error: %v.\n", errMsg)
		return errMsg
	}

	if err := os.Remove(fullPath); err != nil {
		errMsg := fmt.Errorf("error al eliminar el archivo: %v", err)
		fmt.Printf("Error: %v\n", errMsg)
		return errMsg
	}

	fmt.Printf("Disco eliminado exitosamente: '%s'.\n", diskName)
	return nil
}
