package commands

import (
	"backend/structs"
	"encoding/binary"
	"os"
	"strings"
	"testing"
)

func readInodeAtPathForTest(t *testing.T, partitionID, targetPath string) (int64, structs.Inodos) {
	t.Helper()
	mounted := GetMountedPartition(partitionID)
	if mounted == nil {
		t.Fatalf("particion %s no encontrada", partitionID)
	}

	file, err := os.OpenFile(mounted.Path, os.O_RDONLY, 0644)
	if err != nil {
		t.Fatalf("error abriendo disco: %v", err)
	}
	defer file.Close()

	_, sb, err := getPartitionAndSuperblock(file, mounted)
	if err != nil {
		t.Fatalf("error leyendo superbloque: %v", err)
	}

	var inodeIdx int64
	if targetPath == "/" {
		inodeIdx = 0
	} else {
		inodeIdx, err = findFileAtPath(file, sb, targetPath)
		if err != nil {
			t.Fatalf("no se encontro %s: %v", targetPath, err)
		}
	}

	pos := sb.S_inode_start + (inodeIdx * sb.S_inode_s)
	if _, err := file.Seek(pos, 0); err != nil {
		t.Fatalf("error posicionando inodo: %v", err)
	}
	var inode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &inode); err != nil {
		t.Fatalf("error leyendo inodo: %v", err)
	}
	return inodeIdx, inode
}

func updateInodeForTest(t *testing.T, partitionID string, inodeIdx int64, mutate func(*structs.Inodos)) {
	t.Helper()
	mounted := GetMountedPartition(partitionID)
	file, err := os.OpenFile(mounted.Path, os.O_RDWR, 0644)
	if err != nil {
		t.Fatalf("error abriendo disco: %v", err)
	}
	defer file.Close()

	_, sb, err := getPartitionAndSuperblock(file, mounted)
	if err != nil {
		t.Fatalf("error leyendo superbloque: %v", err)
	}

	pos := sb.S_inode_start + (inodeIdx * sb.S_inode_s)
	if _, err := file.Seek(pos, 0); err != nil {
		t.Fatalf("error posicionando inodo: %v", err)
	}
	var inode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &inode); err != nil {
		t.Fatalf("error leyendo inodo: %v", err)
	}

	mutate(&inode)

	if _, err := file.Seek(pos, 0); err != nil {
		t.Fatalf("error reposicionando inodo: %v", err)
	}
	if err := binary.Write(file, binary.LittleEndian, &inode); err != nil {
		t.Fatalf("error escribiendo inodo: %v", err)
	}
}

func TestPermissionsUnifiedASCIIAndUsersTxtProtected(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	ExecuteMkgrp("devs")
	ExecuteMkusr("alice", "pass1", "devs")
	ExecuteMkdir("/docs", false)
	if err := ExecuteMkfileWithOptions("/docs/guia.txt", false, 12, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("error creando /docs/guia.txt: %v", err)
	}

	_, rootInode := readInodeAtPathForTest(t, partitionID, "/")
	if rootInode.I_perm != DefaultRootDirPerm {
		t.Fatalf("permisos de raiz inesperados: %v", rootInode.I_perm)
	}

	usersIdx, usersInode := readInodeAtPathForTest(t, partitionID, "/users.txt")
	if usersInode.I_perm != DefaultUsersPerm {
		t.Fatalf("permisos de users.txt inesperados: esperado %v, obtenido %v", DefaultUsersPerm, usersInode.I_perm)
	}

	_, dirInode := readInodeAtPathForTest(t, partitionID, "/docs")
	if dirInode.I_perm != DefaultStandardPerm {
		t.Fatalf("permisos de /docs deben ser ASCII '6','6','4': obtenido %v", dirInode.I_perm)
	}

	_, fileInode := readInodeAtPathForTest(t, partitionID, "/docs/guia.txt")
	if fileInode.I_perm != DefaultStandardPerm {
		t.Fatalf("permisos de /docs/guia.txt deben ser ASCII '6','6','4': obtenido %v", fileInode.I_perm)
	}

	mounted := GetMountedPartition(partitionID)

	// root puede leer /users.txt
	if content, err := readFileFromEXT2WithPermissions(mounted, "/users.txt", "root"); err != nil || !strings.Contains(content, "alice") {
		t.Fatalf("root deberia poder leer /users.txt (err=%v)", err)
	}

	// usuario no autorizado no puede leer /users.txt
	if _, err := readFileFromEXT2WithPermissions(mounted, "/users.txt", "alice"); err == nil {
		t.Fatalf("alice no debe tener permiso de lectura sobre /users.txt")
	}

	// incluso si un disco heredado tuviera 644 en users.txt, se bloquea acceso no autorizado
	updateInodeForTest(t, partitionID, usersIdx, func(in *structs.Inodos) {
		in.I_perm = [3]byte{'6', '4', '4'}
	})
	if _, err := readFileFromEXT2WithPermissions(mounted, "/users.txt", "alice"); err == nil {
		t.Fatalf("alice no debe poder leer /users.txt ni siquiera en discos heredados con 644")
	}

	// alice si puede leer /docs/guia.txt porque tiene 664 (otros tienen lectura)
	if content, err := readFileFromEXT2WithPermissions(mounted, "/docs/guia.txt", "alice"); err != nil || content != "012345678901" {
		t.Fatalf("alice deberia poder leer /docs/guia.txt con permisos 664: err=%v content=%q", err, content)
	}
}

func TestPermissionsOwnerGroupOthersReadAndWrite(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	ExecuteMkgrp("devs")
	ExecuteMkgrp("ops")
	ExecuteMkusr("alice", "pass1", "devs")
	ExecuteMkusr("bob", "pass2", "devs")
	ExecuteMkusr("charlie", "pass3", "ops")

	// verificar que alice y bob tienen UIDs distintos dentro del mismo grupo
	mounted := GetMountedPartition(partitionID)
	diskFile, err := os.OpenFile(mounted.Path, os.O_RDONLY, 0644)
	if err != nil {
		t.Fatalf("error abriendo disco: %v", err)
	}
	_, sb, err := getPartitionAndSuperblock(diskFile, mounted)
	if err != nil {
		diskFile.Close()
		t.Fatalf("error leyendo superbloque: %v", err)
	}
	aliceInfo, err := getUserInfo(diskFile, sb, "alice")
	if err != nil {
		diskFile.Close()
		t.Fatalf("error obteniendo info de alice: %v", err)
	}
	bobInfo, err := getUserInfo(diskFile, sb, "bob")
	if err != nil {
		diskFile.Close()
		t.Fatalf("error obteniendo info de bob: %v", err)
	}
	diskFile.Close()

	if aliceInfo.UID == bobInfo.UID {
		t.Fatalf("alice y bob deben tener UIDs unicos, ambos tienen %d", aliceInfo.UID)
	}
	if aliceInfo.GID != bobInfo.GID {
		t.Fatalf("alice y bob deben compartir GID de 'devs': alice=%d bob=%d", aliceInfo.GID, bobInfo.GID)
	}

	// root crea /team y asigna propiedad a alice:devs con permisos 664 (rw-rw-r--)
	ExecuteMkdir("/team", false)
	teamIdx, _ := readInodeAtPathForTest(t, partitionID, "/team")
	updateInodeForTest(t, partitionID, teamIdx, func(in *structs.Inodos) {
		in.I_uid = aliceInfo.UID
		in.I_gid = aliceInfo.GID
		in.I_perm = [3]byte{'6', '6', '4'}
	})

	// alice (propietaria) crea /team/privado.txt y /team/grupo.txt
	ExecuteLogout()
	ExecuteLogin("alice", "pass1", partitionID)
	if err := ExecuteMkfileWithOptions("/team/privado.txt", false, 8, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("alice (propietaria) debe poder crear archivos en /team: %v", err)
	}
	if err := ExecuteMkfileWithOptions("/team/grupo.txt", false, 8, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("alice debe poder crear /team/grupo.txt: %v", err)
	}

	// ajustar permisos: privado.txt -> 600 (solo propietaria), grupo.txt -> 640 (propietaria + grupo)
	privIdx, _ := readInodeAtPathForTest(t, partitionID, "/team/privado.txt")
	updateInodeForTest(t, partitionID, privIdx, func(in *structs.Inodos) {
		in.I_perm = [3]byte{'6', '0', '0'}
	})
	grpIdx, _ := readInodeAtPathForTest(t, partitionID, "/team/grupo.txt")
	updateInodeForTest(t, partitionID, grpIdx, func(in *structs.Inodos) {
		in.I_perm = [3]byte{'6', '4', '0'}
	})

	// bob (mismo grupo devs): puede escribir en /team, leer grupo.txt, pero NO leer privado.txt
	ExecuteLogout()
	ExecuteLogin("bob", "pass2", partitionID)
	if err := ExecuteMkfileWithOptions("/team/bob.txt", false, 6, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("bob (mismo grupo con permiso 6) debe poder escribir en /team: %v", err)
	}
	if _, err := readFileFromEXT2WithPermissions(mounted, "/team/grupo.txt", "bob"); err != nil {
		t.Fatalf("bob (mismo grupo) debe poder leer /team/grupo.txt con 640: %v", err)
	}
	if _, err := readFileFromEXT2WithPermissions(mounted, "/team/privado.txt", "bob"); err == nil {
		t.Fatalf("bob NO debe poder leer /team/privado.txt con permisos 600")
	}

	// charlie (otro grupo ops): NO puede escribir en /team, NO puede leer grupo.txt ni privado.txt
	ExecuteLogout()
	ExecuteLogin("charlie", "pass3", partitionID)
	if err := ExecuteMkfileWithOptions("/team/charlie.txt", false, 6, "", MkfileOptions{Interactive: false}); err == nil {
		t.Fatalf("charlie (otros con permiso 4) NO debe poder escribir en /team")
	}
	if _, err := readFileFromEXT2WithPermissions(mounted, "/team/grupo.txt", "charlie"); err == nil {
		t.Fatalf("charlie (otros) NO debe poder leer /team/grupo.txt con permisos 640")
	}
	if _, err := readFileFromEXT2WithPermissions(mounted, "/team/privado.txt", "charlie"); err == nil {
		t.Fatalf("charlie (otros) NO debe poder leer /team/privado.txt con permisos 600")
	}
}

func TestPermissionsLegacyRawByteCompatibility(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	ExecuteMkgrp("devs")
	ExecuteMkgrp("ops")
	ExecuteMkusr("alice", "pass1", "devs")
	ExecuteMkusr("bob", "pass2", "devs")
	ExecuteMkusr("charlie", "pass3", "ops")

	if err := ExecuteMkfileWithOptions("/legacy.txt", false, 10, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("error creando /legacy.txt: %v", err)
	}

	mounted := GetMountedPartition(partitionID)
	diskFile, err := os.OpenFile(mounted.Path, os.O_RDONLY, 0644)
	if err != nil {
		t.Fatalf("error abriendo disco: %v", err)
	}
	_, sb, _ := getPartitionAndSuperblock(diskFile, mounted)
	aliceInfo, _ := getUserInfo(diskFile, sb, "alice")
	diskFile.Close()

	// simular un inodo de disco existente con bytes crudos {6, 4, 0} en vez de ASCII
	legacyIdx, _ := readInodeAtPathForTest(t, partitionID, "/legacy.txt")
	updateInodeForTest(t, partitionID, legacyIdx, func(in *structs.Inodos) {
		in.I_uid = aliceInfo.UID
		in.I_gid = aliceInfo.GID
		in.I_perm = [3]byte{6, 4, 0}
	})

	if _, err := readFileFromEXT2WithPermissions(mounted, "/legacy.txt", "alice"); err != nil {
		t.Fatalf("compatibilidad legacy: propietaria alice debe poder leer {6,4,0}: %v", err)
	}
	if _, err := readFileFromEXT2WithPermissions(mounted, "/legacy.txt", "bob"); err != nil {
		t.Fatalf("compatibilidad legacy: grupo bob debe poder leer {6,4,0}: %v", err)
	}
	if _, err := readFileFromEXT2WithPermissions(mounted, "/legacy.txt", "charlie"); err == nil {
		t.Fatalf("compatibilidad legacy: otros charlie NO debe poder leer {6,4,0}")
	}
}
