import React, { useEffect } from 'react';
import type { DemoExample } from '../data/demos';
import { DEMO_EXAMPLES, countExecutableCommands } from '../data/demos';
import { hasWorkspaceResources } from '../utils/demoSafety';
import {
  AlertCircleIcon,
  ArrowRightIcon,
  CloseIcon,
  FileTextIcon,
  HardDriveIcon,
  LayersIcon,
  ShieldCheckIcon,
  TerminalIcon,
} from './Icons';

interface DemoSelectorModalProps {
  isOpen: boolean;
  existingDisksCount: number;
  existingReportsCount: number;
  isCreatingSession: boolean;
  sessionError: string | null;
  onClose: () => void;
  onSelectDemo: (demo: DemoExample) => void;
  onStartNewSessionAndLoadDemo: (demo: DemoExample) => void;
}

const DEMO_ICONS: Record<DemoExample['id'], React.FC<{ size?: number; className?: string }>> = {
  basic: HardDriveIcon,
  partitions: LayersIcon,
  reports: FileTextIcon,
};

export const DemoSelectorModal: React.FC<DemoSelectorModalProps> = ({
  isOpen,
  existingDisksCount,
  existingReportsCount,
  isCreatingSession,
  sessionError,
  onClose,
  onSelectDemo,
  onStartNewSessionAndLoadDemo,
}) => {
  useEffect(() => {
    if (!isOpen) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !isCreatingSession) {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [isOpen, isCreatingSession, onClose]);

  if (!isOpen) return null;

  const hasResources = hasWorkspaceResources(existingDisksCount, existingReportsCount);

  return (
    <div
      className="modal-backdrop"
      role="presentation"
      onClick={() => {
        if (!isCreatingSession) onClose();
      }}
    >
      <div
        className="modal-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="demo-modal-title"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="modal-header">
          <div className="modal-heading">
            <h2 id="demo-modal-title" className="modal-title">
              Cargar demostracion
            </h2>
            <p className="modal-subtitle">
              {hasResources
                ? 'Las demostraciones solo se cargan en espacios de trabajo vacios para proteger tus discos y reportes actuales.'
                : 'Selecciona un script de ejemplo para cargarlo en el editor de la terminal y revisarlo antes de ejecutarlo.'}
            </p>
          </div>
          <button
            type="button"
            className="btn-icon-only"
            onClick={onClose}
            disabled={isCreatingSession}
            aria-label="Cerrar selector de demostraciones"
          >
            <CloseIcon size={16} />
          </button>
        </div>

        <div className="modal-body">
          {sessionError && (
            <div className="alert alert-danger" role="alert">
              <div className="alert-content">
                <AlertCircleIcon size={16} className="alert-icon" />
                <span>{sessionError}</span>
              </div>
            </div>
          )}

          {hasResources && (
            <div className="alert alert-warning" role="alert" data-testid="demo-workspace-guard">
              <div className="alert-content">
                <AlertCircleIcon size={16} className="alert-icon" />
                <div>
                  <strong>Espacio de trabajo con recursos existentes</strong> (
                  {existingDisksCount} disco(s), {existingReportsCount} reporte(s)). Los scripts
                  precargados usan identificadores fijos como <code>VDIC-A</code> y{' '}
                  <code>271A</code>, por lo que no se cargan sobre la sesion actual. Al elegir un
                  ejemplo se creara una nueva sesion independiente sin eliminar ni modificar la
                  sesion anterior.
                </div>
              </div>
            </div>
          )}

          <div className="demo-cards-list">
            {DEMO_EXAMPLES.map((demo) => {
              const Icon = DEMO_ICONS[demo.id];
              const commandCount = countExecutableCommands(demo.script);
              return (
                <article key={demo.id} className="demo-card">
                  <div className="demo-card-top">
                    <div className="demo-card-title-row">
                      <span className="demo-card-icon">
                        <Icon size={17} />
                      </span>
                      <div>
                        <h3 className="demo-card-title">{demo.title}</h3>
                        <code className="demo-card-file">{demo.fileName}</code>
                      </div>
                    </div>
                    <span className="badge badge-neutral">
                      {commandCount} comandos
                    </span>
                  </div>

                  <p className="demo-card-description">{demo.description}</p>

                  <div className="demo-card-footer">
                    <div className="demo-card-tags">
                      {demo.highlights.map((item) => (
                        <span key={item} className="badge badge-primary">
                          {item}
                        </span>
                      ))}
                    </div>
                    {hasResources ? (
                      <button
                        type="button"
                        className="btn btn-primary btn-sm"
                        onClick={() => onStartNewSessionAndLoadDemo(demo)}
                        disabled={isCreatingSession}
                      >
                        <ShieldCheckIcon size={14} />
                        <span>
                          {isCreatingSession
                            ? 'Creando sesion...'
                            : 'Nueva sesion y cargar'}
                        </span>
                        <ArrowRightIcon size={13} />
                      </button>
                    ) : (
                      <button
                        type="button"
                        className="btn btn-primary btn-sm"
                        onClick={() => onSelectDemo(demo)}
                        disabled={isCreatingSession}
                      >
                        <TerminalIcon size={14} />
                        <span>Cargar en terminal</span>
                        <ArrowRightIcon size={13} />
                      </button>
                    )}
                  </div>
                </article>
              );
            })}
          </div>
        </div>

        <div className="modal-footer">
          <span className="modal-note">
            No se realizan reinicios destructivos: tu sesion anterior permanece intacta.
          </span>
          <button
            type="button"
            className="btn btn-secondary btn-sm"
            onClick={onClose}
            disabled={isCreatingSession}
          >
            Cerrar
          </button>
        </div>
      </div>
    </div>
  );
};
