package commands

import (
	"backend/structs"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

func resetGlobalStateForTest() {
	mountedPartitions = nil
	diskCounters = make(map[string]int)
	diskLetters = make(map[string]byte)
	currentSession = nil
}

func setupFormattedEXT2Disk(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	ExecuteMkdisk(5, "M", "FF")
	ExecuteFdisk(2, "M", "VDIC-A", "P", "FF", "Part1")
	ExecuteMount("VDIC-A", "Part1")

	if len(mountedPartitions) != 1 {
		t.Fatalf("se esperaba 1 particion montada, se obtuvieron %d", len(mountedPartitions))
	}

	partitionID := mountedPartitions[0].ID
	ExecuteMkfs(partitionID, "full")
	ExecuteLogin("root", "123", partitionID)

	if GetCurrentSession() == nil {
		t.Fatalf("no se pudo iniciar sesion con root en la particion %s", partitionID)
	}

	return partitionID
}

func readVirtualFileForTest(t *testing.T, partitionID string, filePath string) string {
	t.Helper()
	mounted := GetMountedPartition(partitionID)
	if mounted == nil {
		t.Fatalf("particion montada %s no encontrada", partitionID)
	}

	file, err := os.OpenFile(mounted.Path, os.O_RDONLY, 0644)
	if err != nil {
		t.Fatalf("error al abrir disco virtual: %v", err)
	}
	defer file.Close()

	_, sb, err := getPartitionAndSuperblock(file, mounted)
	if err != nil {
		t.Fatalf("error al leer superbloque: %v", err)
	}

	parsed := parsePath(filePath)
	if parsed == nil {
		t.Fatalf("ruta invalida: %s", filePath)
	}

	exists, inodeIdx, err := checkFileExists(file, sb, parsed)
	if err != nil || !exists {
		t.Fatalf("archivo %s no existe (err=%v)", filePath, err)
	}

	inodePosition := sb.S_inode_start + (inodeIdx * sb.S_inode_s)
	if _, err := file.Seek(inodePosition, 0); err != nil {
		t.Fatalf("error al posicionar inodo: %v", err)
	}

	var fileInode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &fileInode); err != nil {
		t.Fatalf("error al leer inodo: %v", err)
	}

	content, err := readFileContentMultiBlock(file, sb, &fileInode)
	if err != nil {
		t.Fatalf("error al leer contenido de %s: %v", filePath, err)
	}

	return content
}

func TestMkfileOverwriteNonInteractiveRequiresConfirmation(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	err := ExecuteMkfileWithOptions("/nota.txt", false, 10, "", MkfileOptions{
		Interactive: false,
	})
	if err != nil {
		t.Fatalf("error creando archivo inicial: %v", err)
	}

	// intentar sobrescribir en modo no interactivo sin -f debe fallar sin bloquear
	err = ExecuteMkfileWithOptions("/nota.txt", false, 20, "", MkfileOptions{
		Interactive: false,
		Force:       false,
	})
	if err == nil {
		t.Fatalf("se esperaba error al intentar sobrescribir sin confirmacion explicita")
	}
	if !strings.Contains(err.Error(), "-f") {
		t.Fatalf("se esperaba indicacion de -f en el error, se obtuvo: %v", err)
	}

	// verificar que el contenido original no fue alterado
	content := readVirtualFileForTest(t, partitionID, "/nota.txt")
	if content != "0123456789" {
		t.Fatalf("contenido original alterado: esperado '0123456789', obtenido %q", content)
	}
}

func TestMkfileOverwriteWithForceUpdatesContent(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	if err := ExecuteMkfileWithOptions("/nota.txt", false, 10, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("error creando archivo inicial: %v", err)
	}

	if err := ExecuteMkfileWithOptions("/nota.txt", false, 18, "", MkfileOptions{
		Interactive: false,
		Force:       true,
	}); err != nil {
		t.Fatalf("error al sobrescribir con confirmacion explicita: %v", err)
	}

	content := readVirtualFileForTest(t, partitionID, "/nota.txt")
	expected := "012345678901234567"
	if content != expected {
		t.Fatalf("contenido sobrescrito incorrecto: esperado %q, obtenido %q", expected, content)
	}
}

func TestMkfileOverwriteInteractiveCLI(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	if err := ExecuteMkfileWithOptions("/cli.txt", false, 8, "", MkfileOptions{Interactive: true}); err != nil {
		t.Fatalf("error creando archivo inicial: %v", err)
	}

	// cancelar sobrescritura en CLI conserva el archivo original
	err := ExecuteMkfileWithOptions("/cli.txt", false, 15, "", MkfileOptions{
		Interactive: true,
		Input:       strings.NewReader("n\n"),
	})
	if err == nil {
		t.Fatalf("se esperaba cancelacion cuando el usuario responde 'n'")
	}
	if got := readVirtualFileForTest(t, partitionID, "/cli.txt"); got != "01234567" {
		t.Fatalf("el archivo no debio cambiar tras cancelar: obtenido %q", got)
	}

	// confirmar sobrescritura en CLI actualiza el archivo
	err = ExecuteMkfileWithOptions("/cli.txt", false, 14, "", MkfileOptions{
		Interactive: true,
		Input:       strings.NewReader("s\n"),
	})
	if err != nil {
		t.Fatalf("error al confirmar sobrescritura en CLI: %v", err)
	}
	if got := readVirtualFileForTest(t, partitionID, "/cli.txt"); got != "01234567890123" {
		t.Fatalf("contenido actualizado incorrecto en CLI: obtenido %q", got)
	}
}
