import React from 'react';
import type { NavSection, SessionInfo } from '../types/extreamfs';
import { MenuIcon, RefreshIcon } from './Icons';

interface HeaderProps {
  activeSection: NavSection;
  isConnected: boolean;
  isExecuting: boolean;
  isRefreshing: boolean;
  sessionInfo: SessionInfo | null;
  onOpenMobileMenu: () => void;
  onReconnect: () => void;
  onRefreshAll: () => void;
}

const SECTION_META: Record<NavSection, { title: string; subtitle: string }> = {
  dashboard: {
    title: 'Dashboard',
    subtitle: 'Resumen en tiempo real del espacio de trabajo EXT2',
  },
  terminal: {
    title: 'Terminal',
    subtitle: 'Ejecucion de comandos y scripts .smia sobre la sesion activa',
  },
  disks: {
    title: 'Discos virtuales',
    subtitle: 'Inspeccion de particiones MBR/EBR, capacidades y puntos de montaje',
  },
  reports: {
    title: 'Reportes',
    subtitle: 'Visualizacion aislada y descarga de reportes HTML y TXT',
  },
};

export const Header: React.FC<HeaderProps> = ({
  activeSection,
  isConnected,
  isExecuting,
  isRefreshing,
  sessionInfo,
  onOpenMobileMenu,
  onReconnect,
  onRefreshAll,
}) => {
  const meta = SECTION_META[activeSection];

  return (
    <header className="topbar">
      <div className="topbar-left">
        <button
          type="button"
          className="btn-icon-only mobile-menu-btn"
          onClick={onOpenMobileMenu}
          aria-label="Abrir navegacion"
        >
          <MenuIcon size={20} />
        </button>
        <div className="topbar-heading">
          <h1 className="topbar-title">{meta.title}</h1>
          <p className="topbar-subtitle">{meta.subtitle}</p>
        </div>
      </div>

      <div className="topbar-right">
        <div className="topbar-badges">
          <span
            className={`status-pill ${
              isExecuting ? 'busy' : isConnected ? 'connected' : 'disconnected'
            }`}
          >
            <span className="status-pill-dot" />
            {isExecuting
              ? 'Ejecutando'
              : isConnected
                ? 'Conectado'
                : 'Desconectado'}
          </span>

          <span className={`status-pill ${sessionInfo ? 'session-ok' : 'session-none'}`}>
            {sessionInfo ? 'Sesion activa' : 'Sin sesion'}
          </span>
        </div>

        <div className="topbar-actions">
          {!isConnected ? (
            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={onReconnect}
            >
              Reconectar
            </button>
          ) : (
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={onRefreshAll}
              disabled={isRefreshing || isExecuting}
            >
              <RefreshIcon size={14} />
              <span>{isRefreshing ? 'Actualizando...' : 'Actualizar'}</span>
            </button>
          )}
        </div>
      </div>
    </header>
  );
};
