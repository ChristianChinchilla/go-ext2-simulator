import React, { useEffect, useRef } from 'react';
import type { CommandResult } from '../types/extreamfs';
import {
  PlayIcon,
  TerminalIcon,
  TrashIcon,
  UploadIcon,
} from './Icons';

interface TerminalViewProps {
  commands: string;
  onCommandsChange: (value: string) => void;
  output: CommandResult[];
  isExecuting: boolean;
  isLoadingFile: boolean;
  isConnected: boolean;
  onExecute: () => void;
  onClearOutput: () => void;
  onFileLoad: (event: React.ChangeEvent<HTMLInputElement>) => void;
}

const QUICK_COMMANDS = [
  'mkdisk',
  'fdisk',
  'mount',
  'unmount',
  'mkfs',
  'login',
  'mkfile',
  'rep',
];

export const TerminalView: React.FC<TerminalViewProps> = ({
  commands,
  onCommandsChange,
  output,
  isExecuting,
  isLoadingFile,
  isConnected,
  onExecute,
  onClearOutput,
  onFileLoad,
}) => {
  const fileInputRef = useRef<HTMLInputElement>(null);
  const outputRef = useRef<HTMLDivElement>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const lineNumbersRef = useRef<HTMLDivElement>(null);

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

  const lines = commands.split('\n');
  const executableCount = lines.filter((l) => l.trim() && !l.trim().startsWith('#')).length;
  const errorCount = output.filter((item) => item.isError).length;

  return (
    <div className="terminal-grid">
      {/* Editor de scripts y comandos */}
      <section className="card terminal-card" aria-label="Editor de comandos">
        <div className="card-header">
          <div className="card-title-group">
            <TerminalIcon size={17} />
            <h2 className="card-title">Editor de comandos</h2>
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={() => fileInputRef.current?.click()}
              disabled={isLoadingFile || isExecuting}
            >
              <UploadIcon size={14} />
              <span>{isLoadingFile ? 'Cargando...' : 'Cargar .smia'}</span>
            </button>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => onCommandsChange('')}
              disabled={!commands || isExecuting}
            >
              Limpiar
            </button>
            <input
              ref={fileInputRef}
              type="file"
              accept=".smia"
              onChange={onFileLoad}
              style={{ display: 'none' }}
            />
          </div>
        </div>

        <div className="terminal-hint-bar" aria-label="Comandos disponibles">
          <span className="terminal-hint-label">Comandos:</span>
          <div className="terminal-hint-tags">
            {QUICK_COMMANDS.map((cmd) => (
              <code key={cmd} className="terminal-hint-tag">
                {cmd}
              </code>
            ))}
          </div>
        </div>

        <div className="terminal-editor-wrap">
          <div ref={lineNumbersRef} className="terminal-gutter" aria-hidden="true">
            {lines.map((_, idx) => (
              <div key={idx}>{idx + 1}</div>
            ))}
          </div>
          <textarea
            ref={textareaRef}
            className="terminal-textarea"
            value={commands}
            onChange={(e) => onCommandsChange(e.target.value)}
            onScroll={handleTextareaScroll}
            placeholder="# Escribe tus comandos EXT2 aqui (uno por linea)..."
            spellCheck={false}
          />
        </div>

        <div className="terminal-footer">
          <span className="mono-muted">
            {executableCount} comando(s) listos | {lines.length} linea(s)
          </span>
          <button
            type="button"
            className="btn btn-primary"
            onClick={onExecute}
            disabled={isExecuting || !commands.trim() || !isConnected}
          >
            <PlayIcon size={15} />
            <span>{isExecuting ? 'Ejecutando...' : 'Ejecutar'}</span>
          </button>
        </div>
      </section>

      {/* Consola de salida oscura */}
      <section className="card terminal-card" aria-label="Salida de la terminal">
        <div className="card-header">
          <div className="card-title-group">
            <h2 className="card-title">Salida del terminal</h2>
            <span className="badge badge-neutral">{output.length}</span>
            {errorCount > 0 && (
              <span className="badge badge-danger">{errorCount} error(es)</span>
            )}
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={onClearOutput}
              disabled={output.length === 0 || isExecuting}
            >
              <TrashIcon size={14} />
              <span>Limpiar</span>
            </button>
          </div>
        </div>

        <div className="terminal-output" ref={outputRef}>
          {output.length === 0 ? (
            <div className="terminal-empty">
              <TerminalIcon size={24} />
              <p className="terminal-empty-title">Consola lista</p>
              <small>Ejecuta comandos en el editor para visualizar las respuestas del simulador</small>
            </div>
          ) : (
            output.map((entry) => (
              <div
                key={entry.id}
                className={`terminal-entry ${entry.isError ? 'error' : 'success'}`}
              >
                <div className="terminal-entry-header">
                  {entry.command ? (
                    <>
                      <span className="terminal-prompt">$</span>
                      <span className="terminal-cmd">{entry.command}</span>
                    </>
                  ) : (
                    <span className="terminal-system-label">Sistema</span>
                  )}
                  <span className={`terminal-status-tag ${entry.isError ? 'error' : 'ok'}`}>
                    {entry.isError ? 'ERROR' : 'OK'}
                  </span>
                  <span className="terminal-time">{entry.timestamp}</span>
                </div>
                <pre className="terminal-pre">{entry.output}</pre>
              </div>
            ))
          )}
        </div>
      </section>
    </div>
  );
};
