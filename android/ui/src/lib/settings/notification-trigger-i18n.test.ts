import { readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';

const dir = dirname(fileURLToPath(import.meta.url));

const TRIGGER_TYPES = [
	'debt_overdue',
	'debt_due_soon',
	'credit_payment',
	'subscription_charge',
	'planned_operation',
	'balance_shortfall',
	'budget_threshold',
	'savings_goal_near',
	'savings_goal_reached',
	'savings_deadline_soon',
	'savings_deadline_passed',
	'auto_topup_disabled',
	'password_reset',
	'user_registration',
	'test'
] as const;

function catalog(lang: 'ru' | 'en'): Record<string, string> {
	return JSON.parse(readFileSync(join(dir, '..', 'i18n', `${lang}.json`), 'utf8')) as Record<
		string,
		string
	>;
}

describe('notification trigger labels', () => {
	it.each(['ru', 'en'] as const)('has a translated label for every trigger in %s', (lang) => {
		const messages = catalog(lang);
		for (const trigger of TRIGGER_TYPES) {
			const key = `settings.notifications.trigger.${trigger}`;
			expect(messages[key], key).toBeTruthy();
			expect(messages[key]).not.toBe(key);
		}
		expect(messages['settings.notifications.triggers.deposit']).toBeTruthy();
		expect(messages['settings.notifications.triggers.deposit_hint']).toBeTruthy();
		expect(messages['settings.notifications.triggers.deposit_days']).toBeTruthy();
	});
});
