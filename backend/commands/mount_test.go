package commands

import (
	"backend/structs"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMountPreservesLetterPerDiskAcrossInterleavedMounts(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	// crear dos discos virtuales y particiones primarias en cada uno
	ExecuteMkdisk(5, "M", "FF")
	ExecuteMkdisk(5, "M", "FF")

	ExecuteFdisk(1, "M", "VDIC-A", "P", "FF", "PartA1")
	ExecuteFdisk(1, "M", "VDIC-A", "P", "FF", "PartA2")
	ExecuteFdisk(1, "M", "VDIC-A", "P", "FF", "PartA3")

	ExecuteFdisk(1, "M", "VDIC-B", "P", "FF", "PartB1")
	ExecuteFdisk(1, "M", "VDIC-B", "P", "FF", "PartB2")

	// montar de forma intercalada entre ambos discos
	ExecuteMount("VDIC-A", "PartA1")
	ExecuteMount("VDIC-B", "PartB1")
	ExecuteMount("VDIC-A", "PartA2")
	ExecuteMount("VDIC-B", "PartB2")
	ExecuteMount("VDIC-A", "PartA3")

	expectedIDs := []struct {
		disk string
		name string
		id   string
	}{
		{"VDIC-A.mia", "PartA1", "271A"},
		{"VDIC-B.mia", "PartB1", "271B"},
		{"VDIC-A.mia", "PartA2", "272A"},
		{"VDIC-B.mia", "PartB2", "272B"},
		{"VDIC-A.mia", "PartA3", "273A"},
	}

	if len(mountedPartitions) != len(expectedIDs) {
		t.Fatalf("se esperaban %d particiones montadas, se obtuvieron %d", len(expectedIDs), len(mountedPartitions))
	}

	seenIDs := make(map[string]bool)
	for i, exp := range expectedIDs {
		got := mountedPartitions[i]
		if got.ID != exp.id {
			t.Errorf("indice %d (%s:%s): esperado ID %q, obtenido %q", i, exp.disk, exp.name, exp.id, got.ID)
		}
		if seenIDs[got.ID] {
			t.Errorf("identificador duplicado detectado: %q", got.ID)
		}
		seenIDs[got.ID] = true
	}

	// verificar tambien que el MBR de VDIC-A almaceno los IDs correctos
	file, err := os.Open(filepath.Join(DisksDirectory, "VDIC-A.mia"))
	if err != nil {
		t.Fatalf("error abriendo VDIC-A.mia: %v", err)
	}
	defer file.Close()

	var mbr structs.MBR
	if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
		t.Fatalf("error leyendo MBR de VDIC-A.mia: %v", err)
	}

	expectedMBR := map[string]string{
		"PartA1": "271A",
		"PartA2": "272A",
		"PartA3": "273A",
	}
	for _, p := range mbr.Mbr_partitions {
		if p.Part_status == '0' {
			continue
		}
		pName := strings.TrimSpace(strings.TrimRight(string(p.Part_name[:]), "\x00"))
		pID := strings.TrimSpace(strings.TrimRight(string(p.Part_id[:]), "\x00"))
		if want, ok := expectedMBR[pName]; ok && pID != want {
			t.Errorf("MBR de %s: esperado Part_id %q, obtenido %q", pName, want, pID)
		}
	}
}

func TestMountRejectsDuplicateAndCaseInsensitiveRemount(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	ExecuteMkdisk(5, "M", "FF")
	ExecuteFdisk(1, "M", "VDIC-A", "P", "FF", "Part1")
	ExecuteFdisk(1, "M", "VDIC-A", "P", "FF", "Part2")

	ExecuteMount("VDIC-A", "Part1")
	ExecuteMount("VDIC-A", "Part1")
	ExecuteMount("vdic-a", "part1")

	if len(mountedPartitions) != 1 {
		t.Fatalf("no debe duplicarse el montaje de una particion ya montada: total=%d", len(mountedPartitions))
	}

	// el siguiente montaje en el mismo disco debe continuar en 272A sin saltos
	ExecuteMount("VDIC-A", "Part2")
	if len(mountedPartitions) != 2 {
		t.Fatalf("se esperaban 2 particiones montadas, se obtuvieron %d", len(mountedPartitions))
	}
	if mountedPartitions[1].ID != "272A" {
		t.Fatalf("esperado ID '272A' tras rechazar remonte duplicado, obtenido %q", mountedPartitions[1].ID)
	}
}
