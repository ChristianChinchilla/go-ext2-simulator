package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

func ExecuteFdisk(size int64, unit string, diskName string, tipo string, fit string, name string) {
	_ = RunFdisk(GetOutputWriter(), size, unit, diskName, tipo, fit, name)
}

func RunFdisk(w io.Writer, size int64, unit string, diskName string, tipo string, fit string, name string) error {
	return WithOutputWriter(w, func() error {
		//validar parametros obligatorios
		if size <= 0 {
			err := fmt.Errorf("el parametro -size debe ser positivo y mayor a cero")
			outPrintf("Error: %v.\n", err)
			return err
		}

		if diskName == "" {
			err := fmt.Errorf("el parametro -diskName es obligatorio")
			outPrintf("Error: %v.\n", err)
			return err
		}

		if name == "" {
			err := fmt.Errorf("el parametro -name es obligatorio")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//manejar parametros opcionales con valores por defecto
		if tipo == "" {
			tipo = "P"
		}

		if fit == "" {
			fit = "WF"
		}

		if unit == "" {
			unit = "K"
		}

		//validar unidades
		unit = strings.ToUpper(unit)
		if unit != "B" && unit != "K" && unit != "M" {
			err := fmt.Errorf("unidad '%s' no valida; use 'B', 'K' o 'M'", unit)
			outPrintf("Error: %v.\n", err)
			return err
		}

		//validar tipos
		tipo = strings.ToUpper(tipo)
		if tipo != "P" && tipo != "E" && tipo != "L" {
			err := fmt.Errorf("tipo de particion '%s' no valido; use 'P', 'E' o 'L'", tipo)
			outPrintf("Error: %v.\n", err)
			return err
		}

		//validar fit
		fit = strings.ToUpper(fit)
		if fit != "BF" && fit != "FF" && fit != "WF" {
			err := fmt.Errorf("ajuste '%s' no valido; use 'BF', 'FF' o 'WF'", fit)
			outPrintf("Error: %v.\n", err)
			return err
		}

		safeDiskName, fullPath, err := resolveSafeDiskPath(diskName)
		if err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}
		diskName = safeDiskName

		//verificar que el archivo existe
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			errMsg := fmt.Errorf("el archivo '%s' no existe", diskName)
			outPrintf("Error: %v.\n", errMsg)
			return errMsg
		}

		file, err := os.OpenFile(fullPath, os.O_RDWR, 0644)
		if err != nil {
			errMsg := fmt.Errorf("no se pudo abrir el disco '%s'", diskName)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}
		defer file.Close()

		var mbr structs.MBR
		if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al leer el MBR: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		//convertir tamano segun la unidad
		sizeInBytes := convertSize(size, unit)

		if err := validatePartitionName(name, &mbr, file); err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}

		//validar restricciones de particiones
		if err := validatePartitionConstraints(tipo, &mbr); err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}

		//validar espacio disponible (incluyendo capacidad acumulada de EBR y logicas)
		if err := validateAvailableSpace(sizeInBytes, &mbr, tipo, file); err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}

		//buscar un slot libre en las particiones
		var partitionIndex int = -1
		var startPosition int64

		switch tipo {
		case "P", "E":
			partitionIndex = findFreePartitionSlot(&mbr)
			if partitionIndex == -1 {
				err := fmt.Errorf("no hay slots disponibles para particiones primarias/extendidas")
				outPrintf("Error: %v.\n", err)
				return err
			}
			startPosition = calculateStartPosition(&mbr, fit, sizeInBytes)
		case "L":
			_, err = handleLogicalPartition(&mbr, sizeInBytes, fit, name, file)
			if err != nil {
				outPrintf("Error: %v\n", err)
				return err
			}
			outPrintf("Particion logica '%s' creada exitosamente en '%s'.\n", name, diskName)
			return nil
		}

		//crear la nueva particion
		newPartition := structs.NewPartition(
			'1',
			tipo[0],
			fit[0],
			startPosition,
			sizeInBytes,
			[16]byte{},
		)

		//copiar el nombre de la particion
		copy(newPartition.Part_name[:], []byte(name))

		//asignar la particion al MBR
		mbr.Mbr_partitions[partitionIndex] = newPartition

		//escribir el MBR actualizado al inicio del archivo
		file.Seek(0, 0)
		if err := binary.Write(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al escribir el MBR: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		//crear EBR si es particion extendida
		if tipo == "E" {
			ebr := structs.EBR{
				PartMount: 0,
				PartFit:   fit[0],
				PartStart: startPosition,
				PartS:     sizeInBytes,
				PartNext:  -1,
			}
			copy(ebr.PartName[:], []byte(name))

			//escribir EBR en la posicion
			file.Seek(startPosition, 0)
			if err := binary.Write(file, binary.LittleEndian, &ebr); err != nil {
				errMsg := fmt.Errorf("error al escribir el EBR: %v", err)
				outPrintf("Error: %v\n", errMsg)
				return errMsg
			}
		}

		var tipoNombre string
		switch tipo {
		case "P":
			tipoNombre = "Primaria"
		case "E":
			tipoNombre = "Extendida"
		case "L":
			tipoNombre = "Logica"
		}

		outPrintf("Particion '%s' de tipo '%s' creada exitosamente en '%s'.\n", name, tipoNombre, diskName)
		outPrintf("Tamano: %d bytes, Ajuste: %s, Posicion: %d\n", sizeInBytes, fit, startPosition)

		if err := file.Sync(); err != nil {
			errMsg := fmt.Errorf("error al sincronizar el archivo: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}
		return nil
	})
}

// validar nombre duplicado
func validatePartitionName(name string, mbr *structs.MBR, file *os.File) error {
	// Verificar nombres en particiones primarias/extendidas (MBR)
	for _, partition := range mbr.Mbr_partitions {
		if partition.Part_status != '0' {
			partitionName := strings.TrimSpace(strings.TrimRight(string(partition.Part_name[:]), "\x00"))
			if partitionName == name {
				return fmt.Errorf("ya existe una partición con el nombre '%s'", name)
			}
		}
	}

	// Verificar nombres en particiones lógicas (EBR) dentro de la(s) partición(es) extendida(s)
	for _, partition := range mbr.Mbr_partitions {
		if partition.Part_status != '0' && (partition.Part_type == 'E' || partition.Part_type == 'e') {
			// recorrer lista de EBRs
			var pos int64 = partition.Part_start
			for pos >= 0 {
				if _, err := file.Seek(pos, 0); err != nil {
					return fmt.Errorf("error al buscar EBR en disco: %v", err)
				}

				var ebr structs.EBR
				if err := binary.Read(file, binary.LittleEndian, &ebr); err != nil {
					return fmt.Errorf("error al leer EBR: %v", err)
				}

				ebrName := strings.TrimSpace(strings.TrimRight(string(ebr.PartName[:]), "\x00"))
				if ebrName == name {
					return fmt.Errorf("ya existe una partición con el nombre '%s'", name)
				}

				// avanzar al siguiente EBR en la lista; PartNext == -1 indica fin
				if ebr.PartNext == -1 {
					break
				}
				pos = ebr.PartNext
			}
		}
	}

	return nil
}

// validar restricciones de particiones
func validatePartitionConstraints(tipo string, mbr *structs.MBR) error {
	primaryCount := 0
	extendedCount := 0

	for _, partition := range mbr.Mbr_partitions {
		if partition.Part_status != '0' {
			switch partition.Part_type {
			case 'P':
				primaryCount++
			case 'E':
				extendedCount++
			}
		}
	}

	//restriccion de 4 particiones primarias + extendidas
	if tipo == "P" || tipo == "E" {
		if primaryCount+extendedCount >= 4 {
			return fmt.Errorf("no se pueden crear más particiones. Máximo 4 particiones primarias/extendidas")
		}
	}

	//restriccion solo una particion extendida por disco
	if tipo == "E" && extendedCount >= 1 {
		return fmt.Errorf("ya existe una partición extendida en el disco")
	}

	//restriccion no se puede crear particion logica sin extendida
	if tipo == "L" && extendedCount == 0 {
		return fmt.Errorf("no se puede crear una partición lógica sin una partición extendida")
	}

	return nil
}

func validateAvailableSpace(sizeInBytes int64, mbr *structs.MBR, tipo string, file *os.File) error {
	if tipo == "L" {
		return validateLogicalPartitionSpace(sizeInBytes, mbr, file)
	}

	usedSpace := int64(512) // MBR
	for _, partition := range mbr.Mbr_partitions {
		if partition.Part_status != '0' {
			usedSpace += partition.Part_s
		}
	}

	availableSpace := mbr.Mbr_tamano - usedSpace

	if sizeInBytes > availableSpace {
		return fmt.Errorf("no hay espacio suficiente en el disco. Disponible: %d bytes, Requerido: %d bytes",
			availableSpace, sizeInBytes)
	}

	return nil
}

const extendedHeaderReserve int64 = 1024

func findExtendedPartition(mbr *structs.MBR) *structs.Partition {
	for i := range mbr.Mbr_partitions {
		part := &mbr.Mbr_partitions[i]
		if part.Part_status != '0' && part.Part_type == 'E' {
			return part
		}
	}
	return nil
}

// recorre la cadena de EBRs y calcula la posicion del siguiente EBR dentro de la extendida
func inspectExtendedChain(extendedPartition *structs.Partition, file *os.File) (int64, structs.EBR, int64, error) {
	ebrSize := int64(binary.Size(structs.EBR{}))
	extStart := extendedPartition.Part_start
	extEnd := extStart + extendedPartition.Part_s

	pos := extStart
	var lastPos int64 = -1
	var lastEBR structs.EBR

	const maxEBRChain = 1024
	for steps := 0; steps < maxEBRChain; steps++ {
		if pos < extStart || pos+ebrSize > extEnd {
			return 0, structs.EBR{}, 0, fmt.Errorf("posicion de EBR fuera de los limites de la particion extendida")
		}

		if _, err := file.Seek(pos, 0); err != nil {
			return 0, structs.EBR{}, 0, fmt.Errorf("error al buscar EBR en disco: %v", err)
		}

		var cur structs.EBR
		if err := binary.Read(file, binary.LittleEndian, &cur); err != nil {
			return 0, structs.EBR{}, 0, fmt.Errorf("error leyendo EBR existente: %v", err)
		}

		lastPos = pos
		lastEBR = cur

		if cur.PartNext == -1 {
			break
		}
		if cur.PartNext <= pos {
			return 0, structs.EBR{}, 0, fmt.Errorf("cadena de EBR corrupta en la particion extendida")
		}
		pos = cur.PartNext
	}

	var nextEBRPos int64
	if lastPos == extStart && lastEBR.PartMount == 0 {
		// primer espacio tras la cabecera reservada de la particion extendida
		nextEBRPos = extStart + extendedHeaderReserve
	} else {
		// considerar el tamano del EBR anterior si el registro antiguo guardaba PartStart == lastPos
		if lastEBR.PartStart == lastPos {
			nextEBRPos = lastPos + ebrSize + lastEBR.PartS
		} else {
			nextEBRPos = lastEBR.PartStart + lastEBR.PartS
		}
	}

	return lastPos, lastEBR, nextEBRPos, nil
}

func validateLogicalPartitionSpace(sizeInBytes int64, mbr *structs.MBR, file *os.File) error {
	extendedPartition := findExtendedPartition(mbr)
	if extendedPartition == nil {
		return fmt.Errorf("no se encontro particion extendida")
	}

	_, _, nextEBRPos, err := inspectExtendedChain(extendedPartition, file)
	if err != nil {
		return err
	}

	ebrSize := int64(binary.Size(structs.EBR{}))
	extEnd := extendedPartition.Part_start + extendedPartition.Part_s
	availableForData := extEnd - nextEBRPos - ebrSize
	if availableForData < 0 {
		availableForData = 0
	}

	if nextEBRPos+ebrSize+sizeInBytes > extEnd {
		return fmt.Errorf("no hay espacio suficiente en la particion extendida. Disponible: %d bytes, Requerido: %d bytes (EBR: %d bytes)",
			availableForData, sizeInBytes, ebrSize)
	}

	return nil
}

func findFreePartitionSlot(mbr *structs.MBR) int {
	for i := 0; i < 4; i++ {
		if mbr.Mbr_partitions[i].Part_status == '0' {
			return i
		}
	}
	return -1
}

func calculateStartPosition(mbr *structs.MBR, fit string, sizeNeeded int64) int64 {
	switch fit {
	case "FF":
		return calculateFirstFit(mbr, sizeNeeded)
	case "BF":
		return calculateBestFit(mbr, sizeNeeded)
	case "WF":
		return calculateWorstFit(mbr, sizeNeeded)
	default:
		return calculateWorstFit(mbr, sizeNeeded)
	}
}

func calculateBestFit(mbr *structs.MBR, sizeNeeded int64) int64 {

	freeSpaces := getFreeSpaces(mbr)

	if len(freeSpaces) == 0 {
		return int64(512)
	}

	bestStart := int64(-1)
	bestSize := int64(math.MaxInt64)

	for _, space := range freeSpaces {
		if space.Size >= sizeNeeded && space.Size < bestSize {
			bestSize = space.Size
			bestStart = space.Start
		}
	}

	if bestStart == -1 && len(freeSpaces) > 0 {
		return freeSpaces[len(freeSpaces)-1].Start
	}

	if bestStart == -1 {
		return int64(512)
	}

	return bestStart
}

func calculateWorstFit(mbr *structs.MBR, sizeNeeded int64) int64 {

	freeSpaces := getFreeSpaces(mbr)

	if len(freeSpaces) == 0 {
		return int64(512)
	}

	worstStart := int64(-1)
	worstSize := int64(0)

	for _, space := range freeSpaces {
		if space.Size >= sizeNeeded && space.Size > worstSize {
			worstSize = space.Size
			worstStart = space.Start
		}
	}

	if worstStart == -1 && len(freeSpaces) > 0 {
		return freeSpaces[len(freeSpaces)-1].Start
	}

	if worstStart == -1 {
		return int64(512)
	}

	return worstStart
}

type FreeSpace struct {
	Start int64
	Size  int64
}

func getFreeSpaces(mbr *structs.MBR) []FreeSpace {
	var freeSpaces []FreeSpace
	var usedRanges []FreeSpace

	usedRanges = append(usedRanges, FreeSpace{Start: 0, Size: 512})

	for _, partition := range mbr.Mbr_partitions {
		if partition.Part_status != '0' {
			usedRanges = append(usedRanges, FreeSpace{
				Start: partition.Part_start,
				Size:  partition.Part_s,
			})
		}
	}

	for i := 0; i < len(usedRanges)-1; i++ {
		for j := i + 1; j < len(usedRanges); j++ {
			if usedRanges[i].Start > usedRanges[j].Start {
				usedRanges[i], usedRanges[j] = usedRanges[j], usedRanges[i]
			}
		}
	}

	currentPos := int64(0)

	for _, used := range usedRanges {

		if used.Start > currentPos {
			freeSpaces = append(freeSpaces, FreeSpace{
				Start: currentPos,
				Size:  used.Start - currentPos,
			})
		}

		endPos := used.Start + used.Size
		if endPos > currentPos {
			currentPos = endPos
		}
	}

	if currentPos < mbr.Mbr_tamano {
		freeSpaces = append(freeSpaces, FreeSpace{
			Start: currentPos,
			Size:  mbr.Mbr_tamano - currentPos,
		})
	}

	return freeSpaces
}

func calculateFirstFit(mbr *structs.MBR, sizeNeeded int64) int64 {

	freeSpaces := getFreeSpaces(mbr)

	if len(freeSpaces) == 0 {
		return int64(512)
	}

	for _, space := range freeSpaces {
		if space.Size >= sizeNeeded {
			return space.Start
		}
	}

	return freeSpaces[len(freeSpaces)-1].Start
}

func handleLogicalPartition(mbr *structs.MBR, sizeInBytes int64, fit string, name string, file *os.File) (int64, error) {
	extendedPartition := findExtendedPartition(mbr)
	if extendedPartition == nil {
		return 0, fmt.Errorf("no se encontro particion extendida")
	}

	// verificar duplicados en la cadena de EBRs antes de modificar el disco
	pos := extendedPartition.Part_start
	for pos >= 0 {
		if _, err := file.Seek(pos, 0); err != nil {
			return 0, fmt.Errorf("error al buscar EBR en disco: %v", err)
		}

		var existing structs.EBR
		if err := binary.Read(file, binary.LittleEndian, &existing); err != nil {
			break
		}

		if existing.PartMount != 0 {
			existingName := strings.TrimSpace(strings.TrimRight(string(existing.PartName[:]), "\x00"))
			if existingName == name {
				return 0, fmt.Errorf("ya existe una particion con el nombre '%s'", name)
			}
		}

		if existing.PartNext == -1 {
			break
		}
		pos = existing.PartNext
	}

	// calcular la posicion exacta del nuevo EBR y validar limites antes de escribir
	lastPos, lastEBR, ebrPosition, err := inspectExtendedChain(extendedPartition, file)
	if err != nil {
		return 0, err
	}

	ebrSize := int64(binary.Size(structs.EBR{}))
	extEnd := extendedPartition.Part_start + extendedPartition.Part_s
	if ebrPosition+ebrSize+sizeInBytes > extEnd {
		availableForData := extEnd - ebrPosition - ebrSize
		if availableForData < 0 {
			availableForData = 0
		}
		return 0, fmt.Errorf("no hay espacio suficiente en la particion extendida. Disponible: %d bytes, Requerido: %d bytes (EBR: %d bytes)",
			availableForData, sizeInBytes, ebrSize)
	}

	// actualizar PartNext del ultimo EBR para apuntar al nuevo
	if lastPos >= 0 {
		lastEBR.PartNext = ebrPosition
		if _, err := file.Seek(lastPos, 0); err != nil {
			return 0, fmt.Errorf("error al posicionar EBR anterior: %v", err)
		}
		if err := binary.Write(file, binary.LittleEndian, &lastEBR); err != nil {
			return 0, fmt.Errorf("error al actualizar EBR anterior: %v", err)
		}
	}

	// crear y escribir nuevo EBR; los datos de la particion inician tras la estructura EBR
	newEBR := structs.EBR{
		PartMount: 1,
		PartFit:   fit[0],
		PartStart: ebrPosition + ebrSize,
		PartS:     sizeInBytes,
		PartNext:  -1,
	}
	copy(newEBR.PartName[:], []byte(name))

	if _, err := file.Seek(ebrPosition, 0); err != nil {
		return 0, fmt.Errorf("error al posicionar nuevo EBR: %v", err)
	}
	if err := binary.Write(file, binary.LittleEndian, &newEBR); err != nil {
		return 0, fmt.Errorf("error escribiendo nuevo EBR: %v", err)
	}

	return ebrPosition, nil
}

func convertSize(size int64, unit string) int64 {
	switch strings.ToUpper(unit) {
	case "K":
		return size * 1024
	case "M":
		return size * 1024 * 1024
	case "B":
		return size
	default:
		return size * 1024
	}
}
