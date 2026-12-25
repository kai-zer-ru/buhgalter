<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { resolve } from '$app/paths';
	import { _ } from 'svelte-i18n';
	import {
		ApiError,
		createFamily,
		createFamilyInvite,
		dissolveFamily,
		getFamilyMe,
		kickFamilyMember,
		leaveFamily,
		listFamilyInvites,
		renameFamily,
		revokeFamilyInvite,
		transferFamily,
		type FamilyInvite,
		type FamilyKind,
		type FamilyMe
	} from '$lib/api/client';
	import { formatApiError } from '$lib/api/errors';
	import { confirm } from '$lib/confirm';
	import { formatDisplayDateTime } from '$lib/dates';
	import { gotoReplace } from '$lib/android/form-nav';
	import GroupHeading from '$lib/components/GroupHeading.svelte';
	import EmptyStateCard from '$lib/components/EmptyStateCard.svelte';
	import IconGlyph from '$lib/components/IconGlyph.svelte';
	import ModalShell from '$lib/components/ModalShell.svelte';
	import PageLoadGate from '$lib/components/PageLoadGate.svelte';
	import RowActionsMenu from '$lib/components/RowActionsMenu.svelte';
	import { requireOnline } from '$lib/offline/require-online';
	import { toast } from '$lib/toast';
	import { formatInviteCode } from './invite-code';
	import { dataRefreshTick } from '$lib/offline/sync';
	import { resetCachesAfterMembershipChange } from './membership-cache';
	import { familyKindKey, familyMe, refreshFamilyMe } from './membership';
	import { inviteQrDataUrl } from './qr';

	let loading = $state(true);
	let loadError = $state<string | null>(null);
	let me = $state<FamilyMe>({ family: null });
	let invites = $state<FamilyInvite[]>([]);
	let editingName = $state(false);
	let nameDraft = $state('');
	let savingName = $state(false);
	let creating = $state(false);
	let inviteOpen = $state(false);
	let createdInvite = $state<FamilyInvite | null>(null);
	let qrSrc = $state('');
	let busy = $state(false);

	const isOwner = $derived(me.role === 'owner');
	const kindKey = (base: string) => familyKindKey(base, me.family?.kind);
	const members = $derived(me.members ?? []);
	const otherMembers = $derived(members.filter((m) => m.role !== 'owner'));

	let ready = false;

	async function load(opts: { silent?: boolean } = {}) {
		if (!opts.silent) loading = true;
		loadError = null;
		try {
			me = await getFamilyMe();
			familyMe.set(me);
			if (me.family && me.role === 'owner') {
				invites = await listFamilyInvites();
			} else {
				invites = [];
			}
			// Invite accepted or revoked elsewhere — its QR is no longer valid.
			if (inviteOpen && createdInvite && !invites.some((i) => i.id === createdInvite?.id)) {
				inviteOpen = false;
			}
			if (me.family && !editingName) nameDraft = me.family.name;
		} catch (err) {
			if (opts.silent) toast.fromError(err);
			else loadError = formatApiError(err);
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		void load().then(() => (ready = true));
	});

	// No socket on Android: manual sync / pull-to-refresh / online write bump the tick.
	$effect(() => {
		void $dataRefreshTick;
		if (ready) void load({ silent: true });
	});

	function afterMembershipChange() {
		resetCachesAfterMembershipChange();
		// Home scope tabs and nav labels read familyMe — do not wait for the next sync.
		void refreshFamilyMe().catch(() => {});
	}

	async function onCreate(kind: FamilyKind) {
		if (!requireOnline() || creating) return;
		creating = true;
		try {
			me = await createFamily({ kind });
			afterMembershipChange();
			toast(kind === 'team' ? $_('family.created.team') : $_('family.created'));
			await load();
		} catch (err) {
			toast.error(formatApiError(err));
		} finally {
			creating = false;
		}
	}

	async function saveName() {
		if (!requireOnline()) return;
		const name = nameDraft.trim();
		if (!name || savingName) return;
		savingName = true;
		try {
			me = await renameFamily(name);
			toast($_('family.renamed'));
			editingName = false;
		} catch (err) {
			toast.error(formatApiError(err));
		} finally {
			savingName = false;
		}
	}

	async function showInvite(invite: FamilyInvite) {
		createdInvite = invite;
		qrSrc = invite.url ? await inviteQrDataUrl(invite.url) : '';
		inviteOpen = true;
	}

	async function onCreateInvite() {
		if (!requireOnline() || busy) return;
		busy = true;
		try {
			const invite = await createFamilyInvite();
			await showInvite(invite);
			toast($_('family.invite.created'));
			invites = await listFamilyInvites();
		} catch (err) {
			toast.error(formatApiError(err));
		} finally {
			busy = false;
		}
	}

	async function copyText(value: string) {
		try {
			await navigator.clipboard.writeText(value);
			toast($_('family.copied'));
		} catch {
			toast.error($_('common.error'));
		}
	}

	async function shareInvite() {
		if (!createdInvite) return;
		const payload = {
			title: $_('family.invite.title'),
			text: formatInviteCode(createdInvite.code),
			url: createdInvite.url ?? formatInviteCode(createdInvite.code)
		};
		try {
			if (navigator.share) {
				await navigator.share(payload);
			} else {
				await copyText(createdInvite.url ?? formatInviteCode(createdInvite.code));
			}
		} catch {
			/* user cancelled share */
		}
	}

	async function onRevoke(id: string) {
		if (!requireOnline() || busy) return;
		busy = true;
		try {
			await revokeFamilyInvite(id);
			toast($_('family.invite.revoked'));
			invites = await listFamilyInvites();
		} catch (err) {
			toast.error(formatApiError(err));
		} finally {
			busy = false;
		}
	}

	async function onKick(userId: string, displayName: string) {
		if (!requireOnline()) return;
		const ok = await confirm({
			message: $_(kindKey('family.kick.confirm'), { values: { name: displayName } }),
			confirmLabel: $_('family.kick'),
			danger: true
		});
		if (!ok) return;
		try {
			await kickFamilyMember(userId);
			afterMembershipChange();
			toast($_('family.kicked'));
			await load();
		} catch (err) {
			toast.error(formatApiError(err));
		}
	}

	async function onTransfer(userId: string, displayName: string) {
		if (!requireOnline()) return;
		const ok = await confirm({
			message: $_('family.transfer.confirm', { values: { name: displayName } }),
			confirmLabel: $_('family.transfer')
		});
		if (!ok) return;
		try {
			me = await transferFamily(userId);
			afterMembershipChange();
			toast($_('family.transferred'));
			await load();
		} catch (err) {
			toast.error(formatApiError(err));
		}
	}

	async function onLeave() {
		if (!requireOnline()) return;
		const ok = await confirm({
			message: $_(kindKey('family.leave.confirm')),
			confirmLabel: $_(kindKey('family.leave')),
			danger: true
		});
		if (!ok) return;
		try {
			await leaveFamily();
			familyMe.set({ family: null });
			afterMembershipChange();
			toast($_(kindKey('family.left')));
			await gotoReplace('/');
		} catch (err) {
			toast.error(formatApiError(err));
		}
	}

	async function onDissolve() {
		if (!requireOnline()) return;
		const first = await confirm({
			message: $_(kindKey('family.dissolve.confirm')),
			confirmLabel: $_(kindKey('family.dissolve')),
			danger: true
		});
		if (!first) return;
		let confirmMembers = false;
		if (otherMembers.length > 0) {
			const second = await confirm({
				message: $_(kindKey('family.dissolve.confirmMembers'), {
					values: { count: String(otherMembers.length) }
				}),
				confirmLabel: $_(kindKey('family.dissolve')),
				danger: true
			});
			if (!second) return;
			confirmMembers = true;
		}
		try {
			await dissolveFamily(confirmMembers);
			familyMe.set({ family: null });
			afterMembershipChange();
			toast($_(kindKey('family.dissolved')));
			await gotoReplace('/');
		} catch (err) {
			if (err instanceof ApiError && err.code === 'ERR_FAMILY_HAS_MEMBERS') {
				toast.error(formatApiError(err));
				return;
			}
			toast.error(formatApiError(err));
		}
	}

	function inviteUntil(iso: string): string {
		const d = new Date(iso);
		if (Number.isNaN(d.getTime())) return iso;
		return formatDisplayDateTime(d);
	}
</script>

<PageLoadGate {loading} error={loadError} onretry={() => void load()}>
	{#if !me.family}
		<EmptyStateCard message={$_('family.empty')}>
			<div class="flex flex-wrap justify-center gap-2">
				<button
					type="button"
					class="btn-primary"
					data-testid="family-create-family"
					disabled={creating}
					onclick={() => void onCreate('family')}
				>
					{creating ? $_('common.loading') : $_('family.create.family')}
				</button>
				<button
					type="button"
					class="btn-primary"
					data-testid="family-create-team"
					disabled={creating}
					onclick={() => void onCreate('team')}
				>
					{creating ? $_('common.loading') : $_('family.create.team')}
				</button>
				<button
					type="button"
					class="btn-ghost"
					data-testid="family-accept-link"
					onclick={() => void goto(resolve('/settings/family/accept'))}
				>
					{$_('family.accept')}
				</button>
			</div>
		</EmptyStateCard>
	{:else}
		<div class="space-y-8">
			<div class="card">
				{#if editingName && isOwner}
					<form
						class="flex flex-wrap items-end gap-2"
						onsubmit={(e) => {
							e.preventDefault();
							void saveName();
						}}
					>
						<label class="min-w-48 flex-1 space-y-1">
							<span class="field-label">{$_('family.name')}</span>
							<input class="input w-full" bind:value={nameDraft} maxlength="64" required />
						</label>
						<button type="button" class="btn-ghost" onclick={() => (editingName = false)}>
							{$_('common.cancel')}
						</button>
						<button type="submit" class="btn-primary" disabled={savingName}>
							{$_('common.save')}
						</button>
					</form>
				{:else}
					<div class="flex items-center gap-4">
						<span class="family-glyph" aria-hidden="true">
							<IconGlyph icon="share" class="h-6 w-6" />
						</span>
						<div class="min-w-0 flex-1">
							<div class="flex flex-wrap items-center gap-2">
								<h2 class="truncate text-xl font-semibold">{me.family.name}</h2>
								<span class="badge badge-success">{$_(kindKey('family.badge'))}</span>
							</div>
							<p class="text-sm" style:color="var(--text-muted)">
								{$_('family.summary', { values: { count: members.length } })}
							</p>
						</div>
						{#if isOwner}
							<button type="button" class="btn-ghost shrink-0" onclick={() => (editingName = true)}>
								{$_('common.edit')}
							</button>
						{/if}
					</div>
				{/if}
			</div>

			<section class="space-y-3">
				<GroupHeading
					title={$_('family.members.title', { values: { count: members.length } })}
				/>
				<ul class="card list-divided p-0 sm:p-0">
					{#each members as member (member.user_id)}
						<li
							class="flex items-center gap-3 py-2 pr-1.5 pl-3 sm:pr-2 sm:pl-4"
							data-testid="family-member-row"
						>
							<span class="member-avatar" aria-hidden="true"
								>{(member.display_name || member.login).slice(0, 1).toUpperCase()}</span
							>
							<div class="min-w-0 flex-1">
								<div class="flex flex-wrap items-center gap-2">
									<span class="truncate font-medium">{member.display_name}</span>
									{#if member.role === 'owner'}
										<span class="badge badge-success">{$_('family.owner')}</span>
									{/if}
								</div>
								<p class="truncate text-xs" style:color="var(--text-muted)">{member.login}</p>
							</div>
							{#if isOwner && member.role === 'member'}
								<RowActionsMenu
									actions={[
										{
											icon: 'edit',
											label: $_('family.transfer'),
											onclick: () => void onTransfer(member.user_id, member.display_name)
										},
										{
											icon: 'delete',
											label: $_('family.kick'),
											variant: 'danger',
											onclick: () => void onKick(member.user_id, member.display_name)
										}
									]}
								/>
							{:else}
								<span class="min-h-11" aria-hidden="true"></span>
							{/if}
						</li>
					{/each}
				</ul>
			</section>

			{#if isOwner}
				<section class="space-y-3">
					<div class="flex flex-wrap items-end justify-between gap-3">
						<GroupHeading
							title={$_('family.invites.title', { values: { count: invites.length } })}
						/>
						<button
							type="button"
							class="btn-primary"
							data-testid="family-invite-create"
							disabled={busy}
							onclick={() => void onCreateInvite()}
						>
							{$_('family.invite.create')}
						</button>
					</div>
					<ul class="card list-divided p-0 sm:p-0">
						{#if invites.length === 0}
							<li class="px-4 py-6 text-center text-sm" style:color="var(--text-muted)">
								{$_('family.invite.empty')}
							</li>
						{/if}
						{#each invites as invite (invite.id)}
							<li
								class="flex items-center gap-3 py-2 pr-1.5 pl-3 sm:pr-2 sm:pl-4"
								data-testid="family-invite-row"
							>
								<button
									type="button"
									class="invite-qr"
									aria-label={$_('family.invite.showQr')}
									onclick={() => void showInvite(invite)}
								>
									<IconGlyph icon="qr" class="h-5 w-5" />
								</button>
								<div class="min-w-0 flex-1">
									<p
										class="font-mono text-base font-semibold tracking-wider"
										data-testid="family-invite-code"
									>
										{formatInviteCode(invite.code)}
									</p>
									<p class="text-xs" style:color="var(--text-muted)">
										{$_('family.invite.until', {
											values: { date: inviteUntil(invite.expires_at) }
										})}
									</p>
								</div>
								<RowActionsMenu
									actions={[
										{
											icon: 'qr',
											label: $_('family.invite.showQr'),
											onclick: () => void showInvite(invite)
										},
										{
											icon: 'delete',
											label: $_('family.invite.revoke'),
											variant: 'danger',
											onclick: () => void onRevoke(invite.id)
										}
									]}
								/>
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			<section class="space-y-3">
				<GroupHeading title={$_('settings.profile.section.danger')} />
				<div
					class="card flex flex-wrap items-center justify-between gap-3"
					style:border-color="color-mix(in srgb, var(--danger) 40%, var(--border))"
				>
					<p class="min-w-0 flex-1 text-sm" style:color="var(--text-muted)">
						{#if isOwner}
							{otherMembers.length > 0
								? $_('family.ownerCannotLeave')
								: $_(kindKey('family.dissolve.hint'))}
						{:else}
							{$_(kindKey('family.leave.hint'))}
						{/if}
					</p>
					{#if isOwner}
						<button type="button" class="btn-danger" onclick={() => void onDissolve()}>
							{$_(kindKey('family.dissolve'))}
						</button>
					{:else}
						<button type="button" class="btn-danger" onclick={() => void onLeave()}>
							{$_(kindKey('family.leave'))}
						</button>
					{/if}
				</div>
			</section>
		</div>
	{/if}
</PageLoadGate>

<ModalShell
	bind:open={inviteOpen}
	title={$_('family.invite.title')}
	onclose={() => (inviteOpen = false)}
>
	{#if createdInvite}
		{@const invite = createdInvite}
		<div class="space-y-4 text-center">
			<p class="font-mono text-2xl tracking-wide" data-testid="family-invite-dialog-code">
				{formatInviteCode(invite.code)}
			</p>
			{#if qrSrc}
				<img class="mx-auto" src={qrSrc} alt={$_('family.invite.qr')} width="240" height="240" />
			{/if}
			<p class="text-sm" style:color="var(--text-muted)">
				{$_('family.invite.until', { values: { date: inviteUntil(invite.expires_at) } })}
			</p>
			<div class="flex flex-wrap justify-center gap-2">
				<button
					type="button"
					class="btn-primary"
					onclick={() => void copyText(formatInviteCode(invite.code))}
				>
					{$_('family.invite.copyCode')}
				</button>
				{#if invite.url}
					<button type="button" class="btn-ghost" onclick={() => void copyText(invite.url ?? '')}>
						{$_('family.invite.copyLink')}
					</button>
				{/if}
				<button type="button" class="btn-ghost" onclick={() => void shareInvite()}>
					{$_('family.invite.share')}
				</button>
			</div>
		</div>
	{/if}
	{#snippet footer()}
		<button type="button" class="btn-ghost" onclick={() => (inviteOpen = false)}>
			{$_('common.close')}
		</button>
	{/snippet}
</ModalShell>

<style>
	.family-glyph,
	.member-avatar,
	.invite-qr {
		display: inline-flex;
		flex-shrink: 0;
		align-items: center;
		justify-content: center;
		border-radius: 0.75rem;
		color: var(--primary);
		background-color: color-mix(in srgb, var(--primary) 12%, transparent);
	}

	.family-glyph {
		height: 3rem;
		width: 3rem;
	}

	.member-avatar,
	.invite-qr {
		height: 2.5rem;
		width: 2.5rem;
		font-weight: 600;
	}

	.member-avatar {
		border-radius: 9999px;
	}
</style>
