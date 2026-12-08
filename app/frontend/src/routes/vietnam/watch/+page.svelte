<script lang="ts">
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { t } from '#lib/core/i18n/i18n.svelte.ts';
	import { message } from '#lib/core/api.ts';
	import { to } from '#lib/core/paths.ts';
	import { QuickAsk } from '#lib/requests/index.ts';
	import Icon from '#lib/ui/Icon.svelte';
	import Button from '#lib/ui/Button.svelte';
	import Skeleton from '#lib/ui/Skeleton.svelte';
	import {
		fetchVietnamDetail,
		fetchVietnamHistory,
		formatVietnamTime,
		readVietnamHistory,
		startVietnamStream,
		syncVietnamHistory,
		vietnamAssetUrl,
		vietnamTitleHref,
		vietnamToExploreCard,
		vietnamWatchHref,
		VietnamPlayer,
		type VietnamDetail,
		type VietnamHistoryItem,
		type VietnamStreamSession
	} from '#lib/discover/index.ts';

	let flow: ReturnType<typeof QuickAsk> | undefined = $state();

	const sourceParam = $derived((page.url.searchParams.get('source') || 'kkphim').trim() || 'kkphim');
	const slugParam = $derived((page.url.searchParams.get('slug') || '').trim());
	const serverParam = $derived(Math.max(0, Number.parseInt(page.url.searchParams.get('server') || '0', 10) || 0));
	const epParam = $derived(Math.max(0, Number.parseInt(page.url.searchParams.get('ep') || '0', 10) || 0));

	let detail = $state<VietnamDetail | null>(null);
	let detailLoading = $state(false);
	let detailErr = $state('');

	let progressReady = $state(false);
	let epProgress = $state<Record<string, VietnamHistoryItem>>({});
	let savedAtTime = $state(0);

	let session = $state<VietnamStreamSession | null>(null);
	let startTime = $state(0);
	let streamLoading = $state(false);
	let streamErr = $state('');
	let retryNonce = $state(0);

	const servers = $derived(detail?.servers ?? []);
	const safeServerIdx = $derived(servers.length > 0 ? Math.min(serverParam, servers.length - 1) : 0);
	const activeServer = $derived(servers[safeServerIdx] ?? null);
	const episodes = $derived(activeServer?.episodes ?? []);
	const safeEpIdx = $derived(episodes.length > 0 ? Math.min(epParam, episodes.length - 1) : 0);
	const hasPrevEp = $derived(safeEpIdx > 0 && !!episodes[safeEpIdx - 1]?.has_stream);
	const hasNextEp = $derived(safeEpIdx + 1 < episodes.length && !!episodes[safeEpIdx + 1]?.has_stream);
	const nextEpLabel = $derived(hasNextEp ? episodes[safeEpIdx + 1]?.name ?? '' : '');
	const externalLinks = $derived(detail?.external_links ?? []);
	const hasAnyStream = $derived(servers.some((s) => s.episodes.some((e) => e.has_stream)));

	const activeCard = $derived(detail ? vietnamToExploreCard(detail) : null);
	const nativeAction = $derived(activeCard && flow ? flow.action(activeCard) : null);
	const titleHref = $derived(detail ? vietnamTitleHref(detail) : '');
	const hasTmdb = $derived(!!detail?.tmdb_id);
	const backHref = to('/vietnam');

	function epKey(srv: number, ep: number): string {
		return `${srv}:${ep}`;
	}

	function episodeProgressPct(srv: number, ep: number): number {
		const row = epProgress[epKey(srv, ep)];
		if (!row || row.time <= 5) return 0;
		if (!row.duration || row.duration <= 0) return 15;
		return Math.min(100, Math.max(8, Math.round((row.time / row.duration) * 100)));
	}

	$effect(() => {
		const src = sourceParam;
		const slug = slugParam;
		const _nonce = retryNonce;
		void _nonce;
		if (!slug) {
			detail = null;
			detailErr = '';
			detailLoading = false;
			progressReady = false;
			epProgress = {};
			return;
		}
		const ctrl = new AbortController();
		detailLoading = true;
		detailErr = '';
		progressReady = false;

		const localMap: Record<string, VietnamHistoryItem> = {};
		for (const item of readVietnamHistory()) {
			if (item.source === src && item.slug === slug) {
				localMap[epKey(item.serverIdx, item.episodeIdx)] = item;
			}
		}
		epProgress = localMap;

		const detailReq = fetchVietnamDetail(src, slug, ctrl.signal);
		const histReq = fetchVietnamHistory({ source: src, slug }, ctrl.signal).catch(() => [] as VietnamHistoryItem[]);

		void Promise.all([detailReq, histReq])
			.then(([d, rows]) => {
				if (ctrl.signal.aborted) return;
				const merged: Record<string, VietnamHistoryItem> = { ...localMap };
				for (const r of rows) {
					const k = epKey(r.serverIdx, r.episodeIdx);
					const prev = merged[k];
					if (!prev || r.updatedAt >= prev.updatedAt) {
						merged[k] = r;
					}
				}
				epProgress = merged;
				detail = d;
				progressReady = true;
			})
			.catch((e) => {
				if (ctrl.signal.aborted) return;
				detailErr = message(e) || t('discover.vietnam.loadError');
			})
			.finally(() => {
				if (!ctrl.signal.aborted) detailLoading = false;
			});

		return () => ctrl.abort();
	});

	$effect(() => {
		const d = detail;
		const ready = progressReady;
		const srv = safeServerIdx;
		const ep = safeEpIdx;
		const _nonce = retryNonce;
		void _nonce;
		if (!d || !ready) {
			session = null;
			streamErr = '';
			streamLoading = false;
			return;
		}
		const epObj = d.servers?.[srv]?.episodes?.[ep];
		if (!epObj?.has_stream) {
			session = null;
			streamLoading = false;
			streamErr = t('discover.vietnam.noStream');
			return;
		}

		let cancelled = false;
		streamLoading = true;
		streamErr = '';
		const src = d.source || untrack(() => sourceParam);
		const saved = untrack(() => epProgress[epKey(srv, ep)]);
		const resume = saved && saved.time > 5 && (!saved.duration || saved.time < saved.duration - 20) ? saved.time : 0;
		savedAtTime = resume;

		void startVietnamStream({
			source: src,
			slug: d.slug,
			server: srv,
			episode: ep
		})
			.then((s) => {
				if (cancelled) return;
				startTime = resume;
				session = s;
				const entry: VietnamHistoryItem = {
					source: src,
					slug: d.slug,
					name: d.name,
					kind: d.kind,
					tmdb_id: d.tmdb_id,
					year: d.year,
					poster: d.backdrop || d.poster,
					serverIdx: srv,
					episodeIdx: ep,
					episodeName: s.episode,
					time: resume,
					duration: saved?.duration ?? 0,
					updatedAt: Date.now()
				};
				epProgress = { ...untrack(() => epProgress), [epKey(srv, ep)]: entry };
				syncVietnamHistory(entry);
			})
			.catch((e) => {
				if (cancelled) return;
				session = null;
				streamErr = message(e) || t('discover.vietnam.noStream');
			})
			.finally(() => {
				if (!cancelled) streamLoading = false;
			});

		return () => {
			cancelled = true;
		};
	});

	function selectPlayback(nextServer: number, nextEp: number) {
		const src = detail?.source || sourceParam;
		const slug = detail?.slug || slugParam;
		if (!slug) return;
		void goto(vietnamWatchHref({ source: src, slug, server: nextServer, ep: nextEp }), {
			replaceState: true
		});
	}

	function recordProgress(time: number, duration: number, flush: boolean) {
		const d = detail;
		const s = session;
		if (!d || !s) return;
		const entry: VietnamHistoryItem = {
			source: d.source || sourceParam,
			slug: d.slug,
			name: d.name,
			kind: d.kind,
			tmdb_id: d.tmdb_id,
			year: d.year,
			poster: d.backdrop || d.poster,
			serverIdx: safeServerIdx,
			episodeIdx: safeEpIdx,
			episodeName: s.episode,
			time,
			duration,
			updatedAt: Date.now()
		};
		savedAtTime = time;
		epProgress = { ...epProgress, [epKey(safeServerIdx, safeEpIdx)]: entry };
		syncVietnamHistory(entry, flush);
	}

	async function openNativeFlow() {
		if (!activeCard || !flow || !nativeAction) return;
		await flow.open(activeCard, nativeAction);
	}
</script>

<svelte:head>
	<title>{detail ? `${detail.name} · ${t('discover.vietnam.title')}` : t('discover.vietnam.title')} · HolyArrs</title>
</svelte:head>

<section class="vn-watch-page">
	<div class="vn-top">
		<a class="vn-back" href={backHref}>
			<Icon name="chevronLeft" size={18} />
			<span>{t('discover.vietnam.backToVietnam')}</span>
		</a>

		{#if detail}
			<div class="vn-top-actions">
				{#if nativeAction}
					<Button size="sm" icon={nativeAction === 'add' ? 'plus' : 'wish'} onclick={() => void openNativeFlow()}>
						{nativeAction === 'add' ? t('discover.vietnam.addToLibrary') : t('discover.vietnam.requestTitle')}
					</Button>
				{/if}
				{#if titleHref}
					<a class="vn-link-btn" href={titleHref}>
						<Icon name={hasTmdb ? 'info' : 'search'} size={16} />
						<span>{hasTmdb ? t('discover.vietnam.openTitlePage') : t('discover.vietnam.searchInApp')}</span>
					</a>
				{/if}
			</div>
		{/if}
	</div>

	{#if !slugParam}
		<div class="vn-empty">
			<p>{t('discover.vietnam.empty')}</p>
			<a class="vn-link-btn" href={backHref}>
				<Icon name="chevronLeft" size={16} />
				<span>{t('discover.vietnam.backToVietnam')}</span>
			</a>
		</div>
	{:else if detailErr && !detail}
		<div class="vn-empty" role="alert">
			<p>{detailErr}</p>
			<Button variant="primary" onclick={() => retryNonce++}>{t('discover.vietnam.retry')}</Button>
		</div>
	{:else}
		{#if !hasAnyStream && externalLinks.length > 0 && !detailLoading}
			<div class="vn-empty">
				<div class="vn-ext-row">
					{#each externalLinks as ext, i (ext.url)}
						<a
							class="vn-link-btn"
							class:vn-ext-primary={i === 0}
							href={ext.url}
							target="_blank"
							rel="noopener noreferrer"
						>
							<Icon name="play" size={16} />
							<span>{t('discover.vietnam.watchOn', { site: ext.label })}</span>
						</a>
					{/each}
				</div>
			</div>
		{:else}
			<VietnamPlayer
				{session}
				title={detail?.name ?? ''}
				poster={detail?.backdrop || detail?.poster || ''}
				{startTime}
				loading={detailLoading || streamLoading}
				streamError={streamErr}
				hasPrev={hasPrevEp}
				hasNext={hasNextEp}
				nextLabel={nextEpLabel}
				switching={streamLoading}
				{savedAtTime}
				onprev={() => {
					if (hasPrevEp) selectPlayback(safeServerIdx, safeEpIdx - 1);
				}}
				onnext={() => {
					if (hasNextEp) selectPlayback(safeServerIdx, safeEpIdx + 1);
				}}
				onretry={() => retryNonce++}
				onprogress={(tm, dur, flush) => recordProgress(tm, dur, flush)}
			/>
		{/if}

		{#if detailLoading && !detail}
			<div class="vn-sk">
				<Skeleton height="32px" width="48%" />
				<Skeleton height="120px" width="100%" />
			</div>
		{:else if detail}
			<header class="vn-title-head">
				<div class="vn-title-copy">
					<h1>{detail.name}</h1>
					{#if detail.origin_name && detail.origin_name !== detail.name}
						<p class="vn-origin">{detail.origin_name}</p>
					{/if}
				</div>
				<div class="vn-tags">
					<span class="vn-tag">{detail.kind === 'show' ? t('discover.vietnam.showKind') : t('discover.vietnam.movieKind')}</span>
					{#if detail.year}<span class="vn-tag">{detail.year}</span>{/if}
					{#if detail.quality}<span class="vn-tag vn-tag-hd">{detail.quality}</span>{/if}
					{#if detail.language}<span class="vn-tag">{detail.language}</span>{/if}
					{#if detail.duration}<span class="vn-tag">{detail.duration}</span>{/if}
				</div>
			</header>

			{#if servers.length > 0}
				<section class="vn-panel" aria-label={t('discover.vietnam.episodes')}>
					{#if servers.length > 1}
						<div class="vn-block">
							<span class="vn-label">{t('discover.vietnam.servers')}</span>
							<div class="vn-pills">
								{#each servers as srv, i (srv.name + i)}
									<button
										type="button"
										class="vn-pill"
										class:active={safeServerIdx === i}
										onclick={() => selectPlayback(i, Math.min(safeEpIdx, Math.max(0, srv.episodes.length - 1)))}
									>
										{srv.name}
									</button>
								{/each}
							</div>
						</div>
					{/if}

					<div class="vn-block">
						<span class="vn-label">{t('discover.vietnam.episodes')} ({episodes.length})</span>
						<div class="vn-eps">
							{#each episodes as ep, i (ep.slug + i)}
								{@const pct = episodeProgressPct(safeServerIdx, i)}
								{@const savedRow = epProgress[epKey(safeServerIdx, i)]}
								<button
									type="button"
									class="vn-ep"
									class:active={safeEpIdx === i}
									class:watched={pct >= 90}
									disabled={!ep.has_stream}
									title={savedRow && savedRow.time > 5 ? `${ep.name} · ${formatVietnamTime(savedRow.time)}` : ep.name}
									onclick={() => selectPlayback(safeServerIdx, i)}
								>
									<span class="vn-ep-name">{ep.name}</span>
									{#if pct > 0}
										<span class="vn-ep-bar" aria-hidden="true">
											<span class="vn-ep-bar-fill" style={`width: ${pct}%`}></span>
										</span>
									{/if}
								</button>
							{/each}
						</div>
					</div>
				</section>
			{/if}

			<section class="vn-panel vn-info">
				{#if detail.poster}
					<img class="vn-poster" src={vietnamAssetUrl(detail.poster)} alt={detail.name} loading="lazy" />
				{/if}
				<div class="vn-info-body">
					{#if detail.genres?.length}
						<div class="vn-genres">{detail.genres.join(' · ')}</div>
					{/if}
					{#if detail.description}
						<p class="vn-desc">{detail.description}</p>
					{/if}
					{#if detail.directors?.length}
						<p class="vn-credits"><strong>{t('discover.vietnam.director')}:</strong> {detail.directors.join(', ')}</p>
					{/if}
					{#if detail.actors?.length}
						<p class="vn-credits"><strong>{t('discover.vietnam.cast')}:</strong> {detail.actors.slice(0, 12).join(', ')}</p>
					{/if}
				</div>
			</section>
		{/if}
	{/if}
</section>

<QuickAsk bind:this={flow} />

<style>
	.vn-watch-page {
		display: flex;
		flex-direction: column;
		gap: 18px;
		max-width: 1280px;
		margin: 0 auto;
		min-width: 0;
		padding-bottom: 28px;
	}
	.vn-top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		flex-wrap: wrap;
		gap: 10px;
	}
	.vn-back,
	.vn-link-btn {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 6px;
		min-height: 38px;
		padding: 0 12px;
		border-radius: var(--r-btn);
		border: 1px solid var(--line-strong);
		background: var(--surface-2);
		color: var(--text);
		font-size: var(--text-sm);
		font-weight: 600;
		text-decoration: none;
	}
	.vn-top-actions {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px;
	}
	.vn-empty {
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 14px;
		padding: 48px 20px;
		border-radius: 16px;
		border: 1px solid var(--line);
		background: var(--surface-1);
		color: var(--text-muted);
		text-align: center;
	}
	.vn-empty p {
		margin: 0;
	}
	.vn-ext-row {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 10px;
	}
	.vn-link-btn.vn-ext-primary {
		background: var(--accent-fill);
		border-color: var(--accent-fill);
		color: var(--text-on-red);
	}
	.vn-sk {
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.vn-title-head {
		display: flex;
		flex-direction: column;
		gap: 10px;
		min-width: 0;
	}
	.vn-title-copy h1 {
		margin: 0;
		font-size: clamp(1.25rem, 2.4vw, 1.75rem);
		line-height: 1.25;
	}
	.vn-origin {
		margin: 4px 0 0;
		color: var(--text-muted);
		font-size: var(--text-sm);
	}
	.vn-tags {
		display: flex;
		flex-wrap: wrap;
		gap: 6px;
	}
	.vn-tag {
		padding: 3px 10px;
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
	.vn-panel {
		display: flex;
		flex-direction: column;
		gap: 14px;
		padding: 16px;
		border-radius: 16px;
		border: 1px solid var(--line);
		background: var(--surface-1);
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
	.vn-pills {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
	}
	.vn-pill,
	.vn-ep {
		position: relative;
		overflow: hidden;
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
	.vn-ep.watched:not(.active) {
		border-color: color-mix(in srgb, var(--accent-fill) 40%, var(--line));
		color: var(--text-muted);
	}
	.vn-ep:disabled {
		opacity: 0.45;
		cursor: not-allowed;
	}
	.vn-ep-name {
		position: relative;
		z-index: 1;
	}
	.vn-ep-bar {
		position: absolute;
		inset: auto 0 0 0;
		height: 3px;
		background: rgb(255 255 255 / 0.14);
	}
	.vn-ep-bar-fill {
		display: block;
		height: 100%;
		background: var(--accent-fill);
	}
	.vn-ep.active .vn-ep-bar-fill {
		background: rgb(255 255 255 / 0.85);
	}
	.vn-eps {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
		gap: 8px;
		max-height: 280px;
		overflow-y: auto;
		padding-right: 2px;
	}
	.vn-info {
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
	.vn-info-body {
		display: flex;
		flex-direction: column;
		gap: 8px;
		min-width: 0;
	}
	.vn-genres {
		font-size: var(--text-xs);
		color: var(--text-muted);
	}
	.vn-desc {
		margin: 0;
		font-size: var(--text-sm);
		line-height: 1.55;
		color: var(--text);
	}
	.vn-credits {
		margin: 0;
		font-size: var(--text-xs);
		color: var(--text-muted);
		line-height: 1.5;
	}
	@media (max-width: 639px) {
		.vn-back,
		.vn-link-btn,
		.vn-pill,
		.vn-ep {
			min-height: 44px;
		}
		.vn-top-actions {
			width: 100%;
		}
		.vn-top-actions :global(button),
		.vn-top-actions .vn-link-btn {
			flex: 1;
			min-height: 44px;
		}
		.vn-panel {
			padding: 12px;
		}
		.vn-info {
			grid-template-columns: 92px minmax(0, 1fr);
			gap: 12px;
		}
		.vn-poster {
			width: 92px;
		}
	}
</style>
