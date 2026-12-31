import React from 'react';
import type { NavSection, SessionInfo } from '../types/extreamfs';
import { formatBytes, formatShortSessionId } from '../types/extreamfs';
import {
  BrandLogoIcon,
  CloseIcon,
  DashboardIcon,
  FileTextIcon,
  HardDriveIcon,
  ShieldCheckIcon,
  TerminalIcon,
} from './Icons';

interface SidebarProps {
  activeSection: NavSection;
  onSelectSection: (section: NavSection) => void;
  disksCount: number;
  reportsCount: number;
  outputCount: number;
  isConnected: boolean;
  sessionInfo: SessionInfo | null;
  isMobileOpen: boolean;
  onCloseMobile: () => void;
}

const NAV_ITEMS: Array<{
  id: NavSection;
  label: string;
  icon: React.FC<{ size?: number; className?: string }>;
}> = [
  { id: 'dashboard', label: 'Dashboard', icon: DashboardIcon },
  { id: 'terminal', label: 'Terminal', icon: TerminalIcon },
  { id: 'disks', label: 'Discos virtuales', icon: HardDriveIcon },
  { id: 'reports', label: 'Reportes', icon: FileTextIcon },
];

export const Sidebar: React.FC<SidebarProps> = ({
  activeSection,
  onSelectSection,
  disksCount,
  reportsCount,
  outputCount,
  isConnected,
  sessionInfo,
  isMobileOpen,
  onCloseMobile,
}) => {
  const getCountForSection = (id: NavSection): number | null => {
    if (id === 'disks') return disksCount;
    if (id === 'reports') return reportsCount;
    if (id === 'terminal' && outputCount > 0) return outputCount;
    return null;
  };

  const handleNavClick = (section: NavSection) => {
    onSelectSection(section);
    onCloseMobile();
  };

  return (
    <>
      {isMobileOpen && (
        <div
          className="sidebar-backdrop"
          onClick={onCloseMobile}
          aria-hidden="true"
        />
      )}

      <aside
        className={`sidebar ${isMobileOpen ? 'open' : ''}`}
        aria-label="Navegacion principal"
      >
        <div className="sidebar-brand">
          <div className="brand-lockup">
            <div className="brand-mark">
              <BrandLogoIcon size={18} />
            </div>
            <div className="brand-text">
              <span className="brand-name">ExtreamFS</span>
              <span className="brand-subtitle">Simulador EXT2</span>
            </div>
          </div>
          <button
            type="button"
            className="btn-icon-only sidebar-close-btn"
            onClick={onCloseMobile}
            aria-label="Cerrar navegacion"
          >
            <CloseIcon size={18} />
          </button>
        </div>

        <nav className="sidebar-nav">
          <div className="sidebar-nav-label">Espacio de trabajo</div>
          <ul className="sidebar-nav-list">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              const isActive = activeSection === item.id;
              const count = getCountForSection(item.id);
              return (
                <li key={item.id}>
                  <button
                    type="button"
                    className={`nav-item ${isActive ? 'active' : ''}`}
                    onClick={() => handleNavClick(item.id)}
                    aria-current={isActive ? 'page' : undefined}
                  >
                    <span className="nav-item-main">
                      <Icon size={18} className="nav-item-icon" />
                      <span>{item.label}</span>
                    </span>
                    {count !== null && (
                      <span className={`nav-count ${isActive ? 'active' : ''}`}>
                        {count}
                      </span>
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
        </nav>

        <div className="sidebar-footer">
          <div className="session-card">
            <div className="session-card-header">
              <ShieldCheckIcon size={15} className="session-card-icon" />
              <span className="session-card-title">Sesion aislada</span>
              <span
                className={`status-dot-sm ${isConnected && sessionInfo ? 'online' : 'offline'}`}
              />
            </div>

            {sessionInfo ? (
              <div className="session-card-details">
                <div className="session-card-row">
                  <span className="session-card-label">ID</span>
                  <code className="session-card-code">
                    {formatShortSessionId(sessionInfo.sessionId)}
                  </code>
                </div>
                <div className="session-card-row">
                  <span className="session-card-label">Limite discos</span>
                  <span className="session-card-value">{sessionInfo.maxDisks}</span>
                </div>
                <div className="session-card-row">
                  <span className="session-card-label">Cuota</span>
                  <span className="session-card-value">
                    {formatBytes(sessionInfo.maxStorageBytes)}
                  </span>
                </div>
              </div>
            ) : (
              <p className="session-card-empty">
                {isConnected ? 'Inicializando sesion...' : 'Sin conexion con el servidor'}
              </p>
            )}
          </div>
        </div>
      </aside>
    </>
  );
};
