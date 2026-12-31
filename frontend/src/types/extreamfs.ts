export type NavSection = 'dashboard' | 'terminal' | 'disks' | 'reports';

export interface CommandResult {
  id: string;
  command: string;
  output: string;
  timestamp: string;
  isError?: boolean;
}

export interface BackendResponse {
  success: boolean;
  output: string;
  error?: string;
}

export interface SessionInfo {
  sessionId: string;
  expiresInSeconds: number;
  maxDisks: number;
  maxStorageBytes: number;
}

export interface SessionApiResponse {
  success: boolean;
  sessionId?: string;
  expiresInSeconds?: number;
  maxDisks?: number;
  maxStorageBytes?: number;
  message?: string;
  error?: string;
}

export interface ReportItem {
  id: string;
  name: string;
  type: string;
  format: 'html' | 'txt' | string;
  displayPath: string;
  sizeBytes: number;
  updatedAt: string;
}

export interface ReportsListResponse {
  success: boolean;
  reports?: ReportItem[];
  error?: string;
}

export interface LogicalPartitionInfo {
  name: string;
  type: string;
  fit: string;
  start: number;
  size: number;
  ebrStart: number;
  ebrSize: number;
  status: string;
  percentage: number;
}

export interface PartitionInfo {
  name: string;
  type: string;
  fit: string;
  start: number;
  size: number;
  status: string;
  mounted: boolean;
  mountId?: string;
  hasSession: boolean;
  percentage: number;
  logical?: LogicalPartitionInfo[];
}

export interface DiskSegmentInfo {
  type: 'mbr' | 'primary' | 'extended' | 'logical' | 'ebr' | 'free' | string;
  name: string;
  start: number;
  size: number;
  percentage: number;
}

export interface DiskInfo {
  name: string;
  totalSize: number;
  usedSize: number;
  freeSize: number;
  usedPercentage: number;
  fit: string;
  signature: number;
  mountedCount: number;
  corrupted?: boolean;
  error?: string;
  partitions: PartitionInfo[];
  segments: DiskSegmentInfo[];
}

export interface DisksListResponse {
  success: boolean;
  disks?: DiskInfo[];
  error?: string;
}

export const DISK_MUTATING_COMMAND_PATTERN =
  /^(mkdisk|rmdisk|fdisk|mount|unmount|mkfs|login|logout)(\s|$)/i;

export const isRepCommand = (command: string): boolean => /^rep(\s|$)/i.test(command.trim());

export const formatBytes = (bytes: number): string => {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
};

export const quoteCommandArg = (value: string): string => {
  if (/\s/.test(value)) {
    return `"${value.replace(/"/g, '')}"`;
  }
  return value;
};

export const formatShortSessionId = (sessionId: string): string => {
  if (!sessionId) return '';
  if (sessionId.length <= 12) return sessionId;
  return `${sessionId.slice(0, 8)}...${sessionId.slice(-4)}`;
};

export const formatDurationMinutes = (seconds: number): string => {
  if (!Number.isFinite(seconds) || seconds <= 0) return '0 min';
  const mins = Math.ceil(seconds / 60);
  return `${mins} min`;
};
