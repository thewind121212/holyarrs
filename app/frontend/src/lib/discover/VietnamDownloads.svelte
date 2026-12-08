<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import { formatVietnamBytes, type VietnamDownload } from './vietnam.ts';

	let {
		downloads = [],
		canSaveServer = false,
		onclose,
		onremove
	}: {
		downloads: VietnamDownload[];
		canSaveServer?: boolean;
		onclose: () => void;
		onremove: (id: string) => void;
	} = $props();

	function statusLabel(st: string): string {
		switch (st) {
			case 'queued':
				return t('discover.vietnam.statusQueued');
			case 'downloading':
				return t('discover.vietnam.statusDownloading');
			case 'finished':
				return t('discover.vietnam.statusFinished');
			case 'failed':
				return t('discover.vietnam.statusFailed');
			case 'cancelled':
				return t('discover.vietnam.statusCancelled');
			default:
				return st;
		}
	}
</script>

<section class="vn-downloads" aria-label={t('discover.vietnam.downloadsTitle')}>
	<div class="vn-downloads-head">
		<h2>{t('discover.vietnam.downloadsTitle')}</h2>
		<button type="button" class="vn-close-sm" onclick={onclose} aria-label={t('discover.vietnam.closePlayer')}>
			<Icon name="x" size={16} />
		</button>
	</div>
	{#if downloads.length === 0}
		<p class="vn-downloads-empty">{t('discover.vietnam.noDownloads')}</p>
	{:else}
		<ul class="vn-dl-list">
			{#each downloads as d (d.id)}
				<li class="vn-dl-row">
					<div class="vn-dl-info">
						<div class="vn-dl-top">
							<strong>{d.title}</strong>
							{#if d.episode}<span class="vn-dl-ep">{d.episode}</span>{/if}
							<span class="vn-dl-status" class:ok={d.status === 'finished'} class:fail={d.status === 'failed'}>
								{statusLabel(d.status)}
							</span>
						</div>
						<div class="vn-dl-meta">
							<span>{d.percent}%</span>
							{#if d.segments_total > 0}
								<span>· {d.segments_done}/{d.segments_total}</span>
							{/if}
							{#if d.bytes > 0}
								<span>· {formatVietnamBytes(d.bytes)}</span>
							{/if}
							{#if d.file_path}
								<span class="vn-dl-path">· {d.file_path}</span>
							{/if}
						</div>
						{#if d.status === 'downloading' || d.status === 'queued'}
							<div class="vn-bar"><span style="width: {d.percent}%"></span></div>
						{/if}
						{#if d.error}
							<p class="vn-dl-err">{d.error}</p>
						{/if}
					</div>
					{#if canSaveServer}
						<Button size="sm" onclick={() => onremove(d.id)}>
							{d.status === 'downloading' || d.status === 'queued' ? t('discover.vietnam.cancel') : t('discover.vietnam.remove')}
						</Button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>

<style>
	.vn-downloads {
		display: flex;
		flex-direction: column;
		gap: 10px;
		padding: 14px;
		border-radius: 14px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
	}
	.vn-downloads-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
	}
	.vn-downloads-head h2 {
		margin: 0;
		font-size: var(--text-md);
	}
	.vn-close-sm {
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		border: 0;
		border-radius: 8px;
		background: transparent;
		color: var(--text-muted);
		cursor: pointer;
	}
	.vn-downloads-empty {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-sm);
	}
	.vn-dl-list {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.vn-dl-row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 10px 12px;
		border-radius: 10px;
		border: 1px solid var(--line);
		background: var(--surface-1);
		flex-wrap: wrap;
	}
	.vn-dl-info {
		flex: 1;
		min-width: 200px;
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.vn-dl-top {
		display: flex;
		align-items: center;
		gap: 8px;
		flex-wrap: wrap;
		font-size: var(--text-sm);
	}
	.vn-dl-ep,
	.vn-dl-status {
		padding: 2px 7px;
		border-radius: 999px;
		background: var(--surface-2);
		border: 1px solid var(--line);
		font-size: 11px;
		color: var(--text-muted);
	}
	.vn-dl-status.ok {
		color: var(--ok-text, #22c55e);
	}
	.vn-dl-status.fail {
		color: var(--accent-text);
	}
	.vn-dl-meta {
		display: flex;
		flex-wrap: wrap;
		gap: 4px;
		font-size: var(--text-xs);
		color: var(--text-muted);
	}
	.vn-dl-path {
		word-break: break-all;
	}
	.vn-dl-err {
		margin: 2px 0 0;
		font-size: var(--text-xs);
		color: var(--accent-text);
	}
	.vn-bar {
		height: 6px;
		border-radius: 999px;
		background: var(--surface-2);
		overflow: hidden;
		margin-top: 2px;
	}
	.vn-bar span {
		display: block;
		height: 100%;
		background: var(--accent-fill);
		transition: width 200ms ease;
	}
</style>
