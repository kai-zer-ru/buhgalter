import { afterEach, describe, expect, it, vi } from 'vitest';

const refreshFamilyMe = vi.fn().mockResolvedValue({ family: null });

vi.mock('$lib/family/membership', () => ({
	refreshFamilyMe: () => refreshFamilyMe()
}));

vi.mock('./ref-cache', async (importOriginal) => {
	const actual = await importOriginal<typeof import('./ref-cache')>();
	return {
		...actual,
		notifyRealtimeInvalidate: vi.fn(),
		notifyRealtimeInvalidatePaths: vi.fn(),
		setRealtimeLive: vi.fn()
	};
});

vi.mock('./tx-changes-catchup', () => ({
	catchUpAfterReconnect: vi.fn(),
	seedTransactionChangesCursor: vi.fn()
}));

describe('realtime invalidate refreshes family membership', () => {
	afterEach(async () => {
		const { resetRealtimeForTests } = await import('./realtime');
		const { resetRefCacheForTests } = await import('./ref-cache');
		resetRealtimeForTests();
		resetRefCacheForTests();
		refreshFamilyMe.mockClear();
	});

	it('coarse invalidate (member joined/left) refreshes familyMe', async () => {
		const { deliverRealtimeMessageForTests } = await import('./realtime');
		deliverRealtimeMessageForTests(JSON.stringify({ v: 1, type: 'invalidate' }));
		await vi.waitFor(() => expect(refreshFamilyMe).toHaveBeenCalledOnce());
	});

	it('family hint paths refresh familyMe', async () => {
		const { deliverRealtimeMessageForTests } = await import('./realtime');
		deliverRealtimeMessageForTests(
			JSON.stringify({
				v: 1,
				type: 'invalidate',
				hint_paths: ['/api/v2/family/me/invites']
			})
		);
		await vi.waitFor(() => expect(refreshFamilyMe).toHaveBeenCalledOnce());
	});

	it('ledger-only hints do not refetch membership', async () => {
		const { deliverRealtimeMessageForTests } = await import('./realtime');
		deliverRealtimeMessageForTests(
			JSON.stringify({ v: 1, type: 'invalidate', hint_paths: ['/api/v2/transactions'] })
		);
		await new Promise((r) => setTimeout(r, 10));
		expect(refreshFamilyMe).not.toHaveBeenCalled();
	});
});
