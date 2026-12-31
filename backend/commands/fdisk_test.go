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

func readDiskMBRAndEBRsForTest(t *testing.T, diskFile string) (structs.MBR, []structs.EBR) {
	t.Helper()
	file, err := os.Open(diskFile)
	if err != nil {
		t.Fatalf("error abriendo disco %s: %v", diskFile, err)
	}
	defer file.Close()

	var mbr structs.MBR
	if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
		t.Fatalf("error leyendo MBR: %v", err)
	}

	ext := findExtendedPartition(&mbr)
	if ext == nil {
		t.Fatalf("no se encontro particion extendida en MBR")
	}

	var logicals []structs.EBR
	pos := ext.Part_start
	for pos >= 0 {
		if _, err := file.Seek(pos, 0); err != nil {
			t.Fatalf("error buscando EBR en %d: %v", pos, err)
		}
		var ebr structs.EBR
		if err := binary.Read(file, binary.LittleEndian, &ebr); err != nil {
			t.Fatalf("error leyendo EBR en %d: %v", pos, err)
		}
		if ebr.PartMount != 0 {
			logicals = append(logicals, ebr)
		}
		if ebr.PartNext == -1 {
			break
		}
		pos = ebr.PartNext
	}

	return mbr, logicals
}

func TestFdiskLogicalPartitionCumulativeCapacityAndDiskUnchanged(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	ExecuteMkdisk(5, "M", "FF")
	ExecuteFdisk(1, "M", "VDIC-A", "E", "FF", "Ext1")
	ExecuteFdisk(700, "K", "VDIC-A", "L", "FF", "Log1")

	diskPath := filepath.Join(DisksDirectory, "VDIC-A.mia")
	beforeBytes, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("error leyendo disco antes del desbordamiento: %v", err)
	}

	// intentar crear una segunda particion logica de 700 KB dentro de una extendida de 1 MB
	ExecuteFdisk(700, "K", "VDIC-A", "L", "FF", "Log2")

	afterBytes, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("error leyendo disco despues del rechazo: %v", err)
	}

	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("el disco virtual fue alterado pese a que la particion logica excedia la capacidad")
	}

	_, logicals := readDiskMBRAndEBRsForTest(t, diskPath)
	if len(logicals) != 1 {
		t.Fatalf("se esperaba 1 particion logica valida, se encontraron %d", len(logicals))
	}
	gotName := strings.TrimSpace(strings.TrimRight(string(logicals[0].PartName[:]), "\x00"))
	if gotName != "Log1" || logicals[0].PartNext != -1 {
		t.Fatalf("cadena EBR inconsistente tras rechazo: nombre=%q next=%d", gotName, logicals[0].PartNext)
	}
}

func TestFdiskLogicalPartitionAccountsForEBRSpace(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	ExecuteMkdisk(2, "M", "FF")
	// crear extendida de 100 KB (102400 bytes)
	ExecuteFdisk(100, "K", "VDIC-A", "E", "FF", "Ext1")

	diskPath := filepath.Join(DisksDirectory, "VDIC-A.mia")
	ebrSize := int64(binary.Size(structs.EBR{}))
	extTotal := int64(100 * 1024)
	maxLogicalPayload := extTotal - extendedHeaderReserve - ebrSize

	// 1. intentar usar todo el espacio sin descontar el EBR debe rechazarse sin alterar el disco
	beforeReject, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("error leyendo disco: %v", err)
	}
	ExecuteFdisk(maxLogicalPayload+1, "B", "VDIC-A", "L", "FF", "LogTooBig")
	afterReject, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("error leyendo disco: %v", err)
	}
	if !bytes.Equal(beforeReject, afterReject) {
		t.Fatalf("una operacion rechazada por espacio de EBR no debe modificar el disco")
	}

	// 2. crear la particion logica con el maximo exacto disponible (incluyendo EBR) debe funcionar
	ExecuteFdisk(maxLogicalPayload, "B", "VDIC-A", "L", "FF", "LogExact")
	mbr, logicals := readDiskMBRAndEBRsForTest(t, diskPath)
	if len(logicals) != 1 {
		t.Fatalf("se esperaba 1 particion logica exacta, se encontraron %d", len(logicals))
	}

	ext := findExtendedPartition(&mbr)
	extEnd := ext.Part_start + ext.Part_s
	logicalEnd := logicals[0].PartStart + logicals[0].PartS
	if logicalEnd != extEnd {
		t.Fatalf("limite de particion logica inesperado: fin=%d, finExtendida=%d", logicalEnd, extEnd)
	}

	// 3. intentar crear 1 byte adicional debe rechazarse y dejar el disco intacto
	beforeFull, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("error leyendo disco: %v", err)
	}
	ExecuteFdisk(1, "B", "VDIC-A", "L", "FF", "LogExtra")
	afterFull, err := os.ReadFile(diskPath)
	if err != nil {
		t.Fatalf("error leyendo disco: %v", err)
	}
	if !bytes.Equal(beforeFull, afterFull) {
		t.Fatalf("el disco fue modificado al rechazar una particion adicional sobre extendida llena")
	}
}
