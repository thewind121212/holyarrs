<script lang="ts">
	import { onMount } from 'svelte';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { message } from '#lib/core/api.ts';
	import { toasts } from '#lib/core/toasts.svelte.ts';
	import { QuickAsk } from '#lib/requests/index.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Button from '#lib/ui/Button.svelte';
	import {
		fetchVietnamCatalog,
		fetchVietnamDetail,
		readVietnamHistory,
		removeVietnamHistory,
		saveVietnamHistory,
		startVietnamStream,
		vietnamToExploreCard,
		VietnamContinue,
		VietnamGrid,
		VietnamPlayer,
		VietnamSheet,
		type VietnamCatalog,
		type VietnamCategory,
		type VietnamDetail,
		type VietnamHistoryItem,
		type VietnamItem,
		type VietnamSource,
		type VietnamStreamSession
	} from '#lib/discover/index.ts';

	let flow: ReturnType<typeof QuickAsk> | undefined = $state();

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

	let sheetOpen = $state(false);
	let pickedItem = $state<VietnamItem | null>(null);
	let detail = $state<VietnamDetail | null>(null);
	let detailLoading = $state(false);
	let detailErr = $state('');
	let serverIdx = $state(0);
	let episodeIdx = $state(0);
	let busyWatch = $state(false);

	let history = $state<VietnamHistoryItem[]>([]);
	let playerSession = $state<VietnamStreamSession | null>(null);
	let playerStartTime = $state(0);
	let playerSwitching = $state(false);

	const activeEpisodes = $derived(detail?.servers?.[serverIdx]?.episodes ?? []);
	const hasPrevEp = $derived(episodeIdx > 0 && !!activeEpisodes[episodeIdx - 1]?.has_stream);
	const hasNextEp = $derived(episodeIdx + 1 < activeEpisodes.length && !!activeEpisodes[episodeIdx + 1]?.has_stream);
	const activeCard = $derived.by(() => {
		const cur = detail ?? pickedItem;
		return cur ? vietnamToExploreCard(cur) : null;
	});
	const nativeAction = $derived(activeCard && flow ? flow.action(activeCard) : null);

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

	async function watchEpisode(epIndex: number, resumeSeconds = 0) {
		const target = detail ?? pickedItem;
		if (!target) return;
		busyWatch = true;
		playerSwitching = true;
		try {
			const s = await startVietnamStream({
				source: target.source || 'kkphim',
				slug: target.slug,
				server: serverIdx,
				episode: epIndex
			});
			episodeIdx = epIndex;
			playerStartTime = resumeSeconds;
			sheetOpen = false;
			playerSession = s;
			history = saveVietnamHistory({
				source: target.source || 'kkphim',
				slug: target.slug,
				name: target.name,
				kind: target.kind,
				tmdb_id: target.tmdb_id,
				year: target.year,
				poster: target.backdrop || target.poster,
				serverIdx,
				episodeIdx: epIndex,
				episodeName: s.episode,
				time: resumeSeconds,
				duration: 0,
				updatedAt: Date.now()
			});
		} catch (e) {
			toasts.push(message(e) || t('discover.vietnam.noStream'), 'fail');
		} finally {
			busyWatch = false;
			playerSwitching = false;
		}
	}

	async function watchSelected() {
		const target = detail ?? pickedItem;
		if (!target) return;
		const saved = history.find((h) => h.source === (target.source || 'kkphim') && h.slug === target.slug && h.serverIdx === serverIdx && h.episodeIdx === episodeIdx);
		const resume = saved && saved.time > 5 && (!saved.duration || saved.time < saved.duration - 20) ? saved.time : 0;
		await watchEpisode(episodeIdx, resume);
	}

	async function openNativeFlow() {
		if (!activeCard || !flow || !nativeAction) return;
		sheetOpen = false;
		await flow.open(activeCard, nativeAction);
	}

	async function resumeHistoryItem(item: VietnamHistoryItem) {
		pickedItem = {
			slug: item.slug,
			source: item.source,
			name: item.name,
			origin_name: item.name,
			kind: item.kind,
			tmdb_id: item.tmdb_id,
			year: item.year,
			poster: item.poster,
			backdrop: item.poster
		};
		serverIdx = item.serverIdx;
		episodeIdx = item.episodeIdx;
		try {
			detail = await fetchVietnamDetail(item.source || 'kkphim', item.slug);
		} catch {
			detail = null;
		}
		const resume = item.time > 5 && (!item.duration || item.time < item.duration - 20) ? item.time : 0;
		await watchEpisode(item.episodeIdx, resume);
	}

	function recordProgress(time: number, duration: number) {
		const target = detail ?? pickedItem;
		if (!target || !playerSession) return;
		history = saveVietnamHistory({
			source: target.source || 'kkphim',
			slug: target.slug,
			name: target.name,
			kind: target.kind,
			tmdb_id: target.tmdb_id,
			year: target.year,
			poster: target.backdrop || target.poster,
			serverIdx,
			episodeIdx,
			episodeName: playerSession.episode,
			time,
			duration,
			updatedAt: Date.now()
		});
	}

	onMount(() => {
		history = readVietnamHistory();
		void loadCatalog();
		return () => catalogAbort?.abort();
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

	{#if !activeQuery}
		<VietnamContinue
			items={history}
			onresume={(it) => void resumeHistoryItem(it)}
			onremove={(it) => (history = removeVietnamHistory(it.source, it.slug))}
		/>
	{/if}

	<VietnamGrid
		{catalog}
		{loading}
		error={loadErr}
		onpick={(item) => void openItem(item)}
		onretry={() => void loadCatalog()}
		onpage={(p) => goPage(p)}
	/>
</section>

<VietnamSheet
	bind:open={sheetOpen}
	item={pickedItem}
	{detail}
	loading={detailLoading}
	error={detailErr}
	{nativeAction}
	{busyWatch}
	bind:serverIdx
	bind:episodeIdx
	onwatch={() => void watchSelected()}
	onnative={() => void openNativeFlow()}
	onretry={() => {
		if (pickedItem) void loadDetail(pickedItem);
	}}
/>

<VietnamPlayer
	session={playerSession}
	startTime={playerStartTime}
	hasPrev={hasPrevEp}
	hasNext={hasNextEp}
	switching={playerSwitching}
	onclose={() => (playerSession = null)}
	onprev={() => {
		if (hasPrevEp) void watchEpisode(episodeIdx - 1, 0);
	}}
	onnext={() => {
		if (hasNextEp) void watchEpisode(episodeIdx + 1, 0);
	}}
	onprogress={(tm, dur) => recordProgress(tm, dur)}
/>

<QuickAsk bind:this={flow} />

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
	@media (max-width: 639px) {
		.vn-chip,
		.vn-src,
		.vn-year-select {
			min-height: 44px;
		}
	}
</style>
