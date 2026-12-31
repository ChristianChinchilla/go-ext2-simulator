import React, { useState, useRef, useEffect, useCallback } from 'react';
import './App.css';
import type {
  CommandResult,
  DiskInfo,
  NavSection,
  PartitionInfo,
  ReportItem,
  SessionInfo,
} from './types/extreamfs';
import {
  DISK_MUTATING_COMMAND_PATTERN,
  isRepCommand,
  quoteCommandArg,
} from './types/extreamfs';
import {
  SESSION_STORAGE_KEY,
  checkHealth,
  createSession,
  downloadReportRequest,
  executeCommandRequest,
  fetchDisksRequest,
  fetchReportContentRequest,
  fetchReportsRequest,
  verifySession,
} from './services/api';
import { Sidebar } from './components/Sidebar';
import { Header } from './components/Header';
import { DashboardView } from './components/DashboardView';
import { TerminalView } from './components/TerminalView';
import { DisksView } from './components/DisksView';
import { ReportsView } from './components/ReportsView';
import type { DemoExample } from './data/demos';
import { DEMO_EXAMPLES } from './data/demos';
import { hasWorkspaceResources, matchesPreloadedDemoScript } from './utils/demoSafety';

let nextOutputSequence = 0;

const App: React.FC = () => {
  const [activeSection, setActiveSection] = useState<NavSection>('dashboard');
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);

  const [commands, setCommands] = useState<string>('');
  const [output, setOutput] = useState<CommandResult[]>([]);
  const [isExecuting, setIsExecuting] = useState(false);
  const [isLoadingFile, setIsLoadingFile] = useState(false);
  const [isConnected, setIsConnected] = useState(false);
  const [sessionInfo, setSessionInfo] = useState<SessionInfo | null>(null);

  const [reports, setReports] = useState<ReportItem[]>([]);
  const [isLoadingReports, setIsLoadingReports] = useState(false);
  const [reportsError, setReportsError] = useState<string | null>(null);
  const [selectedReport, setSelectedReport] = useState<ReportItem | null>(null);
  const [reportContent, setReportContent] = useState<string>('');
  const [isLoadingContent, setIsLoadingContent] = useState(false);
  const [contentError, setContentError] = useState<string | null>(null);

  const [disks, setDisks] = useState<DiskInfo[]>([]);
  const [isLoadingDisks, setIsLoadingDisks] = useState(false);
  const [disksError, setDisksError] = useState<string | null>(null);
  const [diskActionError, setDiskActionError] = useState<string | null>(null);
  const [diskActionKey, setDiskActionKey] = useState<string | null>(null);
  const [isCreatingDemoSession, setIsCreatingDemoSession] = useState(false);
  const [demoSessionError, setDemoSessionError] = useState<string | null>(null);

  const sessionIdRef = useRef<string | null>(
    typeof window !== 'undefined' ? window.sessionStorage.getItem(SESSION_STORAGE_KEY) : null
  );

  const saveSession = useCallback((info: SessionInfo | null) => {
    sessionIdRef.current = info ? info.sessionId : null;
    setSessionInfo(info);
    if (typeof window === 'undefined') return;
    if (info) {
      window.sessionStorage.setItem(SESSION_STORAGE_KEY, info.sessionId);
    } else {
      window.sessionStorage.removeItem(SESSION_STORAGE_KEY);
    }
  }, []);

  const addToOutput = useCallback((command: string, result: string, isError: boolean = false) => {
    nextOutputSequence += 1;
    const entryId = `out-${nextOutputSequence}`;
    const timestamp = new Date().toLocaleTimeString();
    setOutput((prev) => [
      ...prev,
      {
        id: entryId,
        command,
        output: result,
        timestamp,
        isError,
      },
    ]);
  }, []);

  const ensureSession = useCallback(
    async (forceNew: boolean = false): Promise<string | null> => {
      if (!forceNew && sessionIdRef.current) {
        try {
          const { status, data } = await verifySession(sessionIdRef.current);
          if (status === 200 && data?.success && data.sessionId) {
            saveSession({
              sessionId: data.sessionId,
              expiresInSeconds: data.expiresInSeconds ?? 1800,
              maxDisks: data.maxDisks ?? 5,
              maxStorageBytes: data.maxStorageBytes ?? 50 * 1024 * 1024,
            });
            return data.sessionId;
          }
        } catch {
          return null;
        }
        saveSession(null);
      }

      try {
        const { status, data } = await createSession();
        if (status >= 200 && status < 300 && data?.success && data.sessionId) {
          saveSession({
            sessionId: data.sessionId,
            expiresInSeconds: data.expiresInSeconds ?? 1800,
            maxDisks: data.maxDisks ?? 5,
            maxStorageBytes: data.maxStorageBytes ?? 50 * 1024 * 1024,
          });
          return data.sessionId;
        }
        addToOutput('', data?.error || 'No se pudo iniciar una sesion aislada en el servidor', true);
        return null;
      } catch {
        return null;
      }
    },
    [addToOutput, saveSession]
  );

  const fetchReports = useCallback(
    async (overrideSessionId?: string) => {
      const activeId = overrideSessionId || sessionIdRef.current;
      if (!activeId) {
        setReports([]);
        return;
      }

      setIsLoadingReports(true);
      setReportsError(null);
      try {
        const { status, data } = await fetchReportsRequest(activeId);
        if (status === 401) {
          saveSession(null);
          setReports([]);
          setSelectedReport(null);
          setReportContent('');
          setReportsError('La sesion expiro al consultar los reportes.');
          return;
        }
        if (status === 200 && data?.success) {
          const list = Array.isArray(data.reports) ? data.reports : [];
          setReports(list);
          setSelectedReport((prev) => {
            if (!prev) return null;
            return list.find((item) => item.id === prev.id) || null;
          });
        } else {
          setReportsError(data?.error || 'No se pudo obtener el listado de reportes.');
        }
      } catch {
        setReportsError('Error de conexion al consultar los reportes.');
      } finally {
        setIsLoadingReports(false);
      }
    },
    [saveSession]
  );

  const fetchDisks = useCallback(
    async (overrideSessionId?: string) => {
      const activeId = overrideSessionId || sessionIdRef.current;
      if (!activeId) {
        setDisks([]);
        return;
      }

      setIsLoadingDisks(true);
      setDisksError(null);
      try {
        const { status, data } = await fetchDisksRequest(activeId);
        if (status === 401) {
          saveSession(null);
          setDisks([]);
          setDisksError('La sesion expiro al consultar los discos virtuales.');
          return;
        }
        if (status === 200 && data?.success) {
          setDisks(Array.isArray(data.disks) ? data.disks : []);
        } else {
          setDisksError(data?.error || 'No se pudo obtener el listado de discos virtuales.');
        }
      } catch {
        setDisksError('Error de conexion al consultar los discos virtuales.');
      } finally {
        setIsLoadingDisks(false);
      }
    },
    [saveSession]
  );

  const handleViewReport = useCallback(
    async (report: ReportItem) => {
      const activeId = sessionIdRef.current || (await ensureSession(false));
      if (!activeId) {
        setContentError('No hay una sesion valida para consultar este reporte.');
        return;
      }

      setSelectedReport(report);
      setIsLoadingContent(true);
      setContentError(null);
      setReportContent('');

      try {
        const res = await fetchReportContentRequest(activeId, report.id);
        if (res.status === 401) {
          saveSession(null);
          setContentError('La sesion expiro. Recarga o ejecuta un comando para iniciar una nueva sesion.');
          return;
        }
        if (!res.ok) {
          setContentError(res.error || `Error HTTP ${res.status}`);
          return;
        }
        setReportContent(res.text);
      } catch {
        setContentError('No se pudo cargar el contenido del reporte.');
      } finally {
        setIsLoadingContent(false);
      }
    },
    [ensureSession, saveSession]
  );

  const handleDownloadReport = useCallback(
    async (report: ReportItem) => {
      const activeId = sessionIdRef.current || (await ensureSession(false));
      if (!activeId) {
        setReportsError('No hay una sesion valida para descargar este reporte.');
        return;
      }

      setReportsError(null);
      try {
        const res = await downloadReportRequest(activeId, report.id);
        if (res.status === 401) {
          saveSession(null);
          setReportsError('La sesion expiro al intentar descargar el reporte.');
          return;
        }
        if (!res.ok || !res.blob) {
          setReportsError(res.error || `Error HTTP ${res.status}`);
          return;
        }
        const objectUrl = window.URL.createObjectURL(res.blob);
        const link = document.createElement('a');
        link.href = objectUrl;
        link.download = report.name;
        document.body.appendChild(link);
        link.click();
        link.remove();
        window.URL.revokeObjectURL(objectUrl);
      } catch {
        setReportsError('Error de conexion al descargar el reporte.');
      }
    },
    [ensureSession, saveSession]
  );

  const handlePartitionMountToggle = useCallback(
    async (diskName: string, partition: PartitionInfo) => {
      const activeId = sessionIdRef.current || (await ensureSession(false));
      if (!activeId) {
        setDiskActionError('No hay una sesion valida para operar sobre el disco.');
        return;
      }

      const command =
        partition.mounted && partition.mountId
          ? `unmount -id=${quoteCommandArg(partition.mountId)}`
          : `mount -diskName=${quoteCommandArg(diskName)} -name=${quoteCommandArg(partition.name)}`;
      const actionId = `${diskName}:${partition.name}`;

      setDiskActionKey(actionId);
      setDiskActionError(null);

      try {
        const { status, data } = await executeCommandRequest(activeId, command);

        if (status === 401) {
          saveSession(null);
          setDisks([]);
          setReports([]);
          setSelectedReport(null);
          setReportContent('');
          const renewed = await ensureSession(true);
          if (renewed) {
            await Promise.all([fetchDisks(renewed), fetchReports(renewed)]);
          }
          setDiskActionError('La sesion anterior expiro. Se inicio una nueva sesion aislada.');
          return;
        }

        if (status < 200 || status >= 300 || !data) {
          const detail = data?.error || `Error HTTP ${status}`;
          setDiskActionError(detail);
          addToOutput(command, detail, true);
          return;
        }

        if (data.success) {
          addToOutput(command, data.output || 'Operacion completada exitosamente', false);
        } else {
          const msg = data.error || 'Error al ejecutar la operacion sobre la particion';
          setDiskActionError(msg);
          addToOutput(command, msg, true);
        }
        await fetchDisks(activeId);
      } catch {
        const msg = 'Error de conexion al operar sobre la particion.';
        setDiskActionError(msg);
        addToOutput(command, msg, true);
      } finally {
        setDiskActionKey(null);
      }
    },
    [addToOutput, ensureSession, fetchDisks, fetchReports, saveSession]
  );

  const checkBackendConnection = useCallback(async () => {
    try {
      const ok = await checkHealth();
      if (ok) {
        setIsConnected(true);
        addToOutput('', 'Conectado al backend ExtreamFS', false);
        const sid = await ensureSession(false);
        if (sid) {
          await Promise.all([fetchDisks(sid), fetchReports(sid)]);
        }
      } else {
        setIsConnected(false);
        saveSession(null);
        addToOutput('', 'Error de conexion con el backend', true);
      }
    } catch {
      setIsConnected(false);
      saveSession(null);
      addToOutput('', 'Backend no disponible. Verifica que este ejecutandose en el puerto 8080', true);
    }
  }, [addToOutput, ensureSession, fetchDisks, fetchReports, saveSession]);

  useEffect(() => {
    checkBackendConnection();
  }, [checkBackendConnection]);

  const handleFileLoad = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;

    if (!file.name.endsWith('.smia')) {
      addToOutput('', 'Error: solo se permiten archivos con extension .smia', true);
      return;
    }

    setIsLoadingFile(true);
    const reader = new FileReader();

    reader.onload = (e) => {
      const content = e.target?.result as string;
      setCommands(content);
      addToOutput('', `Archivo "${file.name}" cargado exitosamente`, false);
      setIsLoadingFile(false);
    };

    reader.onerror = () => {
      addToOutput('', 'Error al leer el archivo', true);
      setIsLoadingFile(false);
    };

    reader.readAsText(file);
  };

  const executeCommands = async () => {
    if (!commands.trim()) {
      addToOutput('', 'No hay comandos para ejecutar', true);
      return;
    }

    if (!isConnected) {
      addToOutput('', 'No hay conexion con el backend. Verifica que este ejecutandose.', true);
      return;
    }

    const matchedDemo = matchesPreloadedDemoScript(commands, DEMO_EXAMPLES);
    if (matchedDemo && hasWorkspaceResources(disks.length, reports.length)) {
      addToOutput(
        '',
        `La demostracion "${matchedDemo.fileName}" solo puede ejecutarse en un espacio de trabajo vacio para proteger los discos y reportes existentes. Abre "Cargar demostracion" en el Dashboard para iniciar una nueva sesion aislada sin modificar la actual.`,
        true
      );
      return;
    }

    setIsExecuting(true);
    setDiskActionError(null);
    const activeSessionId = sessionIdRef.current || (await ensureSession(false));
    if (!activeSessionId) {
      addToOutput('', 'No se pudo obtener una sesion valida del servidor', true);
      setIsExecuting(false);
      return;
    }

    const commandLines = commands.split('\n').filter((line) => line.trim());

    for (const command of commandLines) {
      const trimmed = command.trim();
      if (trimmed.startsWith('#') || !trimmed) continue;

      try {
        addToOutput(trimmed, 'Ejecutando...', false);
        const { status, statusText, data } = await executeCommandRequest(activeSessionId, trimmed);

        if (status >= 200 && status < 300 && data) {
          setOutput((prev) => prev.slice(0, -1));
          if (data.success) {
            addToOutput(trimmed, data.output || 'Comando ejecutado exitosamente', false);
            if (isRepCommand(trimmed)) {
              await fetchReports(activeSessionId);
            }
            if (DISK_MUTATING_COMMAND_PATTERN.test(trimmed)) {
              await fetchDisks(activeSessionId);
            }
          } else {
            addToOutput(trimmed, data.error || 'Error desconocido', true);
          }
        } else if (status === 401) {
          setOutput((prev) => prev.slice(0, -1));
          saveSession(null);
          setDisks([]);
          setReports([]);
          setSelectedReport(null);
          setReportContent('');
          const renewed = await ensureSession(true);
          if (renewed) {
            await Promise.all([fetchDisks(renewed), fetchReports(renewed)]);
          }
          addToOutput(
            trimmed,
            renewed
              ? 'La sesion anterior expiro. Se creo una nueva sesion aislada; ejecuta nuevamente tus comandos.'
              : 'La sesion expiro y no se pudo crear una nueva sesion.',
            true
          );
          break;
        } else {
          setOutput((prev) => prev.slice(0, -1));
          const detail = data?.error || `Error HTTP: ${status} - ${statusText}`;
          addToOutput(trimmed, detail, true);
        }
      } catch (error) {
        setOutput((prev) => prev.slice(0, -1));
        addToOutput(trimmed, `Error de conexion: ${error}`, true);
      }

      await new Promise((resolve) => setTimeout(resolve, 200));
    }

    setIsExecuting(false);
  };

  const handleRefreshAll = useCallback(async () => {
    const sid = sessionIdRef.current || (await ensureSession(false));
    if (sid) {
      await Promise.all([fetchDisks(sid), fetchReports(sid)]);
    }
  }, [ensureSession, fetchDisks, fetchReports]);

  const handleSelectReportFromDashboard = useCallback(
    (report: ReportItem) => {
      setActiveSection('reports');
      void handleViewReport(report);
    },
    [handleViewReport]
  );

  const handleLoadDemo = useCallback(
    (demo: DemoExample) => {
      if (hasWorkspaceResources(disks.length, reports.length)) {
        addToOutput(
          '',
          `No se cargo "${demo.fileName}" sobre la sesion actual porque ya contiene recursos. Inicia una nueva sesion desde "Cargar demostracion".`,
          true
        );
        return;
      }
      setCommands(demo.script);
      addToOutput(
        '',
        `Demostracion "${demo.title}" (${demo.fileName}) cargada en el editor. Revisa los comandos y pulsa Ejecutar.`,
        false
      );
      setActiveSection('terminal');
    },
    [addToOutput, disks.length, reports.length]
  );

  const handleStartNewSessionAndLoadDemo = useCallback(
    async (demo: DemoExample): Promise<boolean> => {
      setIsCreatingDemoSession(true);
      setDemoSessionError(null);

      try {
        const { status, data } = await createSession();
        if (status >= 200 && status < 300 && data?.success && data.sessionId) {
          const newSession: SessionInfo = {
            sessionId: data.sessionId,
            expiresInSeconds: data.expiresInSeconds ?? 1800,
            maxDisks: data.maxDisks ?? 5,
            maxStorageBytes: data.maxStorageBytes ?? 50 * 1024 * 1024,
          };

          // cambiar a la nueva sesion sin eliminar ni modificar el workspace anterior
          saveSession(newSession);
          setDisks([]);
          setReports([]);
          setSelectedReport(null);
          setReportContent('');
          setContentError(null);
          setDisksError(null);
          setReportsError(null);
          setDiskActionError(null);

          setCommands(demo.script);
          addToOutput(
            '',
            `Se inicio una nueva sesion aislada sin modificar la anterior. Demostracion "${demo.title}" (${demo.fileName}) cargada en el editor. Revisa los comandos y pulsa Ejecutar.`,
            false
          );
          setActiveSection('terminal');
          await Promise.all([fetchDisks(newSession.sessionId), fetchReports(newSession.sessionId)]);
          return true;
        }

        setDemoSessionError(
          data?.error || 'No se pudo crear una nueva sesion aislada en el servidor.'
        );
        return false;
      } catch {
        setDemoSessionError('Error de conexion al solicitar una nueva sesion aislada.');
        return false;
      } finally {
        setIsCreatingDemoSession(false);
      }
    },
    [addToOutput, fetchDisks, fetchReports, saveSession]
  );

  return (
    <div className="app-shell">
      <Sidebar
        activeSection={activeSection}
        onSelectSection={setActiveSection}
        disksCount={disks.length}
        reportsCount={reports.length}
        outputCount={output.length}
        isConnected={isConnected}
        sessionInfo={sessionInfo}
        isMobileOpen={isMobileMenuOpen}
        onCloseMobile={() => setIsMobileMenuOpen(false)}
      />

      <div className="app-main">
        <Header
          activeSection={activeSection}
          isConnected={isConnected}
          isExecuting={isExecuting}
          isRefreshing={isLoadingDisks || isLoadingReports}
          sessionInfo={sessionInfo}
          onOpenMobileMenu={() => setIsMobileMenuOpen(true)}
          onReconnect={() => {
            addToOutput('', 'Intentando reconectar...', false);
            void checkBackendConnection();
          }}
          onRefreshAll={() => void handleRefreshAll()}
        />

        <main className="page-content">
          {activeSection === 'dashboard' && (
            <DashboardView
              disks={disks}
              reports={reports}
              sessionInfo={sessionInfo}
              isConnected={isConnected}
              isLoadingDisks={isLoadingDisks}
              isLoadingReports={isLoadingReports}
              disksError={disksError}
              reportsError={reportsError}
              isCreatingDemoSession={isCreatingDemoSession}
              demoSessionError={demoSessionError}
              onNavigate={setActiveSection}
              onSelectReport={handleSelectReportFromDashboard}
              onLoadDemo={handleLoadDemo}
              onStartNewSessionAndLoadDemo={handleStartNewSessionAndLoadDemo}
              onClearDemoSessionError={() => setDemoSessionError(null)}
            />
          )}

          {activeSection === 'terminal' && (
            <TerminalView
              commands={commands}
              onCommandsChange={setCommands}
              output={output}
              isExecuting={isExecuting}
              isLoadingFile={isLoadingFile}
              isConnected={isConnected}
              onExecute={() => void executeCommands()}
              onClearOutput={() => setOutput([])}
              onFileLoad={handleFileLoad}
            />
          )}

          {activeSection === 'disks' && (
            <DisksView
              disks={disks}
              isLoading={isLoadingDisks}
              isConnected={isConnected}
              isExecuting={isExecuting}
              disksError={disksError}
              actionError={diskActionError}
              actionKey={diskActionKey}
              onRefresh={() => void fetchDisks()}
              onDismissActionError={() => setDiskActionError(null)}
              onToggleMount={(diskName, part) => void handlePartitionMountToggle(diskName, part)}
              onNavigateTerminal={setActiveSection}
            />
          )}

          {activeSection === 'reports' && (
            <ReportsView
              reports={reports}
              isLoadingList={isLoadingReports}
              isConnected={isConnected}
              reportsError={reportsError}
              selectedReport={selectedReport}
              reportContent={reportContent}
              isLoadingContent={isLoadingContent}
              contentError={contentError}
              onRefresh={() => void fetchReports()}
              onViewReport={(report) => void handleViewReport(report)}
              onDownloadReport={(report) => void handleDownloadReport(report)}
              onCloseReport={() => {
                setSelectedReport(null);
                setReportContent('');
                setContentError(null);
              }}
            />
          )}
        </main>
      </div>
    </div>
  );
};

export default App;
