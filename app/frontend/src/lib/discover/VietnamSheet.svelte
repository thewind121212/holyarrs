<script lang="ts">
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import Sheet from '#lib/ui/Sheet.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Icon from '#lib/ui/Icon.svelte';
	import Skeleton from '#lib/ui/Skeleton.svelte';
	import { vietnamAssetUrl, type VietnamDetail, type VietnamFolder, type VietnamItem } from './vietnam.ts';

	let {
		open = $bindable(false),
		item,
		detail,
		loading = false,
		error = '',
		folders = [],
		canSaveServer = false,
		busyWatch = false,
		busySave = false,
		busyBatch = false,
		busyFile = false,
		serverIdx = $bindable(0),
		episodeIdx = $bindable(0),
		folderId = $bindable(0),
		onwatch,
		onsave,
		onbatchsave,
		ondownloadfile,
		onretry
	}: {
		open: boolean;
		item: VietnamItem | null;
		detail: VietnamDetail | null;
		loading?: boolean;
		error?: string;
		folders?: VietnamFolder[];
		canSaveServer?: boolean;
		busyWatch?: boolean;
		busySave?: boolean;
		busyBatch?: boolean;
		busyFile?: boolean;
		serverIdx: number;
		episodeIdx: number;
		folderId: number;
		onwatch: () => void;
		onsave: () => void;
		onbatchsave?: (episodes: number[], all: boolean) => void;
		ondownloadfile: () => void;
		onretry: () => void;
	} = $props();

	let selectMode = $state(false);
	let pickedEps = $state<number[]>([]);

	const shown = $derived(detail ?? item);
	const servers = $derived(detail?.servers ?? []);
	const activeServer = $derived(servers[serverIdx] ?? servers[0] ?? null);
	const episodes = $derived(activeServer?.episodes ?? []);
	const activeEp = $derived(episodes[episodeIdx] ?? episodes[0] ?? null);
	const canStream = $derived(!!activeEp?.has_stream);
	const streamableCount = $derived(episodes.filter((e) => e.has_stream).length);

	$effect(() => {
		void open;
		void serverIdx;
		selectMode = false;
		pickedEps = [];
	});

	function togglePickEp(idx: number) {
		if (pickedEps.includes(idx)) {
			pickedEps = pickedEps.filter((x) => x !== idx);
		} else {
			pickedEps = [...pickedEps, idx].sort((a, b) => a - b);
		}
	}
</script>

<Sheet bind:open title={shown?.name ?? t('discover.vietnam.title')} size="lg">
	{#if shown}
		<div class="vn-sheet">
			<div class="vn-hero">
				{#if shown.poster}
					<img class="vn-poster" src={vietnamAssetUrl(shown.poster)} alt={shown.name} loading="lazy" />
				{:else}
					<div class="vn-poster vn-poster-empty"><Icon name="film" size={28} /></div>
				{/if}
				<div class="vn-meta">
					{#if shown.origin_name && shown.origin_name !== shown.name}
						<p class="vn-origin">{shown.origin_name}</p>
					{/if}
					<div class="vn-tags">
						<span class="vn-tag">{shown.kind === 'show' ? t('discover.vietnam.showKind') : t('discover.vietnam.movieKind')}</span>
						{#if shown.year}<span class="vn-tag">{shown.year}</span>{/if}
						{#if shown.quality}<span class="vn-tag vn-tag-hd">{shown.quality}</span>{/if}
						{#if shown.language}<span class="vn-tag">{shown.language}</span>{/if}
						{#if shown.duration}<span class="vn-tag">{shown.duration}</span>{/if}
						{#if shown.episode_current}<span class="vn-tag">{shown.episode_current}</span>{/if}
					</div>
					{#if detail?.genres?.length}
						<div class="vn-genres">{detail.genres.join(' · ')}</div>
					{/if}
					{#if detail?.description}
						<p class="vn-desc">{detail.description}</p>
					{/if}
					{#if detail?.directors?.length}
						<p class="vn-credits"><strong>{t('discover.vietnam.director')}:</strong> {detail.directors.join(', ')}</p>
					{/if}
					{#if detail?.actors?.length}
						<p class="vn-credits"><strong>{t('discover.vietnam.cast')}:</strong> {detail.actors.slice(0, 8).join(', ')}</p>
					{/if}
				</div>
			</div>

			{#if loading}
				<div class="vn-loading">
					<Skeleton height="36px" width="60%" />
					<Skeleton height="84px" width="100%" />
				</div>
			{:else if error}
				<div class="vn-err" role="alert">
					<span>{error}</span>
					<Button size="sm" onclick={onretry}>{t('discover.vietnam.retry')}</Button>
				</div>
			{:else if servers.length > 0}
				{#if servers.length > 1}
					<div class="vn-block">
						<span class="vn-label">{t('discover.vietnam.servers')}</span>
						<div class="vn-pills">
							{#each servers as srv, i (srv.name + i)}
								<button
									type="button"
									class="vn-pill"
									class:active={serverIdx === i}
									onclick={() => {
										serverIdx = i;
										episodeIdx = 0;
									}}
								>
									{srv.name}
								</button>
							{/each}
						</div>
					</div>
				{/if}

				<div class="vn-block">
					<div class="vn-ep-head">
						<span class="vn-label">{t('discover.vietnam.episodes')} ({episodes.length})</span>
						{#if canSaveServer && folders.length > 0 && streamableCount > 1 && onbatchsave}
							<div class="vn-ep-tools">
								<button
									type="button"
									class="vn-mini-btn"
									class:active={selectMode}
									onclick={() => {
										selectMode = !selectMode;
										pickedEps = [];
									}}
								>
									{selectMode ? t('discover.vietnam.doneSelecting') : t('discover.vietnam.selectEpisodes')}
								</button>
								<button
									type="button"
									class="vn-mini-btn"
									disabled={busyBatch}
									onclick={() => onbatchsave([], true)}
								>
									{t('discover.vietnam.downloadAll', { n: streamableCount })}
								</button>
							</div>
						{/if}
					</div>
					<div class="vn-eps">
						{#each episodes as ep, i (ep.slug + i)}
							<button
								type="button"
								class="vn-ep"
								class:active={selectMode ? pickedEps.includes(i) : episodeIdx === i}
								disabled={!ep.has_stream}
								onclick={() => (selectMode ? togglePickEp(i) : (episodeIdx = i))}
							>
								{ep.name}
							</button>
						{/each}
					</div>
				</div>

				{#if canSaveServer}
					<div class="vn-block">
						<label class="vn-label" for="vn-folder-select">{t('discover.vietnam.folder')}</label>
						{#if folders.length > 0}
							<select id="vn-folder-select" class="vn-select" bind:value={folderId}>
								{#each folders as f (f.id)}
									<option value={f.id}>{f.label || f.path} ({f.path})</option>
								{/each}
							</select>
						{:else}
							<p class="vn-hint">{t('discover.vietnam.noFolder')}</p>
						{/if}
					</div>
				{/if}

				{#if !canStream}
					<p class="vn-hint">{t('discover.vietnam.noStream')}</p>
				{/if}

				<div class="vn-actions">
					{#if selectMode && onbatchsave}
						<Button variant="primary" icon="downloader" disabled={pickedEps.length === 0 || busyBatch} onclick={() => onbatchsave(pickedEps, false)}>
							{busyBatch ? t('discover.vietnam.saving') : t('discover.vietnam.saveSelected', { n: pickedEps.length })}
						</Button>
					{:else}
						<Button variant="primary" icon="play" disabled={!canStream || busyWatch} onclick={onwatch}>
							{busyWatch ? t('discover.vietnam.preparing') : t('discover.vietnam.watch')}
						</Button>
						{#if canSaveServer && folders.length > 0}
							<Button icon="downloader" disabled={!canStream || busySave} onclick={onsave}>
								{busySave ? t('discover.vietnam.saving') : t('discover.vietnam.saveServer')}
							</Button>
						{/if}
						<Button icon="download" disabled={!canStream || busyFile} onclick={ondownloadfile}>
							{busyFile ? t('discover.vietnam.preparing') : t('discover.vietnam.downloadFile')}
						</Button>
					{/if}
				</div>
			{:else}
				<p class="vn-hint">{t('discover.vietnam.noStream')}</p>
			{/if}
		</div>
	{/if}
</Sheet>

<style>
	.vn-sheet {
		display: flex;
		flex-direction: column;
		gap: 16px;
		padding-bottom: env(safe-area-inset-bottom, 0px);
	}
	.vn-hero {
		display: grid;
		grid-template-columns: 120px minmax(0, 1fr);
		gap: 16px;
		align-items: start;
	}
	.vn-poster {
		width: 120px;
		aspect-ratio: 2 / 3;
		object-fit: cover;
		border-radius: 10px;
		background: var(--surface-2);
		border: 1px solid var(--line);
	}
	.vn-poster-empty {
		display: grid;
		place-items: center;
		color: var(--text-muted);
	}
	.vn-meta {
		display: flex;
		flex-direction: column;
		gap: 8px;
		min-width: 0;
	}
	.vn-origin {
		margin: 0;
		color: var(--text-muted);
		font-size: var(--text-sm);
	}
	.vn-tags {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.vn-tag {
		padding: 2px 8px;
		border-radius: 999px;
		background: var(--surface-2);
		border: 1px solid var(--line);
		font-size: var(--text-xs);
		color: var(--text-muted);
	}
	.vn-tag-hd {
		background: color-mix(in srgb, var(--accent-fill) 18%, transparent);
		border-color: color-mix(in srgb, var(--accent-fill) 45%, transparent);
		color: var(--accent-text);
		font-weight: 700;
	}
	.vn-genres {
		font-size: var(--text-xs);
		color: var(--text-muted);
	}
	.vn-desc {
		margin: 0;
		font-size: var(--text-sm);
		line-height: 1.5;
		color: var(--text);
		display: -webkit-box;
		-webkit-line-clamp: 5;
		line-clamp: 5;
		-webkit-box-orient: vertical;
		overflow: hidden;
	}
	.vn-credits {
		margin: 0;
		font-size: var(--text-xs);
		color: var(--text-muted);
	}
	.vn-block {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}
	.vn-label {
		font-size: var(--text-xs);
		font-weight: 600;
		color: var(--text-muted);
		text-transform: uppercase;
		letter-spacing: 0.04em;
	}
	.vn-ep-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 8px;
		flex-wrap: wrap;
	}
	.vn-ep-tools {
		display: flex;
		align-items: center;
		gap: 6px;
		flex-wrap: wrap;
	}
	.vn-mini-btn {
		min-height: 32px;
		padding: 4px 10px;
		border-radius: 999px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		color: var(--text);
		font: 600 var(--text-xs)/1 var(--font-ui);
		cursor: pointer;
	}
	.vn-mini-btn.active {
		background: var(--accent-fill);
		border-color: var(--accent-fill);
		color: var(--text-on-red);
	}
	.vn-mini-btn:disabled {
		opacity: 0.5;
		cursor: not-allowed;
	}
	.vn-pills {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.vn-pill,
	.vn-ep {
		min-height: 38px;
		padding: 6px 12px;
		border-radius: 10px;
		border: 1px solid var(--line);
		background: var(--surface-2);
		color: var(--text);
		font: 500 var(--text-sm)/1.2 var(--font-ui);
		cursor: pointer;
	}
	.vn-pill.active,
	.vn-ep.active {
		background: var(--accent-fill);
		border-color: var(--accent-fill);
		color: var(--text-on-red);
		font-weight: 600;
	}
	.vn-ep:disabled {
		opacity: 0.45;
		cursor: not-allowed;
	}
	.vn-eps {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
		gap: 8px;
		max-height: 190px;
		overflow-y: auto;
		padding-right: 2px;
	}
	.vn-select {
		width: 100%;
		min-height: 42px;
		padding: 8px 12px;
		border-radius: 10px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		color: var(--text);
		font: 500 var(--text-sm)/1.3 var(--font-ui);
	}
	.vn-actions {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		padding-top: 4px;
	}
	.vn-hint {
		margin: 0;
		font-size: var(--text-sm);
		color: var(--text-muted);
	}
	.vn-loading {
		display: flex;
		flex-direction: column;
		gap: 10px;
	}
	.vn-err {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 12px;
		padding: 12px;
		border-radius: 10px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		font-size: var(--text-sm);
	}
	@media (max-width: 639px) {
		.vn-hero {
			grid-template-columns: 92px minmax(0, 1fr);
			gap: 12px;
		}
		.vn-poster {
			width: 92px;
		}
		.vn-pill,
		.vn-ep {
			min-height: 44px;
		}
		.vn-actions {
			flex-direction: column;
		}
		.vn-actions :global(button) {
			width: 100%;
			min-height: 44px;
		}
	}
</style>
