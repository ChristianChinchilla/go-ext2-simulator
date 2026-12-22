package commands

import (
	"backend/structs"
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func assertSuperblockMatchesBitmaps(t *testing.T, partitionID string, label string) structs.SuperBloque {
	t.Helper()
	mounted := GetMountedPartition(partitionID)
	if mounted == nil {
		t.Fatalf("[%s] particion %s no encontrada", label, partitionID)
	}

	file, err := os.OpenFile(mounted.Path, os.O_RDONLY, 0644)
	if err != nil {
		t.Fatalf("[%s] error abriendo disco: %v", label, err)
	}
	defer file.Close()

	part, sb, err := getPartitionAndSuperblock(file, mounted)
	if err != nil {
		t.Fatalf("[%s] error leyendo superbloque: %v", label, err)
	}

	// verificar limites de offsets dentro de la particion
	expectedBlocksEnd := sb.S_block_start + (sb.S_blocks_count * sb.S_block_s)
	if expectedBlocksEnd > part.Part_start+part.Part_s {
		t.Fatalf("[%s] area de bloques excede la particion: %d > %d", label, expectedBlocksEnd, part.Part_start+part.Part_s)
	}

	// leer bitmap de inodos
	if _, err := file.Seek(sb.S_bm_inode_start, 0); err != nil {
		t.Fatalf("[%s] seek bm_inode: %v", label, err)
	}
	bmInodes := make([]byte, sb.S_inodes_count)
	if _, err := file.Read(bmInodes); err != nil {
		t.Fatalf("[%s] read bm_inode: %v", label, err)
	}

	freeInodes := int64(0)
	firstIno := int64(-1)
	for i := int64(0); i < sb.S_inodes_count; i++ {
		if bmInodes[i] == 0 {
			freeInodes++
			if firstIno == -1 {
				firstIno = i
			}
		}
	}

	// leer bitmap de bloques
	if _, err := file.Seek(sb.S_bm_block_start, 0); err != nil {
		t.Fatalf("[%s] seek bm_block: %v", label, err)
	}
	bmBlocks := make([]byte, sb.S_blocks_count)
	if _, err := file.Read(bmBlocks); err != nil {
		t.Fatalf("[%s] read bm_block: %v", label, err)
	}

	freeBlocks := int64(0)
	firstBlo := int64(-1)
	for i := int64(0); i < sb.S_blocks_count; i++ {
		if bmBlocks[i] == 0 {
			freeBlocks++
			if firstBlo == -1 {
				firstBlo = i
			}
		}
	}

	if sb.S_free_inodes_count != freeInodes {
		t.Fatalf("[%s] S_free_inodes_count desincronizado: sb=%d bitmap=%d", label, sb.S_free_inodes_count, freeInodes)
	}
	if sb.S_free_blocks_count != freeBlocks {
		t.Fatalf("[%s] S_free_blocks_count desincronizado: sb=%d bitmap=%d", label, sb.S_free_blocks_count, freeBlocks)
	}
	if sb.S_first_ino != firstIno {
		t.Fatalf("[%s] S_first_ino desincronizado: sb=%d bitmap=%d", label, sb.S_first_ino, firstIno)
	}
	if sb.S_first_blo != firstBlo {
		t.Fatalf("[%s] S_first_blo desincronizado: sb=%d bitmap=%d", label, sb.S_first_blo, firstBlo)
	}

	return *sb
}

func TestMkfsBlockInitializationOffsetsAndConsistency(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	ExecuteMkdisk(2, "M", "FF")
	ExecuteFdisk(512, "K", "VDIC-A", "P", "FF", "Part1")
	ExecuteMount("VDIC-A", "Part1")
	partitionID := mountedPartitions[0].ID

	// escribir bytes basura (0xAA) en toda la particion antes de mkfs para verificar inicializacion completa
	mounted := GetMountedPartition(partitionID)
	file, err := os.OpenFile(mounted.Path, os.O_RDWR, 0644)
	if err != nil {
		t.Fatalf("error abriendo disco: %v", err)
	}
	var mbr structs.MBR
	if err := binary.Read(file, binary.LittleEndian, &mbr); err != nil {
		file.Close()
		t.Fatalf("error leyendo MBR: %v", err)
	}
	partStart := mbr.Mbr_partitions[0].Part_start
	partSize := mbr.Mbr_partitions[0].Part_s
	if _, err := file.Seek(partStart, 0); err != nil {
		file.Close()
		t.Fatalf("error posicionando particion: %v", err)
	}
	if _, err := file.Write(bytes.Repeat([]byte{0xAA}, int(partSize))); err != nil {
		file.Close()
		t.Fatalf("error llenando particion de prueba: %v", err)
	}
	file.Close()

	// formatear con mkfs y comprobar offsets exactos y limpieza de bloques de tamano S_block_s
	ExecuteMkfs(partitionID, "full")
	sb := assertSuperblockMatchesBitmaps(t, partitionID, "post-mkfs")

	expectedBlockSize := int64(binary.Size(structs.BloqueCarpeta{}))
	if sb.S_block_s != expectedBlockSize {
		t.Fatalf("S_block_s inesperado: esperado %d, obtenido %d", expectedBlockSize, sb.S_block_s)
	}
	if sb.S_free_inodes_count != sb.S_inodes_count-2 {
		t.Fatalf("inodos libres tras mkfs inesperados: %d", sb.S_free_inodes_count)
	}
	if sb.S_free_blocks_count != sb.S_blocks_count-2 {
		t.Fatalf("bloques libres tras mkfs inesperados: %d", sb.S_free_blocks_count)
	}

	// verificar que el ultimo bloque (indice S_blocks_count - 1) fue inicializado a ceros en sus 96 bytes
	checkFile, err := os.Open(mounted.Path)
	if err != nil {
		t.Fatalf("error abriendo disco para inspeccion: %v", err)
	}
	defer checkFile.Close()

	lastBlockOffset := sb.S_block_start + ((sb.S_blocks_count - 1) * sb.S_block_s)
	if _, err := checkFile.Seek(lastBlockOffset, 0); err != nil {
		t.Fatalf("error posicionando ultimo bloque: %v", err)
	}
	lastBlockBuf := make([]byte, sb.S_block_s)
	if _, err := checkFile.Read(lastBlockBuf); err != nil {
		t.Fatalf("error leyendo ultimo bloque: %v", err)
	}
	if !bytes.Equal(lastBlockBuf, make([]byte, sb.S_block_s)) {
		t.Fatalf("el ultimo bloque del area de datos no fue inicializado completamente a ceros (desalineacion 64B vs 96B)")
	}
}

func TestSuperblockCountersStayConsistentAcrossLifecycle(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	sb0 := assertSuperblockMatchesBitmaps(t, partitionID, "inicial")

	// 1. crear directorio simple (-1 inodo, -1 bloque)
	ExecuteMkdir("/docs", false)
	sb1 := assertSuperblockMatchesBitmaps(t, partitionID, "mkdir /docs")
	if sb1.S_free_inodes_count != sb0.S_free_inodes_count-1 {
		t.Fatalf("esperado -1 inodo tras mkdir /docs: antes=%d despues=%d", sb0.S_free_inodes_count, sb1.S_free_inodes_count)
	}
	if sb1.S_free_blocks_count != sb0.S_free_blocks_count-1 {
		t.Fatalf("esperado -1 bloque tras mkdir /docs: antes=%d despues=%d", sb0.S_free_blocks_count, sb1.S_free_blocks_count)
	}

	// 2. crear directorios anidados con -p (-2 inodos, -2 bloques)
	ExecuteMkdir("/docs/a/b", true)
	sb2 := assertSuperblockMatchesBitmaps(t, partitionID, "mkdir -p /docs/a/b")
	if sb2.S_free_inodes_count != sb1.S_free_inodes_count-2 {
		t.Fatalf("esperado -2 inodos tras mkdir -p: antes=%d despues=%d", sb1.S_free_inodes_count, sb2.S_free_inodes_count)
	}

	// 3. crear archivo multi-bloque de 130 bytes (3 bloques de 64 bytes -> -1 inodo, -3 bloques)
	if err := ExecuteMkfileWithOptions("/docs/data.txt", false, 130, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("error creando /docs/data.txt: %v", err)
	}
	sb3 := assertSuperblockMatchesBitmaps(t, partitionID, "mkfile 130B")
	if sb3.S_free_inodes_count != sb2.S_free_inodes_count-1 {
		t.Fatalf("esperado -1 inodo tras mkfile: antes=%d despues=%d", sb2.S_free_inodes_count, sb3.S_free_inodes_count)
	}
	if sb3.S_free_blocks_count != sb2.S_free_blocks_count-3 {
		t.Fatalf("esperado -3 bloques tras mkfile 130B: antes=%d despues=%d", sb2.S_free_blocks_count, sb3.S_free_blocks_count)
	}

	// 4. sobrescribir /docs/data.txt reduciendolo a 40 bytes (1 bloque -> recupera 2 bloques)
	if err := ExecuteMkfileWithOptions("/docs/data.txt", false, 40, "", MkfileOptions{Interactive: false, Force: true}); err != nil {
		t.Fatalf("error sobrescribiendo /docs/data.txt: %v", err)
	}
	sb4 := assertSuperblockMatchesBitmaps(t, partitionID, "overwrite shrink 40B")
	if sb4.S_free_inodes_count != sb3.S_free_inodes_count {
		t.Fatalf("inodos libres deben mantenerse iguales al sobrescribir: antes=%d despues=%d", sb3.S_free_inodes_count, sb4.S_free_inodes_count)
	}
	if sb4.S_free_blocks_count != sb3.S_free_blocks_count+2 {
		t.Fatalf("bloques libres deben aumentar en 2 al reducir de 3 a 1 bloque: antes=%d despues=%d", sb3.S_free_blocks_count, sb4.S_free_blocks_count)
	}

	// 5. modificar users.txt agregando grupos y usuarios hasta expandir a un segundo bloque (>64 bytes)
	ExecuteMkgrp("backend")
	ExecuteMkgrp("frontend")
	ExecuteMkusr("usuario1", "clave123", "backend")
	ExecuteMkusr("usuario2", "clave456", "frontend")
	sb5 := assertSuperblockMatchesBitmaps(t, partitionID, "post mkgrp/mkusr")
	if sb5.S_free_blocks_count >= sb4.S_free_blocks_count {
		t.Fatalf("users.txt al superar 64 bytes debio asignar al menos 1 bloque adicional: antes=%d despues=%d", sb4.S_free_blocks_count, sb5.S_free_blocks_count)
	}
}
