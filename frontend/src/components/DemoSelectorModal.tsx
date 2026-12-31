import React, { useEffect } from 'react';
import type { DemoExample } from '../data/demos';
import { DEMO_EXAMPLES, countExecutableCommands } from '../data/demos';
import {
  AlertCircleIcon,
  ArrowRightIcon,
  CloseIcon,
  FileTextIcon,
  HardDriveIcon,
  LayersIcon,
  TerminalIcon,
} from './Icons';

interface DemoSelectorModalProps {
  isOpen: boolean;
  existingDisksCount: number;
  onClose: () => void;
  onSelectDemo: (demo: DemoExample) => void;
}

const DEMO_ICONS: Record<DemoExample['id'], React.FC<{ size?: number; className?: string }>> = {
  basic: HardDriveIcon,
  partitions: LayersIcon,
  reports: FileTextIcon,
};

export const DemoSelectorModal: React.FC<DemoSelectorModalProps> = ({
  isOpen,
  existingDisksCount,
  onClose,
  onSelectDemo,
}) => {
  useEffect(() => {
    if (!isOpen) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [isOpen, onClose]);

  if (!isOpen) return null;

  return (
    <div
      className="modal-backdrop"
      role="presentation"
      onClick={onClose}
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
              Selecciona un script de ejemplo para cargarlo en el editor de la terminal y revisarlo antes de ejecutarlo.
            </p>
          </div>
          <button
            type="button"
            className="btn-icon-only"
            onClick={onClose}
            aria-label="Cerrar selector de demostraciones"
          >
            <CloseIcon size={16} />
          </button>
        </div>

        <div className="modal-body">
          {existingDisksCount > 0 && (
            <div className="alert alert-info" role="status">
              <div className="alert-content">
                <AlertCircleIcon size={16} className="alert-icon" />
                <span>
                  Esta sesion ya cuenta con {existingDisksCount} disco(s). Los ejemplos no eliminan ni sobrescriben recursos existentes; para un recorrido limpio, abre una pestana nueva.
                </span>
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
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      onClick={() => onSelectDemo(demo)}
                    >
                      <TerminalIcon size={14} />
                      <span>Cargar en terminal</span>
                      <ArrowRightIcon size={13} />
                    </button>
                  </div>
                </article>
              );
            })}
          </div>
        </div>

        <div className="modal-footer">
          <span className="modal-note">
            Los scripts usan datos ficticios y respetan los limites del espacio de trabajo activo.
          </span>
          <button type="button" className="btn btn-secondary btn-sm" onClick={onClose}>
            Cerrar
          </button>
        </div>
      </div>
    </div>
  );
};
