import React, { useState } from 'react';
import type { DiskInfo, NavSection, ReportItem, SessionInfo } from '../types/extreamfs';
import type { DemoExample } from '../data/demos';
import {
  formatBytes,
  formatDurationMinutes,
  formatShortSessionId,
} from '../types/extreamfs';
import {
  AlertCircleIcon,
  ArrowRightIcon,
  DatabaseIcon,
  EyeIcon,
  FileTextIcon,
  HardDriveIcon,
  LayersIcon,
  PlayIcon,
  ShieldCheckIcon,
  TerminalIcon,
} from './Icons';
import { DemoSelectorModal } from './DemoSelectorModal';

interface DashboardViewProps {
  disks: DiskInfo[];
  reports: ReportItem[];
  sessionInfo: SessionInfo | null;
  isConnected: boolean;
  isLoadingDisks: boolean;
  isLoadingReports: boolean;
  disksError: string | null;
  reportsError: string | null;
  isCreatingDemoSession: boolean;
  demoSessionError: string | null;
  onNavigate: (section: NavSection) => void;
  onSelectReport: (report: ReportItem) => void;
  onLoadDemo: (demo: DemoExample) => void;
  onStartNewSessionAndLoadDemo: (demo: DemoExample) => Promise<boolean>;
  onClearDemoSessionError: () => void;
}

export const DashboardView: React.FC<DashboardViewProps> = ({
  disks,
  reports,
  sessionInfo,
  isConnected,
  isLoadingDisks,
  isLoadingReports,
  disksError,
  reportsError,
  isCreatingDemoSession,
  demoSessionError,
  onNavigate,
  onSelectReport,
  onLoadDemo,
  onStartNewSessionAndLoadDemo,
  onClearDemoSessionError,
}) => {
  const [isDemoModalOpen, setIsDemoModalOpen] = useState(false);
  const validDisks = disks.filter((d) => !d.corrupted);
  const corruptedCount = disks.length - validDisks.length;

  let primaryCount = 0;
  let extendedCount = 0;
  let logicalCount = 0;
  let mountedCount = 0;
  let activeSessionPartitions = 0;

  for (const disk of validDisks) {
    mountedCount += disk.mountedCount;
    for (const part of disk.partitions) {
      if (part.type === 'E') {
        extendedCount += 1;
        if (part.logical) {
          logicalCount += part.logical.length;
        }
      } else {
        primaryCount += 1;
      }
      if (part.hasSession) {
        activeSessionPartitions += 1;
      }
    }
  }

  const totalPartitions = primaryCount + extendedCount + logicalCount;
  const totalCapacity = validDisks.reduce((sum, d) => sum + d.totalSize, 0);
  const usedCapacity = validDisks.reduce((sum, d) => sum + d.usedSize, 0);
  const freeCapacity = validDisks.reduce((sum, d) => sum + d.freeSize, 0);
  const usedPercent = totalCapacity > 0 ? (usedCapacity / totalCapacity) * 100 : 0;

  const htmlReportsCount = reports.filter((r) => r.format === 'html').length;
  const txtReportsCount = reports.filter((r) => r.format !== 'html').length;
  const recentReports = reports.slice(0, 5);

  const workspaceUsedBytes =
    disks.reduce((sum, d) => sum + d.totalSize, 0) +
    reports.reduce((sum, r) => sum + r.sizeBytes, 0);
  const workspaceQuotaPct =
    sessionInfo && sessionInfo.maxStorageBytes > 0
      ? Math.min(100, (workspaceUsedBytes / sessionInfo.maxStorageBytes) * 100)
      : 0;

  return (
    <div className="section-stack">
      {/* Banner de acceso rapido al modo de demostracion */}
      <section className="card demo-banner-card" aria-label="Modo de demostracion">
        <div className="demo-banner-body">
          <div className="demo-banner-text">
            <h2 className="demo-banner-title">Explora ExtreamFS con ejemplos guiados</h2>
            <p className="demo-banner-subtitle">
              Carga un script de demostracion en la terminal para revisar los comandos y probar discos, particiones y reportes EXT2 en tu sesion aislada.
            </p>
          </div>
          <div className="demo-banner-actions">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => setIsDemoModalOpen(true)}
            >
              <PlayIcon size={15} />
              <span>Cargar demostracion</span>
            </button>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => onNavigate('terminal')}
            >
              <TerminalIcon size={15} />
              <span>Ir a la terminal</span>
            </button>
          </div>
        </div>
      </section>

      {(disksError || reportsError) && (
        <div className="alert alert-danger" role="alert">
          <div className="alert-content">
            <AlertCircleIcon size={16} className="alert-icon" />
            <span>{disksError || reportsError}</span>
          </div>
        </div>
      )}

      {/* Tarjetas de metricas reales */}
      <section className="kpi-grid" aria-label="Metricas del espacio de trabajo">
        <article className="kpi-card">
          <div className="kpi-header">
            <span className="kpi-label">Discos virtuales</span>
            <span className="kpi-icon kpi-icon-blue">
              <HardDriveIcon size={17} />
            </span>
          </div>
          <div className="kpi-value">
            {isLoadingDisks && disks.length === 0 ? '...' : disks.length}
          </div>
          <div className="kpi-meta">
            {sessionInfo ? `Limite de sesion: ${sessionInfo.maxDisks}` : 'Sin limite disponible'}
            {corruptedCount > 0 ? ` | ${corruptedCount} con error` : ''}
          </div>
        </article>

        <article className="kpi-card">
          <div className="kpi-header">
            <span className="kpi-label">Particiones</span>
            <span className="kpi-icon kpi-icon-cyan">
              <LayersIcon size={17} />
            </span>
          </div>
          <div className="kpi-value">
            {isLoadingDisks && disks.length === 0 ? '...' : totalPartitions}
          </div>
          <div className="kpi-meta">
            {primaryCount}P / {extendedCount}E / {logicalCount}L | {mountedCount} montada(s)
          </div>
        </article>

        <article className="kpi-card">
          <div className="kpi-header">
            <span className="kpi-label">Capacidad asignada</span>
            <span className="kpi-icon kpi-icon-indigo">
              <DatabaseIcon size={17} />
            </span>
          </div>
          <div className="kpi-value">{formatBytes(totalCapacity)}</div>
          <div className="kpi-meta">
            Ocupado: {formatBytes(usedCapacity)} ({usedPercent.toFixed(1)}%) | Libre:{' '}
            {formatBytes(freeCapacity)}
          </div>
        </article>

        <article className="kpi-card">
          <div className="kpi-header">
            <span className="kpi-label">Reportes generados</span>
            <span className="kpi-icon kpi-icon-green">
              <FileTextIcon size={17} />
            </span>
          </div>
          <div className="kpi-value">
            {isLoadingReports && reports.length === 0 ? '...' : reports.length}
          </div>
          <div className="kpi-meta">
            {htmlReportsCount} HTML | {txtReportsCount} TXT
          </div>
        </article>
      </section>

      {/* Paneles de resumen real */}
      <div className="dashboard-columns">
        <section className="card" aria-label="Resumen de discos virtuales">
          <div className="card-header">
            <div className="card-title-group">
              <HardDriveIcon size={17} />
              <h2 className="card-title">Discos virtuales</h2>
            </div>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => onNavigate('disks')}
            >
              <span>Administrar</span>
              <ArrowRightIcon size={14} />
            </button>
          </div>

          <div className="card-body">
            {isLoadingDisks && disks.length === 0 ? (
              <div className="empty-state">
                <p className="empty-state-title">Cargando discos...</p>
              </div>
            ) : disks.length === 0 ? (
              <div className="empty-state">
                <div className="empty-state-icon">
                  <HardDriveIcon size={20} />
                </div>
                <p className="empty-state-title">Sin discos en esta sesion</p>
                <p className="empty-state-text">
                  Crea un disco virtual con mkdisk desde la terminal para comenzar a particionar y formatear.
                </p>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={() => onNavigate('terminal')}
                >
                  <TerminalIcon size={14} />
                  <span>Abrir terminal</span>
                </button>
              </div>
            ) : (
              <div className="dashboard-list">
                {disks.map((disk) => (
                  <div key={disk.name} className="dashboard-disk-row">
                    <div className="dashboard-disk-top">
                      <div className="card-title-group">
                        <code className="mono-strong">{disk.name}</code>
                        {disk.corrupted ? (
                          <span className="badge badge-danger">Corrupto</span>
                        ) : (
                          <span
                            className={`badge ${
                              disk.mountedCount > 0 ? 'badge-success' : 'badge-neutral'
                            }`}
                          >
                            {disk.mountedCount > 0
                              ? `${disk.mountedCount} montada(s)`
                              : 'Sin montar'}
                          </span>
                        )}
                      </div>
                      <span className="mono-muted">
                        {formatBytes(disk.usedSize)} / {formatBytes(disk.totalSize)}
                      </span>
                    </div>

                    {!disk.corrupted && (
                      <div
                        className="disk-bar disk-bar-sm"
                        role="img"
                        aria-label={`Distribucion de ${disk.name}`}
                      >
                        {disk.segments.map((seg, idx) => (
                          <div
                            key={`${disk.name}-mini-${idx}`}
                            className={`disk-bar-segment seg-${seg.type}`}
                            style={{
                              flex: `${Math.max(seg.size, 1)} 1 0%`,
                              minWidth: seg.type === 'mbr' || seg.type === 'ebr' ? '4px' : '2px',
                            }}
                            title={`${seg.name}: ${formatBytes(seg.size)} (${seg.percentage.toFixed(1)}%)`}
                          />
                        ))}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        </section>

        <section className="card" aria-label="Reportes recientes">
          <div className="card-header">
            <div className="card-title-group">
              <FileTextIcon size={17} />
              <h2 className="card-title">Reportes recientes</h2>
            </div>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => onNavigate('reports')}
            >
              <span>Ver todos</span>
              <ArrowRightIcon size={14} />
            </button>
          </div>

          <div className="card-body">
            {isLoadingReports && reports.length === 0 ? (
              <div className="empty-state">
                <p className="empty-state-title">Cargando reportes...</p>
              </div>
            ) : recentReports.length === 0 ? (
              <div className="empty-state">
                <div className="empty-state-icon">
                  <FileTextIcon size={20} />
                </div>
                <p className="empty-state-title">Sin reportes generados</p>
                <p className="empty-state-text">
                  Usa el comando rep en la terminal para generar reportes MBR, DISK, SB, TREE, FILE o LS.
                </p>
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={() => onNavigate('terminal')}
                >
                  <TerminalIcon size={14} />
                  <span>Ir a la terminal</span>
                </button>
              </div>
            ) : (
              <div className="dashboard-list">
                {recentReports.map((report) => (
                  <div key={report.id} className="dashboard-report-row">
                    <div className="dashboard-report-info">
                      <code className="mono-strong">{report.name}</code>
                      <div className="dashboard-report-meta">
                        <span className="badge badge-primary">{report.type.toUpperCase()}</span>
                        <span className="badge badge-neutral">{report.format.toUpperCase()}</span>
                        <span className="mono-muted">{formatBytes(report.sizeBytes)}</span>
                      </div>
                    </div>
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      onClick={() => onSelectReport(report)}
                    >
                      <EyeIcon size={14} />
                      <span>Ver</span>
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </section>
      </div>

      {/* Estado real de sesion y cuota */}
      <section className="card" aria-label="Estado de la sesion y cuota del workspace">
        <div className="card-header">
          <div className="card-title-group">
            <ShieldCheckIcon size={17} />
            <h2 className="card-title">Estado de la sesion y recursos del espacio de trabajo</h2>
          </div>
          <span className={`badge ${isConnected && sessionInfo ? 'badge-success' : 'badge-danger'}`}>
            {isConnected && sessionInfo ? 'Aislamiento activo' : 'Desconectado'}
          </span>
        </div>

        <div className="card-body">
          <div className="session-summary-grid">
            <div className="session-metric">
              <span className="session-metric-label">Identificador de sesion</span>
              <code className="session-metric-value">
                {sessionInfo ? formatShortSessionId(sessionInfo.sessionId) : 'Sin sesion'}
              </code>
            </div>
            <div className="session-metric">
              <span className="session-metric-label">Vigencia estimada</span>
              <span className="session-metric-value">
                {sessionInfo ? formatDurationMinutes(sessionInfo.expiresInSeconds) : '-'}
              </span>
            </div>
            <div className="session-metric">
              <span className="session-metric-label">Sesiones EXT2 iniciadas</span>
              <span className="session-metric-value">
                {activeSessionPartitions > 0
                  ? `${activeSessionPartitions} particion(es)`
                  : 'Ninguna'}
              </span>
            </div>
            <div className="session-metric">
              <span className="session-metric-label">Uso de cuota de almacenamiento</span>
              <span className="session-metric-value">
                {formatBytes(workspaceUsedBytes)}
                {sessionInfo ? ` / ${formatBytes(sessionInfo.maxStorageBytes)}` : ''}
              </span>
              {sessionInfo && (
                <div className="quota-track" aria-hidden="true">
                  <div
                    className="quota-fill"
                    style={{ width: `${workspaceQuotaPct.toFixed(1)}%` }}
                  />
                </div>
              )}
            </div>
          </div>
        </div>
      </section>

      <DemoSelectorModal
        isOpen={isDemoModalOpen}
        existingDisksCount={disks.length}
        existingReportsCount={reports.length}
        isCreatingSession={isCreatingDemoSession}
        sessionError={demoSessionError}
        onClose={() => {
          onClearDemoSessionError();
          setIsDemoModalOpen(false);
        }}
        onSelectDemo={(demo) => {
          onClearDemoSessionError();
          setIsDemoModalOpen(false);
          onLoadDemo(demo);
        }}
        onStartNewSessionAndLoadDemo={async (demo) => {
          const ok = await onStartNewSessionAndLoadDemo(demo);
          if (ok) {
            setIsDemoModalOpen(false);
          }
        }}
      />
    </div>
  );
};
