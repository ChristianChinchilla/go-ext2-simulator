package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRmdiskRejectsDiskWithMountedPartitionsAndPreservesFiles(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	// crear un segundo disco sin particiones montadas
	ExecuteMkdisk(2, "M", "FF")
	ExecuteFdisk(1, "M", "VDIC-B", "P", "FF", "PartB1")

	mountedDiskPath := filepath.Join(DisksDirectory, "VDIC-A.mia")
	unmountedDiskPath := filepath.Join(DisksDirectory, "VDIC-B.mia")

	beforeBytes, err := os.ReadFile(mountedDiskPath)
	if err != nil {
		t.Fatalf("error leyendo disco montado antes de rmdisk: %v", err)
	}

	// intentar eliminar disco montado (en mayusculas y minusculas) debe fallar
	if err := ExecuteRmdiskWithResult("VDIC-A"); err == nil {
		t.Fatalf("rmdisk debio rechazar la eliminacion de un disco con particiones montadas")
	} else if !strings.Contains(err.Error(), partitionID) {
		t.Fatalf("el error debe mencionar el ID montado %s, obtenido: %v", partitionID, err)
	}

	if err := ExecuteRmdiskWithResult("vdic-a.mia"); err == nil {
		t.Fatalf("rmdisk debio rechazar tambien variantes en minusculas del disco montado")
	}

	// verificar que el disco montado sigue existiendo y no fue alterado byte a byte
	afterBytes, err := os.ReadFile(mountedDiskPath)
	if err != nil {
		t.Fatalf("el disco montado debio seguir existiendo tras el rechazo: %v", err)
	}
	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("el disco montado fue alterado tras una operacion rmdisk rechazada")
	}

	// verificar que el montaje y la sesion activa siguen consistentes
	if GetMountedPartition(partitionID) == nil {
		t.Fatalf("la particion montada %s no debe perderse tras un rechazo de rmdisk", partitionID)
	}
	session := GetCurrentSession()
	if session == nil || session.PartitionID != partitionID {
		t.Fatalf("la sesion activa debe permanecer consistente tras rechazar rmdisk")
	}

	// verificar que el disco no montado (VDIC-B) si puede eliminarse sin afectar VDIC-A
	if err := ExecuteRmdiskWithResult("VDIC-B"); err != nil {
		t.Fatalf("rmdisk debio permitir eliminar disco sin particiones montadas: %v", err)
	}
	if _, err := os.Stat(unmountedDiskPath); !os.IsNotExist(err) {
		t.Fatalf("el disco no montado VDIC-B.mia debio ser eliminado")
	}
}
