import React, { useEffect, useRef } from 'react';
import type { CommandResult } from '../types/extreamfs';
import { PlayIcon, TrashIcon, UploadIcon } from './Icons';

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

  return (
    <div className="terminal-grid">
      <section className="card terminal-card" aria-label="Editor de comandos">
        <div className="card-header">
          <div className="card-title-group">
            <h2 className="card-title">Comandos</h2>
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={() => fileInputRef.current?.click()}
              disabled={isLoadingFile}
            >
              <UploadIcon size={14} />
              <span>{isLoadingFile ? 'Cargando...' : 'Cargar .smia'}</span>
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
            placeholder="# Escribe tus comandos EXT2 aqui..."
            spellCheck={false}
          />
        </div>

        <div className="terminal-footer">
          <span className="card-subtitle">
            {lines.filter((l) => l.trim() && !l.trim().startsWith('#')).length} comando(s)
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

      <section className="card terminal-card" aria-label="Salida de la terminal">
        <div className="card-header">
          <div className="card-title-group">
            <h2 className="card-title">Salida del terminal</h2>
          </div>
          <div className="card-actions">
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              onClick={onClearOutput}
              disabled={output.length === 0}
            >
              <TrashIcon size={14} />
              <span>Limpiar</span>
            </button>
          </div>
        </div>

        <div className="terminal-output" ref={outputRef}>
          {output.length === 0 ? (
            <div className="terminal-empty">
              <p>No hay salida que mostrar</p>
              <small>Ejecuta comandos para inspeccionar los resultados aqui</small>
            </div>
          ) : (
            output.map((entry) => (
              <div
                key={entry.id}
                className={`terminal-entry ${entry.isError ? 'error' : 'success'}`}
              >
                {entry.command && (
                  <div className="terminal-entry-header">
                    <span className="terminal-prompt">$</span>
                    <span className="terminal-cmd">{entry.command}</span>
                    <span className="terminal-time">{entry.timestamp}</span>
                  </div>
                )}
                <pre className="terminal-pre">{entry.output}</pre>
              </div>
            ))
          )}
        </div>
      </section>
    </div>
  );
};
