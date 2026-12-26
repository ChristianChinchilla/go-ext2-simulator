import React, { useState, useRef, useEffect, useCallback } from 'react';
import './App.css';

const BACKEND_URL = 'http://localhost:8080';
const SESSION_STORAGE_KEY = 'extreamfs_session_id';

interface CommandResult {
  command: string;
  output: string;
  timestamp: string;
  isError?: boolean;
}

interface BackendResponse {
  success: boolean;
  output: string;
  error?: string;
}

interface SessionApiResponse {
  success: boolean;
  sessionId?: string;
  error?: string;
}

interface ReportItem {
  id: string;
  name: string;
  type: string;
  format: 'html' | 'txt' | string;
  displayPath: string;
  sizeBytes: number;
  updatedAt: string;
}

interface ReportsListResponse {
  success: boolean;
  reports?: ReportItem[];
  error?: string;
}

interface LogicalPartitionInfo {
  name: string;
  type: string;
  fit: string;
  start: number;
  size: number;
  ebrStart: number;
  ebrSize: number;
  status: string;
  percentage: number;
}

interface PartitionInfo {
  name: string;
  type: string;
  fit: string;
  start: number;
  size: number;
  status: string;
  mounted: boolean;
  mountId?: string;
  hasSession: boolean;
  percentage: number;
  logical?: LogicalPartitionInfo[];
}

interface DiskSegmentInfo {
  type: 'mbr' | 'primary' | 'extended' | 'logical' | 'ebr' | 'free' | string;
  name: string;
  start: number;
  size: number;
  percentage: number;
}

interface DiskInfo {
  name: string;
  totalSize: number;
  usedSize: number;
  freeSize: number;
  usedPercentage: number;
  fit: string;
  signature: number;
  mountedCount: number;
  corrupted?: boolean;
  error?: string;
  partitions: PartitionInfo[];
  segments: DiskSegmentInfo[];
}

interface DisksListResponse {
  success: boolean;
  disks?: DiskInfo[];
  error?: string;
}

const formatReportSize = (bytes: number): string => {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
};

const quoteCommandArg = (value: string): string => {
  if (/\s/.test(value)) {
    return `"${value.replace(/"/g, '')}"`;
  }
  return value;
};

const DISK_MUTATING_COMMAND_PATTERN = /^(mkdisk|rmdisk|fdisk|mount|unmount|mkfs|login|logout)(\s|$)/i;

const App: React.FC = () => {
  const [commands, setCommands] = useState<string>('');
  const [output, setOutput] = useState<CommandResult[]>([]);
  const [isExecuting, setIsExecuting] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [isConnected, setIsConnected] = useState(false);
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
  const [diskActionKey, setDiskActionKey] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const outputRef = useRef<HTMLDivElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const lineNumbersRef = useRef<HTMLDivElement>(null);
  const sessionIdRef = useRef<string | null>(
    typeof window !== 'undefined' ? window.sessionStorage.getItem(SESSION_STORAGE_KEY) : null
  );

  const saveSessionId = useCallback((id: string | null) => {
    sessionIdRef.current = id;
    if (typeof window === 'undefined') return;
    if (id) {
      window.sessionStorage.setItem(SESSION_STORAGE_KEY, id);
    } else {
      window.sessionStorage.removeItem(SESSION_STORAGE_KEY);
    }
  }, []);

  const addToOutput = useCallback((command: string, result: string, isError: boolean = false) => {
    const timestamp = new Date().toLocaleTimeString();
    setOutput(prev => [...prev, {
      command,
      output: result,
      timestamp,
      isError
    }]);
  }, []);

  const ensureSession = useCallback(async (forceNew: boolean = false): Promise<string | null> => {
    if (!forceNew && sessionIdRef.current) {
      try {
        const verifyRes = await fetch(`${BACKEND_URL}/session`, {
          method: 'GET',
          headers: {
            'X-Session-ID': sessionIdRef.current,
          },
        });
        if (verifyRes.ok) {
          return sessionIdRef.current;
        }
      } catch {
        return null;
      }
      saveSessionId(null);
    }

    try {
      const createRes = await fetch(`${BACKEND_URL}/session`, {
        method: 'POST',
      });
      const data: SessionApiResponse = await createRes.json();
      if (createRes.ok && data.success && data.sessionId) {
        saveSessionId(data.sessionId);
        return data.sessionId;
      }
      addToOutput('', data.error || 'No se pudo iniciar una sesion aislada en el servidor', true);
      return null;
    } catch {
      return null;
    }
  }, [addToOutput, saveSessionId]);

  const fetchReports = useCallback(async (overrideSessionId?: string) => {
    const activeId = overrideSessionId || sessionIdRef.current;
    if (!activeId) {
      setReports([]);
      return;
    }

    setIsLoadingReports(true);
    setReportsError(null);
    try {
      const response = await fetch(`${BACKEND_URL}/reports`, {
        method: 'GET',
        headers: {
          'X-Session-ID': activeId,
        },
      });
      if (response.status === 401) {
        saveSessionId(null);
        setReports([]);
        setSelectedReport(null);
        setReportContent('');
        setReportsError('La sesion expiro al consultar los reportes.');
        return;
      }
      const data: ReportsListResponse = await response.json();
      if (response.ok && data.success) {
        const list = Array.isArray(data.reports) ? data.reports : [];
        setReports(list);
        setSelectedReport(prev => {
          if (!prev) return null;
          return list.find(item => item.id === prev.id) || null;
        });
      } else {
        setReportsError(data.error || 'No se pudo obtener el listado de reportes.');
      }
    } catch {
      setReportsError('Error de conexion al consultar los reportes.');
    } finally {
      setIsLoadingReports(false);
    }
  }, [saveSessionId]);

  const handleViewReport = useCallback(async (report: ReportItem) => {
    const activeId = sessionIdRef.current || await ensureSession(false);
    if (!activeId) {
      setContentError('No hay una sesion valida para consultar este reporte.');
      return;
    }

    setSelectedReport(report);
    setIsLoadingContent(true);
    setContentError(null);
    setReportContent('');

    try {
      const response = await fetch(`${BACKEND_URL}/reports/${encodeURIComponent(report.id)}`, {
        method: 'GET',
        headers: {
          'X-Session-ID': activeId,
        },
      });

      if (response.status === 401) {
        saveSessionId(null);
        setContentError('La sesion expiro. Recarga o ejecuta un comando para iniciar una nueva sesion.');
        return;
      }

      if (!response.ok) {
        let detail = `Error HTTP ${response.status}`;
        try {
          const errData: BackendResponse = await response.json();
          if (errData.error) detail = errData.error;
        } catch {
          // conservar detalle generico si la respuesta no es JSON
        }
        setContentError(detail);
        return;
      }

      const text = await response.text();
      setReportContent(text);
    } catch {
      setContentError('No se pudo cargar el contenido del reporte.');
    } finally {
      setIsLoadingContent(false);
    }
  }, [ensureSession, saveSessionId]);

  const handleDownloadReport = useCallback(async (report: ReportItem) => {
    const activeId = sessionIdRef.current || await ensureSession(false);
    if (!activeId) {
      setReportsError('No hay una sesion valida para descargar este reporte.');
      return;
    }

    setReportsError(null);
    try {
      const response = await fetch(`${BACKEND_URL}/reports/${encodeURIComponent(report.id)}/download`, {
        method: 'GET',
        headers: {
          'X-Session-ID': activeId,
        },
      });

      if (response.status === 401) {
        saveSessionId(null);
        setReportsError('La sesion expiro al intentar descargar el reporte.');
        return;
      }

      if (!response.ok) {
        let detail = `Error HTTP ${response.status}`;
        try {
          const errData: BackendResponse = await response.json();
          if (errData.error) detail = errData.error;
        } catch {
          // conservar detalle generico si la respuesta no es JSON
        }
        setReportsError(detail);
        return;
      }

      const blob = await response.blob();
      const objectUrl = window.URL.createObjectURL(blob);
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
  }, [ensureSession, saveSessionId]);

  const fetchDisks = useCallback(async (overrideSessionId?: string) => {
    const activeId = overrideSessionId || sessionIdRef.current;
    if (!activeId) {
      setDisks([]);
      return;
    }

    setIsLoadingDisks(true);
    setDisksError(null);
    try {
      const response = await fetch(`${BACKEND_URL}/disks`, {
        method: 'GET',
        headers: {
          'X-Session-ID': activeId,
        },
      });
      if (response.status === 401) {
        saveSessionId(null);
        setDisks([]);
        setDisksError('La sesion expiro al consultar los discos virtuales.');
        return;
      }
      const data: DisksListResponse = await response.json();
      if (response.ok && data.success) {
        setDisks(Array.isArray(data.disks) ? data.disks : []);
      } else {
        setDisksError(data.error || 'No se pudo obtener el listado de discos virtuales.');
      }
    } catch {
      setDisksError('Error de conexion al consultar los discos virtuales.');
    } finally {
      setIsLoadingDisks(false);
    }
  }, [saveSessionId]);

  const handlePartitionMountToggle = useCallback(async (diskName: string, partition: PartitionInfo) => {
    const activeId = sessionIdRef.current || await ensureSession(false);
    if (!activeId) {
      setDisksError('No hay una sesion valida para operar sobre el disco.');
      return;
    }

    const command = partition.mounted && partition.mountId
      ? `unmount -id=${quoteCommandArg(partition.mountId)}`
      : `mount -diskName=${quoteCommandArg(diskName)} -name=${quoteCommandArg(partition.name)}`;
    const actionId = `${diskName}:${partition.name}`;

    setDiskActionKey(actionId);
    setDisksError(null);

    try {
      const response = await fetch(`${BACKEND_URL}/execute`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-Session-ID': activeId,
        },
        body: JSON.stringify({ command }),
      });

      if (response.status === 401) {
        saveSessionId(null);
        setDisks([]);
        setReports([]);
        setSelectedReport(null);
        setReportContent('');
        const renewed = await ensureSession(true);
        if (renewed) {
          await Promise.all([fetchDisks(renewed), fetchReports(renewed)]);
        }
        setDisksError('La sesion anterior expiro. Se inicio una nueva sesion aislada.');
        return;
      }

      if (!response.ok) {
        let detail = `Error HTTP ${response.status}`;
        try {
          const errBody: BackendResponse = await response.json();
          if (errBody.error) detail = errBody.error;
        } catch {
          // conservar mensaje HTTP generico si no hay cuerpo JSON
        }
        setDisksError(detail);
        addToOutput(command, detail, true);
        return;
      }

      const result: BackendResponse = await response.json();
      if (result.success) {
        addToOutput(command, result.output || 'Operacion completada exitosamente', false);
      } else {
        const msg = result.error || 'Error al ejecutar la operacion sobre la particion';
        setDisksError(msg);
        addToOutput(command, msg, true);
      }
      await fetchDisks(activeId);
    } catch {
      const msg = 'Error de conexion al operar sobre la particion.';
      setDisksError(msg);
      addToOutput(command, msg, true);
    } finally {
      setDiskActionKey(null);
    }
  }, [addToOutput, ensureSession, fetchDisks, fetchReports, saveSessionId]);

  const checkBackendConnection = useCallback(async () => {
    try {
      const response = await fetch(`${BACKEND_URL}/health`);
      if (response.ok) {
        setIsConnected(true);
        addToOutput('', 'Conectado al backend ExtreamFS', false);
        const sid = await ensureSession(false);
        if (sid) {
          await Promise.all([fetchDisks(sid), fetchReports(sid)]);
        }
      } else {
        setIsConnected(false);
        addToOutput('', 'Error de conexión con el backend', true);
      }
    } catch {
      setIsConnected(false);
      addToOutput('', 'Backend no disponible. Asegúrate de que esté ejecutándose en puerto 8080', true);
    }
  }, [addToOutput, ensureSession, fetchDisks, fetchReports]);

  useEffect(() => {
    checkBackendConnection();
  }, [checkBackendConnection]);


  useEffect(() => {
    if (outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [output]);

  
  const handleTextareaScroll = () => {
    if (textareaRef.current && lineNumbersRef.current) {
      lineNumbersRef.current.scrollTop = textareaRef.current.scrollTop;
    }
  };

  const handleFileLoad = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;

   
    if (!file.name.endsWith('.smia')) {
      addToOutput('', 'Error: Solo se permiten archivos con extensión .smia', true);
      return;
    }

    setIsLoading(true);
    const reader = new FileReader();
    
    reader.onload = (e) => {
      const content = e.target?.result as string;
      setCommands(content);
      addToOutput('', `Archivo "${file.name}" cargado exitosamente`, false);
      setIsLoading(false);
    };

    reader.onerror = () => {
      addToOutput('', 'Error al leer el archivo', true);
      setIsLoading(false);
    };

    reader.readAsText(file);
  };

  const executeCommands = async () => {
    if (!commands.trim()) {
      addToOutput('', 'No hay comandos para ejecutar', true);
      return;
    }

    if (!isConnected) {
      addToOutput('', 'No hay conexión con el backend. Verifica que esté ejecutándose.', true);
      return;
    }

    setIsExecuting(true);
    const activeSessionId = sessionIdRef.current || await ensureSession(false);
    if (!activeSessionId) {
      addToOutput('', 'No se pudo obtener una sesion valida del servidor', true);
      setIsExecuting(false);
      return;
    }

    const commandLines = commands.split('\n').filter(line => line.trim());

    for (const command of commandLines) {
      if (command.trim().startsWith('#') || !command.trim()) continue;

      try {
        addToOutput(command.trim(), 'Ejecutando...', false);
        
        const response = await fetch(`${BACKEND_URL}/execute`, {
          method: 'POST',
          headers: {
            'Content-Type': 'application/json',
            'X-Session-ID': activeSessionId,
          },
          body: JSON.stringify({ command: command.trim() }),
        });

        if (response.ok) {
          const result: BackendResponse = await response.json();
          
          setOutput(prev => prev.slice(0, -1));
          
          if (result.success) {
            addToOutput(command.trim(), result.output || 'Comando ejecutado exitosamente', false);
            if (/^rep(\s|$)/i.test(command.trim())) {
              await fetchReports(activeSessionId);
            }
            if (DISK_MUTATING_COMMAND_PATTERN.test(command.trim())) {
              await fetchDisks(activeSessionId);
            }
          } else {
            addToOutput(command.trim(), result.error || 'Error desconocido', true);
          }
        } else if (response.status === 401) {
          setOutput(prev => prev.slice(0, -1));
          saveSessionId(null);
          setDisks([]);
          setReports([]);
          setSelectedReport(null);
          setReportContent('');
          const renewed = await ensureSession(true);
          if (renewed) {
            await Promise.all([fetchDisks(renewed), fetchReports(renewed)]);
          }
          addToOutput(
            command.trim(),
            renewed
              ? 'La sesion anterior expiro. Se creo una nueva sesion aislada; ejecuta nuevamente tus comandos.'
              : 'La sesion expiro y no se pudo crear una nueva sesion.',
            true
          );
          break;
        } else {
          setOutput(prev => prev.slice(0, -1));
          let errorDetail = `Error HTTP: ${response.status} - ${response.statusText}`;
          try {
            const errBody: BackendResponse = await response.json();
            if (errBody.error) {
              errorDetail = errBody.error;
            }
          } catch {
            // conservar mensaje HTTP generico si no hay cuerpo JSON
          }
          addToOutput(command.trim(), errorDetail, true);
        }
      } catch (error) {
        setOutput(prev => prev.slice(0, -1));
        addToOutput(command.trim(), `Error de conexión: ${error}`, true);
      }

     
      await new Promise(resolve => setTimeout(resolve, 300));
    }

    setIsExecuting(false);
  };

  const clearOutput = () => {
    setOutput([]);
  };

  const triggerFileInput = () => {
    fileInputRef.current?.click();
  };

  const reconnectBackend = () => {
    addToOutput('', 'Intentando reconectar...', false);
    checkBackendConnection();
  };

  return (
    <div className="app">
      {/* Header */}
      <header className="header">
        <div className="header-content">
          <h1 className="title">
            ExtreamFS
          </h1>
          <div className="status-indicator">
            <span className="status-text">
              {isExecuting ? 'Ejecutando...' : isConnected ? 'Conectado' : 'Desconectado'}
            </span>
            {!isConnected && (
              <button className="btn btn-sm btn-secondary" onClick={reconnectBackend}>
                Reconectar
              </button>
            )}
          </div>
        </div>
      </header>

      {/* Main Content */}
      <main className="main-content">
        {/* Left Panel - Commands */}
        <div className="panel commands-panel">
          <div className="panel-header">
            <h2 className="panel-title">
              Comandos
            </h2>
            <div className="panel-actions">
              <button 
                className="btn btn-secondary"
                onClick={triggerFileInput}
                disabled={isLoading}
              >
                {isLoading ? (
                  <>
                    Cargando...
                  </>
                ) : (
                  <>
                    Cargar .smia
                  </>
                )}
              </button>
              <input
                ref={fileInputRef}
                type="file"
                accept=".smia"
                onChange={handleFileLoad}
                style={{ display: 'none' }}
              />
            </div>
          </div>
          
          <div className="textarea-container">
            <textarea
              ref={textareaRef} 
              className="commands-textarea"
              value={commands}
              onChange={(e) => setCommands(e.target.value)}
              onScroll={handleTextareaScroll} 
              placeholder="# Escribe tus comandos aquí..."
              spellCheck={false}
            />
            <div ref={lineNumbersRef} className="line-numbers"> 
              {commands.split('\n').map((_, index) => (
                <div key={index} className="line-number">
                  {index + 1}
                </div>
              ))}
            </div>
          </div>

          <div className="panel-footer">
            <button
              className="btn btn-primary"
              onClick={executeCommands}
              disabled={isExecuting || !commands.trim() || !isConnected}
            >
              {isExecuting ? (
                <>
                  Ejecutando...
                </>
              ) : (
                <>
                  Ejecutar
                </>
              )}
            </button>
          </div>
        </div>

        {/* Right Panel - Output */}
        <div className="panel output-panel">
          <div className="panel-header">
            <h2 className="panel-title">
              Salida del Terminal
            </h2>
            <div className="panel-actions">
              <button 
                className="btn btn-danger"
                onClick={clearOutput}
                disabled={output.length === 0}
              >
                Limpiar
              </button>
            </div>
          </div>

          <div className="output-container" ref={outputRef}>
            {output.length === 0 ? (
              <div className="output-empty">
                <p>No hay salida que mostrar</p>
                <small>Ejecuta algunos comandos para ver los resultados aquí</small>
              </div>
            ) : (
              output.map((result, index) => (
                <div 
                  key={index} 
                  className={`output-entry ${result.isError ? 'error' : 'success'}`}
                >
                  {result.command && (
                    <div className="command-line">
                      <span className="prompt">╰─➤</span>
                      <span className="command">{result.command}</span>
                      <span className="timestamp">{result.timestamp}</span>
                    </div>
                  )}
                  <div className="output-line">
                    <pre>{result.output}</pre>
                  </div>
                </div>
              ))
            )}
          </div>
        </div>

        {/* Disks Manager Panel */}
        <section className="panel disks-panel" aria-label="Administrador de discos virtuales">
          <div className="panel-header">
            <h2 className="panel-title">
              Discos Virtuales
              <span className="reports-count-badge">{disks.length}</span>
            </h2>
            <div className="panel-actions">
              <button
                className="btn btn-secondary"
                onClick={() => fetchDisks()}
                disabled={!isConnected || isLoadingDisks}
              >
                {isLoadingDisks ? 'Actualizando...' : 'Actualizar'}
              </button>
            </div>
          </div>

          <div className="disks-body">
            {disksError && (
              <div className="reports-error" role="alert">
                {disksError}
              </div>
            )}

            {isLoadingDisks && disks.length === 0 ? (
              <div className="reports-empty">
                <p>Cargando discos virtuales...</p>
              </div>
            ) : disks.length === 0 ? (
              <div className="reports-empty">
                <p>No hay discos virtuales en esta sesion</p>
                <small>Ejecuta mkdisk para crear un disco virtual y visualizar sus particiones</small>
              </div>
            ) : (
              <div className="disks-grid">
                {disks.map((disk) => (
                  <article key={disk.name} className={`disk-card ${disk.corrupted ? 'corrupted' : ''}`}>
                    <div className="disk-card-header">
                      <div className="disk-card-title-group">
                        <h3 className="disk-card-name">{disk.name}</h3>
                        {!disk.corrupted && (
                          <span className="report-badge report-badge-type">
                            Ajuste {disk.fit}
                          </span>
                        )}
                        <span className={`disk-status-badge ${disk.mountedCount > 0 ? 'mounted' : 'idle'}`}>
                          {disk.mountedCount > 0 ? `${disk.mountedCount} montada(s)` : 'Sin montar'}
                        </span>
                      </div>

                      <div className="disk-capacity-summary">
                        <span>Total: <strong>{formatReportSize(disk.totalSize)}</strong></span>
                        <span>Ocupado: <strong>{formatReportSize(disk.usedSize)}</strong> ({disk.usedPercentage.toFixed(1)}%)</span>
                        <span>Libre: <strong>{formatReportSize(disk.freeSize)}</strong></span>
                      </div>
                    </div>

                    {disk.corrupted ? (
                      <div className="reports-error" role="alert">
                        Disco invalido o corrupto: {disk.error || 'no se pudo leer la estructura MBR'}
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
                              title={`${seg.name} (${seg.type.toUpperCase()}): ${formatReportSize(seg.size)} - ${seg.percentage.toFixed(2)}%`}
                            >
                              {seg.percentage >= 8 && (
                                <span className="disk-bar-label">{seg.name}</span>
                              )}
                            </div>
                          ))}
                        </div>

                        <div className="disk-legend">
                          <span className="disk-legend-item"><i className="disk-legend-dot seg-mbr" />MBR</span>
                          <span className="disk-legend-item"><i className="disk-legend-dot seg-primary" />Primaria</span>
                          <span className="disk-legend-item"><i className="disk-legend-dot seg-extended" />Extendida</span>
                          <span className="disk-legend-item"><i className="disk-legend-dot seg-ebr" />EBR</span>
                          <span className="disk-legend-item"><i className="disk-legend-dot seg-logical" />Logica</span>
                          <span className="disk-legend-item"><i className="disk-legend-dot seg-free" />Libre</span>
                        </div>

                        {disk.partitions.length === 0 ? (
                          <div className="disk-no-partitions">
                            Sin particiones creadas. Usa fdisk para particionar este disco.
                          </div>
                        ) : (
                          <div className="disk-partitions-list">
                            {disk.partitions.map((part) => {
                              const actionId = `${disk.name}:${part.name}`;
                              const isBusy = diskActionKey === actionId || isExecuting;
                              return (
                                <div key={`${disk.name}-${part.name}-${part.start}`} className="partition-group">
                                  <div className="partition-row">
                                    <div className="partition-main">
                                      <span className="partition-name">{part.name}</span>
                                      <span className={`partition-type-badge type-${part.type.toLowerCase()}`}>
                                        {part.type === 'E' ? 'Extendida' : 'Primaria'}
                                      </span>
                                      <span className="partition-meta">
                                        {formatReportSize(part.size)} ({part.percentage.toFixed(1)}%)
                                      </span>
                                      <span className="partition-meta">
                                        Inicio: {part.start} B
                                      </span>
                                      <span className="partition-meta">
                                        Fit: {part.fit}
                                      </span>
                                    </div>

                                    <div className="partition-actions">
                                      {part.type === 'P' ? (
                                        <>
                                          <span className={`partition-mount-badge ${part.mounted ? 'mounted' : 'unmounted'}`}>
                                            {part.mounted ? `Montada: ${part.mountId}` : 'Sin montar'}
                                          </span>
                                          {part.hasSession && (
                                            <span className="partition-session-badge">
                                              Sesion activa
                                            </span>
                                          )}
                                          <button
                                            className={`btn btn-sm ${part.mounted ? 'btn-danger' : 'btn-primary'}`}
                                            onClick={() => handlePartitionMountToggle(disk.name, part)}
                                            disabled={!isConnected || isBusy}
                                          >
                                            {isBusy ? 'Procesando...' : part.mounted ? 'Desmontar' : 'Montar'}
                                          </button>
                                        </>
                                      ) : (
                                        <span className="partition-mount-badge unmounted">
                                          Contenedor ({part.logical ? part.logical.length : 0} logica(s))
                                        </span>
                                      )}
                                    </div>
                                  </div>

                                  {part.type === 'E' && part.logical && part.logical.length > 0 && (
                                    <div className="logical-partitions-list">
                                      {part.logical.map((logical) => (
                                        <div key={`${disk.name}-${part.name}-${logical.name}-${logical.start}`} className="partition-row logical-row">
                                          <div className="partition-main">
                                            <span className="partition-name">{logical.name}</span>
                                            <span className="partition-type-badge type-l">Logica</span>
                                            <span className="partition-meta">
                                              {formatReportSize(logical.size)} ({logical.percentage.toFixed(1)}%)
                                            </span>
                                            <span className="partition-meta">
                                              Inicio: {logical.start} B (EBR: {logical.ebrStart} B)
                                            </span>
                                          </div>
                                          <div className="partition-actions">
                                            <span className="partition-mount-badge unmounted">
                                              {logical.status}
                                            </span>
                                          </div>
                                        </div>
                                      ))}
                                    </div>
                                  )}
                                </div>
                              );
                            })}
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

        {/* Reports Panel */}
        <section className="panel reports-panel" aria-label="Visor de reportes">
          <div className="panel-header">
            <h2 className="panel-title">
              Reportes
              <span className="reports-count-badge">{reports.length}</span>
            </h2>
            <div className="panel-actions">
              <button
                className="btn btn-secondary"
                onClick={() => fetchReports()}
                disabled={!isConnected || isLoadingReports}
              >
                {isLoadingReports ? 'Actualizando...' : 'Actualizar'}
              </button>
            </div>
          </div>

          <div className="reports-body">
            <div className="reports-list-pane">
              {reportsError && (
                <div className="reports-error" role="alert">
                  {reportsError}
                </div>
              )}

              {isLoadingReports && reports.length === 0 ? (
                <div className="reports-empty">
                  <p>Cargando reportes...</p>
                </div>
              ) : reports.length === 0 ? (
                <div className="reports-empty">
                  <p>No hay reportes generados en esta sesion</p>
                  <small>Ejecuta el comando rep para visualizar reportes HTML o TXT aqui</small>
                </div>
              ) : (
                <ul className="reports-list">
                  {reports.map((report) => {
                    const isSelected = selectedReport?.id === report.id;
                    return (
                      <li
                        key={report.id}
                        className={`report-card ${isSelected ? 'selected' : ''}`}
                      >
                        <div className="report-card-info">
                          <div className="report-card-title">{report.name}</div>
                          <div className="report-card-meta">
                            <span className="report-badge report-badge-type">
                              {report.type.toUpperCase()}
                            </span>
                            <span className="report-badge report-badge-format">
                              {report.format.toUpperCase()}
                            </span>
                            <span className="report-size">
                              {formatReportSize(report.sizeBytes)}
                            </span>
                          </div>
                        </div>
                        <div className="report-card-actions">
                          <button
                            className="btn btn-primary btn-sm"
                            onClick={() => handleViewReport(report)}
                            disabled={isLoadingContent && isSelected}
                          >
                            Ver
                          </button>
                          <button
                            className="btn btn-secondary btn-sm"
                            onClick={() => handleDownloadReport(report)}
                          >
                            Descargar
                          </button>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              )}
            </div>

            <div className="reports-viewer-pane">
              {!selectedReport ? (
                <div className="reports-empty">
                  <p>Visor de reportes</p>
                  <small>Selecciona un reporte de la lista para visualizarlo en un entorno seguro</small>
                </div>
              ) : (
                <>
                  <div className="report-viewer-toolbar">
                    <div className="report-viewer-heading">
                      <span className="report-viewer-name">{selectedReport.name}</span>
                      <span className="report-badge report-badge-type">
                        {selectedReport.type.toUpperCase()}
                      </span>
                      <span className="report-badge report-badge-format">
                        {selectedReport.format.toUpperCase()}
                      </span>
                    </div>
                    <div className="report-viewer-actions">
                      <button
                        className="btn btn-secondary btn-sm"
                        onClick={() => handleDownloadReport(selectedReport)}
                      >
                        Descargar
                      </button>
                      <button
                        className="btn btn-danger btn-sm"
                        onClick={() => {
                          setSelectedReport(null);
                          setReportContent('');
                          setContentError(null);
                        }}
                      >
                        Cerrar
                      </button>
                    </div>
                  </div>

                  {isLoadingContent ? (
                    <div className="reports-empty">
                      <p>Cargando contenido del reporte...</p>
                    </div>
                  ) : contentError ? (
                    <div className="reports-error" role="alert">
                      {contentError}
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
            </div>
          </div>
        </section>
      </main>
    </div>
  );
};

export default App;