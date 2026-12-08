<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import { formatVietnamTime, vietnamAssetUrl, type VietnamHistoryItem } from './vietnam.ts';

	let {
		items = [],
		onresume,
		onremove
	}: {
		items: VietnamHistoryItem[];
		onresume: (item: VietnamHistoryItem) => void;
		onremove: (item: VietnamHistoryItem) => void;
	} = $props();

	function pct(it: VietnamHistoryItem): number {
		if (!it.duration || it.duration <= 0) return 0;
		return Math.min(100, Math.max(0, Math.round((it.time / it.duration) * 100)));
	}
</script>

{#if items.length > 0}
	<section class="vn-continue" aria-label={t('discover.vietnam.continueWatching')}>
		<h2 class="vn-continue-title">{t('discover.vietnam.continueWatching')}</h2>
		<div class="vn-continue-rail">
			{#each items as item (`${item.source}:${item.slug}`)}
				<div class="vn-cw-card">
					<button type="button" class="vn-cw-main" onclick={() => onresume(item)}>
						<div class="vn-cw-thumb">
							{#if item.poster}
								<img src={vietnamAssetUrl(item.poster)} alt={item.name} loading="lazy" />
							{:else}
								<div class="vn-cw-empty"><Icon name="film" size={22} /></div>
							{/if}
							<span class="vn-cw-play" aria-hidden="true"><Icon name="play" size={18} /></span>
							{#if item.episodeName}
								<span class="vn-cw-ep">{item.episodeName}</span>
							{/if}
							{#if pct(item) > 0}
								<div class="vn-cw-bar"><span style="width: {pct(item)}%"></span></div>
							{/if}
						</div>
						<div class="vn-cw-meta">
							<span class="vn-cw-name">{item.name}</span>
							<span class="vn-cw-time">
								{#if item.duration > 0}
									{formatVietnamTime(item.time)} / {formatVietnamTime(item.duration)}
								{:else}
									{t('discover.vietnam.resume')}
								{/if}
							</span>
						</div>
					</button>
					<button
						type="button"
						class="vn-cw-del"
						aria-label={t('discover.vietnam.remove')}
						onclick={() => onremove(item)}
					>
						<Icon name="x" size={14} />
					</button>
				</div>
			{/each}
		</div>
	</section>
{/if}

<style>
	.vn-continue {
		display: flex;
		flex-direction: column;
		gap: 10px;
		min-width: 0;
	}
	.vn-continue-title {
		margin: 0;
		font-size: var(--text-md);
		font-weight: 600;
	}
	.vn-continue-rail {
		display: flex;
		gap: 12px;
		overflow-x: auto;
		padding-bottom: 4px;
		scrollbar-width: thin;
	}
	.vn-cw-card {
		position: relative;
		flex: 0 0 210px;
		min-width: 0;
	}
	.vn-cw-main {
		width: 100%;
		display: flex;
		flex-direction: column;
		gap: 6px;
		padding: 0;
		border: 0;
		background: transparent;
		color: var(--text);
		text-align: left;
		cursor: pointer;
	}
	.vn-cw-thumb {
		position: relative;
		width: 100%;
		aspect-ratio: 16 / 9;
		border-radius: 10px;
		overflow: hidden;
		background: var(--surface-2);
		border: 1px solid var(--line);
	}
	.vn-cw-thumb img {
		width: 100%;
		height: 100%;
		object-fit: cover;
		display: block;
	}
	.vn-cw-empty {
		width: 100%;
		height: 100%;
		display: grid;
		place-items: center;
		color: var(--text-muted);
	}
	.vn-cw-play {
		position: absolute;
		inset: 50% auto auto 50%;
		transform: translate(-50%, -50%);
		width: 38px;
		height: 38px;
		display: grid;
		place-items: center;
		border-radius: 999px;
		background: rgb(15 17 24 / 0.78);
		color: #fff;
		backdrop-filter: blur(6px);
	}
	.vn-cw-ep {
		position: absolute;
		left: 6px;
		bottom: 8px;
		max-width: calc(100% - 12px);
		padding: 2px 6px;
		border-radius: 6px;
		background: rgb(15 17 24 / 0.82);
		color: #fff;
		font-size: 11px;
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.vn-cw-bar {
		position: absolute;
		left: 0;
		right: 0;
		bottom: 0;
		height: 3px;
		background: rgb(255 255 255 / 0.25);
	}
	.vn-cw-bar span {
		display: block;
		height: 100%;
		background: var(--accent-fill);
	}
	.vn-cw-meta {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
	.vn-cw-name {
		font-size: var(--text-sm);
		font-weight: 600;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.vn-cw-time {
		font-size: var(--text-xs);
		color: var(--text-muted);
	}
	.vn-cw-del {
		position: absolute;
		top: 6px;
		right: 6px;
		width: 28px;
		height: 28px;
		display: grid;
		place-items: center;
		border-radius: 999px;
		border: 0;
		background: rgb(15 17 24 / 0.75);
		color: #fff;
		cursor: pointer;
	}
	@media (max-width: 639px) {
		.vn-cw-card {
			flex: 0 0 185px;
		}
		.vn-cw-del {
			width: 34px;
			height: 34px;
		}
	}
</style>
