import React from 'react';
import type { ReportItem } from '../types/extreamfs';
import { formatBytes } from '../types/extreamfs';
import {
  AlertCircleIcon,
  CloseIcon,
  DownloadIcon,
  EyeIcon,
  FileTextIcon,
  RefreshIcon,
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
  return (
    <div className="reports-layout">
      <section className="card" aria-label="Listado de reportes">
        <div className="card-header">
          <div className="card-title-group">
            <FileTextIcon size={18} />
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

        <div className="card-body section-stack">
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
                Ejecuta el comando rep para visualizar reportes HTML o TXT aqui.
              </p>
            </div>
          ) : (
            reports.map((report) => {
              const isSelected = selectedReport?.id === report.id;
              return (
                <div key={report.id} className="card">
                  <div className="card-body section-stack">
                    <div className="card-title-group">
                      <strong>{report.name}</strong>
                      <span className="badge badge-primary">{report.type.toUpperCase()}</span>
                      <span className="badge badge-neutral">{report.format.toUpperCase()}</span>
                    </div>
                    <span className="card-subtitle">{formatBytes(report.sizeBytes)}</span>
                    <div className="card-actions">
                      <button
                        type="button"
                        className="btn btn-primary btn-sm"
                        onClick={() => onViewReport(report)}
                        disabled={isLoadingContent && isSelected}
                      >
                        <EyeIcon size={14} />
                        <span>Ver</span>
                      </button>
                      <button
                        type="button"
                        className="btn btn-secondary btn-sm"
                        onClick={() => onDownloadReport(report)}
                      >
                        <DownloadIcon size={14} />
                        <span>Descargar</span>
                      </button>
                    </div>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </section>

      <section className="card" aria-label="Visor de contenido del reporte">
        {!selectedReport ? (
          <div className="empty-state">
            <div className="empty-state-icon">
              <EyeIcon size={20} />
            </div>
            <p className="empty-state-title">Visor de reportes</p>
            <p className="empty-state-text">
              Selecciona un reporte de la lista para visualizarlo de forma segura.
            </p>
          </div>
        ) : (
          <>
            <div className="card-header">
              <div className="card-title-group">
                <h2 className="card-title">{selectedReport.name}</h2>
                <span className="badge badge-primary">{selectedReport.type.toUpperCase()}</span>
                <span className="badge badge-neutral">{selectedReport.format.toUpperCase()}</span>
              </div>
              <div className="card-actions">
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

            {isLoadingContent ? (
              <div className="empty-state">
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
                title={`Reporte ${selectedReport.name}`}
                sandbox=""
                srcDoc={reportContent}
                className="report-iframe"
              />
            ) : (
              <pre className="report-text-viewer">{reportContent}</pre>
            )}
          </>
        )}
      </section>
    </div>
  );
};
