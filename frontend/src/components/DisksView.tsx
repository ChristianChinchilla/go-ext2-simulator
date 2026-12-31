import React from 'react';
import type { DiskInfo, NavSection, PartitionInfo } from '../types/extreamfs';
import { formatBytes } from '../types/extreamfs';
import {
  AlertCircleIcon,
  CloseIcon,
  HardDriveIcon,
  RefreshIcon,
  TerminalIcon,
} from './Icons';

interface DisksViewProps {
  disks: DiskInfo[];
  isLoading: boolean;
  isConnected: boolean;
  isExecuting: boolean;
  disksError: string | null;
  actionError: string | null;
  actionKey: string | null;
  onRefresh: () => void;
  onDismissActionError: () => void;
  onToggleMount: (diskName: string, partition: PartitionInfo) => void;
  onNavigateTerminal: (section: NavSection) => void;
}

export const DisksView: React.FC<DisksViewProps> = ({
  disks,
  isLoading,
  isConnected,
  isExecuting,
  disksError,
  actionError,
  actionKey,
  onRefresh,
  onDismissActionError,
  onToggleMount,
  onNavigateTerminal,
}) => {
  return (
    <div className="section-stack">
      {/* Error persistente de montaje/desmontaje hasta que el usuario lo cierre o realice otra accion */}
      {actionError && (
        <div className="alert alert-danger" role="alert" data-testid="disk-action-error">
          <div className="alert-content">
            <AlertCircleIcon size={16} className="alert-icon" />
            <div>
              <strong>Error en operacion de particion:</strong> {actionError}
            </div>
          </div>
          <button
            type="button"
            className="alert-dismiss"
            onClick={onDismissActionError}
            aria-label="Cerrar mensaje de error"
          >
            <CloseIcon size={16} />
          </button>
        </div>
      )}

      {disksError && (
        <div className="alert alert-danger" role="alert">
          <div className="alert-content">
            <AlertCircleIcon size={16} className="alert-icon" />
            <span>{disksError}</span>
          </div>
        </div>
      )}

      <section className="card" aria-label="Administrador de discos virtuales">
        <div className="card-header">
          <div className="card-title-group">
            <HardDriveIcon size={18} />
            <h2 className="card-title">Discos virtuales</h2>
            <span className="badge badge-neutral">{disks.length}</span>
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={onRefresh}
              disabled={!isConnected || isLoading}
            >
              <RefreshIcon size={14} />
              <span>{isLoading ? 'Actualizando...' : 'Actualizar'}</span>
            </button>
          </div>
        </div>

        <div className="card-body">
          {isLoading && disks.length === 0 ? (
            <div className="empty-state">
              <p className="empty-state-title">Cargando discos virtuales...</p>
            </div>
          ) : disks.length === 0 ? (
            <div className="empty-state">
              <div className="empty-state-icon">
                <HardDriveIcon size={20} />
              </div>
              <p className="empty-state-title">No hay discos virtuales en esta sesion</p>
              <p className="empty-state-text">
                Ejecuta el comando mkdisk desde la terminal para crear un disco virtual y visualizar sus particiones.
              </p>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                onClick={() => onNavigateTerminal('terminal')}
              >
                <TerminalIcon size={14} />
                <span>Abrir terminal</span>
              </button>
            </div>
          ) : (
            <div className="disks-list">
              {disks.map((disk) => (
                <article
                  key={disk.name}
                  className={`disk-item-card ${disk.corrupted ? 'corrupted' : ''}`}
                >
                  <div className="disk-item-header">
                    <div className="disk-item-identity">
                      <h3 className="disk-item-name">{disk.name}</h3>
                      {!disk.corrupted && (
                        <>
                          <span className="badge badge-neutral">Ajuste {disk.fit}</span>
                          <span
                            className={`badge ${
                              disk.mountedCount > 0 ? 'badge-success' : 'badge-neutral'
                            }`}
                          >
                            {disk.mountedCount > 0
                              ? `${disk.mountedCount} montada(s)`
                              : 'Sin montar'}
                          </span>
                        </>
                      )}
                    </div>

                    {!disk.corrupted && (
                      <div className="disk-metrics-strip">
                        <div className="disk-metric-cell">
                          <span className="disk-metric-label">Total</span>
                          <strong className="disk-metric-val">
                            {formatBytes(disk.totalSize)}
                          </strong>
                        </div>
                        <div className="disk-metric-cell">
                          <span className="disk-metric-label">Ocupado</span>
                          <strong className="disk-metric-val">
                            {formatBytes(disk.usedSize)} ({disk.usedPercentage.toFixed(1)}%)
                          </strong>
                        </div>
                        <div className="disk-metric-cell">
                          <span className="disk-metric-label">Libre</span>
                          <strong className="disk-metric-val">
                            {formatBytes(disk.freeSize)}
                          </strong>
                        </div>
                      </div>
                    )}
                  </div>

                  {disk.corrupted ? (
                    <div className="alert alert-danger" role="alert">
                      <div className="alert-content">
                        <AlertCircleIcon size={16} className="alert-icon" />
                        <span>
                          Disco invalido o corrupto: {disk.error || 'estructura MBR no valida'}
                        </span>
                      </div>
                    </div>
                  ) : (
                    <>
                      {/* Barra proporcional de particiones y espacio libre */}
                      <div className="disk-visual-block">
                        <div
                          className="disk-bar disk-bar-lg"
                          role="img"
                          aria-label={`Distribucion de ${disk.name}`}
                        >
                          {disk.segments.map((seg, idx) => (
                            <div
                              key={`${disk.name}-seg-${idx}`}
                              className={`disk-bar-segment seg-${seg.type}`}
                              style={{
                                flex: `${Math.max(seg.size, 1)} 1 0%`,
                                minWidth:
                                  seg.type === 'mbr' || seg.type === 'ebr' ? '7px' : '2px',
                              }}
                              title={`${seg.name} (${seg.type.toUpperCase()}) | Inicio: ${seg.start} B | Tamano: ${formatBytes(seg.size)} (${seg.percentage.toFixed(2)}%)`}
                            >
                              {seg.percentage >= 8 && (
                                <span className="disk-bar-label">
                                  {seg.name} ({seg.percentage.toFixed(0)}%)
                                </span>
                              )}
                            </div>
                          ))}
                        </div>

                        <div className="disk-legend">
                          <span className="disk-legend-item">
                            <i className="disk-legend-dot seg-mbr" />
                            MBR
                          </span>
                          <span className="disk-legend-item">
                            <i className="disk-legend-dot seg-primary" />
                            Primaria
                          </span>
                          <span className="disk-legend-item">
                            <i className="disk-legend-dot seg-extended" />
                            Extendida
                          </span>
                          <span className="disk-legend-item">
                            <i className="disk-legend-dot seg-ebr" />
                            EBR
                          </span>
                          <span className="disk-legend-item">
                            <i className="disk-legend-dot seg-logical" />
                            Logica
                          </span>
                          <span className="disk-legend-item">
                            <i className="disk-legend-dot seg-free" />
                            Libre
                          </span>
                        </div>
                      </div>

                      {/* Tabla de particiones */}
                      {disk.partitions.length === 0 ? (
                        <div className="disk-no-partitions">
                          Sin particiones creadas. Ejecuta fdisk en la terminal para particionar este disco.
                        </div>
                      ) : (
                        <div className="partitions-table-wrap">
                          <table className="partitions-table">
                            <thead>
                              <tr>
                                <th>Particion</th>
                                <th>Tipo</th>
                                <th>Tamano</th>
                                <th>Inicio</th>
                                <th>Ajuste</th>
                                <th>Estado</th>
                                <th className="col-action">Accion</th>
                              </tr>
                            </thead>
                            <tbody>
                              {disk.partitions.map((part) => {
                                const isBusy =
                                  actionKey === `${disk.name}:${part.name}` || isExecuting;
                                return (
                                  <React.Fragment key={`${disk.name}-${part.name}-${part.start}`}>
                                    <tr>
                                      <td>
                                        <code className="mono-strong">{part.name}</code>
                                      </td>
                                      <td>
                                        <span
                                          className={`badge ${
                                            part.type === 'E' ? 'badge-warning' : 'badge-primary'
                                          }`}
                                        >
                                          {part.type === 'E' ? 'Extendida' : 'Primaria'}
                                        </span>
                                      </td>
                                      <td className="mono-cell">
                                        {formatBytes(part.size)} ({part.percentage.toFixed(1)}%)
                                      </td>
                                      <td className="mono-cell">{part.start} B</td>
                                      <td className="mono-cell">{part.fit}</td>
                                      <td>
                                        {part.type === 'P' ? (
                                          <div className="status-cell-group">
                                            <span
                                              className={`badge ${
                                                part.mounted ? 'badge-success' : 'badge-neutral'
                                              }`}
                                            >
                                              {part.mounted
                                                ? `Montada: ${part.mountId}`
                                                : 'Sin montar'}
                                            </span>
                                            {part.hasSession && (
                                              <span className="badge badge-warning">
                                                Sesion activa
                                              </span>
                                            )}
                                          </div>
                                        ) : (
                                          <span className="badge badge-neutral">
                                            Contenedor ({part.logical ? part.logical.length : 0}{' '}
                                            logica(s))
                                          </span>
                                        )}
                                      </td>
                                      <td className="col-action">
                                        {part.type === 'P' ? (
                                          <button
                                            type="button"
                                            className={`btn btn-sm ${
                                              part.mounted
                                                ? 'btn-danger-outline'
                                                : 'btn-primary'
                                            }`}
                                            onClick={() => onToggleMount(disk.name, part)}
                                            disabled={!isConnected || isBusy}
                                          >
                                            {isBusy
                                              ? 'Procesando...'
                                              : part.mounted
                                                ? 'Desmontar'
                                                : 'Montar'}
                                          </button>
                                        ) : (
                                          <span className="mono-muted">-</span>
                                        )}
                                      </td>
                                    </tr>

                                    {part.type === 'E' &&
                                      part.logical &&
                                      part.logical.map((logical) => (
                                        <tr
                                          key={`${disk.name}-${part.name}-${logical.name}-${logical.start}`}
                                          className="logical-table-row"
                                        >
                                          <td className="logical-name-cell">
                                            <span className="logical-indent" aria-hidden="true" />
                                            <code className="mono-strong">{logical.name}</code>
                                          </td>
                                          <td>
                                            <span className="badge badge-info">Logica</span>
                                          </td>
                                          <td className="mono-cell">
                                            {formatBytes(logical.size)} (
                                            {logical.percentage.toFixed(1)}%)
                                          </td>
                                          <td className="mono-cell">
                                            {logical.start} B{' '}
                                            <span className="mono-muted">
                                              (EBR: {logical.ebrStart} B)
                                            </span>
                                          </td>
                                          <td className="mono-cell">{logical.fit}</td>
                                          <td>
                                            <span className="badge badge-neutral">
                                              {logical.status}
                                            </span>
                                          </td>
                                          <td className="col-action">
                                            <span className="mono-muted">-</span>
                                          </td>
                                        </tr>
                                      ))}
                                  </React.Fragment>
                                );
                              })}
                            </tbody>
                          </table>
                        </div>
                      )}
                    </>
                  )}
                </article>
              ))}
            </div>
          )}
        </div>
      </section>
    </div>
  );
};
