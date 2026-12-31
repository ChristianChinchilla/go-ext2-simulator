package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
)

func ExecuteLogin(user, pass, id string) {
	_ = RunLogin(GetOutputWriter(), user, pass, id)
}

func RunLogin(w io.Writer, user, pass, id string) error {
	return WithOutputWriter(w, func() error {
		//verificar que no haya sesion activa
		if IsSessionActive() {
			err := fmt.Errorf("ya existe una sesion activa; use 'logout' para cerrar la sesion actual")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//validar parametros obligatorios
		if user == "" {
			err := fmt.Errorf("el parametro -user es obligatorio para login")
			outPrintf("Error: %v.\n", err)
			return err
		}

		if pass == "" {
			err := fmt.Errorf("el parametro -pass es obligatorio para login")
			outPrintf("Error: %v.\n", err)
			return err
		}

		if id == "" {
			err := fmt.Errorf("el parametro -id es obligatorio para login")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//buscar la particion montada por id
		mounted := GetMountedPartition(id)
		if mounted == nil {
			err := fmt.Errorf("no se encontro ninguna particion montada con ID '%s'", id)
			outPrintf("Error: %v.\n", err)
			return err
		}

		usersContent, err := readUsersFile(mounted)
		if err != nil {
			errMsg := fmt.Errorf("error al leer archivo users.txt: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		//buscar el usuario en users.txt
		userGroup, found := findUser(usersContent, user, pass)
		if !found {
			err := fmt.Errorf("usuario '%s' no encontrado o contrasena incorrecta", user)
			outPrintf("Error: %v.\n", err)
			return err
		}

		//iniciar sesion
		StartSession(user, userGroup, id)

		outPrintf("Sesion iniciada exitosamente.\n")
		outPrintf("   Usuario: %s\n", user)
		outPrintf("   Grupo: %s\n", userGroup)
		outPrintf("   Particion: %s\n", id)
		return nil
	})
}

// leer el archivo users.txt del sistema de archivos
func readUsersFile(mounted *MountedPartition) (string, error) {
	file, err := os.OpenFile(mounted.Path, os.O_RDWR, 0644)
	if err != nil {
		return "", fmt.Errorf("error al abrir el disco: %v", err)
	}
	defer file.Close()

	//leer el mbr para obtener informacion de la particion
	var mbr structs.MBR
	if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
		return "", fmt.Errorf("error al leer el MBR: %v", err)
	}

	//encontrar la particion especifica
	var partition *structs.Partition
	for _, p := range mbr.Mbr_partitions {
		if p.Part_status != '0' {
			partitionNameBytes := p.Part_name[:]
			nullIndex := len(partitionNameBytes)
			for j, b := range partitionNameBytes {
				if b == 0 {
					nullIndex = j
					break
				}
			}
			partitionName := strings.TrimSpace(string(partitionNameBytes[:nullIndex]))

			if strings.EqualFold(partitionName, mounted.Name) || partitionName == mounted.Name {
				partitionCopy := p
				partition = &partitionCopy
				break
			}
		}
	}

	if partition == nil {
		return "", fmt.Errorf("no se pudo encontrar la particion '%s'", mounted.Name)
	}

	//leer el superbloque
	file.Seek(partition.Part_start, 0)
	var superblock structs.SuperBloque
	if err := binary.Read(file, binary.LittleEndian, &superblock); err != nil {
		return "", fmt.Errorf("error al leer el superbloque: %v", err)
	}
	inodePosition := superblock.S_inode_start + (1 * superblock.S_inode_s)

	file.Seek(inodePosition, 0)
	var usersInode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &usersInode); err != nil {
		return "", fmt.Errorf("error al leer el inodo de users.txt: %v", err)
	}

	var allContent []byte

	for i := 0; i < 15; i++ {
		if usersInode.I_block[i] == -1 {
			break
		}

		blockPosition := superblock.S_block_start + (usersInode.I_block[i] * superblock.S_block_s)
		file.Seek(blockPosition, 0)

		var block structs.BloqueArchivo
		if err := binary.Read(file, binary.LittleEndian, &block); err != nil {
			return "", fmt.Errorf("error al leer bloque %d: %v", i, err)
		}

		allContent = append(allContent, block.BContent[:]...)
	}

	var content string
	if usersInode.I_s > 0 && usersInode.I_s <= int64(len(allContent)) {
		content = string(allContent[:usersInode.I_s])
	} else {
		content = string(allContent)
	}

	return content, nil
}

// buscar usuario en el contenido de users.txt
func findUser(usersContent, user, pass string) (string, bool) {
	lines := strings.Split(usersContent, "\n")

	//primero encontrar todos los grupos para hacer el mapeo
	groups := make(map[string]string)
	groupsByName := make(map[string]string)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 3 {
			gid := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])
			groupName := strings.TrimSpace(parts[2])

			if tipo == "G" && gid != "0" {
				groups[gid] = groupName
				groupsByName[groupName] = gid
			}
		}
	}

	//ahora buscar el usuario
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 5 {
			uid := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])
			gid := strings.TrimSpace(parts[2])
			username := strings.TrimSpace(parts[3])
			password := strings.TrimSpace(parts[4])

			if tipo == "U" && uid != "0" { //es un usuario y no esta eliminado
				if username == user && password == pass {
					var groupName string

					if foundName, exists := groups[gid]; exists {
						groupName = foundName
					} else {

						if _, exists := groupsByName[gid]; exists {
							groupName = gid
						} else {
							groupName = "unknown"
						}
					}

					return groupName, true
				}
			}
		}
	}

	return "", false
}

// comando logout
func ExecuteLogout() {
	_ = RunLogout(GetOutputWriter())
}

func RunLogout(w io.Writer) error {
	return WithOutputWriter(w, func() error {
		if !IsSessionActive() {
			err := fmt.Errorf("no hay sesion activa para cerrar")
			outPrintf("Error: %v.\n", err)
			return err
		}

		session := GetCurrentSession()
		outPrintf("Cerrando sesion del usuario '%s'.\n", session.User)
		EndSession()
		outPrintln("Sesion cerrada exitosamente.")
		return nil
	})
}
