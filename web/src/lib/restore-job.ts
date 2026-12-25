import type { RestoreJob } from '$lib/api/client';

const STORAGE_KEY = 'buhgalter.restore.job';
const RESTORE_WS_PATH = '/api/v2/restore/ws';
const SNAPSHOT_WAIT_MS = 400;

type RestoreRealtimeEvent = {
	type?: string;
	job_id?: string;
	status?: RestoreJob['status'];
	source?: RestoreJob['source'];
	configured?: boolean;
	error_message?: string;
	filename?: string;
};

export function rememberRestoreJob(id: string): void {
	try {
		sessionStorage.setItem(STORAGE_KEY, id);
	} catch {
		// private mode
	}
}

export function readRememberedRestoreJob(): string | null {
	try {
		return sessionStorage.getItem(STORAGE_KEY);
	} catch {
		return null;
	}
}

export function clearRememberedRestoreJob(): void {
	try {
		sessionStorage.removeItem(STORAGE_KEY);
	} catch {
		// private mode
	}
}

function wsURL(): string {
	const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
	return `${proto}//${location.host}${RESTORE_WS_PATH}`;
}

function jobFromEvent(ev: RestoreRealtimeEvent): RestoreJob | null {
	const id = ev.job_id?.trim();
	if (!id) return null;
	const status = ev.status;
	if (status !== 'queued' && status !== 'running' && status !== 'done' && status !== 'failed') {
		return null;
	}
	return {
		id,
		status,
		source: ev.source === 'setup' ? 'setup' : 'admin',
		filename: ev.filename,
		configured: ev.configured,
		error_message: ev.error_message,
		created_at: ''
	};
}

function isRestoreEvent(type: string | undefined): boolean {
	return type === 'restore.progress' || type === 'restore.done' || type === 'restore.failed';
}

function parseEvent(raw: string): RestoreRealtimeEvent | null {
	try {
		return JSON.parse(raw) as RestoreRealtimeEvent;
	} catch {
		return null;
	}
}

/**
 * Snapshot of the current or last restore job from WebSocket `/restore/ws`.
 * The server sends hello, then the snapshot when a job exists.
 */
export function peekRestoreSnapshot(timeoutMs = 3_000): Promise<RestoreJob | null> {
	const deadline = Date.now() + timeoutMs;

	return new Promise((resolve) => {
		let settled = false;
		let socket: WebSocket | null = null;
		let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
		let snapshotTimer: ReturnType<typeof setTimeout> | null = null;
		let attempt = 0;

		const cleanup = () => {
			if (reconnectTimer !== null) {
				clearTimeout(reconnectTimer);
				reconnectTimer = null;
			}
			if (snapshotTimer !== null) {
				clearTimeout(snapshotTimer);
				snapshotTimer = null;
			}
			if (socket && socket.readyState < WebSocket.CLOSING) {
				socket.close();
			}
			socket = null;
		};

		const finish = (job: RestoreJob | null) => {
			if (settled) return;
			settled = true;
			cleanup();
			resolve(job);
		};

		const schedule = () => {
			if (settled) return;
			if (Date.now() >= deadline) {
				finish(null);
				return;
			}
			const delay = Math.min(5000, 400 * 2 ** Math.min(attempt, 4));
			attempt += 1;
			reconnectTimer = setTimeout(() => {
				reconnectTimer = null;
				connect();
			}, delay);
		};

		const connect = () => {
			if (settled) return;
			if (Date.now() >= deadline) {
				finish(null);
				return;
			}
			if (typeof WebSocket === 'undefined') {
				finish(null);
				return;
			}
			let ws: WebSocket;
			try {
				ws = new WebSocket(wsURL());
			} catch {
				schedule();
				return;
			}
			socket = ws;
			ws.onmessage = (msg) => {
				if (typeof msg.data !== 'string') return;
				const data = parseEvent(msg.data);
				if (!data) return;
				if (data.type === 'hello') {
					if (snapshotTimer !== null) clearTimeout(snapshotTimer);
					snapshotTimer = setTimeout(() => {
						snapshotTimer = null;
						finish(null);
					}, SNAPSHOT_WAIT_MS);
					return;
				}
				if (!isRestoreEvent(data.type)) return;
				const job = jobFromEvent(data);
				if (job) finish(job);
			};
			ws.onopen = () => {
				attempt = 0;
			};
			ws.onerror = () => {
				// onclose follows
			};
			ws.onclose = () => {
				if (socket === ws) socket = null;
				if (!settled) schedule();
			};
		};

		connect();
	});
}

/** Resume after reload: running job, or a finished job this tab already started. */
export async function findActiveRestoreJob(): Promise<RestoreJob | null> {
	const job = await peekRestoreSnapshot();
	if (!job) return null;
	if (job.status === 'queued' || job.status === 'running') {
		rememberRestoreJob(job.id);
		return job;
	}
	const remembered = readRememberedRestoreJob();
	if (remembered && remembered === job.id) return job;
	return null;
}

/**
 * Follow a restore job over WebSocket only. The server sends the current job
 * on connect and terminal events when it finishes — no GET /restore/jobs poll.
 */
export function waitForRestoreJob(id: string, timeoutMs = 600_000): Promise<RestoreJob> {
	rememberRestoreJob(id);
	const deadline = Date.now() + timeoutMs;

	return new Promise<RestoreJob>((resolve, reject) => {
		let settled = false;
		let socket: WebSocket | null = null;
		let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
		let attempt = 0;

		const cleanup = () => {
			if (reconnectTimer !== null) {
				clearTimeout(reconnectTimer);
				reconnectTimer = null;
			}
			if (socket && socket.readyState < WebSocket.CLOSING) {
				socket.close();
			}
			socket = null;
		};

		const finish = (job: RestoreJob) => {
			if (settled) return;
			settled = true;
			cleanup();
			if (job.status === 'done' || job.status === 'failed') {
				clearRememberedRestoreJob();
			}
			resolve(job);
		};

		const fail = (err: unknown) => {
			if (settled) return;
			settled = true;
			cleanup();
			reject(err);
		};

		const handle = (raw: string) => {
			const data = parseEvent(raw);
			if (!data || !isRestoreEvent(data.type)) return;
			if (data.job_id && data.job_id !== id) return;
			const job = jobFromEvent(data);
			if (!job) return;
			if (job.status === 'done' || job.status === 'failed') {
				finish(job);
			}
		};

		const connect = () => {
			if (settled) return;
			if (Date.now() >= deadline) {
				fail(new Error('restore job timeout'));
				return;
			}
			if (typeof WebSocket === 'undefined') {
				fail(new Error('websocket unavailable'));
				return;
			}
			let ws: WebSocket;
			try {
				ws = new WebSocket(wsURL());
			} catch (err) {
				schedule(err);
				return;
			}
			socket = ws;
			ws.onmessage = (msg) => {
				if (typeof msg.data === 'string') handle(msg.data);
			};
			ws.onopen = () => {
				attempt = 0;
			};
			ws.onerror = () => {
				// onclose follows
			};
			ws.onclose = () => {
				if (socket === ws) socket = null;
				if (!settled) schedule();
			};
		};

		const schedule = (err?: unknown) => {
			if (settled) return;
			if (Date.now() >= deadline) {
				fail(err ?? new Error('restore job timeout'));
				return;
			}
			const delay = Math.min(5000, 400 * 2 ** Math.min(attempt, 4));
			attempt += 1;
			reconnectTimer = setTimeout(() => {
				reconnectTimer = null;
				connect();
			}, delay);
		};

		connect();
	});
}
