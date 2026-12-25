<script lang="ts">
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { page } from '$app/stores';
	import { _ } from 'svelte-i18n';
	import {
		getWallet,
		getWalletBalance,
		listWallets,
		listBanks,
		listCurrencies,
		listCategories,
		listMerchants,
		listTags,
		listTransactions,
		setPrimaryWallet,
		type Wallet,
		type WalletBalanceSummary,
		type Bank,
		type Category,
		type Shop,
		type Tag,
		type Transaction,
		type Currency
	} from '$lib/api/client';
	import { getDepositRateHistory } from '$lib/api/client';
	import { currencySelectOptions } from '$lib/currency';
	import { unarchiveWallet, updateWallet } from '$lib/offline/wallets-api';
	import { deleteTransaction, deleteTransfer } from '$lib/offline/transactions-api';
	import { mergeOutboxTransactions, refreshMergeMeta } from '$lib/offline/merge';
	import { applyOutboxToWalletBalance, applyOutboxToWallets } from '$lib/offline/local-state';
	import { outboxTick } from '$lib/offline/store';
	import { dataRefreshTick, localDataTick, scheduleSyncOutbox } from '$lib/offline/sync';
	import DepositInterestDialog from '$lib/components/DepositInterestDialog.svelte';
	import { depositPeriodLabelKey, formatCalendarDateForDisplay } from '$lib/deposit';
	import WalletIcon from '$lib/components/WalletIcon.svelte';
	import BackLink from '$lib/components/BackLink.svelte';
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import PullToRefresh from '$lib/components/PullToRefresh.svelte';
	import RowActionsMenu, { type RowAction } from '$lib/components/RowActionsMenu.svelte';
	import MoneyInput from '$lib/components/MoneyInput.svelte';
	import Select from '$lib/components/Select.svelte';
	import DateTimePicker from '$lib/components/DateTimePicker.svelte';
	import { dateOnlyPicker } from '$lib/datetime-picker-standards';
	import TransactionFilters from '$lib/components/TransactionFilters.svelte';
	import { resolveAppPath } from '$lib/android/form-nav';
	import {
		transactionEditPath,
		transactionNewPath,
		transferEditPath,
		transferNewPath,
		walletChargeFeePath,
		walletChangeLimitPath,
		walletAutoTopupPath,
		receiptAttachPath,
		receiptImportPath
	} from '$lib/android/form-routes';
	import { isReceiptScannerEnabled } from '$lib/receipt/receipt-module';
	import { requireOnline } from '$lib/offline/require-online';
	import NewTransactionButtons from '$lib/components/NewTransactionButtons.svelte';
	import TransactionContextStats from '$lib/components/TransactionContextStats.svelte';
	import TransactionList from '$lib/components/TransactionList.svelte';
	import TransactionPagination from '$lib/components/TransactionPagination.svelte';
	import { isAutoTopupEligible, resolveAutoTopupSourceName } from '$lib/wallets/auto-topup';
	import {
		walletSelectOptions,
		bankSelectOptions,
		depositBankSelectOptions
	} from '$lib/select-options';
	import { isCreditCard } from '$lib/credit-card';
	import { forecastWithLabelKey } from '$lib/forecast-label';
	import { featureFlags, isFeatureEnabled } from '$lib/features';
	import {
		promptArchiveWallet,
		executeArchiveWallet,
		promptDeleteWallet,
		executeDeleteWallet
	} from '$lib/wallets/wallet-inactive-prompt';
	import { confirm } from '$lib/confirm';
	import { toast } from '$lib/toast';
	import MoneyDisplay from '$lib/components/MoneyDisplay.svelte';
	import { canSetAsPrimary, formatWalletInitialBalanceForEdit } from '$lib/wallets';
	import GroupHeading from '$lib/components/GroupHeading.svelte';
	import FamilyBadge from '$lib/components/FamilyBadge.svelte';
	import { familyMe } from '$lib/family/membership';
	import {
		canShareWallet,
		canUnshareWallet,
		promptShareWallet,
		promptUnshareWallet
	} from '$lib/family/share-wallet';
	import { formatMoneyForInput, fromCents, toAPIAmount } from '$lib/money';
	import { fromDateLocalEnd, fromDateLocalStart } from '$lib/dates';
	import { dedupeTransferLegs } from '$lib/transaction-display';
	import { saveTransactionAsTemplate } from '$lib/save-transaction-template';
	import { user } from '$lib/stores/auth';
	import { refCacheReadyAny, refCacheUpdate } from '$lib/offline/ref-cache';
	import { refCachePathMatches } from '$lib/offline/ref-cache-watch';
	import { reportPageLoadFailure } from '$lib/page-load';
	import { assignIfChanged } from '$lib/state-utils';

	let acc = $state<Wallet | null>(null);
	let interestDialogOpen = $state(false);
	let openedOn = $state('');
	let targetAmount = $state('');
	let targetDate = $state('');
	let interestRate = $state('');
	let interestPeriod = $state('month');
	let interestAnchor = $state('opened_on');
	let interestTime = $state('08:00');
	let alertAt = $state('90');
	let rateHistory = $state<
		{ interest_rate: number; interest_period: string; effective_from: string }[]
	>([]);
	let accBalanceBase = $state<WalletBalanceSummary | null>(null);
	let banks = $state<Bank[]>([]);
	let categories = $state<Category[]>([]);
	let shops = $state<Shop[]>([]);
	let tags = $state<Tag[]>([]);
	let serverTransactions = $state<Transaction[]>([]);
	let txTotal = $state(0);
	let txPage = $state(1);
	const txLimit = 20;
	let editing = $state(false);
	let name = $state('');
	let bankId = $state('');
	let paymentWalletId = $state('');
	let initialBalance = $state('');
	let currencyCode = $state('');
	let currencies = $state<Currency[]>([]);
	let loading = $state(true);
	let loadError = $state<string | null>(null);
	let filterLoading = $state(false);
	let saving = $state(false);
	let fromLocal = $state('');
	let toLocal = $state('');
	let typeFilter = $state('');
	let categoryFilter = $state('');
	let kindFilter = $state('');
	let searchFilter = $state('');
	let merchantFilter = $state('');
	let tagFilter = $state('');
	let filtersAutoApplyReady = $state(false);
	let lastFiltersKey = $state('');

	const id = $derived($page.params.id ?? '');
	const walletFrom = $derived(id ? `/wallets/${id}` : '/wallets');
	const tz = $derived($user?.timezone ?? 'Europe/Moscow');
	const receiptScannerActive = $derived(isReceiptScannerEnabled($featureFlags));
	const transactions = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		return mergeOutboxTransactions(serverTransactions);
	});
	const visibleTx = $derived(dedupeTransferLegs(transactions));
	const bankOptions = $derived(
		acc?.type === 'deposit' ? depositBankSelectOptions(banks) : bankSelectOptions(banks)
	);
	const currencyOptions = $derived(currencySelectOptions(currencies));
	const currencyLocked = $derived(true);
	let allWalletsBase = $state<Wallet[]>([]);
	const allWallets = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		return applyOutboxToWallets(allWalletsBase, tz);
	});
	const accBalance = $derived.by(() => {
		void $outboxTick;
		void $localDataTick;
		return accBalanceBase ? applyOutboxToWalletBalance(accBalanceBase, tz) : null;
	});
	const debitPaymentOptions = $derived(
		walletSelectOptions(
			allWallets.filter((a) => a.status === 'active' && a.type !== 'credit_card' && a.id !== id)
		)
	);

	$effect(() => {
		const tick = $dataRefreshTick;
		if (tick === 0 || !id) return;
		// Reload wallet + balance + txs (not only the list) after mutations.
		void load({ background: true });
	});

	$effect(() => {
		const update = $refCacheUpdate;
		if (!update || !acc || loadedForID !== id) return;
		if (
			refCachePathMatches(update.path, `/api/v2/wallets/${id}`) ||
			refCachePathMatches(update.path, `/api/v2/wallets/${id}/balance`)
		) {
			void load({ background: true });
		} else if (refCachePathMatches(update.path, '/api/v2/transactions')) {
			void loadTransactions({ background: true });
		}
	});

	let loadedForID = $state('');
	$effect(() => {
		if (!id) return;
		if (loadedForID === id) return;
		loadedForID = id;
		filtersAutoApplyReady = false;
		readURLFilters();
		void load().then(() => {
			lastFiltersKey = currentFiltersKey();
			filtersAutoApplyReady = true;
		});
	});

	$effect(() => {
		const nextKey = currentFiltersKey();
		if (!filtersAutoApplyReady) return;
		if (nextKey === lastFiltersKey) return;
		lastFiltersKey = nextKey;
		txPage = 1;
		void applyURLFilters();
	});

	function currentFiltersKey(): string {
		return JSON.stringify({
			fromLocal,
			toLocal,
			type: typeFilter,
			categoryId: categoryFilter,
			kind: kindFilter,
			search: searchFilter.trim(),
			shopId: merchantFilter,
			tagId: tagFilter
		});
	}

	function walletStatsContextParams() {
		const params: Record<string, string> = {
			wallet_id: id,
			from: fromLocal ? fromDateLocalStart(fromLocal, tz) : '',
			to: toLocal ? fromDateLocalEnd(toLocal, tz) : '',
			type: typeFilter,
			category_id: categoryFilter,
			search: searchFilter,
			shop_id: merchantFilter,
			tag_id: tagFilter
		};
		if (kindFilter) {
			params.kind = kindFilter;
		} else {
			params.include_future = 'true';
		}
		if (acc?.currency) params.currency = acc.currency;
		return params;
	}

	function readURLFilters() {
		const q = $page.url.searchParams;
		txPage = Number(q.get('page') || '1');
		fromLocal = q.get('from_local') ?? '';
		toLocal = q.get('to_local') ?? '';
		typeFilter = q.get('type') ?? '';
		categoryFilter = q.get('category_id') ?? '';
		kindFilter = q.get('kind') ?? '';
		searchFilter = q.get('search') ?? '';
		merchantFilter = q.get('shop_id') ?? '';
		tagFilter = q.get('tag_id') ?? '';
	}

	async function load(opts: { background?: boolean } = {}) {
		if (!id) return;
		const hasCache = refCacheReadyAny([
			`/api/v2/wallets/${id}`,
			`/api/v2/wallets/${id}/balance`,
			'/api/v2/banks'
		]);
		if (!opts.background && !hasCache) loading = true;
		try {
			await refreshMergeMeta().catch(() => undefined);
			const [
				wallet,
				walletBalance,
				bankList,
				expenseCats,
				incomeCats,
				walletList,
				merchantList,
				tagList,
				currencyList
			] = await Promise.all([
				getWallet(id),
				getWalletBalance(id),
				listBanks(),
				listCategories('expense'),
				listCategories('income'),
				listWallets(),
				listMerchants(),
				listTags(),
				listCurrencies()
			]);
			acc = opts.background ? assignIfChanged(acc, wallet) : wallet;
			accBalanceBase = opts.background
				? assignIfChanged(accBalanceBase, walletBalance)
				: walletBalance;
			banks = opts.background ? assignIfChanged(banks, bankList) : bankList;
			allWalletsBase = opts.background ? assignIfChanged(allWalletsBase, walletList) : walletList;
			const uniqueCatsByID: Record<string, Category> = {};
			for (const cat of [...expenseCats, ...incomeCats]) uniqueCatsByID[cat.id] = cat;
			const nextCategories = Object.values(uniqueCatsByID).sort((a, b) =>
				a.name.localeCompare(b.name, 'ru')
			);
			categories = opts.background ? assignIfChanged(categories, nextCategories) : nextCategories;
			shops = opts.background ? assignIfChanged(shops, merchantList) : merchantList;
			tags = opts.background ? assignIfChanged(tags, tagList) : tagList;
			currencies = opts.background ? assignIfChanged(currencies, currencyList) : currencyList;
			name = wallet.name;
			currencyCode = wallet.currency ?? $user?.currency ?? 'RUB';
			bankId = wallet.bank_id ?? '';
			paymentWalletId = wallet.payment_wallet_id ?? '';
			initialBalance = formatWalletInitialBalanceForEdit(wallet.initial_balance);
			openedOn = wallet.deposit?.opened_on ?? '';
			targetAmount = wallet.deposit?.target_amount
				? formatMoneyForInput(fromCents(wallet.deposit.target_amount))
				: '';
			targetDate = wallet.deposit?.target_date ?? '';
			interestRate = wallet.deposit?.interest_rate ? String(wallet.deposit.interest_rate) : '';
			interestPeriod = wallet.deposit?.interest_period ?? 'month';
			interestAnchor = wallet.deposit?.interest_anchor ?? 'opened_on';
			interestTime = wallet.deposit?.interest_time_local ?? '08:00';
			alertAt = String(wallet.deposit?.alert_at_percent ?? 90);
			if (wallet.type === 'deposit') {
				rateHistory = await getDepositRateHistory(wallet.id).catch(() => []);
			}
			editing = $page.url.searchParams.get('edit') === '1' && wallet.status !== 'deleted';
			await loadTransactions({ background: opts.background });
			loadError = null;
		} catch (err) {
			const msg = reportPageLoadFailure(err, { background: opts.background, hasData: !!acc });
			if (msg) loadError = msg;
		} finally {
			loading = false;
		}
	}

	async function loadTransactions(opts: { background?: boolean } = {}) {
		if (!id) return;
		if (!opts.background) filterLoading = true;
		try {
			const params: Record<string, string> = {
				wallet_id: id,
				page: String(txPage),
				limit: String(txLimit),
				sort: 'date_desc'
			};
			if (fromLocal) params.from = fromDateLocalStart(fromLocal, tz);
			if (toLocal) params.to = fromDateLocalEnd(toLocal, tz);
			if (typeFilter) params.type = typeFilter;
			if (categoryFilter) params.category_id = categoryFilter;
			if (kindFilter) params.kind = kindFilter;
			if (searchFilter.trim()) params.search = searchFilter.trim();
			if (merchantFilter) params.shop_id = merchantFilter;
			if (tagFilter) params.tag_id = tagFilter;
			const result = await listTransactions(params);
			const nextData = result.data;
			serverTransactions = opts.background
				? assignIfChanged(serverTransactions, nextData)
				: nextData;
			txTotal = opts.background ? assignIfChanged(txTotal, result.meta.total) : result.meta.total;
			if (!opts.background) scheduleSyncOutbox();
		} catch (err) {
			toast.fromError(err);
		} finally {
			filterLoading = false;
		}
	}

	async function applyURLFilters() {
		const queryParts = [`page=${encodeURIComponent(String(txPage))}`];
		if (fromLocal) queryParts.push(`from_local=${encodeURIComponent(fromLocal)}`);
		if (toLocal) queryParts.push(`to_local=${encodeURIComponent(toLocal)}`);
		if (typeFilter) queryParts.push(`type=${encodeURIComponent(typeFilter)}`);
		if (categoryFilter) queryParts.push(`category_id=${encodeURIComponent(categoryFilter)}`);
		if (kindFilter) queryParts.push(`kind=${encodeURIComponent(kindFilter)}`);
		if (searchFilter.trim()) queryParts.push(`search=${encodeURIComponent(searchFilter.trim())}`);
		if (merchantFilter) queryParts.push(`shop_id=${encodeURIComponent(merchantFilter)}`);
		if (tagFilter) queryParts.push(`tag_id=${encodeURIComponent(tagFilter)}`);
		await goto(resolveAppPath(`/wallets/${id}?${queryParts.join('&')}`), {
			replaceState: true,
			noScroll: true,
			keepFocus: true
		});
		await loadTransactions();
	}

	function applyLimitToBalance() {
		if (acc?.credit_limit_display) initialBalance = acc.credit_limit_display;
	}

	async function save(e: Event) {
		e.preventDefault();
		if (!acc) return;
		saving = true;
		try {
			acc = await updateWallet(acc.id, {
				name,
				bank_id:
					acc.type === 'bank' || acc.type === 'credit_card' || acc.type === 'deposit'
						? bankId
						: undefined,
				initial_balance: toAPIAmount(initialBalance),
				credit_limit:
					acc.type === 'credit_card' && acc.credit_limit_display
						? toAPIAmount(acc.credit_limit_display)
						: undefined,
				payment_wallet_id: acc.type === 'credit_card' ? paymentWalletId || null : undefined,
				...(acc.type === 'deposit'
					? {
							opened_on: openedOn.slice(0, 10),
							target_amount: targetAmount ? toAPIAmount(targetAmount) : '',
							target_date: targetDate ? targetDate.slice(0, 10) : '',
							interest_rate: interestRate ? Number(interestRate) : 0,
							interest_period: interestPeriod,
							interest_anchor: interestAnchor,
							interest_time_local: interestTime,
							alert_at_percent: Number(alertAt) || 0,
							clear_target: !targetAmount
						}
					: {})
			});
			if (acc.type === 'deposit') {
				rateHistory = await getDepositRateHistory(acc.id).catch(() => []);
			}
			accBalanceBase = await getWalletBalance(acc.id);
			editing = false;
			toast($_('common.saved'));
		} catch (err) {
			toast.fromError(err);
		} finally {
			saving = false;
		}
	}

	async function toggleArchive() {
		if (!acc) return;
		if (acc.status === 'active') {
			const activeOnly = allWallets.filter((a) => a.status === 'active');
			const confirmed = await promptArchiveWallet({ acc, activeWallets: activeOnly });
			if (!confirmed.ok) return;
			try {
				acc = await executeArchiveWallet(acc, confirmed.transferToWalletId);
				accBalanceBase = await getWalletBalance(acc.id);
				toast($_('common.saved'));
			} catch (err) {
				toast.fromError(err);
			}
			return;
		}
		try {
			acc = await unarchiveWallet(acc.id);
			accBalanceBase = await getWalletBalance(acc.id);
		} catch (err) {
			toast.fromError(err);
		}
	}

	async function makePrimary() {
		if (!acc || !canSetAsPrimary(acc)) return;
		if (!requireOnline('offline.onlineOnly.primary')) return;
		try {
			acc = await setPrimaryWallet(acc.id);
			toast($_('common.saved'));
		} catch (err) {
			toast.fromError(err);
		}
	}

	async function remove() {
		if (!acc) return;
		const confirmed = await promptDeleteWallet({ acc, activeWallets: allWallets });
		if (!confirmed.ok) return;
		try {
			await executeDeleteWallet(acc, confirmed.transferToWalletId);
			toast($_('common.deleted'));
			await goto(resolve('/wallets?status=deleted'));
		} catch (err) {
			toast.fromError(err);
		}
	}

	function openNewTransaction(type: 'expense' | 'income') {
		void goto(resolve(transactionNewPath({ type, walletId: id, from: walletFrom })));
	}

	function openTransfer() {
		void goto(resolve(transferNewPath({ walletId: id, from: walletFrom })));
	}

	function openPayTransfer() {
		void goto(resolve(transferNewPath({ payCardId: id, from: walletFrom })));
	}

	const walletTxReadOnly = $derived(acc?.status === 'deleted');

	async function onShare() {
		if (!acc) return;
		const result = await promptShareWallet(acc, allWallets);
		if (result) await load({ background: true });
	}

	async function onUnshare() {
		if (!acc) return;
		const result = await promptUnshareWallet(acc);
		if (result) {
			if (result.scope === 'personal' && result.original_owner?.user_id !== $user?.id) {
				await goto(resolve('/wallets'));
				return;
			}
			await load({ background: true });
		}
	}

	function walletActions(includeTransactions = false): RowAction[] {
		if (!acc || acc.status === 'deleted') return [];
		const actions: RowAction[] = [];
		if (acc.status === 'active' && includeTransactions) {
			actions.push(
				{
					icon: 'income',
					label: $_('transactions.type.income'),
					onclick: () => openNewTransaction('income')
				},
				{
					icon: 'expense',
					label: $_('transactions.type.expense'),
					onclick: () => openNewTransaction('expense')
				},
				{
					icon: 'transfer',
					label: $_('transactions.transfer'),
					onclick: openTransfer
				}
			);
		}
		if (acc.status === 'active' && isCreditCard(acc)) {
			actions.push(
				{
					icon: 'transfer',
					label: $_('wallets.creditCard.pay'),
					onclick: openPayTransfer
				},
				{
					icon: 'expense',
					label: $_('wallets.creditCard.chargeFee'),
					onclick: () => {
						if (!acc) return;
						void goto(resolve(walletChargeFeePath(acc.id, `/wallets/${acc.id}`)));
					}
				},
				{
					icon: 'bank',
					label: $_('wallets.creditCard.changeLimit'),
					onclick: () => {
						if (!acc) return;
						if (!requireOnline('offline.onlineOnly.creditLimit')) return;
						void goto(resolve(walletChangeLimitPath(acc.id, `/wallets/${acc.id}`)));
					}
				}
			);
		}
		if (canShareWallet(acc, $familyMe)) {
			actions.push({
				icon: 'share',
				label: $_('wallets.share'),
				onclick: () => void onShare()
			});
		}
		if (canUnshareWallet(acc, $familyMe)) {
			actions.push({
				icon: 'transfer',
				label: $_('wallets.unshare'),
				onclick: () => void onUnshare()
			});
		}
		actions.push({
			icon: 'edit',
			label: $_('wallets.action.edit'),
			onclick: () => (editing = true)
		});
		if (
			acc.status === 'active' &&
			isFeatureEnabled('balance_maintenance', $featureFlags) &&
			isAutoTopupEligible(acc)
		) {
			actions.push({
				icon: 'transfer',
				label: $_('wallets.action.autoTopup'),
				onclick: () => {
					if (!acc) return;
					void goto(resolve(walletAutoTopupPath(acc.id, `/wallets/${acc.id}`)));
				}
			});
		}
		if (canSetAsPrimary(acc)) {
			actions.push({
				icon: 'save',
				label: $_('wallets.primary.set'),
				onclick: () => void makePrimary()
			});
		}
		actions.push(
			{
				icon: 'archive',
				label:
					acc.status === 'active' ? $_('wallets.action.archive') : $_('wallets.action.unarchive'),
				onclick: () => void toggleArchive()
			},
			{
				icon: 'delete',
				label: $_('common.delete'),
				variant: 'danger',
				onclick: () => void remove()
			}
		);
		return actions;
	}

	async function removeTx(tx: Transaction) {
		const msg =
			tx.type === 'transfer' && tx.transfer_group_id
				? $_('transactions.confirm.deleteTransfer')
				: $_('transactions.confirm.delete');
		const ok = await confirm({ message: msg, confirmLabel: $_('common.delete'), danger: true });
		if (!ok) return;
		try {
			if (tx.type === 'transfer' && tx.transfer_group_id) {
				await deleteTransfer(tx.transfer_group_id);
			} else {
				await deleteTransaction(tx.id);
			}
			toast($_('common.deleted'));
		} catch (err) {
			toast.fromError(err);
		}
	}

	function openEdit(tx: Transaction) {
		if (tx.credit_payment_linked) return;
		if (tx.type === 'transfer' && tx.transfer_group_id) {
			void goto(resolve(transferEditPath(tx.transfer_group_id, walletFrom)));
			return;
		}
		void goto(resolve(transactionEditPath(tx.id, walletFrom)));
	}

	async function saveAsTemplate(tx: Transaction) {
		await saveTransactionAsTemplate(tx);
	}

	function openRepeat(tx: Transaction) {
		if (tx.credit_payment_linked) return;
		if (tx.type === 'transfer' && tx.transfer_group_id) {
			void goto(resolve(transferNewPath({ repeatId: tx.id, from: walletFrom })));
			return;
		}
		void goto(
			resolve(
				transactionNewPath({
					type: tx.type === 'income' ? 'income' : 'expense',
					walletId: id,
					repeatId: tx.id,
					from: walletFrom
				})
			)
		);
	}

	function openMakeRecurring(tx: Transaction) {
		void goto(resolve(`/recurring-operations?from_tx=${encodeURIComponent(tx.id)}`));
	}

	function openMakeSubscription(tx: Transaction) {
		void goto(
			resolve(
				`/subscriptions/new?from_tx=${encodeURIComponent(tx.id)}&from=${encodeURIComponent(`/wallets/${tx.wallet_id}`)}`
			)
		);
	}

	function openAttachSubscription(tx: Transaction) {
		void goto(resolve(`/subscriptions?attach_tx=${encodeURIComponent(tx.id)}`));
	}

	function openAttachCredit(tx: Transaction) {
		void goto(resolve(`/credits?attach_tx=${encodeURIComponent(tx.id)}`));
	}

	function openAttachReceipt(tx: Transaction) {
		if (!requireOnline()) return;
		const from = `/wallets/${id}`;
		void goto(resolve(receiptAttachPath(tx.id, from)));
	}

	function openReceiptImport() {
		if (!requireOnline()) return;
		void goto(resolve(receiptImportPath({ from: walletFrom, walletId: id })));
	}

	function onReceiptChanged() {
		void loadTransactions({ background: true });
	}

	async function resetFilters() {
		fromLocal = '';
		toLocal = '';
		typeFilter = '';
		categoryFilter = '';
		kindFilter = '';
		searchFilter = '';
		merchantFilter = '';
		tagFilter = '';
		txPage = 1;
		lastFiltersKey = currentFiltersKey();
		await applyURLFilters();
	}

	async function onPageChange(nextPage: number) {
		txPage = nextPage;
		await applyURLFilters();
	}
</script>

<PullToRefresh onRefresh={() => load({ background: true })}>
	<div class="space-y-6">
		<BackLink
			items={[
				{ href: '/', label: $_('nav.home') },
				{ href: '/wallets', label: $_('wallets.title') },
				{ href: '/wallets', label: acc?.name ?? $_('common.loading') }
			]}
		/>

		<PageLoadGate {loading} error={loadError} onretry={() => void load()} inline>
			{#if acc}
				<div class="card">
					<div class="flex items-start gap-4">
						<WalletIcon type={acc.type} bankIcon={acc.bank_icon} size={56} />
						<div class="min-w-0 flex-1">
							{#if editing && acc.status !== 'deleted'}
								<form class="space-y-3" onsubmit={save}>
									<div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3 [&>*]:min-w-0">
										<div>
											<label class="field-label" for="acc-name">
												{$_('wallets.field.name')}
											</label>
											<input
												id="acc-name"
												class="input w-full"
												bind:value={name}
												required
												maxlength="64"
											/>
										</div>
										<Select
											id="wallet-currency"
											label={$_('wallets.field.currency')}
											hint={currencyLocked
												? $_('wallets.currency.locked')
												: $_('wallets.currency.hint')}
											bind:value={currencyCode}
											options={currencyOptions}
											disabled={currencyLocked}
											usePortal
										/>
										{#if acc.type === 'bank' || acc.type === 'credit_card' || acc.type === 'deposit'}
											<Select
												label={$_('wallets.field.bank')}
												bind:value={bankId}
												options={bankOptions}
												usePortal
											/>
										{/if}
										{#if acc.type === 'deposit'}
											<DateTimePicker
												id="deposit-opened-on"
												label={$_('wallets.deposit.openedOn')}
												bind:value={openedOn}
												{...dateOnlyPicker}
												usePortal
												required
											/>
											<div>
												<label class="field-label" for="acc-target-amount">
													{$_('wallets.deposit.target')}
												</label>
												<MoneyInput id="acc-target-amount" bind:value={targetAmount} />
											</div>
											{#if targetAmount}
												<DateTimePicker
													id="deposit-target-date"
													label={$_('wallets.deposit.targetDate')}
													bind:value={targetDate}
													{...dateOnlyPicker}
													usePortal
												/>
												<div>
													<label class="field-label" for="acc-alert-at">
														{$_('wallets.deposit.alert')}
													</label>
													<input id="acc-alert-at" class="input w-full" bind:value={alertAt} />
												</div>
											{/if}
											<div>
												<label class="field-label" for="acc-interest-rate">
													{$_('wallets.deposit.rate')}
												</label>
												<input
													id="acc-interest-rate"
													class="input w-full"
													bind:value={interestRate}
												/>
											</div>
											{#if interestRate}
												<Select
													label={$_('wallets.deposit.period')}
													bind:value={interestPeriod}
													options={[
														{ value: 'day', label: $_('wallets.deposit.period.day') },
														{ value: 'work_day', label: $_('wallets.deposit.period.work_day') },
														{ value: 'week', label: $_('wallets.deposit.period.week') },
														{ value: 'month', label: $_('wallets.deposit.period.month') },
														{ value: 'year', label: $_('wallets.deposit.period.year') }
													]}
													usePortal
												/>
												{#if interestPeriod === 'month' || interestPeriod === 'year'}
													<Select
														label={$_('wallets.deposit.anchor')}
														bind:value={interestAnchor}
														options={[
															{
																value: 'opened_on',
																label: $_('wallets.deposit.anchor.opened_on')
															},
															{
																value: 'calendar',
																label: $_('wallets.deposit.anchor.calendar')
															}
														]}
														usePortal
													/>
												{/if}
												<div>
													<label class="field-label" for="acc-interest-time">
														{$_('wallets.deposit.time')}
													</label>
													<input
														id="acc-interest-time"
														class="input w-full"
														type="time"
														bind:value={interestTime}
													/>
												</div>
											{/if}
										{/if}
										{#if acc.type === 'credit_card'}
											{#if acc.credit_limit_display}
												<div>
													<label class="field-label" for="acc-credit-limit">
														{$_('wallets.field.creditLimit')}
													</label>
													<MoneyInput
														id="acc-credit-limit"
														value={formatMoneyForInput(acc.credit_limit_display)}
														readonly
													/>
												</div>
											{/if}
											<Select
												label={$_('wallets.field.paymentWallet')}
												bind:value={paymentWalletId}
												options={[
													{ value: '', label: $_('wallets.creditCard.paymentWalletDefault') },
													...debitPaymentOptions
												]}
												usePortal
											/>
										{/if}
										<div>
											<label class="field-label" for="acc-balance">
												{$_('wallets.field.balance')}
											</label>
											<MoneyInput id="acc-balance" bind:value={initialBalance} />
											{#if acc.type === 'credit_card'}
												<button
													type="button"
													class="btn-ghost mt-1 text-sm"
													onclick={applyLimitToBalance}
												>
													{$_('wallets.creditCard.limitButton')}
												</button>
											{/if}
										</div>
									</div>
									<div class="flex gap-2">
										<button type="submit" class="btn-primary" disabled={saving}>
											{saving ? $_('common.loading') : $_('common.save')}
										</button>
										<button type="button" class="btn-ghost" onclick={() => (editing = false)}>
											{$_('common.cancel')}
										</button>
									</div>
								</form>
							{:else}
								<div class="flex items-start justify-between gap-2">
									<div class="min-w-0">
										{#if acc.status === 'archived' || acc.status === 'deleted'}
											<p
												class="mb-3 rounded-xl border px-3 py-2 text-sm"
												style:border-color="color-mix(in srgb, {acc.status === 'deleted'
													? 'var(--danger)'
													: 'var(--warning)'} 40%, var(--border))"
												style:color="var(--text-muted)"
											>
												{acc.status === 'archived'
													? $_('wallets.banner.archived')
													: $_('wallets.banner.deleted')}
											</p>
										{/if}
										<div class="flex flex-wrap items-center gap-2">
											<h1 class="text-2xl font-semibold">{acc.name}</h1>
											{#if acc.scope === 'family'}
												<FamilyBadge />
											{/if}
											{#if acc.is_primary}
												<span
													class="badge badge-success"
													title={$_('wallets.primary.badge')}
													aria-label={$_('wallets.primary.badge')}
													>{$_('wallets.primary.short')}</span
												>
											{/if}
										</div>
										{#if acc.original_owner?.display_name}
											<p class="mt-1 text-sm" style:color="var(--text-muted)">
												{$_('wallets.originalOwner', {
													values: { name: acc.original_owner.display_name }
												})}
											</p>
										{/if}
										<p class="mt-1 text-3xl font-semibold tabular-nums">
											<MoneyDisplay
												value={accBalance?.balance_display ?? acc.balance_display}
												currency={acc.currency}
												class=""
											/>
										</p>
										{#if acc.credit_limit_display}
											<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
												{$_('wallets.field.creditLimit')}:
												<MoneyDisplay
													value={acc.credit_limit_display}
													currency={acc.currency}
													class=""
												/>
											</p>
										{/if}
										{#if acc.type === 'bank' && isFeatureEnabled('balance_maintenance', $featureFlags)}
											{@const autoTopupSource = resolveAutoTopupSourceName(acc, allWallets)}
											{#if autoTopupSource}
												<p class="mt-1 text-sm" style:color="var(--text-muted)">
													{$_('wallets.autoTopup.status', {
														values: { source: autoTopupSource }
													})}
												</p>
											{/if}
										{/if}
										{#if accBalance ? accBalance.forecast_balance !== accBalance.balance : false}
											<p class="mt-1 text-sm tabular-nums" style:color="var(--text-muted)">
												{$_(forecastWithLabelKey(accBalance ?? {}))}:
												<MoneyDisplay
													value={accBalance?.forecast_display ?? acc.balance_display}
													currency={acc.currency}
													class=""
												/>
											</p>
										{/if}
									</div>
									{#if acc.status === 'active'}
										<div class="flex shrink-0 items-center gap-1">
											<div class="hidden items-center gap-1 md:flex">
												<NewTransactionButtons
													onincome={acc.type === 'deposit'
														? undefined
														: () => openNewTransaction('income')}
													onexpense={acc.type === 'deposit'
														? undefined
														: () => openNewTransaction('expense')}
													onreceipt={receiptScannerActive && acc.type !== 'deposit'
														? openReceiptImport
														: undefined}
													ontransfer={openTransfer}
												/>
											</div>
											<div class="md:hidden">
												<RowActionsMenu actions={walletActions(true)} />
											</div>
											<div class="hidden md:block">
												<RowActionsMenu actions={walletActions(false)} />
											</div>
										</div>
									{/if}
								</div>
							{/if}
						</div>
					</div>
				</div>

				{#if acc?.type === 'deposit' && acc.deposit}
					<div class="card space-y-2">
						<p class="text-sm" style:color="var(--text-muted)">
							{$_('wallets.deposit.openedOn')}: {formatCalendarDateForDisplay(
								acc.deposit.opened_on
							)}
						</p>
						{#if acc.deposit.target_amount}
							<p>
								{$_('wallets.deposit.progress')}: {Math.round(acc.deposit.progress_percent ?? 0)}%
							</p>
							<p>
								{$_('wallets.deposit.remaining')}:
								<MoneyDisplay cents={acc.deposit.remaining ?? 0} currency={acc.currency} />
							</p>
						{/if}
						{#if acc.deposit.target_date}
							<p>
								{$_('wallets.deposit.targetDate')}: {formatCalendarDateForDisplay(
									acc.deposit.target_date
								)}
							</p>
						{/if}
						{#if acc.deposit.interest_rate}
							<p>
								{$_('wallets.deposit.rateDisplay', {
									values: { rate: acc.deposit.interest_rate }
								})}
								{#if acc.deposit.interest_period}
									· {$_(depositPeriodLabelKey(acc.deposit.interest_period))}
								{/if}
							</p>
							{#if rateHistory.length > 0}
								<p class="text-sm" style:color="var(--text-muted)">
									{$_('wallets.deposit.history')}
								</p>
								<ul class="text-sm">
									{#each rateHistory as row, i (i)}
										<li>
											{formatCalendarDateForDisplay(row.effective_from)}: {row.interest_rate}% ·
											{$_(depositPeriodLabelKey(row.interest_period))}
										</li>
									{/each}
								</ul>
							{/if}
							<p>
								{$_('wallets.deposit.interestReceived')}:
								<MoneyDisplay cents={acc.deposit.interest_received ?? 0} currency={acc.currency} />
							</p>
							<button type="button" class="btn-primary" onclick={() => (interestDialogOpen = true)}>
								{$_('wallets.deposit.addInterest')}
							</button>
						{/if}
					</div>
				{/if}

				<div class="relative space-y-3">
					<GroupHeading title={$_('wallets.detail.transactions', { values: { count: txTotal } })} />
					<TransactionFilters
						bind:fromLocal
						bind:toLocal
						walletId=""
						wallets={[]}
						{categories}
						{shops}
						{tags}
						showWallet={false}
						expandSearchToEnd={true}
						onreset={resetFilters}
						bind:type={typeFilter}
						bind:categoryId={categoryFilter}
						bind:kind={kindFilter}
						bind:search={searchFilter}
						bind:shopId={merchantFilter}
						bind:tagId={tagFilter}
					/>

					<TransactionContextStats params={walletStatsContextParams()} transactionCount={txTotal} />

					<div class:opacity-60={filterLoading} class="card overflow-x-auto p-0 sm:p-0">
						<TransactionList
							transactions={visibleTx}
							siblings={transactions}
							{tz}
							emptyMessage={$_('transactions.empty')}
							showDescription
							showAmountSign
							singleWallet
							showEdit={!walletTxReadOnly}
							showDelete={!walletTxReadOnly}
							onrepeat={openRepeat}
							onsaveAsTemplate={(tx) => void saveAsTemplate(tx)}
							onmakeRecurring={openMakeRecurring}
							onmakeSubscription={openMakeSubscription}
							onattachSubscription={openAttachSubscription}
							onattachCredit={walletTxReadOnly ? undefined : openAttachCredit}
							onattachReceipt={walletTxReadOnly ? undefined : openAttachReceipt}
							onreceiptChanged={walletTxReadOnly ? undefined : onReceiptChanged}
							onchanged={walletTxReadOnly
								? undefined
								: () => {
										void load({ background: true });
										void loadTransactions({ background: true });
									}}
							onedit={walletTxReadOnly ? undefined : openEdit}
							ondelete={walletTxReadOnly ? undefined : (tx) => void removeTx(tx)}
						/>
					</div>
					{#if filterLoading}
						<p
							class="absolute inset-0 flex items-center justify-center text-sm"
							style:color="var(--text-muted)"
						>
							{$_('common.loading')}
						</p>
					{/if}
				</div>
				<TransactionPagination
					page={txPage}
					limit={txLimit}
					total={txTotal}
					onchange={onPageChange}
				/>
			{/if}
		</PageLoadGate>
	</div>
</PullToRefresh>
{#if acc?.type === 'deposit' && acc.deposit}
	<DepositInterestDialog
		open={interestDialogOpen}
		walletId={acc.id}
		openedOn={acc.deposit.opened_on}
		timezone={tz}
		currency={acc.currency ?? $user?.currency ?? 'RUB'}
		onclose={() => (interestDialogOpen = false)}
		onposted={() => load({ background: true })}
	/>
{/if}
