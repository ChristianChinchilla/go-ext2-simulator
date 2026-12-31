import React, { useMemo, useState } from 'react';
import type { ReportItem } from '../types/extreamfs';
import { formatBytes } from '../types/extreamfs';
import {
  AlertCircleIcon,
  CloseIcon,
  DownloadIcon,
  EyeIcon,
  FileTextIcon,
  RefreshIcon,
  ShieldCheckIcon,
  ZoomInIcon,
  ZoomOutIcon,
} from './Icons';

interface ReportsViewProps {
  reports: ReportItem[];
  isLoadingList: boolean;
  isConnected: boolean;
  reportsError: string | null;
  selectedReport: ReportItem | null;
  reportContent: string;
  isLoadingContent: boolean;
  contentError: string | null;
  onRefresh: () => void;
  onViewReport: (report: ReportItem) => void;
  onDownloadReport: (report: ReportItem) => void;
  onCloseReport: () => void;
}

type FormatFilter = 'all' | 'html' | 'txt';

const MIN_ZOOM = 55;
const MAX_ZOOM = 160;
const ZOOM_STEP = 15;

// Inyecta solo CSS puro dentro del srcDoc para ocultar botones JS no operativos en sandbox
// y aplicar zoom seguro sin habilitar allow-scripts ni allow-same-origin.
const buildSandboxedReportHtml = (rawHtml: string, zoomPercent: number): string => {
  if (!rawHtml) return '';
  const clamped = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, zoomPercent));
  const scale = (clamped / 100).toFixed(2);
  const styleBlock = `<style data-extreamfs-sandbox="true">.tree-controls{display:none!important;}body{zoom:${scale};}</style>`;

  const headCloseIdx = rawHtml.search(/<\/head>/i);
  if (headCloseIdx !== -1) {
    return `${rawHtml.slice(0, headCloseIdx)}${styleBlock}${rawHtml.slice(headCloseIdx)}`;
  }
  return `${styleBlock}${rawHtml}`;
};

export const ReportsView: React.FC<ReportsViewProps> = ({
  reports,
  isLoadingList,
  isConnected,
  reportsError,
  selectedReport,
  reportContent,
  isLoadingContent,
  contentError,
  onRefresh,
  onViewReport,
  onDownloadReport,
  onCloseReport,
}) => {
  const [formatFilter, setFormatFilter] = useState<FormatFilter>('all');
  const [zoomPercent, setZoomPercent] = useState<number>(100);
  const [resetCounter, setResetCounter] = useState<number>(0);

  const htmlCount = reports.filter((r) => r.format === 'html').length;
  const txtCount = reports.filter((r) => r.format !== 'html').length;

  const filteredReports = reports.filter((report) => {
    if (formatFilter === 'html') return report.format === 'html';
    if (formatFilter === 'txt') return report.format !== 'html';
    return true;
  });

  const handleSelectReport = (report: ReportItem) => {
    setZoomPercent(100);
    setResetCounter((prev) => prev + 1);
    onViewReport(report);
  };

  const handleZoomOut = () => {
    setZoomPercent((prev) => Math.max(MIN_ZOOM, prev - ZOOM_STEP));
  };

  const handleZoomIn = () => {
    setZoomPercent((prev) => Math.min(MAX_ZOOM, prev + ZOOM_STEP));
  };

  const handleResetView = () => {
    setZoomPercent(100);
    setResetCounter((prev) => prev + 1);
  };

  const sandboxedHtml = useMemo(() => {
    if (!selectedReport || selectedReport.format !== 'html') return '';
    return buildSandboxedReportHtml(reportContent, zoomPercent);
  }, [reportContent, selectedReport, zoomPercent]);

  return (
    <div className="reports-layout">
      {/* Panel izquierdo: listado y filtros */}
      <section className="card reports-sidebar-card" aria-label="Listado de reportes">
        <div className="card-header">
          <div className="card-title-group">
            <FileTextIcon size={17} />
            <h2 className="card-title">Reportes</h2>
            <span className="badge badge-neutral">{reports.length}</span>
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={onRefresh}
              disabled={!isConnected || isLoadingList}
            >
              <RefreshIcon size={14} />
              <span>{isLoadingList ? 'Actualizando...' : 'Actualizar'}</span>
            </button>
          </div>
        </div>

        <div className="reports-filter-bar" role="tablist" aria-label="Filtrar por formato">
          <button
            type="button"
            role="tab"
            aria-selected={formatFilter === 'all'}
            className={`filter-chip ${formatFilter === 'all' ? 'active' : ''}`}
            onClick={() => setFormatFilter('all')}
          >
            Todos ({reports.length})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={formatFilter === 'html'}
            className={`filter-chip ${formatFilter === 'html' ? 'active' : ''}`}
            onClick={() => setFormatFilter('html')}
          >
            HTML ({htmlCount})
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={formatFilter === 'txt'}
            className={`filter-chip ${formatFilter === 'txt' ? 'active' : ''}`}
            onClick={() => setFormatFilter('txt')}
          >
            TXT ({txtCount})
          </button>
        </div>

        <div className="reports-list-scroll">
          {reportsError && (
            <div className="alert alert-danger" role="alert">
              <div className="alert-content">
                <AlertCircleIcon size={16} className="alert-icon" />
                <span>{reportsError}</span>
              </div>
            </div>
          )}

          {isLoadingList && reports.length === 0 ? (
            <div className="empty-state">
              <p className="empty-state-title">Cargando reportes...</p>
            </div>
          ) : reports.length === 0 ? (
            <div className="empty-state">
              <div className="empty-state-icon">
                <FileTextIcon size={20} />
              </div>
              <p className="empty-state-title">No hay reportes generados en esta sesion</p>
              <p className="empty-state-text">
                Ejecuta el comando rep desde la terminal para generar reportes HTML o TXT.
              </p>
            </div>
          ) : filteredReports.length === 0 ? (
            <div className="empty-state">
              <p className="empty-state-title">Sin coincidencias</p>
              <p className="empty-state-text">
                No existen reportes con el formato seleccionado en esta sesion.
              </p>
            </div>
          ) : (
            <ul className="reports-item-list">
              {filteredReports.map((report) => {
                const isSelected = selectedReport?.id === report.id;
                return (
                  <li
                    key={report.id}
                    className={`report-list-item ${isSelected ? 'selected' : ''}`}
                  >
                    <div className="report-list-top">
                      <code className="report-list-name">{report.name}</code>
                      <span className="mono-muted">{formatBytes(report.sizeBytes)}</span>
                    </div>

                    <div className="report-list-meta">
                      <span className="badge badge-primary">{report.type.toUpperCase()}</span>
                      <span
                        className={`badge ${
                          report.format === 'html' ? 'badge-info' : 'badge-neutral'
                        }`}
                      >
                        {report.format.toUpperCase()}
                      </span>
                    </div>

                    <div className="report-list-actions">
                      <button
                        type="button"
                        className={`btn btn-sm ${isSelected ? 'btn-primary' : 'btn-secondary'}`}
                        onClick={() => handleSelectReport(report)}
                        disabled={isLoadingContent && isSelected}
                      >
                        <EyeIcon size={14} />
                        <span>{isSelected ? 'Viendo' : 'Ver'}</span>
                      </button>
                      <button
                        type="button"
                        className="btn btn-ghost btn-sm"
                        onClick={() => onDownloadReport(report)}
                      >
                        <DownloadIcon size={14} />
                        <span>Descargar</span>
                      </button>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </section>

      {/* Panel derecho: visor seguro */}
      <section className="card reports-viewer-card" aria-label="Visor de contenido del reporte">
        {!selectedReport ? (
          <div className="empty-state viewer-empty-state">
            <div className="empty-state-icon">
              <EyeIcon size={20} />
            </div>
            <p className="empty-state-title">Visor de reportes</p>
            <p className="empty-state-text">
              Selecciona un reporte de la lista para inspeccionar su contenido HTML aislado o texto plano.
            </p>
          </div>
        ) : (
          <>
            <div className="card-header viewer-toolbar">
              <div className="card-title-group">
                <code className="mono-strong">{selectedReport.name}</code>
                <span className="badge badge-primary">
                  {selectedReport.type.toUpperCase()}
                </span>
                <span
                  className={`badge ${
                    selectedReport.format === 'html' ? 'badge-info' : 'badge-neutral'
                  }`}
                >
                  {selectedReport.format.toUpperCase()}
                </span>
                {selectedReport.format === 'html' && (
                  <span className="badge badge-success">
                    <ShieldCheckIcon size={12} />
                    <span>Aislado (sandbox)</span>
                  </span>
                )}
              </div>

              <div className="card-actions viewer-actions-wrap">
                {selectedReport.format === 'html' && (
                  <div className="viewer-zoom-controls" aria-label="Controles seguros de visualizacion">
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      onClick={handleZoomOut}
                      disabled={zoomPercent <= MIN_ZOOM || isLoadingContent}
                      aria-label="Reducir zoom"
                      title="Reducir zoom"
                    >
                      <ZoomOutIcon size={14} />
                    </button>
                    <span className="zoom-readout" data-testid="report-zoom-value">
                      {zoomPercent}%
                    </span>
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      onClick={handleZoomIn}
                      disabled={zoomPercent >= MAX_ZOOM || isLoadingContent}
                      aria-label="Aumentar zoom"
                      title="Aumentar zoom"
                    >
                      <ZoomInIcon size={14} />
                    </button>
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      onClick={handleResetView}
                      disabled={isLoadingContent}
                      title="Restablecer zoom y posicion inicial"
                    >
                      Restablecer
                    </button>
                  </div>
                )}

                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  onClick={() => onDownloadReport(selectedReport)}
                >
                  <DownloadIcon size={14} />
                  <span>Descargar</span>
                </button>
                <button
                  type="button"
                  className="btn btn-ghost btn-sm"
                  onClick={onCloseReport}
                >
                  <CloseIcon size={14} />
                  <span>Cerrar</span>
                </button>
              </div>
            </div>

            <div className="report-viewer-body">
              {isLoadingContent ? (
                <div className="empty-state viewer-empty-state">
                  <p className="empty-state-title">Cargando contenido del reporte...</p>
                </div>
              ) : contentError ? (
                <div className="card-body">
                  <div className="alert alert-danger" role="alert">
                    <div className="alert-content">
                      <AlertCircleIcon size={16} className="alert-icon" />
                      <span>{contentError}</span>
                    </div>
                  </div>
                </div>
              ) : selectedReport.format === 'html' ? (
                <iframe
                  key={`${selectedReport.id}-${resetCounter}`}
                  title={`Reporte ${selectedReport.name}`}
                  sandbox=""
                  srcDoc={sandboxedHtml}
                  className="report-iframe"
                />
              ) : (
                <pre className="report-text-viewer">{reportContent}</pre>
              )}
            </div>
          </>
        )}
      </section>
    </div>
  );
};
