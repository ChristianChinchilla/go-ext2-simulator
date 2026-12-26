package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

func ExecuteMkdir(path string, parents bool) {
	_ = RunMkdir(GetOutputWriter(), path, parents)
}

func RunMkdir(w io.Writer, path string, parents bool) error {
	return WithOutputWriter(w, func() error {
		//verificar sesion activa
		if err := RequireActiveSessionErr(); err != nil {
			return err
		}

		//validar parametros obligatorios
		if path == "" {
			err := fmt.Errorf("el parametro -path es obligatorio para mkdir")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//obtener sesion actual
		session := GetCurrentSession()
		if session == nil {
			err := fmt.Errorf("no se pudo obtener la sesion actual")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//buscar la particion montada de la sesion
		mounted := GetMountedPartition(session.PartitionID)
		if mounted == nil {
			err := fmt.Errorf("no se encontro la particion montada con ID '%s'", session.PartitionID)
			outPrintf("Error: %v.\n", err)
			return err
		}

		//crear el directorio
		err := createDirectoryPath(mounted, path, parents, session)
		if err != nil {
			errMsg := fmt.Errorf("error al crear el directorio '%s': %v", path, err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		outPrintf("Directorio '%s' creado exitosamente.\n", path)
		return nil
	})
}

// crear directorio con todas las validaciones
func createDirectoryPath(mounted *MountedPartition, dirPath string, parents bool, session *Session) error {
	parsedPath := parsePath(dirPath)
	if parsedPath == nil {
		return fmt.Errorf("ruta inválida: %s", dirPath)
	}

	//validar que es una ruta absoluta
	if !parsedPath.IsAbsolute {
		return fmt.Errorf("la ruta debe ser absoluta: %s", dirPath)
	}

	//obtener informacion del sistema de archivos
	file, err := os.OpenFile(mounted.Path, os.O_RDWR, 0644)
	if err != nil {
		return fmt.Errorf("error al abrir el disco: %v", err)
	}
	defer file.Close()

	partition, superblock, err := getPartitionAndSuperblock(file, mounted)
	if err != nil {
		return err
	}

	//verificar si el directorio ya existe
	exists, err := checkDirectoryExists(file, superblock, parsedPath)
	if err != nil {
		return fmt.Errorf("error al verificar existencia del directorio: %v", err)
	}

	if exists {
		//el directorio ya existe no hacer nada
		outPrintf("El directorio '%s' ya existe.\n", dirPath)
		return nil
	}

	//asegurar que los directorios padre existen
	parentInode, err := ensureParentDirectoriesForMkdir(file, superblock, parsedPath, parents, session)
	if err != nil {
		_ = syncSuperblockWithBitmaps(file, partition.Part_start, superblock)
		return err
	}

	//verificar permisos de escritura en el directorio padre
	if session.User != "root" {
		hasPermission, err := checkWritePermissionForMkdir(file, superblock, parentInode, session)
		if err != nil {
			_ = syncSuperblockWithBitmaps(file, partition.Part_start, superblock)
			return fmt.Errorf("error al verificar permisos: %v", err)
		}
		if !hasPermission {
			_ = syncSuperblockWithBitmaps(file, partition.Part_start, superblock)
			return fmt.Errorf("sin permisos de escritura en el directorio padre")
		}
	}

	//crear el directorio final
	_, err = createDirectoryForMkdir(file, superblock, parentInode, parsedPath.FileName, session)
	if err != nil {
		_ = syncSuperblockWithBitmaps(file, partition.Part_start, superblock)
		return fmt.Errorf("error al crear directorio: %v", err)
	}

	//persistir contadores actualizados en el superbloque
	if err := syncSuperblockWithBitmaps(file, partition.Part_start, superblock); err != nil {
		return fmt.Errorf("error al sincronizar superbloque: %v", err)
	}

	return nil
}

// verificar si el directorio ya existe
func checkDirectoryExists(file *os.File, superblock *structs.SuperBloque, parsedPath *ParsedPath) (bool, error) {
	currentInodeIndex := int64(0)

	allDirs := append(parsedPath.Directories, parsedPath.FileName)

	for _, dirName := range allDirs {
		nextInode, err := findInodeInDirectory(file, superblock, currentInodeIndex, dirName)
		if err != nil {
			return false, nil
		}
		currentInodeIndex = nextInode
	}

	return true, nil
}

// asegurar que los directorios padre existen
func ensureParentDirectoriesForMkdir(file *os.File, superblock *structs.SuperBloque, parsedPath *ParsedPath, parents bool, session *Session) (int64, error) {
	currentInodeIndex := int64(0)

	for _, dirName := range parsedPath.Directories {
		nextInode, err := findInodeInDirectory(file, superblock, currentInodeIndex, dirName)
		if err != nil {
			if !parents {
				return -1, fmt.Errorf("el directorio padre '%s' no existe. Use -p para crear directorios padre", dirName)
			}
			if session.User != "root" {
				hasPermission, permErr := checkWritePermissionForMkdir(file, superblock, currentInodeIndex, session)
				if permErr != nil {
					return -1, fmt.Errorf("error al verificar permisos: %v", permErr)
				}
				if !hasPermission {
					return -1, fmt.Errorf("sin permisos de escritura para crear directorio padre '%s'", dirName)
				}
			}
			newDirInode, err := createDirectoryForMkdir(file, superblock, currentInodeIndex, dirName, session)
			if err != nil {
				return -1, fmt.Errorf("error al crear directorio padre '%s': %v", dirName, err)
			}

			currentInodeIndex = newDirInode
		} else {
			currentInodeIndex = nextInode
		}
	}

	return currentInodeIndex, nil
}

// crear un nuevo directorio
func createDirectoryForMkdir(file *os.File, superblock *structs.SuperBloque, parentInodeIndex int64, dirName string, session *Session) (int64, error) {
	if len(dirName) > 12 {
		return -1, fmt.Errorf("nombre del directorio demasiado largo: '%s' (máximo 12 caracteres)", dirName)
	}

	//buscar inodo libre
	newInodeIndex, err := findFreeInode(file, superblock)
	if err != nil {
		return -1, fmt.Errorf("no hay inodos libres: %v", err)
	}

	//buscar bloque libre
	newBlockIndex, err := findFreeBlock(file, superblock)
	if err != nil {
		return -1, fmt.Errorf("no hay bloques libres: %v", err)
	}

	//crear el inodo del directorio
	var newDirInode structs.Inodos
	newDirInode.I_uid = 1
	newDirInode.I_gid = 1
	newDirInode.I_s = int64(binary.Size(structs.BloqueCarpeta{}))
	newDirInode.I_type = '0'
	newDirInode.I_perm = DefaultStandardPerm

	currentTime := time.Now().Unix()
	newDirInode.I_atime = currentTime //tiempo de acceso
	newDirInode.I_ctime = currentTime //tiempo de creacion
	newDirInode.I_mtime = currentTime //tiempo de modificacion

	//configurar usuario y grupo segun la sesion
	if session.User != "root" {
		userInfo, err := getUserInfoForMkdir(file, superblock, session.User)
		if err == nil {
			newDirInode.I_uid = userInfo.UID
			newDirInode.I_gid = userInfo.GID
		}
	}

	//inicializar bloques
	for i := range newDirInode.I_block {
		newDirInode.I_block[i] = -1
	}
	newDirInode.I_block[0] = newBlockIndex

	//escribir el inodo
	inodePosition := superblock.S_inode_start + (newInodeIndex * superblock.S_inode_s)
	file.Seek(inodePosition, 0)
	if err := binary.Write(file, binary.LittleEndian, &newDirInode); err != nil {
		return -1, fmt.Errorf("error al escribir inodo del directorio: %v", err)
	}

	//crear el bloque del directorio con entradas punto y punto punto
	var dirBlock structs.BloqueCarpeta

	//inicializar todas las entradas como vacias
	for i := range dirBlock.BContent {
		dirBlock.BContent[i].BInodo = -1
		for j := range dirBlock.BContent[i].BName {
			dirBlock.BContent[i].BName[j] = 0
		}
	}

	//entrada punto
	copy(dirBlock.BContent[0].BName[:], []byte("."))
	dirBlock.BContent[0].BInodo = newInodeIndex

	//entrada punto punto
	copy(dirBlock.BContent[1].BName[:], []byte(".."))
	dirBlock.BContent[1].BInodo = parentInodeIndex

	//escribir el bloque del directorio
	blockPosition := superblock.S_block_start + (newBlockIndex * superblock.S_block_s)
	file.Seek(blockPosition, 0)
	if err := binary.Write(file, binary.LittleEndian, &dirBlock); err != nil {
		return -1, fmt.Errorf("error al escribir bloque del directorio: %v", err)
	}

	//marcar inodo y bloque como usados
	if err := markInodeAsUsed(file, superblock, newInodeIndex); err != nil {
		return -1, fmt.Errorf("error al marcar inodo como usado: %v", err)
	}
	if err := markBlockAsUsed(file, superblock, newBlockIndex); err != nil {
		return -1, fmt.Errorf("error al marcar bloque como usado: %v", err)
	}

	//agregar entrada al directorio padre
	err = addEntryToDirectoryForMkdir(file, superblock, parentInodeIndex, dirName, newInodeIndex)
	if err != nil {
		return -1, fmt.Errorf("error al agregar entrada al directorio padre: %v", err)
	}

	outPrintf("Directorio '%s' creado\n", dirName)
	return newInodeIndex, nil
}

// verificar permisos de escritura
func checkWritePermissionForMkdir(file *os.File, superblock *structs.SuperBloque, dirInodeIndex int64, session *Session) (bool, error) {

	inodePosition := superblock.S_inode_start + (dirInodeIndex * superblock.S_inode_s)
	file.Seek(inodePosition, 0)
	var dirInode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &dirInode); err != nil {
		return false, fmt.Errorf("error al leer inodo del directorio: %v", err)
	}

	//verificar permiso de escritura usando representacion unificada de I_perm
	hasWritePermission, err := hasInodePermission(file, superblock, &dirInode, session.User, PermWrite)
	if err != nil {
		return false, fmt.Errorf("error al obtener informacion del usuario: %v", err)
	}

	return hasWritePermission, nil
}

// obtener informacion del usuario
func getUserInfoForMkdir(file *os.File, superblock *structs.SuperBloque, username string) (*UserInfo, error) {
	//leer el archivo users.txt
	usersContent, err := readFileByNameForMkdir(file, superblock, "users.txt")
	if err != nil {
		return nil, fmt.Errorf("error al leer users.txt: %v", err)
	}

	lines := strings.Split(usersContent, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 5 {
			uidStr := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])
			groupName := strings.TrimSpace(parts[2])
			user := strings.TrimSpace(parts[3])

			if tipo == "U" && user == username {
				uid, err := strconv.ParseInt(uidStr, 10, 64)
				if err != nil {
					continue
				}

				//buscar el gid del grupo
				gid, err := getGroupGIDForMkdir(usersContent, groupName)
				if err != nil {
					continue
				}

				return &UserInfo{
					UID:       uid,
					GID:       gid,
					Username:  username,
					GroupName: groupName,
				}, nil
			}
		}
	}

	return nil, fmt.Errorf("usuario no encontrado")
}

// obtener gid de un grupo
func getGroupGIDForMkdir(usersContent, groupName string) (int64, error) {
	lines := strings.Split(usersContent, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 3 {
			gidStr := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])
			group := strings.TrimSpace(parts[2])

			if tipo == "G" && group == groupName {
				gid, err := strconv.ParseInt(gidStr, 10, 64)
				if err != nil {
					continue
				}
				return gid, nil
			}
		}
	}

	return -1, fmt.Errorf("grupo no encontrado")
}

// agregar entrada a un directorio
func addEntryToDirectoryForMkdir(file *os.File, superblock *structs.SuperBloque, dirInodeIndex int64, itemName string, itemInodeIndex int64) error {
	//validar longitud del nombre
	if len(itemName) > 12 {
		return fmt.Errorf("nombre demasiado largo: '%s' (máximo 12 caracteres)", itemName)
	}

	//leer el inodo del directorio
	inodePosition := superblock.S_inode_start + (dirInodeIndex * superblock.S_inode_s)
	file.Seek(inodePosition, 0)
	var dirInode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &dirInode); err != nil {
		return fmt.Errorf("error al leer inodo del directorio: %v", err)
	}

	//buscar un espacio libre en los bloques existentes
	for i := 0; i < 15; i++ {
		if dirInode.I_block[i] == -1 {
			//crear un nuevo bloque
			newBlockIndex, err := findFreeBlock(file, superblock)
			if err != nil {
				return fmt.Errorf("no hay bloques libres: %v", err)
			}

			dirInode.I_block[i] = newBlockIndex

			var dirBlock structs.BloqueCarpeta
			for j := range dirBlock.BContent {
				dirBlock.BContent[j].BInodo = -1
				for k := range dirBlock.BContent[j].BName {
					dirBlock.BContent[j].BName[k] = 0
				}
			}

			//agregar la entrada
			nameBytes := []byte(itemName)
			if len(nameBytes) > 12 {
				nameBytes = nameBytes[:12]
			}
			copy(dirBlock.BContent[0].BName[:], nameBytes)
			dirBlock.BContent[0].BInodo = itemInodeIndex

			blockPosition := superblock.S_block_start + (newBlockIndex * superblock.S_block_s)
			file.Seek(blockPosition, 0)
			if err := binary.Write(file, binary.LittleEndian, &dirBlock); err != nil {
				return fmt.Errorf("error al escribir nuevo bloque del directorio: %v", err)
			}

			file.Seek(inodePosition, 0)
			if err := binary.Write(file, binary.LittleEndian, &dirInode); err != nil {
				return fmt.Errorf("error al actualizar inodo del directorio: %v", err)
			}

			if err := markBlockAsUsed(file, superblock, newBlockIndex); err != nil {
				return fmt.Errorf("error al marcar bloque como usado: %v", err)
			}

			return nil
		}

		blockPosition := superblock.S_block_start + (dirInode.I_block[i] * superblock.S_block_s)
		file.Seek(blockPosition, 0)

		var dirBlock structs.BloqueCarpeta
		if err := binary.Read(file, binary.LittleEndian, &dirBlock); err != nil {
			return fmt.Errorf("error al leer bloque del directorio: %v", err)
		}

		//buscar entrada libre en el bloque
		for j := 0; j < 4; j++ {
			if dirBlock.BContent[j].BInodo == -1 {
				nameBytes := []byte(itemName)
				if len(nameBytes) > 12 {
					nameBytes = nameBytes[:12]
				}
				copy(dirBlock.BContent[j].BName[:], nameBytes)
				dirBlock.BContent[j].BInodo = itemInodeIndex

				file.Seek(blockPosition, 0)
				if err := binary.Write(file, binary.LittleEndian, &dirBlock); err != nil {
					return fmt.Errorf("error al escribir bloque del directorio: %v", err)
				}

				return nil
			}
		}
	}

	return fmt.Errorf("directorio lleno no se puede agregar mas entradas")
}

// leer archivo por nombre
func readFileByNameForMkdir(file *os.File, superblock *structs.SuperBloque, fileName string) (string, error) {
	inodeIndex, err := findFileInRootDirectory(file, superblock, fileName)
	if err != nil {
		return "", fmt.Errorf("archivo '%s' no encontrado: %v", fileName, err)
	}

	//leer el inodo del archivo
	inodePosition := superblock.S_inode_start + (inodeIndex * superblock.S_inode_s)
	file.Seek(inodePosition, 0)
	var fileInode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &fileInode); err != nil {
		return "", fmt.Errorf("error al leer inodo de '%s': %v", fileName, err)
	}

	//leer el contenido completo
	content, err := readFileContentMultiBlock(file, superblock, &fileInode)
	if err != nil {
		return "", fmt.Errorf("error al leer contenido de '%s': %v", fileName, err)
	}

	return content, nil
}
