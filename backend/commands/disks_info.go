package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// informacion de una particion logica contenida dentro de una particion extendida
type LogicalPartitionInfo struct {
	Name       string  `json:"name"`
	Type       string  `json:"type"`
	Fit        string  `json:"fit"`
	Start      int64   `json:"start"`
	Size       int64   `json:"size"`
	EbrStart   int64   `json:"ebrStart"`
	EbrSize    int64   `json:"ebrSize"`
	Status     string  `json:"status"`
	Percentage float64 `json:"percentage"`
}

// informacion de una particion primaria o extendida en el MBR
type PartitionInfo struct {
	Name       string                 `json:"name"`
	Type       string                 `json:"type"`
	Fit        string                 `json:"fit"`
	Start      int64                  `json:"start"`
	Size       int64                  `json:"size"`
	Status     string                 `json:"status"`
	Mounted    bool                   `json:"mounted"`
	MountID    string                 `json:"mountId,omitempty"`
	HasSession bool                   `json:"hasSession"`
	Percentage float64                `json:"percentage"`
	Logical    []LogicalPartitionInfo `json:"logical,omitempty"`
}

// segmento proporcional para representar visualmente el disco sin superposiciones
type DiskSegmentInfo struct {
	Type       string  `json:"type"`
	Name       string  `json:"name"`
	Start      int64   `json:"start"`
	Size       int64   `json:"size"`
	Percentage float64 `json:"percentage"`
}

// resumen seguro de un disco virtual del workspace activo (sin rutas internas del servidor)
type DiskInfo struct {
	Name           string            `json:"name"`
	TotalSize      int64             `json:"totalSize"`
	UsedSize       int64             `json:"usedSize"`
	FreeSize       int64             `json:"freeSize"`
	UsedPercentage float64           `json:"usedPercentage"`
	Fit            string            `json:"fit"`
	Signature      int64             `json:"signature"`
	MountedCount   int               `json:"mountedCount"`
	Corrupted      bool              `json:"corrupted,omitempty"`
	Error          string            `json:"error,omitempty"`
	Partitions     []PartitionInfo   `json:"partitions"`
	Segments       []DiskSegmentInfo `json:"segments"`
}

func formatFitByte(b byte) string {
	switch strings.ToUpper(string(b)) {
	case "B":
		return "BF"
	case "W":
		return "WF"
	case "F":
		return "FF"
	default:
		return "FF"
	}
}

func roundPercent(part, total int64) float64 {
	if total <= 0 || part <= 0 {
		return 0
	}
	return math.Round((float64(part)/float64(total))*10000) / 100
}

// inspecciona de forma sincronizada y aislada todos los discos .mia del espacio de trabajo
func InspectWorkspaceDisks(ctx *RuntimeContext) ([]DiskInfo, error) {
	var disks []DiskInfo
	err := RunInRuntime(ctx, func() error {
		return WithOutputWriter(io.Discard, func() error {
			list, inspectErr := inspectActiveWorkspaceDisksLocked()
			if inspectErr != nil {
				return inspectErr
			}
			disks = list
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if disks == nil {
		disks = []DiskInfo{}
	}
	return disks, nil
}

func inspectActiveWorkspaceDisksLocked() ([]DiskInfo, error) {
	disksDir := activeDisksDir()
	baseAbs, err := filepath.Abs(disksDir)
	if err != nil {
		return nil, fmt.Errorf("no se pudo resolver el directorio de discos")
	}

	entries, err := os.ReadDir(baseAbs)
	if os.IsNotExist(err) {
		return []DiskInfo{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo listar el directorio de discos")
	}

	// construir indice de particiones montadas y sesion activa del workspace actual
	mountedByDiskAndName := make(map[string]MountedPartition)
	for _, mp := range currentMountedPartitions() {
		key := normalizeDiskKey(mp.Path) + "|" + strings.ToLower(strings.TrimSpace(mp.Name))
		mountedByDiskAndName[key] = mp
	}
	activeSess := GetCurrentSession()

	var names []string
	for _, entry := range entries {
		if entry.IsDir() || isRestrictedFileMode(entry.Type()) {
			continue
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), ".mia") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	realBase := baseAbs
	if resolved, evalErr := filepath.EvalSymlinks(baseAbs); evalErr == nil {
		realBase = resolved
	}

	result := make([]DiskInfo, 0, len(names))
	for _, name := range names {
		fullPath := filepath.Join(baseAbs, name)
		if !isWithinDirectory(baseAbs, fullPath) {
			continue
		}
		linfo, lerr := os.Lstat(fullPath)
		if lerr != nil || linfo.IsDir() || isRestrictedFileMode(linfo.Mode()) {
			continue
		}
		realPath, evalErr := filepath.EvalSymlinks(fullPath)
		if evalErr != nil || !isWithinDirectory(realBase, realPath) {
			continue
		}

		disk := inspectSingleDisk(name, fullPath, linfo.Size(), mountedByDiskAndName, activeSess)
		result = append(result, disk)
	}

	return result, nil
}

func inspectSingleDisk(
	name string,
	fullPath string,
	fileSize int64,
	mountedByDiskAndName map[string]MountedPartition,
	activeSess *Session,
) DiskInfo {
	disk := DiskInfo{
		Name:       name,
		TotalSize:  fileSize,
		Partitions: []PartitionInfo{},
		Segments:   []DiskSegmentInfo{},
	}

	mbrMinSize := int64(binary.Size(structs.MBR{}))
	if mbrMinSize < 512 {
		mbrMinSize = 512
	}
	if fileSize < mbrMinSize {
		disk.Corrupted = true
		disk.Error = "archivo de disco truncado o sin MBR valido"
		return disk
	}

	file, err := os.Open(fullPath)
	if err != nil {
		disk.Corrupted = true
		disk.Error = "no se pudo abrir el archivo de disco"
		return disk
	}
	defer file.Close()

	mbr, err := readMBRMixed(file)
	if err != nil {
		disk.Corrupted = true
		disk.Error = "estructura MBR invalida o corrupta"
		return disk
	}

	if mbr.Mbr_tamano <= 0 || mbr.Mbr_tamano > fileSize {
		disk.Corrupted = true
		disk.Error = "tamano declarado en el MBR inconsistente con el archivo"
		return disk
	}

	totalSize := fileSize
	disk.TotalSize = totalSize
	disk.Fit = formatFitByte(mbr.Dsk_fit)
	disk.Signature = mbr.Mbr_dsk_signature

	// recolectar y validar particiones activas del MBR
	var activeMBRParts []structs.Partition
	for _, p := range mbr.Mbr_partitions {
		if p.Part_status == '0' || p.Part_status == 0 {
			continue
		}
		pType := strings.ToUpper(string(p.Part_type))
		if pType != "P" && pType != "E" {
			disk.Corrupted = true
			disk.Error = "tipo de particion invalido en el MBR"
			return disk
		}
		if p.Part_start < 512 || p.Part_s <= 0 || p.Part_start+p.Part_s > totalSize {
			disk.Corrupted = true
			disk.Error = "limites de particion fuera de rango en el MBR"
			return disk
		}
		activeMBRParts = append(activeMBRParts, p)
	}

	sort.Slice(activeMBRParts, func(i, j int) bool {
		return activeMBRParts[i].Part_start < activeMBRParts[j].Part_start
	})

	// detectar superposiciones entre particiones primarias/extendida
	for i := 1; i < len(activeMBRParts); i++ {
		prevEnd := activeMBRParts[i-1].Part_start + activeMBRParts[i-1].Part_s
		if activeMBRParts[i].Part_start < prevEnd {
			disk.Corrupted = true
			disk.Error = "particiones superpuestas detectadas en el MBR"
			return disk
		}
	}

	// calcular espacio ocupado sin duplicar particiones logicas contenidas en la extendida
	const mbrHeaderBytes = int64(512)
	usedSize := mbrHeaderBytes
	diskKey := normalizeDiskKey(fullPath)

	segments := make([]DiskSegmentInfo, 0, 8)
	segments = append(segments, DiskSegmentInfo{
		Type:       "mbr",
		Name:       "MBR",
		Start:      0,
		Size:       mbrHeaderBytes,
		Percentage: roundPercent(mbrHeaderBytes, totalSize),
	})

	cursor := mbrHeaderBytes
	for _, p := range activeMBRParts {
		if p.Part_start > cursor {
			gap := p.Part_start - cursor
			segments = append(segments, DiskSegmentInfo{
				Type:       "free",
				Name:       "Espacio libre",
				Start:      cursor,
				Size:       gap,
				Percentage: roundPercent(gap, totalSize),
			})
		}

		usedSize += p.Part_s
		partName := strings.TrimSpace(strings.TrimRight(string(p.Part_name[:]), "\x00"))
		if partName == "" {
			partName = "Sin nombre"
		}
		partType := strings.ToUpper(string(p.Part_type))

		pInfo := PartitionInfo{
			Name:       partName,
			Type:       partType,
			Fit:        formatFitByte(p.Part_fit),
			Start:      p.Part_start,
			Size:       p.Part_s,
			Status:     "Activa",
			Percentage: roundPercent(p.Part_s, totalSize),
		}

		if mp, isMounted := mountedByDiskAndName[diskKey+"|"+strings.ToLower(partName)]; isMounted {
			pInfo.Mounted = true
			pInfo.MountID = mp.ID
			disk.MountedCount++
			if activeSess != nil && activeSess.PartitionID == mp.ID {
				pInfo.HasSession = true
			}
		}

		if partType == "E" {
			ebrRecords := readEBRRecords(fullPath, p)
			if len(ebrRecords) == 0 {
				segments = append(segments, DiskSegmentInfo{
					Type:       "extended",
					Name:       partName,
					Start:      p.Part_start,
					Size:       p.Part_s,
					Percentage: roundPercent(p.Part_s, totalSize),
				})
			} else {
				extCursor := p.Part_start
				extEnd := p.Part_start + p.Part_s
				logicals := make([]LogicalPartitionInfo, 0, len(ebrRecords))

				for _, rec := range ebrRecords {
					// proteger frente a EBRs superpuestos dentro de la extendida
					if rec.Pos < extCursor {
						disk.Corrupted = true
						disk.Error = "cadena de EBRs superpuesta dentro de la particion extendida"
						break
					}

					if rec.Pos > extCursor {
						gap := rec.Pos - extCursor
						segments = append(segments, DiskSegmentInfo{
							Type:       "free",
							Name:       "Libre (Extendida)",
							Start:      extCursor,
							Size:       gap,
							Percentage: roundPercent(gap, totalSize),
						})
					}

					ebrSize := rec.EBR.PartStart - rec.Pos
					if ebrSize > 0 {
						segments = append(segments, DiskSegmentInfo{
							Type:       "ebr",
							Name:       "EBR",
							Start:      rec.Pos,
							Size:       ebrSize,
							Percentage: roundPercent(ebrSize, totalSize),
						})
					}

					logName := strings.TrimSpace(strings.TrimRight(string(rec.EBR.PartName[:]), "\x00"))
					if logName == "" {
						logName = "Sin nombre"
					}
					logStatus := "Activa"
					if rec.EBR.PartMount == '0' {
						logStatus = "Inactiva"
					}

					logicals = append(logicals, LogicalPartitionInfo{
						Name:       logName,
						Type:       "L",
						Fit:        formatFitByte(rec.EBR.PartFit),
						Start:      rec.EBR.PartStart,
						Size:       rec.EBR.PartS,
						EbrStart:   rec.Pos,
						EbrSize:    ebrSize,
						Status:     logStatus,
						Percentage: roundPercent(rec.EBR.PartS, totalSize),
					})

					segments = append(segments, DiskSegmentInfo{
						Type:       "logical",
						Name:       logName,
						Start:      rec.EBR.PartStart,
						Size:       rec.EBR.PartS,
						Percentage: roundPercent(rec.EBR.PartS, totalSize),
					})

					extCursor = rec.EBR.PartStart + rec.EBR.PartS
				}

				if extCursor < extEnd {
					gap := extEnd - extCursor
					segments = append(segments, DiskSegmentInfo{
						Type:       "free",
						Name:       "Libre (Extendida)",
						Start:      extCursor,
						Size:       gap,
						Percentage: roundPercent(gap, totalSize),
					})
				}

				pInfo.Logical = logicals
			}
		} else {
			segments = append(segments, DiskSegmentInfo{
				Type:       "primary",
				Name:       partName,
				Start:      p.Part_start,
				Size:       p.Part_s,
				Percentage: roundPercent(p.Part_s, totalSize),
			})
		}

		disk.Partitions = append(disk.Partitions, pInfo)
		cursor = p.Part_start + p.Part_s
	}

	if cursor < totalSize {
		gap := totalSize - cursor
		segments = append(segments, DiskSegmentInfo{
			Type:       "free",
			Name:       "Espacio libre",
			Start:      cursor,
			Size:       gap,
			Percentage: roundPercent(gap, totalSize),
		})
	}

	if usedSize > totalSize {
		usedSize = totalSize
	}
	disk.UsedSize = usedSize
	disk.FreeSize = totalSize - usedSize
	disk.UsedPercentage = roundPercent(usedSize, totalSize)
	disk.Segments = segments
	return disk
}
