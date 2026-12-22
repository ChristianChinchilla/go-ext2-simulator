package commands

import (
	"fmt"
	"strconv"
	"strings"
)

func ExecuteMkusr(username, password, groupName string) {
	//verificar sesion activa
	if !RequireActiveSession() {
		return
	}

	//validar parametros obligatorios
	if username == "" {
		fmt.Println("Error: el parámetro -user es obligatorio para mkusr.")
		return
	}
	if password == "" {
		fmt.Println("Error: el parámetro -pass es obligatorio para mkusr.")
		return
	}
	if groupName == "" {
		fmt.Println("Error: el parámetro -grp es obligatorio para mkusr.")
		return
	}

	//validar longitud de parametros
	if len(username) > 10 {
		fmt.Printf("Error: el nombre de usuario no puede exceder 10 caracteres. Actual: %d\n", len(username))
		return
	}
	if len(password) > 10 {
		fmt.Printf("Error: la contraseña no puede exceder 10 caracteres. Actual: %d\n", len(password))
		return
	}
	if len(groupName) > 10 {
		fmt.Printf("Error: el nombre del grupo no puede exceder 10 caracteres. Actual: %d\n", len(groupName))
		return
	}

	//obtener sesion actual
	session := GetCurrentSession()
	if session == nil {
		fmt.Println("Error: No se pudo obtener la sesión actual.")
		return
	}

	//verificar que solo root puede crear usuarios
	if session.User != "root" {
		fmt.Printf("Error: Solo el usuario 'root' puede crear usuarios. Usuario actual: '%s'\n", session.User)
		return
	}

	//buscar la particion montada de la sesion
	mounted := GetMountedPartition(session.PartitionID)
	if mounted == nil {
		fmt.Printf("Error: No se encontró la partición montada con ID '%s'.\n", session.PartitionID)
		return
	}

	//crear el usuario en el archivo users.txt
	err := createUserInUsersFile(mounted, username, password, groupName)
	if err != nil {
		fmt.Printf("Error al crear el usuario '%s': %v\n", username, err)
		return
	}

	fmt.Printf("Usuario '%s' creado exitosamente.\n", username)
	fmt.Printf("   Usuario: %s\n", username)
	fmt.Printf("   Grupo: %s\n", groupName)
}

// crear usuario en el archivo users.txt
func createUserInUsersFile(mounted *MountedPartition, username, password, groupName string) error {
	currentContent, err := ReadUsersFileContent(mounted)
	if err != nil {
		return fmt.Errorf("error al leer users.txt: %v", err)
	}

	//validar grupo, usuario duplicado y obtener siguiente UID unico
	nextUID, err := validateAndGetNextUID(currentContent, username, groupName)
	if err != nil {
		return err
	}

	//crear la nueva linea del usuario con UID unico
	newUserLine := fmt.Sprintf("%d,U,%s,%s,%s\n", nextUID, groupName, username, password)
	newContent := currentContent + newUserLine

	err = WriteUsersFileContent(mounted, newContent)
	if err != nil {
		return fmt.Errorf("error al escribir users.txt: %v", err)
	}

	fmt.Printf("Usuario '%s' registrado en users.txt (UID=%d, grupo=%s)\n", username, nextUID, groupName)
	return nil
}

// validar que el usuario no existe, el grupo existe y calcular el siguiente UID unico
func validateAndGetNextUID(content, username, groupName string) (int, error) {
	lines := strings.Split(content, "\n")
	maxUID := 0
	groupExists := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 3 {
			idStr := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])

			//convertir id a entero
			id, err := strconv.Atoi(idStr)
			if err != nil {
				continue
			}

			if tipo == "G" && id != 0 {
				name := strings.TrimSpace(parts[2])
				if name == groupName {
					groupExists = true
					fmt.Printf("Grupo '%s' encontrado con GID=%d\n", groupName, id)
				}
			} else if tipo == "U" && id != 0 {
				if id > maxUID {
					maxUID = id
				}
				if len(parts) >= 4 {
					existingUsername := strings.TrimSpace(parts[3])
					if existingUsername == username {
						return 0, fmt.Errorf("el usuario '%s' ya existe", username)
					}
				}
			}
		}
	}

	//verificar que el grupo existe
	if !groupExists {
		return 0, fmt.Errorf("el grupo '%s' no existe", groupName)
	}

	return maxUID + 1, nil
}
