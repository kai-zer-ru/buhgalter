<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import { _, locale } from 'svelte-i18n';
	import { tr } from '$lib/i18n';
	import {
		createImportJob,
		exportCSVUrl,
		getImportJob,
		listWallets,
		listBanks,
		listCategories,
		listSubcategories,
		peekImportHeaders,
		previewImport,
		type Wallet,
		type WalletMapEntry,
		type WalletMappingSuggestion,
		type WalletType,
		type Bank,
		type Category,
		type CategoryMapEntry,
		type CategoryMappingSuggestion,
		type ImportJob,
		type Subcategory,
		type SubcategoryMapEntry,
		type SubcategoryMappingSuggestion,
		type ImportReport
	} from '$lib/api/client';
	import { invalidateApiCache } from '$lib/api/cache';
	import { confirm } from '$lib/confirm';
	import {
		clearStoredImportJob,
		isRetriableImportJobPollError,
		readStoredImportJobSnapshot,
		restoreStepFromSnapshot,
		shouldApplyImportProgress,
		writeStoredImportJob,
		type StoredImportJobSnapshot
	} from '$lib/import-job-poll';
	import { clearRefCache, markLocalMutation } from '$lib/ref-cache';
	import {
		clearImportRealtimeEvent,
		peekImportRealtimeEvent,
		subscribeImportRealtime
	} from '$lib/realtime';
	import { randomId } from '$lib/random-id';
	import { toast } from '$lib/toast';
	import {
		IMPORT_COLUMN_FIELDS,
		walletTypeLabel,
		guessColumnMap,
		isColumnMapValid,
		type ImportColumnField
	} from '$lib/import-columns';
	import { tick } from 'svelte';
	import Select from '$lib/components/Select.svelte';
	import {
		walletSelectOptions,
		bankSelectOptions,
		categorySelectOptions,
		subcategorySelectOptions
	} from '$lib/select-options';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import { dateOnlyPicker } from '$lib/datetime-picker-standards';
	import PageTabs from '$lib/components/PageTabs.svelte';
	import ToggleSwitch from '$lib/components/ToggleSwitch.svelte';
	import { featureFlags, isFeatureEnabled } from '$lib/features';

	type Step =
		| 'upload'
		| 'settings'
		| 'mapping'
		| 'wallets'
		| 'categories'
		| 'subcategories'
		| 'preview'
		| 'importing'
		| 'done';
	type Tab = 'import' | 'export';

	function jobFromSnapshot(s: StoredImportJobSnapshot): ImportJob {
		return {
			id: s.id,
			filename: s.filename,
			status: s.status,
			created_at: s.created_at,
			started_at: s.started_at,
			error_message: s.error_message,
			report: s.report as ImportReport | undefined
		};
	}

	const storedImport = readStoredImportJobSnapshot();
	let tab = $state<Tab>('import');
	let step = $state<Step>(restoreStepFromSnapshot(storedImport));
	let file = $state<File | null>(null);
	let preset = $state<'buhgalter' | 'cubux' | 'custom'>('buhgalter');
	let deduplicate = $state(true);
	let dragOver = $state(false);
	let loading = $state(false);
	let report = $state<ImportReport | null>(null);
	let finalReport = $state<ImportReport | null>(null);
	let importJob = $state<ImportJob | null>(storedImport ? jobFromSnapshot(storedImport) : null);
	let importPollingToken = 0;
	let wallets = $state<Wallet[]>([]);
	let banks = $state<Bank[]>([]);
	let categories = $state<Category[]>([]);
	let subcategoriesByCategory = $state<Record<string, Subcategory[]>>({});
	let walletMap = $state<Record<string, WalletMapEntry>>({});
	let categoryMap = $state<Record<string, CategoryMapEntry>>({});
	let subcategoryMap = $state<Record<string, SubcategoryMapEntry>>({});
	let autoSubcategory = $state(true);
	let importAttemptKey = $state('');
	let fileHeaders = $state<string[]>([]);
	let columnMap = $state<Record<string, string>>({});

	let exportFrom = $state('2025-01-01');
	let exportTo = $state(new Date().toISOString().slice(0, 10));
	let exportWalletId = $state('');
	let exportCategoryId = $state('');
	let exportFormat = $state<'buhgalter' | 'cubux'>('buhgalter');

	onMount(() => {
		// Sync (not $effect): import.done must apply before the next WS frame (invalidate).
		const unsubImport = subscribeImportRealtime((ev) => handleImportRealtime(ev));
		void restoreActiveImportJob();
		void loadExportCatalogs();
		return () => {
			unsubImport();
			importPollingToken++;
		};
	});

	async function loadExportCatalogs() {
		try {
			[wallets, banks] = await Promise.all([listWallets(), listBanks()]);
			const [expense, income] = await Promise.all([
				listCategories('expense'),
				listCategories('income')
			]);
			categories = [...expense, ...income].sort((a, b) => a.name.localeCompare(b.name, 'ru'));
		} catch {
			// optional for filters
		}
	}

	function persistImportJob(job: ImportJob) {
		writeStoredImportJob(job);
	}

	function emptyReport(): ImportReport {
		return {
			total_rows: 0,
			processed_rows: 0,
			valid_rows: 0,
			skipped_duplicates: 0,
			errors: [],
			logs: [],
			preview: [],
			wallets_to_create: [],
			wallet_mappings: [],
			category_mappings: [],
			subcategory_mappings: [],
			categories_to_create: []
		};
	}

	function journalRows(r: ImportReport | null | undefined): number {
		if (!r) return 0;
		if ((r.list_rows ?? 0) > 0) return r.list_rows ?? 0;
		return r.valid_rows ?? 0;
	}

	function confirmImportMessage(r: ImportReport | null): string {
		const rows = r?.valid_rows ?? 0;
		const journal = journalRows(r);
		if (journal > rows) {
			return $_('import.confirm.message_journal', { values: { rows, journal } });
		}
		return $_('import.confirm.message', { values: { count: rows } });
	}

	async function restoreActiveImportJob() {
		const jobID = readStoredImportJobSnapshot()?.id;
		if (!jobID) return;
		try {
			const current = await getImportJob(jobID);
			importJob = current;
			persistImportJob(current);
			if (current.status === 'queued' || current.status === 'running') {
				step = 'importing';
				watchImportJob(jobID);
				return;
			}
			if (current.status === 'done') {
				finalReport = normalizeImportReport(current.report ?? emptyReport());
				step = 'done';
				return;
			}
			if (current.status === 'failed') {
				toast.error(current.error_message ?? $_('common.error'));
				step = 'importing';
			}
		} catch (err) {
			if (isRetriableImportJobPollError(err)) {
				step = 'importing';
				watchImportJob(jobID);
				return;
			}
			clearStoredImportJob();
			if (step === 'importing') {
				importJob = null;
				step = 'upload';
			}
		}
	}

	function onFileSelect(f: File | null) {
		if (!f) return;
		const lower = f.name.toLowerCase();
		if (!lower.endsWith('.csv') && !lower.endsWith('.xlsx')) {
			toast.error($_('import.error.format'));
			return;
		}
		file = f;
		fileHeaders = [];
		columnMap = {};
		subcategoryMap = {};
		autoSubcategory = true;
		step = 'settings';
	}

	function onDrop(e: DragEvent) {
		e.preventDefault();
		dragOver = false;
		const f = e.dataTransfer?.files?.[0];
		if (f) onFileSelect(f);
	}

	function importOpts() {
		return {
			file: file!,
			preset,
			deduplicate,
			column_map: preset === 'custom' ? columnMap : undefined,
			wallet_map: walletMap,
			category_map: categoryMap,
			subcategory_map: subcategoryMap,
			auto_subcategory: autoSubcategory
		};
	}

	async function goFromSettings() {
		if (!file) return;
		if (preset === 'custom') {
			loading = true;
			try {
				const res = await peekImportHeaders(file);
				fileHeaders = res.headers;
				columnMap = guessColumnMap(fileHeaders);
				step = 'mapping';
			} catch (err) {
				toast.fromError(err);
			} finally {
				loading = false;
			}
			return;
		}
		await runPreview();
	}

	function goFromMapping() {
		if (!isColumnMapValid(columnMap)) {
			toast.error($_('import.mapping.required'));
			return;
		}
		void runPreview();
	}

	function setColumnField(field: ImportColumnField, header: string) {
		if (!header) {
			const next = { ...columnMap };
			delete next[field];
			columnMap = next;
			return;
		}
		columnMap = { ...columnMap, [field]: header };
	}

	function normalizeImportReport(r: ImportReport): ImportReport {
		return {
			...r,
			processed_rows: r.processed_rows ?? 0,
			errors: r.errors ?? [],
			logs: r.logs ?? [],
			preview: r.preview ?? [],
			wallets_to_create: r.wallets_to_create ?? [],
			wallet_mappings: r.wallet_mappings ?? [],
			category_mappings: r.category_mappings ?? [],
			subcategory_mappings: r.subcategory_mappings ?? [],
			categories_to_create: r.categories_to_create ?? []
		};
	}

	function wizardStepAfterPreview(raw: ImportReport): Step {
		if (raw.wallet_mappings.length > 0) return 'wallets';
		if (raw.category_mappings.length > 0) return 'categories';
		if (!autoSubcategory && raw.subcategory_mappings.length > 0) return 'subcategories';
		return 'preview';
	}

	function newImportAttemptKey() {
		importAttemptKey = randomId();
	}

	async function runPreview() {
		if (!file) return;
		loading = true;
		try {
			const raw = normalizeImportReport(await previewImport(importOpts()));
			initWalletMapFromReport(raw.wallet_mappings);
			initCategoryMapFromReport(raw.category_mappings);
			initSubcategoryMapFromReport(raw.subcategory_mappings);
			loading = false;
			await tick();
			report = raw;
			step = wizardStepAfterPreview(raw);
			if (step === 'preview') {
				newImportAttemptKey();
			}
		} catch (err) {
			toast.fromError(err);
			loading = false;
		}
	}

	function initCategoryMapFromReport(mappings: CategoryMappingSuggestion[]) {
		const next: Record<string, CategoryMapEntry> = {};
		for (const m of mappings) {
			next[categoryMapKey(m)] = {
				mode: m.mode,
				category_id: m.category_id
			};
		}
		categoryMap = next;
	}

	function categoryMapKey(m: CategoryMappingSuggestion): string {
		return `${m.file_name}|${m.type}`;
	}

	function categoriesForType(type: 'expense' | 'income'): Category[] {
		return categories.filter((c) => c.type === type);
	}

	function categoryTypeLabel(type: 'expense' | 'income'): string {
		return type === 'income' ? $_('categories.tab.income') : $_('categories.tab.expense');
	}

	function initSubcategoryMapFromReport(mappings: SubcategoryMappingSuggestion[]) {
		const next: Record<string, SubcategoryMapEntry> = {};
		for (const m of mappings) {
			next[subcategoryMapKey(m)] = {
				mode: m.mode,
				subcategory_id: m.subcategory_id
			};
		}
		subcategoryMap = next;
	}

	function subcategoryMapKey(m: SubcategoryMappingSuggestion): string {
		return `${m.file_category}|${m.type}|${m.file_subcategory}`;
	}

	function categoryKeyByName(fileCategory: string, type: 'expense' | 'income'): string {
		return `${fileCategory}|${type}`;
	}

	function categoryMapEntryByName(
		fileCategory: string,
		type: 'expense' | 'income'
	): CategoryMapEntry {
		const key = categoryKeyByName(fileCategory, type);
		const mapped = categoryMap[key];
		if (mapped) return mapped;
		const suggested = report?.category_mappings?.find(
			(m) => m.file_name === fileCategory && m.type === type
		);
		return {
			mode: (suggested?.mode ?? 'create') as 'create' | 'existing',
			category_id: suggested?.category_id ?? ''
		};
	}

	async function ensureSubcategoriesLoaded(categoryId: string) {
		if (!categoryId || subcategoriesByCategory[categoryId]) return;
		try {
			const subs = await listSubcategories(categoryId);
			subcategoriesByCategory = { ...subcategoriesByCategory, [categoryId]: subs };
		} catch {
			// ignore; validation will catch missing selection if needed
		}
	}

	async function preloadSubcategoriesForMappings(mappings: SubcategoryMappingSuggestion[]) {
		const categoryIdSet: Record<string, true> = {};
		for (const m of mappings) {
			const categoryEntry = categoryMapEntryByName(m.file_category, m.type);
			if (categoryEntry.mode === 'existing' && categoryEntry.category_id) {
				categoryIdSet[categoryEntry.category_id] = true;
			}
		}
		await Promise.all(Object.keys(categoryIdSet).map((id) => ensureSubcategoriesLoaded(id)));
	}

	function initWalletMapFromReport(mappings: WalletMappingSuggestion[]) {
		const next: Record<string, WalletMapEntry> = {};
		for (const m of mappings) {
			next[m.file_name] = {
				mode: m.mode,
				wallet_id: m.wallet_id,
				wallet_type: m.wallet_type ?? 'cash',
				bank_id: m.bank_id,
				credit_limit: m.credit_limit,
				initial_balance: m.initial_balance
			};
		}
		walletMap = next;
	}

	function setWalletMapMode(fileName: string, mode: 'create' | 'existing') {
		const prev = walletMap[fileName];
		const suggestion = report?.wallet_mappings?.find((m) => m.file_name === fileName);
		if (mode === 'create') {
			walletMap = {
				...walletMap,
				[fileName]: {
					mode: 'create',
					wallet_type: prev?.wallet_type ?? suggestion?.wallet_type ?? 'cash',
					bank_id: prev?.bank_id ?? suggestion?.bank_id,
					credit_limit: prev?.credit_limit ?? suggestion?.credit_limit,
					initial_balance: prev?.initial_balance ?? suggestion?.initial_balance
				}
			};
			return;
		}
		const fallbackId = prev?.wallet_id ?? suggestion?.wallet_id ?? wallets[0]?.id ?? '';
		walletMap = { ...walletMap, [fileName]: { mode: 'existing', wallet_id: fallbackId } };
	}

	function setWalletMapExisting(fileName: string, walletId: string) {
		walletMap = { ...walletMap, [fileName]: { mode: 'existing', wallet_id: walletId } };
	}

	function setWalletMapType(fileName: string, walletType: WalletType) {
		const prev = walletMap[fileName];
		const suggestion = report?.wallet_mappings?.find((m) => m.file_name === fileName);
		const bankDefault =
			walletType === 'bank' || walletType === 'credit_card' || walletType === 'deposit'
				? (prev?.bank_id ?? suggestion?.bank_id ?? banks[0]?.id ?? '')
				: undefined;
		walletMap = {
			...walletMap,
			[fileName]: {
				mode: 'create',
				wallet_type: walletType,
				bank_id: bankDefault,
				credit_limit: walletType === 'credit_card' ? prev?.credit_limit : undefined,
				initial_balance: prev?.initial_balance ?? suggestion?.initial_balance
			}
		};
	}

	function setWalletMapBank(fileName: string, bankId: string) {
		const prev = walletMap[fileName];
		walletMap = {
			...walletMap,
			[fileName]: {
				mode: 'create',
				wallet_type: prev?.wallet_type ?? 'bank',
				bank_id: bankId,
				credit_limit: prev?.credit_limit,
				initial_balance: prev?.initial_balance
			}
		};
	}

	function setWalletMapCreditLimit(fileName: string, creditLimit: string) {
		const prev = walletMap[fileName];
		walletMap = {
			...walletMap,
			[fileName]: {
				mode: 'create',
				wallet_type: 'credit_card',
				bank_id: prev?.bank_id ?? banks[0]?.id ?? '',
				credit_limit: creditLimit,
				initial_balance: prev?.initial_balance
			}
		};
	}

	function mapEntry(m: WalletMappingSuggestion): WalletMapEntry {
		const entry = walletMap[m.file_name];
		return {
			mode: (entry?.mode ?? m.mode) as 'create' | 'existing',
			wallet_id: entry?.wallet_id ?? m.wallet_id ?? '',
			wallet_type: entry?.wallet_type ?? m.wallet_type ?? 'cash',
			bank_id: entry?.bank_id ?? m.bank_id ?? '',
			credit_limit: entry?.credit_limit ?? m.credit_limit ?? '',
			initial_balance: entry?.initial_balance ?? m.initial_balance ?? '',
			opened_on: entry?.opened_on ?? '',
			target_amount: entry?.target_amount ?? '',
			target_date: entry?.target_date ?? '',
			interest_rate: entry?.interest_rate,
			interest_period: entry?.interest_period ?? 'month',
			interest_anchor: entry?.interest_anchor ?? 'opened_on',
			interest_time_local: entry?.interest_time_local ?? '08:00',
			alert_at_percent: entry?.alert_at_percent
		};
	}

	function syncWalletMapFromUI() {
		const next: Record<string, WalletMapEntry> = {};
		for (const m of report?.wallet_mappings ?? []) {
			const entry = mapEntry(m);
			next[m.file_name] =
				entry.mode === 'create'
					? {
							mode: 'create',
							wallet_type: entry.wallet_type ?? 'cash',
							bank_id:
								entry.wallet_type === 'bank' ||
								entry.wallet_type === 'credit_card' ||
								entry.wallet_type === 'deposit'
									? entry.bank_id
									: undefined,
							credit_limit: entry.wallet_type === 'credit_card' ? entry.credit_limit : undefined,
							initial_balance: entry.initial_balance,
							opened_on: entry.wallet_type === 'deposit' ? entry.opened_on : undefined,
							target_amount: entry.wallet_type === 'deposit' ? entry.target_amount : undefined,
							target_date: entry.wallet_type === 'deposit' ? entry.target_date : undefined,
							interest_rate: entry.wallet_type === 'deposit' ? entry.interest_rate : undefined,
							interest_period: entry.wallet_type === 'deposit' ? entry.interest_period : undefined,
							interest_anchor: entry.wallet_type === 'deposit' ? entry.interest_anchor : undefined,
							interest_time_local:
								entry.wallet_type === 'deposit' ? entry.interest_time_local : undefined,
							alert_at_percent: entry.wallet_type === 'deposit' ? entry.alert_at_percent : undefined
						}
					: { mode: 'existing', wallet_id: entry.wallet_id };
		}
		walletMap = next;
	}

	function validateWalletMap(): boolean {
		for (const m of report?.wallet_mappings ?? []) {
			const entry = mapEntry(m);
			if (entry.mode === 'existing' && !entry.wallet_id) {
				toast.error($_('import.wallets.pick_existing', { values: { name: m.file_name } }));
				return false;
			}
			if (
				entry.mode === 'create' &&
				(entry.wallet_type === 'bank' || entry.wallet_type === 'credit_card') &&
				!entry.bank_id
			) {
				toast.error($_('import.wallets.pick_bank', { values: { name: m.file_name } }));
				return false;
			}
			if (entry.mode === 'create' && entry.wallet_type === 'credit_card' && !entry.credit_limit) {
				toast.error($_('import.wallets.pick_credit_limit', { values: { name: m.file_name } }));
				return false;
			}
		}
		return true;
	}

	function goFromWallets() {
		syncWalletMapFromUI();
		if (!validateWalletMap()) return;
		step = (report?.category_mappings?.length ?? 0) > 0 ? 'categories' : 'preview';
		if (step === 'preview') {
			newImportAttemptKey();
		}
	}

	function setCategoryMapMode(
		key: string,
		m: CategoryMappingSuggestion,
		mode: 'create' | 'existing'
	) {
		const prev = categoryMap[key];
		if (mode === 'create') {
			categoryMap = { ...categoryMap, [key]: { mode: 'create' } };
			return;
		}
		const fallbackId = prev?.category_id ?? m.category_id ?? categoriesForType(m.type)[0]?.id ?? '';
		categoryMap = { ...categoryMap, [key]: { mode: 'existing', category_id: fallbackId } };
	}

	function setCategoryMapExisting(key: string, categoryId: string) {
		categoryMap = { ...categoryMap, [key]: { mode: 'existing', category_id: categoryId } };
	}

	function categoryMapEntry(m: CategoryMappingSuggestion): CategoryMapEntry {
		const entry = categoryMap[categoryMapKey(m)];
		return {
			mode: (entry?.mode ?? m.mode) as 'create' | 'existing',
			category_id: entry?.category_id ?? m.category_id ?? ''
		};
	}

	function syncCategoryMapFromUI() {
		const next: Record<string, CategoryMapEntry> = {};
		for (const m of report?.category_mappings ?? []) {
			const entry = categoryMapEntry(m);
			const key = categoryMapKey(m);
			next[key] =
				entry.mode === 'create'
					? { mode: 'create' }
					: { mode: 'existing', category_id: entry.category_id };
		}
		categoryMap = next;
	}

	function validateCategoryMap(): boolean {
		for (const m of report?.category_mappings ?? []) {
			const entry = categoryMapEntry(m);
			if (entry.mode === 'existing' && !entry.category_id) {
				toast.error($_('import.categories.pick_existing', { values: { name: m.file_name } }));
				return false;
			}
		}
		return true;
	}

	function subcategoryMapEntry(m: SubcategoryMappingSuggestion): SubcategoryMapEntry {
		const entry = subcategoryMap[subcategoryMapKey(m)];
		return {
			mode: (entry?.mode ?? m.mode) as 'create' | 'existing',
			subcategory_id: entry?.subcategory_id ?? m.subcategory_id ?? ''
		};
	}

	function subcategoryOptionsFor(m: SubcategoryMappingSuggestion): Subcategory[] {
		const catEntry = categoryMapEntryByName(m.file_category, m.type);
		if (catEntry.mode !== 'existing' || !catEntry.category_id) return [];
		return subcategoriesByCategory[catEntry.category_id] ?? [];
	}

	function setSubcategoryMapMode(
		key: string,
		m: SubcategoryMappingSuggestion,
		mode: 'create' | 'existing'
	) {
		if (mode === 'create') {
			subcategoryMap = { ...subcategoryMap, [key]: { mode: 'create' } };
			return;
		}
		const options = subcategoryOptionsFor(m);
		const fallbackId =
			subcategoryMap[key]?.subcategory_id ?? m.subcategory_id ?? options[0]?.id ?? '';
		subcategoryMap = { ...subcategoryMap, [key]: { mode: 'existing', subcategory_id: fallbackId } };
	}

	function setSubcategoryMapExisting(key: string, subcategoryId: string) {
		subcategoryMap = {
			...subcategoryMap,
			[key]: { mode: 'existing', subcategory_id: subcategoryId }
		};
	}

	function syncSubcategoryMapFromUI() {
		const next: Record<string, SubcategoryMapEntry> = {};
		for (const m of report?.subcategory_mappings ?? []) {
			const key = subcategoryMapKey(m);
			const entry = subcategoryMapEntry(m);
			next[key] =
				entry.mode === 'create'
					? { mode: 'create' }
					: { mode: 'existing', subcategory_id: entry.subcategory_id };
		}
		subcategoryMap = next;
	}

	function validateSubcategoryMap(): boolean {
		for (const m of report?.subcategory_mappings ?? []) {
			const catEntry = categoryMapEntryByName(m.file_category, m.type);
			if (catEntry.mode !== 'existing') continue;
			const entry = subcategoryMapEntry(m);
			if (entry.mode === 'existing' && !entry.subcategory_id) {
				toast.error(
					$_('import.subcategories.pick_existing', { values: { name: m.file_subcategory } })
				);
				return false;
			}
		}
		return true;
	}

	async function goFromCategories() {
		syncCategoryMapFromUI();
		if (!validateCategoryMap()) return;
		if (autoSubcategory) {
			newImportAttemptKey();
			step = 'preview';
			return;
		}
		if (!file) return;
		loading = true;
		try {
			const raw = normalizeImportReport(await previewImport(importOpts()));
			report = raw;
			initSubcategoryMapFromReport(raw.subcategory_mappings);
			await preloadSubcategoriesForMappings(raw.subcategory_mappings);
			newImportAttemptKey();
			step = raw.subcategory_mappings.length > 0 ? 'subcategories' : 'preview';
		} catch (err) {
			toast.fromError(err);
		} finally {
			loading = false;
		}
	}

	function goFromSubcategories() {
		syncSubcategoryMapFromUI();
		if (!validateSubcategoryMap()) return;
		newImportAttemptKey();
		step = 'preview';
	}

	function sleep(ms: number) {
		return new Promise<void>((resolve) => setTimeout(resolve, ms));
	}

	function watchedImportJobID(): string | null {
		return importJob?.id ?? readStoredImportJobSnapshot()?.id ?? null;
	}

	function finishImportDone(report: ImportReport | undefined | null) {
		if (step === 'done' && finalReport) return;
		finalReport = normalizeImportReport(report ?? emptyReport());
		// Mark before invalidateAfterImport / before the next WS invalidate frame.
		markLocalMutation();
		importPollingToken++;
		invalidateAfterImport();
		step = 'done';
		toast($_('import.done.title'));
	}

	function handleImportRealtime(ev: {
		type: string;
		job_id: string;
		status: ImportJob['status'];
		report?: ImportReport;
		error_message?: string;
	}) {
		if (ev.job_id !== watchedImportJobID()) return;

		if (ev.type === 'import.progress') {
			if (!shouldApplyImportProgress({ step, jobStatus: importJob?.status })) return;
			const base =
				importJob ??
				(readStoredImportJobSnapshot() ? jobFromSnapshot(readStoredImportJobSnapshot()!) : null);
			if (!base) return;
			importJob = {
				...base,
				status: 'running',
				report: ev.report ?? base.report
			};
			persistImportJob(importJob);
			if (step !== 'importing') step = 'importing';
			return;
		}

		if (ev.type === 'import.done') {
			const base =
				importJob ??
				(readStoredImportJobSnapshot() ? jobFromSnapshot(readStoredImportJobSnapshot()!) : null);
			if (!base) return;
			importJob = {
				...base,
				status: 'done',
				report: ev.report ?? base.report
			};
			persistImportJob(importJob);
			finishImportDone(ev.report ?? base.report);
			clearImportRealtimeEvent(ev.job_id);
			return;
		}

		if (ev.type === 'import.failed') {
			const base =
				importJob ??
				(readStoredImportJobSnapshot() ? jobFromSnapshot(readStoredImportJobSnapshot()!) : null);
			if (base) {
				importJob = {
					...base,
					status: 'failed',
					error_message: ev.error_message ?? base.error_message
				};
				persistImportJob(importJob);
			}
			markLocalMutation();
			importPollingToken++;
			invalidateAfterImport();
			toast.error(ev.error_message ?? $_('common.error'));
			step = file ? 'preview' : 'importing';
			clearImportRealtimeEvent(ev.job_id);
		}
	}

	async function pollImportJob(jobId: string) {
		const token = ++importPollingToken;
		while (token === importPollingToken) {
			try {
				const current = await getImportJob(jobId);
				importJob = current;
				persistImportJob(current);
				if (current.status === 'done') {
					finishImportDone(current.report);
					clearImportRealtimeEvent(jobId);
					return;
				}
				if (current.status === 'failed') {
					if (step === 'preview' || step === 'upload' || step === 'done') return;
					markLocalMutation();
					importPollingToken++;
					invalidateAfterImport();
					toast.error(current.error_message ?? $_('common.error'));
					step = file ? 'preview' : 'importing';
					clearImportRealtimeEvent(jobId);
					return;
				}
			} catch (err) {
				if (!isRetriableImportJobPollError(err)) {
					clearStoredImportJob();
					toast.fromError(err);
					step = file ? 'preview' : 'upload';
					return;
				}
			}
			// Socket accelerates completion; poll remains fallback (1.2s).
			await sleep(1200);
		}
	}

	function invalidateAfterImport() {
		invalidateApiCache();
		clearRefCache({ preserveAuthMe: true });
	}

	function watchImportJob(jobId: string) {
		const pending = peekImportRealtimeEvent(jobId);
		if (pending) {
			handleImportRealtime(pending);
		}
		if (step === 'done' && finalReport) return;
		if (importJob?.status === 'failed') return;
		void pollImportJob(jobId);
	}

	async function runImport() {
		if (!file) return;
		const ok = await confirm({
			title: $_('import.confirm.title'),
			message: confirmImportMessage(report),
			confirmLabel: $_('import.confirm.apply')
		});
		if (!ok) return;

		loading = true;
		try {
			if (!importAttemptKey) {
				newImportAttemptKey();
			}
			importJob = await createImportJob({
				...importOpts(),
				idempotencyKey: importAttemptKey
			});
			persistImportJob(importJob);
			step = 'importing';
			loading = false;
			watchImportJob(importJob.id);
		} catch (err) {
			toast.fromError(err);
			loading = false;
		}
	}

	function reset() {
		file = null;
		step = 'upload';
		report = null;
		finalReport = null;
		importJob = null;
		importPollingToken++;
		clearStoredImportJob();
		fileHeaders = [];
		columnMap = {};
		walletMap = {};
		categoryMap = {};
		subcategoryMap = {};
		subcategoriesByCategory = {};
		autoSubcategory = true;
		importAttemptKey = '';
	}

	function walletOptionLabel(acc: Wallet): string {
		return `${acc.name} (${walletTypeLabel(acc.type, $_)})`;
	}

	function progressPercent(total: number, processed: number): number {
		if (total <= 0) return 0;
		const percent = Math.floor((Math.min(processed, total) / total) * 100);
		if (processed > 0) return Math.max(1, percent);
		return percent;
	}

	function etaSeconds(
		total: number,
		processed: number,
		startedAt: string | undefined
	): number | null {
		if (!startedAt || total <= 0 || processed <= 0 || processed >= total) return null;
		const started = Date.parse(startedAt);
		if (!Number.isFinite(started)) return null;
		const elapsedSec = Math.max(1, Math.floor((Date.now() - started) / 1000));
		const rate = processed / elapsedSec;
		if (!Number.isFinite(rate) || rate <= 0) return null;
		return Math.max(1, Math.ceil((total - processed) / rate));
	}

	function formatEta(seconds: number): string {
		if (seconds < 60) return `${seconds}s`;
		const mins = Math.floor(seconds / 60);
		const secs = seconds % 60;
		if (mins < 60) return secs > 0 ? `${mins}m ${secs}s` : `${mins}m`;
		const hours = Math.floor(mins / 60);
		const remMins = mins % 60;
		return remMins > 0 ? `${hours}h ${remMins}m` : `${hours}h`;
	}

	const exportWalletOptions = $derived.by(() => {
		void $locale;
		return [
			{ value: '', label: tr('import.export.all_wallets') },
			...walletSelectOptions(wallets, walletOptionLabel)
		];
	});
	const exportCategoryOptions = $derived.by(() => {
		void $locale;
		return [
			{ value: '', label: tr('import.export.all_categories') },
			...categorySelectOptions(
				categories,
				(cat) =>
					`${cat.name} (${cat.type === 'income' ? tr('categories.tab.income') : tr('categories.tab.expense')})`
			)
		];
	});
	const headerOptions = $derived.by(() => {
		void $locale;
		return [
			{ value: '', label: tr('import.mapping.none') },
			...fileHeaders.map((header) => ({ value: header, label: header }))
		];
	});
	const walletModeOptions = $derived.by(() => {
		void $locale;
		return [
			{ value: 'create', label: tr('import.wallets.create') },
			{ value: 'existing', label: tr('import.wallets.map_existing') }
		];
	});
	const bankSelectItems = $derived.by(() => {
		void $locale;
		return [
			{ value: '', label: tr('import.wallets.pick_bank_short') },
			...bankSelectOptions(banks)
		];
	});
	const categoryModeOptions = $derived.by(() => {
		void $locale;
		return [
			{ value: 'create', label: tr('import.wallets.create') },
			{ value: 'existing', label: tr('import.wallets.map_existing') }
		];
	});
	const subcategoryModeOptions = $derived.by(() => {
		void $locale;
		return [
			{ value: 'create', label: tr('import.wallets.create') },
			{ value: 'existing', label: tr('import.wallets.map_existing') }
		];
	});
</script>

<div class="space-y-4">
	<PageTabs
		active={tab}
		tabs={[
			{ id: 'import', label: $_('import.tab.import') },
			{ id: 'export', label: $_('import.tab.export') }
		]}
		onchange={(next) => (tab = next as Tab)}
	/>

	{#if tab === 'export'}
		<div class="card space-y-4">
			<h2 class="font-semibold">{$_('import.export.title')}</h2>
			<div class="space-y-2">
				<p class="text-sm font-medium">{$_('import.export.format')}</p>
				<label class="flex items-center gap-2">
					<input type="radio" bind:group={exportFormat} value="buhgalter" />
					<span>{$_('import.export.format_buhgalter')}</span>
				</label>
				<label class="flex items-center gap-2">
					<input type="radio" bind:group={exportFormat} value="cubux" />
					<span>{$_('import.export.format_cubux')}</span>
				</label>
			</div>
			{#if exportFormat === 'buhgalter'}
				<p class="text-sm" style:color="var(--text-muted)">{$_('import.export.buhgalter_full')}</p>
			{:else}
				<div class="grid gap-4 sm:grid-cols-2">
					<DateTimePicker
						label={$_('import.export.from')}
						bind:value={exportFrom}
						{...dateOnlyPicker}
					/>
					<DateTimePicker
						label={$_('import.export.to')}
						bind:value={exportTo}
						{...dateOnlyPicker}
					/>
				</div>
				<Select
					label={$_('import.export.wallet')}
					bind:value={exportWalletId}
					options={exportWalletOptions}
				/>
				<Select
					label={$_('import.export.category')}
					bind:value={exportCategoryId}
					options={exportCategoryOptions}
				/>
			{/if}
			<button
				type="button"
				class="btn-primary inline-flex"
				onclick={() => {
					window.location.href = exportCSVUrl({
						from: exportFrom.split('T')[0],
						to: exportTo.split('T')[0],
						wallet_id: exportWalletId || undefined,
						category_id: exportCategoryId || undefined,
						format: exportFormat
					});
				}}
			>
				{$_('import.export.download')}
			</button>
		</div>
	{:else}
		{#if step === 'upload'}
			<div
				class="card flex min-h-48 flex-col items-center justify-center gap-3 border-2 border-dashed p-8 text-center transition-colors"
				class:border-primary={dragOver}
				style:border-color={dragOver ? 'var(--primary)' : 'var(--border)'}
				role="button"
				tabindex="0"
				ondragover={(e) => {
					e.preventDefault();
					dragOver = true;
				}}
				ondragleave={() => (dragOver = false)}
				ondrop={onDrop}
			>
				<p style:color="var(--text-muted)">{$_('import.upload.hint')}</p>
				<label class="btn-primary cursor-pointer">
					{$_('import.upload.choose')}
					<input
						type="file"
						class="sr-only"
						accept=".csv,.xlsx"
						onchange={(e) => onFileSelect((e.currentTarget as HTMLInputElement).files?.[0] ?? null)}
					/>
				</label>
			</div>
		{:else if step === 'settings'}
			<div class="card space-y-4">
				<p class="text-sm" style:color="var(--text-muted)">{file?.name}</p>
				<label class="flex items-center gap-2">
					<input type="radio" bind:group={preset} value="buhgalter" />
					<span>{$_('import.settings.preset_buhgalter')}</span>
				</label>
				<label class="flex items-center gap-2">
					<input type="radio" bind:group={preset} value="cubux" />
					<span>{$_('import.settings.preset_cubux')}</span>
				</label>
				<label class="flex items-center gap-2">
					<input type="radio" bind:group={preset} value="custom" />
					<span>{$_('import.settings.preset_custom')}</span>
				</label>
				<div class="flex items-center justify-between gap-4">
					<span class="text-sm">{$_('import.settings.deduplicate')}</span>
					<ToggleSwitch
						checked={deduplicate}
						label={$_('import.settings.deduplicate')}
						onchange={() => (deduplicate = !deduplicate)}
					/>
				</div>
				<div class="flex gap-2">
					<button type="button" class="btn-ghost" onclick={reset}>{$_('common.cancel')}</button>
					<button
						type="button"
						class="btn-primary"
						disabled={loading}
						onclick={() => void goFromSettings()}
					>
						{loading ? $_('common.loading') : $_('import.settings.next')}
					</button>
				</div>
			</div>
		{:else if step === 'mapping'}
			<div class="card space-y-4">
				<h2 class="font-semibold">{$_('import.mapping.title')}</h2>
				<p class="text-sm" style:color="var(--text-muted)">{$_('import.mapping.hint')}</p>
				<div class="hidden overflow-x-auto md:block">
					<table class="data-table w-full text-sm">
						<thead>
							<tr class="border-b" style:border-color="var(--border)">
								<th class="py-2 text-left">{$_('import.mapping.field')}</th>
								<th class="py-2 text-left">{$_('import.mapping.column')}</th>
							</tr>
						</thead>
						<tbody>
							{#each IMPORT_COLUMN_FIELDS as field (field.id)}
								<tr class="border-b" style:border-color="var(--border)">
									<td class="py-2">
										{$_(`import.mapping.fields.${field.id}`)}
										{#if field.required}
											<span style:color="var(--danger)">*</span>
										{/if}
									</td>
									<td class="py-2">
										<Select
											controlled
											value={columnMap[field.id] ?? ''}
											onchange={(next) => setColumnField(field.id, next)}
											options={headerOptions}
											usePortal
										/>
									</td>
								</tr>
							{/each}
						</tbody>
					</table>
				</div>
				<div class="list-divided md:hidden">
					{#each IMPORT_COLUMN_FIELDS as field (field.id)}
						<article class="py-3">
							<p class="text-sm font-medium">
								{$_(`import.mapping.fields.${field.id}`)}
								{#if field.required}
									<span style:color="var(--danger)">*</span>
								{/if}
							</p>
							<div class="mt-2">
								<Select
									controlled
									value={columnMap[field.id] ?? ''}
									onchange={(next) => setColumnField(field.id, next)}
									options={headerOptions}
									usePortal
								/>
							</div>
						</article>
					{/each}
				</div>
				<div class="flex gap-2">
					<button type="button" class="btn-ghost" onclick={() => (step = 'settings')}>
						{$_('import.mapping.back')}
					</button>
					<button type="button" class="btn-primary" disabled={loading} onclick={goFromMapping}>
						{loading ? $_('common.loading') : $_('import.settings.next')}
					</button>
				</div>
			</div>
		{:else if step === 'wallets' && report}
			<div class="card space-y-4">
				<h2 class="font-semibold">{$_('import.wallets.title')}</h2>
				<p class="text-sm" style:color="var(--text-muted)">{$_('import.wallets.hint')}</p>
				<p class="text-xs" style:color="var(--text-muted)">
					{$_('import.wallets.unique_note', {
						values: { count: report.wallet_mappings?.length ?? 0 }
					})}
				</p>
				<div
					class="hidden gap-x-4 px-1 text-xs font-medium tracking-wide sm:grid sm:grid-cols-[minmax(5rem,0.75fr)_minmax(9rem,1fr)_minmax(12rem,2fr)]"
					style:color="var(--text-muted)"
				>
					<span>{$_('import.wallets.file_name')}</span>
					<span>{$_('import.wallets.action')}</span>
					<span>{$_('import.wallets.wallet')}</span>
				</div>
				<div class="divide-y rounded-xl border" style:border-color="var(--border)">
					{#each report.wallet_mappings ?? [] as m (m.file_name)}
						{@const entry = mapEntry(m)}
						<div
							class="grid grid-cols-1 gap-3 p-3 sm:grid-cols-[minmax(5rem,0.75fr)_minmax(9rem,1fr)_minmax(12rem,2fr)] sm:items-center sm:gap-x-4 sm:py-3"
						>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.wallets.file_name')}
								</span>
								<span class="block truncate text-sm font-medium">{m.file_name}</span>
							</div>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.wallets.action')}
								</span>
								<Select
									controlled
									value={entry.mode}
									onchange={(next) => setWalletMapMode(m.file_name, next as 'create' | 'existing')}
									options={walletModeOptions}
									usePortal
								/>
							</div>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.wallets.wallet')}
								</span>
								{#if entry.mode === 'existing'}
									<Select
										controlled
										value={entry.wallet_id}
										onchange={(next) => setWalletMapExisting(m.file_name, next)}
										options={[
											{ value: '', label: '—' },
											...walletSelectOptions(wallets, walletOptionLabel)
										]}
										usePortal
									/>
								{:else}
									<div class="flex flex-col gap-2 sm:flex-row sm:items-center">
										<div
											class="flex shrink-0 rounded-xl border p-0.5"
											style:border-color="var(--border)"
										>
											<button
												type="button"
												class={(entry.wallet_type ?? 'cash') === 'cash'
													? 'tab tab-active !px-3 !py-1.5 text-xs'
													: 'tab !px-3 !py-1.5 text-xs'}
												onclick={() => setWalletMapType(m.file_name, 'cash')}
											>
												{$_('wallets.type.cash')}
											</button>
											<button
												type="button"
												class={(entry.wallet_type ?? 'cash') === 'bank'
													? 'tab tab-active !px-3 !py-1.5 text-xs'
													: 'tab !px-3 !py-1.5 text-xs'}
												onclick={() => setWalletMapType(m.file_name, 'bank')}
											>
												{$_('wallets.type.bank')}
											</button>
											<button
												type="button"
												class={(entry.wallet_type ?? 'cash') === 'credit_card'
													? 'tab tab-active !px-3 !py-1.5 text-xs'
													: 'tab !px-3 !py-1.5 text-xs'}
												onclick={() => setWalletMapType(m.file_name, 'credit_card')}
											>
												{$_('wallets.type.credit_card')}
											</button>
											{#if isFeatureEnabled('savings_goals', $featureFlags)}
												<button
													type="button"
													class={(entry.wallet_type ?? 'cash') === 'deposit'
														? 'tab tab-active !px-3 !py-1.5 text-xs'
														: 'tab !px-3 !py-1.5 text-xs'}
													onclick={() => setWalletMapType(m.file_name, 'deposit')}
												>
													{$_('wallets.type.deposit')}
												</button>
											{/if}
										</div>
										{#if (entry.wallet_type ?? 'cash') === 'bank' || (entry.wallet_type ?? 'cash') === 'credit_card' || (entry.wallet_type ?? 'cash') === 'deposit'}
											<Select
												controlled
												value={entry.bank_id}
												onchange={(next) => setWalletMapBank(m.file_name, next)}
												options={bankSelectItems}
												usePortal
											/>
										{/if}
										{#if (entry.wallet_type ?? 'cash') === 'credit_card'}
											<input
												class="input w-full tabular-nums"
												value={entry.credit_limit ?? ''}
												placeholder={$_('wallets.field.creditLimit')}
												oninput={(e) =>
													setWalletMapCreditLimit(
														m.file_name,
														(e.currentTarget as HTMLInputElement).value
													)}
											/>
										{/if}
										{#if (entry.wallet_type ?? 'cash') === 'deposit'}
											<DateTimePicker
												label={$_('wallets.deposit.openedOn')}
												bind:value={
													() => entry.opened_on ?? '',
													(next) =>
														(walletMap = {
															...walletMap,
															[m.file_name]: {
																...mapEntry(m),
																opened_on: next.slice(0, 10)
															}
														})
												}
												{...dateOnlyPicker}
											/>
											<MoneyInput
												bind:value={
													() => entry.target_amount ?? '',
													(next) =>
														(walletMap = {
															...walletMap,
															[m.file_name]: {
																...mapEntry(m),
																target_amount: next
															}
														})
												}
											/>
											<input
												class="input w-full"
												value={entry.interest_rate ?? ''}
												placeholder={$_('wallets.deposit.rate')}
												oninput={(e) =>
													(walletMap = {
														...walletMap,
														[m.file_name]: {
															...mapEntry(m),
															interest_rate:
																Number((e.currentTarget as HTMLInputElement).value) || undefined
														}
													})}
											/>
										{/if}
									</div>
								{/if}
							</div>
						</div>
					{/each}
				</div>
				<button type="button" class="btn-primary" onclick={goFromWallets}>
					{$_('import.settings.next')}
				</button>
			</div>
		{:else if step === 'categories' && report}
			<div class="card space-y-4">
				<h2 class="font-semibold">{$_('import.categories.title')}</h2>
				<p class="text-sm" style:color="var(--text-muted)">{$_('import.categories.hint')}</p>
				<p class="text-xs" style:color="var(--text-muted)">
					{$_('import.categories.unique_note', {
						values: { count: report.category_mappings?.length ?? 0 }
					})}
				</p>
				<div
					class="hidden gap-x-4 px-1 text-xs font-medium tracking-wide sm:grid sm:grid-cols-[minmax(6rem,0.9fr)_minmax(9rem,1fr)_minmax(12rem,2fr)]"
					style:color="var(--text-muted)"
				>
					<span>{$_('import.categories.file_name')}</span>
					<span>{$_('import.categories.action')}</span>
					<span>{$_('import.categories.category')}</span>
				</div>
				<div
					class="max-h-[28rem] divide-y overflow-y-auto rounded-xl border"
					style:border-color="var(--border)"
				>
					{#each report.category_mappings ?? [] as m (categoryMapKey(m))}
						{@const key = categoryMapKey(m)}
						{@const entry = categoryMapEntry(m)}
						<div
							class="grid grid-cols-1 gap-3 p-3 sm:grid-cols-[minmax(6rem,0.9fr)_minmax(9rem,1fr)_minmax(12rem,2fr)] sm:items-center sm:gap-x-4 sm:py-3"
						>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.categories.file_name')}
								</span>
								<div class="flex min-w-0 flex-wrap items-center gap-2">
									<span class="truncate text-sm font-medium">{m.file_name}</span>
									<span class="badge shrink-0">{categoryTypeLabel(m.type)}</span>
								</div>
							</div>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.categories.action')}
								</span>
								<Select
									controlled
									value={entry.mode}
									onchange={(next) => setCategoryMapMode(key, m, next as 'create' | 'existing')}
									options={categoryModeOptions}
									usePortal
								/>
							</div>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.categories.category')}
								</span>
								{#if entry.mode === 'existing'}
									<Select
										controlled
										value={entry.category_id}
										onchange={(next) => setCategoryMapExisting(key, next)}
										options={[
											{ value: '', label: '—' },
											...categorySelectOptions(categoriesForType(m.type))
										]}
										usePortal
									/>
								{:else}
									<span class="text-sm" style:color="var(--text-muted)">
										{$_('import.categories.new_category', {
											values: { name: m.file_name, type: categoryTypeLabel(m.type) }
										})}
									</span>
								{/if}
							</div>
						</div>
					{/each}
				</div>
				<div
					class="flex items-center justify-between gap-4 text-sm"
					style:color="var(--text-muted)"
				>
					<span>{$_('import.subcategories.auto_toggle')}</span>
					<ToggleSwitch
						checked={autoSubcategory}
						label={$_('import.subcategories.auto_toggle')}
						onchange={() => (autoSubcategory = !autoSubcategory)}
					/>
				</div>
				<div class="flex gap-2">
					<button
						type="button"
						class="btn-ghost"
						onclick={() =>
							(step = (report?.wallet_mappings?.length ?? 0) > 0 ? 'wallets' : 'settings')}
					>
						{$_('import.mapping.back')}
					</button>
					<button type="button" class="btn-primary" onclick={goFromCategories}>
						{$_('import.settings.next')}
					</button>
				</div>
			</div>
		{:else if step === 'subcategories' && report}
			<div class="card space-y-4">
				<h2 class="font-semibold">{$_('import.subcategories.title')}</h2>
				<p class="text-sm" style:color="var(--text-muted)">{$_('import.subcategories.hint')}</p>
				<p class="text-xs" style:color="var(--text-muted)">
					{$_('import.subcategories.unique_note', {
						values: { count: report.subcategory_mappings?.length ?? 0 }
					})}
				</p>
				<div
					class="hidden gap-x-4 px-1 text-xs font-medium tracking-wide sm:grid sm:grid-cols-[minmax(7rem,1fr)_minmax(9rem,1fr)_minmax(12rem,2fr)]"
					style:color="var(--text-muted)"
				>
					<span>{$_('import.subcategories.file_name')}</span>
					<span>{$_('import.subcategories.action')}</span>
					<span>{$_('import.subcategories.subcategory')}</span>
				</div>
				<div
					class="max-h-[28rem] divide-y overflow-y-auto rounded-xl border"
					style:border-color="var(--border)"
				>
					{#each report.subcategory_mappings ?? [] as m (subcategoryMapKey(m))}
						{@const key = subcategoryMapKey(m)}
						{@const entry = subcategoryMapEntry(m)}
						<div
							class="grid grid-cols-1 gap-3 p-3 sm:grid-cols-[minmax(7rem,1fr)_minmax(9rem,1fr)_minmax(12rem,2fr)] sm:items-center sm:gap-x-4 sm:py-3"
						>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.subcategories.file_name')}
								</span>
								<div class="flex min-w-0 flex-wrap items-center gap-2">
									<span class="truncate text-sm font-medium">{m.file_subcategory}</span>
									<span class="badge shrink-0">{m.file_category}</span>
									<span class="badge shrink-0">{categoryTypeLabel(m.type)}</span>
								</div>
							</div>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.subcategories.action')}
								</span>
								<Select
									controlled
									value={entry.mode}
									onchange={(next) => setSubcategoryMapMode(key, m, next as 'create' | 'existing')}
									options={subcategoryModeOptions}
									usePortal
								/>
							</div>
							<div class="min-w-0">
								<span
									class="mb-1 block text-xs font-medium sm:hidden"
									style:color="var(--text-muted)"
								>
									{$_('import.subcategories.subcategory')}
								</span>
								{#if entry.mode === 'existing'}
									{#if subcategoryOptionsFor(m).length > 0}
										<Select
											controlled
											value={entry.subcategory_id}
											onchange={(next) => setSubcategoryMapExisting(key, next)}
											options={[
												{ value: '', label: '—' },
												...subcategorySelectOptions(subcategoryOptionsFor(m))
											]}
											usePortal
										/>
									{:else}
										<span class="text-sm" style:color="var(--text-muted)">
											{$_('import.subcategories.no_options')}
										</span>
									{/if}
								{:else}
									<span class="text-sm" style:color="var(--text-muted)">
										{$_('import.subcategories.new_subcategory', {
											values: { name: m.file_subcategory }
										})}
									</span>
								{/if}
							</div>
						</div>
					{/each}
				</div>
				<div class="flex gap-2">
					<button type="button" class="btn-ghost" onclick={() => (step = 'categories')}>
						{$_('import.mapping.back')}
					</button>
					<button type="button" class="btn-primary" onclick={goFromSubcategories}>
						{$_('import.settings.next')}
					</button>
				</div>
			</div>
		{:else if step === 'preview' && report}
			<div class="card space-y-4">
				<h2 class="font-semibold">{$_('import.preview.title')}</h2>
				<p class="text-sm" style:color="var(--text-muted)">{$_('import.preview.hint')}</p>
				<div
					class="grid gap-3 rounded-xl border p-4 text-sm sm:grid-cols-2"
					style:border-color="var(--border)"
				>
					<span>{$_('import.preview.total')}: {report.total_rows}</span>
					<span>{$_('import.preview.valid')}: {report.valid_rows}</span>
					<span>{$_('import.preview.journal')}: {journalRows(report)}</span>
					{#if (report.transfer_rows ?? 0) > 0}
						<span>{$_('import.preview.transfers')}: {report.transfer_rows}</span>
					{/if}
					<span>{$_('import.preview.duplicates')}: {report.skipped_duplicates}</span>
					<span>{$_('import.preview.errors')}: {(report.errors ?? []).length}</span>
				</div>
				{#if (report.errors ?? []).length > 0}
					<details>
						<summary class="cursor-pointer text-sm" style:color="var(--text-muted)">
							{$_('import.preview.error_list')}
						</summary>
						<ul class="mt-2 space-y-1 text-sm" style:color="var(--danger)">
							{#each (report.errors ?? []).slice(0, 20) as err (`${err.row}-${err.message}`)}
								<li>
									{$_('import.preview.error_row', {
										values: { row: err.row, message: err.message }
									})}
								</li>
							{/each}
						</ul>
					</details>
				{/if}
				<div class="flex gap-2">
					<button
						type="button"
						class="btn-ghost"
						onclick={() => {
							if (!autoSubcategory && (report?.subcategory_mappings?.length ?? 0) > 0)
								step = 'subcategories';
							else if ((report?.category_mappings?.length ?? 0) > 0) step = 'categories';
							else if ((report?.wallet_mappings?.length ?? 0) > 0) step = 'wallets';
							else step = 'settings';
						}}
					>
						{$_('import.mapping.back')}
					</button>
					<button type="button" class="btn-ghost" onclick={reset}>{$_('common.cancel')}</button>
					<button
						type="button"
						class="btn-primary"
						disabled={loading}
						onclick={() => void runImport()}
					>
						{loading ? $_('common.loading') : $_('import.preview.import')}
					</button>
				</div>
			</div>
		{:else if step === 'done' && finalReport}
			<div class="card space-y-3">
				<h2 class="font-semibold">{$_('import.done.title')}</h2>
				<div
					class="grid gap-3 rounded-xl border p-4 text-sm sm:grid-cols-2"
					style:border-color="var(--border)"
				>
					<span>{$_('import.preview.total')}: {finalReport.total_rows}</span>
					<span>{$_('import.preview.valid')}: {finalReport.valid_rows}</span>
					<span>{$_('import.preview.journal')}: {journalRows(finalReport)}</span>
					{#if (finalReport.transfer_rows ?? 0) > 0}
						<span>{$_('import.preview.transfers')}: {finalReport.transfer_rows}</span>
					{/if}
					<span>{$_('import.preview.duplicates')}: {finalReport.skipped_duplicates}</span>
					<span>{$_('import.preview.errors')}: {(finalReport.errors ?? []).length}</span>
				</div>
				<p>
					{$_('import.done.created', { values: { count: finalReport.created_transactions ?? 0 } })}
				</p>
				{#if journalRows(finalReport) > (finalReport.created_transactions ?? finalReport.valid_rows)}
					<p class="text-sm" style:color="var(--text-muted)">
						{$_('import.done.journal', { values: { count: journalRows(finalReport) } })}
					</p>
				{/if}
				<p class="text-sm" style:color="var(--text-muted)">
					{$_('import.done.skipped', { values: { count: finalReport.skipped_duplicates } })}
				</p>
				{#if (finalReport.errors ?? []).length > 0}
					<details>
						<summary class="cursor-pointer text-sm" style:color="var(--text-muted)">
							{$_('import.preview.error_list')}
						</summary>
						<ul class="mt-2 space-y-1 text-sm" style:color="var(--danger)">
							{#each finalReport.errors ?? [] as err (`done-${err.row}-${err.message}`)}
								<li>
									{$_('import.preview.error_row', {
										values: { row: err.row, message: err.message }
									})}
								</li>
							{/each}
						</ul>
					</details>
				{/if}
				{#if (finalReport.logs ?? []).length > 0}
					<details>
						<summary class="cursor-pointer text-sm" style:color="var(--text-muted)">
							{$_('import.job.full_log', { values: { count: (finalReport.logs ?? []).length } })}
						</summary>
						<div
							class="mt-2 max-h-72 overflow-auto rounded-lg border p-2 font-mono text-xs"
							style:border-color="var(--border)"
						>
							{#each finalReport.logs ?? [] as line, i (`done-log-${i}-${line}`)}
								<div>{line}</div>
							{/each}
						</div>
					</details>
				{/if}
				<a href={resolve('/transactions')} class="btn-primary inline-flex"
					>{$_('import.done.view_tx')}</a
				>
				<button type="button" class="btn-ghost" onclick={reset}>{$_('import.done.another')}</button>
			</div>
		{:else if step === 'importing' && importJob}
			{@const jobReport = normalizeImportReport(importJob.report ?? emptyReport())}
			{@const processedRows = Math.min(jobReport.processed_rows ?? 0, jobReport.total_rows ?? 0)}
			{@const progress = progressPercent(jobReport.total_rows, processedRows)}
			{@const eta = etaSeconds(jobReport.total_rows, processedRows, importJob.started_at)}
			<div class="card space-y-3">
				<h2 class="font-semibold">{$_('import.job.title')}</h2>
				<p class="text-sm" style:color="var(--text-muted)">
					{$_('import.job.hint', { values: { file: importJob.filename } })}
				</p>
				<div
					class="rounded-xl border px-4 py-3 text-sm"
					style:border-color="var(--border); color: var(--text-muted)"
				>
					{#if importJob.status === 'queued'}
						{$_('import.job.status.queued')}
					{:else if importJob.status === 'running'}
						{$_('import.job.status.running')}
					{:else if importJob.status === 'done'}
						{$_('import.job.status.done')}
					{:else}
						{$_('import.job.status.failed')}
					{/if}
				</div>
				{#if jobReport.total_rows > 0}
					<div class="space-y-2">
						<div class="flex items-center justify-between text-sm">
							<span>{$_('import.job.progress')}</span>
							<span>{processedRows} / {jobReport.total_rows} ({progress}%)</span>
						</div>
						<p class="text-sm" style:color="var(--text-muted)">
							{#if eta !== null}
								{$_('import.job.eta', { values: { value: formatEta(eta) } })}
							{:else}
								{$_('import.job.eta_unknown')}
							{/if}
						</p>
						<div class="h-2 rounded-full" style:background-color="var(--bg-muted)">
							<div
								class="h-2 rounded-full transition-all"
								style:width={`${progress}%`}
								style:background-color="var(--primary)"
							></div>
						</div>
						<div
							class="grid gap-3 rounded-xl border p-3 text-sm sm:grid-cols-3"
							style:border-color="var(--border)"
						>
							<span
								>{$_('import.done.created', {
									values: { count: jobReport.created_transactions ?? 0 }
								})}</span
							>
							<span>{$_('import.preview.duplicates')}: {jobReport.skipped_duplicates}</span>
							<span>{$_('import.preview.errors')}: {(jobReport.errors ?? []).length}</span>
						</div>
					</div>
				{/if}
				{#if (jobReport.logs ?? []).length > 0}
					<details>
						<summary class="cursor-pointer text-sm" style:color="var(--text-muted)">
							{$_('import.job.full_log', { values: { count: (jobReport.logs ?? []).length } })}
						</summary>
						<div
							class="mt-2 max-h-72 overflow-auto rounded-lg border p-2 font-mono text-xs"
							style:border-color="var(--border)"
						>
							{#each jobReport.logs ?? [] as line, i (`run-log-${i}-${line}`)}
								<div>{line}</div>
							{/each}
						</div>
					</details>
				{/if}
				<div class="flex gap-2">
					<button type="button" class="btn-ghost" onclick={reset}>{$_('common.cancel')}</button>
				</div>
			</div>
		{/if}
	{/if}
</div>
