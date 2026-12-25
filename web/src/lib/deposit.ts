/** Calendar date `YYYY-MM-DD` → `dd.MM.yyyy`. */
export function formatCalendarDateForDisplay(value: string): string {
	const match = value.match(/^(\d{4})-(\d{2})-(\d{2})/);
	return match ? `${match[3]}.${match[2]}.${match[1]}` : value;
}

const PERIODS = new Set(['day', 'work_day', 'week', 'month', 'year']);

/** i18n key for a deposit capitalization step. */
export function depositPeriodLabelKey(period: string): string {
	return PERIODS.has(period) ? `wallets.deposit.period.${period}` : 'wallets.deposit.period';
}

/** DateTimePicker value → API `YYYY-MM-DD`. */
export function calendarDateFromPicker(value: string): string {
	return value.slice(0, 10);
}

/** API `YYYY-MM-DD` → DateTimePicker date-only value. */
export function pickerValueFromCalendarDate(value: string): string {
	const day = value.slice(0, 10);
	return day ? `${day}T00:00` : '';
}
