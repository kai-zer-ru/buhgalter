export type ExportCSVParams = {
	from?: string;
	to?: string;
	wallet_id?: string;
	category_id?: string;
	format?: 'buhgalter' | 'cubux';
};

/** Native Buhgalter dump is always the full ledger; date/wallet/category filters are Cubux-only. */
export function exportCSVUrl(params: ExportCSVParams): string {
	const q = new URLSearchParams();
	const format = params.format ?? 'buhgalter';
	const scoped = format === 'cubux';
	if (scoped && params.from) q.set('from', params.from);
	if (scoped && params.to) q.set('to', params.to);
	if (scoped && params.wallet_id) q.set('wallet_id', params.wallet_id);
	if (scoped && params.category_id) q.set('category_id', params.category_id);
	q.set('format', format);
	const qs = q.toString();
	return `/api/v2/export${qs ? `?${qs}` : ''}`;
}
