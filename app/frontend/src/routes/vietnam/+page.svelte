<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { message } from '#lib/core/api.ts';
	import { session } from '#lib/core/session.svelte.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Button from '#lib/ui/Button.svelte';
	import EmptyState from '#lib/ui/EmptyState.svelte';
	import LoadError from '#lib/ui/LoadError.svelte';
	import Skeleton from '#lib/ui/Skeleton.svelte';
	import {
		deleteVietnamDownload,
		fetchVietnamCatalog,
		fetchVietnamDetail,
		fetchVietnamDownloads,
		startVietnamDownload,
		startVietnamStream,
		vietnamAssetUrl,
		VietnamDownloads,
		VietnamPlayer,
		VietnamSheet,
		type VietnamCatalog,
		type VietnamCategory,
		type VietnamDetail,
		type VietnamDownload,
		type VietnamFolder,
		type VietnamItem,
		type VietnamSource,
		type VietnamStreamSession
	} from '#lib/discover/index.ts';

	const canSaveServer = $derived(session.can('manage_library'));

	let source = $state<VietnamSource>('auto');
	let category = $state<VietnamCategory>('theater');
	let year = $state<number>(0);
	let searchInput = $state('');
	let activeQuery = $state('');
	let pageNum = $state(1);

	let catalog = $state<VietnamCatalog | null>(null);
	let loading = $state(true);
	let loadErr = $state('');
	let catalogAbort: AbortController | null = null;

	let downloadsOpen = $state(false);
	let downloads = $state<VietnamDownload[]>([]);
	let folders = $state<VietnamFolder[]>([]);
	const activeDownloads = $derived(downloads.filter((d) => d.status === 'queued' || d.status === 'downloading').length);

	let sheetOpen = $state(false);
	let pickedItem = $state<VietnamItem | null>(null);
	let detail = $state<VietnamDetail | null>(null);
	let detailLoading = $state(false);
	let detailErr = $state('');
	let serverIdx = $state(0);
	let episodeIdx = $state(0);
	let folderId = $state(0);
	let busyWatch = $state(false);
	let busySave = $state(false);
	let busyFile = $state(false);

	let playerSession = $state<VietnamStreamSession | null>(null);

	const categories: { id: VietnamCategory; key: string }[] = [
		{ id: 'theater', key: 'discover.vietnam.catTheater' },
		{ id: 'shows', key: 'discover.vietnam.catShows' },
		{ id: 'movies', key: 'discover.vietnam.catMovies' },
		{ id: 'all', key: 'discover.vietnam.catAll' },
		{ id: 'latest', key: 'discover.vietnam.catLatest' }
	];

	const years = [0, 2026, 2025, 2024, 2023];

	const sources: { id: VietnamSource; key: string }[] = [
		{ id: 'auto', key: 'discover.vietnam.sourceAuto' },
		{ id: 'kkphim', key: 'discover.vietnam.sourceKKPhim' },
		{ id: 'nguonc', key: 'discover.vietnam.sourceNguonC' }
	];

	async function loadCatalog() {
		catalogAbort?.abort();
		const ctrl = new AbortController();
		catalogAbort = ctrl;
		loading = true;
		loadErr = '';
		try {
			catalog = await fetchVietnamCatalog({ source, category, q: activeQuery, year: year || undefined, page: pageNum }, ctrl.signal);
		} catch (e) {
			if (ctrl.signal.aborted) return;
			loadErr = message(e) || t('discover.vietnam.loadError');
		} finally {
			if (!ctrl.signal.aborted) loading = false;
		}
	}

	async function loadDownloads() {
		try {
			const res = await fetchVietnamDownloads();
			downloads = res.downloads ?? [];
			folders = res.folders ?? [];
			if (folderId === 0 && folders.length > 0) {
				folderId = folders[0].id;
			}
		} catch {
			// Keep existing download state if a background poll misses.
		}
	}

	function pickCategory(next: VietnamCategory) {
		category = next;
		activeQuery = '';
		searchInput = '';
		pageNum = 1;
		void loadCatalog();
	}

	function pickSource(next: VietnamSource) {
		source = next;
		pageNum = 1;
		void loadCatalog();
	}

	function pickYear(next: number) {
		year = next;
		pageNum = 1;
		void loadCatalog();
	}

	function submitSearch(e: SubmitEvent) {
		e.preventDefault();
		activeQuery = searchInput.trim();
		pageNum = 1;
		void loadCatalog();
	}

	function clearSearch() {
		searchInput = '';
		if (activeQuery !== '') {
			activeQuery = '';
			pageNum = 1;
			void loadCatalog();
		}
	}

	function goPage(next: number) {
		if (next < 1 || (catalog && next > catalog.total_pages)) return;
		pageNum = next;
		void loadCatalog();
		window.scrollTo({ top: 0, behavior: 'smooth' });
	}

	async function openItem(item: VietnamItem) {
		pickedItem = item;
		detail = null;
		detailErr = '';
		serverIdx = 0;
		episodeIdx = 0;
		sheetOpen = true;
		if (folders.length > 0) {
			const match = folders.find((f) => f.kind === item.kind);
			folderId = match ? match.id : folders[0].id;
		}
		await loadDetail(item);
	}

	async function loadDetail(item: VietnamItem) {
		detailLoading = true;
		detailErr = '';
		try {
			detail = await fetchVietnamDetail(item.source || 'kkphim', item.slug);
		} catch (e) {
			detailErr = message(e) || t('discover.vietnam.loadError');
		} finally {
			detailLoading = false;
		}
	}

	async function watchSelected() {
		const target = detail ?? pickedItem;
		if (!target) return;
		busyWatch = true;
		try {
			const s = await startVietnamStream({
				source: target.source || 'kkphim',
				slug: target.slug,
				server: serverIdx,
				episode: episodeIdx
			});
			sheetOpen = false;
			playerSession = s;
		} catch (e) {
			toasts.push(message(e) || t('discover.vietnam.noStream'), 'fail');
		} finally {
			busyWatch = false;
		}
	}

	async function downloadFileSelected() {
		const target = detail ?? pickedItem;
		if (!target) return;
		busyFile = true;
		try {
			const s = await startVietnamStream({
				source: target.source || 'kkphim',
				slug: target.slug,
				server: serverIdx,
				episode: episodeIdx
			});
			const a = document.createElement('a');
			a.href = vietnamAssetUrl(s.download_url);
			a.download = s.filename;
			document.body.appendChild(a);
			a.click();
			a.remove();
		} catch (e) {
			toasts.push(message(e) || t('discover.vietnam.noStream'), 'fail');
		} finally {
			busyFile = false;
		}
	}

	async function saveToServerSelected() {
		const target = detail ?? pickedItem;
		if (!target) return;
		busySave = true;
		try {
			const job = await startVietnamDownload({
				source: target.source || 'kkphim',
				slug: target.slug,
				server: serverIdx,
				episode: episodeIdx,
				folder_id: folderId || undefined
			});
			downloads = [job, ...downloads.filter((d) => d.id !== job.id)];
			downloadsOpen = true;
			toasts.push(t('discover.vietnam.savedToast', { name: job.title, folder: job.folder_path }), 'ok');
		} catch (e) {
			toasts.push(message(e), 'fail');
		} finally {
			busySave = false;
		}
	}

	async function removeDownload(id: string) {
		try {
			await deleteVietnamDownload(id);
			await loadDownloads();
		} catch (e) {
			toasts.push(message(e), 'fail');
		}
	}

	onMount(() => {
		void loadCatalog();
		void loadDownloads();
		return () => catalogAbort?.abort();
	});

	$effect(() => {
		if (!downloadsOpen && activeDownloads === 0) return;
		const timer = setInterval(() => void loadDownloads(), 2000);
		return () => clearInterval(timer);
	});
</script>

<svelte:head>
	<title>{t('discover.vietnam.title')} · HolyArrs</title>
</svelte:head>

<section class="vn-page">
	<header class="vn-head">
		<div class="vn-head-copy">
			<h1>{t('discover.vietnam.title')}</h1>
			<p class="vn-sub">{t('discover.vietnam.subtitle')}</p>
		</div>
		<button type="button" class="vn-dl-toggle" class:has-active={activeDownloads > 0} onclick={() => (downloadsOpen = !downloadsOpen)}>
			<Icon name="download" size={18} />
			<span>{t('discover.vietnam.downloads')}</span>
			{#if downloads.length > 0}
				<span class="vn-count">{activeDownloads > 0 ? activeDownloads : downloads.length}</span>
			{/if}
		</button>
	</header>

	<div class="vn-controls">
		<form class="vn-search" onsubmit={submitSearch}>
			<span class="vn-search-ic" aria-hidden="true"><Icon name="search" size={17} /></span>
			<input
				type="search"
				class="vn-search-input"
				bind:value={searchInput}
				placeholder={t('discover.vietnam.searchPlaceholder')}
				aria-label={t('discover.vietnam.searchPlaceholder')}
			/>
			{#if searchInput}
				<button type="button" class="vn-clear" aria-label={t('discover.vietnam.clearSearch')} onclick={clearSearch}>
					<Icon name="x" size={16} />
				</button>
			{/if}
			<Button type="submit" size="sm" variant="primary">{t('discover.vietnam.search')}</Button>
		</form>

		<div class="vn-bars">
			<div class="vn-strip" role="tablist" aria-label={t('discover.vietnam.title')}>
				{#each categories as c (c.id)}
					<button
						type="button"
						role="tab"
						aria-selected={category === c.id && !activeQuery}
						class="vn-chip"
						class:active={category === c.id && !activeQuery}
						onclick={() => pickCategory(c.id)}
					>
						{t(c.key)}
					</button>
				{/each}
			</div>

			<div class="vn-right-filters">
				<select
					class="vn-year-select"
					aria-label={t('discover.vietnam.yearLabel')}
					value={year}
					onchange={(e) => pickYear(Number((e.currentTarget as HTMLSelectElement).value))}
				>
					{#each years as y (y)}
						<option value={y}>{y === 0 ? t('discover.vietnam.allYears') : String(y)}</option>
					{/each}
				</select>

				<div class="vn-source-strip" aria-label={t('discover.vietnam.sourceLabel')}>
					{#each sources as s (s.id)}
						<button type="button" class="vn-src" class:active={source === s.id} onclick={() => pickSource(s.id)}>
							{t(s.key)}
						</button>
					{/each}
				</div>
			</div>
		</div>
	</div>

	{#if downloadsOpen}
		<VietnamDownloads {downloads} {canSaveServer} onclose={() => (downloadsOpen = false)} onremove={(id) => void removeDownload(id)} />
	{/if}

	{#if loading}
		<div class="vn-grid" aria-busy="true">
			{#each Array.from({ length: 12 }, (_, i) => i) as i (i)}
				<div class="vn-sk">
					<Skeleton height="auto" width="100%" />
				</div>
			{/each}
		</div>
	{:else if loadErr}
		<LoadError hasData={false} message={loadErr} onretry={() => void loadCatalog()} />
	{:else if !catalog || catalog.items.length === 0}
		<EmptyState icon="film" title={t('discover.vietnam.empty')} />
	{:else}
		<div class="vn-grid">
			{#each catalog.items as item (`${item.source}:${item.slug}`)}
				<button type="button" class="vn-card" onclick={() => void openItem(item)}>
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
				<Button size="sm" icon="chevronLeft" disabled={catalog.page <= 1} onclick={() => goPage(catalog!.page - 1)}>
					{t('discover.vietnam.prev')}
				</Button>
				<span class="vn-page-num">{t('discover.vietnam.pageOf', { page: catalog.page, total: catalog.total_pages })}</span>
				<Button size="sm" icon="chevronRight" disabled={catalog.page >= catalog.total_pages} onclick={() => goPage(catalog!.page + 1)}>
					{t('discover.vietnam.next')}
				</Button>
			</nav>
		{/if}
	{/if}
</section>

<VietnamSheet
	bind:open={sheetOpen}
	item={pickedItem}
	{detail}
	loading={detailLoading}
	error={detailErr}
	{folders}
	{canSaveServer}
	{busyWatch}
	{busySave}
	{busyFile}
	bind:serverIdx
	bind:episodeIdx
	bind:folderId
	onwatch={() => void watchSelected()}
	onsave={() => void saveToServerSelected()}
	ondownloadfile={() => void downloadFileSelected()}
	onretry={() => {
		if (pickedItem) void loadDetail(pickedItem);
	}}
/>

<VietnamPlayer
	session={playerSession}
	canSaveServer={canSaveServer && folders.length > 0}
	saving={busySave}
	onclose={() => (playerSession = null)}
	onsave={() => void saveToServerSelected()}
/>

<style>
	.vn-page {
		display: flex;
		flex-direction: column;
		gap: 18px;
		max-width: 1480px;
		margin: 0 auto;
		min-width: 0;
	}
	.vn-head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 12px;
		flex-wrap: wrap;
	}
	.vn-head-copy {
		min-width: 0;
	}
	.vn-head h1 {
		margin: 0;
		font-size: clamp(1.35rem, 2.5vw, 1.85rem);
		line-height: 1.2;
	}
	.vn-sub {
		margin: 4px 0 0;
		color: var(--text-muted);
		font-size: var(--text-sm);
	}
	.vn-dl-toggle {
		display: inline-flex;
		align-items: center;
		gap: 8px;
		min-height: 42px;
		padding: 0 14px;
		border-radius: 12px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		color: var(--text);
		font: 600 var(--text-sm)/1 var(--font-ui);
		cursor: pointer;
	}
	.vn-dl-toggle.has-active {
		border-color: var(--accent-fill);
	}
	.vn-count {
		min-width: 20px;
		height: 20px;
		padding: 0 6px;
		display: grid;
		place-items: center;
		border-radius: 999px;
		background: var(--accent-fill);
		color: var(--text-on-red);
		font-size: 11px;
		font-weight: 700;
	}
	.vn-controls {
		display: flex;
		flex-direction: column;
		gap: 12px;
		min-width: 0;
	}
	.vn-search {
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 4px 6px 4px 12px;
		border-radius: 12px;
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		min-width: 0;
	}
	.vn-search-ic {
		display: grid;
		place-items: center;
		color: var(--text-muted);
		flex-shrink: 0;
	}
	.vn-search-input {
		flex: 1;
		min-width: 0;
		min-height: 36px;
		border: 0;
		background: transparent;
		color: var(--text);
		font: 500 var(--text-sm)/1.3 var(--font-ui);
		outline: none;
	}
	.vn-clear {
		display: grid;
		place-items: center;
		width: 34px;
		height: 34px;
		border: 0;
		border-radius: 8px;
		background: transparent;
		color: var(--text-muted);
		cursor: pointer;
	}
	.vn-bars {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 10px;
		flex-wrap: wrap;
		min-width: 0;
	}
	.vn-right-filters {
		display: flex;
		align-items: center;
		gap: 8px;
		max-width: 100%;
		flex-wrap: wrap;
	}
	.vn-year-select {
		min-height: 38px;
		padding: 0 12px;
		border-radius: 999px;
		border: 1px solid var(--line);
		background: var(--surface-2);
		color: var(--text);
		font: 500 var(--text-sm)/1 var(--font-ui);
		cursor: pointer;
	}
	.vn-strip,
	.vn-source-strip {
		display: flex;
		align-items: center;
		gap: 8px;
		overflow-x: auto;
		max-width: 100%;
		padding-bottom: 2px;
		scrollbar-width: none;
	}
	.vn-strip::-webkit-scrollbar,
	.vn-source-strip::-webkit-scrollbar {
		display: none;
	}
	.vn-chip,
	.vn-src {
		flex-shrink: 0;
		min-height: 38px;
		padding: 0 14px;
		border-radius: 999px;
		border: 1px solid var(--line);
		background: var(--surface-2);
		color: var(--text);
		font: 500 var(--text-sm)/1 var(--font-ui);
		cursor: pointer;
	}
	.vn-chip.active,
	.vn-src.active {
		background: var(--accent-fill);
		border-color: var(--accent-fill);
		color: var(--text-on-red);
		font-weight: 600;
	}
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
		.vn-chip,
		.vn-src,
		.vn-year-select,
		.vn-dl-toggle {
			min-height: 44px;
		}
		.vn-pager :global(button) {
			min-height: 44px;
		}
	}
</style>
