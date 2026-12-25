import { describe, expect, it } from 'vitest';
import {
	calendarDateFromPicker,
	depositPeriodLabelKey,
	formatCalendarDateForDisplay,
	pickerValueFromCalendarDate
} from './deposit';

describe('formatCalendarDateForDisplay', () => {
	it('formats a calendar date as dd.MM.yyyy', () => {
		expect(formatCalendarDateForDisplay('2026-12-24')).toBe('24.12.2026');
	});
});

describe('depositPeriodLabelKey', () => {
	it('maps API period codes to i18n keys', () => {
		expect(depositPeriodLabelKey('day')).toBe('wallets.deposit.period.day');
		expect(depositPeriodLabelKey('work_day')).toBe('wallets.deposit.period.work_day');
	});
});

describe('picker calendar dates', () => {
	it('round-trips API dates through the picker value', () => {
		expect(pickerValueFromCalendarDate('2026-01-15')).toBe('2026-01-15T00:00');
		expect(calendarDateFromPicker('2026-01-15T00:00')).toBe('2026-01-15');
	});
});
