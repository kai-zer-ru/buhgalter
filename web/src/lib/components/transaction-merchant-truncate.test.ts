import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { describe, expect, it } from 'vitest';

const dir = dirname(fileURLToPath(import.meta.url));
const androidDir = join(dir, '../../../../android/ui/src/lib/components');

function expectTruncatedList(list: string, tags: string) {
	expect(list).toContain('w-full max-w-0');
	expect(list).toContain('title={tx.description}');
	expect(list).toContain('flex-wrap');
	expect(tags).toContain('title={name}');
	expect(tags).toContain('max-w-full truncate');
	expect(tags).toContain('flex-wrap');
}

describe('transaction merchant name stays inside the row', () => {
	it('clips the description column on web and Android and keeps tags wrapping', () => {
		expectTruncatedList(
			readFileSync(join(dir, 'TransactionList.svelte'), 'utf8'),
			readFileSync(join(dir, 'TransactionMerchantTags.svelte'), 'utf8')
		);
		expectTruncatedList(
			readFileSync(join(androidDir, 'TransactionList.svelte'), 'utf8'),
			readFileSync(join(androidDir, 'TransactionMerchantTags.svelte'), 'utf8')
		);
	});
});
