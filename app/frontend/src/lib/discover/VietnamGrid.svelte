<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Button from '#lib/ui/Button.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Skeleton from '#lib/ui/Skeleton.svelte';
	import { vietnamAssetUrl, type VietnamCatalog, type VietnamItem } from './vietnam.ts';

	let {
		catalog,
		loading = false,
		error = '',
		onpick,
		onretry,
		onpage
	}: {
		catalog: VietnamCatalog | null;
		loading?: boolean;
		error?: string;
		onpick: (item: VietnamItem) => void;
		onretry: () => void;
		onpage: (page: number) => void;
	} = $props();
</script>

{#if loading}
	<div class="vn-grid" aria-busy="true">
		{#each Array.from({ length: 12 }, (_, i) => i) as i (i)}
			<div class="vn-sk">
				<Skeleton height="auto" width="100%" />
			</div>
		{/each}
	</div>
{:else if error}
	<LoadError hasData={false} message={error} {onretry} />
{:else if !catalog || catalog.items.length === 0}
	<EmptyState icon="film" title={t('discover.vietnam.empty')} />
{:else}
	<div class="vn-grid">
		{#each catalog.items as item (`${item.source}:${item.slug}`)}
			<button type="button" class="vn-card" onclick={() => onpick(item)}>
				<div class="vn-art">
					{#if item.poster}
						<img src={vietnamAssetUrl(item.poster)} alt={item.name} loading="lazy" decoding="async" />
					{:else}
						<div class="vn-no-art"><Icon name="film" size={28} /></div>
					{/if}
					{#if item.quality}
						<span class="vn-badge-q">{item.quality}</span>
					{/if}
					{#if item.episode_current}
						<span class="vn-badge-ep">{item.episode_current}</span>
					{/if}
				</div>
				<div class="vn-card-body">
					<span class="vn-name">{item.name}</span>
					<span class="vn-meta-line">
						{#if item.year}{item.year}{/if}
						{#if item.year && item.language} · {/if}
						{#if item.language}{item.language}{/if}
					</span>
				</div>
			</button>
		{/each}
	</div>

	{#if catalog.total_pages > 1}
		<nav class="vn-pager" aria-label={t('discover.vietnam.pageOf', { page: catalog.page, total: catalog.total_pages })}>
			<Button size="sm" icon="chevronLeft" disabled={catalog.page <= 1} onclick={() => onpage(catalog.page - 1)}>
				{t('discover.vietnam.prev')}
			</Button>
			<span class="vn-page-num">{t('discover.vietnam.pageOf', { page: catalog.page, total: catalog.total_pages })}</span>
			<Button size="sm" icon="chevronRight" disabled={catalog.page >= catalog.total_pages} onclick={() => onpage(catalog.page + 1)}>
				{t('discover.vietnam.next')}
			</Button>
		</nav>
	{/if}
{/if}

<style>
	.vn-grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
		gap: 16px;
		min-width: 0;
	}
	.vn-sk {
		aspect-ratio: 2 / 3;
		border-radius: 12px;
		overflow: hidden;
	}
	.vn-sk :global(.sk) {
		height: 100%;
	}
	.vn-card {
		display: flex;
		flex-direction: column;
		gap: 8px;
		padding: 0;
		border: 0;
		background: transparent;
		color: var(--text);
		text-align: left;
		cursor: pointer;
		min-width: 0;
	}
	.vn-card:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: 4px;
		border-radius: 12px;
	}
	.vn-art {
		position: relative;
		width: 100%;
		aspect-ratio: 2 / 3;
		border-radius: 12px;
		overflow: hidden;
		background: var(--surface-2);
		border: 1px solid var(--line);
	}
	.vn-art img {
		width: 100%;
		height: 100%;
		object-fit: cover;
		display: block;
		transition: transform 220ms var(--ease-out);
	}
	.vn-card:hover .vn-art img {
		transform: scale(1.03);
	}
	.vn-no-art {
		width: 100%;
		height: 100%;
		display: grid;
		place-items: center;
		color: var(--text-muted);
	}
	.vn-badge-q,
	.vn-badge-ep {
		position: absolute;
		padding: 2px 7px;
		border-radius: 7px;
		font-size: 11px;
		font-weight: 700;
		line-height: 1.3;
		backdrop-filter: blur(8px);
	}
	.vn-badge-q {
		top: 8px;
		left: 8px;
		background: color-mix(in srgb, var(--accent-fill) 92%, #000);
		color: var(--text-on-red);
	}
	.vn-badge-ep {
		right: 8px;
		bottom: 8px;
		max-width: calc(100% - 16px);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		background: rgb(15 17 24 / 0.84);
		color: #fff;
	}
	.vn-card-body {
		display: flex;
		flex-direction: column;
		gap: 2px;
		min-width: 0;
	}
	.vn-name {
		font-size: var(--text-sm);
		font-weight: 600;
		line-height: 1.3;
		display: -webkit-box;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		-webkit-box-orient: vertical;
		overflow: hidden;
	}
	.vn-meta-line {
		font-size: var(--text-xs);
		color: var(--text-muted);
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.vn-pager {
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 12px;
		padding: 8px 0 4px;
	}
	.vn-page-num {
		font-size: var(--text-sm);
		color: var(--text-muted);
	}
	@media (max-width: 639px) {
		.vn-grid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			gap: 12px;
		}
		.vn-pager :global(button) {
			min-height: 44px;
		}
	}
</style>
