package commands

import (
	"fmt"
	"io"
	"os"
	"strings"
)

func ExecuteRmdisk(diskName string) {
	_ = RunRmdisk(GetOutputWriter(), diskName)
}

func ExecuteRmdiskWithResult(diskName string) error {
	return RunRmdisk(GetOutputWriter(), diskName)
}

func RunRmdisk(w io.Writer, diskName string) error {
	return WithOutputWriter(w, func() error {
		safeDiskName, fullPath, err := resolveSafeDiskPath(diskName)
		if err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}
		diskName = safeDiskName

		//verificar que el archivo existe antes de eliminarlo
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			errMsg := fmt.Errorf("el archivo '%s' no existe", diskName)
			outPrintf("Error: %v.\n", errMsg)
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
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		if err := os.Remove(fullPath); err != nil {
			errMsg := fmt.Errorf("no se pudo eliminar el disco '%s'", diskName)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		outPrintf("Disco eliminado exitosamente: '%s'.\n", diskName)
		return nil
	})
}
