package commands

import (
	"backend/structs"
	"os"
	"strings"
)

const (
	PermRead  byte = 4
	PermWrite byte = 2
	PermExec  byte = 1
)

// representacion canonica en digitos ASCII ('0'-'7') para I_perm
var (
	DefaultRootDirPerm  = [3]byte{'7', '5', '5'}
	DefaultUsersPerm    = [3]byte{'6', '0', '0'}
	DefaultStandardPerm = [3]byte{'6', '6', '4'}
)

// decodifica un digito de permiso almacenado como ASCII ('0'-'7') o entero heredado (0-7)
func decodePermDigit(b byte) byte {
	if b >= '0' && b <= '7' {
		return b - '0'
	}
	if b <= 7 {
		return b
	}
	return 0
}

// verifica si una ruta corresponde al archivo protegido de usuarios y credenciales
func isProtectedSystemFile(filePath string) bool {
	cleaned := strings.TrimSpace(filePath)
	cleaned = strings.Trim(cleaned, "\"'")
	cleaned = strings.TrimLeft(cleaned, "/")
	return strings.EqualFold(cleaned, "users.txt")
}

// evalua permisos estilo UNIX (propietario, grupo, otros) para un inodo y usuario dado
func hasInodePermission(file *os.File, superblock *structs.SuperBloque, inode *structs.Inodos, username string, requiredBit byte) (bool, error) {
	if username == "root" {
		return true, nil
	}

	userInfo, err := getUserInfo(file, superblock, username)
	if err != nil {
		return false, err
	}

	var permIndex int
	if userInfo.UID == inode.I_uid {
		permIndex = 0
	} else if userInfo.GID == inode.I_gid {
		permIndex = 1
	} else {
		permIndex = 2
	}

	digit := decodePermDigit(inode.I_perm[permIndex])
	return (digit & requiredBit) != 0, nil
}
