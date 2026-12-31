import type {
  BackendResponse,
  DisksListResponse,
  ReportsListResponse,
  SessionApiResponse,
} from '../types/extreamfs';

const rawBackendUrl = import.meta.env.VITE_BACKEND_URL || 'http://localhost:8080';
export const BACKEND_URL = rawBackendUrl.replace(/\/+$/, '');
export const SESSION_STORAGE_KEY = 'extreamfs_session_id';

export async function checkHealth(): Promise<boolean> {
  const response = await fetch(`${BACKEND_URL}/health`, {
    method: 'GET',
  });
  return response.ok;
}

export async function verifySession(
  sessionId: string
): Promise<{ status: number; data: SessionApiResponse | null }> {
  const response = await fetch(`${BACKEND_URL}/session`, {
    method: 'GET',
    headers: {
      'X-Session-ID': sessionId,
    },
  });
  let data: SessionApiResponse | null = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }
  return { status: response.status, data };
}

export async function createSession(): Promise<{ status: number; data: SessionApiResponse | null }> {
  const response = await fetch(`${BACKEND_URL}/session`, {
    method: 'POST',
  });
  let data: SessionApiResponse | null = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }
  return { status: response.status, data };
}

export async function executeCommandRequest(
  sessionId: string,
  command: string
): Promise<{ status: number; statusText: string; data: BackendResponse | null }> {
  const response = await fetch(`${BACKEND_URL}/execute`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'X-Session-ID': sessionId,
    },
    body: JSON.stringify({ command }),
  });

  let data: BackendResponse | null = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }

  return {
    status: response.status,
    statusText: response.statusText,
    data,
  };
}

export async function fetchDisksRequest(
  sessionId: string
): Promise<{ status: number; data: DisksListResponse | null }> {
  const response = await fetch(`${BACKEND_URL}/disks`, {
    method: 'GET',
    headers: {
      'X-Session-ID': sessionId,
    },
  });
  let data: DisksListResponse | null = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }
  return { status: response.status, data };
}

export async function fetchReportsRequest(
  sessionId: string
): Promise<{ status: number; data: ReportsListResponse | null }> {
  const response = await fetch(`${BACKEND_URL}/reports`, {
    method: 'GET',
    headers: {
      'X-Session-ID': sessionId,
    },
  });
  let data: ReportsListResponse | null = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }
  return { status: response.status, data };
}

export async function fetchReportContentRequest(
  sessionId: string,
  reportId: string
): Promise<{ ok: boolean; status: number; text: string; error?: string }> {
  const response = await fetch(`${BACKEND_URL}/reports/${encodeURIComponent(reportId)}`, {
    method: 'GET',
    headers: {
      'X-Session-ID': sessionId,
    },
  });

  if (!response.ok) {
    let error = `Error HTTP ${response.status}`;
    try {
      const errData: BackendResponse = await response.json();
      if (errData.error) error = errData.error;
    } catch {
      // conservar error HTTP generico
    }
    return { ok: false, status: response.status, text: '', error };
  }

  const text = await response.text();
  return { ok: true, status: response.status, text };
}

export async function downloadReportRequest(
  sessionId: string,
  reportId: string
): Promise<{ ok: boolean; status: number; blob: Blob | null; error?: string }> {
  const response = await fetch(`${BACKEND_URL}/reports/${encodeURIComponent(reportId)}/download`, {
    method: 'GET',
    headers: {
      'X-Session-ID': sessionId,
    },
  });

  if (!response.ok) {
    let error = `Error HTTP ${response.status}`;
    try {
      const errData: BackendResponse = await response.json();
      if (errData.error) error = errData.error;
    } catch {
      // conservar error HTTP generico
    }
    return { ok: false, status: response.status, blob: null, error };
  }

  const blob = await response.blob();
  return { ok: true, status: response.status, blob };
}
