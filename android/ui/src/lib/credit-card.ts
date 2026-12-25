import type { Wallet } from '$lib/api/client';

export const COMMISSION_USAGE_COMMENT = 'Комиссия за использование карты';

export function isCreditCard(acc: Pick<Wallet, 'type'>): boolean {
	return acc.type === 'credit_card';
}

export function debitWallets(wallets: Wallet[]): Wallet[] {
	return wallets.filter((a) => a.status === 'active' && a.type !== 'credit_card');
}

export function resolvePaymentWalletId(card: Wallet, wallets: Wallet[]): string | undefined {
	if (card.payment_wallet_id) {
		const linked = wallets.find((a) => a.id === card.payment_wallet_id && a.status === 'active');
		if (linked && linked.type !== 'credit_card') return linked.id;
	}
	const primary = wallets.find(
		(a) => a.is_primary && a.status === 'active' && a.type !== 'credit_card'
	);
	if (primary) return primary.id;
	return debitWallets(wallets)[0]?.id;
}

export function isCreditCardFullyPaid(
	acc: Pick<Wallet, 'type' | 'balance' | 'credit_limit'>
): boolean {
	if (!isCreditCard(acc)) return true;
	if (acc.credit_limit == null) return false;
	return acc.balance >= acc.credit_limit;
}

export function maxCreditCardPaymentKopecks(card: Wallet): number | null {
	if (!isCreditCard(card) || card.credit_limit == null) return null;
	return Math.max(0, card.credit_limit - card.balance);
}

export function creditCardExpenseWarning(balanceKopecks: number, amountKopecks: number): boolean {
	return balanceKopecks - amountKopecks < 0;
}
