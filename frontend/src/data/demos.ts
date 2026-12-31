import basicDemoRaw from '../../../examples/basic-demo.smia?raw';
import partitionsDemoRaw from '../../../examples/partitions-demo.smia?raw';
import reportsDemoRaw from '../../../examples/reports-demo.smia?raw';

export interface DemoExample {
  id: 'basic' | 'partitions' | 'reports';
  fileName: string;
  title: string;
  description: string;
  highlights: string[];
  script: string;
}

const normalizeScript = (raw: string): string => raw.replace(/\r\n/g, '\n').trim();

export const DEMO_EXAMPLES: DemoExample[] = [
  {
    id: 'basic',
    fileName: 'basic-demo.smia',
    title: 'Flujo basico EXT2',
    description:
      'Crea un disco de 4 MB, define una particion primaria, la monta, la formatea en EXT2, crea un grupo y usuario ficticio, escribe un archivo y lee su contenido.',
    highlights: ['1 disco (4 MB)', 'Formateo EXT2', 'Usuarios y archivos'],
    script: normalizeScript(basicDemoRaw),
  },
  {
    id: 'partitions',
    fileName: 'partitions-demo.smia',
    title: 'Particiones primarias, extendida y logicas',
    description:
      'Configura un disco de 6 MB con dos particiones primarias, una extendida y tres logicas encadenadas por EBR, monta ambas primarias y genera reportes DISK y MBR.',
    highlights: ['6 particiones (2P / 1E / 3L)', '2 montajes', '2 reportes HTML'],
    script: normalizeScript(partitionsDemoRaw),
  },
  {
    id: 'reports',
    fileName: 'reports-demo.smia',
    title: 'Reportes visuales HTML y TXT',
    description:
      'Prepara un sistema EXT2 de 5 MB con directorios y archivos de prueba para generar seis reportes: DISK, Superbloque, Tree, LS (HTML), File y Bitmap de inodos (TXT).',
    highlights: ['1 disco (5 MB)', '4 reportes HTML', '2 reportes TXT'],
    script: normalizeScript(reportsDemoRaw),
  },
];

export const countExecutableCommands = (script: string): number =>
  script
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0 && !line.startsWith('#')).length;
