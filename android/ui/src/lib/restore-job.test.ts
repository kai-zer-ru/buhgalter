import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
	clearRememberedRestoreJob,
	findActiveRestoreJob,
	readRememberedRestoreJob,
	rememberRestoreJob,
	waitForRestoreJob
} from './restore-job';

vi.mock('$lib/platform/server-url', () => ({
	getServerUrl: () => 'http://192.168.1.28:8766'
}));

type Handler = ((ev: { data: string }) => void) | null;

class FakeSocket {
	static instances: FakeSocket[] = [];
	readyState = 0;
	onmessage: Handler = null;
	onopen: (() => void) | null = null;
	onerror: (() => void) | null = null;
	onclose: (() => void) | null = null;

	constructor(public url: string) {
		FakeSocket.instances.push(this);
		queueMicrotask(() => {
			this.readyState = 1;
			this.onopen?.();
		});
	}

	close() {
		this.readyState = 3;
		this.onclose?.();
	}

	emit(payload: unknown) {
		this.onmessage?.({ data: JSON.stringify(payload) });
	}
}

describe('restore job session memory', () => {
	beforeEach(() => {
		const store = new Map<string, string>();
		vi.stubGlobal('sessionStorage', {
			getItem: (key: string) => store.get(key) ?? null,
			setItem: (key: string, value: string) => {
				store.set(key, value);
			},
			removeItem: (key: string) => {
				store.delete(key);
			}
		});
	});

	afterEach(() => {
		clearRememberedRestoreJob();
		vi.unstubAllGlobals();
	});

	it('stores and clears the active restore job id', () => {
		rememberRestoreJob('job-1');
		expect(readRememberedRestoreJob()).toBe('job-1');
		clearRememberedRestoreJob();
		expect(readRememberedRestoreJob()).toBeNull();
	});
});

describe('restore job websocket follow', () => {
	beforeEach(() => {
		FakeSocket.instances = [];
		const store = new Map<string, string>();
		vi.stubGlobal('sessionStorage', {
			getItem: (key: string) => store.get(key) ?? null,
			setItem: (key: string, value: string) => {
				store.set(key, value);
			},
			removeItem: (key: string) => {
				store.delete(key);
			}
		});
		vi.stubGlobal('WebSocket', FakeSocket);
		vi.useFakeTimers();
	});

	afterEach(() => {
		clearRememberedRestoreJob();
		vi.useRealTimers();
		vi.unstubAllGlobals();
	});

	it('resolves waitForRestoreJob from restore.done without HTTP', async () => {
		const pending = waitForRestoreJob('job-ws');
		await vi.runAllTicks();
		const ws = FakeSocket.instances[0];
		expect(ws?.url).toBe('ws://192.168.1.28:8766/api/v2/restore/ws');
		ws.emit({ v: 1, type: 'hello' });
		ws.emit({
			v: 1,
			type: 'restore.done',
			job_id: 'job-ws',
			status: 'done',
			source: 'admin',
			configured: true
		});
		await expect(pending).resolves.toMatchObject({ id: 'job-ws', status: 'done' });
		expect(readRememberedRestoreJob()).toBeNull();
	});

	it('findActiveRestoreJob reads the running snapshot from the socket', async () => {
		const pending = findActiveRestoreJob();
		await vi.runAllTicks();
		const ws = FakeSocket.instances[0];
		ws.emit({ v: 1, type: 'hello' });
		ws.emit({
			v: 1,
			type: 'restore.progress',
			job_id: 'job-run',
			status: 'running',
			source: 'admin'
		});
		await expect(pending).resolves.toMatchObject({ id: 'job-run', status: 'running' });
		expect(readRememberedRestoreJob()).toBe('job-run');
	});
});
