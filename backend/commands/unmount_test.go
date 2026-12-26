package commands

import (
	"backend/structs"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnmountValidatesSessionUpdatesDiskMetadataAndAllowsRmdisk(t *testing.T) {
	t.Chdir(t.TempDir())
	ResetRuntimeState()
	t.Cleanup(ResetRuntimeState)

	var buf bytes.Buffer

	// desmontar un ID inexistente debe fallar
	if err := RunUnmount(&buf, "271A"); err == nil {
		t.Fatalf("se esperaba error al desmontar un ID no montado")
	}

	if err := RunMkdisk(&buf, 2, "M", "FF"); err != nil {
		t.Fatalf("mkdisk fallo: %v", err)
	}
	if err := RunFdisk(&buf, 1, "M", "VDIC-A", "P", "FF", "Part1"); err != nil {
		t.Fatalf("fdisk fallo: %v", err)
	}
	if err := RunMount(&buf, "VDIC-A", "Part1"); err != nil {
		t.Fatalf("mount fallo: %v", err)
	}
	if err := RunMkfs(&buf, "271A", "full"); err != nil {
		t.Fatalf("mkfs fallo: %v", err)
	}
	if err := RunLogin(&buf, "root", "123", "271A"); err != nil {
		t.Fatalf("login fallo: %v", err)
	}

	// mientras exista sesion EXT2 activa en 271A, unmount debe rechazarse
	activeErr := RunUnmount(&buf, "271A")
	if activeErr == nil || !strings.Contains(activeErr.Error(), "logout") {
		t.Fatalf("unmount debio rechazarse mientras existe sesion activa, obtenido: %v", activeErr)
	}
	if GetMountedPartition("271A") == nil {
		t.Fatalf("la particion 271A no debio desmontarse tras el rechazo")
	}

	// cerrar sesion y desmontar correctamente
	if err := RunLogout(&buf); err != nil {
		t.Fatalf("logout fallo: %v", err)
	}
	buf.Reset()
	if err := RunUnmount(&buf, "271A"); err != nil {
		t.Fatalf("unmount tras logout fallo: %v", err)
	}
	if GetMountedPartition("271A") != nil {
		t.Fatalf("271A aun aparece en particiones montadas tras unmount")
	}

	// comprobar que MBR limpio correlativo e ID y superbloque actualizo S_umtime
	diskPath := filepath.Join(DisksDirectory, "VDIC-A.mia")
	diskFile, err := os.Open(diskPath)
	if err != nil {
		t.Fatalf("no se pudo abrir disco tras unmount: %v", err)
	}
	var mbr structs.MBR
	if err := binary.Read(diskFile, binary.LittleEndian, &mbr); err != nil {
		diskFile.Close()
		t.Fatalf("no se pudo leer MBR: %v", err)
	}
	part := mbr.Mbr_partitions[0]
	if part.Part_correlative != 0 {
		diskFile.Close()
		t.Fatalf("Part_correlative debio quedar en 0 tras unmount, obtenido %d", part.Part_correlative)
	}
	if strings.TrimRight(string(part.Part_id[:]), "\x00") != "" {
		diskFile.Close()
		t.Fatalf("Part_id debio limpiarse tras unmount, obtenido %q", string(part.Part_id[:]))
	}
	if _, err := diskFile.Seek(part.Part_start, 0); err != nil {
		diskFile.Close()
		t.Fatalf("error posicionando superbloque: %v", err)
	}
	var sb structs.SuperBloque
	if err := binary.Read(diskFile, binary.LittleEndian, &sb); err != nil {
		diskFile.Close()
		t.Fatalf("error leyendo superbloque: %v", err)
	}
	diskFile.Close()
	if sb.S_magic != 0xEF53 || sb.S_umtime <= 0 {
		t.Fatalf("superbloque invalido o S_umtime no actualizado tras unmount: magic=%x umtime=%d", sb.S_magic, sb.S_umtime)
	}

	// volver a desmontar el mismo ID debe fallar
	if err := RunUnmount(&buf, "271A"); err == nil {
		t.Fatalf("segundo unmount sobre 271A debio fallar")
	}

	// volver a montar debe asignar un nuevo ID valido y luego desmontar permite rmdisk
	if err := RunMount(&buf, "VDIC-A", "Part1"); err != nil {
		t.Fatalf("remontaje de Part1 fallo: %v", err)
	}
	remounted := currentMountedPartitions()
	if len(remounted) != 1 || remounted[0].ID != "272A" {
		t.Fatalf("se esperaba ID 272A al remontar en el mismo disco, obtenido: %+v", remounted)
	}
	if err := RunUnmount(&buf, "272A"); err != nil {
		t.Fatalf("unmount de 272A fallo: %v", err)
	}
	if err := RunRmdisk(&buf, "VDIC-A"); err != nil {
		t.Fatalf("rmdisk debio permitirse tras desmontar todas las particiones: %v", err)
	}
}
