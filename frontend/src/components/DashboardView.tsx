import React from 'react';
import type { DiskInfo, NavSection, ReportItem, SessionInfo } from '../types/extreamfs';
import { formatBytes } from '../types/extreamfs';
import { HardDriveIcon, FileTextIcon, TerminalIcon } from './Icons';

interface DashboardViewProps {
  disks: DiskInfo[];
  reports: ReportItem[];
  sessionInfo: SessionInfo | null;
  isConnected: boolean;
  isLoadingDisks: boolean;
  isLoadingReports: boolean;
  onNavigate: (section: NavSection) => void;
  onSelectReport: (report: ReportItem) => void;
}

export const DashboardView: React.FC<DashboardViewProps> = ({
  disks,
  reports,
  sessionInfo,
  onNavigate,
}) => {
  const totalCapacity = disks.reduce((sum, disk) => sum + (disk.corrupted ? 0 : disk.totalSize), 0);

  return (
    <div className="section-stack">
      <section className="card">
        <div className="card-header">
          <div className="card-title-group">
            <h2 className="card-title">Resumen del espacio de trabajo</h2>
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={() => onNavigate('terminal')}
            >
              <TerminalIcon size={15} />
              <span>Abrir terminal</span>
            </button>
          </div>
        </div>
        <div className="card-body">
          <div className="section-stack">
            <p className="card-subtitle">
              Discos activos: {disks.length}
              {sessionInfo ? ` / ${sessionInfo.maxDisks}` : ''} | Capacidad total:{' '}
              {formatBytes(totalCapacity)} | Reportes: {reports.length}
            </p>
            <div className="card-actions">
              <button
                type="button"
                className="btn btn-secondary btn-sm"
                onClick={() => onNavigate('disks')}
              >
                <HardDriveIcon size={15} />
                <span>Ver discos virtuales</span>
              </button>
              <button
                type="button"
                className="btn btn-secondary btn-sm"
                onClick={() => onNavigate('reports')}
              >
                <FileTextIcon size={15} />
                <span>Ver reportes</span>
              </button>
            </div>
          </div>
        </div>
      </section>
    </div>
  );
};
