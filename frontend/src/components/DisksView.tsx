import React from 'react';
import type { DiskInfo, PartitionInfo } from '../types/extreamfs';
import { formatBytes } from '../types/extreamfs';
import { AlertCircleIcon, CloseIcon, HardDriveIcon, RefreshIcon } from './Icons';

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
}) => {
  return (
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

      <div className="card-body section-stack">
        {actionError && (
          <div className="alert alert-danger" role="alert">
            <div className="alert-content">
              <AlertCircleIcon size={16} className="alert-icon" />
              <span>{actionError}</span>
            </div>
            <button
              type="button"
              className="alert-dismiss"
              onClick={onDismissActionError}
              aria-label="Cerrar error"
            >
              <CloseIcon size={15} />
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
              Ejecuta el comando mkdisk desde la terminal para crear un disco virtual y gestionar sus particiones.
            </p>
          </div>
        ) : (
          disks.map((disk) => (
            <article key={disk.name} className="card">
              <div className="card-header">
                <div className="card-title-group">
                  <h3 className="card-title">{disk.name}</h3>
                  {!disk.corrupted && (
                    <span className="badge badge-neutral">Ajuste {disk.fit}</span>
                  )}
                  <span className={`badge ${disk.mountedCount > 0 ? 'badge-success' : 'badge-neutral'}`}>
                    {disk.mountedCount > 0 ? `${disk.mountedCount} montada(s)` : 'Sin montar'}
                  </span>
                </div>
                <span className="card-subtitle">
                  Total: {formatBytes(disk.totalSize)} | Ocupado: {formatBytes(disk.usedSize)} ({disk.usedPercentage.toFixed(1)}%) | Libre: {formatBytes(disk.freeSize)}
                </span>
              </div>

              <div className="card-body section-stack">
                {disk.corrupted ? (
                  <div className="alert alert-danger" role="alert">
                    <div className="alert-content">
                      <AlertCircleIcon size={16} className="alert-icon" />
                      <span>Disco invalido o corrupto: {disk.error}</span>
                    </div>
                  </div>
                ) : (
                  <>
                    <div className="disk-bar" role="img" aria-label={`Distribucion de ${disk.name}`}>
                      {disk.segments.map((seg, idx) => (
                        <div
                          key={`${disk.name}-seg-${idx}`}
                          className={`disk-bar-segment seg-${seg.type}`}
                          style={{
                            flex: `${Math.max(seg.size, 1)} 1 0%`,
                            minWidth: seg.type === 'mbr' || seg.type === 'ebr' ? '6px' : '2px',
                          }}
                          title={`${seg.name} (${seg.type.toUpperCase()}): ${formatBytes(seg.size)} (${seg.percentage.toFixed(2)}%)`}
                        >
                          {seg.percentage >= 8 && (
                            <span className="disk-bar-label">{seg.name}</span>
                          )}
                        </div>
                      ))}
                    </div>

                    {disk.partitions.map((part) => {
                      const isBusy = actionKey === `${disk.name}:${part.name}` || isExecuting;
                      return (
                        <div key={`${disk.name}-${part.name}-${part.start}`} className="card-header">
                          <div className="card-title-group">
                            <strong>{part.name}</strong>
                            <span className="badge badge-primary">
                              {part.type === 'E' ? 'Extendida' : 'Primaria'}
                            </span>
                            <span className="card-subtitle">
                              {formatBytes(part.size)} ({part.percentage.toFixed(1)}%)
                            </span>
                          </div>
                          <div className="card-actions">
                            {part.type === 'P' && (
                              <>
                                <span className={`badge ${part.mounted ? 'badge-primary' : 'badge-neutral'}`}>
                                  {part.mounted ? `Montada: ${part.mountId}` : 'Sin montar'}
                                </span>
                                {part.hasSession && (
                                  <span className="badge badge-warning">Sesion activa</span>
                                )}
                                <button
                                  type="button"
                                  className={`btn btn-sm ${part.mounted ? 'btn-danger-outline' : 'btn-primary'}`}
                                  onClick={() => onToggleMount(disk.name, part)}
                                  disabled={!isConnected || isBusy}
                                >
                                  {isBusy ? 'Procesando...' : part.mounted ? 'Desmontar' : 'Montar'}
                                </button>
                              </>
                            )}
                          </div>
                        </div>
                      );
                    })}
                  </>
                )}
              </div>
            </article>
          ))
        )}
      </div>
    </section>
  );
};
